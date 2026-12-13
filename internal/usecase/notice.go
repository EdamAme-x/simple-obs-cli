package usecase

import (
	"context"
	"encoding/json"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/updatecheck"
)

// Notifier drives the update-check state machine: it loads the persisted
// state, checks for a release in the background when one is due, and reports
// whether to show the "new version available" notice.
type Notifier struct {
	Releases ReleaseSource
	Cache    Cache
	Now      Clock
	Policy   updatecheck.Policy
	// CheckTimeout bounds the background check; Grace is how long a finished
	// command waits for it before giving up until the next run.
	CheckTimeout, Grace time.Duration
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

// Start loads the state and begins a check if one is due.
func (n *Notifier) Start(ctx context.Context, current string, enabled bool) *PendingNotice {
	var rec updatecheck.Record
	if b, _, err := n.Cache.Read(noticeKey); err == nil {
		_ = json.Unmarshal(b, &rec)
	}
	p := &PendingNotice{n: n, m: updatecheck.Load(current, rec, n.Now(), n.Policy, enabled)}
	if !p.m.ShouldCheck() || p.m.Begin() != nil {
		return p
	}
	p.before, p.beforeOK = p.m.Notice()
	p.done = make(chan struct{})
	go p.check(ctx)
	return p
}

func (p *PendingNotice) check(ctx context.Context) {
	defer close(p.done)
	ctx, cancel := context.WithTimeout(ctx, p.n.CheckTimeout)
	defer cancel()
	m, err := p.n.Releases.Manifest(ctx, "")
	if err != nil {
		_ = p.m.Fail(p.n.Now())
	} else {
		_ = p.m.Succeed(m.Version, p.n.Now())
	}
	if b, err := json.Marshal(p.m.Record); err == nil {
		_ = p.n.Cache.Write(noticeKey, b)
	}
}

// Wait waits up to the grace period for a running check and returns the notice.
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
