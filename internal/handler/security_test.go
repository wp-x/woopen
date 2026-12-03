package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"woopen/internal/middleware"
	"woopen/internal/model"
	"woopen/internal/repository"

	"github.com/gin-gonic/gin"
)

func setupSecurityTestHandler(t *testing.T) (*Handler, *repository.Database, *repository.ShareRepository, *repository.SettingsRepository) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	middleware.JWTSecret = "0123456789abcdef0123456789abcdef"
	middleware.SetTokenVersion(1)

	db, err := repository.NewDatabase(filepath.Join(t.TempDir(), "handler_sec.db"))
	if err != nil {
		t.Fatalf("NewDatabase failed: %v", err)
	}
	settingsRepo := repository.NewSettingsRepository(db.DB())
	shareRepo := repository.NewShareRepository(db.DB())
	accessLogRepo := repository.NewAccessLogRepository(db.DB())

	h := NewHandler(HandlerOptions{
		SettingsRepo:   settingsRepo,
		ShareRepo:      shareRepo,
		AccessLogRepo:  accessLogRepo,
		AdminPassword:  "InitialStrongPass123!",
		SiteURL:        "https://pan.example.com",
		TrustedProxies: []string{"10.0.0.0/8"},
		ListCache:      NewListTTLCache(DefaultListCacheTTL),
		HTTPClient:     http.DefaultClient,
	})
	return h, db, shareRepo, settingsRepo
}

func TestShareCookieAuthAndIDORProtection(t *testing.T) {
	h, db, shareRepo, _ := setupSecurityTestHandler(t)
	defer db.Close()

	// 单文件分享（带密码）
	fileShare := &model.Share{
		ShareCode:  "filepass",
		TargetType: "file",
		TargetID:   "allowed-fid",
		TargetPath: "/secret.txt",
		TargetName: "secret.txt",
		Password:   "s3cr3t",
		IsActive:   true,
	}
	if err := shareRepo.Create(fileShare); err != nil {
		t.Fatal(err)
	}

	// 文件夹分享（无密码），预置授权目录树缓存
	folderShare := &model.Share{
		ShareCode:  "foldertree",
		TargetType: "folder",
		TargetID:   "share-root-dir",
		TargetPath: "/shared",
		TargetName: "shared",
		IsActive:   true,
	}
	if err := shareRepo.Create(folderShare); err != nil {
		t.Fatal(err)
	}
	h.listCache.Set(ListRequest{DirID: "share-root-dir", Page: 1, PageSize: shareListPageSize}, []*model.FileInfo{
		{ID: "sub-dir-1", Name: "sub", IsDir: true},
		{ID: "child-id-1", FID: "child-fid-1", Name: "ok.txt", IsDir: false},
	})
	h.listCache.Set(ListRequest{DirID: "sub-dir-1", Page: 1, PageSize: shareListPageSize}, []*model.FileInfo{
		{ID: "deep-id", FID: "deep-fid", Name: "deep.txt", IsDir: false},
	})

	r := gin.New()
	r.POST("/s/:code/verify", h.VerifySharePassword)
	r.GET("/s/:code/info", h.GetFilePreviewInfo)
	r.GET("/s/:code/download", h.DownloadShare)
	r.GET("/s/:code/preview", h.PreviewShare)
	r.GET("/s/:code/content", h.GetShareFileContent)
	r.GET("/s/:code/files", h.GetShareFiles)

	// 1. 未认证请求 /info 不得泄露 TargetID，必须返回 401
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/filepass/info", nil))
	if w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), "allowed-fid") {
		t.Fatalf("unauthenticated /info got status=%d body=%s", w.Code, w.Body.String())
	}

	// 2. /verify 校验成功后签发 HttpOnly SameSite=Lax Cookie
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/s/filepass/verify", strings.NewReader(`{"password":"s3cr3t"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("verify failed: %d %s", w.Code, w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly || cookies[0].Path != "/s/" {
		t.Fatalf("expected HttpOnly /s/ share cookie, got %+v", cookies)
	}
	shareCookie := cookies[0]

	// 3. 携带 Cookie 访问合法 /info 成功
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/s/filepass/info", nil)
	req.AddCookie(shareCookie)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("cookie-authed /info failed: %d %s", w.Code, w.Body.String())
	}

	// 4. [C-01] 单文件分享越权请求其他文件 ID 必须全部 403
	for _, ep := range []string{
		"/s/filepass/download?fid=other-private-fid",
		"/s/filepass/preview?fid=other-private-fid",
		"/s/filepass/content?fid=other-private-fid",
		"/s/filepass/info?file_id=other-private-fid",
	} {
		w = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, ep, nil)
		req.AddCookie(shareCookie)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("single-file IDOR on %s got %d, want 403", ep, w.Code)
		}
	}

	// 5. [C-01] 文件夹分享缺失 fid 必须返回 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/foldertree/download", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("folder share download without fid got %d, want 400", w.Code)
	}

	// 6. 文件夹分享范围核验：合法子目录与深层文件允许通过，越界 dir_id=0 或任意外部 fid 必须严格返回 403
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/foldertree/files?dir_id=sub-dir-1", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "deep.txt") {
		t.Fatalf("authorized subdir listing failed: status=%d body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/foldertree/download?fid=deep-fid", nil))
	if w.Code != http.StatusBadGateway {
		t.Fatalf("authorized deep file should pass IDOR check (and hit 502 no wopan), got %d", w.Code)
	}
	for _, evilEP := range []string{
		"/s/foldertree/files?dir_id=0",
		"/s/foldertree/files?dir_id=evil-root-0",
		"/s/foldertree/download?fid=evil-private-fid",
		"/s/foldertree/preview?fid=evil-private-fid",
		"/s/foldertree/content?fid=evil-private-fid",
	} {
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, evilEP, nil))
		if w.Code != http.StatusForbidden {
			t.Fatalf("folder-share IDOR on %s got %d, want strict 403", evilEP, w.Code)
		}
	}
}

