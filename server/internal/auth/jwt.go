package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Principal identifies an authenticated console user extracted from a verified JWT.
type Principal struct {
	UserID      string `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

// Verifier validates incoming Bearer JWTs against Logto's JWKS (ES384 / ES256 / ES512 / RS256).
type Verifier struct {
	issuer     string
	jwksURL    string
	audiences  []string
	httpClient *http.Client
	now        func() time.Time

	mu        sync.Mutex
	keys      []jwkKey
	fetchedAt time.Time
}

type jwkSet struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// NewVerifier creates a JWKS-backed JWT verifier matching auth.lincube.top (ES384) and standard issuers.
// Extra audiences allow accepting both a SaaS API Resource token and the desktop Native App ID token.
func NewVerifier(issuer, jwksURL, audience string, client *http.Client, extraAudiences ...string) *Verifier {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	var auds []string
	addAud := func(a string) {
		a = strings.TrimSpace(a)
		if a == "" {
			return
		}
		for _, prev := range auds {
			if prev == a {
				return
			}
		}
		auds = append(auds, a)
	}
	addAud(audience)
	for _, a := range extraAudiences {
		addAud(a)
	}
	return &Verifier{
		issuer:     strings.TrimRight(strings.TrimSpace(issuer), "/"),
		jwksURL:    strings.TrimSpace(jwksURL),
		audiences:  auds,
		httpClient: client,
		now:        time.Now,
	}
}

func (v *Verifier) Verify(ctx context.Context, rawJWT string) (Principal, error) {
	if v == nil || v.issuer == "" || v.jwksURL == "" {
		return Principal{}, errors.New("服务端尚未配置认证 JWKS")
	}
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		return Principal{}, errors.New("无效的 JWT 格式")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Principal{}, errors.New("JWT Header 解码失败")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return Principal{}, errors.New("JWT Header 解析失败")
	}
	if hdr.Alg != "ES384" && hdr.Alg != "ES256" && hdr.Alg != "ES512" && hdr.Alg != "RS256" {
		return Principal{}, fmt.Errorf("不支持的签名算法：%q", hdr.Alg)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Principal{}, errors.New("JWT 签名解码失败")
	}

	keys, err := v.getKeys(ctx, false)
	if err != nil {
		return Principal{}, err
	}
	input := []byte(parts[0] + "." + parts[1])
	if !verifyWithKeys(keys, hdr.Kid, hdr.Alg, input, sig) {
		// Retry once on JWKS rotation.
		keys, err = v.getKeys(ctx, true)
		if err != nil || !verifyWithKeys(keys, hdr.Kid, hdr.Alg, input, sig) {
			return Principal{}, errors.New("JWT 验签失败")
		}
	}

	payBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Principal{}, errors.New("JWT 载荷解码失败")
	}
	var claims map[string]any
	if err := json.Unmarshal(payBytes, &claims); err != nil {
		return Principal{}, errors.New("JWT 载荷解析失败")
	}
	if iss, _ := claims["iss"].(string); strings.TrimRight(iss, "/") != v.issuer {
		return Principal{}, errors.New("JWT issuer 不匹配")
	}
	if len(v.audiences) > 0 && !audMatchesAny(claims["aud"], v.audiences) {
		return Principal{}, errors.New("JWT audience 不匹配")
	}
	if exp, ok := claims["exp"].(float64); !ok || int64(exp) < v.now().Unix()-30 {
		return Principal{}, errors.New("JWT 已过期")
	}
	sub, _ := claims["sub"].(string)
	if sub == "" {
		return Principal{}, errors.New("JWT 缺少 sub 声明")
	}
	email, _ := claims["email"].(string)
	name, _ := claims["name"].(string)
	if name == "" {
		name, _ = claims["username"].(string)
	}
	if name == "" {
		name = email
	}
	if name == "" {
		name = sub
	}
	return Principal{UserID: sub, Email: email, DisplayName: name}, nil
}

func (v *Verifier) getKeys(ctx context.Context, force bool) ([]jwkKey, error) {
	v.mu.Lock()
	if !force && len(v.keys) > 0 && time.Since(v.fetchedAt) < 5*time.Minute {
		out := v.keys
		v.mu.Unlock()
		return out, nil
	}
	v.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch jwks: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jwks HTTP %d", resp.StatusCode)
	}
	var set jwkSet
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, err
	}
	v.mu.Lock()
	v.keys = set.Keys
	v.fetchedAt = v.now()
	v.mu.Unlock()
	return set.Keys, nil
}

func verifyWithKeys(keys []jwkKey, kid, alg string, input, sig []byte) bool {
	for _, k := range keys {
		if kid != "" && k.Kid != "" && k.Kid != kid {
			continue
		}
		if k.Kty == "EC" && strings.HasPrefix(alg, "ES") {
			if verifyEC(k, alg, input, sig) {
				return true
			}
		} else if k.Kty == "RSA" && alg == "RS256" {
			if verifyRSA(k, input, sig) {
				return true
			}
		}
	}
	return false
}

func verifyEC(k jwkKey, alg string, input, sig []byte) bool {
	var (
		curve elliptic.Curve
		hash  []byte
		size  int
	)
	switch alg {
	case "ES256":
		if k.Crv != "P-256" {
			return false
		}
		curve = elliptic.P256()
		s := sha256.Sum256(input)
		hash, size = s[:], 32
	case "ES384":
		if k.Crv != "P-384" {
			return false
		}
		curve = elliptic.P384()
		s := sha512.Sum384(input)
		hash, size = s[:], 48
	case "ES512":
		if k.Crv != "P-521" {
			return false
		}
		curve = elliptic.P521()
		s := sha512.Sum512(input)
		hash, size = s[:], 66
	default:
		return false
	}
	if len(sig) != size*2 {
		return false
	}
	xb, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil {
		return false
	}
	yb, err := base64.RawURLEncoding.DecodeString(k.Y)
	if err != nil {
		return false
	}
	pub := &ecdsa.PublicKey{Curve: curve, X: new(big.Int).SetBytes(xb), Y: new(big.Int).SetBytes(yb)}
	return ecdsa.Verify(pub, hash, new(big.Int).SetBytes(sig[:size]), new(big.Int).SetBytes(sig[size:]))
}

func verifyRSA(k jwkKey, input, sig []byte) bool {
	nb, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return false
	}
	eb, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return false
	}
	e := 0
	for _, b := range eb {
		e = e<<8 | int(b)
	}
	if e == 0 {
		return false
	}
	pub := &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}
	sum := sha256.Sum256(input)
	return rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig) == nil
}

func audMatchesAny(aud any, wants []string) bool {
	for _, w := range wants {
		if audContains(aud, w) {
			return true
		}
	}
	return false
}

func audContains(aud any, want string) bool {
	switch x := aud.(type) {
	case string:
		return x == want
	case []any:
		for _, el := range x {
			if s, ok := el.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}
