package main

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	webdavAuthWindow        = 15 * time.Minute
	maxWebdavFailures       = 10
	maxWebdavLimiterEntries = 10000
)

type webdavAuthLimiter struct {
	mu       sync.Mutex
	windowAt time.Time
	failures map[string]int
}

func newWebDAVAuthLimiter() *webdavAuthLimiter {
	return &webdavAuthLimiter{windowAt: time.Now(), failures: make(map[string]int)}
}

func (l *webdavAuthLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rotateIfNeeded()
	count, exists := l.failures[ip]
	if !exists && len(l.failures) >= maxWebdavLimiterEntries {
		return false
	}
	return count < maxWebdavFailures
}

func (l *webdavAuthLimiter) recordFailure(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rotateIfNeeded()
	if _, exists := l.failures[ip]; !exists && len(l.failures) >= maxWebdavLimiterEntries {
		return
	}
	l.failures[ip]++
}

func (l *webdavAuthLimiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
}

func (l *webdavAuthLimiter) rotateIfNeeded() {
	if time.Since(l.windowAt) < webdavAuthWindow {
		return
	}
	l.windowAt = time.Now()
	l.failures = make(map[string]int)
}

func remoteClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func parseTrustedProxies(entries []string) []*net.IPNet {
	if len(entries) == 0 {
		return nil
	}
	nets := make([]*net.IPNet, 0, len(entries))
	for _, raw := range entries {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if _, ipNet, err := net.ParseCIDR(raw); err == nil {
			nets = append(nets, ipNet)
			continue
		}
		if ip := net.ParseIP(raw); ip != nil {
			if v4 := ip.To4(); v4 != nil {
				nets = append(nets, &net.IPNet{IP: v4, Mask: net.CIDRMask(32, 32)})
			} else {
				nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)})
			}
		}
	}
	return nets
}

func isTrustedProxyIP(ipStr string, trustedNets []*net.IPNet) bool {
	if len(trustedNets) == 0 {
		return false
	}
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	for _, n := range trustedNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// extractClientIP 仅当对端 IP 属于可信代理网段时才采信 X-Forwarded-For / X-Real-IP，否则返回真实对端 IP。
func extractClientIP(r *http.Request, trustedNets []*net.IPNet) string {
	peerIP := remoteClientIP(r)
	if !isTrustedProxyIP(peerIP, trustedNets) {
		return peerIP
	}

	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		var leftmostValid string
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.TrimSpace(parts[i])
			ip := net.ParseIP(candidate)
			if ip == nil {
				continue
			}
			leftmostValid = ip.String()
			if !isTrustedProxyIP(leftmostValid, trustedNets) {
				return leftmostValid
			}
		}
		if leftmostValid != "" {
			return leftmostValid
		}
	}

	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if ip := net.ParseIP(xri); ip != nil {
			return ip.String()
		}
	}

	return peerIP
}
