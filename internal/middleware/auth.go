package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const maxRevokedTokens = 4096

// JWTClaims JWT声明
type JWTClaims struct {
	TokenVersion int `json:"tv,omitempty"`
	jwt.RegisteredClaims
}

// JWTSecret JWT密钥（运行时设置）
var JWTSecret string

var (
	currentTokenVersion atomic.Int64

	revokedMu     sync.RWMutex
	revokedTokens = make(map[string]time.Time)

	allowedOriginMu sync.RWMutex
	allowedOrigin   string
)

func init() {
	currentTokenVersion.Store(1)
}

// SetTokenVersion 设置当前有效 JWT 版本号（低于 1 时按 1 处理）
func SetTokenVersion(v int) {
	if v < 1 {
		v = 1
	}
	currentTokenVersion.Store(int64(v))
}

// GetTokenVersion 获取当前有效 JWT 版本号
func GetTokenVersion() int {
	v := int(currentTokenVersion.Load())
	if v < 1 {
		return 1
	}
	return v
}

// SetSiteURL 根据站点 URL 配置允许的 CORS Origin（SetAllowedOrigin 的语义化入口）
func SetSiteURL(siteURL string) {
	SetAllowedOrigin(siteURL)
}

// SetAllowedOrigin 从站点 URL 解析非 localhost 的 Origin 用于收敛 /api/ CORS 策略
func SetAllowedOrigin(siteURL string) {
	origin := normalizeAllowedOrigin(siteURL)
	allowedOriginMu.Lock()
	allowedOrigin = origin
	allowedOriginMu.Unlock()
}

func getAllowedOrigin() string {
	allowedOriginMu.RLock()
	origin := allowedOrigin
	allowedOriginMu.RUnlock()
	return origin
}

func normalizeAllowedOrigin(siteURL string) string {
	trimmed := strings.TrimSpace(siteURL)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return ""
	}
	return scheme + "://" + strings.ToLower(u.Host)
}

// GenerateToken 生成JWT Token，支持 24h | 7d | 30d（其他值含 forever 统一按 30d 签发，强制带过期时间）
func GenerateToken(expire string) (string, error) {
	jtiBytes := make([]byte, 16)
	if _, err := rand.Read(jtiBytes); err != nil {
		return "", err
	}

	now := time.Now()
	var ttl time.Duration
	switch expire {
	case "24h":
		ttl = 24 * time.Hour
	case "7d":
		ttl = 7 * 24 * time.Hour
	case "30d", "forever":
		ttl = 30 * 24 * time.Hour
	default:
		ttl = 30 * 24 * time.Hour
	}

	claims := JWTClaims{
		TokenVersion: GetTokenVersion(),
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        hex.EncodeToString(jtiBytes),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			Issuer:    "woopen",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(JWTSecret))
}

func parseJWTClaims(tokenString string) (*JWTClaims, bool) {
	token, err := jwt.ParseWithClaims(
		tokenString,
		&JWTClaims{},
		func(token *jwt.Token) (interface{}, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(JWTSecret), nil
		},
		jwt.WithIssuer("woopen"),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !token.Valid {
		return nil, false
	}
	claims, ok := token.Claims.(*JWTClaims)
	if !ok {
		return nil, false
	}
	return claims, true
}

// RevokeToken 将有效 JWT 的 jti 加入有界吊销表（容量上限 4096）
func RevokeToken(tokenString string) {
	claims, ok := parseJWTClaims(tokenString)
	if !ok || claims.ID == "" || claims.ExpiresAt == nil {
		return
	}
	now := time.Now()
	exp := claims.ExpiresAt.Time
	if !exp.After(now) {
		return
	}

	revokedMu.Lock()
	defer revokedMu.Unlock()

	for id, expiresAt := range revokedTokens {
		if !expiresAt.After(now) {
			delete(revokedTokens, id)
		}
	}
	if _, exists := revokedTokens[claims.ID]; !exists && len(revokedTokens) >= maxRevokedTokens {
		var oldestID string
		var oldestExp time.Time
		for id, expiresAt := range revokedTokens {
			if oldestID == "" || expiresAt.Before(oldestExp) {
				oldestID = id
				oldestExp = expiresAt
			}
		}
		if oldestID != "" {
			delete(revokedTokens, oldestID)
		}
	}
	revokedTokens[claims.ID] = exp
}

func isTokenRevoked(jti string) bool {
	if jti == "" {
		return false
	}
	now := time.Now()
	revokedMu.RLock()
	exp, ok := revokedTokens[jti]
	revokedMu.RUnlock()
	if !ok {
		return false
	}
	if !exp.After(now) {
		revokedMu.Lock()
		if cur, exists := revokedTokens[jti]; exists && !cur.After(now) {
			delete(revokedTokens, jti)
		}
		revokedMu.Unlock()
		return false
	}
	return true
}

// ValidateToken 验证JWT Token（含签发方、过期时间、会话版本号及吊销列表校验）
func ValidateToken(tokenString string) bool {
	claims, ok := parseJWTClaims(tokenString)
	if !ok {
		return false
	}
	claimVer := claims.TokenVersion
	if claimVer == 0 {
		claimVer = 1
	}
	if claimVer != GetTokenVersion() {
		return false
	}
	if isTokenRevoked(claims.ID) {
		return false
	}
	return true
}

// AuthMiddleware JWT认证中间件
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 从Header获取Token
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    401,
				"message": "未授权访问",
			})
			c.Abort()
			return
		}

		// 解析Bearer Token
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    401,
				"message": "授权格式错误",
			})
			c.Abort()
			return
		}

		// 验证Token
		if !ValidateToken(parts[1]) {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    401,
				"message": "Token无效或已过期",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// CORSMiddleware CORS中间件
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		allowed := getAllowedOrigin()
		path := c.Request.URL.Path
		isAPI := strings.HasPrefix(path, "/api/") || path == "/api"

		if allowed != "" && isAPI {
			origin := c.GetHeader("Origin")
			if origin != "" && strings.EqualFold(origin, allowed) {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
			}
		} else {
			c.Header("Access-Control-Allow-Origin", "*")
		}

		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Share-Password")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

// SecurityHeadersMiddleware 为公开和管理端响应统一增加基础安全头。
func SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "SAMEORIGIN")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Permissions-Policy", "camera=(), geolocation=(), microphone=()")
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}
