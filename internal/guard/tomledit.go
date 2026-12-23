package guard

import (
	"reflect"
	"regexp"

	"github.com/qtorb/rosmarops/internal/tomlsubset"
)

// A TOML settings file (Codex's config.toml) is never rewritten: the one
// change Guard makes in it is to replace, on its own line, the value of a key
// that is already there. Every other byte of the file stays as it was, its
// comments and its other keys included.

// tomlLine is a top-level `key = "value"` line: the text before the value,
// the quote, the value, and what follows it on the line (spaces, a comment,
// the carriage return of a Windows line ending).
var tomlLine = regexp.MustCompile(`^([ \t]*[A-Za-z0-9_-]+[ \t]*=[ \t]*)(["'])([a-z-]{1,32})(["'])([ \t]*(?:#[^\r\n]*)?\r?)$`)

// tomlReplace sets the top-level string key of src from the value from to the
// value to. ok is false, with nothing changed, when the key does not hold
// from; cur is then the value it holds ("" when it has none).
//
// The file is refused (ErrFormat) when it is outside the part of TOML
// RosmarOps reads, when the key is not written on one plain line of its own
// before the first table, or when the result would not read back as the same
// file with only that key changed.
func tomlReplace(src []byte, key, from, to string) (out []byte, cur string, ok bool, err error) {
	before, perr := tomlsubset.Parse(src)
	if perr != nil {
		return nil, "", false, ErrFormat
	}
	switch v := before[key].(type) {
	case nil:
		return nil, "", false, nil
	case string:
		cur = v
	default:
		return nil, "", false, ErrFormat
	}
	if cur != from {
		return nil, cur, false, nil
	}
	start, end, found := -1, -1, 0
	for at := 0; at < len(src); {
		stop := at
		for stop < len(src) && src[stop] != '\n' {
			stop++
		}
		line := src[at:stop]
		if first := firstByte(line); first == '[' {
			break // the first table: what follows is not top level
		}
		if m := tomlLine.FindSubmatchIndex(line); m != nil && keyOf(line[m[2]:m[3]]) == key && m[4+1]-m[4] == 1 && line[m[4]] == line[m[8]] && string(line[m[6]:m[7]]) == from {
			start, end = at+m[6], at+m[7]
			found++
		}
		at = stop + 1
	}
	if found != 1 {
		return nil, cur, false, ErrFormat
	}
	out = make([]byte, 0, len(src)+len(to))
	out = append(out, src[:start]...)
	out = append(out, to...)
	out = append(out, src[end:]...)
	after, perr := tomlsubset.Parse(out)
	if perr != nil {
		return nil, cur, false, ErrFormat
	}
	before[key] = to
	if !reflect.DeepEqual(before, after) {
		return nil, cur, false, ErrFormat
	}
	return out, cur, true, nil
}

// firstByte is the first byte of a line that is not a space or a tab, or 0.
func firstByte(line []byte) byte {
	for _, c := range line {
		if c != ' ' && c != '\t' {
			return c
		}
	}
	return 0
}

// keyOf is the key of the text before a line's value: without its spaces and
// its equals sign.
func keyOf(prefix []byte) string {
	i, j := 0, len(prefix)
	for i < j && (prefix[i] == ' ' || prefix[i] == '\t') {
		i++
	}
	for j > i && (prefix[j-1] == ' ' || prefix[j-1] == '\t' || prefix[j-1] == '=') {
		j--
	}
	return string(prefix[i:j])
}
