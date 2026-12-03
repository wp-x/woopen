package handler

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"log"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"woopen/internal/middleware"
	"woopen/internal/model"
	"woopen/internal/repository"
	"woopen/internal/wopan"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const (
	defaultMaxUploadBytes     int64 = 10240 * 1024 * 1024
	maxConcurrentUploads            = 3
	maxUploadIDLength               = 64
	minAdminPasswordLength          = 12
)

var reShareCode = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,64}$`)

// MonitorServiceInterface 监控服务接口
type MonitorServiceInterface interface {
	Start()
	Stop()
	IsRunning() bool
	SetInterval(seconds int)
	SetWopanClient(client *wopan.Client)
	CheckNow() (*model.MonitorStatus, error)
	GetStatus() (*model.MonitorStatus, error)
	TestNotify() (map[string]string, error)
	Reload() error
}

// Handler HTTP处理器
type Handler struct {
	settingsRepo        *repository.SettingsRepository
	shareRepo           *repository.ShareRepository
	accessLogRepo       *repository.AccessLogRepository
	monitorRepo         *repository.MonitorRepository
	notificationLogRepo *repository.NotificationLogRepository
	wopanClient         *wopan.Client
	adminMu             sync.RWMutex
	adminPassword       string
	siteURL             string
	maxUploadBytes      int64
	trustedNets         []*net.IPNet
	onCacheInvalidate   func()
	monitorService      MonitorServiceInterface
	listCache           ListCache
	httpClient          HTTPDoer
	directCache         DirectURLCache
	directLimiter       *directRateLimiter
	loginLimiter        *loginFailureLimiter
	shareLimiter        *sharePasswordLimiter
	shareScope          *shareScopeCache
	quotaMu             sync.Mutex
	quotaDeduper        *downloadQuotaDeduper
	uploadSem           chan struct{}

	// uploadProgress holds best-effort server-side upload progress keyed by upload_id.
	// Used by the admin UI polling endpoint to show real progress during Upload2C.
	uploadProgress sync.Map
}

// HandlerOptions 构建 Handler 的依赖
type HandlerOptions struct {
	SettingsRepo        *repository.SettingsRepository
	ShareRepo           *repository.ShareRepository
	AccessLogRepo       *repository.AccessLogRepository
	MonitorRepo         *repository.MonitorRepository
	NotificationLogRepo *repository.NotificationLogRepository
	WopanClient         *wopan.Client
	AdminPassword       string
	SiteURL             string
	MaxUploadBytes      int64
	TrustedProxies      []string
	OnCacheInvalidate   func()
	ListCache           ListCache
	HTTPClient          HTTPDoer
}

// NewHandler 创建Handler
func NewHandler(opts HandlerOptions) *Handler {
	if opts.ListCache == nil {
		panic("list cache is required")
	}
	if opts.HTTPClient == nil {
		panic("http client is required")
	}
	maxUpload := opts.MaxUploadBytes
	if maxUpload <= 0 {
		maxUpload = defaultMaxUploadBytes
	}
	return &Handler{
		settingsRepo:        opts.SettingsRepo,
		shareRepo:           opts.ShareRepo,
		accessLogRepo:       opts.AccessLogRepo,
		monitorRepo:         opts.MonitorRepo,
		notificationLogRepo: opts.NotificationLogRepo,
		wopanClient:         opts.WopanClient,
		adminPassword:       opts.AdminPassword,
		siteURL:             opts.SiteURL,
		maxUploadBytes:      maxUpload,
		trustedNets:         parseTrustedProxies(opts.TrustedProxies),
		onCacheInvalidate:   opts.OnCacheInvalidate,
		listCache:           opts.ListCache,
		httpClient:          opts.HTTPClient,
		directCache:         NewDirectURLCache(DefaultDirectURLCacheTTL),
		directLimiter:       newDirectRateLimiter(),
		loginLimiter:        newLoginFailureLimiter(),
		shareLimiter:        newSharePasswordLimiter(),
		shareScope:          newShareScopeCache(),
		quotaDeduper:        newDownloadQuotaDeduper(),
		uploadSem:           make(chan struct{}, maxConcurrentUploads),
	}
}

func sharePasswordKey(c *gin.Context) string {
	return c.ClientIP() + "|" + c.Param("code")
}

func clampPagination(page, pageSize, defaultSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = defaultSize
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

func (h *Handler) invalidateWebDAVCache() {
	if h.onCacheInvalidate != nil {
		h.onCacheInvalidate()
	}
}

func (h *Handler) invalidateAllCaches() {
	h.listCache.InvalidateAll()
	h.directCache.InvalidateAll()
	h.shareScope.InvalidateAll()
	h.invalidateWebDAVCache()
}

// VerifyAdminPassword 校验管理员密码：优先使用数据库持久化的 bcrypt 哈希，未修改过时用常量时间比对初始密码。
func (h *Handler) VerifyAdminPassword(password string) bool {
	if h.settingsRepo != nil {
		settings, err := h.settingsRepo.Get()
		if err != nil {
			log.Printf("[Auth] 读取设置失败，拒绝认证: %v", err)
			return false
		}
		if settings != nil && settings.AdminPasswordHash != "" {
			return bcrypt.CompareHashAndPassword([]byte(settings.AdminPasswordHash), []byte(password)) == nil
		}
	}
	h.adminMu.RLock()
	expected := h.adminPassword
	h.adminMu.RUnlock()
	if expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(password), []byte(expected)) == 1
}

func (h *Handler) checkSharePasswordAttempt(c *gin.Context) bool {
	if h.shareLimiter.allow(sharePasswordKey(c)) {
		return true
	}
	c.Header("Retry-After", "900")
	c.JSON(http.StatusTooManyRequests, model.APIResponse{Code: 429, Message: "密码尝试过多，请稍后再试"})
	return false
}

func (h *Handler) recordSharePasswordFailure(c *gin.Context) {
	h.shareLimiter.recordFailure(sharePasswordKey(c))
}

func (h *Handler) resetSharePasswordFailures(c *gin.Context) {
	h.shareLimiter.reset(sharePasswordKey(c))
}

// SetMonitorService 设置监控服务
func (h *Handler) SetMonitorService(ms MonitorServiceInterface) {
	h.monitorService = ms
}

// SetWopanClient 设置云盘客户端
func (h *Handler) SetWopanClient(client *wopan.Client) {
	h.wopanClient = client
}

// ===================== 公开配置 =====================

// GetSiteConfig 获取公开的站点配置（无需登录）
func (h *Handler) GetSiteConfig(c *gin.Context) {
	settings, err := h.settingsRepo.Get()
	if err != nil {
		baseURL := h.requestBaseURL(c)
		// 返回默认值
		c.JSON(http.StatusOK, model.APIResponse{
			Code:    0,
			Message: "success",
			Data: gin.H{
				"site_title":        "WoOpen",
				"login_username":    "Administrator",
				"login_title":       "WoOpen_Auth_v10.exe",
				"login_avatar":      "💀",
				"login_role_tag":    "ROLE: ADMIN",
				"login_level_tag":   "LEVEL: 99",
				"login_system_name": "WOOPEN CLOUD SYSTEM",
				"share_footer":      "Powered by WOOPEN_OS // BRUTAL_EDITION",
				// For copy/paste (WebDAV mount, share links, etc.). Prefer reverse-proxy headers.
				"site_url":   baseURL,
				"webdav_url": baseURL + "/dav/",
			},
		})
		return
	}

	baseURL := h.requestBaseURL(c)
	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"site_title":        settings.SiteTitle,
			"login_username":    settings.LoginUsername,
			"login_title":       settings.LoginTitle,
			"login_avatar":      settings.LoginAvatar,
			"login_role_tag":    settings.LoginRoleTag,
			"login_level_tag":   settings.LoginLevelTag,
			"login_system_name": settings.LoginSystemName,
			"share_footer":      settings.ShareFooter,
			"site_url":          baseURL,
			"webdav_url":        baseURL + "/dav/",
			// 账号名属凭据的一部分，不在无鉴权的公开接口暴露；WebDAV 配置从受鉴权的 GetSettings 拉取。
		},
	})
}

// ===================== 认证相关 =====================

// Login 管理员登录
func (h *Handler) Login(c *gin.Context) {
	clientIP := c.ClientIP()
	if !h.loginLimiter.allow(clientIP) {
		c.Header("Retry-After", "900")
		c.JSON(http.StatusTooManyRequests, model.APIResponse{Code: 429, Message: "登录尝试过多，请稍后再试"})
		return
	}

	var req model.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请求参数错误",
		})
		return
	}

	// 验证密码
	if !h.VerifyAdminPassword(req.Password) {
		h.loginLimiter.recordFailure(clientIP)
		c.JSON(http.StatusUnauthorized, model.APIResponse{
			Code:    401,
			Message: "密码错误",
		})
		return
	}
	h.loginLimiter.reset(clientIP)

	// 生成Token
	token, err := middleware.GenerateToken(req.Expire)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "生成Token失败",
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "登录成功",
		Data: model.LoginResponse{
			Token: token,
		},
	})
}

// GetMe 获取当前用户信息
func (h *Handler) GetMe(c *gin.Context) {
	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"role": "admin",
		},
	})
}

// ===================== 文件操作 =====================

// ListFiles 获取文件列表
func (h *Handler) ListFiles(c *gin.Context) {
	dirID := c.Query("dir_id")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "50"))
	page, pageSize = clampPagination(page, pageSize, 50)
	req := ListRequest{
		DirID:    dirID,
		Page:     page,
		PageSize: pageSize,
	}

	if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
		c.JSON(http.StatusServiceUnavailable, model.APIResponse{
			Code:    503,
			Message: "云盘客户端未初始化，请先配置Token",
		})
		return
	}

	if files, ok := h.listCache.Get(req); ok {
		c.JSON(http.StatusOK, model.APIResponse{
			Code:    0,
			Message: "success",
			Data: gin.H{
				"files": files,
				"page":  page,
			},
		})
		return
	}

	files, err := h.wopanClient.ListFilesCtx(c.Request.Context(), wopan.ListFilesOptions{
		DirID:    dirID,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: fmt.Sprintf("获取文件列表失败: %v", err),
		})
		return
	}
	h.listCache.Set(req, files)

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"files": files,
			"page":  page,
		},
	})
}

type fileOperationItem struct {
	ID    string `json:"id" binding:"required"`
	IsDir bool   `json:"is_dir"`
}

type fileOperationRequest struct {
	Items       []fileOperationItem `json:"items" binding:"required,min=1"`
	TargetDirID string              `json:"target_dir_id"`
}

type renameFileRequest struct {
	ID    string `json:"id" binding:"required"`
	IsDir bool   `json:"is_dir"`
	Name  string `json:"name" binding:"required"`
}

func (h *Handler) DeleteFiles(c *gin.Context) {
	if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
		fileOperationError(c, http.StatusServiceUnavailable, "云盘客户端未初始化，请先配置Token")
		return
	}
	var req fileOperationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fileOperationError(c, http.StatusBadRequest, "请求参数错误: "+err.Error())
		return
	}
	dirIDs, fileIDs := splitFileOperationItems(req.Items)
	if err := h.wopanClient.DeleteBatch(c.Request.Context(), dirIDs, fileIDs); err != nil {
		fileOperationError(c, http.StatusBadGateway, "删除失败: "+err.Error())
		return
	}
	h.invalidateAllCaches()
	c.JSON(http.StatusOK, model.APIResponse{Code: 0, Message: "删除成功"})
}

func (h *Handler) RenameFile(c *gin.Context) {
	if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
		fileOperationError(c, http.StatusServiceUnavailable, "云盘客户端未初始化，请先配置Token")
		return
	}
	var req renameFileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fileOperationError(c, http.StatusBadRequest, "请求参数错误: "+err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		fileOperationError(c, http.StatusBadRequest, "名称不能为空")
		return
	}
	if err := h.wopanClient.Rename(c.Request.Context(), req.IsDir, req.ID, name); err != nil {
		fileOperationError(c, http.StatusBadGateway, "重命名失败: "+err.Error())
		return
	}
	h.listCache.InvalidateAll()
	h.shareScope.InvalidateAll()
	h.invalidateWebDAVCache()
	c.JSON(http.StatusOK, model.APIResponse{Code: 0, Message: "重命名成功"})
}

func (h *Handler) MoveFiles(c *gin.Context) {
	h.handleCopyMove(c, false)
}

func (h *Handler) CopyFiles(c *gin.Context) {
	h.handleCopyMove(c, true)
}

func (h *Handler) handleCopyMove(c *gin.Context, copyMode bool) {
	if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
		fileOperationError(c, http.StatusServiceUnavailable, "云盘客户端未初始化，请先配置Token")
		return
	}
	var req fileOperationRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.TargetDirID) == "" {
		fileOperationError(c, http.StatusBadRequest, "必须提供目标目录")
		return
	}
	dirIDs, fileIDs := splitFileOperationItems(req.Items)
	var err error
	verb := "移动"
	if copyMode {
		err = h.wopanClient.CopyBatch(c.Request.Context(), dirIDs, fileIDs, req.TargetDirID)
		verb = "复制"
	} else {
		err = h.wopanClient.MoveBatch(c.Request.Context(), dirIDs, fileIDs, req.TargetDirID)
	}
	if err != nil {
		fileOperationError(c, http.StatusBadGateway, verb+"失败: "+err.Error())
		return
	}
	h.listCache.InvalidateAll()
	h.shareScope.InvalidateAll()
	h.invalidateWebDAVCache()
	c.JSON(http.StatusOK, model.APIResponse{Code: 0, Message: "操作成功"})
}

func splitFileOperationItems(items []fileOperationItem) ([]string, []string) {
	dirIDs := make([]string, 0, len(items))
	fileIDs := make([]string, 0, len(items))
	for _, item := range items {
		if item.IsDir {
			dirIDs = append(dirIDs, item.ID)
			continue
		}
		fileIDs = append(fileIDs, item.ID)
	}
	return dirIDs, fileIDs
}

func fileOperationError(c *gin.Context, status int, message string) {
	c.JSON(status, model.APIResponse{Code: status, Message: message})
}

// GetFileLink 获取文件下载直链（仅文件）
func (h *Handler) GetFileLink(c *gin.Context) {
	if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
		c.JSON(http.StatusServiceUnavailable, model.APIResponse{
			Code:    503,
			Message: "云盘客户端未初始化，请先配置Token",
		})
		return
	}
	fid := c.Query("fid")
	if fid == "" {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "缺少 fid",
		})
		return
	}

	downloadURL, err := h.wopanClient.GetDownloadURLCtx(c.Request.Context(), fid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取下载链接失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"url": downloadURL,
		},
	})
}

// UploadFile 上传文件
func (h *Handler) UploadFile(c *gin.Context) {
	if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
		c.JSON(http.StatusServiceUnavailable, model.APIResponse{
			Code:    503,
			Message: "云盘客户端未初始化，请先配置Token",
		})
		return
	}

	select {
	case h.uploadSem <- struct{}{}:
		defer func() { <-h.uploadSem }()
	default:
		c.JSON(http.StatusTooManyRequests, model.APIResponse{
			Code:    429,
			Message: "当前并发上传已达上限，请稍后再试",
		})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxUploadBytes)

	// 获取父目录ID
	parentID := c.PostForm("parent_id")

	// upload_id 由前端生成并随表单上传，用于轮询进度；为空时服务端兜底生成。
	uploadID := c.PostForm("upload_id")
	if len(uploadID) > maxUploadIDLength {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "upload_id 长度不能超过 64 位",
		})
		return
	}
	if uploadID == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err == nil {
			uploadID = hex.EncodeToString(b)
		} else {
			// 极端情况下兜底，避免空 key 覆盖。
			uploadID = fmt.Sprintf("u_%d", time.Now().UnixNano())
		}
	}

	// 获取上传的文件
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, model.APIResponse{
				Code:    413,
				Message: "上传文件超过允许的最大体积限制",
			})
			return
		}
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "获取上传文件失败: " + err.Error(),
		})
		return
	}
	defer file.Close()

	// 初始化进度条目（best-effort：仅内存态），通过 defer 保证即便 panic 也会在 2 分钟后清理
	entry := &uploadProgressEntry{}
	entry.setUploading(header.Filename, parentID, header.Size)
	h.uploadProgress.Store(uploadID, entry)
	defer func() {
		id := uploadID
		time.AfterFunc(2*time.Minute, func() {
			h.uploadProgress.Delete(id)
		})
	}()

	// 上传文件
	fileInfo, err := h.wopanClient.UploadFile(
		c.Request.Context(),
		parentID,
		header.Filename,
		header.Header.Get("Content-Type"),
		header.Size,
		file,
		func(uploaded, total int64) {
			entry.setProgress(uploaded, total)
		},
	)
	if err != nil {
		entry.setDone("failed", err)
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "上传文件失败: " + err.Error(),
		})
		return
	}

	entry.setDone("success", nil)
	h.listCache.InvalidateDir(parentID)
	h.invalidateWebDAVCache()

	c.Header("X-Upload-Id", uploadID)
	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "上传成功",
		Data:    fileInfo,
	})
}

// CreateDirectory 创建目录
func (h *Handler) CreateDirectory(c *gin.Context) {
	if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
		c.JSON(http.StatusServiceUnavailable, model.APIResponse{
			Code:    503,
			Message: "云盘客户端未初始化，请先配置Token",
		})
		return
	}

	var req struct {
		ParentID string `json:"parent_id"`
		Name     string `json:"name" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "参数错误: " + err.Error(),
		})
		return
	}

	fileInfo, err := h.wopanClient.CreateDirectoryCtx(c.Request.Context(), req.ParentID, req.Name)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "创建目录失败: " + err.Error(),
		})
		return
	}
	h.listCache.InvalidateDir(req.ParentID)
	h.invalidateWebDAVCache()

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "创建成功",
		Data:    fileInfo,
	})
}

