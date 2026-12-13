package release

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
)

const zeroSum = "0000000000000000000000000000000000000000000000000000000000000000"

func TestValidate(t *testing.T) {
	good := Asset{URL: "https://x/y", SHA256: zeroSum}
	cases := map[string]struct {
		m          Manifest
		path, rule string
	}{
		"bad version":   {Manifest{Version: "1.0", Assets: map[string]Asset{"a_b": good}}, "version", "semver"},
		"no version":    {Manifest{Assets: map[string]Asset{"a_b": good}}, "version", "required"},
		"no assets":     {Manifest{Version: "v1.0.0"}, "assets", "required"},
		"empty assets":  {Manifest{Version: "v1.0.0", Assets: map[string]Asset{}}, "assets", "min"},
		"bad platform":  {Manifest{Version: "v1.0.0", Assets: map[string]Asset{"Linux-AMD64": good}}, "assets[Linux-AMD64]", "platform"},
		"no url":        {Manifest{Version: "v1.0.0", Assets: map[string]Asset{"a_b": {SHA256: zeroSum}}}, "assets[a_b].url", "required"},
		"relative url":  {Manifest{Version: "v1.0.0", Assets: map[string]Asset{"a_b": {URL: "bin/x", SHA256: zeroSum}}}, "assets[a_b].url", "http_url"},
		"short sum":     {Manifest{Version: "v1.0.0", Assets: map[string]Asset{"a_b": {URL: "https://x", SHA256: "abc"}}}, "assets[a_b].sha256", "len"},
		"non-hex sum":   {Manifest{Version: "v1.0.0", Assets: map[string]Asset{"a_b": {URL: "https://x", SHA256: strings.Repeat("z", 64)}}}, "assets[a_b].sha256", "hexadecimal"},
		"bad published": {Manifest{Version: "v1.0.0", PublishedAt: "yesterday", Assets: map[string]Asset{"a_b": good}}, "published_at", "datetime"},
	}
	for name, c := range cases {
		err := c.m.Validate()
		var ve *valid.Error
		if !errors.As(err, &ve) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		found := false
		for _, f := range ve.Fields {
			found = found || (f.Path == c.path && f.Rule == c.rule)
		}
		if !found {
			t.Errorf("%s: want %s/%s, got %v", name, c.path, c.rule, ve.Fields)
		}
	}
	m := Manifest{Version: "1.0.0", PublishedAt: "2026-12-13T00:00:00Z", Assets: map[string]Asset{"a_b": good}}
	if err := m.Validate(); err != nil {
		t.Errorf("valid manifest: %v", err)
	}
	// Every problem is reported at once.
	err := (&Manifest{Assets: map[string]Asset{"X": {}}}).Validate()
	var ve *valid.Error
	if !errors.As(err, &ve) || len(ve.Fields) < 4 {
		t.Fatalf("%v", err)
	}
}

func TestParseManifest(t *testing.T) {
	m, err := ParseManifest([]byte(`{"version":"v1.2.3","assets":{"linux_amd64":{"url":"https://u/x","sha256":"` + zeroSum + `"}},"future":1}`))
	if err != nil || m.Assets["linux_amd64"].URL != "https://u/x" {
		t.Fatal(m, err)
	}
	for _, bad := range []string{`{`, `{"version":"x"}`, `[]`} {
		if _, err := ParseManifest([]byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestFromChecksumsAndEncode(t *testing.T) {
	in := zeroSum + "  obs-cli_linux_amd64\n" +
		"a" + zeroSum[1:] + " *obs-cli_windows_amd64.exe\n" +
		zeroSum + "  obs-cli_linux_amd64.sbom.json\n" +
		zeroSum + "  other_linux_amd64\n" +
		"garbage line with words\n\n"
	m, err := FromChecksums("v1.0.0", "https://dl/v1.0.0/", strings.NewReader(in), time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600)))
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "version": "v1.0.0",
  "published_at": "2026-01-02T02:04:05Z",
  "assets": {
    "linux_amd64": {"url": "https://dl/v1.0.0/obs-cli_linux_amd64", "sha256": "` + zeroSum + `"},
    "windows_amd64": {"url": "https://dl/v1.0.0/obs-cli_windows_amd64.exe", "sha256": "a` + zeroSum[1:] + `"}
  }
}
`
	if got := string(m.Encode()); got != want {
		t.Errorf("layout changed (install.sh depends on it):\n%s", got)
	}
	back, err := ParseManifest(m.Encode())
	if err != nil || back.Assets["linux_amd64"] != m.Assets["linux_amd64"] {
		t.Errorf("round trip: %+v %v", back, err)
	}
	if _, err := FromChecksums("v1.0.0", "x", strings.NewReader("nothing"), time.Time{}); err == nil {
		t.Error("empty checksums accepted")
	}
	m2, _ := FromChecksums("v1.0.0", "x", strings.NewReader(zeroSum+"  obs-cli_linux_amd64"), time.Time{})
	if strings.Contains(string(m2.Encode()), "published_at") {
		t.Error("zero time written")
	}
	if _, err := FromChecksums("v1.0.0", "x", errReader{}, time.Time{}); err == nil {
		t.Error("read error ignored")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errTest }

var errTest = &testErr{}

type testErr struct{}

func (*testErr) Error() string { return "boom" }

func TestAsset(t *testing.T) {
	m := Manifest{Version: "v1.0.0", Assets: map[string]Asset{"linux_amd64": {URL: "u"}, "darwin_arm64": {URL: "v"}}}
	if a, err := m.Asset("linux_amd64"); err != nil || a.URL != "u" {
		t.Error(a, err)
	}
	if _, err := m.Asset("plan9_386"); err == nil || !strings.Contains(err.Error(), "available: darwin_arm64, linux_amd64") {
		t.Error(err)
	}
	if Platform("linux", "arm64") != "linux_arm64" {
		t.Error("Platform")
	}
}

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		cur, latest string
		want        bool
	}{
		{"v1.0.0", "v1.0.1", true}, {"1.0.0", "v1.1.0", true}, {"v1.2.0", "v1.10.0", true},
		{"v1.0.0", "v1.0.0", false}, {"v2.0.0", "v1.9.9", false}, {"v1.0.0-rc.1", "v1.0.0", true},
		{"dev", "v1.0.0", false}, {"v1.0.0", "garbage", false}, {"", "v1.0.0", false},
		{"v1.0.0", "v2", false}, {"0", "v1.0.0", false}, {"v1.0.0", "v1.0.1+meta", false},
	} {
		if got := Newer(c.cur, c.latest); got != c.want {
			t.Errorf("Newer(%s, %s) = %v", c.cur, c.latest, got)
		}
	}
	for v, want := range map[string]bool{
		"v1.0.0": true, "1.2.3": true, "v1.0.0-rc.1": true, "dev": false, "": false,
		"v0.0.0-20261213150000-abcdefabcdef": false, "v1.2.4-0.20261213150000-abcdefabcdef": false, "v1.0.0+dirty": false, "v1": false, "1.2": false,
	} {
		if got := IsRelease(v); got != want {
			t.Errorf("IsRelease(%s) = %v", v, got)
		}
	}
	if Canonical("1.0.0") != "v1.0.0" || Canonical("v1") != "v1" || Canonical("") != "" {
		t.Error("Canonical")
	}
	if !IsVersion("1.0.0") || !IsVersion("v1.0.0-rc.1") || IsVersion("x") || IsVersion("v1.0") || IsVersion("v1.0.0+meta") {
		t.Error("IsVersion")
	}
}
