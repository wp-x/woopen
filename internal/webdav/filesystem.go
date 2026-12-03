package webdav

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"
	"woopen/internal/wopan"

	"golang.org/x/net/webdav"
)

// WopanFS 实现 webdav.FileSystem 接口
type WopanFS struct {
	client         *wopan.Client
	downloadClient *http.Client

	dirCacheMu  sync.RWMutex
	dirCache    map[string]*dirCacheEntry
	pathCacheMu sync.RWMutex
	pathCache   map[string]*pathCacheEntry

	// singleflight 合并并发的相同上游请求，避免缓存击穿把联通 API 打爆。
	listSF singleGroup
	urlSF  singleGroup

	// 下载链接缓存：联通链接有一定有效期，短 TTL 复用可大幅减少 GetDownloadURL 调用。
	urlCacheMu sync.RWMutex
	urlCache   map[string]urlCacheEntry

	// 有界短 TTL 内存临时文件表，用于承接 .DS_Store / .qspacesettings / ._* 等系统元数据文件。
	ephemeralMu    sync.RWMutex
	ephemeralFiles map[string]*ephemeralEntry
}

func defaultDownloadHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   32,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
	}
}

// NewWopanFS 创建新的 WebDAV 文件系统
func NewWopanFS(client *wopan.Client) *WopanFS {
	return &WopanFS{
		client:         client,
		downloadClient: defaultDownloadHTTPClient(),
		dirCache:       make(map[string]*dirCacheEntry),
		pathCache:      make(map[string]*pathCacheEntry),
		urlCache:       make(map[string]urlCacheEntry),
		ephemeralFiles: make(map[string]*ephemeralEntry),
	}
}

func (fs *WopanFS) rootFolderID() string {
	if fs.client == nil {
		return wopan.DefaultRootFolderID
	}
	return fs.client.RootFolderID()
}

type urlCacheEntry struct {
	url     string
	expires time.Time
}

// urlCacheTTL 保守取值，远小于联通下载链接实际有效期，避免返回过期链接。
const urlCacheTTL = 8 * time.Minute

// DownloadURL 返回文件下载直链，带缓存 + singleflight 去重。
// WebDAV 客户端会对同一文件密集发起 HEAD/GET，直连每次都锁 metaMu 打上游，
// 这里合并并短时缓存，是挂载不卡的关键。
func (fs *WopanFS) DownloadURL(fileID string) (string, error) {
	return fs.DownloadURLCtx(context.Background(), fileID)
}

// DownloadURLCtx 返回文件下载直链（支持 context），带缓存 + singleflight 去重。
func (fs *WopanFS) DownloadURLCtx(ctx context.Context, fileID string) (string, error) {
	now := time.Now()
	fs.urlCacheMu.RLock()
	e, ok := fs.urlCache[fileID]
	fs.urlCacheMu.RUnlock()
	if ok {
		if now.Before(e.expires) {
			return e.url, nil
		}
		fs.urlCacheMu.Lock()
		if cur, exists := fs.urlCache[fileID]; exists && !now.Before(cur.expires) {
			delete(fs.urlCache, fileID)
		}
		fs.urlCacheMu.Unlock()
	}

	v, err, _ := fs.urlSF.Do(fileID, func() (interface{}, error) {
		urlStr, err := fs.client.GetDownloadURLCtx(ctx, fileID)
		if err != nil {
			return "", err
		}
		fs.setURLCacheEntry(fileID, urlStr)
		return urlStr, nil
	})
	if err != nil {
		return "", err
	}
	urlStr, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("unexpected singleflight download URL type")
	}
	return urlStr, nil
}

