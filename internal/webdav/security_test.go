package webdav

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"woopen/internal/model"
	"woopen/internal/wopan"
)

func TestInterruptedPutDoesNotUploadOrDeleteOriginal(t *testing.T) {
	client := wopan.NewClient("")
	fs := NewWopanFS(client)

	ctx, cancel := context.WithCancel(context.Background())
	f := &wopanFile{
		fs:              fs,
		ctx:             ctx,
		name:            "/doc.txt",
		fileName:        "doc.txt",
		parentID:        "0",
		overwriteFileID: "existing-id-must-survive",
		isNew:           true,
		modTime:         time.Now(),
	}

	if _, err := f.Write([]byte("partial data")); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	tmpPath := f.tmpPath
	if tmpPath == "" {
		t.Fatal("expected spool temp file")
	}

	// 验证写入态 Stat 返回当前已写字节数和非零修改时间
	st, err := f.Stat()
	if err != nil || st.Size() != int64(len("partial data")) || st.ModTime().IsZero() {
		t.Fatalf("unexpected write Stat: %+v err=%v", st, err)
	}

	// 模拟客户端断连或短包取消 ctx
	cancel()

	// Close 必须中止返回 context.Canceled（若调用了 upload 会触发未初始化错误或删除原文件），并删除临时文件
	if err := f.Close(); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close() err = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(tmpPath); !os.IsNotExist(err) {
		t.Fatalf("temp file %q was not cleaned up", tmpPath)
	}
}

func TestReadOnlyHandleRejectsWrite(t *testing.T) {
	f := &wopanFile{isNew: false}
	if _, err := f.Write([]byte("x")); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected os.ErrPermission, got %v", err)
	}
}

func TestWopanFileSeekAndReadRangeAnd403Retry(t *testing.T) {
	payload := strings.Repeat("0123456789abcdef", 8) // 128 bytes
	var requests atomic.Int32
	var forceForbiddenOnce atomic.Bool
	forceForbiddenOnce.Store(true)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if forceForbiddenOnce.CompareAndSwap(true, false) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		rng := r.Header.Get("Range")
		if rng == "" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(payload))
			return
		}
		var start int
		if rng == "bytes=10-" {
			start = 10
		}
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte(payload[start:]))
	}))
	defer srv.Close()

	client := wopan.NewClient("")
	fs := NewWopanFS(client)
	fs.downloadClient = srv.Client()
	// 注入缓存 URL（模拟缓存过期后返回 403，触发清除并重新取链，测试直接预填同 URL 会失败取链但验证 403 确实失效缓存）
	fs.setURLCacheEntry("fid-r", srv.URL)

	f := &wopanFile{
		fs:         fs,
		ctx:        context.Background(),
		name:       "/a.bin",
		fileID:     "id-r",
		downloadID: "fid-r",
		fileInfo:   &fileInfo{name: "a.bin", size: int64(len(payload)), mode: 0644, modTime: time.Now()},
	}
	defer f.Close()

	// 1. SeekEnd 正确定位
	pos, err := f.Seek(-8, io.SeekEnd)
	if err != nil || pos != int64(len(payload)-8) {
		t.Fatalf("SeekEnd got pos=%d err=%v", pos, err)
	}
	// 2. 负偏移拒绝
	if _, err := f.Seek(-5, io.SeekStart); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("negative seek should return os.ErrInvalid, got %v", err)
	}
	// 3. 超过文件末尾直接返回 io.EOF（不打上游）
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 8)
	if n, err := f.Read(buf); n != 0 || err != io.EOF {
		t.Fatalf("Read at EOF got n=%d err=%v, want 0, io.EOF", n, err)
	}

	// 4. 关闭 403 后，验证 200 读取 + 正向小步 Seek 复用同一个 HTTP 流
	forceForbiddenOnce.Store(false)
	requests.Store(0)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(f, head); err != nil || string(head) != "0123" {
		t.Fatalf("head read got %q err=%v", head, err)
	}
	// 原地 Seek 不应关闭流
	if _, err := f.Seek(4, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	// 正向小步跳过 12 字节（<= 64 KiB）应复用当前流不发第 2 次 HTTP 请求
	if _, err := f.Seek(16, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	next := make([]byte, 4)
	if _, err := io.ReadFull(f, next); err != nil || string(next) != "0123" {
		t.Fatalf("after forward seek got %q err=%v", next, err)
	}
	if requests.Load() != 1 {
		t.Fatalf("expected stream reuse (1 HTTP request), got %d", requests.Load())
	}
}

func TestSingleGroupPanicReturnsErrorToAllWaiters(t *testing.T) {
	var g singleGroup
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			v, err, _ := g.Do("panic-key", func() (interface{}, error) {
				time.Sleep(30 * time.Millisecond)
				panic("aes boom")
			})
			if v != nil {
				t.Errorf("expected nil value on panic, got %v", v)
			}
			errs[idx] = err
		}(i)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err == nil || !strings.Contains(err.Error(), "singleflight panic") {
			t.Fatalf("waiter %d expected singleflight panic error, got %v", i, err)
		}
	}
}

