package auth

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
)

const (
	// DefaultEndpoint is the configured public Logto tenant endpoint for LanDevices.
	DefaultEndpoint = "https://auth.lincube.top"
	// DefaultAppID is the public Native App client ID (no client secret; uses PKCE S256).
	DefaultAppID = "6534jktc12qwmxc4lzr8l"
	// DefaultRedirectURI is the loopback callback registered for native desktop Logto PKCE login.
	DefaultRedirectURI = "http://127.0.0.1:18492/callback"
	// DefaultPostLogoutURI is the registered post sign-out redirect URI.
	DefaultPostLogoutURI = "http://127.0.0.1:18492/logout"
)

// DefaultScopes lists the OIDC scopes requested from Logto for LanDevices desktop sessions.
var DefaultScopes = []string{"openid", "profile", "email", "offline_access"}

// State describes the current account lifecycle state.
type State string

const (
	StateUnconfigured State = "unconfigured"
	StateSignedOut    State = "signed_out"
	StateSigningIn    State = "signing_in"
	StateSignedIn     State = "signed_in"
	StateError        State = "error"
)

var (
	// ErrNotConfigured is returned when Logto endpoint or app ID has not been supplied yet.
	ErrNotConfigured = errors.New("尚未配置认证服务地址或应用标识")
	// ErrOIDCPending is returned by the stub adapter until the real PKCE browser flow is wired.
	ErrOIDCPending = errors.New("账号配置已就绪，待接入登录回调")
	// ErrNotSignedIn is returned when a session token is requested while signed out.
	ErrNotSignedIn = errors.New("当前尚未登录")
)

// Config holds Logto Native App OIDC parameters supplied via Settings or environment.
type Config struct {
	Endpoint    string
	AppID       string
	RedirectURI string
	Scopes      []string
	Resource    string
}

// ValidatedConfig holds normalized Logto OIDC endpoints derived from Config.
type ValidatedConfig struct {
	NormalizedEndpoint string
	DiscoveryURL       string
	AuthURL            string
	TokenURL           string
	UserInfoURL        string
	AppID              string
	RedirectURI        string
	Scopes             []string
}

// User holds basic OIDC profile claims returned by Logto.
type User struct {
	ID        string
	Username  string
	Name      string
	Email     string
	AvatarURL string
}

// Session represents an authenticated desktop account session.
type Session struct {
	User       User
	ExpiresAt  int64
	HasRefresh bool
}

// Provider defines the swappable account backend interface consumed by the UI.
type Provider interface {
	Name() string
	State() State
	Config() Config
	Configure(cfg Config) (ValidatedConfig, error)
	DiscoveryURL() string
	CurrentSession() (Session, bool)
	SignIn(ctx context.Context) (Session, error)
	SignOut(ctx context.Context) error
	Refresh(ctx context.Context) (Session, error)
}

// TokenProvider is optionally implemented by providers that can supply a signed JWT
// for authenticating same-account device discovery and P2P signaling.
type TokenProvider interface {
	EnsureToken(ctx context.Context) (string, error)
}

// ValidateConfig checks Logto Native App settings and derives standard /oidc/* endpoints.
func ValidateConfig(cfg Config) (ValidatedConfig, error) {
	rawEP := strings.TrimSpace(cfg.Endpoint)
	if rawEP == "" {
		return ValidatedConfig{}, errors.New("请填写 Logto 域名地址（例如 https://auth.example.com）")
	}
	u, err := url.Parse(rawEP)
	if err != nil || u.Host == "" {
		return ValidatedConfig{}, errors.New("认证服务地址格式无效")
	}
	isLocal := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && isLocal) {
		return ValidatedConfig{}, errors.New("认证服务地址必须使用 HTTPS（本机调试可使用 localhost）")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return ValidatedConfig{}, errors.New("认证服务地址不要包含查询参数或锚点")
	}
	base := strings.TrimRight(u.String(), "/")

	appID := strings.TrimSpace(cfg.AppID)
	if appID == "" {
		return ValidatedConfig{}, errors.New("请填写应用标识 (App ID)")
	}

	redirect := strings.TrimSpace(cfg.RedirectURI)
	if redirect == "" {
		redirect = DefaultRedirectURI
	}
	ru, err := url.Parse(redirect)
	if err != nil || ru.Scheme == "" {
		return ValidatedConfig{}, errors.New("回调地址格式无效")
	}
	if ru.Scheme == "http" || ru.Scheme == "https" {
		if ru.Hostname() != "127.0.0.1" && ru.Hostname() != "localhost" && ru.Hostname() != "::1" {
			return ValidatedConfig{}, errors.New("桌面端 HTTP 回调仅支持本机回环地址（127.0.0.1 / localhost）")
		}
	}

	scopes := slices.Clone(cfg.Scopes)
	if len(scopes) == 0 {
		scopes = slices.Clone(DefaultScopes)
	}
	return ValidatedConfig{
		NormalizedEndpoint: base,
		DiscoveryURL:       base + "/oidc/.well-known/openid-configuration",
		AuthURL:            base + "/oidc/auth",
		TokenURL:           base + "/oidc/token",
		UserInfoURL:        base + "/oidc/me",
		AppID:              appID,
		RedirectURI:        redirect,
		Scopes:             scopes,
	}, nil
}

// LogtoStub implements Provider as an honest configuration/state layer before real OIDC PKCE wiring.
type LogtoStub struct {
	cfg       Config
	validated *ValidatedConfig
	state     State
}

// NewLogtoStub creates an unconfigured Logto provider ready for Endpoint & App ID setup.
func NewLogtoStub() *LogtoStub {
	return &LogtoStub{
		cfg: Config{
			RedirectURI: DefaultRedirectURI,
			Scopes:      slices.Clone(DefaultScopes),
		},
		state: StateUnconfigured,
	}
}

func (l *LogtoStub) Name() string { return "Logto (OIDC)" }
func (l *LogtoStub) State() State { return l.state }
func (l *LogtoStub) Config() Config {
	out := l.cfg
	out.Scopes = slices.Clone(l.cfg.Scopes)
	return out
}

func (l *LogtoStub) DiscoveryURL() string {
	if l.validated == nil {
		return ""
	}
	return l.validated.DiscoveryURL
}

func (l *LogtoStub) Configure(cfg Config) (ValidatedConfig, error) {
	v, err := ValidateConfig(cfg)
	if err != nil {
		l.cfg = cfg
		l.validated = nil
		l.state = StateUnconfigured
		return ValidatedConfig{}, err
	}
	l.cfg = Config{
		Endpoint:    v.NormalizedEndpoint,
		AppID:       v.AppID,
		RedirectURI: v.RedirectURI,
		Scopes:      slices.Clone(v.Scopes),
		Resource:    strings.TrimSpace(cfg.Resource),
	}
	l.validated = &v
	l.state = StateSignedOut
	return v, nil
}

func (l *LogtoStub) CurrentSession() (Session, bool) { return Session{}, false }

func (l *LogtoStub) SignIn(context.Context) (Session, error) {
	if l.validated == nil {
		return Session{}, ErrNotConfigured
	}
	return Session{}, ErrOIDCPending
}

func (l *LogtoStub) SignOut(context.Context) error {
	if l.validated != nil {
		l.state = StateSignedOut
	}
	return nil
}

func (l *LogtoStub) Refresh(context.Context) (Session, error) {
	if l.validated == nil {
		return Session{}, ErrNotConfigured
	}
	return Session{}, ErrNotSignedIn
}
