package valid

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCustomRules(t *testing.T) {
	type c struct {
		fn   func(string) bool
		good []string
		bad  []string
	}
	for name, tc := range map[string]c{
		"semver":   {IsSemver, []string{"v1.2.3", "1.2.3", "v1.0.0-rc.1"}, []string{"", "v1", "1.2", "v1.2.3+meta", "dev", "vv1.2.3"}},
		"wsurl":    {IsWSURL, []string{"ws://h:1", "wss://h/p", "ws://[::1]:4455"}, []string{"", "http://h", "ws://", "ws:///x", "h:1", "ws://:1"}},
		"duration": {IsDuration, []string{"1ns", "5s", "1h30m"}, []string{"", "0s", "-1s", "5", "soon"}},
		"platform": {custom["platform"], []string{"linux_amd64", "windows_arm64"}, []string{"Linux_amd64", "linux-amd64", "linux", "linux_amd64.exe", ""}},
	} {
		for _, v := range tc.good {
			if !tc.fn(v) {
				t.Errorf("%s rejects %q", name, v)
			}
		}
		for _, v := range tc.bad {
			if tc.fn(v) {
				t.Errorf("%s accepts %q", name, v)
			}
		}
	}
}

type inner struct {
	SHA string `json:"sha" validate:"required,len=4,hexadecimal"`
}

type sample struct {
	Version  string           `json:"version" validate:"required,semver"`
	URL      string           `toml:"url" validate:"omitempty,wsurl"`
	Password string           `json:"password" validate:"omitempty,min=20"`
	Items    map[string]inner `json:"items" validate:"min=1,dive,keys,platform,endkeys"`
	Plain    string           `validate:"omitempty,duration"`
	Created  time.Duration    `json:"-" validate:"gte=0"`
}

func TestStructErrors(t *testing.T) {
	err := Struct("thing", sample{Version: "x", URL: "http://h", Password: "hunter2", Items: map[string]inner{"BAD": {SHA: "zz"}}, Plain: "nope", Created: -1})
	var ve *Error
	if !errors.As(err, &ve) {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range ve.Fields {
		got[f.Path] = f.Rule
	}
	want := map[string]string{"version": "semver", "url": "wsurl", "password": "min", "items[BAD]": "platform", "items[BAD].sha": "len", "Plain": "duration", "Created": "gte"}
	for p, r := range want {
		if got[p] != r {
			t.Errorf("%s: got rule %q (all: %v)", p, got[p], got)
		}
	}
	msg := err.Error()
	for _, w := range []string{"thing: ", `version must be a version like v1.2.3 (got "x")`, "url must be a ws:// or wss:// URL", "Plain must be a positive duration"} {
		if !strings.Contains(msg, w) {
			t.Errorf("message lacks %q: %s", w, msg)
		}
	}
	if strings.Contains(msg, "hunter2") {
		t.Fatal("secret leaked")
	}
	if Struct("ok", sample{Version: "v1.0.0", Items: map[string]inner{"linux_amd64": {SHA: "abcd"}}}) != nil {
		t.Fatal("valid struct rejected")
	}
}

func TestVarAndRequired(t *testing.T) {
	if err := Var("timeout", "0s", "duration"); err == nil || !strings.HasPrefix(err.Error(), "timeout: ") {
		t.Fatal(err)
	}
	if err := Var("x", "", "required"); err == nil || strings.Contains(err.Error(), "got") {
		t.Fatal(err)
	}
	if Var("x", "linux_amd64", "platform") != nil {
		t.Fatal("platform")
	}
	// Non-validation errors (e.g. a non-struct) pass through unchanged.
	if err := Struct("x", 42); err == nil {
		t.Fatal("non-struct accepted")
	}
}

func TestPath(t *testing.T) {
	if path("Manifest.assets[a].url") != "assets[a].url" || path("x") != "x" {
		t.Fatal()
	}
}
