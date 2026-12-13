package binreplace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplace(t *testing.T) {
	p := filepath.Join(t.TempDir(), "obs-cli")
	if err := os.WriteFile(p, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (Replacer{}).Replace(p, []byte("new")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "new" {
		t.Fatal(string(b))
	}
	if err := (Replacer{}).Replace(filepath.Join(t.TempDir(), "no", "dir", "x"), []byte("x")); err == nil {
		t.Fatal("replace into missing dir succeeded")
	}
}
