package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// LogtoOptions lets tests customize browser launch, HTTP transport, or session persistence path.
type LogtoOptions struct {
	Config      Config
	HTTPClient  *http.Client
	OpenBrowser func(authURL string) error
	SessionPath string
	Now         func() time.Time
}

type discoveryDoc struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserInfoEndpoint      string `json:"userinfo_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	EndSessionEndpoint    string `json:"end_session_endpoint"`
}

type jwkSet struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

type persistedSession struct {
	Endpoint     string `json:"endpoint"`
	AppID        string `json:"app_id"`
	IDToken      string `json:"id_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	ExpiresAt    int64  `json:"expires_at,omitempty"`
	User         User   `json:"user"`
}

// LogtoClient implements pure-Go OIDC Authorization Code + PKCE (S256) authentication
// against Logto Native Apps, including ES256/ES384/ES512 id_token verification via JWKS
// and rotating refresh token persistence.
type LogtoClient struct {
	mu          sync.Mutex
	cfg         Config
	validated   *ValidatedConfig
	discovery   *discoveryDoc
	httpClient  *http.Client
	openBrowser func(string) error
	sessionPath string
	now         func() time.Time

	state        State
	session      Session
	idToken      string
	accessToken  string
	refreshToken string
}

// NewLogtoClient creates a Logto OIDC Native App client pre-populated with the
// configured public endpoint and App ID, restoring any persisted local session.
func NewLogtoClient(opts LogtoOptions) *LogtoClient {
	cfg := opts.Config
	if strings.TrimSpace(cfg.Endpoint) == "" {
		cfg.Endpoint = DefaultEndpoint
	}
	if strings.TrimSpace(cfg.AppID) == "" {
		cfg.AppID = DefaultAppID
	}
	if strings.TrimSpace(cfg.RedirectURI) == "" {
		cfg.RedirectURI = DefaultRedirectURI
	}
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = slices.Clone(DefaultScopes)
	}
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	openFn := opts.OpenBrowser
	if openFn == nil {
		openFn = defaultOpenBrowser
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	sp := opts.SessionPath
	if sp == "" {
		sp = defaultSessionPath()
	}

	c := &LogtoClient{
		cfg:         cfg,
		httpClient:  hc,
		openBrowser: openFn,
		sessionPath: sp,
		now:         nowFn,
		state:       StateUnconfigured,
	}
	if v, err := ValidateConfig(cfg); err == nil {
		c.validated = &v
		c.state = StateSignedOut
		c.restorePersistedLocked()
	}
	return c
}

func (c *LogtoClient) Name() string { return "Logto (OIDC PKCE)" }

func (c *LogtoClient) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *LogtoClient) Config() Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.cfg
	out.Scopes = slices.Clone(c.cfg.Scopes)
	return out
}

func (c *LogtoClient) DiscoveryURL() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.validated == nil {
		return ""
	}
	return c.validated.DiscoveryURL
}

func (c *LogtoClient) Configure(cfg Config) (ValidatedConfig, error) {
	v, err := ValidateConfig(cfg)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.cfg = cfg
		c.validated = nil
		c.discovery = nil
		c.state = StateUnconfigured
		return ValidatedConfig{}, err
	}
	changed := c.validated == nil || c.validated.NormalizedEndpoint != v.NormalizedEndpoint || c.validated.AppID != v.AppID
	c.cfg = Config{
		Endpoint:    v.NormalizedEndpoint,
		AppID:       v.AppID,
		RedirectURI: v.RedirectURI,
		Scopes:      slices.Clone(v.Scopes),
		Resource:    strings.TrimSpace(cfg.Resource),
	}
	c.validated = &v
	c.discovery = nil
	if changed {
		c.idToken = ""
		c.accessToken = ""
		c.refreshToken = ""
		c.session = Session{}
		c.state = StateSignedOut
	}
	return v, nil
}

func (c *LogtoClient) CurrentSession() (Session, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != StateSignedIn {
		return Session{}, false
	}
	return c.session, true
}

// EndSessionURL builds the optional browser logout URL for Logto.
func (c *LogtoClient) EndSessionURL() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.validated == nil {
		return ""
	}
	base := c.validated.NormalizedEndpoint + "/oidc/session/end"
	if c.discovery != nil && c.discovery.EndSessionEndpoint != "" {
		base = c.discovery.EndSessionEndpoint
	}
	q := url.Values{}
	q.Set("client_id", c.validated.AppID)
	q.Set("post_logout_redirect_uri", DefaultPostLogoutURI)
	return base + "?" + q.Encode()
}