// ===================== 分享管理 =====================

// generateShareCode 生成 12 位随机 hex 分享码（6 字节密码学随机数）
func generateShareCode() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func isValidShareCode(code string) bool {
	return reShareCode.MatchString(code)
}

func parseOptionalExpireAt(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func directShareEnabled(targetType string, requested bool) bool {
	return targetType == "file" && requested
}

// CreateShare 创建分享
func (h *Handler) CreateShare(c *gin.Context) {
	var req model.CreateShareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请求参数错误: " + err.Error(),
		})
		return
	}

	// 生成或校验自定义分享码
	shareCode := strings.TrimSpace(req.ShareCode)
	if shareCode != "" {
		if !isValidShareCode(shareCode) {
			c.JSON(http.StatusBadRequest, model.APIResponse{
				Code:    400,
				Message: "分享码格式无效，仅允许 3-64 位字母、数字、下划线或连字符",
			})
			return
		}
	} else {
		var err error
		shareCode, err = generateShareCode()
		if err != nil {
			c.JSON(http.StatusInternalServerError, model.APIResponse{
				Code:    500,
				Message: "生成分享码失败",
			})
			return
		}
	}

	// 检查分享码是否已存在
	exists, err := h.shareRepo.CodeExists(shareCode)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "校验分享码失败",
		})
		return
	}
	if exists {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "分享码已存在",
		})
		return
	}

	// 解析过期时间
	expireAt, err := parseOptionalExpireAt(req.ExpireAt)
	if err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "过期时间格式无效，请使用 RFC3339 格式",
		})
		return
	}

	isDirect := directShareEnabled(req.TargetType, req.IsDirect)
	// 直连仅支持单文件；文件夹使用 /s/ 目录树分享。
	password := req.Password
	if isDirect {
		password = ""
	}

	share := &model.Share{
		ShareCode:    shareCode,
		TargetType:   req.TargetType,
		TargetID:     req.TargetID,
		TargetPath:   req.TargetPath,
		TargetName:   req.TargetName,
		Password:     password,
		ExpireAt:     expireAt,
		Description:  req.Description,
		IsActive:     true,
		MaxDownloads: req.MaxDownloads,
		IsDirect:     isDirect,
	}

	if err := h.shareRepo.Create(share); err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "创建分享失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "创建成功",
		Data:    share,
	})
}

