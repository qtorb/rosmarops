package localscan

import (
	"context"
	"sync"
	"time"
)

// The hard limits of a scan. They are constants, not options: no caller can
// raise them.
const (
	// MaxSendsPerSecond is how many sends a scan makes in any second at
	// most. A send is one mDNS query, one SSDP search, or one connection
	// for a UPnP description.
	MaxSendsPerSecond = 5
	// MaxDuration is how long a scan lasts at most, from its start.
	MaxDuration = 120 * time.Second
	// UPnPTimeout is how long one UPnP description read may take.
	UPnPTimeout = 3 * time.Second
	// UPnPMaxBytes is the largest UPnP description read; a longer one is
	// not used.
	UPnPMaxBytes = 64 << 10
	// listenFor is how long the scan waits for mDNS and SSDP answers.
	listenFor = 4 * time.Second
)

// pacerWindow is the window the pacer keeps: a little over a second, as a
// margin on top of timing each send from after it has left.
const pacerWindow = 1100 * time.Millisecond

// pacer spaces sends so that no second holds more than MaxSendsPerSecond of
// them: each send waits until the send MaxSendsPerSecond places before it is
// pacerWindow old. A send is timed once it has been made, not when it was let
// through: on a slow or busy computer the system call can come well after
// the turn was given, and a time taken before it could let a sixth send into
// the same second. Sends go one at a time.
type pacer struct {
	mu    sync.Mutex
	now   func() time.Time
	sleep func(context.Context, time.Duration) error
	sent  []time.Time
	total int
}

func newPacer() *pacer {
	return &pacer{now: time.Now, sleep: sleepCtx}
}

// send waits until one more send is allowed, makes it with do, and counts
// it, timed from when do returned. It returns the context's error, without
// sending, when the scan's time is up first; otherwise do's error. A send
// that fails still counts: what do sends may have left before it failed.
func (p *pacer) send(ctx context.Context, do func() error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if n := len(p.sent); n >= MaxSendsPerSecond {
		oldest := p.sent[n-MaxSendsPerSecond]
		if d := oldest.Add(pacerWindow).Sub(p.now()); d > 0 {
			if err := p.sleep(ctx, d); err != nil {
				return err
			}
		}
	}
	err := do()
	p.sent = append(p.sent, p.now())
	if len(p.sent) > MaxSendsPerSecond {
		p.sent = p.sent[len(p.sent)-MaxSendsPerSecond:]
	}
	p.total++
	return err
}

// sends is how many sends the pacer let through.
func (p *pacer) sends() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.total
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
