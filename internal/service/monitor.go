package service

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
	"woopen/internal/model"
	"woopen/internal/repository"
	"woopen/internal/wopan"
)

// MonitorService 账号监控服务
type MonitorService struct {
	settingsRepo *repository.SettingsRepository
	monitorRepo  *repository.MonitorRepository
	wopanClient  *wopan.Client
	notifier     *Notifier

	lifecycleMu sync.Mutex // 串行化 Start/Stop，消除并发启停交错

	mu       sync.RWMutex
	running  bool
	stopCh   chan struct{}
	resetCh  chan struct{}
	doneCh   chan struct{}
	interval time.Duration

	// checkMu 串行保护定时检查、手动检查以及通知状态（lastNotified / alerted）
	checkMu      sync.Mutex
	lastNotified time.Time // 上次通知时间，避免重复通知
	alerted      bool      // 是否已触发失效告警，用于判断是否需要发送恢复通知
}

// NewMonitorService 创建监控服务
func NewMonitorService(
	settingsRepo *repository.SettingsRepository,
	monitorRepo *repository.MonitorRepository,
	wopanClient *wopan.Client,
	notifier *Notifier,
) *MonitorService {
	return &MonitorService{
		settingsRepo: settingsRepo,
		monitorRepo:  monitorRepo,
		wopanClient:  wopanClient,
		notifier:     notifier,
		interval:     5 * time.Minute, // 默认5分钟
	}
}

// Start 启动监控服务
func (m *MonitorService) Start() {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()

	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return
	}
	stopCh := make(chan struct{})
	resetCh := make(chan struct{}, 1)
	doneCh := make(chan struct{})
	m.stopCh = stopCh
	m.resetCh = resetCh
	m.doneCh = doneCh
	m.running = true
	m.mu.Unlock()

	go m.run(stopCh, resetCh, doneCh)
	log.Println("[Monitor] 账号监控服务已启动")
}

// Stop 停止监控服务并等待后台协程退出
func (m *MonitorService) Stop() {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()

	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	stopCh := m.stopCh
	doneCh := m.doneCh
	m.mu.Unlock()

	close(stopCh)
	<-doneCh

	m.mu.Lock()
	m.running = false
	m.stopCh = nil
	m.resetCh = nil
	m.doneCh = nil
	m.mu.Unlock()
	log.Println("[Monitor] 账号监控服务已停止")
}

// IsRunning 检查是否正在运行
func (m *MonitorService) IsRunning() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.running
}

// SetInterval 设置检查间隔（运行中立即唤醒定时器生效）
func (m *MonitorService) SetInterval(seconds int) {
	if seconds < 60 {
		seconds = 60 // 最小1分钟
	}
	m.mu.Lock()
	m.interval = time.Duration(seconds) * time.Second
	resetCh := m.resetCh
	running := m.running
	m.mu.Unlock()

	if running && resetCh != nil {
		select {
		case resetCh <- struct{}{}:
		default:
		}
	}
}

func (m *MonitorService) getInterval() time.Duration {
	m.mu.RLock()
	interval := m.interval
	m.mu.RUnlock()
	if interval < time.Minute {
		return time.Minute
	}
	return interval
}

// SetWopanClient 更新 WoPan 客户端
func (m *MonitorService) SetWopanClient(client *wopan.Client) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.wopanClient = client
}

// run 监控主循环
func (m *MonitorService) run(stopCh <-chan struct{}, resetCh <-chan struct{}, doneCh chan<- struct{}) {
	defer close(doneCh)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-stopCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	// 首次启动时立即检查一次
	m.checkCtx(ctx)

	timer := time.NewTimer(m.getInterval())
	defer timer.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-resetCh:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(m.getInterval())
		case <-timer.C:
			m.checkCtx(ctx)
			timer.Reset(m.getInterval())
		}
	}
}

// check 执行一次检查
func (m *MonitorService) check() {
	m.checkCtx(context.Background())
}

