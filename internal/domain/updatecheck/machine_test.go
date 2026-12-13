package updatecheck

import (
	"testing"
	"time"
)

var (
	t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	p  = Policy{Interval: 12 * time.Hour, Backoff: time.Hour}
)

func TestLoadPhases(t *testing.T) {
	cases := []struct {
		name    string
		current string
		rec     Record
		now     time.Time
		enabled bool
		want    Phase
	}{
		{"opted out", "v1.0.0", Record{}, t0, false, Disabled},
		{"dev build", "dev", Record{}, t0, true, Disabled},
		{"pseudo version", "v0.0.0-20261201000000-abcdefabcdef", Record{}, t0, true, Disabled},
		{"never checked", "v1.0.0", Record{}, t0, true, Unknown},
		{"fresh", "v1.0.0", Record{CheckedAt: t0}, t0.Add(time.Hour), true, Fresh},
		{"stale", "v1.0.0", Record{CheckedAt: t0}, t0.Add(12 * time.Hour), true, Stale},
		{"clock went back", "v1.0.0", Record{CheckedAt: t0}, t0.Add(-time.Minute), true, Stale},
		{"failed in backoff", "v1.0.0", Record{CheckedAt: t0, FailedAt: t0.Add(13 * time.Hour)}, t0.Add(13*time.Hour + time.Minute), true, Failed},
		{"failed, backoff over", "v1.0.0", Record{CheckedAt: t0, FailedAt: t0.Add(13 * time.Hour)}, t0.Add(14 * time.Hour), true, Stale},
		{"failed first check", "v1.0.0", Record{FailedAt: t0}, t0.Add(time.Minute), true, Failed},
		{"failed first check, backoff over", "v1.0.0", Record{FailedAt: t0}, t0.Add(2 * time.Hour), true, Stale},
		{"old failure, newer success", "v1.0.0", Record{CheckedAt: t0, FailedAt: t0.Add(-time.Hour)}, t0.Add(time.Hour), true, Fresh},
	}
	for _, c := range cases {
		m := Load(c.current, c.rec, c.now, p, c.enabled)
		if m.Phase != c.want {
			t.Errorf("%s: phase %s, want %s", c.name, m.Phase, c.want)
		}
		if m.ShouldCheck() != (c.want == Unknown || c.want == Stale) {
			t.Errorf("%s: ShouldCheck = %v", c.name, m.ShouldCheck())
		}
	}
}

func TestSuccessfulCheck(t *testing.T) {
	m := Load("v1.0.0", Record{}, t0, p, true)
	if _, ok := m.Notice(); ok {
		t.Fatal("notice before any check")
	}
	if err := m.Begin(t0); err != nil || m.Phase != Checking {
		t.Fatal(err, m.Phase)
	}
	if err := m.Succeed("v1.1.0", t0); err != nil || m.Phase != Fresh {
		t.Fatal(err, m.Phase)
	}
	n, ok := m.Notice()
	if !ok || n != (Notice{Current: "v1.0.0", Latest: "v1.1.0"}) {
		t.Errorf("notice %v %v", n, ok)
	}
	// The notice repeats on later runs from the persisted record...
	again := Load("v1.0.0", m.Record, t0.Add(time.Hour), p, true)
	if _, ok := again.Notice(); !ok || again.Phase != Fresh {
		t.Error("notice not repeated")
	}
	// ...and stops once updated.
	if _, ok := Load("v1.1.0", m.Record, t0.Add(time.Hour), p, true).Notice(); ok {
		t.Error("notice after update")
	}
	// It is hidden when opted out.
	if _, ok := Load("v1.0.0", m.Record, t0, p, false).Notice(); ok {
		t.Error("notice while disabled")
	}
}

func TestFailedCheckKeepsLastKnown(t *testing.T) {
	m := Load("v1.0.0", Record{Latest: "v1.2.0", CheckedAt: t0}, t0.Add(13*time.Hour), p, true)
	if m.Phase != Stale {
		t.Fatal(m.Phase)
	}
	if err := m.Begin(t0); err != nil {
		t.Fatal(err)
	}
	if err := m.Fail(t0.Add(13 * time.Hour)); err != nil || m.Phase != Failed {
		t.Fatal(err, m.Phase)
	}
	if n, ok := m.Notice(); !ok || n.Latest != "v1.2.0" {
		t.Error("last known release forgotten after a failure")
	}
	if m.Record.CheckedAt != t0 {
		t.Error("CheckedAt changed on failure")
	}
}

func TestInvalidTransitions(t *testing.T) {
	for _, ph := range []Phase{Fresh, Failed, Checking, Disabled} {
		m := &Machine{Phase: ph}
		if m.Begin(t0) == nil {
			t.Errorf("Begin from %s allowed", ph)
		}
	}
	for _, ph := range []Phase{Unknown, Stale, Fresh, Failed, Disabled} {
		m := &Machine{Phase: ph}
		if m.Succeed("v1.0.0", t0) == nil || m.Fail(t0) == nil {
			t.Errorf("finish from %s allowed", ph)
		}
	}
}
