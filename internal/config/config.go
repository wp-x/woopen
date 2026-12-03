package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultMaxUploadMB int64 = 10240

// Config 系统配置
type Config struct {
	Port           string   // 服务端口
	DataDir        string   // 数据目录
	AdminPassword  string   // 管理员密码
	JWTSecret      string   // JWT密钥
	SiteURL        string   // 站点URL
	TrustedProxies []string // 可信代理 CIDR/IP 列表（nil 表示不信任任何代理头）
	MaxUploadBytes int64    // 单文件最大上传字节数
}

// DefaultConfig 返回默认配置
func DefaultConfig() *Config {
	return &Config{
		Port:           getEnv("WOOPEN_PORT", "10010"),
		DataDir:        getEnv("WOOPEN_DATA_DIR", "./data"),
		AdminPassword:  getEnv("WOOPEN_ADMIN_PASSWORD", ""),
		JWTSecret:      getEnv("WOOPEN_JWT_SECRET", ""),
		SiteURL:        getEnv("WOOPEN_SITE_URL", "http://localhost:10010"),
		TrustedProxies: parseTrustedProxiesEnv(os.Getenv("WOOPEN_TRUSTED_PROXIES")),
		MaxUploadBytes: parseMaxUploadBytesEnv(os.Getenv("WOOPEN_MAX_UPLOAD_MB")),
	}
}

// DatabasePath 返回数据库文件路径
func (c *Config) DatabasePath() string {
	return filepath.Join(c.DataDir, "woopen.db")
}

// getEnv 获取环境变量，如果不存在则返回默认值
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func parseTrustedProxiesEnv(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	proxies := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			proxies = append(proxies, trimmed)
		}
	}
	if len(proxies) == 0 {
		return nil
	}
	return proxies
}

func parseMaxUploadBytesEnv(raw string) int64 {
	mb := defaultMaxUploadMB
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil && parsed > 0 {
			mb = parsed
		}
	}
	return mb * 1024 * 1024
}