func (m *MonitorService) checkCtx(ctx context.Context) {
	m.checkMu.Lock()
	defer m.checkMu.Unlock()

	if ctx.Err() != nil {
		return
	}

	m.mu.RLock()
	client := m.wopanClient
	m.mu.RUnlock()

	if client == nil || !client.IsInitialized() {
		log.Println("[Monitor] 云盘客户端未初始化，跳过检查")
		return
	}

	settings, err := m.settingsRepo.Get()
	if err != nil {
		log.Printf("[Monitor] 获取设置失败: %v\n", err)
		return
	}

	if !settings.MonitorEnabled {
		return
	}

	status, err := m.monitorRepo.GetStatus()
	if err != nil {
		log.Printf("[Monitor] 获取监控状态失败: %v\n", err)
		status = &model.MonitorStatus{}
	}

	// 使用轻量级检测方式，带重试机制（统一复用 wopan.ValidateTokenWithRetry）
	checkErr := m.validateToken(ctx, client)
	if ctx.Err() != nil {
		return
	}

	now := time.Now()
	status.LastCheckAt = now

	// 构建通知配置
	notifyConfig := NotifyConfig{
		NotifyEnabled:    settings.NotifyEnabled,
		BarkURL:          settings.BarkURL,
		ServerchanKey:    settings.ServerchanKey,
		TelegramBotToken: settings.TelegramBotToken,
		TelegramChatID:   settings.TelegramChatID,
		PushplusToken:    settings.PushplusToken,
		DingtalkWebhook:  settings.DingtalkWebhook,
		WecomWebhook:     settings.WecomWebhook,
		WecomAppConfig:   settings.WecomAppConfig,
		FeishuWebhook:    settings.FeishuWebhook,
		WebhookURL:       settings.WebhookURL,
		PushdeerKey:      settings.PushdeerKey,
	}

	if checkErr != nil {
		// Token 可能失效
		status.TokenValid = false
		status.LastError = checkErr.Error()
		status.ConsecutiveFailures++

		log.Printf("[Monitor] Token 检查失败 (连续 %d 次): %v\n", status.ConsecutiveFailures, checkErr)

		// 只在连续失败3次以上才判定为真正失效，避免临时性错误误报
		// 并且间隔超过1小时才发送通知，避免重复通知
		if settings.NotifyEnabled && status.ConsecutiveFailures >= 3 && time.Since(m.lastNotified) > time.Hour {
			m.notifier.NotifyTokenInvalid(notifyConfig, checkErr.Error())
			m.lastNotified = now
			m.alerted = true
		}
	} else {
		// 仅在之前已触发过告警（或连续失败 >= 3）后恢复才发送恢复通知，避免瞬时抖动刷屏
		shouldNotifyRecovery := m.alerted || status.ConsecutiveFailures >= 3

		status.TokenValid = true
		status.LastError = ""
		status.ConsecutiveFailures = 0
		m.alerted = false

		if shouldNotifyRecovery && settings.NotifyEnabled {
			m.notifier.NotifyTokenRefreshed(notifyConfig)
			m.lastNotified = now
		}

		log.Println("[Monitor] Token 检查通过")
	}

	// 更新状态
	if err := m.monitorRepo.UpdateStatus(status); err != nil {
		log.Printf("[Monitor] 更新监控状态失败: %v\n", err)
	}
}

// validateToken 验证 Token 有效性（带有限次重试，无多余请求）
func (m *MonitorService) validateToken(ctx context.Context, client *wopan.Client) error {
	return wopan.ValidateTokenWithRetry(ctx, client)
}

// CheckNow 立即执行一次检查
func (m *MonitorService) CheckNow() (*model.MonitorStatus, error) {
	m.check()
	return m.monitorRepo.GetStatus()
}

// GetStatus 获取当前监控状态
func (m *MonitorService) GetStatus() (*model.MonitorStatus, error) {
	return m.monitorRepo.GetStatus()
}

// TestNotify 测试通知（所有已配置渠道）
func (m *MonitorService) TestNotify() (map[string]string, error) {
	settings, err := m.settingsRepo.Get()
	if err != nil {
		return nil, err
	}

	config := NotifyConfig{
		NotifyEnabled:    true, // 测试时强制启用
		BarkURL:          settings.BarkURL,
		ServerchanKey:    settings.ServerchanKey,
		TelegramBotToken: settings.TelegramBotToken,
		TelegramChatID:   settings.TelegramChatID,
		PushplusToken:    settings.PushplusToken,
		DingtalkWebhook:  settings.DingtalkWebhook,
		WecomWebhook:     settings.WecomWebhook,
		WecomAppConfig:   settings.WecomAppConfig,
		FeishuWebhook:    settings.FeishuWebhook,
		WebhookURL:       settings.WebhookURL,
		PushdeerKey:      settings.PushdeerKey,
	}

	results := m.notifier.TestAll(config)
	if len(results) == 0 {
		return nil, fmt.Errorf("未配置任何通知渠道")
	}
	return results, nil
}

// Reload 重新加载配置
func (m *MonitorService) Reload() error {
	settings, err := m.settingsRepo.Get()
	if err != nil {
		return err
	}

	m.SetInterval(settings.MonitorInterval)

	if settings.MonitorEnabled && !m.IsRunning() {
		m.Start()
	} else if !settings.MonitorEnabled && m.IsRunning() {
		m.Stop()
	}

	return nil
}
