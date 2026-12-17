package guard

import (
	"errors"
	"strings"
	"testing"
)

const ccSettings = `{
  "$schema": "https://json.schemastore.org/claude-code-settings.json",
  "env": {
    "ANTHROPIC_API_KEY": "sk-ant-api03-FAKEFAKEFAKEFAKEFAKEFAKE"
  },
  "permissions": {
    "allow": [
      "Bash(npm run test:*)"
    ],
    "defaultMode": "acceptEdits"
  },
  "model": "opus"
}
`

func TestApplyAndUndoExact(t *testing.T) {
	cases := []struct {
		name, src string
		c         Change
		want      string
	}{
		{
			"ask added to permissions", ccSettings,
			Change{Key: "permissions.ask", Rules: []string{"Read(//home/a/.env)"}},
			`{
  "$schema": "https://json.schemastore.org/claude-code-settings.json",
  "env": {
    "ANTHROPIC_API_KEY": "sk-ant-api03-FAKEFAKEFAKEFAKEFAKEFAKE"
  },
  "permissions": {
    "allow": [
      "Bash(npm run test:*)"
    ],
    "defaultMode": "acceptEdits",
    "ask": [
      "Read(//home/a/.env)"
    ]
  },
  "model": "opus"
}
`,
		},
		{
			"mode replaced", ccSettings,
			Change{Key: "permissions.defaultMode", Value: "default"},
			strings.Replace(ccSettings, `"acceptEdits"`, `"default"`, 1),
		},
		{
			"permissions created", "{\n  \"model\": \"opus\"\n}\n",
			Change{Key: "permissions.blockReadsOutsideWorkingDirectories", Value: true},
			"{\n  \"model\": \"opus\",\n  \"permissions\": {\n    \"blockReadsOutsideWorkingDirectories\": true\n  }\n}\n",
		},
		{
			"ask appended", "{\n\t\"permissions\": {\n\t\t\"ask\": [\n\t\t\t\"Edit(//x)\"\n\t\t]\n\t}\n}",
			Change{Key: "permissions.ask", Rules: []string{"Edit(//x)", "Edit(//y)", "Edit(//z)"}},
			"{\n\t\"permissions\": {\n\t\t\"ask\": [\n\t\t\t\"Edit(//x)\",\n\t\t\t\"Edit(//y)\",\n\t\t\t\"Edit(//z)\"\n\t\t]\n\t}\n}",
		},
		{
			"crlf and bom", "\xEF\xBB\xBF{\r\n    \"sandbox\": {\"type\": \"workspace_readwrite\"}\r\n}\r\n",
			Change{Key: "readBoundary", Value: "workspace"},
			"\xEF\xBB\xBF{\r\n    \"sandbox\": {\"type\": \"workspace_readwrite\"},\r\n    \"readBoundary\": \"workspace\"\r\n}\r\n",
		},
		{
			"one line", `{"a":1,"permissions":{"ask":["Read(//a)"]}}`,
			Change{Key: "permissions.ask", Rules: []string{"Read(//b)"}},
			`{"a":1,"permissions":{"ask":["Read(//a)", "Read(//b)"]}}`,
		},
		{
			"one line with separator", `{"a": 1, "b": 2}`,
			Change{Key: "readBoundary", Value: "workspace"},
			`{"a": 1, "b": 2, "readBoundary": "workspace"}`,
		},
		{
			"empty object", "{}\n",
			Change{Key: "permissions.ask", Rules: []string{"Read(//a)"}},
			"{\n  \"permissions\": {\n    \"ask\": [\n      \"Read(//a)\"\n    ]\n  }\n}\n",
		},
		{
			"empty ask list", "{\n  \"permissions\": {\n    \"ask\": []\n  }\n}\n",
			Change{Key: "permissions.ask", Rules: []string{"Read(//a)"}},
			"{\n  \"permissions\": {\n    \"ask\": [\n      \"Read(//a)\"\n    ]\n  }\n}\n",
		},
		{
			"html characters kept", "{\n  \"x\": \"a<b>&c\"\n}",
			Change{Key: "permissions.ask", Rules: []string{"Edit(//home/a/<b>&.sh)"}},
			"{\n  \"x\": \"a<b>&c\",\n  \"permissions\": {\n    \"ask\": [\n      \"Edit(//home/a/<b>&.sh)\"\n    ]\n  }\n}",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, err := applyChange([]byte(tc.src), tc.c)
			if err != nil {
				t.Fatal(err)
			}
			if string(e.out) != tc.want {
				t.Fatalf("got\n%q\nwant\n%q", e.out, tc.want)
			}
			r := Record{Key: tc.c.Key, Before: e.before, Added: e.added, ParentCreated: e.parentCreated, KeyHashAfter: e.keyHashAfter}
			back, err := undoChange(e.out, r)
			if err != nil {
				t.Fatal(err)
			}
			wantBack := tc.src
			if tc.name == "empty ask list" {
				// The list's inner whitespace was not there before.
				wantBack = "{\n  \"permissions\": {\n    \"ask\": []\n  }\n}\n"
			}
			if string(back) != wantBack {
				t.Fatalf("undo got\n%q\nwant\n%q", back, wantBack)
			}
		})
	}
}

