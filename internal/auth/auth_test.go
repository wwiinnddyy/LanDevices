package auth

import (
	"context"
	"errors"
	"testing"
)

func TestValidateConfig(t *testing.T) {
	v, err := ValidateConfig(Config{
		Endpoint: "https://auth.example.com/",
		AppID:    "lan-devices-native",
	})
	if err != nil {
		t.Fatalf("valid config failed: %v", err)
	}
	if v.NormalizedEndpoint != "https://auth.example.com" {
		t.Fatalf("unexpected normalized endpoint: %q", v.NormalizedEndpoint)
	}
	if v.DiscoveryURL != "https://auth.example.com/oidc/.well-known/openid-configuration" {
		t.Fatalf("unexpected discovery url: %q", v.DiscoveryURL)
	}
	if v.RedirectURI != DefaultRedirectURI {
		t.Fatalf("expected default redirect URI, got %q", v.RedirectURI)
	}

	// Local dev HTTP allowed.
	if _, err := ValidateConfig(Config{
		Endpoint:    "http://127.0.0.1:3001",
		AppID:       "dev-app",
		RedirectURI: "landevices://callback",
	}); err != nil {
		t.Fatalf("localhost http + custom scheme failed: %v", err)
	}

	// Non-HTTPS remote endpoint rejected.
	if _, err := ValidateConfig(Config{Endpoint: "http://auth.example.com", AppID: "x"}); err == nil {
		t.Errorf("non-https remote endpoint should fail")
	}
	// Missing app ID rejected.
	if _, err := ValidateConfig(Config{Endpoint: "https://auth.example.com"}); err == nil {
		t.Errorf("empty app id should fail")
	}
	// Remote HTTP redirect URI rejected.
	if _, err := ValidateConfig(Config{
		Endpoint:    "https://auth.example.com",
		AppID:       "x",
		RedirectURI: "https://evil.example.com/cb",
	}); err == nil {
		t.Errorf("non-loopback http redirect should fail")
	}
}

func TestLogtoStubHonestLifecycle(t *testing.T) {
	p := NewLogtoStub()
	if p.State() != StateUnconfigured {
		t.Fatalf("want unconfigured, got %s", p.State())
	}
	if _, err := p.SignIn(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
	if _, err := p.Configure(Config{Endpoint: "https://auth.example.com", AppID: "native-123"}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if p.State() != StateSignedOut {
		t.Fatalf("want signed_out after configure, got %s", p.State())
	}
	if _, err := p.SignIn(context.Background()); !errors.Is(err, ErrOIDCPending) {
		t.Fatalf("want ErrOIDCPending, got %v", err)
	}
	if _, ok := p.CurrentSession(); ok {
		t.Fatalf("stub must never report fake signed-in session")
	}
}
