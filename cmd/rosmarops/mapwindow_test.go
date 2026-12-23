package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/state"
)

// recipesFix makes the recipes of a sample review fixes, the way the review
// does when a recipe closes every way of its finding (completeness full).
// The samples' own recipes only lower the exposure, and the window's blue
// dot, count and «Fix it» are only for a change that makes the finding go
// away, so the window tests that need them start from this.
func recipesFix(v *report.V2) {
	for i := range v.Findings {
		for j, a := range v.Findings[i].Actions {
			if guard.IsRecipe(a.Code) {
				v.Findings[i].Actions[j].Completeness = rules.CompletenessFull
			}
		}
	}
}

// The window tests' sample reviews have fixable findings once their recipes
// are fixes, and none before: their recipes only lower the exposure.
func TestSampleReviewsHaveFixableFindings(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("testdata", "mapreview")
	count := func(fix bool) int {
		v, err := report.ReadV2(dir, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := v.LoadMapGraph(dir); err != nil {
			t.Fatal(err)
		}
		if fix {
			recipesFix(&v)
		}
		n := 0
		for _, f := range report.BuildWindowMap(v, cat, "/h", nil, windowMapWidth).Findings {
			if f.Fixable {
				n++
			}
		}
		return n
	}
	if n := count(false); n != 0 {
		t.Errorf("%d findings are fixable with recipes that only lower the exposure", n)
	}
	if n := count(true); n == 0 {
		t.Error("no fixable finding in the sample review once its recipes are fixes")
	}
}

// decodeReply reads one base64 JSON answer of the session into v.
func decodeReply(t *testing.T, line string, v any) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("reply %q: %v", line, err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("reply %s: %v", raw, err)
	}
}

