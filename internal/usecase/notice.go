package usecase

import (
	"context"
	"encoding/json"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/updatecheck"
)

// Notifier drives the update-check state machine: it loads the persisted
// state, starts a check when one is due, and reports whether to show the
// "new version available" notice.
//
// With Spawn set, the check runs in a detached process (CheckNow) and the
// command never waits for the network; the notice appears from the next run.
// Without it, the check runs in this process and Wait gives it up to Grace.
type Notifier struct {
	Releases ReleaseSource
	Cache    Cache
	Now      Clock
	Policy   updatecheck.Policy
	// CheckTimeout bounds one check; Grace is how long an in-process check
	// may delay the end of a command.
	CheckTimeout, Grace time.Duration
	// Spawn starts `obs-cli` in the background to run CheckNow.
	Spawn func() error
}

const noticeKey = "update-check.json"

// PendingNotice is a started update check.
type PendingNotice struct {
	n    *Notifier
	m    *updatecheck.Machine // owned by the check goroutine until done is closed
	done chan struct{}
	// before is the notice decided from the persisted record, used when the
	// check does not finish within the grace period.
	before   updatecheck.Notice
	beforeOK bool
}

func (n *Notifier) load(current string, enabled bool) *updatecheck.Machine {
	var rec updatecheck.Record
	if b, _, err := n.Cache.Read(noticeKey); err == nil {
		_ = json.Unmarshal(b, &rec)
	}
	return updatecheck.Load(current, rec, n.Now(), n.Policy, enabled)
}

func (n *Notifier) save(rec updatecheck.Record) {
	if b, err := json.Marshal(rec); err == nil {
		_ = n.Cache.Write(noticeKey, b)
	}
}

// Start loads the state and begins a check if one is due.
func (n *Notifier) Start(ctx context.Context, current string, enabled bool) *PendingNotice {
	p := &PendingNotice{n: n, m: n.load(current, enabled)}
	p.before, p.beforeOK = p.m.Notice()
	if !p.m.ShouldCheck() || p.m.Begin(n.Now()) != nil {
		return p
	}
	if n.Spawn != nil {
		n.save(p.m.Record) // the lease: other runs now see Checking
		if n.Spawn() != nil {
			_ = p.m.Fail(n.Now())
			n.save(p.m.Record)
		}
		return p
	}
	p.done = make(chan struct{})
	go func() {
		defer close(p.done)
		n.check(ctx, p.m)
	}()
	return p
}

// CheckNow runs one check and persists the result. It is what the spawned
// background process executes.
func (n *Notifier) CheckNow(ctx context.Context, current string) error {
	m := n.load(current, true)
	if err := m.Takeover(n.Now()); err != nil {
		return err // disabled: dev build
	}
	n.check(ctx, m)
	return nil
}

func (n *Notifier) check(ctx context.Context, m *updatecheck.Machine) {
	ctx, cancel := context.WithTimeout(ctx, n.CheckTimeout)
	defer cancel()
	if man, err := n.Releases.Manifest(ctx, ""); err != nil {
		_ = m.Fail(n.Now())
	} else {
		_ = m.Succeed(man.Version, n.Now())
	}
	n.save(m.Record)
}

// Wait returns the notice, waiting up to the grace period for an in-process check.
func (p *PendingNotice) Wait() (updatecheck.Notice, bool) {
	if p.done != nil {
		select {
		case <-p.done:
		case <-time.After(p.n.Grace):
			return p.before, p.beforeOK // the check keeps running and persists for the next run
		}
	}
	return p.m.Notice()
}

// Phase exposes the machine's phase (for diagnostics and tests).
func (p *PendingNotice) Phase() updatecheck.Phase {
	if p.done != nil {
		select {
		case <-p.done:
		default:
			return updatecheck.Checking
		}
	}
	return p.m.Phase
}