// ListShares 获取分享列表
func (h *Handler) ListShares(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	page, pageSize = clampPagination(page, pageSize, 20)

	shares, total, err := h.shareRepo.List(page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取分享列表失败",
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"shares":    shares,
			"total":     total,
			"page":      page,
			"page_size": pageSize,
		},
	})
}

// UpdateShare 更新分享
func (h *Handler) UpdateShare(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "无效的分享ID",
		})
		return
	}

	share, err := h.shareRepo.GetByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, model.APIResponse{
			Code:    404,
			Message: "分享不存在",
		})
		return
	}

	var req struct {
		ShareCode    string `json:"share_code"`
		Password     string `json:"password"`
		ExpireAt     string `json:"expire_at"`
		Description  string `json:"description"`
		IsActive     *bool  `json:"is_active"`
		MaxDownloads *int64 `json:"max_downloads"`
		IsDirect     *bool  `json:"is_direct"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请求参数错误",
		})
		return
	}

	newCode := strings.TrimSpace(req.ShareCode)
	if newCode != "" && newCode != share.ShareCode {
		if !isValidShareCode(newCode) {
			c.JSON(http.StatusBadRequest, model.APIResponse{
				Code:    400,
				Message: "分享码格式无效，仅允许 3-64 位字母、数字、下划线或连字符",
			})
			return
		}
		exists, err := h.shareRepo.CodeExists(newCode)
		if err != nil {
			c.JSON(http.StatusInternalServerError, model.APIResponse{
				Code:    500,
				Message: "校验分享码失败",
			})
			return
		}
		if exists {
			c.JSON(http.StatusBadRequest, model.APIResponse{
				Code:    400,
				Message: "分享码已存在",
			})
			return
		}
		share.ShareCode = newCode
	}

	expireAt, err := parseOptionalExpireAt(req.ExpireAt)
	if err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "过期时间格式无效，请使用 RFC3339 格式",
		})
		return
	}
	share.ExpireAt = expireAt

	share.Password = req.Password
	share.Description = req.Description
	if req.IsActive != nil {
		share.IsActive = *req.IsActive
	}
	if req.MaxDownloads != nil {
		share.MaxDownloads = *req.MaxDownloads
	}
	if req.IsDirect != nil {
		share.IsDirect = *req.IsDirect
	}
	share.IsDirect = directShareEnabled(share.TargetType, share.IsDirect)
	// 直连模式无法交互输入密码，强制清空
	if share.IsDirect {
		share.Password = ""
	}

	if err := h.shareRepo.Update(share); err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "更新失败",
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "更新成功",
		Data:    share,
	})
}

// DeleteShare 删除分享
func (h *Handler) DeleteShare(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "无效的分享ID",
		})
		return
	}

	if err := h.shareRepo.Delete(id); err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "删除失败",
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "删除成功",
	})
}

// ===================== 公开访问 =====================

// AccessShare 访问分享页面
func (h *Handler) AccessShare(c *gin.Context) {
	code := c.Param("code")

	share, err := h.shareRepo.GetByCode(code)
	if err != nil {
		c.JSON(http.StatusNotFound, model.APIResponse{
			Code:    404,
			Message: "分享不存在或已失效",
		})
		return
	}

	// 检查是否启用
	if !share.IsActive {
		c.JSON(http.StatusNotFound, model.APIResponse{
			Code:    404,
			Message: "分享已禁用",
		})
		return
	}

	// 检查是否过期
	if share.ExpireAt != nil && share.ExpireAt.Before(time.Now()) {
		c.JSON(http.StatusGone, model.APIResponse{
			Code:    410,
			Message: "分享已过期",
		})
		return
	}

	// 检查是否需要密码（已持有有效签名 Cookie 时告知前端无需重新输入）
	needPassword := share.Password != ""
	authorized := !needPassword || h.verifyShareCookie(c, share)

	// 记录访问日志
	_ = h.shareRepo.IncrementViewCount(share.ID)
	if h.accessLogRepo != nil {
		_ = h.accessLogRepo.Create(&model.AccessLog{
			ShareID:   share.ID,
			Action:    "view",
			IPAddress: c.ClientIP(),
			UserAgent: c.GetHeader("User-Agent"),
			Referer:   c.GetHeader("Referer"),
		})
	}

	// 计算剩余下载次数
	var remainingDownloads int64 = -1 // -1 表示不限制
	downloadExhausted := false
	if share.MaxDownloads > 0 {
		remainingDownloads = share.MaxDownloads - share.DownloadCount
		if remainingDownloads < 0 {
			remainingDownloads = 0
		}
		downloadExhausted = share.DownloadCount >= share.MaxDownloads
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"share_code":          share.ShareCode,
			"target_type":         share.TargetType,
			"target_name":         share.TargetName,
			"need_password":       needPassword,
			"authorized":          authorized,
			"max_downloads":       share.MaxDownloads,
			"download_count":      share.DownloadCount,
			"remaining_downloads": remainingDownloads,
			"download_exhausted":  downloadExhausted,
		},
	})
}

// VerifySharePassword 验证分享密码并签发 HttpOnly HMAC Cookie
func (h *Handler) VerifySharePassword(c *gin.Context) {
	code := c.Param("code")
	if !h.checkSharePasswordAttempt(c) {
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请求参数错误",
		})
		return
	}

	share, err := h.shareRepo.GetByCode(code)
	if err != nil || share == nil || !share.IsActive {
		c.JSON(http.StatusNotFound, model.APIResponse{
			Code:    404,
			Message: "分享不存在或已失效",
		})
		return
	}

	if share.ExpireAt != nil && share.ExpireAt.Before(time.Now()) {
		c.JSON(http.StatusGone, model.APIResponse{
			Code:    410,
			Message: "分享已过期",
		})
		return
	}

	if !constantTimeStringEqual(share.Password, req.Password) {
		h.recordSharePasswordFailure(c)
		c.JSON(http.StatusUnauthorized, model.APIResponse{
			Code:    401,
			Message: "密码错误",
		})
		return
	}
	h.resetSharePasswordFailures(c)
	h.setShareAuthCookie(c, share)

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "验证成功",
		Data: gin.H{
			"target_type": share.TargetType,
			"target_id":   share.TargetID,
			"target_name": share.TargetName,
		},
	})
}

// shareFileID 取分享内文件ID：优先 query（fid 可能含 '/'，路径段放不下），兼容旧路径参数。
func shareFileID(c *gin.Context) string {
	if fid := c.Query("fid"); fid != "" {
		return fid
	}
	return c.Param("fileId")
}

// DownloadShare 下载分享文件（302重定向）
func (h *Handler) DownloadShare(c *gin.Context) {
	code := c.Param("code")
	share, ok := h.authorizeShare(c, code)
	if !ok {
		return
	}

	fileID, ok := h.resolveShareFileID(c, share, shareFileID(c))
	if !ok {
		return
	}

	receipt, allowed, err := h.consumeShareDownloadQuota(c, share, fileID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "校验下载配额失败",
		})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, model.APIResponse{
			Code:    403,
			Message: "下载次数已达上限",
		})
		return
	}

	if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
		h.rollbackShareDownloadQuota(receipt)
		c.JSON(http.StatusBadGateway, model.APIResponse{
			Code:    502,
			Message: "云盘服务未就绪",
		})
		return
	}

	// 获取下载链接
	downloadURL, err := h.wopanClient.GetDownloadURLCtx(c.Request.Context(), fileID)
	if err != nil {
		h.rollbackShareDownloadQuota(receipt)
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取下载链接失败: " + err.Error(),
		})
		return
	}

	h.recordShareDownloadLog(c, share.ID, receipt)

	// 302重定向到直链
	c.Redirect(http.StatusFound, downloadURL)
}

// ===================== 统计相关 =====================

// GetStatsOverview 获取统计概览
func (h *Handler) GetStatsOverview(c *gin.Context) {
	totalViews, totalDownloads, todayViews, err := h.accessLogRepo.GetStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取统计失败",
		})
		return
	}

	// 获取总分享数
	shares, totalShares, _ := h.shareRepo.List(1, 1)
	_ = shares

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"total_shares":    totalShares,
			"total_views":     totalViews,
			"total_downloads": totalDownloads,
			"today_views":     todayViews,
		},
	})
}

// GetStatsTrend 获取趋势数据
func (h *Handler) GetStatsTrend(c *gin.Context) {
	trend, err := h.accessLogRepo.GetTrend()
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取趋势数据失败",
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data:    trend,
	})
}

// ===================== 系统设置 =====================

// GetSettings 获取设置
func (h *Handler) GetSettings(c *gin.Context) {
	settings, err := h.settingsRepo.Get()
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取设置失败",
		})
		return
	}

	// 隐藏敏感信息
	maskedToken := ""
	if settings.RefreshToken != "" {
		if len(settings.RefreshToken) > 10 {
			maskedToken = settings.RefreshToken[:5] + "****" + settings.RefreshToken[len(settings.RefreshToken)-5:]
		} else {
			maskedToken = "****"
		}
	}

	initialized := h.wopanClient != nil && h.wopanClient.IsInitialized()

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"refresh_token":     maskedToken,
			"refresh_token_set": settings.RefreshToken != "",
			"access_token":      maskedAccessToken(settings.AccessToken),
			"access_token_set":  settings.AccessToken != "",
			"root_folder_id":    settings.RootFolderID,
			"site_title":        settings.SiteTitle,
			"site_logo":         settings.SiteLogo,
			"login_username":    settings.LoginUsername,
			"login_title":       settings.LoginTitle,
			"login_avatar":      settings.LoginAvatar,
			"login_role_tag":    settings.LoginRoleTag,
			"login_level_tag":   settings.LoginLevelTag,
			"login_system_name": settings.LoginSystemName,
			"share_footer":      settings.ShareFooter,
			"initialized":       initialized,

			"direct_referer_whitelist":   settings.DirectRefererWhitelist,
			"direct_allow_empty_referer": settings.DirectAllowEmptyReferer,
			"direct_rate_limit":          settings.DirectRateLimit,
			"direct_reject_placeholder":  settings.DirectRejectPlaceholder,

			"webdav_enabled":      settings.WebdavEnabled,
			"webdav_username":     settings.WebdavUsername,
			"webdav_readonly":     settings.WebdavReadonly,
			"webdav_password_set": settings.WebdavPassword != "",
		},
	})
}

// maskedAccessToken 掩码处理 AccessToken
func maskedAccessToken(token string) string {
	if token == "" {
		return ""
	}
	if len(token) <= 12 {
		return "****"
	}
	return token[:6] + "****" + token[len(token)-6:]
}

// UpdateSettings 更新设置
func (h *Handler) UpdateSettings(c *gin.Context) {
	// 使用 map 解析请求，区分"未传字段"和"传了空字符串"
	var raw map[string]interface{}
	if err := c.ShouldBindJSON(&raw); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请求参数错误",
		})
		return
	}

	settings, err := h.settingsRepo.Get()
	if err != nil || settings == nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取设置失败",
		})
		return
	}

	// Token 更新与显式清空逻辑
	tokenChanged := false
	refreshTokenChanged := false
	accessTokenChanged := false
	if clear, ok := raw["clear_refresh_token"].(bool); ok && clear {
		settings.RefreshToken = ""
		tokenChanged = true
		refreshTokenChanged = true
	} else if v, ok := raw["refresh_token"].(string); ok && v != "" && !containsMask(v) {
		settings.RefreshToken = v
		tokenChanged = true
		refreshTokenChanged = true
	}
	if clear, ok := raw["clear_access_token"].(bool); ok && clear {
		settings.AccessToken = ""
		tokenChanged = true
		accessTokenChanged = true
	} else if v, ok := raw["access_token"].(string); ok && v != "" && !containsMask(v) {
		settings.AccessToken = v
		tokenChanged = true
		accessTokenChanged = true
	}
	if refreshTokenChanged && !accessTokenChanged && settings.RefreshToken != "" {
		settings.AccessToken = ""
	}

	// 只更新请求中明确包含的字段，避免未传字段覆盖已有数据
	rootChanged := false
	if v, ok := raw["root_folder_id"].(string); ok {
		if v != settings.RootFolderID {
			rootChanged = true
		}
		settings.RootFolderID = v
	}
	if v, ok := raw["site_title"].(string); ok {
		settings.SiteTitle = v
	}
	if v, ok := raw["site_logo"].(string); ok {
		settings.SiteLogo = v
	}
	if v, ok := raw["login_username"].(string); ok {
		settings.LoginUsername = v
	}
	if v, ok := raw["login_title"].(string); ok {
		settings.LoginTitle = v
	}
	if v, ok := raw["login_avatar"].(string); ok {
		settings.LoginAvatar = v
	}
	if v, ok := raw["login_role_tag"].(string); ok {
		settings.LoginRoleTag = v
	}
	if v, ok := raw["login_level_tag"].(string); ok {
		settings.LoginLevelTag = v
	}
	if v, ok := raw["login_system_name"].(string); ok {
		settings.LoginSystemName = v
	}
	if v, ok := raw["share_footer"].(string); ok {
		settings.ShareFooter = v
	}
	if v, ok := raw["direct_referer_whitelist"].(string); ok {
		settings.DirectRefererWhitelist = v
	}
	if v, ok := raw["direct_allow_empty_referer"].(bool); ok {
		settings.DirectAllowEmptyReferer = v
	}
	if v, ok := raw["direct_rate_limit"].(float64); ok {
		settings.DirectRateLimit = int(v)
	}
	if v, ok := raw["direct_reject_placeholder"].(bool); ok {
		settings.DirectRejectPlaceholder = v
	}
	if v, ok := raw["webdav_enabled"].(bool); ok {
		settings.WebdavEnabled = v
	}
	if v, ok := raw["webdav_username"].(string); ok && v != "" {
		settings.WebdavUsername = v
	}
	// 支持显式清空 WebDAV 密码（回退管理员密码），或传入非空且非掩码值更新
	if clear, ok := raw["clear_webdav_password"].(bool); ok && clear {
		settings.WebdavPassword = ""
	} else if v, ok := raw["webdav_password"].(string); ok && v != "" && !containsMask(v) {
		settings.WebdavPassword = v
	}
	if v, ok := raw["webdav_readonly"].(bool); ok {
		settings.WebdavReadonly = v
	}

	if err := h.settingsRepo.Update(settings); err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "保存设置失败",
		})
		return
	}

	if tokenChanged {
		h.invalidateAllCaches()
		cp := *settings
		go h.reinitWopanClient(&cp)
	} else if rootChanged {
		if h.wopanClient != nil {
			h.wopanClient.SetRootFolderID(settings.RootFolderID)
		}
		h.invalidateAllCaches()
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "设置已保存",
	})
}

// reinitWopanClient 复用同一个 wopanClient 实例执行原子 Reconfigure，确保 WebDAV 与监控共享最新凭据与根目录。
func (h *Handler) reinitWopanClient(settings *model.Settings) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("重新初始化云盘客户端 panic: %v", r)
		}
	}()

	if h.wopanClient == nil {
		return
	}
	h.wopanClient.SetTokenUpdateCallback(func(refreshToken, accessToken string) {
		if err := h.settingsRepo.UpdateToken(refreshToken, accessToken); err != nil {
			log.Printf("保存Token失败: %v", err)
		}
	})
	if err := h.wopanClient.Reconfigure(settings.RefreshToken, settings.AccessToken, settings.RootFolderID); err != nil {
		log.Printf("重新初始化云盘客户端失败: %v", err)
		return
	}
	h.invalidateAllCaches()
}

// UpdatePassword 修改管理员密码（bcrypt 持久化并升级 JWT 版本号立即作废旧会话）
func (h *Handler) UpdatePassword(c *gin.Context) {
	clientIP := c.ClientIP()
	if !h.loginLimiter.allow(clientIP) {
		c.Header("Retry-After", "900")
		c.JSON(http.StatusTooManyRequests, model.APIResponse{
			Code:    429,
			Message: "密码尝试过多，请稍后再试",
		})
		return
	}

	var req struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请求参数错误",
		})
		return
	}

	// 验证旧密码（输错计入限流）
	if !h.VerifyAdminPassword(req.OldPassword) {
		h.loginLimiter.recordFailure(clientIP)
		c.JSON(http.StatusUnauthorized, model.APIResponse{
			Code:    401,
			Message: "原密码错误",
		})
		return
	}
	h.loginLimiter.reset(clientIP)

	if len(req.NewPassword) < minAdminPasswordLength {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "新密码长度不能少于 12 位",
		})
		return
	}

	hashed, err := hashPassword(req.NewPassword)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "加密新密码失败",
		})
		return
	}

	newVersion, err := h.settingsRepo.UpdateAdminPassword(hashed)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "保存新密码失败",
		})
		return
	}
	middleware.SetTokenVersion(newVersion)

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "密码已修改",
	})
}

// TestToken 测试Token有效性
func (h *Handler) TestToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
		AccessToken  string `json:"access_token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请提供refresh_token或access_token",
		})
		return
	}
	if req.RefreshToken == "" && req.AccessToken == "" {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请提供refresh_token或access_token",
		})
		return
	}

	// 尝试创建客户端
	client := wopan.NewClient(req.RefreshToken)
	if req.AccessToken != "" {
		client.SetAccessToken(req.AccessToken)
	}
	if err := client.Init(); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "Token无效: " + err.Error(),
		})
		return
	}

	// 使用统一的 API 重试校验逻辑验证 Token
	if err := wopan.ValidateTokenWithRetry(c.Request.Context(), client); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "Token验证失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "Token有效，连接成功",
	})
}

