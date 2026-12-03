package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestJWTLifecycleRevocationAndVersion(t *testing.T) {
	JWTSecret = "0123456789abcdef0123456789abcdef"
	SetTokenVersion(1)

	// forever 也必须带过期时间（按 30d 签发）
	tokForever, err := GenerateToken("forever")
	if err != nil {
		t.Fatalf("GenerateToken(forever) failed: %v", err)
	}
	claims, ok := parseJWTClaims(tokForever)
	if !ok || claims.ExpiresAt == nil || claims.ID == "" {
		t.Fatalf("expected non-nil ExpiresAt and jti, got %+v", claims)
	}
	if ttl := time.Until(claims.ExpiresAt.Time); ttl < 29*24*time.Hour || ttl > 31*24*time.Hour {
		t.Fatalf("forever ttl = %v, want ~30d", ttl)
	}

	tok24h, err := GenerateToken("24h")
	if err != nil {
		t.Fatalf("GenerateToken(24h) failed: %v", err)
	}
	if !ValidateToken(tok24h) || !ValidateToken(tokForever) {
		t.Fatal("fresh tokens should validate")
	}

	// 单点吊销 tok24h，不影响 tokForever
	RevokeToken(tok24h)
	if ValidateToken(tok24h) {
		t.Fatal("revoked token should fail validation")
	}
	if !ValidateToken(tokForever) {
		t.Fatal("non-revoked token should remain valid")
	}

	// 兼容旧版 tv=0 token（在版本 1 时有效）
	legacyToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, JWTClaims{
		TokenVersion: 0,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "woopen",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte(JWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	if !ValidateToken(legacyToken) {
		t.Fatal("legacy tv=0 token should be valid when version=1")
	}

	// 升级版本号后，所有旧版本（含 tv=0 与 tv=1）全部失效
	SetTokenVersion(2)
	defer SetTokenVersion(1)

	if ValidateToken(tokForever) {
		t.Fatal("old version token should be invalid after version bump")
	}
	if ValidateToken(legacyToken) {
		t.Fatal("legacy token should be invalid after version bump")
	}

	tokV2, err := GenerateToken("7d")
	if err != nil {
		t.Fatal(err)
	}
	if !ValidateToken(tokV2) {
		t.Fatal("new version token should be valid")
	}

	// 缺少 exp 的伪造 token 必须被拒绝
	noExpToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, JWTClaims{
		TokenVersion: 2,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: "woopen",
		},
	}).SignedString([]byte(JWTSecret))
	if err != nil {
		t.Fatal(err)
	}
	if ValidateToken(noExpToken) {
		t.Fatal("token without exp must be rejected")
	}
}

func TestCORSMiddlewareConvergence(t *testing.T) {
	gin.SetMode(gin.TestMode)
	SetAllowedOrigin("https://cloud.example.com/subpath")
	defer SetAllowedOrigin("")

	r := gin.New()
	r.Use(CORSMiddleware())
	r.GET("/api/test", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/s/abc", func(c *gin.Context) { c.Status(http.StatusOK) })

	// 匹配域名：回显 Origin
	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	req.Header.Set("Origin", "https://cloud.example.com")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://cloud.example.com" {
		t.Fatalf("matched origin got %q", got)
	}

	// 陌生域名：不返回 *
	req2 := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	req2.Header.Set("Origin", "https://evil.com")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if got := w2.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("foreign origin on /api/ should have empty ACAO, got %q", got)
	}

	// 非 /api/ 保持兼容 *
	req3 := httptest.NewRequest(http.MethodGet, "/s/abc", nil)
	req3.Header.Set("Origin", "https://other.com")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if got := w3.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("non-api route should allow *, got %q", got)
	}

	// localhost 开发模式保持兼容 *
	SetAllowedOrigin("http://localhost:10010")
	req4 := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	req4.Header.Set("Origin", "http://localhost:5173")
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)
	if got := w4.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("localhost mode should allow *, got %q", got)
	}
}
