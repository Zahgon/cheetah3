// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Filters.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyuni"
)

// The output filters of Cheetah.Filters. Each filter method calls the
// filter of the next class of the instance's MRO as the original's
// super(Class, self).filter(val, **kw) does, so that subclasses defined in
// Python can sit in between.

const filtersModule = "Cheetah.Filters"

// filterSpec is `def filter(self, val, **kw)`.
var filterSpec = fn{name: "filter", params: []string{"self", "val"}, varKw: "kw"}

// kwItems turns a **kw dict into keyword arguments.
func kwItems(kw py.Value) []py.Keyword {
	keys, values := dictItems(kw)
	out := make([]py.Keyword, len(keys))
	for i, k := range keys {
		out[i] = py.Keyword{Name: str(k), Value: values[i]}
	}
	return out
}

// superFilter is super(cls, self).filter(val, **kw).
func superFilter(cls, self, val, kw py.Value) py.Value {
	return must(py.CallSuper(cls, self, "filter", []py.Value{val}, kwItems(kw)))
}

// kwGet is kw.get(name), ok false when kw lacks it.
func kwGet(kw py.Value, name string) (py.Value, bool) { return py.DictGet(kw, name) }

func makeFilterClasses(c *cheetahClasses) {
	base := newClassNS(filtersModule, "Filter")
	base.set("__doc__", py.String("A baseclass for the Cheetah Filters."))
	base.def(fn{name: "__init__", params: []string{"self", "template"}, defaults: []py.Value{py.None()}},
		func(a []py.Value) py.Value {
			setAttr(a[0], "template", a[1])
			return nil
		})
	base.def(fn{name: "filter", params: []string{"self", "val", "encoding", "str"},
		defaults: []py.Value{py.None(), py.Builtin("str")}, varKw: "kw"}, func(a []py.Value) py.Value {
		val := a[1]
		if py.IsNone(val) {
			return py.String("")
		}
		if isInstance(val, py.Builtin("str")) {
			return val
		}
		v, err := py.Call(py.Builtin("str"), []py.Value{val}, nil)
		if err != nil && py.ErrorIs(err, "UnicodeDecodeError") {
			return call(a[3], val)
		}
		return must(v, err)
	})
	c.filter = base.build(py.Builtin("object"))

	markdown := newClassNS(filtersModule, "Markdown")
	markdown.def(fn{name: "filter", params: []string{"self", "value"}, varKw: "kwargs"}, func(a []py.Value) py.Value {
		md := must(py.ImportModule("markdown", ""))
		encoded := superFilter(c.markdown, a[0], a[1], a[2])
		return call(attr(md, "markdown"), encoded)
	})
	c.markdown = markdown.build(c.filter)

	highlighter := newClassNS(filtersModule, "CodeHighlighter")
	highlighter.def(fn{name: "filter", params: []string{"self", "source"}, varKw: "kwargs"},
		func(a []py.Value) py.Value {
			// The original highlights with the pygments package and returns
			// the encoded value when it cannot import it (printing a notice
			// to standard output); no module of this runtime provides its
			// highlight function.
			encoded := superFilter(c.codeHighlighter, a[0], a[1], a[2])
			if _, err := py.ImportModule("pygments", ""); err != nil {
				if py.ErrorIs(err, "ImportError") {
					return encoded
				}
				raise(err)
			}
			raise(pyErr("ImportError", "cannot import name 'highlight' from 'pygments'"))
			return nil
		})
	c.codeHighlighter = highlighter.build(c.filter)

	maxLen := newClassNS(filtersModule, "MaxLen")
	maxLen.def(filterSpec, func(a []py.Value) py.Value {
		output := superFilter(c.maxLen, a[0], a[1], a[2])
		if maxlen, ok := kwGet(a[2], "maxlen"); ok {
			if must(py.Compare(">", py.Int(int64(must(py.Len(output)))), maxlen)) {
				slice := call(py.Builtin("slice"), py.None(), maxlen)
				return must(py.GetItem(output, slice))
			}
		}
		return output
	})
	c.maxLen = maxLen.build(c.filter)

	webSafe := newClassNS(filtersModule, "WebSafe")
	webSafe.set("__doc__", py.String("Escape HTML entities in $placeholders.\n    "))
	webSafe.def(filterSpec, func(a []py.Value) py.Value {
		s := superFilter(c.webSafe, a[0], a[1], a[2])
		for _, pair := range [][2]string{{"&", "&amp;"}, {"<", "&lt;"}, {">", "&gt;"}} {
			s = callMethod(s, "replace", py.String(pair[0]), py.String(pair[1]))
		}
		also, ok := kwGet(a[2], "also")
		if !ok {
			return s
		}
		entities := c.webSafeEntities
		check(py.ForEach(also, func(k py.Value) error {
			return guard(func() {
				var v py.Value
				if must(py.Contains(entities, k)) {
					v = must(py.GetItem(entities, k))
				} else {
					v = py.String("&#" + str(call(py.Builtin("ord"), k)) + ";")
				}
				s = callMethod(s, "replace", k, v)
			})
		}))
		return s
	})
	c.webSafe = webSafe.build(c.filter)

	strip := newClassNS(filtersModule, "Strip")
	strip.def(filterSpec, func(a []py.Value) py.Value {
		s := superFilter(c.strip, a[0], a[1], a[2])
		text, ok := py.AsString(s)
		if !ok {
			raise(pyErr("AttributeError", "'"+py.TypeName(s)+"' object has no attribute 'find'"))
		}
		lines := strings.Split(text, "\n")
		for i, l := range lines {
			lines[i] = pyuni.Strip(l)
		}
		return py.String(strings.Join(lines, "\n"))
	})
	c.strip = strip.build(c.filter)

	squeeze := newClassNS(filtersModule, "StripSqueeze")
	squeeze.def(filterSpec, func(a []py.Value) py.Value {
		s := superFilter(c.stripSqueeze, a[0], a[1], a[2])
		return callMethod(py.String(" "), "join", callMethod(s, "split"))
	})
	c.stripSqueeze = squeeze.build(c.filter)

	c.webSafeEntities = must(py.NewDict([]py.Value{py.String(" "), py.String(`"`)},
		[]py.Value{py.String("&nbsp;"), py.String("&quot;")}))
}

func fillFiltersModule(m py.Value) {
	c := classes()
	for name, v := range map[string]py.Value{
		"Filter": c.filter, "RawOrEncodedUnicode": c.filter, "EncodeUnicode": c.filter, "Markdown": c.markdown,
		"CodeHighlighter": c.codeHighlighter, "MaxLen": c.maxLen, "WebSafe": c.webSafe, "Strip": c.strip,
		"StripSqueeze": c.stripSqueeze, "webSafeEntities": c.webSafeEntities, "unicode": py.Builtin("str"),
	} {
		setAttr(m, name, v)
	}
}