// containsMask 检查字符串是否包含掩码
func containsMask(s string) bool {
	return strings.Contains(s, "****")
}

// hashPassword bcrypt加密密码
func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(bytes), err
}

// ===================== 批量分享 =====================

// BatchCreateShareRequest 批量创建分享请求
type BatchCreateShareRequest struct {
	Items []model.CreateShareRequest `json:"items" binding:"required"`
}

// BatchCreateShare 批量创建分享
func (h *Handler) BatchCreateShare(c *gin.Context) {
	var req BatchCreateShareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请求参数错误: " + err.Error(),
		})
		return
	}

	if len(req.Items) == 0 {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请至少选择一个文件",
		})
		return
	}

	if len(req.Items) > 50 {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "一次最多创建50个分享",
		})
		return
	}

	// 先校验全部输入参数，避免半成功创建
	parsedExpire := make([]*time.Time, len(req.Items))
	for i, item := range req.Items {
		if code := strings.TrimSpace(item.ShareCode); code != "" && !isValidShareCode(code) {
			c.JSON(http.StatusBadRequest, model.APIResponse{
				Code:    400,
				Message: "分享码格式无效，仅允许 3-64 位字母、数字、下划线或连字符",
			})
			return
		}
		exp, err := parseOptionalExpireAt(item.ExpireAt)
		if err != nil {
			c.JSON(http.StatusBadRequest, model.APIResponse{
				Code:    400,
				Message: "过期时间格式无效，请使用 RFC3339 格式",
			})
			return
		}
		parsedExpire[i] = exp
	}

	results := make([]*model.Share, 0, len(req.Items))
	for i, item := range req.Items {
		shareCode := strings.TrimSpace(item.ShareCode)
		if shareCode == "" {
			var err error
			shareCode, err = generateShareCode()
			if err != nil {
				continue
			}
		}

		// 检查分享码
		exists, err := h.shareRepo.CodeExists(shareCode)
		if err == nil && exists {
			shareCode, err = generateShareCode() // 重新生成
			if err != nil {
				continue
			}
		}

		share := &model.Share{
			ShareCode:    shareCode,
			TargetType:   item.TargetType,
			TargetID:     item.TargetID,
			TargetPath:   item.TargetPath,
			TargetName:   item.TargetName,
			Password:     item.Password,
			ExpireAt:     parsedExpire[i],
			Description:  item.Description,
			IsActive:     true,
			MaxDownloads: item.MaxDownloads,
			IsDirect:     directShareEnabled(item.TargetType, item.IsDirect),
		}
		if share.IsDirect {
			share.Password = ""
		}

		if err := h.shareRepo.Create(share); err != nil {
			continue // 跳过失败的
		}
		results = append(results, share)
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: fmt.Sprintf("成功创建 %d 个分享", len(results)),
		Data:    results,
	})
}

