//go:build windows

package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// sampleDismissCards are the shared test set (BV-184, BV-236 §5): seven
// findings — two new, three the rest (one a key saved in git), one accepted, one dismissed — with reds and yellows, the longest
// (Spanish) texts, to stress the window's layout and scrolling. The «open
// since» dates come from cat.LongDate, so they render in the catalog's long
// form («25 de octubre de 2026» in Spanish) exactly as the real window does.
func sampleDismissCards(cat catalog.Catalog) []report.FindingCard {
	since := func(y int, m time.Month, d int) string {
		return cat.LongDate(time.Date(y, m, d, 0, 0, 0, 0, time.UTC))
	}
	return []report.FindingCard{
		{ID: "f_1", Severity: "red", Title: "Una clave de Supabase que un agente puede leer y enviar fuera", WhatItMeans: "El agente puede leer esta clave y mandarla a un servicio de fuera.", WhenApplies: "Si esa clave es de prueba o no da acceso a nada real, aunque el agente pueda enviarla fuera.", New: true, Agent: "Claude Code", Group: report.CardGroupNew},
		{ID: "f_2", Severity: "yellow", Title: "Otro agente puede escribir la configuración de este agente", WhatItMeans: "Otro agente puede cambiar cómo trabaja este.", WhenApplies: "Si usas a propósito este agente para configurar al otro y revisas cada cambio que hace.", New: true, Agent: "Grok Build (ex Cursor)", Group: report.CardGroupNew},
		{ID: "f_3", Severity: "red", Title: "Tu clave de Supabase: en git", WhatItMeans: "Al menos uno de estos repositorios tiene un remoto. RosmarOps no puede saber sin red si el commit con la clave se subió; si se subió, considera la clave comprometida y revócala en el proveedor.", WhenApplies: cat.Text("findings.when.cred_in_git", nil), Since: since(2026, time.October, 25), Group: report.CardGroupRest, CredID: "cred_3", WhenRotated: cat.Text("findings.when.rotated", nil)},
		{ID: "f_4", Severity: "yellow", Title: "Una clave que un agente puede leer", WhatItMeans: "El agente puede leer esta clave.", WhenApplies: "Si esa clave es de prueba o de un entorno local que no da acceso a nada real.", Since: since(2026, time.November, 1), Agent: "Aider", Group: report.CardGroupRest},
		{ID: "f_5", Severity: "red", Title: "Un hook del proyecto ejecuta un script del repositorio", WhatItMeans: "Un script del repositorio se ejecuta cuando salta un hook.", WhenApplies: "Si el proyecto es tuyo y conoces el script que ejecuta ese hook.", Since: since(2026, time.October, 30), Agent: "Codex", Group: report.CardGroupRest},
		{ID: "f_7", Severity: "yellow", Title: "Claude Code puede cambiar la configuración de otros agentes", WhatItMeans: "El agente puede editar los ajustes de otro agente.", WhenApplies: "Si usas a propósito este agente para configurar al otro y revisas cada cambio que hace.", Since: since(2026, time.October, 28), Agent: "Claude Code", Group: report.CardGroupAccepted},
		{ID: "cred_6", Severity: "yellow", Title: "Una clave de prueba que descartaste", WhatItMeans: "El agente puede leer esta clave.", WhenApplies: "Si esa clave es de prueba o de un entorno local que no da acceso a nada real.", Since: since(2026, time.October, 20), Agent: "Continue", Group: report.CardGroupDismissed},
	}
}

// TestDismissDriver proves the Go-side driver parses the window's answer:
// "save" then the ids, or "cancel". It uses pipes, so it needs no GUI and runs
// on the normal verify-windows job.
func TestDismissDriver(t *testing.T) {
	ch, saved := driveDismissWindow(strings.NewReader("save\nf_1 cred_6\nf_7\n"))
	if !saved || strings.Join(ch.Dismissed, ",") != "f_1,cred_6" || strings.Join(ch.Accepted, ",") != "f_7" {
		t.Errorf("save: %+v saved=%v", ch, saved)
	}
	// BV-314: a third line carries the ids marked «Ya la he cambiado».
	if ch, saved := driveDismissWindow(strings.NewReader("save\nf_1\n\nf_3\n")); !saved || strings.Join(ch.Rotated, ",") != "f_3" || strings.Join(ch.Dismissed, ",") != "f_1" {
		t.Errorf("save with a key changed: %+v saved=%v", ch, saved)
	}
	if ch, saved := driveDismissWindow(strings.NewReader("save\n\n\n")); !saved || len(ch.Dismissed) != 0 || len(ch.Accepted) != 0 {
		t.Errorf("save with nothing chosen: %+v saved=%v", ch, saved)
	}
	if _, saved := driveDismissWindow(strings.NewReader("cancel\n")); saved {
		t.Error("cancel counted as saved")
	}
	if _, saved := driveDismissWindow(strings.NewReader("")); saved {
		t.Error("a closed stream counted as saved")
	}
}

