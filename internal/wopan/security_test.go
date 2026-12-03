package wopan

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/OpenListTeam/wopan-sdk-go"
)

func TestOnSDKRefreshPreservesRefreshTokenAndSerializesPersist(t *testing.T) {
	c := NewClient("initial-refresh-token")
	c.SetAccessToken("0123456789abcdef-initial")

	var activeCallbacks atomic.Int32
	var maxConcurrent atomic.Int32
	var persistedRefresh string
	var persistedAccess string
	var mu sync.Mutex

	c.SetTokenUpdateCallback(func(rt, at string) {
		cur := activeCallbacks.Add(1)
		for {
			prev := maxConcurrent.Load()
			if cur <= prev || maxConcurrent.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		mu.Lock()
		persistedRefresh = rt
		persistedAccess = at
		mu.Unlock()
		activeCallbacks.Add(-1)
	})

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// 上游返回空 refresh_token 时必须保留旧值
			c.onSDKRefresh("fedcba9876543210-refreshed", "")
		}()
	}
	wg.Wait()

	if maxConcurrent.Load() > 1 {
		t.Fatalf("persist callback was invoked concurrently (%d), expected serialized", maxConcurrent.Load())
	}
	if c.GetRefreshToken() != "initial-refresh-token" {
		t.Fatalf("refreshToken was wiped: got %q", c.GetRefreshToken())
	}
	if persistedRefresh != "initial-refresh-token" || persistedAccess != "fedcba9876543210-refreshed" {
		t.Fatalf("persisted tokens = (%q, %q)", persistedRefresh, persistedAccess)
	}
}

func TestRefreshIfNeededDeduplicatesAndNeverWipesRefreshToken(t *testing.T) {
	var refreshCalls atomic.Int32
	upstream := sdk.DefaultWithRefreshToken("keep-this-refresh")
	upstream.SetAccessToken(fixtureAccessToken)
	upstream.SetHttpClient(&http.Client{
		Transport: listTestTransport(func(req *http.Request) (*http.Response, error) {
			refreshCalls.Add(1)
			return nil, errors.New("rsp_code: 8005 refresh failed")
		}),
	})

	c := &Client{
		metaClient:   upstream,
		accessToken:  fixtureAccessToken,
		refreshToken: "keep-this-refresh",
	}

	// 运行期刷新失败绝不可清空 refreshToken
	if err := c.refreshIfNeeded(upstream, fixtureAccessToken); err == nil {
		t.Fatal("expected refresh error")
	}
	if c.GetRefreshToken() != "keep-this-refresh" {
		t.Fatalf("refresh_token was cleared on runtime error: %q", c.GetRefreshToken())
	}
	if refreshCalls.Load() != 1 {
		t.Fatalf("expected 1 refresh attempt, got %d", refreshCalls.Load())
	}

	// 若其他协程已把 accessToken 更新为新值，refreshIfNeeded 直接复用不发请求
	c.SetAccessToken("abcdef0123456789-newer-token")
	if err := c.refreshIfNeeded(upstream, fixtureAccessToken); err != nil {
		t.Fatalf("expected deduplicated refresh to succeed: %v", err)
	}
	if refreshCalls.Load() != 1 {
		t.Fatalf("deduplicated refresh should not call upstream again, got %d", refreshCalls.Load())
	}
}

func TestSetAccessTokenAndSafeSDKCall(t *testing.T) {
	c := NewClient("rt")
	c.SetAccessToken("short")
	if c.GetAccessToken() != "" {
		t.Fatalf("short access token (<16) should be rejected, got %q", c.GetAccessToken())
	}
	c.SetAccessToken(fixtureAccessToken)
	if c.GetAccessToken() != fixtureAccessToken {
		t.Fatalf("valid access token should be stored, got %q", c.GetAccessToken())
	}

	err := safeSDKCall(func() error {
		panic("slice bounds out of range")
	})
	if err == nil || !strings.Contains(err.Error(), "panic") {
		t.Fatalf("expected recovered panic error, got %v", err)
	}
}

