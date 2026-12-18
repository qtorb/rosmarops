package report_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/schemas"
	"github.com/qtorb/rosmarops/internal/schemaval"
)

// space-view.v1 accepts computer_name (1 to 60 characters, no control
// character) and findings[].group (the closed list of groups), both optional,
// and refuses anything else in them.
func TestSpaceViewComputerNameAndGroupSchema(t *testing.T) {
	sch, err := schemaval.Compile(schemas.SpaceViewSchema)
	if err != nil {
		t.Fatal(err)
	}
	base := func() map[string]any {
		return map[string]any{
			"schema_version": "space-view.v1", "rosmarops_version": "0.25.0",
			"generated_at": "2026-12-17T10:00:00Z", "host_id": "0123456789abcdef", "os": "windows",
			"agents": []any{}, "keys": []any{}, "changes": []any{}, "top_action": nil,
			"findings": []any{map[string]any{
				"id": "f_1", "rule": "cred_readable", "severity": "red", "agent_id": "claude-code",
				"weight": 1, "score_after_fix": nil, "file": nil, "text": map[string]any{"en": map[string]any{"title": "t", "what_it_means": "w", "steps": []any{}, "paste_block": nil}},
			}},
		}
	}
	valid := func(doc map[string]any) bool {
		raw, _ := json.Marshal(doc)
		res, err := sch.Validate(raw)
		if err != nil {
			t.Fatal(err)
		}
		return res.Valid()
	}
	finding := func(doc map[string]any) map[string]any {
		return doc["findings"].([]any)[0].(map[string]any)
	}

	if !valid(base()) {
		raw, _ := json.Marshal(base())
		res, _ := sch.Validate(raw)
		t.Fatalf("a package without computer_name and group is refused: %v", res.Errors())
	}
	doc := base()
	doc["computer_name"] = strings.Repeat("A", 60)
	finding(doc)["group"] = "keys"
	if !valid(doc) {
		t.Error("a package with computer_name of 60 characters and a group is refused")
	}
	for name, mod := range map[string]func(map[string]any){
		"computer_name of 61 characters":  func(d map[string]any) { d["computer_name"] = strings.Repeat("A", 61) },
		"computer_name with a line break": func(d map[string]any) { d["computer_name"] = "A\nB" },
		"empty computer_name":             func(d map[string]any) { d["computer_name"] = "" },
		"an unknown group":                func(d map[string]any) { finding(d)["group"] = "money" },
	} {
		d := base()
		mod(d)
		if valid(d) {
			t.Errorf("%s is accepted", name)
		}
	}

	// The enum is the program's closed list of groups, the same as agents[].groups.
	var s struct {
		Properties struct {
			Findings struct {
				Items struct {
					Properties struct {
						Group struct {
							Enum []string `json:"enum"`
						} `json:"group"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"findings"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schemas.SpaceViewSchema, &s); err != nil {
		t.Fatal(err)
	}
	got := slices.Clone(s.Properties.Findings.Items.Properties.Group.Enum)
	want := slices.Clone(index.GroupOrder)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("findings[].group enum = %v, want index.GroupOrder %v", got, want)
	}
}
