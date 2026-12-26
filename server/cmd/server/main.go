package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/wwiinnddyy/LanDevices/server/internal/api"
	"github.com/wwiinnddyy/LanDevices/server/internal/auth"
	"github.com/wwiinnddyy/LanDevices/server/internal/store"
	"github.com/wwiinnddyy/LanDevices/server/internal/stun"
	"github.com/wwiinnddyy/LanDevices/server/internal/webdist"
)

func envOr(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := envOr("LISTEN_ADDR", ":8080")
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	devMemory := strings.EqualFold(os.Getenv("DEV_MEMORY_STORE"), "true")
	devAuth := strings.EqualFold(os.Getenv("DEV_AUTH_MODE"), "true")

	logtoEndpoint := strings.TrimRight(envOr("LOGTO_ENDPOINT", "https://auth.lincube.top"), "/")
	logtoIssuer := envOr("LOGTO_ISSUER", logtoEndpoint+"/oidc")
	logtoJWKS := envOr("LOGTO_JWKS_URL", logtoIssuer+"/jwks")
	logtoAppID := strings.TrimSpace(os.Getenv("LOGTO_SPA_APP_ID"))
	logtoAudience := strings.TrimSpace(os.Getenv("LOGTO_API_AUDIENCE"))
	logtoNativeAppID := envOr("LOGTO_NATIVE_APP_ID", "6534jktc12qwmxc4lzr8l")
	stunBind := strings.TrimSpace(os.Getenv("STUN_ADDR"))
	stunPublic := strings.TrimSpace(os.Getenv("STUN_PUBLIC_ADDR"))
	clientVer := strings.TrimSpace(os.Getenv("CLIENT_LATEST_VERSION"))
	clientNotes := strings.TrimSpace(os.Getenv("CLIENT_RELEASE_NOTES"))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var (
		st  store.Store
		err error
	)
	if devMemory {
		log.Println("WARN: DEV_MEMORY_STORE=true — using volatile in-memory store (do not use in production)")
		st = store.NewMemoryStore()
	} else {
		if dsn == "" {
			log.Fatal("DATABASE_URL is required (or explicitly set DEV_MEMORY_STORE=true for local preview)")
		}
		st, err = store.OpenPostgres(ctx, dsn)
		if err != nil {
			log.Fatalf("open postgres: %v", err)
		}
	}
	defer st.Close()

	if devAuth {
		log.Println("WARN: DEV_AUTH_MODE=true — X-Dev-User header accepted (disable in production)")
	}
	verifier := auth.NewVerifier(logtoIssuer, logtoJWKS, logtoAudience, nil, logtoNativeAppID)
	if stunBind != "" {
		bound, sErr := stun.Serve(ctx, stunBind)
		if sErr != nil {
			log.Fatalf("start built-in STUN on %s: %v", stunBind, sErr)
		}
		log.Printf("Built-in UDP STUN responder listening on %s", bound)
		if stunPublic == "" {
			stunPublic = bound
		}
	}
	webFS, err := webdist.FS()
	if err != nil {
		log.Fatalf("load embedded webdist: %v", err)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.New(st, verifier, api.Config{
			BrandName:     "阑山设备集控",
			LogtoEndpoint: logtoEndpoint,
			LogtoAppID:    logtoAppID,
			LogtoAudience: logtoAudience,
			STUNAddr:      stunPublic,
			ClientVersion: clientVer,
			ClientNotes:   clientNotes,
			DevAuthMode:   devAuth,
			WebFS:         webFS,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      0, // Allow long-lived patrol streams (per-frame deadlines applied in patrol hub).
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("LanDevices SaaS server listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shCtx)
}
