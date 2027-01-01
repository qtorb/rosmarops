package credfiles

import (
	"bufio"
	"bytes"
	"strings"
)

// EnvSettings reads a .env file for a reader that must not keep its values:
// names are the keys that have a value, in file order and each once, and
// values holds the value of the keys listed in want and of no other key.
// The value of every other key is only tested for being empty and dropped
// there: it is neither returned nor kept.
//
// A key written twice takes its last line, as Docker Compose and the dotenv
// libraries read it. A value loses one pair of surrounding quotes; an
// unquoted one ends at a « #» comment. A key in want that is absent or
// empty is not in values.
func EnvSettings(raw []byte, want ...string) (names []string, values map[string]string) {
	keep := map[string]bool{}
	for _, k := range want {
		keep[k] = true
	}
	set := map[string]bool{}
	var order []string
	values = map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 64*1024), MaxFileBytes+1)
	for sc.Scan() {
		key, value, ok := envLine(sc.Text())
		if !ok || key == "" {
			continue
		}
		if _, seen := set[key]; !seen {
			order = append(order, key)
		}
		set[key] = value != ""
		delete(values, key)
		if keep[key] && value != "" {
			values[key] = value
		}
	}
	for _, k := range order {
		if set[k] {
			names = append(names, k)
		}
	}
	return names, values
}

// envLine is parseLine for a .env line, with the comment that follows an
// unquoted value taken off.
func envLine(line string) (key, value string, ok bool) {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return "", "", false
	}
	t = strings.TrimSpace(strings.TrimPrefix(t, "export "))
	k, v, found := strings.Cut(t, "=")
	if !found {
		return "", "", false
	}
	v = strings.TrimSpace(v)
	if v != "" && v[0] != '"' && v[0] != '\'' {
		if v[0] == '#' {
			v = ""
		}
		for _, sep := range []string{" #", "\t#"} {
			if i := strings.Index(v, sep); i >= 0 {
				v = strings.TrimSpace(v[:i])
			}
		}
	}
	return strings.TrimSpace(k), unquote(v), true
}
