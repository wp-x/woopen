package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"woopen/internal/config"
	"woopen/internal/handler"
	"woopen/internal/middleware"
	"woopen/internal/repository"
	"woopen/internal/webdav"
	"woopen/internal/wopan"

	"github.com/gin-gonic/gin"
)

func TestValidateSecrets(t *testing.T) {
	strongJWT := "k9X#mP2qR7vL4nW8zB3cF6hJ1tY5uA0e"
	strongPass := "S3cur3#AdminPass!"

	if err := validateSecrets(&config.Config{AdminPassword: strongPass, JWTSecret: strongJWT}); err != nil {
		t.Fatalf("strong secrets should pass: %v", err)
	}

	badCases := []struct {
		name string
		cfg  config.Config
	}{
		{"short pass", config.Config{AdminPassword: "short", JWTSecret: strongJWT}},
		{"placeholder pass", config.Config{AdminPassword: "YOUR_SECURE_PASSWORD", JWTSecret: strongJWT}},
		{"env example pass", config.Config{AdminPassword: "replace_with_a_strong_password_at_least_12_chars", JWTSecret: strongJWT}},
		{"readme zh pass", config.Config{AdminPassword: "改成至少12位的登录密码", JWTSecret: strongJWT}},
		{"password123456", config.Config{AdminPassword: "Password123456", JWTSecret: strongJWT}},
		{"low entropy pass", config.Config{AdminPassword: "aaaaaaaaaaaa", JWTSecret: strongJWT}},
		{"short jwt", config.Config{AdminPassword: strongPass, JWTSecret: "too_short"}},
		{"placeholder jwt", config.Config{AdminPassword: strongPass, JWTSecret: "replace_with_a_random_secret_at_least_32_chars"}},
		{"env example jwt", config.Config{AdminPassword: strongPass, JWTSecret: "replace_with_output_of_openssl_rand_hex_32"}},
		{"replace_with prefix jwt", config.Config{AdminPassword: strongPass, JWTSecret: "replace_with_any_custom_example_secret_string"}},
		{"low entropy jwt", config.Config{AdminPassword: strongPass, JWTSecret: strings.Repeat("z", 32)}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateSecrets(&tc.cfg); err == nil {
				t.Fatalf("case %s should be rejected", tc.name)
			}
		})
	}
}

func TestExtractClientIPAndWebDAVAuthHeadersTrustBoundary(t *testing.T) {
	trusted := parseTrustedProxies([]string{"10.0.0.0/8"})

	// 非可信来源伪造 XFF 和 X-Forwarded-Authorization 必须被忽略
	reqUntrusted := httptest.NewRequest(http.MethodGet, "/dav/", nil)
	reqUntrusted.RemoteAddr = "198.51.100.20:4444"
	reqUntrusted.Header.Set("X-Forwarded-For", "1.2.3.4")
	reqUntrusted.Header.Set("X-Forwarded-Authorization", "Bearer spoofed")
	if got := extractClientIP(reqUntrusted, trusted); got != "198.51.100.20" {
		t.Fatalf("untrusted peer IP = %q, want 198.51.100.20", got)
	}
	if got := getWebDAVAuthHeader(reqUntrusted, trusted); got != "" {
		t.Fatalf("untrusted X-Forwarded-Authorization should be ignored, got %q", got)
	}

	// 可信代理来源采信最右非可信 IP 与转发认证头
	reqTrusted := httptest.NewRequest(http.MethodGet, "/dav/", nil)
	reqTrusted.RemoteAddr = "10.0.0.2:4444"
	reqTrusted.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	reqTrusted.Header.Set("X-Forwarded-Authorization", "Basic YWRtaW46cGFzcw==")
	if got := extractClientIP(reqTrusted, trusted); got != "203.0.113.9" {
		t.Fatalf("trusted peer IP = %q, want 203.0.113.9", got)
	}
	if got := getWebDAVAuthHeader(reqTrusted, trusted); got != "Basic YWRtaW46cGFzcw==" {
		t.Fatalf("trusted forwarded auth header = %q", got)
	}
}

