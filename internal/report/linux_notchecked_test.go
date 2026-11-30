package report_test

import (
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
)

// On Linux the report lists what Linux does not check yet (block 284): the
// scheduled tasks other than the weekly review, the antivirus exclusions, the
// shell startup files and the Python cross-check, in that order, with the
// Linux title, intro and texts; the weekly review and the display language,
// which Linux checks, never show. The same list is in the Markdown and in the
// text for your AI.
func TestRenderLinuxNotChecked(t *testing.T) {
	v := macReport(t, "linux", allNotChecked)
	want := []string{"scheduledtasks", "avexclusions", "shellprofile", "python_cross"}
	if strings.Join(v.NotChecked, ",") != strings.Join(want, ",") {
		t.Fatalf("NotChecked = %v, want %v", v.NotChecked, want)
	}
	keys := map[string]string{
		"title": "html.na.linux.title", "intro": "html.na.linux.intro",
		"scheduledtasks": "html.na.linux.scheduledtasks", "avexclusions": "html.na.avexclusions",
		"shellprofile": "html.na.shellprofile", "python_cross": "html.na.linux.python_cross",
	}
	literal := map[string][2]string{
		"html.na.linux.title":          {"Not checked on Linux yet", "Aún no comprobado en Linux"},
		"html.na.linux.intro":          {"RosmarOps for Linux does not check these yet. They are not reported as clean.", "RosmarOps para Linux aún no comprueba esto. No se da como limpio."},
		"html.na.linux.scheduledtasks": {"Scheduled tasks other than the weekly review (cron, systemd timers)", "Tareas programadas distintas de la revisión semanal (cron, temporizadores de systemd)"},
		"html.na.linux.python_cross":   {"Python packages on this computer, against the threat data", "Paquetes de Python de este ordenador, comparados con los datos de amenazas"},
	}
	for i, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		for k, w := range literal {
			if got := cat.Text(k, nil); got != w[i] {
				t.Errorf("%s %s = %q, want %q", lang, k, got, w[i])
			}
		}
		var na strings.Builder
		na.WriteString(`<li id="not-checked"><strong>` + htmlEscape(cat.Text(keys["title"], nil)) + `</strong> ` + htmlEscape(cat.Text(keys["intro"], nil)) + `<ul>`)
		for _, c := range want {
			na.WriteString(`<li>` + htmlEscape(cat.Text(keys[c], nil)) + `</li>`)
		}
		na.WriteString(`</ul></li>`)
		page := renderHTML(t, lang, v)
		if !strings.Contains(assumeDialog(t, page), na.String()) {
			t.Errorf("%s: no Linux list %q in the window", lang, na.String())
		}
		for _, gone := range []string{"html.na.title", "html.na.intro", "html.na.scheduledtasks", "html.na.python_cross", "html.na.weekly", "html.na.display_language"} {
			if strings.Contains(page, htmlEscape(cat.Text(gone, nil))) {
				t.Errorf("%s: %s on Linux", lang, gone)
			}
		}
		md := report.RenderV2Markdown(v, cat, time.UTC)
		if !strings.Contains(md, "**"+cat.Text(keys["title"], nil)+"** "+cat.Text(keys["intro"], nil)) || !strings.Contains(md, "- "+cat.Text(keys["scheduledtasks"], nil)) {
			t.Errorf("%s: the Markdown has no Linux list", lang)
		}
	}
}
