package filecache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadWrite(t *testing.T) {
	d := Dir{Path: filepath.Join(t.TempDir(), "c")}
	if _, _, err := d.Read("a/b.json"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	before := time.Now().Add(-time.Second)
	if err := d.Write("a/b.json", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := d.Write("a/b.json", []byte("two")); err != nil {
		t.Fatal(err)
	}
	b, mt, err := d.Read("a/b.json")
	if err != nil || string(b) != "two" || mt.Before(before) {
		t.Fatalf("%s %v %v", b, mt, err)
	}
	ents, _ := os.ReadDir(filepath.Join(d.Path, "a"))
	if len(ents) != 1 {
		t.Fatalf("temp files left: %v", ents)
	}
}

func TestRejectsEscapes(t *testing.T) {
	d := Dir{Path: t.TempDir()}
	for _, k := range []string{"../x", "/abs", `\abs`, "C:/x", ".", "", "a/../../x"} {
		if err := d.Write(k, nil); err == nil {
			t.Errorf("write %q accepted", k)
		}
		if _, _, err := d.Read(k); err == nil {
			t.Errorf("read %q accepted", k)
		}
	}
	if DefaultPath() == "" {
		t.Fatal("no default path")
	}
}

func TestWriteFailure(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (Dir{Path: f}).Write("x", []byte("y")); err == nil {
		t.Fatal("wrote under a regular file")
	}
}
