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

// pacerWindow is the window the pacer keeps: a little over a second, so
// that the few milliseconds between letting a send through and the system
// call that makes it can never put a sixth send inside one second.
const pacerWindow = 1100 * time.Millisecond

// pacer spaces sends so that no second holds more than MaxSendsPerSecond of
// them: each send waits until the send MaxSendsPerSecond places before it is
// pacerWindow old.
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

// wait blocks until one more send is allowed, and counts it. It returns the
// context's error when the scan's time is up first.
func (p *pacer) wait(ctx context.Context) error {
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
	p.sent = append(p.sent, p.now())
	if len(p.sent) > MaxSendsPerSecond {
		p.sent = p.sent[len(p.sent)-MaxSendsPerSecond:]
	}
	p.total++
	return nil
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
