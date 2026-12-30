package credfiles

import (
	"strings"
	"testing"
)

// TOMLKeyNames returns only names: sections and keys, bare, quoted and
// dotted, and never takes a line inside a multi-line value for a key.
func TestTOMLKeyNames(t *testing.T) {
	raw := `# a comment
top = "x"
[anthropic]
api_key = "fake-key-value-1234567890"
"oauth_token" = 'fake'   # trailing comment
[ openai ]
api_key = """
not_a_key = "inside a multi-line string"
"""
[xai]
api_key = '''
x = 1
'''
models = [
  "a",
  "b = c",
  { name = "inline" },
]
[bedrock]
region = "eu-west-1"
token = "fake\"quoted = value"
[provider]
'api_key' = "x"
[[servers]]
name = "s"
[a."b.c"]
d.e = 1
= broken
`
	var got []string
	for _, k := range TOMLKeyNames([]byte(raw)) {
		got = append(got, k.Path())
	}
	want := "top anthropic.api_key anthropic.oauth_token openai.api_key xai.api_key xai.models bedrock.region bedrock.token provider.api_key servers.name a.b.c.d.e"
	if g := strings.Join(got, " "); g != want {
		t.Errorf("keys:\n got  %s\n want %s", g, want)
	}
}

// No value ever comes back: not in a key, not in a section.
func TestTOMLKeyNamesKeepNoValue(t *testing.T) {
	secret := "sk-ant-fake-0123456789abcdefghij"
	raw := "[anthropic]\napi_key = \"" + secret + "\"\n[openai]\napi_key = '''\n" + secret + "\n'''\n"
	for _, k := range TOMLKeyNames([]byte(raw)) {
		if strings.Contains(k.Section+k.Key, "sk-ant") {
			t.Fatalf("a value came back: %+v", k)
		}
	}
}
