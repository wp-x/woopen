package webdav

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"
	"time"
	"woopen/internal/model"

	"golang.org/x/net/webdav"
)

type createFileParams struct {
	name     string
	flag     int
	perm     os.FileMode
	parentID string
}

// createFile 创建新文件
func (fs *WopanFS) createFile(ctx context.Context, params createFileParams) (webdav.File, error) {
	cleanName := normalizePath(params.name)
	if isIgnoredName(cleanName) {
		return newEphemeralFile(fs, cleanName, nil, time.Now(), true), nil
	}
	fileName := path.Base(cleanName)
	parentID := params.parentID
	if parentID == "" {
		parentPath := path.Dir(cleanName)
		id, err := fs.getFileIDByPath(ctx, parentPath)
		if err != nil {
			return nil, err
		}
		parentID = id
	}

	return &wopanFile{
		fs:       fs,
		ctx:      ctx,
		name:     cleanName,
		parentID: parentID,
		fileName: fileName,
		flag:     params.flag,
		isNew:    true,
		modTime:  time.Now(),
		// Use temp file spooling for WebDAV writes; avoid holding everything in memory.
	}, nil
}

type openExistingFileParams struct {
	ctx        context.Context
	name       string
	fileID     string
	downloadID string
	parentID   string
	info       os.FileInfo
	flag       int
}

// openExistingFile 打开已存在的文件
func (fs *WopanFS) openExistingFile(params openExistingFileParams) (webdav.File, error) {
	if params.info == nil {
		return nil, os.ErrNotExist
	}
	if (params.flag&os.O_CREATE) != 0 && (params.flag&os.O_EXCL) != 0 {
		return nil, os.ErrExist
	}
	if isIgnoredName(params.name) {
		writable := (params.flag&os.O_WRONLY) != 0 || (params.flag&os.O_RDWR) != 0 || (params.flag&os.O_TRUNC) != 0
		if entry, ok := fs.getEphemeral(params.name); ok {
			if (params.flag & os.O_TRUNC) != 0 {
				return newEphemeralFile(fs, params.name, nil, time.Now(), true), nil
			}
			return newEphemeralFile(fs, params.name, entry.data, entry.modTime, writable), nil
		}
		return newEphemeralFile(fs, params.name, nil, time.Now(), writable), nil
	}
	if params.info.IsDir() {
		return nil, os.ErrInvalid
	}

	// If opened for writing, implement overwrite by uploading a new file and deleting the old one.
	if (params.flag&os.O_WRONLY) != 0 || (params.flag&os.O_RDWR) != 0 || (params.flag&os.O_TRUNC) != 0 {
		return &wopanFile{
			fs:              fs,
			ctx:             params.ctx,
			name:            params.name,
			fileID:          params.fileID,
			downloadID:      params.downloadID,
			overwriteFileID: params.fileID,
			parentID:        params.parentID,
			fileName:        path.Base(params.name),
			flag:            params.flag,
			isNew:           true, // treat as "new upload on Close"
			fileInfo:        params.info,
			modTime:         time.Now(),
		}, nil
	}

	return &wopanFile{
		fs:         fs,
		ctx:        params.ctx,
		name:       params.name,
		fileID:     params.fileID,
		downloadID: params.downloadID,
		flag:       params.flag,
		isNew:      false,
		fileInfo:   params.info,
	}, nil
}

// DownloadIDFor 返回用于获取下载链接的标识：联通下载接口要求 fid，
// 列表返回的 id 会被拒绝（rsp_code 1000）；fid 缺失时回退 id 保持旧行为。
func DownloadIDFor(info *model.FileInfo) string {
	if info == nil {
		return ""
	}
	if info.FID != "" {
		return info.FID
	}
	return info.ID
}

// openDirectory 打开目录
func (fs *WopanFS) openDirectory(ctx context.Context, name string) (webdav.File, error) {
	dirID, err := fs.getFileIDByPath(ctx, name)
	if err != nil {
		return nil, err
	}

	files, err := fs.listAllInDirCached(ctx, dirID)
	if err != nil {
		return nil, err
	}
	fs.primeChildPathCache(name, dirID, files)

	now := time.Now()
	fileInfos := make([]os.FileInfo, 0, len(files))
	for _, f := range files {
		if f == nil || isIgnoredName(f.Name) {
			continue
		}
		modTime := f.ModTime
		if modTime.IsZero() {
			modTime = now
		}
		fileInfos = append(fileInfos, &fileInfo{
			name:    f.Name,
			size:    f.Size,
			mode:    fs.getFileMode(f),
			modTime: modTime,
			isDir:   f.IsDir,
		})
	}

	// 将仍在有效期内的系统元数据临时文件（如 .DS_Store / ._*）并入目录列表，保证客户端自洽
	fileInfos = append(fileInfos, fs.listEphemeralInDir(name)...)

	return &wopanDir{
		name:    name,
		modTime: now,
		files:   fileInfos,
	}, nil
}

// getFileMode 获取文件模式
func (fs *WopanFS) getFileMode(f *model.FileInfo) os.FileMode {
	if f.IsDir {
		return os.ModeDir | 0755
	}
	return 0644
}

func (fs *WopanFS) fileInfoFromModel(info *model.FileInfo) os.FileInfo {
	if info == nil {
		return nil
	}
	modTime := info.ModTime
	if modTime.IsZero() {
		modTime = time.Now()
	}
	return &fileInfo{
		name:    info.Name,
		size:    info.Size,
		mode:    fs.getFileMode(info),
		modTime: modTime,
		isDir:   info.IsDir,
	}
}

func isIgnoredName(name string) bool {
	base := path.Base(name)
	if base == ".DS_Store" || base == ".qspacesettings" {
		return true
	}
	return strings.HasPrefix(base, "._")
}

// fileInfo 实现 os.FileInfo 接口
type fileInfo struct {
	name    string
	size    int64
	mode    os.FileMode
	modTime time.Time
	isDir   bool
}

func (fi *fileInfo) Name() string       { return fi.name }
func (fi *fileInfo) Size() int64        { return fi.size }
func (fi *fileInfo) Mode() os.FileMode  { return fi.mode }
func (fi *fileInfo) ModTime() time.Time { return fi.modTime }
func (fi *fileInfo) IsDir() bool        { return fi.isDir }
func (fi *fileInfo) Sys() interface{}   { return nil }

// validateTargetParent ensures WebDAV rename/move doesn't try to create nested invalid targets.
func validateTargetParent(p string) error {
	p = path.Clean(p)
	if p == "" || p == "." {
		return fmt.Errorf("invalid path")
	}
	return nil
}
