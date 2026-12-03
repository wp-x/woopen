package wopan

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"
	"woopen/internal/model"

	"github.com/OpenListTeam/wopan-sdk-go"
)

// UploadFile 上传文件到指定目录
func (c *Client) UploadFile(ctx context.Context, parentID, fileName, contentType string, size int64, content io.Reader, onProgress func(uploaded, total int64)) (*model.FileInfo, error) {
	// 进入重试逻辑前将非 ReadSeeker 流落盘至临时文件，防止大文件 OOM 且确保刷新重试时不会上传 0 字节文件。
	var seeker io.ReadSeeker
	if rs, ok := content.(io.ReadSeeker); ok {
		seeker = rs
	} else {
		tmpFile, err := os.CreateTemp("", "woopen-upload-*")
		if err != nil {
			return nil, fmt.Errorf("创建上传临时文件失败: %w", err)
		}
		tmpPath := tmpFile.Name()
		defer func() {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}()
		written, err := io.Copy(tmpFile, content)
		if err != nil {
			return nil, fmt.Errorf("写入上传临时文件失败: %w", err)
		}
		seeker = tmpFile
		size = written
	}

	c.uploadMu.Lock()
	defer c.uploadMu.Unlock()

	client, err := c.getUploadClient()
	if err != nil {
		return nil, err
	}
	c.syncClientTokens(client)
	usedAccessToken := c.GetAccessToken()

	// 如果没有指定父目录ID，使用根目录
	if parentID == "" {
		parentID = c.RootFolderID()
	}

	params := uploadParams{
		ctx:         ctx,
		parentID:    parentID,
		fileName:    fileName,
		contentType: contentType,
		size:        size,
		seeker:      seeker,
		onProgress:  onProgress,
	}

	// 调用SDK的Upload2C方法
	result, err := c.uploadFileLocked(client, params)
	if err != nil && isLoginFailed(err) {
		if refreshErr := c.refreshIfNeeded(client, usedAccessToken); refreshErr != nil {
			return nil, refreshErr
		}
		result, err = c.uploadFileLocked(client, params)
	}
	return result, err
}

type uploadParams struct {
	ctx         context.Context
	parentID    string
	fileName    string
	contentType string
	size        int64
	seeker      io.ReadSeeker
	onProgress  func(uploaded, total int64)
}

// uploadFileLocked 内部上传文件方法（需要持有锁）
func (c *Client) uploadFileLocked(client *wopan.WoClient, params uploadParams) (*model.FileInfo, error) {
	contentType := params.contentType
	size := params.size

	// SDK 期望从头开始读取
	if _, err := params.seeker.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("重置上传流失败: %w", err)
	}

	// ContentType 允许为空；为空时让服务器/SDK 兜底
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// 构建上传文件参数
	uploadFile := wopan.Upload2CFile{
		Name:        params.fileName,
		Size:        size,
		Content:     params.seeker,
		ContentType: contentType,
	}

	// 构建上传选项（RetryTimes 让 SDK 在分片级别自动重试，解决首次连接 EOF 问题）
	uploadOption := wopan.Upload2COption{
		Ctx:        params.ctx,
		RetryTimes: 2,
		OnProgress: func(uploaded, total int64) {
			if params.onProgress != nil {
				params.onProgress(uploaded, total)
			}
		},
	}

	var fileID string
	err := safeSDKCall(func() error {
		var callErr error
		fileID, callErr = client.Upload2C(wopan.SpaceTypePersonal, uploadFile, params.parentID, "", uploadOption)
		return callErr
	})
	if err != nil {
		return nil, fmt.Errorf("上传文件失败: %w", err)
	}

	// 转换为内部文件信息格式
	// Upload2C 返回的就是文件的 fid（下载/直连用它），不是普通 id
	fileInfo := &model.FileInfo{
		ID:       fileID,
		FID:      fileID,
		Name:     params.fileName,
		Size:     size,
		IsDir:    false,
		ModTime:  time.Now(),
		ParentID: params.parentID,
	}

	return fileInfo, nil
}
