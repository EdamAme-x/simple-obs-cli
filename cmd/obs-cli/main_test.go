package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompositionRoot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBS_CLI_CACHE_DIR", filepath.Join(dir, "cache"))
	t.Setenv("OBS_CLI_NO_UPDATE_NOTICE", "1")
	t.Setenv("OBS_CLI_CONFIG", filepath.Join(dir, "c.toml"))
	a := newApp()
	var out, errb bytes.Buffer
	a.Stdout, a.Stderr = &out, &errb
	if code := a.Main(context.Background(), []string{"config", "path"}); code != 0 || strings.TrimSpace(out.String()) != filepath.Join(dir, "c.toml") {
		t.Fatalf("%d %q %q", code, out.String(), errb.String())
	}
	if a.CacheDir != filepath.Join(dir, "cache") || a.Platform == "" || a.Connector == nil || a.Protocols == nil || a.Updater == nil || a.Notifier == nil {
		t.Fatalf("%+v", a)
	}
	t.Setenv("OBS_CLI_CACHE_DIR", "")
	if newApp().CacheDir == "" {
		t.Fatal("no default cache dir")
	}
	if v := buildVersion(); v == "" {
		t.Fatal("empty version")
	}
}
