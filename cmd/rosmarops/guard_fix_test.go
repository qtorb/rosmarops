package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/rules"
)

// The window's «fix» and «undo» lines apply and undo the recipe, with the
// signed texts; any other line is not the fix's.
func TestFixOfferHandle(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	orig := "{\n  \"model\": \"opus\"\n}\n"
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	p := guard.Plan{
		FindingID: "f_1", Recipe: rules.ActionManualDefaultMode, Agent: "Claude Code", Home: home, Path: path,
		Change: guard.Change{Key: "permissions.defaultMode", Value: "default"},
	}
	o := &fixOffer{cat: cat, plans: map[string]guard.Plan{"f_1": p}, now: time.Now}

	title, body, ok := o.confirm("f_1")
	if !ok || title != "Fix this in Claude Code?" ||
		body != "RosmarOps will change one setting in "+filepath.Join("~", ".claude", "settings.json")+" so that Claude Code will ask you before every change it makes (manual mode). Nothing else in the file changes, and you can undo it from here." {
		t.Fatalf("confirm = %q, %q, %v", title, body, ok)
	}
	if _, _, ok := o.confirm("f_2"); ok {
		t.Fatal("a finding without a recipe offers a fix")
	}
	if _, _, ok := (*fixOffer)(nil).confirm("f_1"); ok {
		t.Fatal("no offer, yet a fix")
	}

	if _, ok := o.handle("save"); ok {
		t.Fatal("«save» taken as a fix line")
	}
	r, ok := o.handle("fix f_1")
	if !ok || r.Text != "Done. Claude Code uses the new setting the next time you open it." || !r.Undo {
		t.Fatalf("fix = %+v, %v", r, ok)
	}
	if got, _ := os.ReadFile(path); string(got) == orig {
		t.Fatal("not fixed")
	}
	r, ok = o.handle("undo f_1")
	if !ok || r.Text != "Undone. The setting is back as it was before the fix." || r.Undo {
		t.Fatalf("undo = %+v, %v", r, ok)
	}
	if got, _ := os.ReadFile(path); string(got) != orig {
		t.Fatalf("undo not exact:\n%s", got)
	}
}

// Every fix recipe has its visible text, in every language, and it fits after
// «so that {agent} will» / «para que {agent}»: a {target} only for the ask
// rules, nothing else to fill.
func TestEveryRecipeHasItsText(t *testing.T) {
	for _, lang := range catalog.Langs() {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, code := range guard.Recipes {
			key := "guard.recipe." + code
			if !cat.Has(key) {
				t.Errorf("%s: no %s", lang, key)
				continue
			}
			text := cat.Text(key, map[string]string{"target": "~/x"})
			if strings.ContainsAny(text, "{}") {
				t.Errorf("%s: %s leaves a placeholder: %q", lang, key, text)
			}
		}
	}
	if len(guard.Recipes) != 5 {
		t.Errorf("recipes = %v; each new recipe needs the owner's sign-off", guard.Recipes)
	}
}
