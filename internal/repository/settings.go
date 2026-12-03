package repository

import (
	"database/sql"
	"sync"
	"time"
	"woopen/internal/model"
)

const settingsCacheTTL = 5 * time.Second

// SettingsRepository 设置仓库
type SettingsRepository struct {
	db       *sql.DB
	cacheMu  sync.RWMutex
	cached   *model.Settings
	cachedAt time.Time
	gen      uint64
}

// NewSettingsRepository 创建设置仓库
func NewSettingsRepository(db *sql.DB) *SettingsRepository {
	return &SettingsRepository{db: db}
}

func (r *SettingsRepository) invalidateCache() {
	r.cacheMu.Lock()
	r.gen++
	r.cached = nil
	r.cachedAt = time.Time{}
	r.cacheMu.Unlock()
}

// Get 获取设置（带 5 秒进程内缓存，返回独立副本防止调用方篡改缓存）
func (r *SettingsRepository) Get() (*model.Settings, error) {
	r.cacheMu.RLock()
	if r.cached != nil && time.Since(r.cachedAt) < settingsCacheTTL {
		cp := *r.cached
		r.cacheMu.RUnlock()
		return &cp, nil
	}
	gen := r.gen
	r.cacheMu.RUnlock()

	var settings model.Settings
	var accessToken, loginTitle, loginAvatar, loginRoleTag, loginLevelTag, loginSystemName, shareFooter sql.NullString
	var loginUsername sql.NullString
	var monitorEnabled, notifyEnabled sql.NullBool
	var monitorInterval sql.NullInt64
	var barkURL, serverchanKey, telegramBotToken, telegramChatID, pushplusToken, dingtalkWebhook, wecomWebhook sql.NullString
	var wecomAppConfig, feishuWebhook, webhookURL, pushdeerKey sql.NullString
	var defaultNotifyChannel sql.NullString
	var directRefererWhitelist sql.NullString
	var directAllowEmptyReferer, directRejectPlaceholder sql.NullBool
	var directRateLimit sql.NullInt64
	var webdavEnabled, webdavReadonly sql.NullBool
	var webdavUsername, webdavPassword sql.NullString
	var adminPasswordHash sql.NullString
	var tokenVersion sql.NullInt64
	err := r.db.QueryRow(`
		SELECT id, refresh_token, COALESCE(access_token, '') as access_token, root_folder_id, site_title, site_logo,
			   COALESCE(login_title, 'WoOpen_Auth_v10.exe') as login_title,
			   COALESCE(login_avatar, '💀') as login_avatar,
			   COALESCE(login_role_tag, 'ROLE: ADMIN') as login_role_tag,
			   COALESCE(login_level_tag, 'LEVEL: 99') as login_level_tag,
			   COALESCE(login_system_name, 'WOOPEN CLOUD SYSTEM') as login_system_name,
			   COALESCE(share_footer, 'Powered by WOOPEN_OS // BRUTAL_EDITION') as share_footer,
			   COALESCE(monitor_enabled, 0) as monitor_enabled,
			   COALESCE(monitor_interval, 300) as monitor_interval,
			   COALESCE(notify_enabled, 0) as notify_enabled,
			   COALESCE(default_notify_channel, 'bark') as default_notify_channel,
			   COALESCE(bark_url, '') as bark_url,
			   COALESCE(serverchan_key, '') as serverchan_key,
			   COALESCE(telegram_bot_token, '') as telegram_bot_token,
			   COALESCE(telegram_chat_id, '') as telegram_chat_id,
			   COALESCE(pushplus_token, '') as pushplus_token,
			   COALESCE(dingtalk_webhook, '') as dingtalk_webhook,
			   COALESCE(wecom_webhook, '') as wecom_webhook,
			   COALESCE(wecom_app_config, '') as wecom_app_config,
			   COALESCE(feishu_webhook, '') as feishu_webhook,
			   COALESCE(webhook_url, '') as webhook_url,
			   COALESCE(pushdeer_key, '') as pushdeer_key,
			   COALESCE(direct_referer_whitelist, '') as direct_referer_whitelist,
			   COALESCE(direct_allow_empty_referer, 1) as direct_allow_empty_referer,
			   COALESCE(direct_rate_limit, 60) as direct_rate_limit,
			   COALESCE(direct_reject_placeholder, 1) as direct_reject_placeholder,
			   COALESCE(webdav_enabled, 1) as webdav_enabled,
			   COALESCE(webdav_username, 'admin') as webdav_username,
			   COALESCE(webdav_password, '') as webdav_password,
			   COALESCE(webdav_readonly, 0) as webdav_readonly,
			   COALESCE(login_username, 'Administrator') as login_username,
			   COALESCE(admin_password_hash, '') as admin_password_hash,
			   COALESCE(token_version, 1) as token_version
		FROM settings WHERE id = 1
	`).Scan(
		&settings.ID,
		&settings.RefreshToken,
		&accessToken,
		&settings.RootFolderID,
		&settings.SiteTitle,
		&settings.SiteLogo,
		&loginTitle,
		&loginAvatar,
		&loginRoleTag,
		&loginLevelTag,
		&loginSystemName,
		&shareFooter,
		&monitorEnabled,
		&monitorInterval,
		&notifyEnabled,
		&defaultNotifyChannel,
		&barkURL,
		&serverchanKey,
		&telegramBotToken,
		&telegramChatID,
		&pushplusToken,
		&dingtalkWebhook,
		&wecomWebhook,
		&wecomAppConfig,
		&feishuWebhook,
		&webhookURL,
		&pushdeerKey,
		&directRefererWhitelist,
		&directAllowEmptyReferer,
		&directRateLimit,
		&directRejectPlaceholder,
		&webdavEnabled,
		&webdavUsername,
		&webdavPassword,
		&webdavReadonly,
		&loginUsername,
		&adminPasswordHash,
		&tokenVersion,
	)
	if err != nil {
		return nil, err
	}
	if accessToken.Valid {
		settings.AccessToken = accessToken.String
	}
	if loginTitle.Valid {
		settings.LoginTitle = loginTitle.String
	}
	if loginAvatar.Valid {
		settings.LoginAvatar = loginAvatar.String
	}
	if loginRoleTag.Valid {
		settings.LoginRoleTag = loginRoleTag.String
	}
	if loginLevelTag.Valid {
		settings.LoginLevelTag = loginLevelTag.String
	}
	if loginSystemName.Valid {
		settings.LoginSystemName = loginSystemName.String
	}
	if shareFooter.Valid {
		settings.ShareFooter = shareFooter.String
	}
	if monitorEnabled.Valid {
		settings.MonitorEnabled = monitorEnabled.Bool
	}
	if monitorInterval.Valid {
		settings.MonitorInterval = int(monitorInterval.Int64)
	} else {
		settings.MonitorInterval = 300 // 默认5分钟
	}
	if notifyEnabled.Valid {
		settings.NotifyEnabled = notifyEnabled.Bool
	}
	if defaultNotifyChannel.Valid && defaultNotifyChannel.String != "" {
		settings.DefaultNotifyChannel = defaultNotifyChannel.String
	} else {
		settings.DefaultNotifyChannel = "bark" // 默认 bark
	}
	if barkURL.Valid {
		settings.BarkURL = barkURL.String
	}
	if serverchanKey.Valid {
		settings.ServerchanKey = serverchanKey.String
	}
	if telegramBotToken.Valid {
		settings.TelegramBotToken = telegramBotToken.String
	}
	if telegramChatID.Valid {
		settings.TelegramChatID = telegramChatID.String
	}
	if pushplusToken.Valid {
		settings.PushplusToken = pushplusToken.String
	}
	if dingtalkWebhook.Valid {
		settings.DingtalkWebhook = dingtalkWebhook.String
	}
	if wecomWebhook.Valid {
		settings.WecomWebhook = wecomWebhook.String
	}
	if wecomAppConfig.Valid {
		settings.WecomAppConfig = wecomAppConfig.String
	}
	if feishuWebhook.Valid {
		settings.FeishuWebhook = feishuWebhook.String
	}
	if webhookURL.Valid {
		settings.WebhookURL = webhookURL.String
	}
	if pushdeerKey.Valid {
		settings.PushdeerKey = pushdeerKey.String
	}
	if directRefererWhitelist.Valid {
		settings.DirectRefererWhitelist = directRefererWhitelist.String
	}
	if directAllowEmptyReferer.Valid {
		settings.DirectAllowEmptyReferer = directAllowEmptyReferer.Bool
	} else {
		settings.DirectAllowEmptyReferer = true
	}
	if directRateLimit.Valid {
		settings.DirectRateLimit = int(directRateLimit.Int64)
	} else {
		settings.DirectRateLimit = 60
	}
	if directRejectPlaceholder.Valid {
		settings.DirectRejectPlaceholder = directRejectPlaceholder.Bool
	} else {
		settings.DirectRejectPlaceholder = true
	}
	if webdavEnabled.Valid {
		settings.WebdavEnabled = webdavEnabled.Bool
	} else {
		settings.WebdavEnabled = true
	}
	if webdavUsername.Valid && webdavUsername.String != "" {
		settings.WebdavUsername = webdavUsername.String
	} else {
		settings.WebdavUsername = "admin"
	}
	if webdavPassword.Valid {
		settings.WebdavPassword = webdavPassword.String
	}
	if webdavReadonly.Valid {
		settings.WebdavReadonly = webdavReadonly.Bool
	}
	if loginUsername.Valid && loginUsername.String != "" {
		settings.LoginUsername = loginUsername.String
	} else {
		settings.LoginUsername = "Administrator"
	}
	if adminPasswordHash.Valid {
		settings.AdminPasswordHash = adminPasswordHash.String
	}
	if tokenVersion.Valid && tokenVersion.Int64 > 0 {
		settings.TokenVersion = int(tokenVersion.Int64)
	} else {
		settings.TokenVersion = 1
	}

	cp := settings
	r.cacheMu.Lock()
	if r.gen == gen {
		r.cached = &cp
		r.cachedAt = time.Now()
	}
	r.cacheMu.Unlock()

	return &settings, nil
}