func (fs *WopanFS) setURLCacheEntry(fileID, urlStr string) {
	now := time.Now()
	fs.urlCacheMu.Lock()
	if _, exists := fs.urlCache[fileID]; !exists && len(fs.urlCache) >= maxCacheEntries {
		for k, v := range fs.urlCache {
			if !now.Before(v.expires) {
				delete(fs.urlCache, k)
			}
		}
		if len(fs.urlCache) >= maxCacheEntries {
			var oldestKey string
			var oldestExp time.Time
			for k, v := range fs.urlCache {
				if oldestKey == "" || v.expires.Before(oldestExp) {
					oldestKey = k
					oldestExp = v.expires
				}
			}
			if oldestKey != "" {
				delete(fs.urlCache, oldestKey)
			}
		}
	}
	fs.urlCache[fileID] = urlCacheEntry{url: urlStr, expires: now.Add(urlCacheTTL)}
	fs.urlCacheMu.Unlock()
}

// Mkdir 创建目录
func (fs *WopanFS) Mkdir(ctx context.Context, name string, perm os.FileMode) error {
	cleanName := normalizePath(name)
	if cleanName == "/" || cleanName == "." {
		return os.ErrExist
	}

	if _, _, info, err := fs.lookupPath(ctx, cleanName); err == nil && info != nil {
		return os.ErrExist
	}

	parentPath := path.Dir(cleanName)
	dirName := path.Base(cleanName)

	// 获取父目录ID
	parentID, err := fs.getFileIDByPath(ctx, parentPath)
	if err != nil {
		return err
	}

	_, err = fs.client.CreateDirectoryCtx(ctx, parentID, dirName)
	if err != nil {
		return err
	}
	fs.invalidateDirCache(parentID)
	fs.invalidatePathCache(cleanName)
	return nil
}

// OpenFile 打开文件
func (fs *WopanFS) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	cleanName := normalizePath(name)

	if cleanName == "/" || cleanName == "." {
		return fs.openDirectory(ctx, cleanName)
	}

	// 系统元数据文件（.DS_Store / .qspacesettings / ._*）由短 TTL 内存临时表承接，保证读写删除自洽
	if isIgnoredName(cleanName) {
		entry, exists := fs.getEphemeral(cleanName)
		if exists {
			if (flag&os.O_CREATE) != 0 && (flag&os.O_EXCL) != 0 {
				return nil, os.ErrExist
			}
			writable := (flag&os.O_WRONLY) != 0 || (flag&os.O_RDWR) != 0 || (flag&os.O_TRUNC) != 0
			if (flag & os.O_TRUNC) != 0 {
				return newEphemeralFile(fs, cleanName, nil, time.Now(), true), nil
			}
			return newEphemeralFile(fs, cleanName, entry.data, entry.modTime, writable), nil
		}
		if (flag & os.O_CREATE) == 0 {
			return nil, os.ErrNotExist
		}
		return newEphemeralFile(fs, cleanName, nil, time.Now(), true), nil
	}

	id, parentID, info, err := fs.lookupPath(ctx, cleanName)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	if os.IsNotExist(err) || info == nil {
		if (flag & os.O_CREATE) == 0 {
			return nil, os.ErrNotExist
		}
		parentPath := path.Dir(cleanName)
		newParentID, parentErr := fs.getFileIDByPath(ctx, parentPath)
		if parentErr != nil {
			return nil, parentErr
		}
		return fs.createFile(ctx, createFileParams{
			name:     cleanName,
			flag:     flag,
			perm:     perm,
			parentID: newParentID,
		})
	}

	if info.IsDir {
		return fs.openDirectory(ctx, cleanName)
	}

	return fs.openExistingFile(openExistingFileParams{
		ctx:        ctx,
		name:       cleanName,
		fileID:     id,
		downloadID: DownloadIDFor(info),
		parentID:   parentID,
		info:       fs.fileInfoFromModel(info),
		flag:       flag,
	})
}

// RemoveAll 删除文件或目录
func (fs *WopanFS) RemoveAll(ctx context.Context, name string) error {
	cleanName := normalizePath(name)
	if cleanName == "/" || cleanName == "." {
		return fmt.Errorf("refuse to delete root")
	}

	if isIgnoredName(cleanName) {
		fs.deleteEphemeral(cleanName)
		return nil
	}

	_, parentID, info, err := fs.lookupPath(ctx, cleanName)
	if err != nil {
		return err
	}
	if info == nil {
		return os.ErrNotExist
	}
	if err := fs.client.Delete(ctx, info.IsDir, info.ID); err != nil {
		return err
	}
	if !info.IsDir {
		fs.invalidateURLCache(info.ID)
		if fid := DownloadIDFor(info); fid != "" && fid != info.ID {
			fs.invalidateURLCache(fid)
		}
	}
	if parentID != "" {
		fs.invalidateDirCache(parentID)
	}
	if info.IsDir {
		fs.invalidatePathPrefix(cleanName)
		return nil
	}
	fs.invalidatePathCache(cleanName)
	return nil
}

