package credfiles

import (
	"reflect"
	"testing"
)

// EnvSettings gives the names that have a value and the values of the keys
// asked for, and of no other.
func TestEnvSettings(t *testing.T) {
	raw := []byte(`# a comment
ANTHROPIC_API_KEY=sk-ant-not-a-real-key
OPENAI_API_KEY=
export POSTGRES_PASSWORD="p w"
ARTEX_SANDBOX= off  # degraded
ARTEX_BIND_ADDR='0.0.0.0'
EMPTY_QUOTED=""
ONLY_COMMENT= # nothing
NOT A LINE
TWICE=first
TWICE=
LATE=
LATE=x
ARTEX_UNTRUSTED_BOUNDARY=0
ARTEX_UNTRUSTED_BOUNDARY=1
`)
	names, values := EnvSettings(raw, "ARTEX_SANDBOX", "ARTEX_BIND_ADDR", "ARTEX_UNTRUSTED_BOUNDARY", "ABSENT", "OPENAI_API_KEY")
	wantNames := []string{"ANTHROPIC_API_KEY", "POSTGRES_PASSWORD", "ARTEX_SANDBOX", "ARTEX_BIND_ADDR", "LATE", "ARTEX_UNTRUSTED_BOUNDARY"}
	if !reflect.DeepEqual(names, wantNames) {
		t.Errorf("names %v, want %v", names, wantNames)
	}
	wantValues := map[string]string{"ARTEX_SANDBOX": "off", "ARTEX_BIND_ADDR": "0.0.0.0", "ARTEX_UNTRUSTED_BOUNDARY": "1"}
	if !reflect.DeepEqual(values, wantValues) {
		t.Errorf("values %v, want %v", values, wantValues)
	}
}

// Without keys asked for, no value comes back at all.
func TestEnvSettingsKeepsNoValueUnasked(t *testing.T) {
	names, values := EnvSettings([]byte("A=secret-value\nB='another secret'\n"))
	if !reflect.DeepEqual(names, []string{"A", "B"}) || len(values) != 0 {
		t.Errorf("names %v values %v", names, values)
	}
	if names, values := EnvSettings(nil); names != nil || len(values) != 0 {
		t.Errorf("empty file: %v %v", names, values)
	}
}
