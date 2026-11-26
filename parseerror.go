// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Parser.py, Cheetah/SourceReader.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"fmt"
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// The Python face of the parser's source reader (what ParseError keeps as
// its stream and what the parser hooks receive as parser) and the
// ParseError class with its report.

func readerOf(v py.Value) *sourceReader {
	switch r := py.Native(v).(type) {
	case *sourceReader:
		return r
	case *parser:
		return r.sourceReader
	}
	raise(pyErr("TypeError", "descriptor requires a 'SourceReader' object but received a '"+py.TypeName(v)+"'"))
	return nil
}

// optPos is a reader method's optional pos argument: the current position
// when it is None.
func optPos(r *sourceReader, v py.Value) int {
	if py.IsNone(v) {
		return r.pos
	}
	return intArg(v)
}

func makeSourceReaderClass() py.Value {
	c := newClassNS("Cheetah.SourceReader", "SourceReader")
	self := fn{params: []string{"self"}}
	with := func(name string, d fn) fn { d.name = name; return d }
	c.def(with("src", self), func(a []py.Value) py.Value { return py.String(string(readerOf(a[0]).src)) })
	c.def(with("filename", self), func(a []py.Value) py.Value { return pyStrOrNone(readerOf(a[0]).filename) })
	c.def(with("__len__", self), func(a []py.Value) py.Value { return py.Int(int64(readerOf(a[0]).length())) })
	c.def(with("pos", self), func(a []py.Value) py.Value { return py.Int(int64(readerOf(a[0]).pos)) })
	c.def(fn{name: "setPos", params: []string{"self", "pos"}}, func(a []py.Value) py.Value {
		readerOf(a[0]).setPos(intArg(a[1]))
		return nil
	})
	c.def(with("breakPoint", self), func(a []py.Value) py.Value { return py.Int(int64(readerOf(a[0]).breakPoint)) })
	c.def(with("atEnd", self), func(a []py.Value) py.Value { return py.Bool(readerOf(a[0]).atEnd()) })
	c.def(with("splitlines", self), func(a []py.Value) py.Value {
		lines := readerOf(a[0]).splitlines()
		items := make([]py.Value, len(lines))
		for i, l := range lines {
			items[i] = py.String(l)
		}
		return py.List(items...)
	})
	optional := fn{params: []string{"self", "pos"}, defaults: []py.Value{py.None()}}
	c.def(with("lineNum", optional), func(a []py.Value) py.Value {
		r := readerOf(a[0])
		if n := r.lineNum(optPos(r, a[1])); n >= 0 {
			return py.Int(int64(n))
		}
		return py.None()
	})
	c.def(with("getRowCol", optional), func(a []py.Value) py.Value {
		r := readerOf(a[0])
		row, col := r.getRowCol(optPos(r, a[1]))
		return py.Tuple(py.Int(int64(row)), py.Int(int64(col)))
	})
	c.def(with("getRowColLine", optional), func(a []py.Value) py.Value {
		r := readerOf(a[0])
		row, col, line := r.rowColLine(optPos(r, a[1]))
		return py.Tuple(py.Int(int64(row)), py.Int(int64(col)), py.String(line))
	})
	return c.build(py.Builtin("object"))
}

// value is the parser as a Python object, for the hooks and ParseError.
func (p *parser) value() py.Value {
	if p.pyValue == nil {
		v := must(py.NewInstance(classes().sourceReader, nil))
		check(py.SetNative(v, p))
		p.pyValue = v
	}
	return p.pyValue
}

// readerValue wraps a source reader of its own, for the ParseError that a
// failing compilation of the generated module raises.
func readerValue(r *sourceReader) py.Value {
	v := must(py.NewInstance(classes().sourceReader, nil))
	check(py.SetNative(v, r))
	return v
}

func makeParseErrorClass() py.Value {
	c := newClassNS("Cheetah.Parser", "ParseError")
	c.def(fn{name: "__init__", params: []string{"self", "stream", "msg", "extMsg", "lineno", "col"},
		defaults: []py.Value{py.String("Invalid Syntax"), py.String(""), py.None(), py.None()}},
		func(a []py.Value) py.Value {
			self, stream := a[0], a[1]
			setAttr(self, "stream", stream)
			n := must(py.Len(stream))
			if intArg(callMethod(stream, "pos")) >= n {
				callMethod(stream, "setPos", py.Int(int64(n-1)))
			}
			setAttr(self, "msg", a[2])
			setAttr(self, "extMsg", a[3])
			setAttr(self, "lineno", a[4])
			setAttr(self, "col", a[5])
			return nil
		})
	c.def(fn{name: "__str__", params: []string{"self"}}, func(a []py.Value) py.Value {
		return py.String(parseErrorReport(a[0]))
	})
	c.def(fn{name: "report", params: []string{"self"}}, func(a []py.Value) py.Value {
		return py.String(parseErrorReport(a[0]))
	})
	return c.build(py.Builtin("ValueError"))
}

// parseErrorReport is ParseError.report(): the message, the position and
// the numbered lines around it with a caret under the column.
func parseErrorReport(e py.Value) string {
	stream := attr(e, "stream")
	f := ""
	if name := callMethod(stream, "filename"); truth(name) {
		f = " in file " + str(name)
	}
	lines := must(py.ToList(callMethod(stream, "splitlines")))
	var row, col int
	var line py.Value
	if lineno := attr(e, "lineno"); truth(lineno) {
		row = intArg(lineno)
		if c := attr(e, "col"); truth(c) {
			col = intArg(c)
		}
		line = must(py.GetItem(callMethod(stream, "splitlines"), py.Int(int64(row-1))))
	} else {
		rcl := must(py.Unpack(callMethod(stream, "getRowColLine"), 3))
		row, col, line = intArg(rcl[0]), intArg(rcl[1]), rcl[2]
	}
	type numbered struct {
		row  int
		line py.Value
	}
	var prev, next []numbered
	for i := 1; i < 4; i++ {
		if row-1-i <= 0 {
			break
		}
		prev = append(prev, numbered{row - i, lines[row-1-i]})
	}
	for i := 1; i < 4; i++ {
		if !(row-1+i < len(lines)) {
			break
		}
		next = append(next, numbered{row + i, lines[row-1+i]})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\n%s\n", str(attr(e, "msg")))
	fmt.Fprintf(&b, "Line %d, column %d%s\n\n", row, col, f)
	b.WriteString("Line|Cheetah Code\n")
	b.WriteString("----|-------------------------------------------------------------\n")
	for i := len(prev) - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "%-4d|%s\n", prev[i].row, str(prev[i].line))
	}
	fmt.Fprintf(&b, "%-4d|%s\n", row, str(line))
	b.WriteString(strings.Repeat(" ", 5) + strings.Repeat(" ", max(col-1, 0)) + "^\n")
	for _, n := range next {
		fmt.Fprintf(&b, "%-4d|%s\n", n.row, str(n.line))
	}
	if ext := attr(e, "extMsg"); truth(ext) {
		b.WriteString(str(ext) + "\n")
	}
	return b.String()
}
