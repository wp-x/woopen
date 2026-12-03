package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"woopen/internal/config"
	"woopen/internal/handler"
	"woopen/internal/middleware"
	"woopen/internal/repository"
	"woopen/internal/service"
	"woopen/internal/webdav"
	"woopen/internal/wopan"

	"github.com/gin-gonic/gin"
	xwebdav "golang.org/x/net/webdav"
)

type repoBundle struct {
	settings     *repository.SettingsRepository
	share        *repository.ShareRepository
	accessLog    *repository.AccessLogRepository
	monitor      *repository.MonitorRepository
	notification *repository.NotificationLogRepository
}

type adminPasswordVerifier interface {
	VerifyAdminPassword(password string) bool
}

func logStartup(cfg *config.Config) {
	log.Printf("WoOpen 正在启动...")
	log.Printf("数据目录: %s", cfg.DataDir)
	log.Printf("服务端口: %s", cfg.Port)
}

func initRepositories(db *repository.Database) repoBundle {
	return repoBundle{
		settings:     repository.NewSettingsRepository(db.DB()),
		share:        repository.NewShareRepository(db.DB()),
		accessLog:    repository.NewAccessLogRepository(db.DB()),
		monitor:      repository.NewMonitorRepository(db.DB()),
		notification: repository.NewNotificationLogRepository(db.DB()),
	}
}

func initHandler(repos repoBundle, wopanClient *wopan.Client, cfg *config.Config, onCacheInvalidate func()) *handler.Handler {
	listCache := handler.NewListTTLCache(handler.DefaultListCacheTTL)
	return handler.NewHandler(handler.HandlerOptions{
		SettingsRepo:        repos.settings,
		ShareRepo:           repos.share,
		AccessLogRepo:       repos.accessLog,
		MonitorRepo:         repos.monitor,
		NotificationLogRepo: repos.notification,
		WopanClient:         wopanClient,
		AdminPassword:       cfg.AdminPassword,
		SiteURL:             cfg.SiteURL,
		MaxUploadBytes:      cfg.MaxUploadBytes,
		TrustedProxies:      cfg.TrustedProxies,
		OnCacheInvalidate:   onCacheInvalidate,
		ListCache:           listCache,
		HTTPClient:          &http.Client{Timeout: 30 * time.Second},
	})
}

func initMonitorService(repos repoBundle, wopanClient *wopan.Client, h *handler.Handler) (*service.MonitorService, *service.Notifier) {
	notifier := service.NewNotifier(repos.notification)
	monitorService := service.NewMonitorService(repos.settings, repos.monitor, wopanClient, notifier)
	h.SetMonitorService(monitorService)
	return monitorService, notifier
}

func maybeStartMonitor(settingsRepo *repository.SettingsRepository, monitorService *service.MonitorService) {
	settings, _ := settingsRepo.Get()
	if settings != nil && settings.MonitorEnabled {
		monitorService.SetInterval(settings.MonitorInterval)
		monitorService.Start()
	}
}

func setupRouter(opts routeOptions) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()
	if err := r.SetTrustedProxies(opts.trustedProxies); err != nil {
		log.Printf("配置可信代理失败: %v", err)
	}
	r.Use(middleware.CORSMiddleware())
	r.Use(middleware.SecurityHeadersMiddleware())
	registerRoutes(r, opts)
	return r
}

// webdavWriteMethods 是会修改云盘内容的方法，只读模式下一律拒绝。
var webdavWriteMethods = map[string]bool{
	"PUT": true, "DELETE": true, "MKCOL": true,
	"MOVE": true, "COPY": true, "PROPPATCH": true,
	"LOCK": true, "UNLOCK": true,
}

// contentLengthGuardBody 保护 WebDAV PUT 免受未断连短包截断覆盖原文件：
// 当 Read 到达 EOF 但实际读取字节数小于声明的 Content-Length 时立即取消上下文并返回 UnexpectedEOF。
type contentLengthGuardBody struct {
	io.ReadCloser
	expected int64
	read     int64
	cancel   context.CancelFunc
}

func (b *contentLengthGuardBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.read += int64(n)
	if err == io.EOF && b.read < b.expected {
		b.cancel()
		return n, io.ErrUnexpectedEOF
	}
	if err != nil && err != io.EOF {
		b.cancel()
	}
	return n, err
}

