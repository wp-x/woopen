package handler

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"woopen/internal/middleware"
	"woopen/internal/model"

	"github.com/gin-gonic/gin"
)

const (
	shareCookieTTL         = 24 * time.Hour
	shareScopeTTL          = 30 * time.Minute
	shareScopeMaxDomains   = 100
	shareScopeMaxEntries   = 5000
	shareBFSTimeout        = 15 * time.Second
	shareBFSMaxDirs        = 60
	downloadQuotaWindow    = 60 * time.Second
	maxQuotaDeduperEntries = 10000
)

func shareCookieName(code string) string {
	sum := sha256.Sum256([]byte(code))
	return "woopen_share_" + hex.EncodeToString(sum[:6])
}

func signShareCookieValue(share *model.Share, exp int64) string {
	expHex := strconv.FormatInt(exp, 16)
	mac := hmac.New(sha256.New, []byte(middleware.JWTSecret))
	_, _ = fmt.Fprintf(mac, "%d|%s|%s|%s", share.ID, share.ShareCode, share.Password, expHex)
	return expHex + "." + hex.EncodeToString(mac.Sum(nil))
}

func (h *Handler) setShareAuthCookie(c *gin.Context, share *model.Share) {
	if share == nil {
		return
	}
	exp := time.Now().Add(shareCookieTTL).Unix()
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     shareCookieName(share.ShareCode),
		Value:    signShareCookieValue(share, exp),
		Path:     "/s/",
		MaxAge:   int(shareCookieTTL.Seconds()),
		HttpOnly: true,
		Secure:   h.isRequestHTTPS(c),
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) verifyShareCookie(c *gin.Context, share *model.Share) bool {
	if share == nil {
		return false
	}
	cookieVal, err := c.Cookie(shareCookieName(share.ShareCode))
	if err != nil || cookieVal == "" {
		return false
	}
	expHex, sigHex, ok := strings.Cut(cookieVal, ".")
	if !ok || expHex == "" || sigHex == "" {
		return false
	}
	exp, err := strconv.ParseInt(expHex, 16, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	gotSig, err := hex.DecodeString(sigHex)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(middleware.JWTSecret))
	_, _ = fmt.Fprintf(mac, "%d|%s|%s|%s", share.ID, share.ShareCode, share.Password, expHex)
	return hmac.Equal(gotSig, mac.Sum(nil))
}

func constantTimeStringEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// authorizeShare 统一校验公开分享的存在性、启用状态、过期时间及密码凭证（Cookie > X-Share-Password > ?pwd=）。
func (h *Handler) authorizeShare(c *gin.Context, code string) (*model.Share, bool) {
	c.Header("Cache-Control", "no-store")
	share, err := h.shareRepo.GetByCode(code)
	if err != nil || share == nil || !share.IsActive {
		c.JSON(http.StatusNotFound, model.APIResponse{
			Code:    404,
			Message: "分享不存在或已失效",
		})
		return nil, false
	}

	if share.ExpireAt != nil && share.ExpireAt.Before(time.Now()) {
		c.JSON(http.StatusGone, model.APIResponse{
			Code:    410,
			Message: "分享已过期",
		})
		return nil, false
	}

	if share.Password != "" {
		if h.verifyShareCookie(c, share) {
			return share, true
		}

		if !h.checkSharePasswordAttempt(c) {
			return nil, false
		}

		pwd := c.GetHeader("X-Share-Password")
		if pwd == "" {
			pwd = c.Query("pwd")
		}
		if !constantTimeStringEqual(pwd, share.Password) {
			h.recordSharePasswordFailure(c)
			c.JSON(http.StatusUnauthorized, model.APIResponse{
				Code:    401,
				Message: "需要密码验证",
			})
			return nil, false
		}
		h.resetSharePasswordFailures(c)
	}

	return share, true
}

// shareScopeDomain 记录单个分享根目录已验证属于其子树的目录与文件集合。
type shareScopeDomain struct {
	dirs      map[string]time.Time
	files     map[string]time.Time
	updatedAt time.Time
}

type shareScopeCache struct {
	mu      sync.RWMutex
	domains map[string]*shareScopeDomain
}

func newShareScopeCache() *shareScopeCache {
	return &shareScopeCache{
		domains: make(map[string]*shareScopeDomain),
	}
}

func (c *shareScopeCache) allowDir(rootID, dirID string) bool {
	if rootID == "" || dirID == "" {
		return false
	}
	if dirID == rootID {
		return true
	}
	now := time.Now()
	c.mu.RLock()
	domain, ok := c.domains[rootID]
	if !ok {
		c.mu.RUnlock()
		return false
	}
	exp, found := domain.dirs[dirID]
	c.mu.RUnlock()
	return found && now.Before(exp)
}

