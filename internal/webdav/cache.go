package webdav

import (
	"path"
	"strings"
	"time"
	"woopen/internal/model"
)

const (
	listPageSize    = 100
	cacheTTL        = 45 * time.Second
	maxCacheEntries = 2048
)

type dirCacheEntry struct {
	files   []*model.FileInfo
	expires time.Time
}

type pathCacheEntry struct {
	id       string
	parentID string
	info     *model.FileInfo
	expires  time.Time
}

func normalizePath(p string) string {
	clean := path.Clean(p)
	if clean == "" || clean == "." {
		return "/"
	}
	if !strings.HasPrefix(clean, "/") {
		return "/" + clean
	}
	return clean
}

func cloneFileInfo(f *model.FileInfo) *model.FileInfo {
	if f == nil {
		return nil
	}
	cp := *f
	return &cp
}

func cloneFileInfos(files []*model.FileInfo) []*model.FileInfo {
	if len(files) == 0 {
		return nil
	}
	out := make([]*model.FileInfo, len(files))
	for i, f := range files {
		out[i] = cloneFileInfo(f)
	}
	return out
}

func (fs *WopanFS) getPathCacheEntry(p string) (*pathCacheEntry, bool) {
	key := normalizePath(p)
	now := time.Now()

	fs.pathCacheMu.RLock()
	entry, ok := fs.pathCache[key]
	if !ok {
		fs.pathCacheMu.RUnlock()
		return nil, false
	}
	expired := now.After(entry.expires)
	var cp pathCacheEntry
	if !expired {
		cp = *entry
		cp.info = cloneFileInfo(entry.info)
	}
	fs.pathCacheMu.RUnlock()

	if expired {
		fs.pathCacheMu.Lock()
		if cur, exists := fs.pathCache[key]; exists && now.After(cur.expires) {
			delete(fs.pathCache, key)
		}
		fs.pathCacheMu.Unlock()
		return nil, false
	}
	return &cp, true
}

func (fs *WopanFS) setPathCacheEntry(p string, entry pathCacheEntry) {
	key := normalizePath(p)
	now := time.Now()
	clone := entry
	clone.info = cloneFileInfo(entry.info)
	clone.expires = now.Add(cacheTTL)

	fs.pathCacheMu.Lock()
	if _, exists := fs.pathCache[key]; !exists && len(fs.pathCache) >= maxCacheEntries {
		for k, v := range fs.pathCache {
			if now.After(v.expires) {
				delete(fs.pathCache, k)
			}
		}
		if len(fs.pathCache) >= maxCacheEntries {
			var oldestKey string
			var oldestExp time.Time
			for k, v := range fs.pathCache {
				if oldestKey == "" || v.expires.Before(oldestExp) {
					oldestKey = k
					oldestExp = v.expires
				}
			}
			if oldestKey != "" {
				delete(fs.pathCache, oldestKey)
			}
		}
	}
	fs.pathCache[key] = &clone
	fs.pathCacheMu.Unlock()
}

func (fs *WopanFS) invalidatePathCache(p string) {
	key := normalizePath(p)
	fs.pathCacheMu.Lock()
	delete(fs.pathCache, key)
	fs.pathCacheMu.Unlock()
}

func (fs *WopanFS) invalidatePathPrefix(prefix string) {
	key := normalizePath(prefix)
	if key == "/" {
		fs.pathCacheMu.Lock()
		fs.pathCache = make(map[string]*pathCacheEntry)
		fs.pathCacheMu.Unlock()
		return
	}
	matchPrefix := key
	if !strings.HasSuffix(matchPrefix, "/") {
		matchPrefix += "/"
	}
	fs.pathCacheMu.Lock()
	for k := range fs.pathCache {
		if k == key || strings.HasPrefix(k, matchPrefix) {
			delete(fs.pathCache, k)
		}
	}
	fs.pathCacheMu.Unlock()
}

func (fs *WopanFS) getDirCacheEntry(dirID string) ([]*model.FileInfo, bool) {
	now := time.Now()
	fs.dirCacheMu.RLock()
	entry, ok := fs.dirCache[dirID]
	if !ok {
		fs.dirCacheMu.RUnlock()
		return nil, false
	}
	expired := now.After(entry.expires)
	var files []*model.FileInfo
	if !expired {
		files = cloneFileInfos(entry.files)
	}
	fs.dirCacheMu.RUnlock()

	if expired {
		fs.dirCacheMu.Lock()
		if cur, exists := fs.dirCache[dirID]; exists && now.After(cur.expires) {
			delete(fs.dirCache, dirID)
		}
		fs.dirCacheMu.Unlock()
		return nil, false
	}
	return files, true
}

func (fs *WopanFS) setDirCacheEntry(dirID string, files []*model.FileInfo) {
	now := time.Now()
	fs.dirCacheMu.Lock()
	if _, exists := fs.dirCache[dirID]; !exists && len(fs.dirCache) >= maxCacheEntries {
		for k, v := range fs.dirCache {
			if now.After(v.expires) {
				delete(fs.dirCache, k)
			}
		}
		if len(fs.dirCache) >= maxCacheEntries {
			var oldestKey string
			var oldestExp time.Time
			for k, v := range fs.dirCache {
				if oldestKey == "" || v.expires.Before(oldestExp) {
					oldestKey = k
					oldestExp = v.expires
				}
			}
			if oldestKey != "" {
				delete(fs.dirCache, oldestKey)
			}
		}
	}
	fs.dirCache[dirID] = &dirCacheEntry{
		files:   cloneFileInfos(files),
		expires: now.Add(cacheTTL),
	}
	fs.dirCacheMu.Unlock()
}

func (fs *WopanFS) invalidateDirCache(dirID string) {
	fs.dirCacheMu.Lock()
	delete(fs.dirCache, dirID)
	fs.dirCacheMu.Unlock()
}

func (fs *WopanFS) invalidateURLCache(fileID string) {
	if fileID == "" {
		return
	}
	fs.urlCacheMu.Lock()
	delete(fs.urlCache, fileID)
	fs.urlCacheMu.Unlock()
}

// InvalidateAll 清空 WebDAV 全部目录、路径与直链缓存（供设置变更或 Web 文件写操作联动调用）。
func (fs *WopanFS) InvalidateAll() {
	fs.dirCacheMu.Lock()
	fs.dirCache = make(map[string]*dirCacheEntry)
	fs.dirCacheMu.Unlock()

	fs.pathCacheMu.Lock()
	fs.pathCache = make(map[string]*pathCacheEntry)
	fs.pathCacheMu.Unlock()

	fs.urlCacheMu.Lock()
	fs.urlCache = make(map[string]urlCacheEntry)
	fs.urlCacheMu.Unlock()
}
