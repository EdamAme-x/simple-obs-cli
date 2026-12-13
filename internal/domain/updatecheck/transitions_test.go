package updatecheck

import (
	"testing"
	"time"
)

// Every (phase, event) pair: the allowed transitions and nothing else.
func TestTransitionTable(t *testing.T) {
	phases := []Phase{Unknown, Fresh, Stale, Checking, Failed, Disabled}
	type event struct {
		name string
		do   func(m *Machine) error
	}
	events := []event{
		{"begin", func(m *Machine) error { return m.Begin(t0) }},
		{"succeed", func(m *Machine) error { return m.Succeed("v2.0.0", t0) }},
		{"fail", func(m *Machine) error { return m.Fail(t0) }},
		{"takeover", func(m *Machine) error { return m.Takeover(t0) }},
	}
	allowed := map[Phase]map[string]Phase{
		Unknown:  {"begin": Checking},
		Stale:    {"begin": Checking},
		Checking: {"succeed": Fresh, "fail": Failed, "takeover": Checking},
		Fresh:    {"takeover": Checking},
		Failed:   {"takeover": Checking},
	}
	allowed[Unknown]["takeover"] = Checking
	allowed[Stale]["takeover"] = Checking
	for _, ph := range phases {
		for _, ev := range events {
			m := &Machine{Current: "v1.0.0", Policy: p, Phase: ph, Record: Record{Latest: "v1.5.0"}}
			err := ev.do(m)
			want, ok := allowed[ph][ev.name]
			switch {
			case ok && (err != nil || m.Phase != want):
				t.Errorf("%s + %s: %v, phase %s, want %s", ph, ev.name, err, m.Phase, want)
			case !ok && (err == nil || m.Phase != ph):
				t.Errorf("%s + %s: allowed (phase %s)", ph, ev.name, m.Phase)
			case !ok && m.Record.Latest != "v1.5.0":
				t.Errorf("%s + %s: record changed by a rejected event", ph, ev.name)
			}
		}
	}
}

// The notice shows exactly when the last known release is newer, in every phase but Disabled.
func TestNoticeInEveryPhase(t *testing.T) {
	for _, ph := range []Phase{Unknown, Fresh, Stale, Checking, Failed, Disabled} {
		for latest, newer := range map[string]bool{"v1.1.0": true, "v1.0.0": false, "v0.9.0": false, "": false, "junk": false} {
			m := &Machine{Current: "v1.0.0", Phase: ph, Record: Record{Latest: latest}}
			_, ok := m.Notice()
			if ok != (newer && ph != Disabled) {
				t.Errorf("%s latest=%q: notice %v", ph, latest, ok)
			}
		}
	}
}

// A full day of runs every 10 minutes checks at most once per interval and
// retries failures only after the backoff.
func TestCheckCadence(t *testing.T) {
	var rec Record
	checks := 0
	fail := false
	for now := t0; now.Before(t0.Add(48 * time.Hour)); now = now.Add(10 * time.Minute) {
		fail = now.After(t0.Add(30*time.Hour)) && now.Before(t0.Add(34*time.Hour))
		m := Load("v1.0.0", rec, now, p, true)
		if !m.ShouldCheck() {
			continue
		}
		checks++
		if err := m.Begin(now); err != nil {
			t.Fatal(err)
		}
		if fail {
			_ = m.Fail(now)
		} else {
			_ = m.Succeed("v1.1.0", now)
		}
		rec = m.Record
	}
	// 48h / 12h = 4 successful checks, plus at most 4 hourly retries during the outage.
	if checks < 4 || checks > 9 {
		t.Fatalf("%d checks", checks)
	}
}

func FuzzLoad(f *testing.F) {
	f.Add("v1.0.0", "v1.1.0", int64(0), int64(0), int64(3600), true)
	f.Add("dev", "v9.0.0", int64(-5), int64(7), int64(1), false)
	f.Fuzz(func(t *testing.T, cur, latest string, checked, failed, now int64, enabled bool) {
		rec := Record{Latest: latest, CheckedAt: time.Unix(checked, 0), FailedAt: time.Unix(failed, 0)}
		m := Load(cur, rec, time.Unix(now, 0), p, enabled)
		if !enabled && m.Phase != Disabled {
			t.Fatal("enabled=false must disable")
		}
		if m.Phase == Checking {
			t.Fatal("Load never yields Checking")
		}
		if n, ok := m.Notice(); ok && (n.Latest != latest || m.Phase == Disabled) {
			t.Fatalf("%+v", n)
		}
	})
}

// A check started by another process holds a lease; others neither start one
// nor lose the last known notice meanwhile.
func TestLease(t *testing.T) {
	lp := Policy{Interval: 12 * time.Hour, Backoff: time.Hour, Lease: time.Minute}
	m := Load("v1.0.0", Record{Latest: "v1.1.0", CheckedAt: t0}, t0.Add(13*time.Hour), lp, true)
	if !m.ShouldCheck() {
		t.Fatal("not due")
	}
	start := t0.Add(13 * time.Hour)
	if err := m.Begin(start); err != nil || m.Record.StartedAt != start {
		t.Fatal(err)
	}
	rec := m.Record
	for _, c := range []struct {
		after time.Duration
		want  Phase
	}{{0, Checking}, {30 * time.Second, Checking}, {time.Minute, Stale}, {-time.Second, Stale}} {
		o := Load("v1.0.0", rec, start.Add(c.after), lp, true)
		if o.Phase != c.want {
			t.Errorf("after %v: %s, want %s", c.after, o.Phase, c.want)
		}
		if _, ok := o.Notice(); !ok {
			t.Errorf("after %v: notice lost while checking", c.after)
		}
	}
	// Finishing clears the lease.
	_ = m.Succeed("v1.2.0", start.Add(time.Second))
	if !m.Record.StartedAt.IsZero() {
		t.Fatal("lease kept after success")
	}
	m = Load("v1.0.0", rec, start, lp, true)
	_ = m.Takeover(start)
	_ = m.Fail(start)
	if !m.Record.StartedAt.IsZero() {
		t.Fatal("lease kept after failure")
	}
}