// Rename 重命名文件或目录
func (fs *WopanFS) Rename(ctx context.Context, oldName, newName string) error {
	cleanOld := normalizePath(oldName)
	cleanNew := normalizePath(newName)
	if cleanOld == "/" || cleanOld == "." || cleanNew == "/" || cleanNew == "." {
		return fmt.Errorf("invalid rename")
	}
	if cleanOld == cleanNew {
		return nil
	}
	if strings.HasPrefix(cleanNew, cleanOld+"/") {
		return os.ErrInvalid
	}
	if err := validateTargetParent(cleanNew); err != nil {
		return err
	}

	if isIgnoredName(cleanOld) {
		entry, ok := fs.getEphemeral(cleanOld)
		if !ok {
			return os.ErrNotExist
		}
		if !isIgnoredName(cleanNew) {
			return os.ErrInvalid
		}
		fs.putEphemeral(cleanNew, entry.data, time.Now())
		fs.deleteEphemeral(cleanOld)
		return nil
	}

	// Do not overwrite existing targets implicitly.
	if _, _, _, err := fs.lookupPath(ctx, cleanNew); err == nil {
		return os.ErrExist
	}

	id, oldParentID, info, err := fs.lookupPath(ctx, cleanOld)
	if err != nil {
		return err
	}
	if info == nil {
		return os.ErrNotExist
	}

	oldBase := path.Base(cleanOld)
	newBase := path.Base(cleanNew)
	newParentPath := path.Dir(cleanNew)
	newParentID, err := fs.getFileIDByPath(ctx, newParentPath)
	if err != nil {
		return err
	}

	needInvalidate := false
	defer func() {
		if !needInvalidate {
			return
		}
		if oldParentID != "" {
			fs.invalidateDirCache(oldParentID)
		}
		if newParentID != "" {
			fs.invalidateDirCache(newParentID)
		}
		if info.IsDir {
			fs.invalidatePathPrefix(cleanOld)
			fs.invalidatePathPrefix(cleanNew)
		} else {
			fs.invalidatePathCache(cleanOld)
			fs.invalidatePathCache(cleanNew)
		}
	}()

	// If parent differs, move first.
	if newParentID != oldParentID {
		if err := fs.client.Move(ctx, info.IsDir, id, newParentID); err != nil {
			return err
		}
		needInvalidate = true
	}

	// Then rename if needed.
	if oldBase != newBase {
		if err := fs.client.Rename(ctx, info.IsDir, id, newBase); err != nil {
			return err
		}
		needInvalidate = true
	}

	return nil
}

// Stat 获取文件信息
func (fs *WopanFS) Stat(ctx context.Context, name string) (os.FileInfo, error) {
	cleanName := normalizePath(name)

	// 根目录
	if cleanName == "/" || cleanName == "." {
		return &fileInfo{
			name:    "/",
			size:    0,
			mode:    os.ModeDir | 0755,
			modTime: time.Now(),
			isDir:   true,
		}, nil
	}

	if isIgnoredName(cleanName) {
		entry, ok := fs.getEphemeral(cleanName)
		if !ok {
			return nil, os.ErrNotExist
		}
		return &fileInfo{
			name:    path.Base(cleanName),
			size:    int64(len(entry.data)),
			mode:    0644,
			modTime: entry.modTime,
			isDir:   false,
		}, nil
	}

	// 先确认该路径存在（同时可区分 NotExist）
	_, _, info, err := fs.lookupPath(ctx, cleanName)
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, os.ErrNotExist
	}

	return fs.fileInfoFromModel(info), nil
}
