package main

import (
	"errors"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/problems"
	"github.com/qtorb/rosmarops/internal/report"
)

// TestNetworkRunningStepNotShownIsNoted: on Windows, a running step that
// cannot be shown is noted in the problems notebook exactly as a window that
// cannot open: step_failed in the notify step, from the closed lists.
func TestNetworkRunningStepNotShownIsNoted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	talk, ok := newNetworkWindowTalk(cat, nil, false)
	w, isWindow := talk.(*windowTalk)
	if !ok || !isWindow {
		t.Fatal("no window conversation")
	}
	ev := make(chan netEvent, 2)
	w.after = func(time.Duration) <-chan time.Time { return nil }
	w.start = func(netWindowStep) (*netWindowProc, bool) {
		return &netWindowProc{send: func(netWindowStep) error { return errors.New("pipe closed") }, ev: ev, end: func() {}, kill: func() {}}, true
	}
	ev <- netEvent{shown: true}
	ev <- netEvent{seq: 1, id: netAnswerScan}
	if w.step(netAskScan()) != netAnswerScan {
		t.Fatal("no answer to the first step")
	}
	if _, shown := w.running(func() {}); shown {
		t.Fatal("the running step is shown after a failed send")
	}
	dir, err := report.DefaultReportDir()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := problems.New(report.DataDir(dir)).Load()
	if err != nil || len(entries) != 1 || entries[0].Code != problems.StepFailed || entries[0].Step != problems.StepNotify {
		t.Fatalf("notebook %+v %v", entries, err)
	}
}
