// Package updatecheck is the state machine behind the "new version available" notice.
//
//	          Load                 Begin              Succeed
//	Unknown ─────────┐   Unknown ───────► Checking ─────────► Fresh
//	Stale   ◄────────┤   Stale   ───────►    │                  │ Interval elapses
//	Fresh   ◄────────┤                       │ Fail             ▼
//	Failed  ◄────────┘                       └────────► Failed ─► Stale (Backoff elapses)
//	Disabled (dev build or opted out): no checks, no notice
//
// A check can run in a separate process: Begin is persisted as StartedAt, and
// for Policy.Lease other runs see Checking instead of starting another check.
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
	StartedAt time.Time `json:"started_at,omitzero"` // a check in flight (possibly in another process)
}

// Policy controls how often to check.
type Policy struct {
	Interval time.Duration // between successful checks
	Backoff  time.Duration // after a failed check
	Lease    time.Duration // how long a started check blocks others
}

// DefaultPolicy checks at most every 12 hours, retries failures after 1 hour,
// and gives a running check a minute before another may start.
var DefaultPolicy = Policy{Interval: 12 * time.Hour, Backoff: time.Hour, Lease: time.Minute}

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
	case rec.StartedAt.After(rec.CheckedAt) && rec.StartedAt.After(rec.FailedAt) &&
		!now.Before(rec.StartedAt) && now.Sub(rec.StartedAt) < p.Lease:
		m.Phase = Checking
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

// Begin moves to Checking and records when, so other processes wait for it.
func (m *Machine) Begin(now time.Time) error {
	if err := m.move(Checking, Unknown, Stale); err != nil {
		return err
	}
	m.Record.StartedAt = now
	return nil
}

// Takeover lets the process that was asked to run the check proceed from any
// enabled phase (it is the one holding the lease, or it was run by hand).
func (m *Machine) Takeover(now time.Time) error {
	if err := m.move(Checking, Unknown, Stale, Fresh, Failed, Checking); err != nil {
		return err
	}
	m.Record.StartedAt = now
	return nil
}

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
	m.Record.FailedAt, m.Record.StartedAt = now, time.Time{}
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
