package handler

import (
	"net"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

func firstHeaderValue(v string) string {
	if v == "" {
		return ""
	}
	// Common reverse-proxy headers can contain multiple values: "https,http".
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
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

func remotePeerIP(c *gin.Context) string {
	if c == nil || c.Request == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(c.Request.RemoteAddr)
}

func isLoopbackIPString(ipStr string) bool {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	return ip != nil && ip.IsLoopback()
}

func (h *Handler) isTrustedRequest(c *gin.Context) bool {
	if len(h.trustedNets) == 0 {
		return false
	}
	ip := net.ParseIP(remotePeerIP(c))
	if ip == nil {
		return false
	}
	for _, n := range h.trustedNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (h *Handler) hasConfiguredSiteURL() bool {
	raw := strings.TrimSpace(h.siteURL)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return false
	}
	return true
}

func sanitizeForwardedProto(raw string) string {
	v := strings.ToLower(firstHeaderValue(raw))
	if v == "http" || v == "https" {
		return v
	}
	return ""
}

func sanitizeHost(raw string) string {
	v := firstHeaderValue(raw)
	if v == "" || len(v) > 255 {
		return ""
	}
	for i := 0; i < len(v); i++ {
		ch := v[i]
		if ch <= 0x20 || ch == 0x7f || ch == '/' || ch == '\\' || ch == '@' || ch == '?' || ch == '#' {
			return ""
		}
	}
	u, err := url.Parse("http://" + v)
	if err != nil || u.Host != v || u.Hostname() == "" {
		return ""
	}
	return v
}

// requestBaseURL 构造对外展示/复制用的站点基础 URL（scheme://host）。
// 仅在请求来自可信代理（或未配置公网 SiteURL 的本地回退）时信任并校验 X-Forwarded-* 头。
func (h *Handler) requestBaseURL(c *gin.Context) string {
	trustForwarded := h.isTrustedRequest(c) || (!h.hasConfiguredSiteURL() && isLoopbackIPString(remotePeerIP(c)))

	var scheme string
	if trustForwarded {
		scheme = sanitizeForwardedProto(c.GetHeader("X-Forwarded-Proto"))
	}
	if scheme == "" {
		if c.Request != nil && c.Request.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}

	var host string
	if trustForwarded {
		host = sanitizeHost(c.GetHeader("X-Forwarded-Host"))
	}
	if host == "" && c.Request != nil {
		host = sanitizeHost(c.Request.Host)
	}
	if host == "" {
		host = "localhost"
	}

	return scheme + "://" + host
}

func (h *Handler) externalBaseURL(c *gin.Context) string {
	if h.hasConfiguredSiteURL() {
		return strings.TrimRight(strings.TrimSpace(h.siteURL), "/")
	}
	return h.requestBaseURL(c)
}

func (h *Handler) isRequestHTTPS(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return false
	}
	if c.Request.TLS != nil {
		return true
	}
	if h.isTrustedRequest(c) || (!h.hasConfiguredSiteURL() && isLoopbackIPString(remotePeerIP(c))) {
		return sanitizeForwardedProto(c.GetHeader("X-Forwarded-Proto")) == "https"
	}
	return false
}

