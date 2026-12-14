package main

import (
	"bufio"
	"io"
	"log/slog"
	"strings"
	"time"
)

// The «Scan my network» window. On Windows the scan starts only when the
// person presses the button «Scan my network», under the text that says
// what it will do. Where there is no window (macOS, Linux) or it cannot be
// shown, the same text is asked in the console instead.

// networkWindowAnswer is what the window got.
type networkWindowAnswer int

const (
	// networkWindowNotShown: no window here, or it could not be shown; the
	// question is asked in the console.
	networkWindowNotShown networkWindowAnswer = iota
	// networkWindowScan: the person pressed «Scan my network».
	networkWindowScan
	// networkWindowNotNow: «Not now», the X, Esc, or no answer in time.
	// Nothing is scanned.
	networkWindowNotNow
)

// networkSelfTestEnv is the window's self-test hook (the Windows CI job):
// with it set, the window reports its layout and answers by itself. A person
// never sets it.
const networkSelfTestEnv = "ROSMAROPS_NETWORK_WINDOW_SELFTEST"

// networkWindowTexts splits the signed question into the window's title, its
// first sentence (the question itself), and its body, without the console's
// answer prompt. Both come from the one catalog text, so the window and the
// console always say the same.
func networkWindowTexts(ask string) (title, body string) {
	text := strings.TrimSpace(ask)
	if i := strings.LastIndex(text, "\n"); i >= 0 && strings.HasPrefix(strings.TrimSpace(text[i+1:]), "[") {
		text = strings.TrimSpace(text[:i])
	}
	if i := strings.Index(text, "? "); i >= 0 {
		return text[:i+1], strings.TrimSpace(text[i+2:])
	}
	return text, ""
}

// readNetworkWindow reads the window's lines: SHOWN once it has painted,
// then "scan" or "notnow". A stream that ends before SHOWN is
// networkWindowNotShown; one that ends after SHOWN with no answer is «Not
// now». Other lines (the self-test's layout) are ignored.
func readNetworkWindow(out io.Reader) <-chan networkWindowAnswer {
	done := make(chan networkWindowAnswer, 1)
	go func() {
		r := bufio.NewReader(out)
		shown := false
		for {
			line, err := r.ReadString('\n')
			switch t := strings.TrimRight(line, "\r\n"); {
			case t == "SHOWN":
				if !shown {
					noteSelfTestShown(t, "network", networkSelfTestEnv)
				}
				shown = true
			case shown && t == "scan":
				done <- networkWindowScan
				return
			case shown && t == "notnow":
				done <- networkWindowNotNow
				return
			}
			if err != nil {
				if shown {
					done <- networkWindowNotNow
				} else {
					done <- networkWindowNotShown
				}
				return
			}
		}
	}()
	return done
}

// awaitNetworkWindow waits for the answer; with none within limit it ends
// the window (kill) and counts it as «Not now». after is time.After in
// production.
func awaitNetworkWindow(done <-chan networkWindowAnswer, limit time.Duration, after func(time.Duration) <-chan time.Time, kill func()) networkWindowAnswer {
	select {
	case a := <-done:
		return a
	case <-after(limit):
		slog.Info("network window: no answer in 10 minutes; nothing scanned")
		kill()
		<-done
		return networkWindowNotNow
	}
}
