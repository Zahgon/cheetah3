// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Compiler.py, Cheetah/Template.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

const compilerModule = "Cheetah.Compiler"

// compilerOf is the module compiler a ModuleCompiler instance wraps.
func compilerOf(v py.Value) *moduleCompiler {
	mc, ok := py.Native(v).(*moduleCompiler)
	if !ok {
		raise(pyErr("TypeError", "descriptor requires a 'ModuleCompiler' object but received a '"+py.TypeName(v)+"'"))
	}
	return mc
}

// optString is a str argument that may be None ("" then).
func optString(name string, v py.Value) string {
	if py.IsNone(v) {
		return ""
	}
	s, ok := py.AsString(v)
	if !ok {
		raise(pyErr("TypeError", name+" must be a str or None, not "+py.TypeName(v)))
	}
	return s
}

// makeModuleCompilerClass is the Python face of the compiler, the
// Compiler.ModuleCompiler class Template.compile instantiates: its
// constructor and the methods Template.compile calls.
func makeModuleCompilerClass() py.Value {
	c := newClassNS(compilerModule, "ModuleCompiler")
	none := py.None()
	c.def(fn{name: "__init__", params: []string{"self", "source", "file", "moduleName", "mainClassName",
		"mainMethodName", "baseclassName", "extraImportStatements", "settings"},
		defaults: []py.Value{none, none, py.String("DynamicallyCompiledCheetahTemplate"), none, none, none, none, none}},
		func(a []py.Value) py.Value {
			cs := compileSource{moduleName: optString("moduleName", a[3]), mainClassName: optString("mainClassName", a[4]),
				mainMethodName: optString("mainMethodName", a[5]), baseclassName: optString("baseclassName", a[6])}
			if !py.IsNone(a[8]) {
				cs.settings = a[8]
			}
			source, file := a[1], a[2]
			if truth(source) && truth(file) {
				raise(pyErr("TypeError", "Cannot compile from a source string AND file."))
			}
			switch {
			case isStr(file):
				cs.file = str(file)
			case hasAttr(file, "read"):
				s := callMethod(file, "read")
				source = s
			case truth(file):
				raise(pyErr("TypeError", "'file' argument must be a filename string or file-like object"))
			}
			if cs.file == "" {
				if !isStr(source) {
					source = call(py.Builtin("str"), source)
				}
				s := str(source)
				cs.source = &s
			}
			check(py.SetNative(a[0], newModuleCompiler(cs)))
			return nil
		})
	self := func(name string) fn { return fn{name: name, params: []string{"self"}} }
	c.def(self("compile"), func(a []py.Value) py.Value {
		compilerOf(a[0]).compile()
		return nil
	})
	c.def(self("getModuleCode"), func(a []py.Value) py.Value { return py.String(compilerOf(a[0]).getModuleCode()) })
	c.def(self("__str__"), func(a []py.Value) py.Value { return py.String(compilerOf(a[0]).getModuleCode()) })
	c.def(self("getModuleEncoding"), func(a []py.Value) py.Value { return py.String(compilerOf(a[0]).moduleEncoding) })
	c.def(self("mainClassName"), func(a []py.Value) py.Value { return py.String(compilerOf(a[0]).mainClassName) })
	c.def(fn{name: "setShBang", params: []string{"self", "shBang"}}, func(a []py.Value) py.Value {
		compilerOf(a[0]).setShBang(str(a[1]))
		return nil
	})
	c.def(self("settings"), func(a []py.Value) py.Value { return compilerOf(a[0]).settings })
	return c.build(py.Builtin("object"))
}

func fillCompilerModule(m py.Value) {
	c := classes()
	setAttr(m, "ModuleCompiler", c.moduleCompiler)
	setAttr(m, "Compiler", c.moduleCompiler)
	setAttr(m, "Error", c.compilerError)
	setAttr(m, "DEFAULT_COMPILER_SETTINGS", defaultCompilerSettings())
}