// The window asks for the map again for another width, records «How to read
// the map» as seen, and ends with its answer; every request gets one line.
func TestMapWindowSession(t *testing.T) {
	dir := t.TempDir()
	stPath := filepath.Join(dir, "state.json")
	st, err := state.DefaultState("0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.SaveState(stPath, st); err != nil {
		t.Fatal(err)
	}
	m := report.WindowMap{Width: 790}
	s := &mapWindowSession{m: &m, statePath: stPath}

	var reply bytes.Buffer
	in := strings.NewReader("layout 512\nintro_seen\nfix f_1\nsave\nf_1\n\n\n")
	ch, saved := driveMapWindow(in, s, &reply)
	if !saved || strings.Join(ch.Dismissed, ",") != "f_1" {
		t.Fatalf("answer: %+v saved=%v", ch, saved)
	}
	lines := strings.Split(strings.TrimRight(reply.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("replies: %q", lines)
	}
	if m.Width != 512 {
		t.Errorf("map placed for %v, want 512", m.Width)
	}
	if lines[1] != "ok" {
		t.Errorf("intro_seen answered %q", lines[1])
	}
	var fr fixReply
	decodeReply(t, lines[2], &fr)
	if fr.Text != "" || fr.Undo || fr.State != "" || len(fr.Also) != 0 {
		t.Errorf("a fix without «Fix it» did something: %+v", fr)
	}
	back, err := state.LoadState(stPath)
	if err != nil {
		t.Fatal(err)
	}
	if !back.MapIntroSeen() {
		t.Error("«How to read the map» not recorded as seen")
	}
}

// A width out of bounds is brought back within them, and a map that cannot
// be drawn answers null.
func TestMapWindowLayoutBounds(t *testing.T) {
	m := report.WindowMap{}
	s := &mapWindowSession{m: &m}
	for in, want := range map[string]float64{"layout 10": mapLayoutMin, "layout 99999": mapLayoutMax, "layout x": mapLayoutMin} {
		if _, ok := s.handle(in); !ok {
			t.Fatalf("%q not a request", in)
		}
		if m.Width != want {
			t.Errorf("%q: width %v, want %v", in, m.Width, want)
		}
	}
	if ans, _ := (&mapWindowSession{}).handle("layout 600"); ans != encodeReply(nil) {
		t.Errorf("no map answered %q", ans)
	}
	if _, ok := s.handle("save"); ok {
		t.Error("«save» taken as a request")
	}
}

// Without a state to record it in, nothing is written and the window still
// gets its answer.
func TestMapWindowIntroWithoutState(t *testing.T) {
	if ans, ok := (&mapWindowSession{}).handle("intro_seen"); !ok || ans != "ok" {
		t.Errorf("answer %q %v", ans, ok)
	}
}

// The window a review opens by itself cannot fix: nothing on its map is
// offered as fixable. The one `rosmarops findings` opens keeps the map as is.
func TestMapForWindow(t *testing.T) {
	m := report.WindowMap{
		Lines:    []report.WindowLine{{ID: "l1", Fixable: true}},
		Findings: map[string]report.WindowFinding{"f_1": {Fixable: true}},
	}
	if got := mapForWindow(m, true); !got.Lines[0].Fixable || !got.Findings["f_1"].Fixable {
		t.Error("«Fix it» available, yet the map lost its fixable lines")
	}
	got := mapForWindow(m, false)
	if got.Lines[0].Fixable || got.Findings["f_1"].Fixable {
		t.Error("a window that cannot fix offers a fix")
	}
	if !m.Lines[0].Fixable || !m.Findings["f_1"].Fixable {
		t.Error("mapForWindow changed the map it was given")
	}
}

// The window names what a «+N more» stands for: a line from an agent past
// the bar's six names its agent, and a «+N more» lists what it hides.
func TestMapWindowNamesFolded(t *testing.T) {
	const want = "foreach ($n in @($MapData.folded)) { if ($n) { $NodeById[$n.id] = $n } }"
	if !strings.Contains(mapWindowScript, want) {
		t.Errorf("the window script does not name folded elements: lacks %s", want)
	}
}

// The window's list has one row per problem: every finding of the sample
// review is in exactly one row, a row's level is its worst finding's, and
// only a row of several findings says how many. (The sample is small: the
// grouping itself is checked on nine agents in tests/trust.)
func TestWindowProblemsOfTheSampleReview(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("testdata", "mapreview")
	v, err := report.ReadV2(dir, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.LoadMapGraph(dir); err != nil {
		t.Fatal(err)
	}
	cards := report.FindingCards(v, cat, "/h")
	ps := report.Problems(v, cat, "/h", cards)
	if len(ps) == 0 || len(ps) > len(cards) {
		t.Fatalf("%d problems for %d findings", len(ps), len(cards))
	}
	sev := map[string]string{}
	for _, c := range cards {
		sev[c.ID] = c.Severity
	}
	in := map[string]string{}
	for _, p := range ps {
		if p.Title == "" || strings.ContainsAny(p.Title, "{}<>") {
			t.Errorf("problem %s: title %q", p.Key, p.Title)
		}
		worst := "yellow"
		for _, id := range p.Findings {
			if other, dup := in[id]; dup {
				t.Errorf("finding %s is in %s and in %s", id, other, p.Key)
			}
			in[id] = p.Key
			if sev[id] == "red" {
				worst = "red"
			}
		}
		if p.Severity != worst {
			t.Errorf("problem %s is %s and its worst finding is %s", p.Key, p.Severity, worst)
		}
		if len(p.Findings) > 1 {
			if !strings.HasPrefix(p.CountText, strconv.Itoa(len(p.Findings))+" ") {
				t.Errorf("problem %s of %d findings says %q", p.Key, len(p.Findings), p.CountText)
			}
		} else if p.CountText != "" {
			t.Errorf("problem %s of one finding says %q", p.Key, p.CountText)
		}
	}
	for _, c := range cards {
		if in[c.ID] == "" {
			t.Errorf("finding %s is in no problem", c.ID)
		}
	}
}