// ===================== 文件夹分享文件列表 =====================

// GetShareFiles 获取分享的文件夹内容
func (h *Handler) GetShareFiles(c *gin.Context) {
	code := c.Param("code")
	dirID := c.Query("dir_id") // 子目录ID

	share, ok := h.authorizeShare(c, code)
	if !ok {
		return
	}

	// 只有文件夹分享才能获取子文件列表
	if share.TargetType != "folder" {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "该分享不是文件夹",
		})
		return
	}

	// 如果没有指定子目录，使用分享的根目录
	if dirID == "" {
		dirID = share.TargetID
	}

	// 严格校验子目录必须在分享根目录的子树范围内，禁止越权遍历整盘
	if dirID != share.TargetID {
		allowed, err := h.verifyShareDirInScope(c.Request.Context(), share, dirID)
		if err != nil {
			c.JSON(http.StatusBadGateway, model.APIResponse{
				Code:    502,
				Message: "校验分享目录权限失败",
			})
			return
		}
		if !allowed {
			c.JSON(http.StatusForbidden, model.APIResponse{
				Code:    403,
				Message: "无权访问分享目录之外的目录",
			})
			return
		}
	}

	// 获取文件列表并注册子项进入授权范围缓存
	files, err := h.listAllShareFilesCtx(c.Request.Context(), dirID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取文件列表失败",
		})
		return
	}
	h.shareScope.registerChildren(share.TargetID, files)

	// 计算剩余下载次数
	var remainingDownloads int64 = -1 // -1 表示不限制
	downloadExhausted := false
	if share.MaxDownloads > 0 {
		remainingDownloads = share.MaxDownloads - share.DownloadCount
		if remainingDownloads < 0 {
			remainingDownloads = 0
		}
		downloadExhausted = share.DownloadCount >= share.MaxDownloads
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"files":               files,
			"share_code":          share.ShareCode,
			"root_id":             share.TargetID,
			"current_id":          dirID,
			"max_downloads":       share.MaxDownloads,
			"download_count":      share.DownloadCount,
			"remaining_downloads": remainingDownloads,
			"download_exhausted":  downloadExhausted,
		},
	})
}

