package wa

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ValidateProxy checks a --proxy address before anything connects. Empty is
// valid (no proxy set by wacli).
func ValidateProxy(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil
	}
	parsed, err := url.Parse(addr)
	if err != nil {
		return fmt.Errorf("invalid proxy %q: %w", addr, err)
	}
	switch parsed.Scheme {
	case "socks5", "http", "https":
	default:
		return fmt.Errorf("invalid proxy %q: scheme must be socks5, http or https", addr)
	}
	if parsed.Hostname() == "" || parsed.Port() == "" {
		return fmt.Errorf("invalid proxy %q: needs host:port", addr)
	}
	return nil
}

// applyProxy sends the client's websocket and media through addr, and the
// direct media downloads with it. Called once, before Connect.
func (c *Client) applyProxy(addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil
	}
	if err := c.client.SetProxyAddress(addr); err != nil {
		return fmt.Errorf("set proxy: %w", err)
	}
	parsed, err := url.Parse(addr)
	if err != nil {
		return fmt.Errorf("set proxy: %w", err)
	}
	directMediaHTTPClient = newProxiedMediaHTTPClient(parsed)
	return nil
}

func newProxiedMediaHTTPClient(proxyURL *url.URL) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 10 * time.Second
	transport.Proxy = http.ProxyURL(proxyURL)
	return &http.Client{Transport: transport}
}
