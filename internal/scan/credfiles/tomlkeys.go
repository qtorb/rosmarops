package credfiles

import "strings"

// TOMLKey is a key of a TOML file: the table it is in (dotted, "" for the
// root) and its own dotted name.
type TOMLKey struct {
	Section string
	Key     string
}

// Path is the key's full dotted name, "section.key" (or "key" at the root).
func (k TOMLKey) Path() string {
	if k.Section == "" {
		return k.Key
	}
	return k.Section + "." + k.Key
}

// TOMLKeyNames lists the keys of a TOML file by name, in file order: the
// [table] and [[array]] headers and each «key =» of a line, bare, quoted or
// dotted. It never decodes a value: after the «=» it only looks for where
// the value ends (a multi-line string or array that goes on to the next
// lines), so a line inside a value is never taken for a key. A line it
// cannot read as a key is skipped. Values are neither returned nor kept.
func TOMLKeyNames(raw []byte) []TOMLKey {
	var (
		out     []TOMLKey
		section string
		ml      string // closing delimiter of an open multi-line string
		depth   int    // open arrays of a value that goes on
	)
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if ml != "" {
			i := strings.Index(line, ml)
			if i < 0 {
				continue
			}
			rest := line[i+len(ml):]
			ml = ""
			if depth > 0 {
				depth, ml = valueEnd(rest, depth)
			}
			continue
		}
		if depth > 0 {
			depth, ml = valueEnd(line, depth)
			continue
		}
		s := strings.TrimLeft(line, " \t")
		if s == "" || s[0] == '#' {
			continue
		}
		if s[0] == '[' {
			name := strings.TrimPrefix(s, "[")
			name = strings.TrimPrefix(name, "[")
			if parts, rest, ok := dottedKey(name); ok && strings.HasPrefix(strings.TrimLeft(rest, " \t"), "]") {
				section = strings.Join(parts, ".")
			}
			continue
		}
		parts, rest, ok := dottedKey(s)
		if !ok {
			continue
		}
		rest = strings.TrimLeft(rest, " \t")
		if !strings.HasPrefix(rest, "=") {
			continue
		}
		out = append(out, TOMLKey{Section: section, Key: strings.Join(parts, ".")})
		depth, ml = valueEnd(rest[1:], 0)
	}
	return out
}

// dottedKey reads a dotted key at the start of s (bare, "quoted" or
// 'literal' parts, separated by dots and spaces) and returns its parts and
// what follows.
func dottedKey(s string) (parts []string, rest string, ok bool) {
	for {
		s = strings.TrimLeft(s, " \t")
		if s == "" {
			return nil, "", false
		}
		var part string
		switch s[0] {
		case '"':
			end := closingQuote(s[1:], '"')
			if end < 0 {
				return nil, "", false
			}
			part, s = s[1:1+end], s[2+end:]
		case '\'':
			end := strings.IndexByte(s[1:], '\'')
			if end < 0 {
				return nil, "", false
			}
			part, s = s[1:1+end], s[2+end:]
		default:
			n := 0
			for n < len(s) && isBareKeyByte(s[n]) {
				n++
			}
			if n == 0 {
				return nil, "", false
			}
			part, s = s[:n], s[n:]
		}
		parts = append(parts, part)
		t := strings.TrimLeft(s, " \t")
		if !strings.HasPrefix(t, ".") {
			return parts, s, true
		}
		s = t[1:]
	}
}

func isBareKeyByte(c byte) bool {
	return c == '_' || c == '-' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// closingQuote is the index in s of the quote q that closes a basic string,
// skipping escaped characters; -1 when it does not close on this line.
func closingQuote(s string, q byte) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case q:
			return i
		}
	}
	return -1
}

// valueEnd follows the rest of a line of a value, starting with depth open
// arrays, and returns the arrays still open at its end and, when a
// multi-line string opens and does not close on it, its closing delimiter.
// Strings are skipped, not read; a # outside a string ends the line.
func valueEnd(s string, depth int) (int, string) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '#':
			return depth, ""
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		case '"', '\'':
			delim := strings.Repeat(string(c), 3)
			if strings.HasPrefix(s[i:], delim) {
				end := strings.Index(s[i+3:], delim)
				if end < 0 {
					return depth, delim
				}
				i += 3 + end + 2
				continue
			}
			var end int
			if c == '"' {
				end = closingQuote(s[i+1:], '"')
			} else {
				end = strings.IndexByte(s[i+1:], '\'')
			}
			if end < 0 {
				return depth, ""
			}
			i += 1 + end
		}
	}
	return depth, ""
}