func (c *shareScopeCache) allowFile(rootID, fileID string) bool {
	if rootID == "" || fileID == "" {
		return false
	}
	now := time.Now()
	c.mu.RLock()
	domain, ok := c.domains[rootID]
	if !ok {
		c.mu.RUnlock()
		return false
	}
	exp, found := domain.files[fileID]
	c.mu.RUnlock()
	return found && now.Before(exp)
}

func (c *shareScopeCache) registerChildren(rootID string, items []*model.FileInfo) {
	if rootID == "" || len(items) == 0 {
		return
	}
	now := time.Now()
	exp := now.Add(shareScopeTTL)

	c.mu.Lock()
	defer c.mu.Unlock()

	domain, ok := c.domains[rootID]
	if !ok {
		if len(c.domains) >= shareScopeMaxDomains {
			var oldestKey string
			var oldestAt time.Time
			for k, d := range c.domains {
				if oldestKey == "" || d.updatedAt.Before(oldestAt) {
					oldestKey = k
					oldestAt = d.updatedAt
				}
			}
			if oldestKey != "" {
				delete(c.domains, oldestKey)
			}
		}
		domain = &shareScopeDomain{
			dirs:  make(map[string]time.Time),
			files: make(map[string]time.Time),
		}
		c.domains[rootID] = domain
	}
	domain.updatedAt = now

	pruneIfFull := func() {
		if len(domain.dirs)+len(domain.files) < shareScopeMaxEntries {
			return
		}
		for k, t := range domain.dirs {
			if !now.Before(t) {
				delete(domain.dirs, k)
			}
		}
		for k, t := range domain.files {
			if !now.Before(t) {
				delete(domain.files, k)
			}
		}
	}

	addEntry := func(target map[string]time.Time, key string) {
		if key == "" {
			return
		}
		if _, exists := target[key]; exists {
			target[key] = exp
			return
		}
		pruneIfFull()
		if len(domain.dirs)+len(domain.files) >= shareScopeMaxEntries {
			return
		}
		target[key] = exp
	}

	for _, f := range items {
		if f == nil {
			continue
		}
		if f.IsDir {
			addEntry(domain.dirs, f.ID)
		} else {
			addEntry(domain.files, f.ID)
			addEntry(domain.files, f.FID)
		}
	}
}

func (c *shareScopeCache) InvalidateAll() {
	c.mu.Lock()
	c.domains = make(map[string]*shareScopeDomain)
	c.mu.Unlock()
}

func (h *Handler) verifyShareDirInScope(ctx context.Context, share *model.Share, targetDirID string) (bool, error) {
	if targetDirID == "" || targetDirID == share.TargetID {
		return true, nil
	}
	if h.shareScope.allowDir(share.TargetID, targetDirID) {
		return true, nil
	}

	bfsCtx, cancel := context.WithTimeout(ctx, shareBFSTimeout)
	defer cancel()

	queue := []string{share.TargetID}
	visited := map[string]bool{share.TargetID: true}
	scanned := 0

	for len(queue) > 0 && scanned < shareBFSMaxDirs {
		if err := bfsCtx.Err(); err != nil {
			return false, err
		}
		cur := queue[0]
		queue = queue[1:]
		scanned++

		children, err := h.listAllShareFilesCtx(bfsCtx, cur)
		if err != nil {
			return false, err
		}
		h.shareScope.registerChildren(share.TargetID, children)

		for _, f := range children {
			if f == nil || !f.IsDir || f.ID == "" {
				continue
			}
			if f.ID == targetDirID {
				return true, nil
			}
			if !visited[f.ID] {
				visited[f.ID] = true
				queue = append(queue, f.ID)
			}
		}
	}

	return false, nil
}

func (h *Handler) verifyShareFileInScope(ctx context.Context, share *model.Share, targetFileID string) (bool, error) {
	if targetFileID == "" {
		return false, nil
	}
	if h.shareScope.allowFile(share.TargetID, targetFileID) {
		return true, nil
	}

	bfsCtx, cancel := context.WithTimeout(ctx, shareBFSTimeout)
	defer cancel()

	queue := []string{share.TargetID}
	visited := map[string]bool{share.TargetID: true}
	scanned := 0

	for len(queue) > 0 && scanned < shareBFSMaxDirs {
		if err := bfsCtx.Err(); err != nil {
			return false, err
		}
		cur := queue[0]
		queue = queue[1:]
		scanned++

		children, err := h.listAllShareFilesCtx(bfsCtx, cur)
		if err != nil {
			return false, err
		}
		h.shareScope.registerChildren(share.TargetID, children)

		for _, f := range children {
			if f == nil {
				continue
			}
			if !f.IsDir && (f.FID == targetFileID || f.ID == targetFileID) {
				return true, nil
			}
			if f.IsDir && f.ID != "" && !visited[f.ID] {
				visited[f.ID] = true
				queue = append(queue, f.ID)
			}
		}
	}

	return false, nil
}

