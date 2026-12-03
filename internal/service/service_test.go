package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"woopen/internal/repository"
)

func TestNotifierSecurityAndSanitization(t *testing.T) {
	db, err := repository.NewDatabase(filepath.Join(t.TempDir(), "notify.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	logRepo := repository.NewNotificationLogRepository(db.DB())
	n := NewNotifier(logRepo)

	// 1. Server 酱³ 非法格式拦截 URL 注入
	for _, badKey := range []string{"sctp123.evil.com/x", "sctpabc", "sctp123t../foo", "SCT123/evil"} {
		if err := n.sendServerchan(badKey, "t", "m"); err == nil {
			t.Fatalf("expected error for malicious serverchan key %q", badKey)
		}
	}

	// 2. Telegram 非法 botToken 拦截
	if err := n.sendTelegram("bad/token?x=1", "123", "t", "m"); err == nil {
		t.Fatal("expected error for invalid telegram bot token")
	}

	// 3. SSRF 拦截回环、私网（RFC1918）、CGNAT（含阿里云元数据）与链路本地元数据地址（默认禁止）
	t.Setenv("WOOPEN_ALLOW_INTERNAL_WEBHOOK", "")
	for _, addr := range []string{
		"127.0.0.1:80",
		"[::1]:80",
		"169.254.169.254:80",
		"10.0.0.1:80",
		"172.16.0.1:80",
		"192.168.1.1:80",
		"100.100.100.200:80",
	} {
		if _, err := safeWebhookDialContext(context.Background(), "tcp", addr); err == nil {
			t.Fatalf("expected SSRF block for %s", addr)
		}
	}

	// 4. 开启 WOOPEN_ALLOW_INTERNAL_WEBHOOK=1 或 true 时允许本地测试服务
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"errcode":0,"code":0}`))
	}))
	defer srv.Close()

	for _, flag := range []string{"1", "true", "TRUE"} {
		t.Setenv("WOOPEN_ALLOW_INTERNAL_WEBHOOK", flag)
		if err := n.sendWebhook(srv.URL, "title", "rsp_code_8005"); err != nil {
			t.Fatalf("expected allowed internal webhook (%s) to succeed: %v", flag, err)
		}
	}

	// 4b. TestAll 错误返回必须脱敏 URL 中的密钥/Token
	t.Setenv("WOOPEN_ALLOW_INTERNAL_WEBHOOK", "")
	res := n.TestAll(NotifyConfig{
		NotifyEnabled: true,
		WebhookURL:    "http://127.0.0.1:1/hook?access_token=supersecret123",
	})
	if strings.Contains(res["webhook"], "supersecret123") {
		t.Fatalf("TestAll leaked secret in response: %q", res["webhook"])
	}

	// 5. 错误日志 URL 脱敏
	rawErr := `Post "https://api.telegram.org/bot123456:SECRET_TOKEN/sendMessage?access_token=tok123&sign=abc": timeout`
	sanitized := sanitizeNotificationError(rawErr)
	if strings.Contains(sanitized, "SECRET_TOKEN") || strings.Contains(sanitized, "tok123") || strings.Contains(sanitized, "=abc") {
		t.Fatalf("secret leaked in sanitized error: %s", sanitized)
	}
}

func TestNotifierTelegramOmitsMarkdownParseMode(t *testing.T) {
	var captured map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	n := &Notifier{
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				req.URL.Scheme = "http"
				req.URL.Host = strings.TrimPrefix(srv.URL, "http://")
				return http.DefaultTransport.RoundTrip(req)
			}),
		},
	}

	if err := n.sendTelegram("123456:ABC_def-123", "999", "告警", "错误 rsp_code: 8005"); err != nil {
		t.Fatalf("sendTelegram failed: %v", err)
	}
	if _, hasParseMode := captured["parse_mode"]; hasParseMode {
		t.Fatalf("telegram payload must not include parse_mode, got %+v", captured)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMonitorServiceStartStopResetRaceFree(t *testing.T) {
	db, err := repository.NewDatabase(filepath.Join(t.TempDir(), "monitor.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	settingsRepo := repository.NewSettingsRepository(db.DB())
	monitorRepo := repository.NewMonitorRepository(db.DB())
	notifier := NewNotifier(repository.NewNotificationLogRepository(db.DB()))
	ms := NewMonitorService(settingsRepo, monitorRepo, nil, notifier)

	ms.Start()
	ms.SetInterval(120)
	time.Sleep(20 * time.Millisecond)
	ms.Stop()

	// 快速重启验证 stopCh 参数隔离不会触发重复关闭或竞态
	ms.Start()
	ms.Stop()
	notifier.Wait()
}