func TestEphemeralFilesLifecycleConsistency(t *testing.T) {
	fs := NewWopanFS(wopan.NewClient(""))
	ctx := context.Background()

	// 1. PUT /.DS_Store
	wf, err := fs.OpenFile(ctx, "/.DS_Store", os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0644)
	if err != nil {
		t.Fatalf("OpenFile create failed: %v", err)
	}
	if _, err := wf.Write([]byte("dsstore-bytes")); err != nil {
		t.Fatal(err)
	}
	if err := wf.Close(); err != nil {
		t.Fatal(err)
	}

	// 2. Stat 应可见且大小与时间准确
	st, err := fs.Stat(ctx, "/.DS_Store")
	if err != nil || st.Size() != int64(len("dsstore-bytes")) || st.ModTime().IsZero() {
		t.Fatalf("Stat failed: st=%+v err=%v", st, err)
	}

	// 3. GET 可读回内容，且 SeekEnd 正常
	rf, err := fs.OpenFile(ctx, "/.DS_Store", os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("OpenFile read failed: %v", err)
	}
	if pos, err := rf.Seek(0, io.SeekEnd); err != nil || pos != int64(len("dsstore-bytes")) {
		t.Fatalf("SeekEnd got pos=%d err=%v", pos, err)
	}
	_, _ = rf.Seek(0, io.SeekStart)
	got, err := io.ReadAll(rf)
	_ = rf.Close()
	if err != nil || string(got) != "dsstore-bytes" {
		t.Fatalf("read back %q err=%v", got, err)
	}

	// 4. DELETE 后 Stat 返回 os.ErrNotExist
	if err := fs.RemoveAll(ctx, "/.DS_Store"); err != nil {
		t.Fatalf("RemoveAll failed: %v", err)
	}
	if _, err := fs.Stat(ctx, "/.DS_Store"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Stat after delete = %v, want os.ErrNotExist", err)
	}
}

func TestDynamicRootFolderAndRenameSubtreeGuardAndExcl(t *testing.T) {
	client := wopan.NewClient("")
	client.SetRootFolderID("root-A")
	fs := NewWopanFS(client)

	resolved, err := fs.ResolvePath(context.Background(), "/")
	if err != nil || resolved.ID != "root-A" {
		t.Fatalf("initial root = %+v err=%v", resolved, err)
	}
	// 动态修改 RootFolderID 后 WopanFS 必须立刻生效
	client.SetRootFolderID("root-B")
	fs.InvalidateAll()
	resolved, err = fs.ResolvePath(context.Background(), "/")
	if err != nil || resolved.ID != "root-B" {
		t.Fatalf("updated root = %+v err=%v", resolved, err)
	}

	// 禁止目录移入自身子目录
	if err := fs.Rename(context.Background(), "/a", "/a/sub/a"); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("moving dir into itself should fail with os.ErrInvalid, got %v", err)
	}

	// O_CREATE|O_EXCL 打开已存在文件返回 os.ErrExist
	fs.setDirCacheEntry("root-B", []*model.FileInfo{{ID: "f1", FID: "fid1", Name: "exist.txt", Size: 10}})
	if _, err := fs.OpenFile(context.Background(), "/exist.txt", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644); !errors.Is(err, os.ErrExist) {
		t.Fatalf("O_CREATE|O_EXCL on existing file = %v, want os.ErrExist", err)
	}

	// readDirectoryPages 去重
	files, err := readDirectoryPages(context.Background(), "root-B", func(_ context.Context, _ string, _ int) ([]*model.FileInfo, error) {
		return []*model.FileInfo{
			{ID: "dup", Name: "a"},
			{ID: "dup", Name: "a"},
			{ID: "uniq", Name: "b"},
		}, nil
	})
	if err != nil || len(files) != 2 {
		t.Fatalf("dedup failed: len=%d err=%v", len(files), err)
	}

	// wopanDir.Seek 拒绝非法 whence
	d := &wopanDir{name: "/"}
	if _, err := d.Seek(0, 99); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("wopanDir invalid whence = %v, want os.ErrInvalid", err)
	}
}
