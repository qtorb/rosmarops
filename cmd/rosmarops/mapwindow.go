package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"strconv"
	"strings"

	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/state"
)

// The findings window is a map (the same the report draws) beside a panel.
// While it is open it asks the program for three things, one line each on
// its standard output, and waits for one line of answer on its standard
// input:
//
//   - «layout <w>»: the map placed again for a map w points wide, after the
//     person resized the window. The answer is the layout as base64 JSON.
//   - «intro_seen»: the person closed «How to read the map»; the program
//     records it in state.json (ui.map_intro_seen) so it is not shown by
//     itself again. The answer is «ok».
//   - «fix <id>» and «undo <id>»: the person pressed «Fix it» or «Undo» on
//     that finding, after reading in the panel which file changes and what.
//     The answer is a fixReply as base64 JSON.
//
// Then it ends with «save» and the three lists, «cancel», or «check»: the
// person pressed «Check it now» on a finding just fixed, and the window
// closed so a review can run; it opens again on what that review found.

// mapWindowSession is what answers the window while it is open.
type mapWindowSession struct {
	// fix is «Fix it»: only from `rosmarops findings`, nil otherwise.
	fix *fixOffer
	// m is the map the window draws, kept to place it again for another
	// width; nil when the review has no map.
	m *report.WindowMap
	// statePath is the state where «How to read the map» is recorded as
	// seen; empty when it cannot be recorded.
	statePath string
}

// mapLayoutMin and mapLayoutMax bound the width the window may ask the map
// for: the narrowest map the smallest window draws and far more than any
// screen, so a wrong number cannot make the layout run away.
const (
	mapLayoutMin = 200
	mapLayoutMax = 4000
)

// handle answers one line from the window; ok is false when the line is not
// a request (the window's final answer).
func (s *mapWindowSession) handle(line string) (reply string, ok bool) {
	op, arg, _ := strings.Cut(strings.TrimSpace(line), " ")
	switch op {
	case "layout":
		w, err := strconv.ParseFloat(strings.TrimSpace(arg), 64)
		if err != nil || w < mapLayoutMin {
			w = mapLayoutMin
		}
		if w > mapLayoutMax {
			w = mapLayoutMax
		}
		if s.m == nil {
			return encodeReply(nil), true
		}
		*s.m = s.m.Relayout(w)
		return encodeReply(s.m.Layout), true
	case "intro_seen":
		if s.statePath != "" {
			if err := state.MarkMapIntroSeen(s.statePath); err != nil {
				slog.Info("map window: «How to read the map» not recorded as seen", "err", err)
			}
		}
		return "ok", true
	case "fix", "undo":
		if s.fix == nil {
			return encodeReply(fixReply{}), true
		}
		ans, _ := s.fix.handle(line)
		return encodeReply(ans), true
	}
	return "", false
}

// encodeReply is v as one base64 JSON line.
func encodeReply(v any) string {
	b, _ := json.Marshal(v)
	return base64.StdEncoding.EncodeToString(b)
}

// driveMapWindow answers the window's requests until its final answer and
// returns it (see driveDismissWindow): "save" and the three lists, or
// "cancel" (or a closed stream) for «Not now».
func driveMapWindow(out io.Reader, s *mapWindowSession, reply io.Writer) (findingChoice, bool) {
	r := bufio.NewReader(out)
	first, _ := r.ReadString('\n')
	for s != nil && reply != nil {
		ans, ok := s.handle(strings.TrimRight(first, "\r\n"))
		if !ok {
			break
		}
		if _, err := io.WriteString(reply, ans+"\n"); err != nil {
			return findingChoice{}, false
		}
		first, _ = r.ReadString('\n')
	}
	noteSelfTestShown(first, "findings", findingsSelfTestEnv)
	if strings.TrimRight(first, "\r\n") == "check" && s != nil && s.fix != nil {
		windowCheckAsked = true
		return findingChoice{}, false
	}
	if strings.TrimRight(first, "\r\n") != "save" {
		return findingChoice{}, false
	}
	dismissed, _ := r.ReadString('\n')
	accepted, _ := r.ReadString('\n')
	rotated, _ := r.ReadString('\n')
	return findingChoice{Dismissed: strings.Fields(dismissed), Accepted: strings.Fields(accepted), Rotated: strings.Fields(rotated)}, true
}

// mapForWindow is the map as the window draws it. Without «Fix it» (the
// window a review opens by itself) nothing on it is offered as fixable: the
// blue dot says RosmarOps can fix it with one click, and that window cannot.
func mapForWindow(m report.WindowMap, canFix bool) report.WindowMap {
	if canFix {
		return m
	}
	lines := make([]report.WindowLine, len(m.Lines))
	for i, l := range m.Lines {
		l.Fixable = false
		lines[i] = l
	}
	m.Lines = lines
	fs := make(map[string]report.WindowFinding, len(m.Findings))
	for id, f := range m.Findings {
		f.Fixable = false
		fs[id] = f
	}
	m.Findings = fs
	return m
}
