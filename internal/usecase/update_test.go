package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func manifest(v string) *release.Manifest {
	return &release.Manifest{Version: v, Assets: map[string]release.Asset{"linux_amd64": {URL: "https://x/" + v, SHA256: "00"}}}
}

func TestUpdater(t *testing.T) {
	src := &relSource{
		manifests: map[string]*release.Manifest{"": manifest("v1.2.0"), "v1.0.0": manifest("v1.0.0")},
		bins:      map[string][]byte{"https://x/v1.2.0": []byte("new"), "https://x/v1.0.0": []byte("old")},
	}
	rep := &replacer{}
	u := &usecase.Updater{Releases: src, Replacer: rep, Platform: "linux_amd64"}
	ctx := context.Background()

	p, err := u.Plan(ctx, "v1.1.0", "", false)
	if err != nil || !p.Newer || !p.Required {
		t.Fatalf("%+v %v", p, err)
	}
	if err := u.Apply(ctx, p, "/bin/obs-cli"); err != nil || rep.target != "/bin/obs-cli" || string(rep.bin) != "new" {
		t.Fatal(err)
	}
	if p, _ = u.Plan(ctx, "v1.2.0", "", false); p.Newer || p.Required {
		t.Fatalf("up to date: %+v", p)
	}
	if p, _ = u.Plan(ctx, "v1.2.0", "", true); !p.Required {
		t.Fatal("force ignored")
	}
	if p, _ = u.Plan(ctx, "v1.2.0", "v1.0.0", false); p.Newer || !p.Required {
		t.Fatalf("pinned downgrade: %+v", p)
	}
	if _, err := u.Plan(ctx, "v1.2.0", "v9.0.0", false); !errors.Is(err, usecase.ErrNotFound) {
		t.Fatal(err)
	}
	if err := u.Apply(ctx, usecase.UpdatePlan{}, ""); err == nil {
		t.Fatal("applied an empty plan")
	}
	u.Platform = "plan9_mips"
	if err := u.Apply(ctx, p, ""); err == nil {
		t.Fatal("applied without an asset for this platform")
	}
	u.Platform = "linux_amd64"
	if err := u.Apply(ctx, usecase.UpdatePlan{Target: &release.Manifest{Version: "v3.0.0", Assets: map[string]release.Asset{"linux_amd64": {URL: "https://x/missing"}}}}, ""); err == nil {
		t.Fatal("applied a missing binary")
	}
	rep.err = errors.New("read-only")
	if err := u.Apply(ctx, p, ""); err == nil {
		t.Fatal("replace error lost")
	}
}