// Update 更新设置
func (r *SettingsRepository) Update(settings *model.Settings) error {
	_, err := r.db.Exec(`
		UPDATE settings SET
			refresh_token = ?,
			access_token = ?,
			root_folder_id = ?,
			site_title = ?,
			site_logo = ?,
			login_username = ?,
			login_title = ?,
			login_avatar = ?,
			login_role_tag = ?,
			login_level_tag = ?,
			login_system_name = ?,
			share_footer = ?,
			monitor_enabled = ?,
			monitor_interval = ?,
			notify_enabled = ?,
			default_notify_channel = ?,
			bark_url = ?,
			serverchan_key = ?,
			telegram_bot_token = ?,
			telegram_chat_id = ?,
			pushplus_token = ?,
			dingtalk_webhook = ?,
			wecom_webhook = ?,
			wecom_app_config = ?,
			feishu_webhook = ?,
			webhook_url = ?,
			pushdeer_key = ?,
			direct_referer_whitelist = ?,
			direct_allow_empty_referer = ?,
			direct_rate_limit = ?,
			direct_reject_placeholder = ?,
			webdav_enabled = ?,
			webdav_username = ?,
			webdav_password = ?,
			webdav_readonly = ?,
			updated_at = ?
		WHERE id = 1
	`,
		settings.RefreshToken,
		settings.AccessToken,
		settings.RootFolderID,
		settings.SiteTitle,
		settings.SiteLogo,
		settings.LoginUsername,
		settings.LoginTitle,
		settings.LoginAvatar,
		settings.LoginRoleTag,
		settings.LoginLevelTag,
		settings.LoginSystemName,
		settings.ShareFooter,
		settings.MonitorEnabled,
		settings.MonitorInterval,
		settings.NotifyEnabled,
		settings.DefaultNotifyChannel,
		settings.BarkURL,
		settings.ServerchanKey,
		settings.TelegramBotToken,
		settings.TelegramChatID,
		settings.PushplusToken,
		settings.DingtalkWebhook,
		settings.WecomWebhook,
		settings.WecomAppConfig,
		settings.FeishuWebhook,
		settings.WebhookURL,
		settings.PushdeerKey,
		settings.DirectRefererWhitelist,
		settings.DirectAllowEmptyReferer,
		settings.DirectRateLimit,
		settings.DirectRejectPlaceholder,
		settings.WebdavEnabled,
		settings.WebdavUsername,
		settings.WebdavPassword,
		settings.WebdavReadonly,
		time.Now(),
	)
	if err == nil {
		r.invalidateCache()
	}
	return err
}

