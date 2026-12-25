package guard

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ErrUndoChanged is an Undo whose key no longer holds what the fix left.
var ErrUndoChanged = errors.New("guard: the setting changed after the fix")

// errNothing is a fix whose key already holds the recipe's value.
var errNothing = errors.New("guard: nothing to change")

// Change is what a recipe writes: a list key and the entries to add to it, or
// a key and its value.
type Change struct {
	Key   string   // "permissions.ask", "permissions.defaultMode", "readBoundary", ...
	Rules []string // entries to add to the list at Key
	Value any      // the value of a scalar key (bool or string)
	// From, for a key of a TOML file, is the one value the fix replaces: the
	// fix changes nothing when the key holds anything else.
	From string
}

// Before is the key's value before a fix: whether it existed and, for a key
// with one value, the value. For a list it holds nothing: the fix only adds
// entries, and the log names the ones it added.
type Before struct {
	Existed bool `json:"existed"`
	Value   any  `json:"value,omitempty"`
}

// edited is the result of a fix or an Undo on a file's content.
type edited struct {
	out           []byte
	before        Before
	added         []string
	parentCreated bool
	keyHashAfter  string
}

// scalarOK is the shape a scalar key's previous value must have to be kept in
// the log: a boolean, or a short word such as a mode name. Anything else is
// not what the recipe expects there, and the file is left as it is.
var scalarWord = regexp.MustCompile(`^[A-Za-z]{1,32}$`)

func scalarOK(raw []byte) (any, bool) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, false
	}
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		return x, scalarWord.MatchString(x)
	}
	return nil, false
}

// split is the parent key ("permissions" or "") and the key's own name.
func split(key string) (string, string) {
	if name, ok := strings.CutPrefix(key, "permissions."); ok {
		return "permissions", name
	}
	return "", key
}

// parentOf is the object holding the key: the root, or its permissions
// object (ok false when absent).
func (d doc) parentOf(parent string) (node, int, bool, error) {
	if parent == "" {
		return d.root, -1, true, nil
	}
	m, i, ok, err := find(d.root, parent)
	if err != nil || !ok {
		return node{}, -1, false, err
	}
	if m.val.kind != '{' {
		return node{}, -1, false, ErrFormat
	}
	return m.val, i, true, nil
}

// applyChange makes the recipe's change in src. A file that does not exist
// is passed as nil and is created with only the change.
func applyChange(src []byte, c Change) (edited, error) {
	if c.From != "" {
		return applyTOML(src, c)
	}
	parent, name := split(c.Key)
	var val any = c.Value
	if c.Rules != nil {
		val = c.Rules
	}
	if src == nil {
		var v any = val
		if parent != "" {
			v = &orderedObj{key: name, val: val}
			name = parent
		}
		d := doc{src: []byte("{}"), nl: "\n"}
		d.root = node{kind: '{', start: 0, end: 2}
		out := d.insertMember(d.root, name, v)
		out = append(out, '\n')
		e := edited{out: out, added: slices.Clone(c.Rules), parentCreated: parent != ""}
		e.keyHashAfter = keyHash(val)
		return e, nil
	}
	d, err := parse(src)
	if err != nil {
		return edited{}, err
	}
	e := edited{}
	obj, _, ok, err := d.parentOf(parent)
	if err != nil {
		return edited{}, err
	}
	if !ok {
		e.parentCreated = true
		e.out = d.insertMember(d.root, parent, &orderedObj{key: name, val: val})
		e.added = slices.Clone(c.Rules)
	} else {
		m, _, has, err := find(obj, name)
		if err != nil {
			return edited{}, err
		}
		switch {
		case !has:
			e.out = d.insertMember(obj, name, val)
			e.added = slices.Clone(c.Rules)
		case c.Rules != nil:
			e.before.Existed = true
			if m.val.kind != '[' {
				return edited{}, ErrFormat
			}
			present := map[string]bool{}
			for _, el := range m.val.elems {
				var s string
				if el.kind != '"' || json.Unmarshal(d.src[el.start:el.end], &s) != nil {
					return edited{}, ErrFormat
				}
				present[s] = true
			}
			for _, r := range c.Rules {
				if !present[r] {
					e.added = append(e.added, r)
					present[r] = true
				}
			}
			if len(e.added) == 0 {
				return edited{}, errNothing
			}
			e.out = d.appendElems(m.val, e.added)
		default:
			old, ok := scalarOK(d.src[m.val.start:m.val.end])
			if !ok {
				return edited{}, ErrFormat
			}
			if old == c.Value {
				return edited{}, errNothing
			}
			e.before = Before{Existed: true, Value: old}
			e.out = splice(d.src, m.val.start, m.val.end, d.render(c.Value, "", d.layoutOf(obj)))
		}
	}
	if !e.before.Existed && c.Rules == nil {
		e.before = Before{}
	}
	if err := sameExcept(src, e.out, func(m map[string]any) error {
		setKey(m, parent, name, func(cur any) any {
			if c.Rules == nil {
				return c.Value
			}
			list, _ := cur.([]any)
			out := slices.Clone(list)
			for _, r := range e.added {
				out = append(out, r)
			}
			return out
		})
		return nil
	}); err != nil {
		return edited{}, err
	}
	after, err := decodeAll(e.out)
	if err != nil {
		return edited{}, ErrFormat
	}
	e.keyHashAfter = keyHash(getKey(after, parent, name))
	return e, nil
}