func TestMaxDownloadsEnforcementAndConcurrencyAcrossAllEndpoints(t *testing.T) {
	h, db, shareRepo, _ := setupSecurityTestHandler(t)
	defer db.Close()

	// 1. 已耗尽额度的普通分享：Download / Preview / Content 全部必须返回 403
	exhausted := &model.Share{
		ShareCode:    "exhaust1",
		TargetType:   "file",
		TargetID:     "fid-exhaust",
		TargetPath:   "/e.txt",
		TargetName:   "e.txt",
		IsActive:     true,
		MaxDownloads: 1,
	}
	if err := shareRepo.Create(exhausted); err != nil {
		t.Fatal(err)
	}
	ok, err := shareRepo.TryConsumeDownload(exhausted.ID)
	if err != nil || !ok {
		t.Fatalf("initial consume failed: ok=%v err=%v", ok, err)
	}

	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.GET("/s/:code/download", h.DownloadShare)
	r.GET("/s/:code/preview", h.PreviewShare)
	r.GET("/s/:code/content", h.GetShareFileContent)
	r.GET("/f/:code", h.DirectLink)

	for _, ep := range []string{
		"/s/exhaust1/download",
		"/s/exhaust1/preview",
		"/s/exhaust1/content",
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		req.RemoteAddr = "198.51.100.10:1234"
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("exhausted share %s got %d, want 403", ep, w.Code)
		}
	}

	// 2. 直连分享在 directCache 命中期间仍强制原子执行 MaxDownloads=2（12 个并发不同 IP 最多 2 个 302，其余 403）
	limitedDirect := &model.Share{
		ShareCode:    "dirlim2",
		TargetType:   "file",
		TargetID:     "fid-dirlim2",
		TargetPath:   "/pic.png",
		TargetName:   "pic.png",
		IsActive:     true,
		IsDirect:     true,
		MaxDownloads: 2,
	}
	if err := shareRepo.Create(limitedDirect); err != nil {
		t.Fatal(err)
	}
	h.directCache.Set("fid-dirlim2", "https://cdn.example.com/signed-pic.png")

	const totalRequests = 12
	var okCount atomic.Int32
	var forbiddenCount atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < totalRequests; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/f/dirlim2", nil)
			req.RemoteAddr = fmt.Sprintf("198.51.100.%d:5000", idx+20)
			r.ServeHTTP(w, req)
			switch w.Code {
			case http.StatusFound:
				okCount.Add(1)
			case http.StatusForbidden:
				forbiddenCount.Add(1)
			default:
				t.Errorf("unexpected status %d for worker %d", w.Code, idx)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if okCount.Load() != 2 || forbiddenCount.Load() != totalRequests-2 {
		t.Fatalf("concurrent cached DirectLink quota mismatch: 302=%d 403=%d, want 2 and %d",
			okCount.Load(), forbiddenCount.Load(), totalRequests-2)
	}
}

