package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigTemp(t *testing.T) {
	x := newH(t)
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", os.Getenv("TMPDIR"))
	t.Setenv("TEMP", os.Getenv("TMPDIR"))
	r := x.ok("config", "temp")
	path := strings.SplitN(r.Out, "\n", 2)[0]
	if !strings.HasPrefix(path, os.TempDir()) || filepath.Base(path) != "config.toml" {
		t.Fatalf("not in the temp dir: %q", path)
	}
	for _, w := range []string{"--config " + path + " status", "OBS_CLI_CONFIG=" + path, "your own config stays untouched"} {
		if !strings.Contains(r.Out, w) {
			t.Errorf("lacks %q:\n%s", w, r.Out)
		}
	}
	// A fresh file each time.
	j := decode[map[string]any](t, x.ok("config", "temp", "--json").Out)
	if j["path"] == path || j["temporary"] != true || !strings.Contains(j["usage"].(string), "--config") {
		t.Fatal(j)
	}
	// The temp file works as a config and the user's default config is not created.
	if err := os.WriteFile(path, []byte(`url = "`+x.OBS.URL+`"`+"\njson = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	delete(x.Env, "OBS_URL")
	c := decode[map[string]any](t, x.ok("config", "--config", path).Out)
	if c["source"] != "config file" || c["configPath"] != path {
		t.Fatal(c)
	}
	decode[map[string]any](t, x.ok("get-version", "--config", path).Out)
	x.Env["OBS_CLI_CONFIG"] = path
	decode[map[string]any](t, x.ok("get-version").Out)
	def := x.ok("config", "path", "--config", "").Out
	if _, err := os.Stat(strings.TrimSpace(def)); err == nil {
		t.Fatal("default config was created")
	}
}

func TestConfigTempFailure(t *testing.T) {
	x := newH(t)
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("TMPDIR", missing)
	t.Setenv("TMP", missing)
	t.Setenv("TEMP", missing)
	x.fail(1, "config", "temp")
}

func TestTempConfigIsAdvertised(t *testing.T) {
	x := newH(t)
	for _, args := range [][]string{{}, {"help", "ai"}, {"help", "config"}, {"config"}} {
		if r := x.ok(args...); !strings.Contains(r.Out, "obs-cli config temp") {
			t.Errorf("%v does not mention config temp", args)
		}
	}
	if h := decode[map[string]any](t, x.ok("config", "--json").Out)["hint"]; !strings.Contains(h.(string), "config temp") {
		t.Fatal(h)
	}
	if r := x.ok("config", "temp", "--config", "/nonexistent/whatever.toml"); r.Code != 0 {
		t.Fatal("config temp must not need a valid --config")
	}
	x.fail(2, "config", "temp", "extra")
}

func TestQuotedTempPath(t *testing.T) {
	x := newH(t)
	dir := filepath.Join(t.TempDir(), "with space")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	if r := x.ok("config", "temp"); !strings.Contains(r.Out, "--config '") && !strings.Contains(r.Out, `--config "`) {
		t.Fatalf("path with a space must be quoted:\n%s", r.Out)
	}
}
