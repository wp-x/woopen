package main

import (
	"fmt"
	"log"
	"strings"
	"unicode/utf8"

	"woopen/internal/config"
	"woopen/internal/middleware"
	"woopen/internal/repository"
	"woopen/internal/webdav"
	"woopen/internal/wopan"
)

var forbiddenPlaceholderSecrets = map[string]struct{}{
	"your_secure_password":                             {},
	"replace_with_a_random_secret_at_least_32_chars":   {},
	"replace_with_a_strong_password_at_least_12_chars": {},
	"replace_with_output_of_openssl_rand_hex_32":       {},
	"改成至少12位的登录密码":                                     {},
	"改成至少32位的随机密钥":                                     {},
	"admin123":                                         {},
	"changeme":                                         {},
	"password123456":                                   {},
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// 加载并校验配置
	cfg := config.DefaultConfig()
	if err := validateSecrets(cfg); err != nil {
		return err
	}
	logStartup(cfg)

	// 设置 JWT 密钥与站点来源
	middleware.JWTSecret = cfg.JWTSecret
	middleware.SetSiteURL(cfg.SiteURL)

	// 初始化数据库（run 返回时必定执行 defer db.Close）
	db, err := repository.NewDatabase(cfg.DatabasePath())
	if err != nil {
		return fmt.Errorf("初始化数据库失败: %w", err)
	}
	defer db.Close()

	repos := initRepositories(db)

	// 从数据库同步 JWT 会话版本号
	tokenVersion := 1
	if settings, err := repos.settings.Get(); err == nil && settings != nil && settings.TokenVersion > 0 {
		tokenVersion = settings.TokenVersion
	}
	middleware.SetTokenVersion(tokenVersion)

	wopanClient := initWopanClient(repos.settings)
	davFS := webdav.NewWopanFS(wopanClient)
	h := initHandler(repos, wopanClient, cfg, davFS.InvalidateAll)
	monitorService, notifier := initMonitorService(repos, wopanClient, h)
	defer monitorService.Stop()
	maybeStartMonitor(repos.settings, monitorService)

	r := setupRouter(routeOptions{
		handler:        h,
		trustedProxies: cfg.TrustedProxies,
	})
	davHandler := newWebDAVHandler(davFS, repos.settings, h, cfg.TrustedProxies)
	return startHTTPServer(r, davHandler, cfg.Port, monitorService, notifier)
}

func validateSecrets(cfg *config.Config) error {
	if len(cfg.AdminPassword) < 12 {
		return fmt.Errorf("WOOPEN_ADMIN_PASSWORD 未配置或长度不足 12 位")
	}
	if isWeakOrPlaceholderSecret(cfg.AdminPassword) {
		return fmt.Errorf("WOOPEN_ADMIN_PASSWORD 使用了弱口令或示例占位值，请修改为强随机密码")
	}
	if len(cfg.JWTSecret) < 32 {
		return fmt.Errorf("WOOPEN_JWT_SECRET 未配置或长度不足 32 位")
	}
	if isWeakOrPlaceholderSecret(cfg.JWTSecret) {
		return fmt.Errorf("WOOPEN_JWT_SECRET 使用了低熵字符串或示例占位值，请修改为强随机密钥")
	}
	return nil
}

func isWeakOrPlaceholderSecret(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return true
	}
	lower := strings.ToLower(trimmed)
	if _, bad := forbiddenPlaceholderSecrets[lower]; bad {
		return true
	}
	if strings.HasPrefix(lower, "replace_with_") {
		return true
	}
	return allSameRune(trimmed)
}

func allSameRune(s string) bool {
	first, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return true
	}
	for _, r := range s[size:] {
		if r != first {
			return false
		}
	}
	return true
}

// initWopanClient 初始化云盘客户端
func initWopanClient(settingsRepo *repository.SettingsRepository) *wopan.Client {
	settings, err := settingsRepo.Get()
	if err != nil {
		log.Printf("获取设置失败: %v", err)
		return wopan.NewClient("")
	}

	if settings.RefreshToken == "" && settings.AccessToken == "" {
		log.Println("未配置 refresh_token 或 access_token，请在管理后台配置")
		return wopan.NewClient("")
	}

	client := wopan.NewClient(settings.RefreshToken)
	client.SetRootFolderID(settings.RootFolderID)

	// AccessToken 可选；提供后可减少首次刷新
	if settings.AccessToken != "" {
		client.SetAccessToken(settings.AccessToken)
	}

	// 设置Token更新回调
	client.SetTokenUpdateCallback(func(refreshToken, accessToken string) {
		if err := settingsRepo.UpdateToken(refreshToken, accessToken); err != nil {
			log.Printf("保存Token失败: %v", err)
		} else {
			log.Println("Token已自动更新并保存")
		}
	})

	// 初始化客户端（个人云模式）
	if err := client.Init(); err != nil {
		log.Printf("初始化云盘客户端失败: %v (请检查Token是否有效)", err)
		return client
	}

	log.Println("云盘客户端初始化成功")
	return client
}