func TestApplyCreatesMissingFile(t *testing.T) {
	e, err := applyChange(nil, Change{Key: "readBoundary", Value: "workspace"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"readBoundary\": \"workspace\"\n}\n"; string(e.out) != want {
		t.Fatalf("got %q", e.out)
	}
	e, err = applyChange(nil, Change{Key: "permissions.ask", Rules: []string{"Read(//a)"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"permissions\": {\n    \"ask\": [\n      \"Read(//a)\"\n    ]\n  }\n}\n"; string(e.out) != want {
		t.Fatalf("got %q", e.out)
	}
}

func TestApplyRefusesWhatItCannotKeep(t *testing.T) {
	cases := map[string]string{
		"line comment":      "{\n  // mine\n  \"model\": \"opus\"\n}",
		"block comment":     "{ /* x */ \"model\": \"opus\" }",
		"trailing comma":    "{\n  \"model\": \"opus\",\n}",
		"two permissions":   `{"permissions": {}, "permissions": {"ask": []}}`,
		"ask not a list":    `{"permissions": {"ask": "Read(//a)"}}`,
		"ask not strings":   `{"permissions": {"ask": [1]}}`,
		"permissions array": `{"permissions": []}`,
		"not an object":     `["a"]`,
		"mode an object":    `{"permissions": {"defaultMode": {"x": "sk-secret"}}}`,
		"mode a long value": `{"permissions": {"defaultMode": "sk-ant-api03-FAKEFAKEFAKE"}}`,
	}
	for name, src := range cases {
		c := Change{Key: "permissions.ask", Rules: []string{"Read(//b)"}}
		if strings.HasPrefix(name, "mode") {
			c = Change{Key: "permissions.defaultMode", Value: "default"}
		}
		if _, err := applyChange([]byte(src), c); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: err = %v, want ErrFormat", name, err)
		}
	}
}

func TestApplyNothingToChange(t *testing.T) {
	if _, err := applyChange([]byte(`{"permissions": {"defaultMode": "default"}}`), Change{Key: "permissions.defaultMode", Value: "default"}); !errors.Is(err, errNothing) {
		t.Fatalf("err = %v", err)
	}
	if _, err := applyChange([]byte(`{"permissions": {"ask": ["Read(//a)"]}}`), Change{Key: "permissions.ask", Rules: []string{"Read(//a)"}}); !errors.Is(err, errNothing) {
		t.Fatalf("err = %v", err)
	}
}

func TestUndoRefusedWhenKeyChanged(t *testing.T) {
	c := Change{Key: "permissions.ask", Rules: []string{"Read(//a)"}}
	e, err := applyChange([]byte(ccSettings), c)
	if err != nil {
		t.Fatal(err)
	}
	r := Record{Key: c.Key, Before: e.before, Added: e.added, ParentCreated: e.parentCreated, KeyHashAfter: e.keyHashAfter}
	// Another rule added by the person after the fix: the key changed.
	changed := strings.Replace(string(e.out), `"Read(//a)"`, `"Read(//a)", "Edit(//z)"`, 1)
	if _, err := undoChange([]byte(changed), r); !errors.Is(err, ErrUndoChanged) {
		t.Fatalf("err = %v", err)
	}
	// Elsewhere in the file: Undo still applies, and keeps the other change.
	other := strings.Replace(string(e.out), `"opus"`, `"sonnet"`, 1)
	back, err := undoChange([]byte(other), r)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(ccSettings, `"opus"`, `"sonnet"`, 1); string(back) != want {
		t.Fatalf("got\n%s", back)
	}
	// The mode put back to what it was by hand: nothing to undo.
	m := Change{Key: "permissions.defaultMode", Value: "default"}
	e, _ = applyChange([]byte(ccSettings), m)
	r = Record{Key: m.Key, Before: e.before, KeyHashAfter: e.keyHashAfter}
	if _, err := undoChange([]byte(ccSettings), r); !errors.Is(err, ErrUndoChanged) {
		t.Fatalf("err = %v", err)
	}
}
