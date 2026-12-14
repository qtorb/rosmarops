package main

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/usage"
)

// «Help us improve RosmarOps»: the question for people who never answered,
// through afterReportUsage, the step after every review.

// Closing the window (the X, Esc, or 10 minutes untouched) is no answer:
// nothing is recorded or sent, and the question comes back at the next review
// with someone present. «Allow statistics» then records the answer, the date
// and the text it answered, and sends.
func TestBV386CloseThenAllow(t *testing.T) {
	stPath, sends := usageTestHome(t, nil, "")
	answers := []usageWindowAnswer{usageWindowLater, usageWindowLater, usageWindowYes}
	asked := 0
	prev := usageWindowHook
	t.Cleanup(func() { usageWindowHook = prev })
	usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) {
		a := answers[asked]
		asked++
		return a, nil
	}
	for i := 0; i < 2; i++ {
		afterReportUsage(t.TempDir(), "en", true)
		if u := loadUsage(t, stPath); u != nil || *sends != 0 {
			t.Fatalf("closed %d times: usage %+v, %d sends", i+1, u, *sends)
		}
	}
	afterReportUsage(t.TempDir(), "en", true)
	u := loadUsage(t, stPath)
	if asked != 3 || u == nil || !u.Enabled || u.DecidedAt != "2026-11-18T12:00:00Z" || u.TextVersion != usage.TextVersion || u.InstallID == "" || *sends != 1 {
		t.Errorf("asked %d times; after Allow: usage %+v, %d sends", asked, u, *sends)
	}
}

// «Don't send statistics» records the answer, with its date and text, and
// sends nothing; the question does not come back. `rosmarops usage off`
// withdraws a «yes» the same way, keeping the record of the answer.
func TestBV386DontSendThenNeverAsked(t *testing.T) {
	stPath, sends := usageTestHome(t, nil, "")
	asked := 0
	prev := usageWindowHook
	t.Cleanup(func() { usageWindowHook = prev })
	usageWindowHook = func(catalog.Catalog) (usageWindowAnswer, func()) { asked++; return usageWindowNo, nil }
	afterReportUsage(t.TempDir(), "en", true)
	afterReportUsage(t.TempDir(), "en", true)
	u := loadUsage(t, stPath)
	if asked != 1 || u == nil || u.Enabled || u.DecidedAt == "" || u.TextVersion != usage.TextVersion || *sends != 0 {
		t.Errorf("asked %d times; usage %+v, %d sends", asked, u, *sends)
	}
}

// The window's two answers weigh the same: one style, one width, the same
// cursor, and no button has the focus when it opens.
func TestBV386EqualButtons(t *testing.T) {
	for _, want := range []string{
		"$yes = New-FlatButton $cfg.yes $fBtnS $cWhite $cInk 1 $true",
		"$no  = New-FlatButton $cfg.no  $fBtnS $cWhite $cInk 1 $true",
		"$yes.Width = $bw; $no.Width = $bw",
		"$form.ActiveControl = $null",
	} {
		if !strings.Contains(usageWindowScript, want) {
			t.Errorf("usage window script lacks %q", want)
		}
	}
	if strings.Contains(usageWindowScript, "$yes.FlatAppearance.MouseOverBackColor =") {
		t.Error("«Allow statistics» has a hover colour «Don't send statistics» lacks")
	}
	cat, _ := catalog.Load("en")
	for k, want := range map[string]string{
		"usage.question.title": "Help us improve RosmarOps",
		"usage.question.allow": "Allow statistics",
		"usage.question.deny":  "Don't send statistics",
	} {
		if got := cat.Text(k, nil); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if body := cat.Text("usage.question.body", nil); strings.Contains(strings.ToLower(body), "anonymous") {
		t.Errorf("the question calls the statistics anonymous: %q", body)
	}
}