// SignIn runs a full OIDC Authorization Code + PKCE (S256) loopback browser flow.
func (c *LogtoClient) SignIn(ctx context.Context) (Session, error) {
	c.mu.Lock()
	if c.validated == nil {
		c.mu.Unlock()
		return Session{}, ErrNotConfigured
	}
	v := *c.validated
	resource := c.cfg.Resource
	c.state = StateSigningIn
	c.mu.Unlock()

	fail := func(err error) (Session, error) {
		c.mu.Lock()
		if errors.Is(err, context.Canceled) {
			c.state = StateSignedOut
		} else {
			c.state = StateError
		}
		c.mu.Unlock()
		return Session{}, err
	}

	disc, err := c.fetchDiscovery(ctx, v.DiscoveryURL)
	if err != nil {
		return fail(err)
	}

	verifier, err := randomURLToken(32)
	if err != nil {
		return fail(err)
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	stateToken, err := randomURLToken(16)
	if err != nil {
		return fail(err)
	}
	nonce, err := randomURLToken(16)
	if err != nil {
		return fail(err)
	}

	ru, err := url.Parse(v.RedirectURI)
	if err != nil || (ru.Scheme != "http" && ru.Scheme != "https") {
		return fail(errors.New("当前桌面登录仅支持 HTTP 本机回环回调地址（如 http://127.0.0.1:18492/callback）"))
	}
	ln, err := net.Listen("tcp", ru.Host)
	if err != nil {
		return fail(fmt.Errorf("无法监听本地回调端口 %s：%w", ru.Host, err))
	}
	defer ln.Close()

	callbackPath := ru.Path
	if callbackPath == "" {
		callbackPath = "/callback"
	}

	type cbResult struct {
		code string
		err  error
	}
	cbCh := make(chan cbResult, 1)

	mux := http.NewServeMux()
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if errCode := q.Get("error"); errCode != "" {
			desc := q.Get("error_description")
			if desc == "" {
				desc = errCode
			}
			writeCallbackHTML(w, http.StatusBadRequest, "登录未完成", desc)
			select {
			case cbCh <- cbResult{err: fmt.Errorf("登录未完成：%s", desc)}:
			default:
			}
			return
		}
		gotState := q.Get("state")
		if subtle.ConstantTimeCompare([]byte(gotState), []byte(stateToken)) != 1 {
			writeCallbackHTML(w, http.StatusBadRequest, "校验失败", "state 参数不匹配，请重新发起登录。")
			select {
			case cbCh <- cbResult{err: errors.New("回调 state 校验失败，已拒绝本次登录")}:
			default:
			}
			return
		}
		code := q.Get("code")
		if code == "" {
			writeCallbackHTML(w, http.StatusBadRequest, "缺少授权码", "回调未包含 code 参数。")
			select {
			case cbCh <- cbResult{err: errors.New("回调缺少授权码 code")}:
			default:
			}
			return
		}
		writeCallbackHTML(w, http.StatusOK, "登录成功", "已完成身份验证，你可以关闭此标签页并返回「阑山设备」。")
		select {
		case cbCh <- cbResult{code: code}:
		default:
		}
	})

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer func() {
		shCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shCtx)
	}()

	q := url.Values{}
	q.Set("client_id", v.AppID)
	q.Set("redirect_uri", v.RedirectURI)
	q.Set("response_type", "code")
	q.Set("scope", strings.Join(v.Scopes, " "))
	q.Set("state", stateToken)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("prompt", "login")
	if resource != "" {
		q.Set("resource", resource)
	}
	authURL := disc.AuthorizationEndpoint + "?" + q.Encode()

	if err := c.openBrowser(authURL); err != nil {
		return fail(fmt.Errorf("打开系统浏览器失败：%w", err))
	}

	waitCtx, cancelWait := context.WithTimeout(ctx, 5*time.Minute)
	defer cancelWait()

	var code string
	select {
	case res := <-cbCh:
		if res.err != nil {
			return fail(res.err)
		}
		code = res.code
	case <-waitCtx.Done():
		if errors.Is(ctx.Err(), context.Canceled) {
			return fail(context.Canceled)
		}
		return fail(errors.New("等待浏览器登录超时，请重试"))
	}

	tok, err := c.exchangeToken(ctx, disc.TokenEndpoint, url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {v.AppID},
		"code":          {code},
		"redirect_uri":  {v.RedirectURI},
		"code_verifier": {verifier},
	})
	if err != nil {
		return fail(err)
	}

	claims, err := c.verifyIDToken(ctx, disc, tok.IDToken, v.AppID, nonce)
	if err != nil {
		return fail(err)
	}

	user := userFromClaims(claims)
	if tok.AccessToken != "" && disc.UserInfoEndpoint != "" {
		if infoUser, uErr := c.fetchUserInfo(ctx, disc.UserInfoEndpoint, tok.AccessToken); uErr == nil {
			user = mergeUser(user, infoUser)
		}
	}

	exp := c.now().Unix() + tok.ExpiresIn
	if tok.ExpiresIn <= 0 {
		exp = c.now().Add(time.Hour).Unix()
	}
	sess := Session{
		User:       user,
		ExpiresAt:  exp,
		HasRefresh: tok.RefreshToken != "",
	}

	c.mu.Lock()
	c.discovery = disc
	c.idToken = tok.IDToken
	c.accessToken = tok.AccessToken
	c.refreshToken = tok.RefreshToken
	c.session = sess
	c.state = StateSignedIn
	errSave := c.persistLocked()
	c.mu.Unlock()
	_ = errSave

	return sess, nil
}

