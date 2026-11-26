// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Utils/Indenter.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"strconv"
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyre"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyuni"
)

var (
	indentDirRE   = pyre.MustCompile(`[ \t]*#indent[ \t]*(?P<args>.*)`, 0)
	directiveRE   = pyre.MustCompile(`[ \t]*#`, 0)
	whitespacesRE = pyre.MustCompile(`(?P<ws>[ \t]*)`, 0)
)

// indentize is Utils.Indenter.indentize, the preprocessor the compiler runs
// on a source containing "#indent": #indent lines become calls of the
// template's Indenter and every other line not starting with a directive is
// prefixed with its indentation.
func indentize(source string) string {
	var result []string
	// level is a local of the original's loop: a "chars" line uses the
	// level an earlier "=N" line set.
	level, haveLevel := 0, false
	for _, line := range pyuni.SplitLines(source, false) {
		rl := []rune(line)
		if m := indentDirRE.Match(rl, 0); m != nil {
			args, _ := m.GroupByName("args")
			args = pyuni.Strip(args)
			switch {
			case args == "on":
				line = "#silent $self._CHEETAH__indenter.on()"
			case args == "off":
				line = "#silent $self._CHEETAH__indenter.off()"
			case args == "++":
				line = "#silent $self._CHEETAH__indenter.inc()"
			case args == "--":
				line = "#silent $self._CHEETAH__indenter.dec()"
			case strings.HasPrefix(args, "="):
				level, haveLevel = intArg(call(py.Builtin("int"), py.String(string([]rune(args)[1:])))), true
				line = "#silent $self._CHEETAH__indenter.setLevel(" + strconv.Itoa(level) + ")"
			case strings.HasPrefix(args, "chars"):
				parts := strings.Split(args, "=")
				if len(parts) < 2 {
					raise(pyErr("IndexError", "list index out of range"))
				}
				evalExpr(parts[1])
				if !haveLevel {
					raise(pyErr("UnboundLocalError",
						"cannot access local variable 'level' where it is not associated with a value"))
				}
				line = "#silent $self._CHEETAH__indenter.setChars(" + strconv.Itoa(level) + ")"
			case strings.HasPrefix(args, "push"):
				line = "#silent $self._CHEETAH__indenter.push()"
			case strings.HasPrefix(args, "pop"):
				line = "#silent $self._CHEETAH__indenter.pop()"
			}
		} else if directiveRE.Match(rl, 0) == nil {
			m := whitespacesRE.Match(rl, 0)
			ws, _ := m.GroupByName("ws")
			size := pyuni.Len(expandTabs4(ws))
			line = "${self._CHEETAH__indenter.indent(" + strconv.Itoa(size) + ")}" + pyuni.LStrip(line)
		}
		result = append(result, line)
	}
	return strings.Join(result, "\n")
}

// expandTabs4 is s.expandtabs(4) for a run of spaces and tabs.
func expandTabs4(s string) string {
	var b strings.Builder
	col := 0
	for _, c := range s {
		if c == '\t' {
			n := 4 - col%4
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(c)
		col++
	}
	return b.String()
}

const indenterModule = "Cheetah.Utils.Indenter"

// makeIndenterClass is Utils.Indenter.Indenter, which keeps the
// indentation level the #indent preprocessor's calls manage. Its state is
// class attributes until an instance sets its own, as in the original
// (LevelStack is one list shared by every instance).
func makeIndenterClass() py.Value {
	c := newClassNS(indenterModule, "Indenter")
	c.set("__doc__", py.String("\n    A class that keeps track of the current indentation level.\n    .indent() returns the appropriate amount of indentation.\n    "))
	c.set("On", py.Int(1))
	c.set("Level", py.Int(0))
	c.set("Chars", py.String("    "))
	c.set("LevelStack", py.List())
	self := func(name string) fn { return fn{name: name, params: []string{"self"}} }
	add := func(v py.Value, n int64) py.Value { return must(py.BinaryOp("Add", v, py.Int(n))) }
	c.def(self("on"), func(a []py.Value) py.Value { setAttr(a[0], "On", py.Int(1)); return nil })
	c.def(self("off"), func(a []py.Value) py.Value { setAttr(a[0], "On", py.Int(0)); return nil })
	c.def(self("inc"), func(a []py.Value) py.Value {
		setAttr(a[0], "Level", must(py.InplaceOp("Add", attr(a[0], "Level"), py.Int(1))))
		return nil
	})
	c.def(self("dec"), func(a []py.Value) py.Value {
		if level := attr(a[0], "Level"); must(py.Compare(">", level, py.Int(0))) {
			setAttr(a[0], "Level", add(level, -1))
		}
		return nil
	})
	c.def(self("push"), func(a []py.Value) py.Value {
		callMethod(attr(a[0], "LevelStack"), "append", attr(a[0], "Level"))
		return nil
	})
	c.def(self("pop"), func(a []py.Value) py.Value {
		stack := attr(a[0], "LevelStack")
		if must(py.Len(stack)) > 0 {
			setAttr(a[0], "Level", callMethod(stack, "pop"))
		} else {
			setAttr(a[0], "Level", py.Int(0))
		}
		return nil
	})
	c.def(fn{name: "setLevel", params: []string{"self", "_level"}}, func(a []py.Value) py.Value {
		if must(py.Compare("<", a[1], py.Int(0))) {
			setAttr(a[0], "Level", py.Int(0))
		} else {
			setAttr(a[0], "Level", a[1])
		}
		return nil
	})
	c.def(fn{name: "setChar", params: []string{"self", "_chars"}}, func(a []py.Value) py.Value {
		setAttr(a[0], "Chars", a[1])
		return nil
	})
	c.def(fn{name: "indent", params: []string{"self", "_default"}, defaults: []py.Value{py.Int(0)}},
		func(a []py.Value) py.Value {
			if truth(attr(a[0], "On")) {
				return must(py.BinaryOp("Mult", attr(a[0], "Chars"), attr(a[0], "Level")))
			}
			return must(py.BinaryOp("Mult", py.String(" "), a[1]))
		})
	return c.build(py.Builtin("object"))
}

func fillIndenterModule(m py.Value) {
	setAttr(m, "Indenter", classes().indenter)
	setAttr(m, "indentize", pyDef(indenterModule, "indentize", fn{name: "indentize", params: []string{"source"}},
		func(a []py.Value) py.Value {
			s, ok := py.AsString(a[0])
			if !ok {
				raise(pyErr("AttributeError", "'"+py.TypeName(a[0])+"' object has no attribute 'splitlines'"))
			}
			return py.String(indentize(s))
		}))
}
