package webdav

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"time"
)

const maxForwardSeekDiscard int64 = 64 * 1024

// wopanFile 实现 webdav.File 接口（文件）
type wopanFile struct {
	fs     *WopanFS
	ctx    context.Context
	name   string
	fileID string
	// downloadID 是获取下载直链用的 fid（联通接口只认 fid），与操作接口使用的 id 区分。
	downloadID string
	parentID   string
	fileName   string
	flag       int
	isNew      bool
	fileInfo   os.FileInfo
	reader     io.ReadCloser

	// overwriteFileID is set when this handle represents an overwrite operation
	// (write to an existing file). We upload a new object and then delete the old one.
	overwriteFileID string

	// read position (for Range requests)
	position int64

	// tmp is used to spool writes to disk to avoid holding the entire content in memory.
	tmp      *os.File
	tmpPath  string
	writeLen int64
	writeErr error
	modTime  time.Time
}

// Close 关闭文件
func (f *wopanFile) Close() error {
	defer func() {
		if f.tmp != nil {
			_ = f.tmp.Close()
			f.tmp = nil
		}
		if f.tmpPath != "" {
			_ = os.Remove(f.tmpPath)
			f.tmpPath = ""
		}
	}()

	var closeErr error
	if f.reader != nil {
		closeErr = f.reader.Close()
		f.reader = nil
	}

	if !f.isNew {
		return closeErr
	}

	// 写入出错或请求上下文取消（含短包截断检测）：立即中止，严禁上传半截文件或删除原文件！
	if f.writeErr != nil {
		return f.writeErr
	}
	if f.ctx != nil && f.ctx.Err() != nil {
		return f.ctx.Err()
	}

	// 0 字节文件创建：若未发生任何 Write，仍创建空临时文件以满足 UploadFile 的 ReadSeeker 要求。
	if f.tmp == nil {
		if err := f.initTmp(); err != nil {
			return err
		}
	}
	if err := f.upload(); err != nil {
		return err
	}
	return closeErr
}

// Read 读取文件内容
func (f *wopanFile) Read(p []byte) (n int, err error) {
	if f.fileInfo != nil && f.position >= f.fileInfo.Size() {
		return 0, io.EOF
	}

	if f.reader == nil {
		if err := f.openReader(); err != nil {
			return 0, err
		}
	}

	n, err = f.reader.Read(p)
	f.position += int64(n)
	return n, err
}

func (f *wopanFile) openReader() error {
	downloadID := f.downloadID
	if downloadID == "" {
		downloadID = f.fileID
	}
	ctx := f.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	httpClient := f.fs.downloadClient
	if httpClient == nil {
		httpClient = defaultDownloadHTTPClient()
	}

	for attempt := 0; attempt < 2; attempt++ {
		downloadURL, err := f.fs.DownloadURLCtx(ctx, downloadID)
		if err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
		if err != nil {
			return err
		}
		if f.position > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", f.position))
		}

		resp, err := httpClient.Do(req)
		if err != nil {
			return err
		}

		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			_ = resp.Body.Close()
			return io.EOF
		}

		// 缓存签名直链过期或鉴权失效时，清缓存并刷新直链重试一次
		if (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) && attempt == 0 {
			_ = resp.Body.Close()
			f.fs.invalidateURLCache(downloadID)
			continue
		}

		if f.position > 0 {
			if resp.StatusCode != http.StatusPartialContent {
				_ = resp.Body.Close()
				return fmt.Errorf("下载失败（预期 206 Partial Content）: %s", resp.Status)
			}
		} else {
			if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
				_ = resp.Body.Close()
				return fmt.Errorf("下载失败: %s", resp.Status)
			}
		}

		f.reader = resp.Body
		return nil
	}

	return fmt.Errorf("下载失败: 重试后仍无法打开数据流")
}

// Write 写入文件内容
func (f *wopanFile) Write(p []byte) (n int, err error) {
	if !f.isNew {
		return 0, os.ErrPermission
	}
	if f.ctx != nil && f.ctx.Err() != nil {
		f.writeErr = f.ctx.Err()
		return 0, f.writeErr
	}
	if err := f.initTmp(); err != nil {
		f.writeErr = err
		return 0, err
	}
	n, err = f.tmp.Write(p)
	f.writeLen += int64(n)
	f.modTime = time.Now()
	if err != nil {
		f.writeErr = err
	}
	return n, err
}

