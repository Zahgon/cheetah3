// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/ErrorCatchers.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"time"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

const errorCatchersModule = "Cheetah.ErrorCatchers"

// warnSpec is `def warn(self, exc_val, code, rawCode, lineCol)`.
var warnSpec = fn{name: "warn", params: []string{"self", "exc_val", "code", "rawCode", "lineCol"}}

func makeErrorCatcherClasses(c *cheetahClasses) {
	c.errorCatchersError = exceptionClass(errorCatchersModule, "Error", py.Builtin("Exception"))

	base := newClassNS(errorCatchersModule, "ErrorCatcher")
	base.set("_exceptionsToCatch", py.Tuple(c.notFound))
	// The base ErrorCatcher keeps no state (its __init__ is `pass`);
	// ListErrors adds its list of errors.
	base.def(fn{name: "__init__", params: []string{"self", "templateObj"}}, func([]py.Value) py.Value { return nil })
	base.def(fn{name: "exceptions", params: []string{"self"}}, func(a []py.Value) py.Value {
		return attr(a[0], "_exceptionsToCatch")
	})
	base.def(warnSpec, func(a []py.Value) py.Value { return a[3] })
	c.errorCatcher = base.build(py.Builtin("object"))

	big := newClassNS(errorCatchersModule, "BigEcho")
	big.def(warnSpec, func(a []py.Value) py.Value {
		bar := py.String("===============")
		v := must(py.BinaryOp("Add", must(py.BinaryOp("Add", bar, py.String("&lt;"))), a[3]))
		v = must(py.BinaryOp("Add", v, py.String(" could not be found&gt;")))
		return must(py.BinaryOp("Add", v, bar))
	})
	c.bigEcho = big.build(c.errorCatcher)

	key := newClassNS(errorCatchersModule, "KeyError")
	key.def(warnSpec, func(a []py.Value) py.Value {
		// The original's `raise KeyError(...)` finds this class, not the
		// builtin, under its module-global name KeyError.
		mod := must(py.ImportModule(errorCatchersModule, ""))
		msg := must(py.BinaryOp("Mod", py.String("no '%s' in this Template Object's Search List"), a[3]))
		raise(py.RaiseValue(call(attr(mod, "KeyError"), msg)))
		return nil
	})
	c.keyErrorCatcher = key.build(c.errorCatcher)

	list := newClassNS(errorCatchersModule, "ListErrors")
	list.set("__doc__", py.String("Accumulate a list of errors."))
	list.set("_timeFormat", py.String("%c"))
	list.def(fn{name: "__init__", params: []string{"self", "templateObj"}}, func(a []py.Value) py.Value {
		callKw(attr(c.errorCatcher, "__init__"), []py.Value{a[0], a[1]})
		setAttr(a[0], "_errors", py.List())
		return nil
	})
	list.def(warnSpec, func(a []py.Value) py.Value {
		d := py.StrDict([]string{"exc_val", "code", "rawCode", "lineCol"}, a[1:5])
		check(py.SetItem(d, py.String("time"), py.String(strftimeC(time.Now()))))
		callMethod(attr(a[0], "_errors"), "append", d)
		return a[3]
	})
	list.def(fn{name: "listErrors", params: []string{"self"}}, func(a []py.Value) py.Value {
		return attr(a[0], "_errors")
	})
	c.listErrors = list.build(c.errorCatcher)
}

// strftimeC is time.strftime('%c', time.localtime()) in the C locale.
func strftimeC(t time.Time) string { return t.Local().Format("Mon Jan _2 15:04:05 2006") }

func fillErrorCatchersModule(m py.Value) {
	c := classes()
	for name, v := range map[string]py.Value{
		"Error": c.errorCatchersError, "ErrorCatcher": c.errorCatcher, "Echo": c.errorCatcher,
		"BigEcho": c.bigEcho, "KeyError": c.keyErrorCatcher, "ListErrors": c.listErrors,
		"NotFound": c.notFound, "time": must(py.ImportModule("time", "")),
	} {
		setAttr(m, name, v)
	}
}
