package usecase

import (
	"context"
	"errors"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
)

// Updater installs releases over the running binary.
type Updater struct {
	Releases ReleaseSource
	Replacer BinaryReplacer
	Platform string
}

// UpdatePlan is the outcome of comparing the running version with a release.
type UpdatePlan struct {
	Current  string
	Target   *release.Manifest
	Newer    bool
	Required bool // whether Apply will install (newer, forced or pinned)
}

// Plan fetches the manifest for version ("" = latest) and decides what to do.
func (u *Updater) Plan(ctx context.Context, current, version string, force bool) (UpdatePlan, error) {
	m, err := u.Releases.Manifest(ctx, version)
	if err != nil {
		return UpdatePlan{}, err
	}
	newer := release.Newer(current, m.Version)
	return UpdatePlan{Current: current, Target: m, Newer: newer, Required: newer || force || version != ""}, nil
}

// Apply downloads the plan's binary for this platform, verifies it and replaces target.
func (u *Updater) Apply(ctx context.Context, p UpdatePlan, target string) error {
	if p.Target == nil {
		return errors.New("update: no target release")
	}
	a, err := p.Target.Asset(u.Platform)
	if err != nil {
		return err
	}
	bin, err := u.Releases.Download(ctx, a)
	if err != nil {
		return err
	}
	return u.Replacer.Replace(target, bin)
}