// ===================== 二维码生成 =====================

// GetShareQRCode 获取分享二维码
func (h *Handler) GetShareQRCode(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "无效的分享ID",
		})
		return
	}

	share, err := h.shareRepo.GetByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, model.APIResponse{
			Code:    404,
			Message: "分享不存在",
		})
		return
	}

	baseURL := h.externalBaseURL(c)
	prefix := "/s/"
	if share.IsDirect && share.TargetType == "file" {
		prefix = "/f/"
	}
	shareURL := fmt.Sprintf("%s%s%s", baseURL, prefix, url.PathEscape(share.ShareCode))

	// 生成二维码
	qrCode, err := qr.Encode(shareURL, qr.M, qr.Auto)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "生成二维码失败",
		})
		return
	}

	// 缩放到 256x256
	qrCode, err = barcode.Scale(qrCode, 256, 256)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "缩放二维码失败",
		})
		return
	}

	// 编码为 PNG
	var buf bytes.Buffer
	if err := png.Encode(&buf, qrCode); err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "编码二维码失败",
		})
		return
	}

	// 返回 base64 数据
	base64Data := base64.StdEncoding.EncodeToString(buf.Bytes())

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"qrcode":    "data:image/png;base64," + base64Data,
			"share_url": shareURL,
		},
	})
}