func TestUpdatePasswordPersistsAndInvalidatesOldJWT(t *testing.T) {
	h, db, _, _ := setupSecurityTestHandler(t)
	defer db.Close()

	oldToken, err := middleware.GenerateToken("7d")
	if err != nil {
		t.Fatal(err)
	}
	if !middleware.ValidateToken(oldToken) {
		t.Fatal("oldToken should be valid initially")
	}

	r := gin.New()
	r.PUT("/api/settings/password", h.UpdatePassword)

	// 过短新密码应返回 400
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/settings/password",
		strings.NewReader(`{"old_password":"InitialStrongPass123!","new_password":"short"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("short password got %d, want 400", w.Code)
	}

	// 修改为强新密码
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/settings/password",
		strings.NewReader(`{"old_password":"InitialStrongPass123!","new_password":"BrandNewStrongPass456!"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("UpdatePassword failed: %d %s", w.Code, w.Body.String())
	}

	// 旧密码失效，新密码生效，旧 JWT 立刻失效
	if h.VerifyAdminPassword("InitialStrongPass123!") {
		t.Fatal("old password should no longer verify")
	}
	if !h.VerifyAdminPassword("BrandNewStrongPass456!") {
		t.Fatal("new password should verify via persisted bcrypt hash")
	}
	if middleware.ValidateToken(oldToken) {
		t.Fatal("old JWT must be invalidated after password update")
	}
}

func TestSettingsMaskClearAndMonitorClearChannelsAndQRCode(t *testing.T) {
	h, db, shareRepo, settingsRepo := setupSecurityTestHandler(t)
	defer db.Close()

	set, _ := settingsRepo.Get()
	set.RefreshToken = "refresh-1234567890-real"
	set.AccessToken = "access-1234567890-real"
	set.WebdavPassword = "dav-secret-pass"
	set.SiteLogo = "https://wrong-logo.example.com/logo.png"
	set.BarkURL = "https://api.day.app/realbark"
	set.TelegramChatID = "123456789"
	_ = settingsRepo.Update(set)

	r := gin.New()
	r.GET("/api/settings", h.GetSettings)
	r.PUT("/api/settings", h.UpdateSettings)
	r.PUT("/api/monitor/settings", h.UpdateMonitorSettings)
	r.GET("/api/shares/:id/qrcode", h.GetShareQRCode)
	r.POST("/api/shares", h.CreateShare)

	// 1. 回传掩码 token 不得覆盖原值
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/settings",
		strings.NewReader(`{"refresh_token":"refre****-real","access_token":"access****0-real","webdav_password":"****"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("UpdateSettings failed: %d", w.Code)
	}
	after, _ := settingsRepo.Get()
	if after.RefreshToken != "refresh-1234567890-real" || after.AccessToken != "access-1234567890-real" || after.WebdavPassword != "dav-secret-pass" {
		t.Fatalf("masked values overwrote real secrets: %+v", after)
	}

	// 2. 显式清空 token 和 webdav_password
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/settings",
		strings.NewReader(`{"clear_refresh_token":true,"clear_access_token":true,"clear_webdav_password":true}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("UpdateSettings clear failed: %d", w.Code)
	}
	after, _ = settingsRepo.Get()
	if after.RefreshToken != "" || after.AccessToken != "" || after.WebdavPassword != "" {
		t.Fatalf("clear flags did not clear secrets: %+v", after)
	}

	// 3. UpdateMonitorSettings 过滤掩码并支持 clear_channels（包括未脱敏的 telegram_chat_id）
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/monitor/settings",
		strings.NewReader(`{"bark_url":"http****","telegram_chat_id":"123456789","clear_channels":["telegram_chat_id"]}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("UpdateMonitorSettings failed: %d", w.Code)
	}
	after, _ = settingsRepo.Get()
	if after.BarkURL != "https://api.day.app/realbark" || after.TelegramChatID != "" {
		t.Fatalf("monitor settings mismatch: bark=%q chat=%q", after.BarkURL, after.TelegramChatID)
	}

	// 4. QRCode 使用配置的 SiteURL 而非 SiteLogo，直连文件拼 /f/，非法 ID 返回 400
	directShare := &model.Share{
		ShareCode:  "img_01",
		TargetType: "file",
		TargetID:   "fid-img",
		TargetPath: "/p.png",
		TargetName: "p.png",
		IsActive:   true,
		IsDirect:   true,
	}
	_ = shareRepo.Create(directShare)

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/shares/not-a-number/qrcode", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid share id got %d, want 400", w.Code)
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/shares/1/qrcode", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("qrcode failed: %d %s", w.Code, w.Body.String())
	}
	var qrResp struct {
		Data struct {
			ShareURL string `json:"share_url"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &qrResp)
	if qrResp.Data.ShareURL != "https://pan.example.com/f/img_01" {
		t.Fatalf("qrcode share_url = %q, want https://pan.example.com/f/img_01", qrResp.Data.ShareURL)
	}

	// 5. CreateShare 校验分享码正则和 RFC3339 过期时间
	badPayloads := []string{
		`{"share_code":"../bad","target_type":"file","target_id":"1","target_name":"a"}`,
		`{"share_code":"ab","target_type":"file","target_id":"1","target_name":"a"}`,
		`{"share_code":"good_code","target_type":"file","target_id":"1","target_name":"a","expire_at":"not-a-date"}`,
	}
	for _, body := range badPayloads {
		w = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPost, "/api/shares", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("payload %s got %d, want 400", body, w.Code)
		}
	}
}