// Refresh rotates the stored refresh token and updates the user profile from /oidc/me.
func (c *LogtoClient) Refresh(ctx context.Context) (Session, error) {
	c.mu.Lock()
	if c.validated == nil {
		c.mu.Unlock()
		return Session{}, ErrNotConfigured
	}
	if c.refreshToken == "" {
		c.mu.Unlock()
		return Session{}, ErrNotSignedIn
	}
	v := *c.validated
	rt := c.refreshToken
	c.mu.Unlock()

	disc, err := c.fetchDiscovery(ctx, v.DiscoveryURL)
	if err != nil {
		return Session{}, err
	}
	tok, err := c.exchangeToken(ctx, disc.TokenEndpoint, url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {v.AppID},
		"refresh_token": {rt},
	})
	if err != nil {
		return Session{}, err
	}

	user := c.session.User
	if tok.IDToken != "" {
		if claims, vErr := c.verifyIDToken(ctx, disc, tok.IDToken, v.AppID, ""); vErr == nil {
			user = mergeUser(user, userFromClaims(claims))
		}
	}
	if tok.AccessToken != "" && disc.UserInfoEndpoint != "" {
		if infoUser, uErr := c.fetchUserInfo(ctx, disc.UserInfoEndpoint, tok.AccessToken); uErr == nil {
			user = mergeUser(user, infoUser)
		}
	}

	nextRT := tok.RefreshToken
	if nextRT == "" {
		nextRT = rt
	}
	exp := c.now().Unix() + tok.ExpiresIn
	if tok.ExpiresIn <= 0 {
		exp = c.now().Add(time.Hour).Unix()
	}
	sess := Session{
		User:       user,
		ExpiresAt:  exp,
		HasRefresh: nextRT != "",
	}

	c.mu.Lock()
	c.discovery = disc
	if tok.IDToken != "" {
		c.idToken = tok.IDToken
	}
	c.accessToken = tok.AccessToken
	c.refreshToken = nextRT
	c.session = sess
	c.state = StateSignedIn
	_ = c.persistLocked()
	c.mu.Unlock()

	return sess, nil
}

// EnsureToken returns a valid signed JWT (resource access_token when configured,
// otherwise the verified ES384 id_token) for authenticating with the LanDevices server.
// It automatically rotates the refresh token when the cached token is missing or near expiry.
func (c *LogtoClient) EnsureToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.state != StateSignedIn {
		c.mu.Unlock()
		return "", ErrNotSignedIn
	}
	pick := c.pickJWTLocked()
	exp := c.session.ExpiresAt
	hasRT := c.refreshToken != ""
	c.mu.Unlock()

	if pick != "" && exp > c.now().Unix()+60 {
		return pick, nil
	}
	if !hasRT {
		if pick != "" {
			return pick, nil
		}
		return "", ErrNotSignedIn
	}
	if _, err := c.Refresh(ctx); err != nil {
		if pick != "" && exp > c.now().Unix() {
			return pick, nil
		}
		return "", err
	}
	c.mu.Lock()
	pick = c.pickJWTLocked()
	c.mu.Unlock()
	if pick == "" {
		return "", errors.New("账号令牌暂不可用，请重新登录")
	}
	return pick, nil
}

func (c *LogtoClient) pickJWTLocked() string {
	if c.cfg.Resource != "" && strings.Count(c.accessToken, ".") == 2 {
		return c.accessToken
	}
	if strings.Count(c.idToken, ".") == 2 {
		return c.idToken
	}
	if strings.Count(c.accessToken, ".") == 2 {
		return c.accessToken
	}
	return ""
}