// TestBV236WindowConfig: the window draws W1, W2, the two buttons, the four
// groups and the tally from the catalog, in EN and ES, and each card starts
// with the button of its group chosen (BV-236 §5).
func TestBV236WindowConfig(t *testing.T) {
	want := map[string][]string{
		"en": {"What do you want to do with these findings?", "I accept it", "Dismiss", "Accepted by you", "1 accepted", "{n} dismissed", "None changed"},
		"es": {"¿Qué haces con estos avisos?", "Lo asumo", "Descartar", "Asumidos por ti", "1 asumido", "{n} descartados", "Ninguno cambiado"},
	}
	for lang, w := range want {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		cfg := dismissWindowConfigFrom(cat, sampleDismissCards(cat))
		got := []string{cfg.Q, cfg.Accept, cfg.Dismiss, cfg.GroupAccept, cfg.TallyAOne, cfg.TallyDOther, cfg.TallyNone}
		for i := range w {
			if got[i] != w[i] {
				t.Errorf("%s: %q, want %q", lang, got[i], w[i])
			}
		}
		if cfg.Text != cat.Text("findings.text.accept", nil) || cfg.Tally != "{accepted} · {dismissed}" {
			t.Errorf("%s: W2 %q tally %q", lang, cfg.Text, cfg.Tally)
		}
		states := map[string]string{}
		for _, c := range cfg.Cards {
			states[c.ID] = c.State
		}
		if states["f_7"] != "accepted" || states["cred_6"] != "dismissed" || states["f_1"] != "" || states["f_3"] != "" {
			t.Errorf("%s: initial states %v", lang, states)
		}
	}
}

// With the findings window's self-test hook set, the driver logs the window's
// SHOWN line with its name and treats it as not saved.
func TestDismissDriverSelfTestShown(t *testing.T) {
	log := captureLog(t)
	t.Setenv(findingsSelfTestEnv, "1")
	if _, saved := driveDismissWindow(strings.NewReader("SHOWN\r\nCARDS=7\r\n")); saved {
		t.Fatal("a self-test window is not a save")
	}
	if !strings.Contains(log.String(), "window self-test: shown") || !strings.Contains(log.String(), "window=findings") {
		t.Fatalf("log has no self-test line for the findings window:\n%s", log)
	}
}

// Guard: the driver answers the window's «fix» and «undo» lines with one base64
// JSON line each, and then reads the window's last answer as before.
func TestDismissDriverFixLines(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := &fixOffer{cat: cat, now: time.Now, plans: map[string]guard.Plan{"f_1": {
		FindingID: "f_1", Recipe: rules.ActionBlockReadsOutside, Agent: "Claude Code", Home: home, Path: path,
		Change: guard.Change{Key: "permissions.blockReadsOutsideWorkingDirectories", Value: true},
	}}}
	var reply strings.Builder
	ch, saved := driveDismissWindowFix(strings.NewReader("fix f_1\r\nundo f_1\r\ncancel\r\n"), o, &reply)
	if saved || len(ch.Dismissed) != 0 {
		t.Fatalf("cancel after a fix: %+v saved=%v", ch, saved)
	}
	lines := strings.Fields(reply.String())
	if len(lines) != 2 {
		t.Fatalf("replies: %q", reply.String())
	}
	var got []fixReply
	for _, l := range lines {
		raw, err := base64.StdEncoding.DecodeString(l)
		if err != nil {
			t.Fatal(err)
		}
		var r fixReply
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if !got[0].Undo || got[0].Text != cat.Text("guard.fix.done", map[string]string{"agent": "Claude Code"}) || got[1].Text != cat.Text("guard.fix.undone", nil) {
		t.Fatalf("replies: %+v", got)
	}
}

// The window's configuration carries the last review's map, the one
// report.BuildWindowMap gives, and none when no map is asked for.
func TestDismissWindowCarriesTheMap(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := withMap(dismissWindowConfigFrom(cat, sampleDismissCards(cat)), func() report.WindowMap {
		return report.WindowMap{Unavailable: "x", Width: windowMapWidth}
	}, true)
	raw, err := base64.StdEncoding.DecodeString(dismissWindowInput(cfg))
	if err != nil {
		t.Fatal(err)
	}
	var back struct {
		Map *report.WindowMap `json:"map"`
	}
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.Map == nil || back.Map.Unavailable != "x" || back.Map.Width != windowMapWidth {
		t.Errorf("map: %+v", back.Map)
	}
	if c, _ := withMap(dismissWindowConfigFrom(cat, nil), nil, true); c.Map != nil {
		t.Error("a map with none asked for")
	}
}