// resolveShareFileID 强制校验客户端请求的 fileID 是否在当前分享授权范围内，根治跨目录/全盘 IDOR。
func (h *Handler) resolveShareFileID(c *gin.Context, share *model.Share, requestedID string) (string, bool) {
	if share.TargetType == "file" {
		if requestedID != "" && requestedID != "0" && requestedID != share.TargetID {
			c.JSON(http.StatusForbidden, model.APIResponse{
				Code:    403,
				Message: "无权访问该文件",
			})
			return "", false
		}
		return share.TargetID, true
	}

	// 文件夹分享必须显式指定文件 ID，并经子树范围核验
	if requestedID == "" || requestedID == "0" {
		c.JSON(http.StatusBadRequest, model.APIResponse{
			Code:    400,
			Message: "请指定要访问的文件",
		})
		return "", false
	}

	allowed, err := h.verifyShareFileInScope(c.Request.Context(), share, requestedID)
	if err != nil {
		c.JSON(http.StatusBadGateway, model.APIResponse{
			Code:    502,
			Message: "校验分享文件权限失败",
		})
		return "", false
	}
	if !allowed {
		c.JSON(http.StatusForbidden, model.APIResponse{
			Code:    403,
			Message: "无权访问分享目录之外的文件",
		})
		return "", false
	}
	return requestedID, true
}

// downloadQuotaDeduper 60 秒有界宽限窗口，避免视频 Range 播放重复扣减下载配额。
type downloadQuotaDeduper struct {
	mu      sync.Mutex
	entries map[string]time.Time
}

func newDownloadQuotaDeduper() *downloadQuotaDeduper {
	return &downloadQuotaDeduper{
		entries: make(map[string]time.Time),
	}
}

func (d *downloadQuotaDeduper) inWindow(key string) bool {
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	exp, ok := d.entries[key]
	if !ok {
		return false
	}
	if !now.Before(exp) {
		delete(d.entries, key)
		return false
	}
	return true
}

func (d *downloadQuotaDeduper) mark(key string) {
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, exists := d.entries[key]; !exists && len(d.entries) >= maxQuotaDeduperEntries {
		for k, exp := range d.entries {
			if !now.Before(exp) {
				delete(d.entries, k)
			}
		}
		if len(d.entries) >= maxQuotaDeduperEntries {
			var oldestKey string
			var oldestExp time.Time
			for k, exp := range d.entries {
				if oldestKey == "" || exp.Before(oldestExp) {
					oldestKey = k
					oldestExp = exp
				}
			}
			if oldestKey != "" {
				delete(d.entries, oldestKey)
			}
		}
	}
	d.entries[key] = now.Add(downloadQuotaWindow)
}

func (d *downloadQuotaDeduper) unmark(key string) {
	d.mu.Lock()
	delete(d.entries, key)
	d.mu.Unlock()
}

type quotaReceipt struct {
	shareID  int64
	dedupKey string
	consumed bool
}

// consumeShareDownloadQuota 按 60 秒宽限窗口 + SQL 原子更新扣减下载配额（加 quotaMu 防止同用户并发 Range 竞态误报 403）。
func (h *Handler) consumeShareDownloadQuota(c *gin.Context, share *model.Share, fileID string) (quotaReceipt, bool, error) {
	dedupKey := fmt.Sprintf("%d|%s|%s", share.ID, fileID, c.ClientIP())

	h.quotaMu.Lock()
	defer h.quotaMu.Unlock()

	if h.quotaDeduper.inWindow(dedupKey) {
		return quotaReceipt{shareID: share.ID, dedupKey: dedupKey, consumed: false}, true, nil
	}

	if share.MaxDownloads > 0 {
		ok, err := h.shareRepo.TryConsumeDownload(share.ID)
		if err != nil {
			return quotaReceipt{}, false, err
		}
		if !ok {
			return quotaReceipt{}, false, nil
		}
		h.quotaDeduper.mark(dedupKey)
		return quotaReceipt{shareID: share.ID, dedupKey: dedupKey, consumed: true}, true, nil
	}

	_ = h.shareRepo.IncrementDownloadCount(share.ID)
	h.quotaDeduper.mark(dedupKey)
	return quotaReceipt{shareID: share.ID, dedupKey: dedupKey, consumed: true}, true, nil
}

func (h *Handler) rollbackShareDownloadQuota(receipt quotaReceipt) {
	if !receipt.consumed {
		return
	}
	h.quotaMu.Lock()
	defer h.quotaMu.Unlock()
	_ = h.shareRepo.RollbackDownload(receipt.shareID)
	h.quotaDeduper.unmark(receipt.dedupKey)
}

func (h *Handler) recordShareDownloadLog(c *gin.Context, shareID int64, receipt quotaReceipt) {
	if !receipt.consumed || h.accessLogRepo == nil {
		return
	}
	_ = h.accessLogRepo.Create(&model.AccessLog{
		ShareID:   shareID,
		Action:    "download",
		IPAddress: c.ClientIP(),
		UserAgent: c.GetHeader("User-Agent"),
		Referer:   c.GetHeader("Referer"),
	})
}