// ===================== 预览支持 =====================

// PreviewShare 预览分享文件（302重定向，执行统一鉴权、目录边界与配额控制）
func (h *Handler) PreviewShare(c *gin.Context) {
	code := c.Param("code")
	share, ok := h.authorizeShare(c, code)
	if !ok {
		return
	}

	fileID, ok := h.resolveShareFileID(c, share, shareFileID(c))
	if !ok {
		return
	}

	receipt, allowed, err := h.consumeShareDownloadQuota(c, share, fileID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "校验下载配额失败",
		})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, model.APIResponse{
			Code:    403,
			Message: "下载次数已达上限",
		})
		return
	}

	if h.wopanClient == nil || !h.wopanClient.IsInitialized() {
		h.rollbackShareDownloadQuota(receipt)
		c.JSON(http.StatusBadGateway, model.APIResponse{
			Code:    502,
			Message: "云盘服务未就绪",
		})
		return
	}

	// 获取下载链接（预览也是相同链接）
	downloadURL, err := h.wopanClient.GetDownloadURLCtx(c.Request.Context(), fileID)
	if err != nil {
		h.rollbackShareDownloadQuota(receipt)
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取预览链接失败: " + err.Error(),
		})
		return
	}

	h.recordShareDownloadLog(c, share.ID, receipt)

	// 302重定向
	c.Redirect(http.StatusFound, downloadURL)
}

// GetFilePreviewInfo 获取文件预览信息（必须通过分享鉴权与边界校验，防止未授权泄露 TargetID）
func (h *Handler) GetFilePreviewInfo(c *gin.Context) {
	code := c.Param("code")
	share, ok := h.authorizeShare(c, code)
	if !ok {
		return
	}

	fileID := c.Query("file_id")
	if fileID == "" {
		fileID = shareFileID(c)
	}

	if share.TargetType == "file" {
		if fileID != "" && fileID != "0" && fileID != share.TargetID {
			c.JSON(http.StatusForbidden, model.APIResponse{
				Code:    403,
				Message: "无权访问该文件",
			})
			return
		}
		fileID = share.TargetID
	} else {
		if fileID == "" || fileID == "0" {
			fileID = share.TargetID
		} else if fileID != share.TargetID {
			allowed, err := h.verifyShareFileInScope(c.Request.Context(), share, fileID)
			if err != nil {
				c.JSON(http.StatusBadGateway, model.APIResponse{
					Code:    502,
					Message: "校验分享文件权限失败",
				})
				return
			}
			if !allowed {
				c.JSON(http.StatusForbidden, model.APIResponse{
					Code:    403,
					Message: "无权访问分享目录之外的文件",
				})
				return
			}
		}
	}

	// 根据文件扩展名判断预览类型
	fileName := share.TargetName
	ext := strings.ToLower(filepath.Ext(fileName))

	previewType := getPreviewType(ext)

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"file_name":    fileName,
			"file_id":      fileID,
			"preview_type": previewType,
			"can_preview":  previewType != "none",
		},
	})
}

// getPreviewType 根据扩展名获取预览类型
func getPreviewType(ext string) string {
	imageExts := map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".gif": true,
		".webp": true, ".svg": true, ".ico": true, ".bmp": true,
	}
	videoExts := map[string]bool{
		".mp4": true, ".webm": true, ".ogg": true, ".m4v": true,
	}
	audioExts := map[string]bool{
		".mp3": true, ".wav": true, ".ogg": true, ".flac": true,
		".m4a": true, ".aac": true,
	}
	textExts := map[string]bool{
		".txt": true, ".md": true, ".json": true, ".xml": true,
		".yaml": true, ".yml": true, ".log": true, ".css": true,
		".js": true, ".html": true, ".htm": true, ".go": true,
		".py": true, ".java": true, ".c": true, ".cpp": true,
		".h": true, ".sh": true, ".bash": true, ".ini": true,
		".conf": true, ".toml": true,
	}
	pdfExts := map[string]bool{
		".pdf": true,
	}

	if imageExts[ext] {
		return "image"
	}
	if videoExts[ext] {
		return "video"
	}
	if audioExts[ext] {
		return "audio"
	}
	if textExts[ext] {
		return "text"
	}
	if pdfExts[ext] {
		return "pdf"
	}
	return "none"
}

// ===================== 监控相关 =====================

// GetMonitorStatus 获取监控状态
func (h *Handler) GetMonitorStatus(c *gin.Context) {
	if h.monitorService == nil {
		c.JSON(http.StatusServiceUnavailable, model.APIResponse{
			Code:    503,
			Message: "监控服务未初始化",
		})
		return
	}

	status, err := h.monitorService.GetStatus()
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取监控状态失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"status":  status,
			"running": h.monitorService.IsRunning(),
		},
	})
}

// CheckMonitorNow 立即执行一次监控检查
func (h *Handler) CheckMonitorNow(c *gin.Context) {
	if h.monitorService == nil {
		c.JSON(http.StatusServiceUnavailable, model.APIResponse{
			Code:    503,
			Message: "监控服务未初始化",
		})
		return
	}

	status, err := h.monitorService.CheckNow()
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "执行检查失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "检查完成",
		Data:    status,
	})
}

// TestNotify 测试通知（所有已配置渠道）
func (h *Handler) TestNotify(c *gin.Context) {
	if h.monitorService == nil {
		c.JSON(http.StatusServiceUnavailable, model.APIResponse{
			Code:    503,
			Message: "监控服务未初始化",
		})
		return
	}

	results, err := h.monitorService.TestNotify()
	if err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "测试失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "测试完成",
		Data:    results,
	})
}

