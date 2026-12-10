package main

import (
	"context"
	"testing"
)

func TestProxyAddressFlagThenEnv(t *testing.T) {
	t.Setenv("WACLI_PROXY", "socks5://env:1080")
	if got := (&rootFlags{}).proxyAddress(); got != "socks5://env:1080" {
		t.Fatalf("env only: got %q", got)
	}
	if got := (&rootFlags{proxy: " socks5://flag:1080 "}).proxyAddress(); got != "socks5://flag:1080" {
		t.Fatalf("flag wins: got %q", got)
	}
	t.Setenv("WACLI_PROXY", "")
	if got := (&rootFlags{}).proxyAddress(); got != "" {
		t.Fatalf("neither: got %q", got)
	}
}

func TestNewAppRefusesABadProxyBeforeOpeningTheStore(t *testing.T) {
	flags := &rootFlags{storeDir: t.TempDir(), proxy: "ftp://h:21"}
	if _, _, err := newApp(context.Background(), flags, false, true); err == nil {
		t.Fatal("newApp with a bad proxy: want an error")
	}
}
