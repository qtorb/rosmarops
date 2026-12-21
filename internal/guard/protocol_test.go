package guard

import "testing"

func TestParseLink(t *testing.T) {
	const id = "f_0123456789abcdef"
	for _, c := range []struct {
		in string
		ok bool
	}{
		{"rosmarops://fix/" + id, true},
		{"ROSMAROPS://FIX/" + id, true}, // browsers may change the case of the scheme and host
		{"rosmarops://fix/" + id + "/", false},
		{"rosmarops://fix/" + id + "?apply=1", false},
		{"rosmarops://fix/" + id + "#x", false},
		{"rosmarops://fix/" + id + "/extra", false},
		{"rosmarops://fix/F_0123456789ABCDEF", false},
		{"rosmarops://fix/f_0123456789abcde", false},
		{"rosmarops://fix/f_0123456789abcdef0", false},
		{"rosmarops://fix/f_0123456789abcdeg", false},
		{"rosmarops://fix/f_0123456789abcd%65f", false},
		{"rosmarops://fix/../f_0123456789abcdef", false},
		{"rosmarops://undo/" + id, false},
		{"rosmarops://fix/", false},
		{"rosmarops://fix", false},
		{"rosmarops:fix/" + id, false},
		{"rosmarops:///fix/" + id, false},
		{" rosmarops://fix/" + id, false},
		{"rosmarops://fix/" + id + " ", false},
		{"rosmarops://fix/" + id + "\n", false},
		{"https://fix/" + id, false},
		{id, false},
		{"", false},
	} {
		got, ok := ParseLink(c.in)
		if ok != c.ok || (ok && got != id) {
			t.Errorf("ParseLink(%q) = %q, %v; want ok=%v", c.in, got, ok, c.ok)
		}
	}
}

func TestIsLink(t *testing.T) {
	for in, want := range map[string]bool{
		"rosmarops://fix/f_0123456789abcdef": true,
		"RosmarOps:anything":                 true,
		"rosmarops:":                         true,
		"rosmarops":                          false,
		"run":                                false,
		"--lang":                             false,
		"rosmarops-x:":                       false,
	} {
		if got := IsLink(in); got != want {
			t.Errorf("IsLink(%q) = %v, want %v", in, got, want)
		}
	}
}