func TestRequestBaseURLTrustedProxy(t *testing.T) {
	h, db, _, _ := setupSecurityTestHandler(t)
	defer db.Close()

	// 非可信来源伪造 X-Forwarded-Host 必须被忽略
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Request.Host = "real.example.com"
	c.Request.RemoteAddr = "203.0.113.5:12345"
	c.Request.Header.Set("X-Forwarded-Proto", "https")
	c.Request.Header.Set("X-Forwarded-Host", "evil.attacker.com")
	if got := h.requestBaseURL(c); got != "http://real.example.com" {
		t.Fatalf("untrusted X-Forwarded-* should be ignored, got %q", got)
	}

	// 可信代理网段内采信合法头，并拒绝非法协议/主机
	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c2.Request.Host = "internal:10010"
	c2.Request.RemoteAddr = "10.0.1.5:12345"
	c2.Request.Header.Set("X-Forwarded-Proto", "https")
	c2.Request.Header.Set("X-Forwarded-Host", "cdn.example.com")
	if got := h.requestBaseURL(c2); got != "https://cdn.example.com" {
		t.Fatalf("trusted proxy base URL got %q, want https://cdn.example.com", got)
	}

	c3, _ := gin.CreateTestContext(httptest.NewRecorder())
	c3.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c3.Request.Host = "internal:10010"
	c3.Request.RemoteAddr = "10.0.1.5:12345"
	c3.Request.Header.Set("X-Forwarded-Proto", "javascript")
	c3.Request.Header.Set("X-Forwarded-Host", "evil.com/path")
	if got := h.requestBaseURL(c3); got != "http://internal:10010" {
		t.Fatalf("invalid forwarded headers should be rejected, got %q", got)
	}
}
