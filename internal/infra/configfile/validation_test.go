package configfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
)

func TestLoadValidates(t *testing.T) {
	cases := map[string]string{
		`url = "http://x"`:               "url",
		`url = "ws://"`:                  "url",
		`timeout = "0s"`:                 "timeout",
		`timeout = "five"`:               "timeout",
		"url = \"x y\"\ntimeout = \"x\"": "url",
	}
	for body, field := range cases {
		p := filepath.Join(t.TempDir(), "c.toml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		_, loaded, err := Load(p, false)
		var ve *valid.Error
		if loaded || !errors.As(err, &ve) || ve.Fields[0].Path != field || !strings.Contains(err.Error(), p) {
			t.Errorf("%q: %v", body, err)
		}
	}
	for _, ok := range []string{`url = "ws://127.0.0.1:4455"`, `url = "wss://obs.example.com/ws"`, `timeout = "250ms"`, ``} {
		p := filepath.Join(t.TempDir(), "c.toml")
		if err := os.WriteFile(p, []byte(ok), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Load(p, false); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}

func TestUnknownKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.toml")
	if err := os.WriteFile(p, []byte("urll = 1\n[extra]\nx = 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := Load(p, false)
	if err == nil || !strings.Contains(err.Error(), "urll") || !strings.Contains(err.Error(), "extra") {
		t.Fatal(err)
	}
}

func TestInitTemp(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	a, err := InitTemp()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := InitTemp()
	if a == b || filepath.Base(a) != "config.toml" {
		t.Fatal(a, b)
	}
	if st, _ := os.Stat(filepath.Dir(a)); st.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("temp dir is not private: %v", st.Mode())
	}
	if _, _, err := Load(a, true); err != nil {
		t.Fatal(err)
	}
}