// GetNotificationLogs 获取通知记录
func (h *Handler) GetNotificationLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	page, pageSize = clampPagination(page, pageSize, 20)

	if h.notificationLogRepo == nil {
		c.JSON(http.StatusServiceUnavailable, model.APIResponse{
			Code:    503,
			Message: "通知服务未初始化",
		})
		return
	}

	logs, total, err := h.notificationLogRepo.List(page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取通知记录失败",
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"logs":      logs,
			"total":     total,
			"page":      page,
			"page_size": pageSize,
		},
	})
}

// UpdateMonitorSettings 更新监控设置
func (h *Handler) UpdateMonitorSettings(c *gin.Context) {
	var req struct {
		MonitorEnabled   *bool    `json:"monitor_enabled"`
		MonitorInterval  *int     `json:"monitor_interval"`
		NotifyEnabled    *bool    `json:"notify_enabled"`
		DefaultChannel   string   `json:"default_notify_channel"`
		BarkURL          string   `json:"bark_url"`
		ServerchanKey    string   `json:"serverchan_key"`
		TelegramBotToken string   `json:"telegram_bot_token"`
		TelegramChatID   string   `json:"telegram_chat_id"`
		PushplusToken    string   `json:"pushplus_token"`
		DingtalkWebhook  string   `json:"dingtalk_webhook"`
		WecomWebhook     string   `json:"wecom_webhook"`
		WecomAppConfig   string   `json:"wecom_app_config"`
		FeishuWebhook    string   `json:"feishu_webhook"`
		WebhookURL       string   `json:"webhook_url"`
		PushdeerKey      string   `json:"pushdeer_key"`
		ClearChannels    []string `json:"clear_channels"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请求参数错误",
		})
		return
	}

	settings, err := h.settingsRepo.Get()
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取设置失败",
		})
		return
	}

	if req.MonitorEnabled != nil {
		settings.MonitorEnabled = *req.MonitorEnabled
	}
	if req.MonitorInterval != nil {
		if *req.MonitorInterval < 60 {
			*req.MonitorInterval = 60 // 最小1分钟
		}
		settings.MonitorInterval = *req.MonitorInterval
	}
	if req.NotifyEnabled != nil {
		settings.NotifyEnabled = *req.NotifyEnabled
	}
	if req.DefaultChannel != "" {
		settings.DefaultNotifyChannel = req.DefaultChannel
	}

	// 通知渠道配置（严格过滤空值与掩码值，避免回填脱敏字符串破坏原配置）
	if req.BarkURL != "" && !containsMask(req.BarkURL) {
		settings.BarkURL = req.BarkURL
	}
	if req.ServerchanKey != "" && !containsMask(req.ServerchanKey) {
		settings.ServerchanKey = req.ServerchanKey
	}
	if req.TelegramBotToken != "" && !containsMask(req.TelegramBotToken) {
		settings.TelegramBotToken = req.TelegramBotToken
	}
	if req.TelegramChatID != "" && !containsMask(req.TelegramChatID) {
		settings.TelegramChatID = req.TelegramChatID
	}
	if req.PushplusToken != "" && !containsMask(req.PushplusToken) {
		settings.PushplusToken = req.PushplusToken
	}
	if req.DingtalkWebhook != "" && !containsMask(req.DingtalkWebhook) {
		settings.DingtalkWebhook = req.DingtalkWebhook
	}
	if req.WecomWebhook != "" && !containsMask(req.WecomWebhook) {
		settings.WecomWebhook = req.WecomWebhook
	}
	if req.WecomAppConfig != "" && !containsMask(req.WecomAppConfig) {
		settings.WecomAppConfig = req.WecomAppConfig
	}
	if req.FeishuWebhook != "" && !containsMask(req.FeishuWebhook) {
		settings.FeishuWebhook = req.FeishuWebhook
	}
	if req.WebhookURL != "" && !containsMask(req.WebhookURL) {
		settings.WebhookURL = req.WebhookURL
	}
	if req.PushdeerKey != "" && !containsMask(req.PushdeerKey) {
		settings.PushdeerKey = req.PushdeerKey
	}

	// 显式清空渠道优先生效（即使前端同时提交了旧值或未脱敏字段如 telegram_chat_id）
	for _, ch := range req.ClearChannels {
		switch strings.ToLower(strings.TrimSpace(ch)) {
		case "bark_url":
			settings.BarkURL = ""
		case "serverchan_key":
			settings.ServerchanKey = ""
		case "telegram_bot_token":
			settings.TelegramBotToken = ""
		case "telegram_chat_id":
			settings.TelegramChatID = ""
		case "pushplus_token":
			settings.PushplusToken = ""
		case "dingtalk_webhook":
			settings.DingtalkWebhook = ""
		case "wecom_webhook":
			settings.WecomWebhook = ""
		case "wecom_app_config":
			settings.WecomAppConfig = ""
		case "feishu_webhook":
			settings.FeishuWebhook = ""
		case "webhook_url":
			settings.WebhookURL = ""
		case "pushdeer_key":
			settings.PushdeerKey = ""
		}
	}

	if err := h.settingsRepo.Update(settings); err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "保存设置失败",
		})
		return
	}

	// 重新加载监控服务配置
	if h.monitorService != nil {
		_ = h.monitorService.Reload()
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "监控设置已保存",
	})
}

// ClearNotificationLogs 清空通知记录
func (h *Handler) ClearNotificationLogs(c *gin.Context) {
	if h.notificationLogRepo == nil {
		c.JSON(http.StatusServiceUnavailable, model.APIResponse{
			Code:    503,
			Message: "通知服务未初始化",
		})
		return
	}

	// 只保留0条，即清空所有
	if err := h.notificationLogRepo.CleanOldLogs(0); err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "清空失败: " + err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "通知记录已清空",
	})
}

// GetMonitorSettings 获取监控设置
func (h *Handler) GetMonitorSettings(c *gin.Context) {
	settings, err := h.settingsRepo.Get()
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIResponse{
			Code:    500,
			Message: "获取设置失败",
		})
		return
	}

	// 敏感信息脱敏
	maskString := func(s string) string {
		if s == "" {
			return ""
		}
		if len(s) <= 8 {
			return "****"
		}
		return s[:4] + "****"
	}

	c.JSON(http.StatusOK, model.APIResponse{
		Code:    0,
		Message: "success",
		Data: gin.H{
			"monitor_enabled":        settings.MonitorEnabled,
			"monitor_interval":       settings.MonitorInterval,
			"notify_enabled":         settings.NotifyEnabled,
			"default_notify_channel": settings.DefaultNotifyChannel,
			"bark_url":               maskString(settings.BarkURL),
			"serverchan_key":         maskString(settings.ServerchanKey),
			"telegram_bot_token":     maskString(settings.TelegramBotToken),
			"telegram_chat_id":       settings.TelegramChatID, // Chat ID 不脱敏
			"pushplus_token":         maskString(settings.PushplusToken),
			"dingtalk_webhook":       maskString(settings.DingtalkWebhook),
			"wecom_webhook":          maskString(settings.WecomWebhook),
			"wecom_app_config":       maskString(settings.WecomAppConfig),
			"feishu_webhook":         maskString(settings.FeishuWebhook),
			"webhook_url":            maskString(settings.WebhookURL),
			"pushdeer_key":           maskString(settings.PushdeerKey),
		},
	})
}