// Seek 移动文件指针
func (f *wopanFile) Seek(offset int64, whence int) (int64, error) {
	// Read seek: adjust range position and reopen reader on next Read.
	// Write seek is not supported; most WebDAV clients do sequential writes.
	if f.isNew || f.tmp != nil {
		return 0, fmt.Errorf("Seek for write not supported")
	}

	var newPos int64
	switch whence {
	case io.SeekStart:
		newPos = offset
	case io.SeekCurrent:
		newPos = f.position + offset
	case io.SeekEnd:
		if f.fileInfo == nil {
			return 0, os.ErrInvalid
		}
		newPos = f.fileInfo.Size() + offset
	default:
		return 0, os.ErrInvalid
	}
	if newPos < 0 {
		return 0, os.ErrInvalid
	}
	if newPos == f.position {
		return f.position, nil
	}

	// 正向小步跳过（<= 64 KiB）时直接从当前流丢弃，避免重建 HTTP Range 连接
	if f.reader != nil && newPos > f.position && newPos-f.position <= maxForwardSeekDiscard {
		delta := newPos - f.position
		discarded, err := io.CopyN(io.Discard, f.reader, delta)
		f.position += discarded
		if err == nil {
			return f.position, nil
		}
		_ = f.reader.Close()
		f.reader = nil
	}

	f.position = newPos
	if f.reader != nil {
		_ = f.reader.Close()
		f.reader = nil
	}
	return f.position, nil
}

// Readdir 读取目录内容（文件不支持）
func (f *wopanFile) Readdir(count int) ([]os.FileInfo, error) {
	return nil, os.ErrInvalid
}

// Stat 获取文件信息
func (f *wopanFile) Stat() (os.FileInfo, error) {
	// 写入句柄优先返回当前写入长度与非零修改时间（包括覆盖写场景）
	if f.isNew {
		modTime := f.modTime
		if modTime.IsZero() {
			modTime = time.Now()
		}
		return &fileInfo{
			name:    f.fileName,
			size:    f.writeLen,
			mode:    0644,
			modTime: modTime,
			isDir:   false,
		}, nil
	}

	if f.fileInfo != nil {
		return f.fileInfo, nil
	}

	return nil, os.ErrNotExist
}

// upload 上传文件到云盘（覆盖写顺序：先上传新文件 -> 再删旧文件与直链缓存 -> 最后失效目录与路径缓存）
func (f *wopanFile) upload() error {
	if f.tmp == nil {
		return fmt.Errorf("no temp file")
	}
	if _, err := f.tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}

	uploadCtx := f.ctx
	if uploadCtx == nil {
		uploadCtx = context.Background()
	}

	_, err := f.fs.client.UploadFile(
		uploadCtx,
		f.parentID,
		f.fileName,
		"application/octet-stream",
		f.writeLen,
		f.tmp,
		nil,
	)
	if err != nil {
		return err
	}

	if f.overwriteFileID != "" {
		_ = f.fs.client.Delete(context.Background(), false, f.overwriteFileID)
		f.fs.invalidateURLCache(f.overwriteFileID)
		if f.downloadID != "" && f.downloadID != f.overwriteFileID {
			f.fs.invalidateURLCache(f.downloadID)
		}
	}

	if f.parentID != "" {
		f.fs.invalidateDirCache(f.parentID)
	}
	f.fs.invalidatePathCache(f.name)
	return nil
}

func (f *wopanFile) initTmp() error {
	if f.tmp != nil {
		return nil
	}
	tmp, err := os.CreateTemp("", "woopen-webdav-*"+filepath.Ext(f.fileName))
	if err != nil {
		return err
	}
	f.tmp = tmp
	f.tmpPath = tmp.Name()
	return nil
}

// wopanDir 实现 webdav.File 接口（目录）
type wopanDir struct {
	name     string
	modTime  time.Time
	files    []os.FileInfo
	position int
}

// Close 关闭目录
func (d *wopanDir) Close() error {
	return nil
}

// Read 读取目录内容（目录不支持）
func (d *wopanDir) Read(p []byte) (n int, err error) {
	return 0, os.ErrInvalid
}

// Write 写入目录内容（目录不支持）
func (d *wopanDir) Write(p []byte) (n int, err error) {
	return 0, os.ErrInvalid
}

// Seek 移动目录指针
func (d *wopanDir) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		d.position = int(offset)
	case io.SeekCurrent:
		d.position += int(offset)
	case io.SeekEnd:
		d.position = len(d.files) + int(offset)
	default:
		return 0, os.ErrInvalid
	}

	if d.position < 0 {
		d.position = 0
	}
	if d.position > len(d.files) {
		d.position = len(d.files)
	}

	return int64(d.position), nil
}

// Readdir 读取目录内容
func (d *wopanDir) Readdir(count int) ([]os.FileInfo, error) {
	if d.position >= len(d.files) {
		if count <= 0 {
			return nil, nil
		}
		return nil, io.EOF
	}

	if count <= 0 {
		// 返回所有剩余文件
		files := d.files[d.position:]
		d.position = len(d.files)
		return files, nil
	}

	// 返回指定数量的文件
	end := d.position + count
	if end > len(d.files) {
		end = len(d.files)
	}

	files := d.files[d.position:end]
	d.position = end

	if d.position >= len(d.files) {
		return files, io.EOF
	}

	return files, nil
}

// Stat 获取目录信息
func (d *wopanDir) Stat() (os.FileInfo, error) {
	modTime := d.modTime
	if modTime.IsZero() {
		modTime = time.Now()
	}
	return &fileInfo{
		name:    path.Base(d.name),
		size:    0,
		mode:    os.ModeDir | 0755,
		modTime: modTime,
		isDir:   true,
	}, nil
}
