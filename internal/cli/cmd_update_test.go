package cli_test

import (
	"os"
	"strings"
	"testing"
)

func TestUpdate(t *testing.T) {
	x := newH(t)
	x.Version = "v1.0.0"
	c := decode[map[string]any](t, x.ok("update", "--check").Out)
	if c["latest"] != "v9.9.9" || c["updateAvailable"] != true || c["current"] != "v1.0.0" {
		t.Fatal(c)
	}
	if b, _ := os.ReadFile(x.Exe); string(b) != "old binary" {
		t.Fatal("--check modified the binary")
	}
	r := x.ok("update")
	if !strings.Contains(r.Out, "updated obs-cli v1.0.0 -> v9.9.9") || strings.Contains(r.Err, "notice") {
		t.Fatalf("%+v", r)
	}
	if b, _ := os.ReadFile(x.Exe); string(b) != "new binary" {
		t.Fatal(string(b))
	}
}

func TestUpdateUpToDateAndPinned(t *testing.T) {
	x := newH(t)
	x.Version = "v9.9.9"
	if r := x.ok("update"); !strings.Contains(r.Out, "is up to date") {
		t.Fatal(r.Out)
	}
	j := decode[map[string]any](t, x.ok("update", "--json").Out)
	if j["updated"] != false {
		t.Fatal(j)
	}
	r := x.ok("update", "--to", "v1.0.0")
	if !strings.Contains(r.Out, "-> v1.0.0") {
		t.Fatal(r.Out)
	}
	x.ok("update", "--force")
	x.fail(2, "update", "--bogus")
	x.fail(2, "update", "extra")
}

func TestUpdateDevBuild(t *testing.T) {
	x := newH(t)
	if r := x.ok("update"); !strings.Contains(r.Out, "not a release build") {
		t.Fatal(r.Out)
	}
	if b, _ := os.ReadFile(x.Exe); string(b) != "old binary" {
		t.Fatal("dev build replaced without --force")
	}
	x.ok("update", "--force")
	if b, _ := os.ReadFile(x.Exe); string(b) != "new binary" {
		t.Fatal(string(b))
	}
}

func TestUpdateFailures(t *testing.T) {
	x := newH(t)
	x.Version = "v1.0.0"
	x.Env["OBS_CLI_NO_UPDATE_NOTICE"] = "1"
	x.Latest = "garbage"
	x.fail(1, "update")
	x.Latest = "v9.9.9"
	x.Exe = "/nonexistent/dir/obs-cli"
	x.fail(1, "update")
}
