package wopan

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
	"woopen/internal/model"

	"github.com/OpenListTeam/wopan-sdk-go"
	"resty.dev/v3"
)

var cstZone = time.FixedZone("CST", 8*3600)

// ListFiles 获取文件列表（个人云）
func (c *Client) ListFiles(dirID string, page, pageSize int) ([]*model.FileInfo, error) {
	return c.ListFilesCtx(context.Background(), ListFilesOptions{DirID: dirID, Page: page, PageSize: pageSize})
}

type ListFilesOptions struct {
	DirID    string
	Page     int
	PageSize int
}

// ListFilesCtx 在挂载请求取消时取消上游请求，分页保持从 1 开始。
func (c *Client) ListFilesCtx(ctx context.Context, opts ListFilesOptions) ([]*model.FileInfo, error) {
	c.metaMu.Lock()
	defer c.metaMu.Unlock()

	client, err := c.getMetaClient()
	if err != nil {
		return nil, err
	}
	c.syncClientTokens(client)
	usedAccessToken := c.GetAccessToken()

	dirID := opts.DirID
	if dirID == "" {
		dirID = c.RootFolderID()
	}

	// Debug log: opt-in to avoid spamming logs under WebDAV.
	if os.Getenv("WOOPEN_WOPAN_DEBUG") == "1" {
		fmt.Printf("[DEBUG] ListFiles: dirID='%s', page=%d\n", dirID, opts.Page)
	}
	pageNum := opts.Page - 1
	if pageNum < 0 {
		pageNum = 0
	}
	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = 100
	}

	params := listFilesParams{
		ctx:      ctx,
		dirID:    dirID,
		pageNum:  pageNum,
		pageSize: pageSize,
	}
	files, err := c.listFilesLocked(client, params)
	if err != nil && isLoginFailed(err) {
		if refreshErr := c.refreshIfNeeded(client, usedAccessToken); refreshErr != nil {
			return nil, refreshErr
		}
		files, err = c.listFilesLocked(client, params)
	}
	return files, err
}

type listFilesParams struct {
	ctx      context.Context
	dirID    string
	pageNum  int
	pageSize int
}

// listFilesLocked 内部获取文件列表（需要持有锁）
func (c *Client) listFilesLocked(client *wopan.WoClient, params listFilesParams) ([]*model.FileInfo, error) {
	var data *wopan.QueryAllFilesData
	err := safeSDKCall(func() error {
		var callErr error
		data, callErr = client.QueryAllFilesPersonal(
			params.dirID,
			params.pageNum,
			params.pageSize,
			0, // 默认排序
			func(req *resty.Request) {
				req.SetContext(params.ctx)
			},
		)
		return callErr
	})
	if err != nil {
		return nil, fmt.Errorf("获取文件列表失败: %w", err)
	}

	if os.Getenv("WOOPEN_WOPAN_DEBUG") == "1" {
		fmt.Printf("[DEBUG] QueryAllFiles returned %d items\n", len(data.Files))
		for i, f := range data.Files {
			if i < 5 {
				fmt.Printf("[DEBUG] Item %d: Name=%s, ID=%s, Type=%d, ParentID=%s\n", i, f.Name, f.Id, f.Type, f.Fid)
			}
		}
	}

	files := make([]*model.FileInfo, 0, len(data.Files))
	for _, f := range data.Files {
		// API 返回的时间格式为东八区 "yyyyMMddHHmmss"，例如 "20241009162834"
		modTime, _ := time.ParseInLocation("20060102150405", f.CreateTime, cstZone)
		files = append(files, &model.FileInfo{
			ID:       f.Id,
			FID:      f.Fid,
			Name:     f.Name,
			Size:     f.Size,
			IsDir:    f.Type == 0, // Type 0 表示目录
			ModTime:  modTime,
			ParentID: params.dirID,
		})
	}
	return files, nil
}

// GetDownloadURL 获取下载链接
func (c *Client) GetDownloadURL(fileID string) (string, error) {
	return c.GetDownloadURLCtx(context.Background(), fileID)
}

// GetDownloadURLCtx 获取下载链接（支持 context 取消）
func (c *Client) GetDownloadURLCtx(ctx context.Context, fileID string) (string, error) {
	c.metaMu.Lock()
	defer c.metaMu.Unlock()

	client, err := c.getMetaClient()
	if err != nil {
		return "", err
	}
	c.syncClientTokens(client)
	usedAccessToken := c.GetAccessToken()

	downloadURL, err := c.getDownloadURLLocked(ctx, client, fileID)
	if err != nil && isLoginFailed(err) {
		if refreshErr := c.refreshIfNeeded(client, usedAccessToken); refreshErr != nil {
			return "", refreshErr
		}
		downloadURL, err = c.getDownloadURLLocked(ctx, client, fileID)
	}
	return downloadURL, err
}

func (c *Client) getDownloadURLLocked(ctx context.Context, client *wopan.WoClient, fileID string) (string, error) {
	var res *wopan.GetDownloadUrlV2Data
	err := safeSDKCall(func() error {
		var callErr error
		res, callErr = client.GetDownloadUrlV2([]string{fileID}, func(req *resty.Request) {
			req.SetContext(ctx)
		})
		return callErr
	})
	if err != nil {
		return "", fmt.Errorf("获取下载链接失败: %w", err)
	}
	if res == nil || len(res.List) == 0 {
		return "", fmt.Errorf("未找到下载链接")
	}
	return sanitizeDownloadURL(res.List[0].DownloadUrl), nil
}

func sanitizeDownloadURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.RawQuery == "" {
		return raw
	}
	parts := strings.Split(u.RawQuery, "&")
	changed := false
	for i, part := range parts {
		if !strings.HasPrefix(part, "fid=") {
			continue
		}
		val := strings.TrimPrefix(part, "fid=")
		// 保留原始的 '+'（QueryUnescape 会把 '+' 视为空格）
		normalized := strings.ReplaceAll(val, "+", "%2B")
		decoded, err := url.QueryUnescape(normalized)
		if err != nil {
			decoded = val
		}
		encoded := url.QueryEscape(decoded)
		if encoded != val {
			parts[i] = "fid=" + encoded
			changed = true
		}
	}
	if !changed {
		return raw
	}
	u.RawQuery = strings.Join(parts, "&")
	return u.String()
}
