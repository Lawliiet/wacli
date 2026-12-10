package wa

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestValidateProxy(t *testing.T) {
	ok := []string{"", "socks5://127.0.0.1:1080", "http://proxy:3128", "https://proxy:443"}
	for _, addr := range ok {
		if err := ValidateProxy(addr); err != nil {
			t.Errorf("ValidateProxy(%q) = %v, want nil", addr, err)
		}
	}
	bad := []string{"127.0.0.1:1080", "socks4://h:1", "ftp://h:21", "socks5://host", "socks5://:1080", "::"}
	for _, addr := range bad {
		if err := ValidateProxy(addr); err == nil {
			t.Errorf("ValidateProxy(%q) = nil, want an error", addr)
		}
	}
}

func TestNewRejectsBadProxy(t *testing.T) {
	_, err := New(Options{StorePath: filepath.Join(t.TempDir(), "session.db"), Proxy: "socks4://h:1"})
	if err == nil {
		t.Fatal("New with a bad proxy: want an error")
	}
}

// fakeSOCKS accepts connections and reports the first byte each one sends:
// a SOCKS5 client opens with 0x05. It answers nothing, so the dial fails.
func fakeSOCKS(t *testing.T) (string, <-chan byte) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	first := make(chan byte, 8)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				buf := make([]byte, 1)
				if n, _ := conn.Read(buf); n == 1 {
					first <- buf[0]
				}
			}(conn)
		}
	}()
	return "socks5://" + ln.Addr().String(), first
}

func expectSOCKS(t *testing.T, first <-chan byte, what string) {
	t.Helper()
	select {
	case b := <-first:
		if b != 0x05 {
			t.Fatalf("%s: proxy got first byte %#x, want SOCKS5 0x05", what, b)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: nothing reached the proxy", what)
	}
}

func TestProxyCarriesTheWebsocket(t *testing.T) {
	addr, first := fakeSOCKS(t)
	c, err := New(Options{StorePath: filepath.Join(t.TempDir(), "session.db"), Proxy: addr})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.client.ConnectContext(ctx); err == nil {
		t.Fatal("Connect through a proxy that answers nothing: want an error, not a direct connection")
	}
	expectSOCKS(t, first, "websocket")
}

func TestProxyCarriesDirectMediaDownloads(t *testing.T) {
	old := directMediaHTTPClient
	t.Cleanup(func() { directMediaHTTPClient = old })
	addr, first := fakeSOCKS(t)
	c, err := New(Options{StorePath: filepath.Join(t.TempDir(), "session.db"), Proxy: addr})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := downloadDirectBytes(ctx, "https://mmg.whatsapp.net/x"); err == nil {
		t.Fatal("download through a proxy that answers nothing: want an error")
	}
	expectSOCKS(t, first, "direct media")
}