// SignOut wipes local tokens, cached profile, and persisted session file.
func (c *LogtoClient) SignOut(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.idToken = ""
	c.accessToken = ""
	c.refreshToken = ""
	c.session = Session{}
	if c.validated != nil {
		c.state = StateSignedOut
	} else {
		c.state = StateUnconfigured
	}
	if c.sessionPath != "" {
		_ = os.Remove(c.sessionPath)
	}
	return nil
}

func (c *LogtoClient) fetchDiscovery(ctx context.Context, discURL string) (*discoveryDoc, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接认证服务失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("认证服务返回异常状态码 %d", resp.StatusCode)
	}
	var doc discoveryDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("解析认证服务信息失败：%w", err)
	}
	if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.JWKSURI == "" || doc.Issuer == "" {
		return nil, errors.New("认证服务缺少必要登录端点")
	}
	return &doc, nil
}

func (c *LogtoClient) exchangeToken(ctx context.Context, tokenURL string, form url.Values) (tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return tokenResponse{}, fmt.Errorf("请求登录令牌失败：%w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return tokenResponse{}, err
	}
	var tok tokenResponse
	if err := json.Unmarshal(body, &tok); err != nil {
		return tokenResponse{}, fmt.Errorf("解析 Token 响应失败（HTTP %d）", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK || tok.Error != "" {
		msg := tok.ErrorDesc
		if msg == "" {
			msg = tok.Error
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return tokenResponse{}, fmt.Errorf("登录令牌校验失败：%s", msg)
	}
	return tok, nil
}

func (c *LogtoClient) fetchUserInfo(ctx context.Context, userInfoURL, accessToken string) (User, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, userInfoURL, nil)
	if err != nil {
		return User{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return User{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return User{}, fmt.Errorf("userinfo HTTP %d", resp.StatusCode)
	}
	var claims map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&claims); err != nil {
		return User{}, err
	}
	return userFromClaims(claims), nil
}

func (c *LogtoClient) verifyIDToken(ctx context.Context, disc *discoveryDoc, rawJWT, wantAud, wantNonce string) (map[string]any, error) {
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		return nil, errors.New("id_token 格式无效")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("id_token Header 解码失败")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return nil, errors.New("id_token Header 解析失败")
	}
	if hdr.Alg != "ES384" && hdr.Alg != "ES256" && hdr.Alg != "ES512" {
		return nil, fmt.Errorf("不支持的 id_token 签名算法：%q", hdr.Alg)
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("id_token 签名解码失败")
	}

	keys, err := c.fetchJWKS(ctx, disc.JWKSURI)
	if err != nil {
		return nil, err
	}
	signingInput := []byte(parts[0] + "." + parts[1])
	verified := false
	for _, k := range keys {
		if k.Kty != "EC" {
			continue
		}
		if hdr.Kid != "" && k.Kid != "" && k.Kid != hdr.Kid {
			continue
		}
		pub, pErr := parseECJWK(k)
		if pErr != nil {
			continue
		}
		if verifyECDSAJWS(pub, hdr.Alg, signingInput, sigBytes) {
			verified = true
			break
		}
	}
	if !verified {
		return nil, errors.New("id_token 签名验签失败（JWKS 不匹配）")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("id_token 载荷解码失败")
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("id_token 载荷解析失败")
	}

	if iss, _ := claims["iss"].(string); iss != disc.Issuer {
		return nil, fmt.Errorf("id_token issuer 不匹配：%q", iss)
	}
	if !audContains(claims["aud"], wantAud) {
		return nil, errors.New("id_token audience 不匹配")
	}
	if expF, ok := claims["exp"].(float64); !ok || int64(expF) < c.now().Unix()-30 {
		return nil, errors.New("id_token 已过期")
	}
	if wantNonce != "" {
		gotNonce, _ := claims["nonce"].(string)
		if subtle.ConstantTimeCompare([]byte(gotNonce), []byte(wantNonce)) != 1 {
			return nil, errors.New("id_token nonce 校验失败")
		}
	}
	return claims, nil
}

func (c *LogtoClient) fetchJWKS(ctx context.Context, jwksURL string) ([]jwkKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("获取认证公钥失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("认证公钥接口返回异常状态码 %d", resp.StatusCode)
	}
	var set jwkSet
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("解析 JWKS 失败：%w", err)
	}
	return set.Keys, nil
}

func parseECJWK(k jwkKey) (*ecdsa.PublicKey, error) {
	var curve elliptic.Curve
	switch k.Crv {
	case "P-256":
		curve = elliptic.P256()
	case "P-384":
		curve = elliptic.P384()
	case "P-521":
		curve = elliptic.P521()
	default:
		return nil, errors.New("unsupported curve")
	}
	xb, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil {
		return nil, err
	}
	yb, err := base64.RawURLEncoding.DecodeString(k.Y)
	if err != nil {
		return nil, err
	}
	return &ecdsa.PublicKey{
		Curve: curve,
		X:     new(big.Int).SetBytes(xb),
		Y:     new(big.Int).SetBytes(yb),
	}, nil
}

func verifyECDSAJWS(pub *ecdsa.PublicKey, alg string, signingInput, sig []byte) bool {
	var (
		hash    []byte
		keySize int
	)
	switch alg {
	case "ES256":
		if pub.Curve != elliptic.P256() {
			return false
		}
		sum := sha256.Sum256(signingInput)
		hash = sum[:]
		keySize = 32
	case "ES384":
		if pub.Curve != elliptic.P384() {
			return false
		}
		sum := sha512.Sum384(signingInput)
		hash = sum[:]
		keySize = 48
	case "ES512":
		if pub.Curve != elliptic.P521() {
			return false
		}
		sum := sha512.Sum512(signingInput)
		hash = sum[:]
		keySize = 66
	default:
		return false
	}
	if len(sig) != keySize*2 {
		return false
	}
	r := new(big.Int).SetBytes(sig[:keySize])
	s := new(big.Int).SetBytes(sig[keySize:])
	return ecdsa.Verify(pub, hash, r, s)
}

func audContains(aud any, want string) bool {
	switch v := aud.(type) {
	case string:
		return v == want
	case []any:
		for _, el := range v {
			if s, ok := el.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}

func userFromClaims(claims map[string]any) User {
	str := func(k string) string {
		s, _ := claims[k].(string)
		return s
	}
	return User{
		ID:        str("sub"),
		Username:  str("username"),
		Name:      str("name"),
		Email:     str("email"),
		AvatarURL: str("picture"),
	}
}

func mergeUser(base, extra User) User {
	if extra.ID != "" {
		base.ID = extra.ID
	}
	if extra.Username != "" {
		base.Username = extra.Username
	}
	if extra.Name != "" {
		base.Name = extra.Name
	}
	if extra.Email != "" {
		base.Email = extra.Email
	}
	if extra.AvatarURL != "" {
		base.AvatarURL = extra.AvatarURL
	}
	return base
}

func (c *LogtoClient) restorePersistedLocked() {
	if c.sessionPath == "" || c.validated == nil {
		return
	}
	data, err := os.ReadFile(c.sessionPath)
	if err != nil {
		return
	}
	var ps persistedSession
	if json.Unmarshal(data, &ps) != nil {
		return
	}
	if ps.Endpoint != c.validated.NormalizedEndpoint || ps.AppID != c.validated.AppID {
		return
	}
	if ps.RefreshToken == "" {
		return
	}
	c.idToken = ps.IDToken
	c.refreshToken = ps.RefreshToken
	c.session = Session{
		User:       ps.User,
		ExpiresAt:  ps.ExpiresAt,
		HasRefresh: true,
	}
	c.state = StateSignedIn
}

func (c *LogtoClient) persistLocked() error {
	if c.sessionPath == "" || c.validated == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.sessionPath), 0o700); err != nil {
		return err
	}
	ps := persistedSession{
		Endpoint:     c.validated.NormalizedEndpoint,
		AppID:        c.validated.AppID,
		IDToken:      c.idToken,
		RefreshToken: c.refreshToken,
		ExpiresAt:    c.session.ExpiresAt,
		User:         c.session.User,
	}
	data, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.sessionPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.sessionPath)
}

func defaultSessionPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "LanDevices", "auth_session.json")
}

func randomURLToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func defaultOpenBrowser(targetURL string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL).Start()
	case "darwin":
		return exec.Command("open", targetURL).Start()
	default:
		return exec.Command("xdg-open", targetURL).Start()
	}
}

func writeCallbackHTML(w http.ResponseWriter, status int, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>%s - 阑山设备</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f7f9fb;color:#0f172a;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif}
.card{max-width:420px;padding:32px;border-radius:18px;background:#fff;border:1px solid #e2e8f0;box-shadow:0 12px 32px rgba(15,23,42,.08);text-align:center}
h1{font-size:20px;margin:0 0 10px;color:#0284c7}p{margin:0;color:#475569;font-size:14px;line-height:1.6}</style>
</head><body><div class="card"><h1>%s</h1><p>%s</p></div></body></html>`, title, title, body)
}
