package webdav

import (
	"io"
	"os"
	"path"
	"time"
)

const (
	ephemeralMaxFiles = 256
	ephemeralFileTTL  = 120 * time.Second
	ephemeralMaxSize  = 1 << 20 // 单个系统元数据临时文件上限 1 MiB
)

type ephemeralEntry struct {
	data    []byte
	modTime time.Time
	expires time.Time
}

type noopFile struct {
	fs       *WopanFS
	name     string
	data     []byte
	pos      int64
	modTime  time.Time
	writable bool
}

func newEphemeralFile(fs *WopanFS, name string, initial []byte, modTime time.Time, writable bool) *noopFile {
	if modTime.IsZero() {
		modTime = time.Now()
	}
	var buf []byte
	if len(initial) > 0 {
		buf = make([]byte, len(initial))
		copy(buf, initial)
	}
	return &noopFile{
		fs:       fs,
		name:     normalizePath(name),
		data:     buf,
		modTime:  modTime,
		writable: writable,
	}
}

// Close 关闭文件；可写句柄关闭时回写到短 TTL 内存表。
func (f *noopFile) Close() error {
	if f.writable && f.fs != nil {
		f.fs.putEphemeral(f.name, f.data, f.modTime)
	}
	return nil
}

// Read 读取内存临时文件内容
func (f *noopFile) Read(p []byte) (n int, err error) {
	if f.pos >= int64(len(f.data)) {
		return 0, io.EOF
	}
	n = copy(p, f.data[f.pos:])
	f.pos += int64(n)
	return n, nil
}

// Write 写入内存临时文件内容（受 ephemeralMaxSize 保护）
func (f *noopFile) Write(p []byte) (n int, err error) {
	if !f.writable {
		return 0, os.ErrPermission
	}
	if len(p) == 0 {
		return 0, nil
	}
	end := f.pos + int64(len(p))
	if end > ephemeralMaxSize {
		return 0, os.ErrInvalid
	}
	if int(end) > len(f.data) {
		grown := make([]byte, int(end))
		copy(grown, f.data)
		f.data = grown
	}
	n = copy(f.data[f.pos:], p)
	f.pos += int64(n)
	f.modTime = time.Now()
	return n, nil
}

// Seek 移动文件指针
func (f *noopFile) Seek(offset int64, whence int) (int64, error) {
	var newPos int64
	switch whence {
	case io.SeekStart:
		newPos = offset
	case io.SeekCurrent:
		newPos = f.pos + offset
	case io.SeekEnd:
		newPos = int64(len(f.data)) + offset
	default:
		return 0, os.ErrInvalid
	}
	if newPos < 0 {
		return 0, os.ErrInvalid
	}
	f.pos = newPos
	return f.pos, nil
}

// Readdir 读取目录内容（文件不支持）
func (f *noopFile) Readdir(count int) ([]os.FileInfo, error) {
	return nil, os.ErrInvalid
}

// Stat 获取文件信息
func (f *noopFile) Stat() (os.FileInfo, error) {
	modTime := f.modTime
	if modTime.IsZero() {
		modTime = time.Now()
	}
	return &fileInfo{
		name:    path.Base(f.name),
		size:    int64(len(f.data)),
		mode:    0644,
		modTime: modTime,
		isDir:   false,
	}, nil
}

func (fs *WopanFS) getEphemeral(name string) (*ephemeralEntry, bool) {
	key := normalizePath(name)
	now := time.Now()
	fs.ephemeralMu.RLock()
	entry, ok := fs.ephemeralFiles[key]
	if !ok {
		fs.ephemeralMu.RUnlock()
		return nil, false
	}
	expired := now.After(entry.expires)
	var cp ephemeralEntry
	if !expired {
		cp = ephemeralEntry{
			data:    append([]byte(nil), entry.data...),
			modTime: entry.modTime,
			expires: entry.expires,
		}
	}
	fs.ephemeralMu.RUnlock()

	if expired {
		fs.ephemeralMu.Lock()
		if cur, exists := fs.ephemeralFiles[key]; exists && now.After(cur.expires) {
			delete(fs.ephemeralFiles, key)
		}
		fs.ephemeralMu.Unlock()
		return nil, false
	}
	return &cp, true
}

func (fs *WopanFS) putEphemeral(name string, data []byte, modTime time.Time) {
	key := normalizePath(name)
	now := time.Now()
	if modTime.IsZero() {
		modTime = now
	}
	cp := append([]byte(nil), data...)

	fs.ephemeralMu.Lock()
	if fs.ephemeralFiles == nil {
		fs.ephemeralFiles = make(map[string]*ephemeralEntry)
	}
	if _, exists := fs.ephemeralFiles[key]; !exists && len(fs.ephemeralFiles) >= ephemeralMaxFiles {
		for k, v := range fs.ephemeralFiles {
			if now.After(v.expires) {
				delete(fs.ephemeralFiles, k)
			}
		}
		if len(fs.ephemeralFiles) >= ephemeralMaxFiles {
			var oldestKey string
			var oldestExp time.Time
			for k, v := range fs.ephemeralFiles {
				if oldestKey == "" || v.expires.Before(oldestExp) {
					oldestKey = k
					oldestExp = v.expires
				}
			}
			if oldestKey != "" {
				delete(fs.ephemeralFiles, oldestKey)
			}
		}
	}
	fs.ephemeralFiles[key] = &ephemeralEntry{
		data:    cp,
		modTime: modTime,
		expires: now.Add(ephemeralFileTTL),
	}
	fs.ephemeralMu.Unlock()
}

func (fs *WopanFS) deleteEphemeral(name string) bool {
	key := normalizePath(name)
	fs.ephemeralMu.Lock()
	_, existed := fs.ephemeralFiles[key]
	delete(fs.ephemeralFiles, key)
	fs.ephemeralMu.Unlock()
	return existed
}

func (fs *WopanFS) listEphemeralInDir(dirPath string) []os.FileInfo {
	targetDir := normalizePath(dirPath)
	now := time.Now()
	fs.ephemeralMu.RLock()
	defer fs.ephemeralMu.RUnlock()

	var infos []os.FileInfo
	for k, v := range fs.ephemeralFiles {
		if now.After(v.expires) {
			continue
		}
		if path.Dir(k) == targetDir && k != targetDir {
			infos = append(infos, &fileInfo{
				name:    path.Base(k),
				size:    int64(len(v.data)),
				mode:    0644,
				modTime: v.modTime,
				isDir:   false,
			})
		}
	}
	return infos
}

// IsEphemeralPath 判断路径是否属于系统元数据临时文件（.DS_Store / .qspacesettings / ._*）。
func IsEphemeralPath(name string) bool {
	return isIgnoredName(normalizePath(name))
}