func TestWebDAVFailClosedHeadersAndDefaultAdminPassword(t *testing.T) {
	db, err := repository.NewDatabase(filepath.Join(t.TempDir(), "dav.db"))
	if err != nil {
		t.Fatal(err)
	}
	settingsRepo := repository.NewSettingsRepository(db.DB())
	wopanClient := wopan.NewClient("")
	davFS := webdav.NewWopanFS(wopanClient)

	h := handler.NewHandler(handler.HandlerOptions{
		SettingsRepo:  settingsRepo,
		AdminPassword: "StrongAdminPassword123!",
		ListCache:     handler.NewListTTLCache(handler.DefaultListCacheTTL),
		HTTPClient:    http.DefaultClient,
	})
	davHandler := newWebDAVHandler(davFS, settingsRepo, h, []string{"10.0.0.0/8"})

	// 1. 正常请求携带安全头与 HSTS（可信代理 HTTPS）并使用管理员密码认证成功
	req := httptest.NewRequest(http.MethodGet, "/dav/", nil)
	req.RemoteAddr = "10.0.0.5:1234"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("admin:StrongAdminPassword123!")))
	w := httptest.NewRecorder()
	davHandler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("WebDAV root GET failed: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing X-Content-Type-Options: nosniff on /dav")
	}
	if w.Header().Get("Strict-Transport-Security") == "" {
		t.Fatal("missing Strict-Transport-Security on HTTPS /dav")
	}

	// 2. Fail-Closed：数据库不可用且缓存未命中时必须返回 503，绝不放行
	closedDB, err := repository.NewDatabase(filepath.Join(t.TempDir(), "closed.db"))
	if err != nil {
		t.Fatal(err)
	}
	closedRepo := repository.NewSettingsRepository(closedDB.DB())
	_ = closedDB.Close()

	failClosedHandler := newWebDAVHandler(davFS, closedRepo, h, nil)
	w2 := httptest.NewRecorder()
	failClosedHandler.ServeHTTP(w2, httptest.NewRequest(http.MethodOptions, "/dav/", nil))
	if w2.Code != http.StatusServiceUnavailable {
		t.Fatalf("DB failure should fail-closed with 503, got %d", w2.Code)
	}
	_ = db.Close()
}

func TestContentLengthGuardBodyCancelsOnShortRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	guard := &contentLengthGuardBody{
		ReadCloser: &nopCloserReader{bytes.NewReader([]byte("short"))},
		expected:   100,
		cancel:     cancel,
	}
	buf := make([]byte, 32)
	_, _ = guard.Read(buf)
	_, err := guard.Read(buf)
	if err == nil {
		t.Fatal("expected ErrUnexpectedEOF on truncated body")
	}
	if ctx.Err() == nil {
		t.Fatal("expected derived context to be cancelled on short PUT body")
	}
}

type nopCloserReader struct{ *bytes.Reader }

func (n *nopCloserReader) Close() error { return nil }

func TestRoutesLogoutRevokesTokenAndNoRouteHandling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	middleware.JWTSecret = "0123456789abcdef0123456789abcdef"
	middleware.SetTokenVersion(1)

	db, err := repository.NewDatabase(filepath.Join(t.TempDir(), "routes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repos := initRepositories(db)
	h := handler.NewHandler(handler.HandlerOptions{
		SettingsRepo:  repos.settings,
		ShareRepo:     repos.share,
		AccessLogRepo: repos.accessLog,
		AdminPassword: "StrongAdminPassword123!",
		ListCache:     handler.NewListTTLCache(handler.DefaultListCacheTTL),
		HTTPClient:    http.DefaultClient,
	})

	distDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<html>spa</html>"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "vite.svg"), []byte("<svg/>"), 0644); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	registerPublicRoutes(r, h, distInfo{dir: distDir, exists: true})
	registerAdminRoutes(r, h)
	registerStaticRoutes(r, distInfo{dir: distDir, exists: true})

	// 1. /api/not-found 返回 404 JSON
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/does-not-exist", nil))
	if w.Code != http.StatusNotFound || !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unknown /api route got %d %s", w.Code, w.Header().Get("Content-Type"))
	}

	// 2. /vite.svg 返回真实静态文件而不是 SPA HTML
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/vite.svg", nil))
	if w.Code != http.StatusOK || w.Body.String() != "<svg/>" {
		t.Fatalf("/vite.svg got %d %q", w.Code, w.Body.String())
	}

	// 3. POST /api/auth/logout 吊销当前 JWT
	tok, err := middleware.GenerateToken("24h")
	if err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("logout failed: %d", w.Code)
	}
	if middleware.ValidateToken(tok) {
		t.Fatal("token must be revoked after /api/auth/logout")
	}

	// 4. devModeHTML 不得泄露 admin123
	if strings.Contains(devModeHTML(), "admin123") {
		t.Fatal("devModeHTML must not contain misleading admin123")
	}
}
