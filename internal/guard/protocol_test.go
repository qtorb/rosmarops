package guard

import (
	"strings"
	"testing"
)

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

// TestParseNetworkScanLink: only rosmarops://network/scan/<16 lowercase hex
// digits>, exactly, gives a code; the prefix in other letter case, anything
// around the link or inside the code, another form of the scheme, or a code
// of another length or alphabet gives none.
func TestParseNetworkScanLink(t *testing.T) {
	const code = "0123456789abcdef"
	const link = "rosmarops://network/scan/" + code
	if got, ok := ParseNetworkScanLink(link); !ok || got != code {
		t.Fatalf("the exact link: %q %v", got, ok)
	}
	for _, bad := range []string{
		"", link + "/", link + "?x=1", link + "#home", link + "0", link[:len(link)-1],
		" " + link, link + " ", "\n" + link, link + "\n", "\t" + link,
		"rosmarops:network/scan/" + code, "rosmarops:///network/scan/" + code,
		"rosmarops://network/scan//" + code[1:],
		"ROSMAROPS://NETWORK/SCAN/" + code, "Rosmarops://network/scan/" + code,
		"rosmarops://Network/scan/" + code, "rosmarops://network/SCAN/" + code,
		"rosmarops://network/scan/0123456789ABCDEF", "rosmarops://network/scan/0123456%89abcdef",
		"rosmarops://network/scan/0123456789abcdeg", "rosmarops://network/run/" + code,
		"rosmarops://fix/" + code, "https://network/scan/" + code,
	} {
		if got, ok := ParseNetworkScanLink(bad); ok {
			t.Errorf("%q gives code %q", bad, got)
		}
	}
}

// The start window's link is rosmarops://run exactly: anything after it,
// before it or in other letter case is refused.
func TestIsRunLink(t *testing.T) {
	if !IsRunLink("rosmarops://run") {
		t.Fatal("rosmarops://run refused")
	}
	for _, s := range []string{
		"rosmarops://run/", "rosmarops://run/abc", "rosmarops://run?x=1", "rosmarops://run#x",
		"rosmarops://run%20", " rosmarops://run", "rosmarops://run ", "ROSMAROPS://run", "rosmarops://RUN",
		"rosmarops:run", "rosmarops://runx", "rosmarops://run/0123456789abcdef", "",
	} {
		if IsRunLink(s) {
			t.Errorf("%q accepted", s)
		}
	}
}

// A problem link is exactly rosmarops://accept/<problem id> or
// rosmarops://dismiss/<problem id>: anything else opens nothing.
func TestParseProblemLink(t *testing.T) {
	const id = "p_0123456789abcdef"
	for _, c := range []struct {
		arg, action string
		ok          bool
	}{
		{"rosmarops://accept/" + id, ProblemAccept, true},
		{"rosmarops://dismiss/" + id, ProblemDismiss, true},
		{"rosmarops://ACCEPT/" + id, "", false},
		{"rosmarops://accept/" + id + "/", "", false},
		{"rosmarops://accept/" + id + "?x=1", "", false},
		{"rosmarops://accept/" + id + "#x", "", false},
		{" rosmarops://accept/" + id, "", false},
		{"rosmarops://accept/p_0123456789ABCDEF", "", false},
		{"rosmarops://accept/p_0123456789abcde", "", false},
		{"rosmarops://accept/f_0123456789abcdef", "", false},
		{"rosmarops://accept/p_0123456789abcde%66", "", false},
		{"rosmarops://fix/" + id, "", false},
		{"rosmarops://reject/" + id, "", false},
		{"rosmarops://accept/", "", false},
	} {
		action, got, ok := ParseProblemLink(c.arg)
		if ok != c.ok || action != c.action || (ok && got != id) {
			t.Errorf("%q: %q %q %v, want %q %v", c.arg, action, got, ok, c.action, c.ok)
		}
		if !IsLink(c.arg) && strings.HasPrefix(c.arg, "rosmarops:") {
			t.Errorf("%q is not read as a link", c.arg)
		}
	}
}
