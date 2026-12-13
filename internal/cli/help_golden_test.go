package cli_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

// golden compares got with testdata/<name>, normalizing machine-specific paths.
func golden(t *testing.T, name, got string) {
	t.Helper()
	if dir, err := os.UserConfigDir(); err == nil {
		got = strings.ReplaceAll(got, dir, "$CONFIG")
	}
	got = strings.ReplaceAll(got, os.TempDir(), "$TMP")
	got = strings.ReplaceAll(got, filepath.ToSlash(os.TempDir()), "$TMP")
	got = strings.ReplaceAll(got, string(filepath.Separator), "/") // Windows paths
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run go test -update)", err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != got {
		t.Errorf("%s differs; run go test ./internal/cli -run %s -update and review the diff\n--- got:\n%s", p, t.Name(), got)
	}
}

// The full help is reviewed as a whole: any change shows up in the diff.
func TestGoldenHelp(t *testing.T) {
	x := newH(t)
	golden(t, "help.txt", x.ok().Out)
	golden(t, "help-ai.txt", x.ok("help", "ai").Out)
	golden(t, "help-config.txt", x.ok("help", "config").Out)
	golden(t, "help-set-input-mute.txt", x.ok("help", "set-input-mute").Out)
	golden(t, "help-events.txt", x.ok("help", "events").Out)
}
