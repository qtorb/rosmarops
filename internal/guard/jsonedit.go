package guard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// ErrFormat is a settings file that cannot be changed without losing part of
// it: not strict JSON (comments, trailing commas), a repeated key in the
// object the recipe changes, a key of the wrong type, or a previous value
// that is not one the recipe expects.
var ErrFormat = errors.New("guard: the file cannot be rewritten without loss")

// The editor changes a settings file by splicing bytes: it inserts, replaces
// or removes only the bytes of the one key (or list entries) a recipe names,
// and leaves every other byte of the file as it was: the order of the keys,
// the indentation, the line endings and a byte order mark. It refuses
// anything that is not strict JSON, so a file with comments is never
// rewritten. After each splice the result is decoded and compared with the
// original plus the intended change; any other difference is a refusal.

// node is one JSON value of the source with its byte span [start, end).
type node struct {
	kind       byte // '{', '[', '"', or 'v' for a number, true, false or null
	start, end int
	members    []member // for '{'
	elems      []node   // for '['
}

// member is one key of an object: the key's opening quote and the value.
type member struct {
	key      string
	keyStart int
	keyEnd   int
	val      node
}

type parser struct {
	src []byte
	i   int
}

func (p *parser) ws() {
	for p.i < len(p.src) {
		switch p.src[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

// value parses one value; the source is already known to be valid JSON.
func (p *parser) value() (node, error) {
	p.ws()
	if p.i >= len(p.src) {
		return node{}, ErrFormat
	}
	start := p.i
	switch p.src[p.i] {
	case '{':
		n := node{kind: '{', start: start}
		p.i++
		p.ws()
		if p.src[p.i] == '}' {
			p.i++
			n.end = p.i
			return n, nil
		}
		for {
			p.ws()
			ks := p.i
			k, err := p.str()
			if err != nil {
				return node{}, err
			}
			ke := p.i
			p.ws()
			p.i++ // ':'
			v, err := p.value()
			if err != nil {
				return node{}, err
			}
			n.members = append(n.members, member{key: k, keyStart: ks, keyEnd: ke, val: v})
			p.ws()
			if p.src[p.i] == ',' {
				p.i++
				continue
			}
			p.i++ // '}'
			n.end = p.i
			return n, nil
		}
	case '[':
		n := node{kind: '[', start: start}
		p.i++
		p.ws()
		if p.src[p.i] == ']' {
			p.i++
			n.end = p.i
			return n, nil
		}
		for {
			v, err := p.value()
			if err != nil {
				return node{}, err
			}
			n.elems = append(n.elems, v)
			p.ws()
			if p.src[p.i] == ',' {
				p.i++
				continue
			}
			p.i++ // ']'
			n.end = p.i
			return n, nil
		}
	case '"':
		if _, err := p.str(); err != nil {
			return node{}, err
		}
		return node{kind: '"', start: start, end: p.i}, nil
	default:
		for p.i < len(p.src) && !strings.ContainsRune(" \t\r\n,]}", rune(p.src[p.i])) {
			p.i++
		}
		return node{kind: 'v', start: start, end: p.i}, nil
	}
}

// str reads a string at p.i and returns its decoded value.
func (p *parser) str() (string, error) {
	start := p.i
	p.i++
	for p.i < len(p.src) {
		switch p.src[p.i] {
		case '\\':
			p.i += 2
			continue
		case '"':
			p.i++
			var s string
			if err := json.Unmarshal(p.src[start:p.i], &s); err != nil {
				return "", ErrFormat
			}
			return s, nil
		}
		p.i++
	}
	return "", ErrFormat
}

// doc is a parsed settings file.
type doc struct {
	src  []byte
	bom  int // 3 when the file starts with a UTF-8 byte order mark
	root node
	nl   string // "\r\n" when the file uses it, else "\n"
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// parse reads a settings file that must be a strict JSON object.
func parse(src []byte) (doc, error) {
	d := doc{src: src, nl: "\n"}
	if bytes.HasPrefix(src, utf8BOM) {
		d.bom = len(utf8BOM)
	}
	body := src[d.bom:]
	if !json.Valid(body) {
		return doc{}, ErrFormat
	}
	p := parser{src: src, i: d.bom}
	root, err := p.value()
	if err != nil || root.kind != '{' {
		return doc{}, ErrFormat
	}
	d.root = root
	if bytes.Contains(src, []byte("\r\n")) {
		d.nl = "\r\n"
	}
	return d, nil
}

// find is the one member called key of object o; ok is false when absent.
// A repeated key is a refusal: which one an agent reads is not ours to guess.
func find(o node, key string) (member, int, bool, error) {
	at, found := -1, false
	var m member
	for i, x := range o.members {
		if x.key != key {
			continue
		}
		if found {
			return member{}, 0, false, ErrFormat
		}
		m, at, found = x, i, true
	}
	return m, at, found, nil
}

// lineIndent is the run of spaces and tabs before position i on its line,
// and whether i is the first non-blank character of the line.
func (d doc) lineIndent(i int) (string, bool) {
	j := i
	for j > 0 && (d.src[j-1] == ' ' || d.src[j-1] == '\t') {
		j--
	}
	if j == 0 || d.src[j-1] == '\n' || j == d.bom {
		return string(d.src[j:i]), true
	}
	return "", false
}

// lineLead is the leading blanks of the line that holds position i.
func (d doc) lineLead(i int) string {
	j := i
	for j > d.bom && d.src[j-1] != '\n' {
		j--
	}
	k := j
	for k < len(d.src) && (d.src[k] == ' ' || d.src[k] == '\t') {
		k++
	}
	return string(d.src[j:k])
}

// unit is the file's indentation step: the indentation of the root's first
// member, or two spaces.
func (d doc) unit() string {
	if len(d.root.members) > 0 {
		if ind, own := d.lineIndent(d.root.members[0].keyStart); own && ind != "" {
			base := d.lineLead(d.root.start)
			if strings.HasPrefix(ind, base) && len(ind) > len(base) {
				return ind[len(base):]
			}
			return ind
		}
	}
	return "  "
}

// layout is how the items of a container are written: multi-line with an
// indentation, or on one line with a separator.
type layout struct {
	multi  bool
	indent string // the items' indentation (multi-line)
	close  string // the closing bracket's indentation (multi-line)
	sep    string // between items on one line
	colon  string // between a key and its value
}

// layoutOf is the layout of container n, whose own line starts with base.
func (d doc) layoutOf(n node) layout {
	base := d.lineLead(n.start)
	l := layout{colon: ": "}
	first := -1
	switch {
	case len(n.members) > 0:
		first = n.members[0].keyStart
		m := n.members[0]
		l.colon = string(d.src[m.keyEnd:m.val.start])
	case len(n.elems) > 0:
		first = n.elems[0].start
	}
	if first < 0 {
		// An empty container: as its parent is laid out, one step deeper.
		l.multi = bytes.ContainsAny(d.src[d.root.start:d.root.end], "\n") || n.start == d.root.start
		l.indent, l.close, l.sep = base+d.unit(), base, ", "
		if root := d.root; len(root.members) > 0 {
			m := root.members[0]
			l.colon = string(d.src[m.keyEnd:m.val.start])
		}
		return l
	}
	ind, own := d.lineIndent(first)
	l.multi = own
	l.indent, l.close = ind, base
	l.sep = ", "
	if len(n.members) > 1 {
		l.sep = string(bytes.TrimLeft(d.src[n.members[0].val.end:n.members[1].keyStart], " \t"))
	} else if len(n.elems) > 1 {
		l.sep = string(bytes.TrimLeft(d.src[n.elems[0].end:n.elems[1].start], " \t"))
	}
	if !strings.HasPrefix(l.sep, ",") {
		l.sep = ", "
	}
	return l
}

// render writes v (a string, a bool, a []string or an *orderedObj) as the
// file writes its values, at indentation ind.
func (d doc) render(v any, ind string, l layout) string {
	switch x := v.(type) {
	case []string:
		if len(x) == 0 {
			return "[]"
		}
		q := make([]string, len(x))
		for i, s := range x {
			q[i] = quote(s)
		}
		if l.multi {
			inner := ind + d.unit()
			return "[" + d.nl + inner + strings.Join(q, ","+d.nl+inner) + d.nl + ind + "]"
		}
		return "[" + strings.Join(q, l.sep) + "]"
	case *orderedObj:
		var b strings.Builder
		b.WriteString("{")
		if l.multi {
			b.WriteString(d.nl + ind + d.unit())
		}
		b.WriteString(quote(x.key) + l.colon + d.render(x.val, ind+d.unit(), l))
		if l.multi {
			b.WriteString(d.nl + ind)
		}
		b.WriteString("}")
		return b.String()
	default:
		out, _ := marshal(v)
		return string(out)
	}
}

// orderedObj is an object of one key, rendered in place.
type orderedObj struct {
	key string
	val any
}

func quote(s string) string {
	out, _ := marshal(s)
	return string(out)
}

// marshal is json.Marshal without HTML escaping, as agents write their
// settings (JavaScript's JSON.stringify does not escape <, > or &).
func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// splice replaces src[from:to] with text.
func splice(src []byte, from, to int, text string) []byte {
	out := make([]byte, 0, len(src)-(to-from)+len(text))
	out = append(out, src[:from]...)
	out = append(out, text...)
	return append(out, src[to:]...)
}

// insertMember adds key: v at the end of object o.
func (d doc) insertMember(o node, key string, v any) []byte {
	l := d.layoutOf(o)
	text := quote(key) + l.colon + d.render(v, l.indent, l)
	if len(o.members) == 0 {
		if l.multi {
			return splice(d.src, o.start+1, o.end-1, d.nl+l.indent+text+d.nl+l.close)
		}
		return splice(d.src, o.start+1, o.end-1, text)
	}
	last := o.members[len(o.members)-1].val.end
	if l.multi {
		return splice(d.src, last, last, ","+d.nl+l.indent+text)
	}
	return splice(d.src, last, last, l.sep+text)
}

// appendElems adds the strings at the end of array a.
func (d doc) appendElems(a node, items []string) []byte {
	l := d.layoutOf(a)
	var b strings.Builder
	for i, s := range items {
		switch {
		case l.multi:
			if i > 0 || len(a.elems) > 0 {
				b.WriteString(",")
			}
			b.WriteString(d.nl + l.indent + quote(s))
		default:
			if i > 0 || len(a.elems) > 0 {
				b.WriteString(l.sep)
			}
			b.WriteString(quote(s))
		}
	}
	if len(a.elems) == 0 {
		if l.multi {
			return splice(d.src, a.start+1, a.end-1, b.String()+d.nl+l.close)
		}
		return splice(d.src, a.start+1, a.end-1, b.String())
	}
	last := a.elems[len(a.elems)-1].end
	return splice(d.src, last, last, b.String())
}

// removeMember deletes member i of object o, with its separator.
func (d doc) removeMember(o node, i int) []byte {
	m := o.members[i]
	switch {
	case i > 0:
		return splice(d.src, o.members[i-1].val.end, m.val.end, "")
	case len(o.members) > 1:
		return splice(d.src, m.keyStart, o.members[1].keyStart, "")
	}
	return splice(d.src, o.start+1, o.end-1, "")
}

// removeElem deletes element i of array a, with its separator.
func (d doc) removeElem(a node, i int) []byte {
	e := a.elems[i]
	switch {
	case i > 0:
		return splice(d.src, a.elems[i-1].end, e.end, "")
	case len(a.elems) > 1:
		return splice(d.src, e.start, a.elems[1].start, "")
	}
	return splice(d.src, a.start+1, a.end-1, "")
}

// decodeAll is the file's whole content as generic values, for the check
// after each splice.
func decodeAll(src []byte) (any, error) {
	src = bytes.TrimPrefix(src, utf8BOM)
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// sameExcept checks that after is before with only the change applied by
// mutate to the decoded content; any other difference is a refusal.
func sameExcept(before, after []byte, mutate func(map[string]any) error) error {
	if !json.Valid(bytes.TrimPrefix(after, utf8BOM)) {
		return fmt.Errorf("%w: the result is not valid JSON", ErrFormat)
	}
	b, err := decodeAll(before)
	if err != nil {
		return ErrFormat
	}
	a, err := decodeAll(after)
	if err != nil {
		return ErrFormat
	}
	bm, ok := b.(map[string]any)
	if !ok {
		return ErrFormat
	}
	if err := mutate(bm); err != nil {
		return err
	}
	if !reflect.DeepEqual(normal(bm), normal(a)) {
		return fmt.Errorf("%w: the result differs elsewhere", ErrFormat)
	}
	return nil
}

// normal turns []string and json.Number into what decodeAll produces, so the
// expected content compares with the decoded one.
func normal(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			out[k] = normal(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = normal(e)
		}
		return out
	case []string:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = e
		}
		return out
	}
	return v
}

// keyHash is the SHA-256 of a value's canonical JSON (keys sorted), so Undo
// can tell whether the key still holds what the fix left without the log
// keeping anything else of the file.
func keyHash(v any) string {
	out, _ := marshal(normal(v))
	return sha256Hex(out)
}
