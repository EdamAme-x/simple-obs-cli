package configfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.toml")
	if _, loaded, err := Load(p, false); err != nil || loaded {
		t.Fatalf("missing implicit: %v %v", loaded, err)
	}
	if _, _, err := Load(p, true); err == nil {
		t.Fatal("missing explicit file accepted")
	}
	if err := os.WriteFile(p, []byte("url=\"ws://h:1\"\npassword=\"p\"\ntimeout=\"2s\"\njson=true\nupdate_notice=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, loaded, err := Load(p, false)
	if err != nil || !loaded || c.URL != "ws://h:1" || c.Password != "p" || c.Timeout != "2s" || !*c.JSON || *c.UpdateNotice {
		t.Fatalf("%+v %v %v", c, loaded, err)
	}
	if err := os.WriteFile(p, []byte("url = ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(p, false); err == nil || !strings.Contains(err.Error(), p) {
		t.Fatal(err)
	}
}

func TestInit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "b", "config.toml")
	if err := Init(p); err != nil {
		t.Fatal(err)
	}
	if err := Init(p); err == nil {
		t.Fatal("overwrote existing file")
	}
	c, loaded, err := Load(p, true)
	if err != nil || !loaded || c != (Config{}) {
		t.Fatalf("template must parse to an empty config: %+v %v", c, err)
	}
	for _, k := range []string{"url", "password", "timeout", "json", "update_notice"} {
		if !strings.Contains(Template, "# "+k) {
			t.Errorf("template lacks %s", k)
		}
	}
	if !strings.HasSuffix(DefaultPath(), filepath.Join("obs-cli", "config.toml")) {
		t.Fatal(DefaultPath())
	}
}
