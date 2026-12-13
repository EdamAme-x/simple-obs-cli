package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sum = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func TestRun(t *testing.T) {
	p := filepath.Join(t.TempDir(), "checksums.txt")
	os.WriteFile(p, []byte(sum+"  obs-cli_linux_amd64\n"+sum+"  obs-cli_windows_arm64.exe\n"), 0o644)
	var out bytes.Buffer
	err := run([]string{"-version", "v1.2.3", "-checksums", p, "-download", "https://x/dl/", "-published", "2026-01-02T03:04:05Z"}, &out)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Version     string
		PublishedAt string `json:"published_at"`
		Assets      map[string]struct{ URL, SHA256 string }
	}
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.PublishedAt != "2026-01-02T03:04:05Z" || m.Assets["windows_arm64"].URL != "https://x/dl/obs-cli_windows_arm64.exe" {
		t.Errorf("%s", out.String())
	}
}

func TestRunErrors(t *testing.T) {
	p := filepath.Join(t.TempDir(), "checksums.txt")
	os.WriteFile(p, []byte(sum+"  obs-cli_linux_amd64\n"), 0o644)
	for _, args := range [][]string{
		{},
		{"-version", "v1", "-checksums", "/nope", "-download", "x"},
		{"-version", "bad", "-checksums", p, "-download", "x"},
		{"-version", "v1.0.0", "-checksums", p, "-download", "x", "-published", "yesterday"},
		{"-bogus"},
	} {
		if err := run(args, &bytes.Buffer{}); err == nil {
			t.Errorf("%s: expected error", strings.Join(args, " "))
		}
	}
}
