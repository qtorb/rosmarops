package spacenet

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/qtorb/rosmarops/internal/state"
)

// usageStateAt writes a state whose usage answer is u and returns its path.
func usageStateAt(t *testing.T, u *state.Usage) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "state.json")
	st, err := state.DefaultState("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	st.Usage = u
	if err := state.SaveState(p, st); err != nil {
		t.Fatal(err)
	}
	return p
}

// usageServer is a local endpoint that counts the connections it receives;
// SendUsage is pointed at it instead of app.rosmarops.com.
func usageServer(t *testing.T) *int32 {
	t.Helper()
	var hits int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(ts.Close)
	orig := problemsClient
	problemsClient = func() (*http.Client, string) { return ts.Client(), ts.URL }
	t.Cleanup(func() { problemsClient = orig })
	return &hits
}

const usageTestID = "3b2c1d4e-5f60-4a7b-8c9d-0e1f2a3b4c5d"

// The function that sends checks the state itself: called directly, without a
// «yes» in the state, it opens no connection, whatever consent it is handed.
func TestSendUsageRefusesWithoutYesInState(t *testing.T) {
	hits := usageServer(t)
	for _, tc := range []struct {
		name string
		u    *state.Usage
	}{
		{"no answer", nil},
		{"no", &state.Usage{Enabled: false, DecidedAt: "2026-12-15T10:00:00Z", TextVersion: 3, InstallID: usageTestID}},
	} {
		stPath := usageStateAt(t, tc.u)
		if _, err := UsageConsentFromState(stPath); !errors.Is(err, ErrNoUsageConsent) {
			t.Errorf("%s: consent error %v, want ErrNoUsageConsent", tc.name, err)
		}
		// A consent naming this state, as other code could build in this
		// package: the send still reads the state and refuses.
		status, err := SendUsage(context.Background(), UsageConsent{statePath: stPath}, []byte(`{}`))
		if !errors.Is(err, ErrNoUsageConsent) || status != 0 {
			t.Errorf("%s: SendUsage status %d err %v, want ErrNoUsageConsent", tc.name, status, err)
		}
	}
	if status, err := SendUsage(context.Background(), UsageConsent{}, []byte(`{}`)); !errors.Is(err, ErrNoUsageConsent) || status != 0 {
		t.Errorf("zero consent: status %d err %v", status, err)
	}
	if n := atomic.LoadInt32(hits); n != 0 {
		t.Errorf("%d connections without a «yes» in the state", n)
	}
}

// A «yes» to text 3, or to an earlier text, sends once. A «yes» withdrawn
// after the consent was read (rosmarops usage off in between) sends nothing.
func TestSendUsageWithYesAndAfterWithdrawal(t *testing.T) {
	hits := usageServer(t)
	for _, tv := range []int{3, 2, 1} {
		stPath := usageStateAt(t, &state.Usage{Enabled: true, DecidedAt: "2026-12-15T10:00:00Z", TextVersion: tv, InstallID: usageTestID})
		c, err := UsageConsentFromState(stPath)
		if err != nil {
			t.Fatalf("yes to text %d: %v", tv, err)
		}
		if status, err := SendUsage(context.Background(), c, []byte(`{}`)); err != nil || status != http.StatusNoContent {
			t.Errorf("yes to text %d: status %d err %v", tv, status, err)
		}
	}
	if n := atomic.LoadInt32(hits); n != 3 {
		t.Fatalf("%d sends with a yes, want 3", n)
	}
	stPath := usageStateAt(t, &state.Usage{Enabled: true, DecidedAt: "2026-12-15T10:00:00Z", TextVersion: 3, InstallID: usageTestID})
	c, err := UsageConsentFromState(stPath)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := state.LoadState(stPath)
	st.Usage.Enabled = false
	if err := state.SaveState(stPath, st); err != nil {
		t.Fatal(err)
	}
	if _, err := SendUsage(context.Background(), c, []byte(`{}`)); !errors.Is(err, ErrNoUsageConsent) {
		t.Errorf("after the yes was withdrawn: %v, want ErrNoUsageConsent", err)
	}
	if n := atomic.LoadInt32(hits); n != 3 {
		t.Errorf("%d sends after the withdrawal, want still 3", n)
	}
}

// A «yes» without the date it was given or the text it answered is no proof
// of consent (the state's schema already refuses such a state).
func TestUsageAllowedNeedsDateAndText(t *testing.T) {
	for _, tc := range []struct {
		name string
		u    *state.Usage
		ok   bool
	}{
		{"no answer", nil, false},
		{"no", &state.Usage{Enabled: false, DecidedAt: "2026-12-15T10:00:00Z", TextVersion: 3}, false},
		{"yes without its date", &state.Usage{Enabled: true, TextVersion: 3}, false},
		{"yes without its text version", &state.Usage{Enabled: true, DecidedAt: "2026-12-15T10:00:00Z"}, false},
		{"yes to text 3", &state.Usage{Enabled: true, DecidedAt: "2026-12-15T10:00:00Z", TextVersion: 3}, true},
		{"yes to text 1", &state.Usage{Enabled: true, DecidedAt: "2026-11-18T10:00:00Z", TextVersion: 1}, true},
	} {
		if got := UsageAllowed(tc.u); got != tc.ok {
			t.Errorf("%s: UsageAllowed %v, want %v", tc.name, got, tc.ok)
		}
	}
}
