package main

import (
	"bufio"
	"io"
	"log/slog"
	"strings"
	"time"
)

// The usage statistics window's limit (BV-286). No window may hold the run
// without one: a window nobody touches within usageAnswerLimit is closed and
// counts as unanswered (BV-386: nothing recorded, the notice comes back).
const usageAnswerLimit = 10 * time.Minute

// usageSelfTestEnv is the usage window's self-test hook: with it set, the
// window reports its layout and closes itself as «later» (the journeys on
// Windows). A person never sets it.
const usageSelfTestEnv = "ROSMAROPS_USAGE_WINDOW_SELFTEST"

// readUsageWindow reads the window's lines and delivers its answer: SHOWN once
// it has painted (logged under the self-test hook), then "yes", "no" or
// "later". Other lines (the self-test's layout) are ignored. A stream that
// ends before SHOWN is usageWindowNotShown; one that ends after SHOWN without
// an answer is usageWindowLater.
func readUsageWindow(out io.Reader) <-chan usageWindowAnswer {
	done := make(chan usageWindowAnswer, 1)
	go func() {
		r := bufio.NewReader(out)
		shown := false
		for {
			line, err := r.ReadString('\n')
			switch t := strings.TrimRight(line, "\r\n"); {
			case t == "SHOWN":
				if !shown {
					noteSelfTestShown(t, "usage", usageSelfTestEnv)
				}
				shown = true
			case shown && t == "yes":
				done <- usageWindowYes
				return
			case shown && t == "no":
				done <- usageWindowNo
				return
			case shown && t == "later":
				done <- usageWindowLater
				return
			}
			if err != nil {
				if shown {
					done <- usageWindowLater
				} else {
					done <- usageWindowNotShown
				}
				return
			}
		}
	}()
	return done
}

// awaitUsageWindow waits for the window's answer; with none within limit it
// ends the window (kill) and counts it as unanswered. after is time.After in
// production.
func awaitUsageWindow(done <-chan usageWindowAnswer, limit time.Duration, after func(time.Duration) <-chan time.Time, kill func()) usageWindowAnswer {
	select {
	case a := <-done:
		return a
	case <-after(limit):
		slog.Info("usage window: untouched for 10 minutes; closing it and showing it again next time")
		kill()
		<-done
		return usageWindowUnanswered
	}
}
