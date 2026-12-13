package release

import (
	"bytes"
	"reflect"
	"testing"
	"time"
)

func FuzzManifestRoundTrip(f *testing.F) {
	f.Add([]byte(`{"version":"v1.0.0","assets":{"linux_amd64":{"url":"https://x/a","sha256":"` + string(bytes.Repeat([]byte("a"), 64)) + `"}}}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`[]`))
	f.Fuzz(func(t *testing.T, b []byte) {
		m, err := ParseManifest(b)
		if err != nil {
			return
		}
		again, err := ParseManifest(m.Encode())
		if err != nil {
			t.Fatalf("encoded manifest rejected: %v\n%s", err, m.Encode())
		}
		if !reflect.DeepEqual(m, again) {
			t.Fatalf("round trip changed the manifest:\n%+v\n%+v", m, again)
		}
	})
}

// Newer is a strict order: irreflexive and asymmetric.
func FuzzNewer(f *testing.F) {
	for _, s := range []string{"v1.0.0", "1.0.1", "v1.0.0-rc.1", "dev", "", "v0.0.0-20260101000000-abcdefabcdef", "v1.0.0+x"} {
		f.Add(s, "v1.0.0")
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		if Newer(a, a) {
			t.Fatalf("Newer(%q, %q)", a, a)
		}
		if Newer(a, b) && Newer(b, a) {
			t.Fatalf("both newer: %q %q", a, b)
		}
		if Newer(a, b) && (!IsVersion(a) || !IsVersion(b)) {
			t.Fatalf("Newer accepted a non-version: %q %q", a, b)
		}
		if c := Canonical(a); IsVersion(a) && Canonical(c) != c {
			t.Fatalf("Canonical not idempotent: %q", a)
		}
	})
}

func TestFromChecksumsSkipsNonBinaries(t *testing.T) {
	sum := string(bytes.Repeat([]byte("b"), 64))
	in := sum + "  obs-cli_linux_amd64\n" + sum + "  obs-cli_windows_arm64.exe\n" + sum + "  obs-cli_linux_amd64.sbom.json\n" + sum + "  README.md\n\n"
	m, err := FromChecksums("v1.0.0", "https://dl/", bytes.NewReader([]byte(in)), time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Assets) != 2 || m.Assets["windows_arm64"].URL == "" {
		t.Fatalf("%+v", m.Assets)
	}
}

func TestPlatform(t *testing.T) {
	if Platform("darwin", "arm64") != "darwin_arm64" {
		t.Fatal()
	}
}
