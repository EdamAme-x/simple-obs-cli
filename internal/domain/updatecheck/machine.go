// Package updatecheck is the state machine behind the "new version available" notice.
//
//	          Load                 Begin              Succeed
//	Unknown ─────────┐   Unknown ───────► Checking ─────────► Fresh
//	Stale   ◄────────┤   Stale   ───────►    │                  │ Interval elapses
//	Fresh   ◄────────┤                       │ Fail             ▼
//	Failed  ◄────────┘                       └────────► Failed ─► Stale (Backoff elapses)
//	Disabled (dev build or opted out): no checks, no notice
//
// The notice is shown in every phase where the last known latest release is
// newer than the running version, so it repeats on every run until updated.
package updatecheck

import (
	"fmt"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
)

type Phase string

const (
	Unknown  Phase = "unknown"  // never checked
	Fresh    Phase = "fresh"    // checked within the interval
	Stale    Phase = "stale"    // due for a check
	Checking Phase = "checking" // check in flight
	Failed   Phase = "failed"   // last check failed; waiting for the backoff
	Disabled Phase = "disabled" // dev build or opted out
)

// Record is the persisted result of past checks.
type Record struct {
	Latest    string    `json:"latest,omitempty" validate:"omitempty,semver"`
	CheckedAt time.Time `json:"checked_at"`
	FailedAt  time.Time `json:"failed_at"`
}

// Policy controls how often to check.
type Policy struct {
	Interval time.Duration // between successful checks
	Backoff  time.Duration // after a failed check
}

// DefaultPolicy checks at most every 12 hours and retries failures after 1 hour.
var DefaultPolicy = Policy{Interval: 12 * time.Hour, Backoff: time.Hour}

type Machine struct {
	Current string
	Policy  Policy
	Phase   Phase
	Record  Record
}

// Notice says a newer release exists.
type Notice struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
}

// Valid reports whether a persisted record can be trusted; an invalid one
// (corrupt or edited state file) is treated as never checked.
func (r Record) Valid() bool { return valid.Struct("update state", r) == nil }

// Load derives the phase from the persisted record.
func Load(current string, rec Record, now time.Time, p Policy, enabled bool) *Machine {
	if !rec.Valid() {
		rec = Record{}
	}
	m := &Machine{Current: current, Policy: p, Record: rec}
	switch {
	case !enabled || !release.IsRelease(current):
		m.Phase = Disabled
	case rec.FailedAt.After(rec.CheckedAt) && now.Sub(rec.FailedAt) < p.Backoff:
		m.Phase = Failed
	case rec.CheckedAt.IsZero() && rec.FailedAt.IsZero():
		m.Phase = Unknown
	case now.Sub(rec.CheckedAt) >= p.Interval || now.Before(rec.CheckedAt):
		m.Phase = Stale // also when the clock went backwards
	default:
		m.Phase = Fresh
	}
	return m
}

// ShouldCheck reports whether a check is due.
func (m *Machine) ShouldCheck() bool { return m.Phase == Unknown || m.Phase == Stale }

// Begin moves to Checking.
func (m *Machine) Begin() error { return m.move(Checking, Unknown, Stale) }

// Succeed records the latest release.
func (m *Machine) Succeed(latest string, now time.Time) error {
	if err := m.move(Fresh, Checking); err != nil {
		return err
	}
	m.Record = Record{Latest: latest, CheckedAt: now}
	return nil
}

// Fail records a failed check; the last known latest is kept.
func (m *Machine) Fail(now time.Time) error {
	if err := m.move(Failed, Checking); err != nil {
		return err
	}
	m.Record.FailedAt = now
	return nil
}

// Notice returns the notice to show, if any.
func (m *Machine) Notice() (Notice, bool) {
	if m.Phase == Disabled || !release.Newer(m.Current, m.Record.Latest) {
		return Notice{}, false
	}
	return Notice{Current: release.Canonical(m.Current), Latest: m.Record.Latest}, true
}

func (m *Machine) move(to Phase, from ...Phase) error {
	for _, f := range from {
		if m.Phase == f {
			m.Phase = to
			return nil
		}
	}
	return fmt.Errorf("updatecheck: invalid transition %s -> %s", m.Phase, to)
}