// UpdateToken 更新Token
func (r *SettingsRepository) UpdateToken(refreshToken, accessToken string) error {
	_, err := r.db.Exec(`
		UPDATE settings SET 
			refresh_token = ?,
			access_token = ?,
			updated_at = ?
		WHERE id = 1
	`, refreshToken, accessToken, time.Now())
	if err == nil {
		r.invalidateCache()
	}
	return err
}

// UpdateAdminPassword 持久化管理员密码 bcrypt 哈希并递增 token_version 以吊销所有旧会话
func (r *SettingsRepository) UpdateAdminPassword(bcryptHash string) (int, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.Exec(`
		UPDATE settings SET
			admin_password_hash = ?,
			token_version = COALESCE(token_version, 1) + 1,
			updated_at = ?
		WHERE id = 1
	`, bcryptHash, time.Now()); err != nil {
		return 0, err
	}

	var newVersion int
	if err := tx.QueryRow(`SELECT COALESCE(token_version, 1) FROM settings WHERE id = 1`).Scan(&newVersion); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	r.invalidateCache()
	return newVersion, nil
}

// GetAccessToken 获取AccessToken
func (r *SettingsRepository) GetAccessToken() (string, error) {
	var accessToken sql.NullString
	err := r.db.QueryRow(`SELECT access_token FROM settings WHERE id = 1`).Scan(&accessToken)
	if accessToken.Valid {
		return accessToken.String, err
	}
	return "", err
}