func TestListFilesParsesCSTAndDefaultsPageSize(t *testing.T) {
	client := listTestClient(func(req *http.Request) (*http.Response, error) {
		param := decodeListRequest(t, req)
		if param["pageSize"] != float64(100) {
			t.Fatalf("expected default pageSize=100 when <=0, got %v", param["pageSize"])
		}
		file := sdk.File{Id: "id1", Fid: "fid1", Name: "cst.txt", Type: 1, CreateTime: "20241009162834"}
		data, _ := json.Marshal(map[string]interface{}{
			"STATUS": "200",
			"RSP": map[string]interface{}{
				"RSP_CODE": "0000",
				"DATA":     sdk.QueryAllFilesData{Files: []*sdk.File{&file}},
			},
		})
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(string(data))),
			Request:    req,
		}, nil
	})

	files, err := client.ListFilesCtx(context.Background(), ListFilesOptions{DirID: "0", Page: 1, PageSize: 0})
	if err != nil || len(files) != 1 {
		t.Fatalf("ListFilesCtx failed: files=%v err=%v", files, err)
	}
	_, offset := files[0].ModTime.Zone()
	if offset != 8*3600 {
		t.Fatalf("expected CST (+08:00) offset 28800, got %d", offset)
	}
}

type nonSeekerReader struct {
	r io.Reader
}

func (n *nonSeekerReader) Read(p []byte) (int, error) {
	return n.r.Read(p)
}

func TestUploadFileSpoolsNonSeekerAndPreservesSizeAcrossRetry(t *testing.T) {
	payload := "non-seeker-upload-payload-must-survive-retry"
	var mu sync.Mutex
	var uploadBodies []string

	upstream := sdk.DefaultWithRefreshToken("rt-keep")
	upstream.SetAccessToken(fixtureAccessToken)
	upstream.ZoneURL = "https://upload.example.test"

	c := &Client{
		uploadClient: upstream,
		accessToken:  fixtureAccessToken,
		refreshToken: "rt-keep",
	}

	upstream.SetHttpClient(&http.Client{
		Transport: listTestTransport(func(req *http.Request) (*http.Response, error) {
			bodyBytes, _ := io.ReadAll(req.Body)
			bodyStr := string(bodyBytes)
			// 仅记录发往上传端点的分片请求（跳过 SDK 内部首次调用 InitZoneURL 的请求）
			if req.URL.Host == "upload.example.test" {
				mu.Lock()
				uploadBodies = append(uploadBodies, bodyStr)
				n := len(uploadBodies)
				mu.Unlock()
				// 首轮上传（含 SDK 内部 RetryTimes=2 共 3 次）返回 8005，触发 UploadFile 刷新后发起第二轮上传
				if n <= 3 {
					if n == 3 {
						c.SetAccessToken("fedcba9876543210-already-refreshed")
					}
					return nil, errors.New("rsp_code: 8005 token expired")
				}
				return nil, errors.New("stop-after-refresh-retry")
			}
			// 非上传端点（如 InitZoneURL）直接返回 200 空响应让 SDK 保留已预设的 ZoneURL
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"STATUS":"200","RSP":{"RSP_CODE":"0000","DATA":{}}}`)),
				Request:    req,
			}, nil
		}),
	})

	_, err := c.UploadFile(
		context.Background(),
		"0",
		"stream.txt",
		"text/plain",
		0,
		&nonSeekerReader{r: strings.NewReader(payload)},
		nil,
	)
	if err == nil || !strings.Contains(err.Error(), "stop-after-refresh-retry") {
		t.Fatalf("expected second-round sentinel error, got %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(uploadBodies) < 4 {
		t.Fatalf("expected >=4 multipart upload attempts across 2 rounds, got %d", len(uploadBodies))
	}
	for i, b := range uploadBodies {
		if !strings.Contains(b, payload) {
			t.Fatalf("upload attempt %d missing full payload (spooled stream lost on retry)", i+1)
		}
	}
}
