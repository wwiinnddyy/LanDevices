package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func signES384JWT(t *testing.T, priv *ecdsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	hdrJSON, _ := json.Marshal(map[string]any{"alg": "ES384", "typ": "JWT", "kid": kid})
	payJSON, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(hdrJSON) + "." + base64.RawURLEncoding.EncodeToString(payJSON)
	sum := sha512.Sum384([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, priv, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 96)
	r.FillBytes(sig[:48])
	s.FillBytes(sig[48:])
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func freeLocalAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestLogtoPKCEFullFlowES384AndRefresh(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	xb := make([]byte, 48)
	yb := make([]byte, 48)
	priv.X.FillBytes(xb)
	priv.Y.FillBytes(yb)

	var (
		srvURL        string
		savedChal     string
		savedNonce    string
		issuedRefresh = "rt-initial"
		wantBadSig    bool
		now           = time.Unix(1798275600, 0)
	)
	const appID = "6534jktc12qwmxc4lzr8l"

	mux := http.NewServeMux()
	mux.HandleFunc("/oidc/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 srvURL + "/oidc",
			"authorization_endpoint": srvURL + "/oidc/auth",
			"token_endpoint":         srvURL + "/oidc/token",
			"userinfo_endpoint":      srvURL + "/oidc/me",
			"jwks_uri":               srvURL + "/oidc/jwks",
			"end_session_endpoint":   srvURL + "/oidc/session/end",
		})
	})
	mux.HandleFunc("/oidc/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{{
				"kty": "EC", "crv": "P-384", "kid": "k1", "alg": "ES384", "use": "sig",
				"x": base64.RawURLEncoding.EncodeToString(xb),
				"y": base64.RawURLEncoding.EncodeToString(yb),
			}},
		})
	})
	mux.HandleFunc("/oidc/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gt := r.FormValue("grant_type")
		if r.FormValue("client_id") != appID {
			http.Error(w, `{"error":"invalid_client"}`, http.StatusBadRequest)
			return
		}
		if gt == "authorization_code" {
			verSum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if base64.RawURLEncoding.EncodeToString(verSum[:]) != savedChal {
				http.Error(w, `{"error":"invalid_grant","error_description":"pkce mismatch"}`, http.StatusBadRequest)
				return
			}
		} else if gt == "refresh_token" {
			if r.FormValue("refresh_token") != issuedRefresh {
				http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
				return
			}
			issuedRefresh = "rt-rotated-2"
		}
		idTok := signES384JWT(t, priv, "k1", map[string]any{
			"iss":   srvURL + "/oidc",
			"aud":   appID,
			"sub":   "user-001",
			"nonce": savedNonce,
			"exp":   now.Add(time.Hour).Unix(),
			"name":  "林山测试",
		})
		if wantBadSig {
			idTok = idTok[:len(idTok)-2] + "AA"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "at-opaque-123",
			"refresh_token": issuedRefresh,
			"id_token":      idTok,
			"expires_in":    3600,
		})
	})
	mux.HandleFunc("/oidc/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at-opaque-123" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sub":      "user-001",
			"username": "linshan",
			"name":     "林山",
			"email":    "linshan@lincube.top",
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	sessPath := filepath.Join(t.TempDir(), "auth_session.json")
	cbAddr := freeLocalAddr(t)
	redirectURI := "http://" + cbAddr + "/callback"

	client := NewLogtoClient(LogtoOptions{
		Config: Config{
			Endpoint:    srvURL,
			AppID:       appID,
			RedirectURI: redirectURI,
		},
		HTTPClient:  srv.Client(),
		SessionPath: sessPath,
		Now:         func() time.Time { return now },
		OpenBrowser: func(authURL string) error {
			u, _ := url.Parse(authURL)
			q := u.Query()
			if q.Get("code_challenge_method") != "S256" {
				return fmt.Errorf("expected S256 challenge")
			}
			savedChal = q.Get("code_challenge")
			savedNonce = q.Get("nonce")
			go func() {
				_, _ = http.Get(redirectURI + "?code=ok-code&state=" + url.QueryEscape(q.Get("state")))
			}()
			return nil
		},
	})

	sess, err := client.SignIn(context.Background())
	if err != nil {
		t.Fatalf("SignIn failed: %v", err)
	}
	if sess.User.Email != "linshan@lincube.top" || sess.User.Username != "linshan" || !sess.HasRefresh {
		t.Fatalf("unexpected session: %+v", sess)
	}

	// Refresh rotates refresh_token cleanly.
	if _, err := client.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if issuedRefresh != "rt-rotated-2" {
		t.Fatalf("expected rotated refresh token, got %q", issuedRefresh)
	}

	// Restoring in a new client loads persisted session cleanly.
	restored := NewLogtoClient(LogtoOptions{
		Config:      Config{Endpoint: srvURL, AppID: appID, RedirectURI: redirectURI},
		HTTPClient:  srv.Client(),
		SessionPath: sessPath,
		Now:         func() time.Time { return now },
	})
	if rs, ok := restored.CurrentSession(); !ok || rs.User.Email != "linshan@lincube.top" {
		t.Fatalf("persisted session not restored: ok=%v sess=%+v", ok, rs)
	}

	// Tampered ES384 signature must be rejected.
	wantBadSig = true
	cbAddr2 := freeLocalAddr(t)
	redirectURI2 := "http://" + cbAddr2 + "/callback"
	tampered := NewLogtoClient(LogtoOptions{
		Config:      Config{Endpoint: srvURL, AppID: appID, RedirectURI: redirectURI2},
		HTTPClient:  srv.Client(),
		SessionPath: filepath.Join(t.TempDir(), "s2.json"),
		Now:         func() time.Time { return now },
		OpenBrowser: func(authURL string) error {
			u, _ := url.Parse(authURL)
			q := u.Query()
			savedChal = q.Get("code_challenge")
			savedNonce = q.Get("nonce")
			go func() {
				_, _ = http.Get(redirectURI2 + "?code=ok-code&state=" + url.QueryEscape(q.Get("state")))
			}()
			return nil
		},
	})
	if _, err := tampered.SignIn(context.Background()); err == nil || !strings.Contains(err.Error(), "验签") {
		t.Fatalf("expected ES384 signature rejection, got %v", err)
	}

	// SignOut wipes session cleanly.
	if err := client.SignOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, ok := client.CurrentSession(); ok {
		t.Fatalf("expected signed out after SignOut")
	}
}
