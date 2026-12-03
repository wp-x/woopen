package wopan

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
)

func safeSDKCall(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("wopan SDK panic: %v", r)
		}
	}()
	return fn()
}

func isLoginFailed(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "rsp_code: 8005") ||
		strings.Contains(msg, "rsp_code: 1001") ||
		strings.Contains(msg, "code: 8005") ||
		strings.Contains(msg, "code: 1001") ||
		strings.Contains(msg, "登录失败") ||
		strings.Contains(msg, "无效的令牌")
}

// IsTokenInvalidError 判断错误是否明确表示 Token 失效。
func IsTokenInvalidError(err error) bool {
	if err == nil {
		return false
	}
	if isLoginFailed(err) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "token已过期") ||
		strings.Contains(msg, "token invalid")
}

// ValidateTokenWithRetry 使用轻量级列表接口验证 Token，带有限次重试（供监控与配置测试复用）。
func ValidateTokenWithRetry(ctx context.Context, client *Client) error {
	const (
		maxRetries = 2
		retryDelay = 2 * time.Second
	)
	var lastErr error
	for i := 0; i <= maxRetries; i++ {
		if i > 0 {
			log.Printf("[TokenCheck] 重试 %d/%d", i, maxRetries)
			timer := time.NewTimer(retryDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}

		_, err := client.ListFilesCtx(ctx, ListFilesOptions{DirID: DefaultRootFolderID, Page: 1, PageSize: 1})
		if err == nil {
			return nil
		}
		lastErr = err
		if IsTokenInvalidError(err) {
			return err
		}
		log.Printf("[TokenCheck] 遇到临时错误: %v", err)
	}
	return lastErr
}