// setKey sets parent.name in m to f(current value).
func setKey(m map[string]any, parent, name string, f func(any) any) {
	obj := m
	if parent != "" {
		p, ok := m[parent].(map[string]any)
		if !ok {
			p = map[string]any{}
			m[parent] = p
		}
		obj = p
	}
	obj[name] = f(obj[name])
}

// getKey is parent.name in a decoded file, or nil.
func getKey(v any, parent, name string) any {
	m, _ := v.(map[string]any)
	if parent != "" {
		m, _ = m[parent].(map[string]any)
	}
	if m == nil {
		return nil
	}
	return m[name]
}

// undoChange puts the key back as it was before the fix the record describes,
// only if the key still holds exactly what the fix left.
func undoChange(src []byte, r Record) ([]byte, error) {
	if c, ok := tomlChange(r.Recipe); ok {
		return undoTOML(src, r, c)
	}
	d, err := parse(src)
	if err != nil {
		return nil, err
	}
	parent, name := split(r.Key)
	cur, err := decodeAll(src)
	if err != nil {
		return nil, ErrFormat
	}
	if keyHash(getKey(cur, parent, name)) != r.KeyHashAfter {
		return nil, ErrUndoChanged
	}
	obj, pi, ok, err := d.parentOf(parent)
	if err != nil || !ok {
		return nil, ErrUndoChanged
	}
	m, mi, has, err := find(obj, name)
	if err != nil || !has {
		return nil, ErrUndoChanged
	}
	out := src
	switch {
	case !r.Before.Existed && (r.ParentCreated && len(obj.members) == 1):
		// The fix created the parent object with only this key: remove it.
		out = d.removeMember(d.root, pi)
	case !r.Before.Existed:
		out = d.removeMember(obj, mi)
	case r.Added != nil:
		// Remove the entries the fix added, last first.
		for i := len(r.Added) - 1; i >= 0; i-- {
			dd, err := parse(out)
			if err != nil {
				return nil, err
			}
			o, _, _, _ := dd.parentOf(parent)
			mm, _, _, _ := find(o, name)
			at := -1
			for j := len(mm.val.elems) - 1; j >= 0; j-- {
				var s string
				el := mm.val.elems[j]
				if el.kind == '"' && json.Unmarshal(dd.src[el.start:el.end], &s) == nil && s == r.Added[i] {
					at = j
					break
				}
			}
			if at < 0 {
				return nil, ErrUndoChanged
			}
			out = dd.removeElem(mm.val, at)
		}
	default:
		if _, ok := r.Before.Value.(bool); !ok {
			if s, ok := r.Before.Value.(string); !ok || !scalarWord.MatchString(s) {
				return nil, ErrFormat
			}
		}
		out = splice(d.src, m.val.start, m.val.end, d.render(r.Before.Value, "", d.layoutOf(obj)))
	}
	if err := sameExcept(src, out, func(mm map[string]any) error {
		switch {
		case !r.Before.Existed && r.ParentCreated && len(obj.members) == 1:
			delete(mm, parent)
		case !r.Before.Existed:
			o := mm
			if parent != "" {
				o, _ = mm[parent].(map[string]any)
			}
			delete(o, name)
		case r.Added != nil:
			setKey(mm, parent, name, func(c any) any {
				list, _ := c.([]any)
				out := slices.Clone(list)
				for i := len(r.Added) - 1; i >= 0; i-- {
					for j := len(out) - 1; j >= 0; j-- {
						if out[j] == r.Added[i] {
							out = slices.Delete(out, j, j+1)
							break
						}
					}
				}
				return out
			})
		default:
			setKey(mm, parent, name, func(any) any { return r.Before.Value })
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("undo: %w", err)
	}
	return out, nil
}

// applyTOML makes a recipe's change in a TOML file: the key goes from the
// one value the recipe replaces to the recipe's value. A key that already
// holds the recipe's value needs nothing. A file that is gone, or whose key
// holds anything else (it changed after the review), is left as it is: the
// fix would no longer be the change the person read.
func applyTOML(src []byte, c Change) (edited, error) {
	to, _ := c.Value.(string)
	if src == nil || to == "" {
		return edited{}, ErrChanged
	}
	out, cur, ok, err := tomlReplace(src, c.Key, c.From, to)
	if err != nil {
		return edited{}, err
	}
	if !ok {
		if cur == to {
			return edited{}, errNothing
		}
		return edited{}, ErrChanged
	}
	return edited{out: out, before: Before{Existed: true, Value: c.From}, keyHashAfter: keyHash(to)}, nil
}

// undoTOML puts a TOML key back to the value the recipe replaced, only while
// it holds the value the fix set. The log's previous value is used only if it
// is the one value the recipe replaces.
func undoTOML(src []byte, r Record, c Change) ([]byte, error) {
	to, _ := c.Value.(string)
	if r.Key != c.Key || keyHash(to) != r.KeyHashAfter {
		return nil, ErrUndoChanged
	}
	if prev, _ := r.Before.Value.(string); !r.Before.Existed || prev != c.From {
		return nil, ErrFormat
	}
	out, _, ok, err := tomlReplace(src, c.Key, to, c.From)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrUndoChanged
	}
	return out, nil
}