func newWebDAVHandler(davFS *webdav.WopanFS, settingsRepo *repository.SettingsRepository, verifier adminPasswordVerifier, trustedProxies []string) http.Handler {
	authLimiter := newWebDAVAuthLimiter()
	trustedNets := parseTrustedProxies(trustedProxies)
	dav := &xwebdav.Handler{
		Prefix:     "/dav",
		FileSystem: davFS,
		LockSystem: xwebdav.NewMemLS(),
		Logger: func(r *http.Request, err error) {
			if err != nil {
				log.Printf("[WebDAV] %s %s → error: %v", r.Method, r.URL.Path, err)
			}
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("[WebDAV] %s %s", r.Method, r.URL.RequestURI())

		fromTrustedProxy := isTrustedProxyIP(remoteClientIP(r), trustedNets)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.TLS != nil || (fromTrustedProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		// Fail-Closed：读取设置失败时直接返回 503，绝不放行或降级为默认配置
		settings, err := settingsRepo.Get()
		if err != nil || settings == nil {
			log.Printf("[WebDAV] 读取设置失败，拒绝请求: %v", err)
			http.Error(w, "Service temporarily unavailable", http.StatusServiceUnavailable)
			return
		}

		// 功能开关：关闭时整体不可用
		if !settings.WebdavEnabled {
			http.Error(w, "WebDAV disabled", http.StatusNotFound)
			return
		}

		// 所有响应都携带 DAV 能力头，让客户端识别为 WebDAV 服务
		w.Header().Set("DAV", "1, 2")
		w.Header().Set("MS-Author-Via", "DAV")

		// OPTIONS 免认证
		if r.Method == http.MethodOptions {
			dav.ServeHTTP(w, r)
			return
		}

		clientIP := extractClientIP(r, trustedNets)
		if !authLimiter.allow(clientIP) {
			w.Header().Set("Retry-After", "900")
			http.Error(w, "Too many authentication attempts", http.StatusTooManyRequests)
			return
		}

		wantUser := settings.WebdavUsername
		if wantUser == "" {
			wantUser = "admin"
		}
		if !authenticateWebDAV(w, r, wantUser, settings.WebdavPassword, verifier, trustedNets) {
			authLimiter.recordFailure(clientIP)
			return
		}
		authLimiter.reset(clientIP)

		// 只读模式拒绝一切写操作
		if settings.WebdavReadonly && webdavWriteMethods[r.Method] {
			http.Error(w, "WebDAV is read-only", http.StatusForbidden)
			return
		}

		// 挂载卡死的主因：部分客户端对根目录发起 Depth:infinity PROPFIND，
		// 会递归遍历整盘。返回 403 + finite-depth，客户端会退回 Depth:1。
		if r.Method == "PROPFIND" && strings.EqualFold(r.Header.Get("Depth"), "infinity") {
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><D:error xmlns:D="DAV:"><D:propfind-finite-depth/></D:error>`))
			return
		}

		// PUT 短包截断保护：若读到 EOF 时字节数小于 Content-Length，取消派生 ctx 防止半截文件覆盖原文件
		if r.Method == http.MethodPut && r.ContentLength >= 0 {
			putCtx, cancel := context.WithCancel(r.Context())
			defer cancel()
			r = r.WithContext(putCtx)
			r.Body = &contentLengthGuardBody{
				ReadCloser: r.Body,
				expected:   r.ContentLength,
				cancel:     cancel,
			}
		}

		// GET/HEAD 目录：x/net/webdav 对目录返回 405，但客户端期望 200
		if r.Method == http.MethodHead || r.Method == http.MethodGet {
			reqPath := strings.TrimPrefix(r.URL.Path, "/dav")
			if reqPath == "" {
				reqPath = "/"
			}
			if reqPath == "/" {
				w.Header().Set("Content-Type", "httpd/unix-directory")
				w.Header().Set("Content-Length", "0")
				w.WriteHeader(http.StatusOK)
				return
			}

			// 系统元数据临时文件（.DS_Store / .qspacesettings / ._*）直接交给内存临时表处理
			if webdav.IsEphemeralPath(reqPath) {
				dav.ServeHTTP(w, r)
				return
			}

			resolved, err := davFS.ResolvePath(r.Context(), reqPath)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					http.NotFound(w, r)
					return
				}
				http.Error(w, "WebDAV resolve failed: "+err.Error(), http.StatusBadGateway)
				return
			}

			if resolved.Info != nil && resolved.Info.IsDir {
				w.Header().Set("Content-Type", "httpd/unix-directory")
				w.Header().Set("Content-Length", "0")
				w.WriteHeader(http.StatusOK)
				return
			}

			if resolved.Info != nil {
				// 联通下载接口要求 fid，十六进制 id 会被拒绝（rsp_code 1000）。
				downloadID := webdav.DownloadIDFor(resolved.Info)
				if downloadID == "" {
					downloadID = resolved.ID
				}
				downloadURL, err := davFS.DownloadURLCtx(r.Context(), downloadID)
				if err != nil {
					http.Error(w, "WebDAV redirect failed: "+err.Error(), http.StatusBadGateway)
					return
				}
				http.Redirect(w, r, downloadURL, http.StatusTemporaryRedirect)
				return
			}
		}

		dav.ServeHTTP(w, r)
	})
}

func authenticateWebDAV(
	w http.ResponseWriter,
	r *http.Request,
	wantUser, customWebdavPass string,
	verifier adminPasswordVerifier,
	trustedNets []*net.IPNet,
) bool {
	auth := getWebDAVAuthHeader(r, trustedNets)
	if auth == "" {
		log.Printf("[WebDAV] auth missing: %s %s ua=%q", r.Method, r.URL.Path, r.UserAgent())
		davChallenge(w)
		return false
	}
	lower := strings.ToLower(auth)
	if strings.HasPrefix(lower, "bearer ") {
		token := strings.TrimSpace(auth[len("Bearer "):])
		if !middleware.ValidateToken(token) {
			log.Printf("[WebDAV] bearer invalid: %s %s ua=%q", r.Method, r.URL.Path, r.UserAgent())
			davChallenge(w)
			return false
		}
		return true
	}
	user, pass, ok := parseBasicAuth(auth)
	if !ok {
		log.Printf("[WebDAV] auth failed: malformed basic auth")
		davChallenge(w)
		return false
	}

	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(wantUser)) == 1
	var passOK bool
	if customWebdavPass == "" {
		passOK = verifier != nil && verifier.VerifyAdminPassword(pass)
	} else {
		passOK = subtle.ConstantTimeCompare([]byte(pass), []byte(customWebdavPass)) == 1
	}

	if !userOK || !passOK {
		log.Printf("[WebDAV] auth failed: user=%q", user)
		davChallenge(w)
		return false
	}
	return true
}

func getWebDAVAuthHeader(r *http.Request, trustedNets []*net.IPNet) string {
	auth := r.Header.Get("Authorization")
	if auth != "" {
		return auth
	}
	if !isTrustedProxyIP(remoteClientIP(r), trustedNets) {
		return ""
	}
	auth = r.Header.Get("X-Forwarded-Authorization")
	if auth != "" {
		return auth
	}
	return r.Header.Get("X-Original-Authorization")
}

func parseBasicAuth(auth string) (string, string, bool) {
	if !strings.HasPrefix(strings.ToLower(auth), "basic ") {
		return "", "", false
	}
	raw := strings.TrimSpace(auth[len("Basic "):])
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return "", "", false
	}
	user, pass, ok := strings.Cut(string(decoded), ":")
	if !ok {
		return "", "", false
	}
	return user, pass, true
}

func davChallenge(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Basic realm="WoOpen WebDAV"`)
	http.Error(w, "Unauthorized", http.StatusUnauthorized)
}

func startHTTPServer(
	ginEngine *gin.Engine,
	davHandler http.Handler,
	port string,
	monitorService *service.MonitorService,
	notifier *service.Notifier,
) error {
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dav" || strings.HasPrefix(r.URL.Path, "/dav/") {
			davHandler.ServeHTTP(w, r)
			return
		}
		ginEngine.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("WoOpen 启动成功! 访问: http://localhost:%s", port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-sigCtx.Done():
		log.Println("收到退出信号，正在优雅停机...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("HTTP 服务优雅关闭超时/异常: %v", err)
		}
		if monitorService != nil {
			monitorService.Stop()
		}
		if notifier != nil {
			notifier.Wait()
		}
		log.Println("WoOpen 已安全退出")
		return nil
	}
}
