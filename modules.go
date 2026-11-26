// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/__init__.py, Cheetah/Version.py, Cheetah/compat.py and the other modules) to Go,
// 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// registerModules makes Cheetah's modules importable by Python code: the
// generated modules import them, and so may templates and the modules
// AddModule registers.
func registerModules() {
	reg := func(name string, fill func(m py.Value)) {
		py.RegisterModuleInit(name, func(m py.Value) error { return guard(func() { fill(m) }) })
	}
	reg("Cheetah", func(m py.Value) {
		setAttr(m, "__path__", py.List())
		setAttr(m, "Version", py.String(cheetahVersion))
		setAttr(m, "VersionTuple", cheetahVersionTuple())
	})
	reg("Cheetah.Version", func(m py.Value) {
		setAttr(m, "Version", py.String(cheetahVersion))
		setAttr(m, "VersionTuple", cheetahVersionTuple())
		setAttr(m, "MinCompatibleVersion", py.String(cheetahMinCompatibleVersion))
		setAttr(m, "MinCompatibleVersionTuple", cheetahMinCompatibleVersionTuple())
		setAttr(m, "convertVersionStringToTuple", pyDef("Cheetah.Version", "convertVersionStringToTuple",
			fn{name: "convertVersionStringToTuple", params: []string{"s"}}, func(a []py.Value) py.Value {
				return convertVersionStringToTuple(strArg("convertVersionStringToTuple", 1, a[0]))
			}))
	})
	reg("Cheetah.compat", func(m py.Value) {
		setAttr(m, "PY2", py.Bool(false))
		setAttr(m, "string_type", py.Builtin("str"))
		setAttr(m, "unicode", py.Builtin("str"))
		setAttr(m, "ModuleNotFoundError", py.Builtin("ModuleNotFoundError"))
		setAttr(m, "RecursionError", py.Builtin("RecursionError"))
		setAttr(m, "new_module", attr(must(py.ImportModule("types", "")), "ModuleType"))
	})
	reg("Cheetah.Unspecified", func(m py.Value) { setAttr(m, "Unspecified", theClasses.unspecified) })
	reg("Cheetah.SourceReader", func(m py.Value) {
		setAttr(m, "SourceReader", theClasses.sourceReader)
		setAttr(m, "Error", theClasses.sourceReaderError)
	})
	reg("Cheetah.Parser", func(m py.Value) {
		c := theClasses
		for name, v := range map[string]py.Value{"ParseError": c.parseError, "ForbiddenSyntax": c.forbiddenSyntax,
			"ForbiddenExpression": c.forbiddenExpression, "ForbiddenDirective": c.forbiddenDirective,
			"SourceReader": c.sourceReader, "Unspecified": c.unspecified} {
			setAttr(m, name, v)
		}
		for name, v := range map[string]int64{"NO_CACHE": noCache, "STATIC_CACHE": staticCache,
			"REFRESH_CACHE": refreshCache, "SET_LOCAL": setLocal, "SET_GLOBAL": setGlobal, "SET_MODULE": setModule} {
			setAttr(m, name, py.Int(v))
		}
	})
	reg(compilerModule, fillCompilerModule)
	reg("Cheetah.NameMapper", makeNameMapperModule)
	reg(filtersModule, fillFiltersModule)
	reg(errorCatchersModule, fillErrorCatchersModule)
	reg(transactionModule, fillTransactionModule)
	reg(cacheStoreModule, fillCacheStoreModule)
	reg(cacheRegionModule, fillCacheRegionModule)
	reg(servletModule, fillServletModule)
	reg("Cheetah.Utils", func(m py.Value) { setAttr(m, "__path__", py.List()) })
	reg(indenterModule, fillIndenterModule)
	reg("Cheetah.Utils.WebInputMixin", func(m py.Value) {
		setAttr(m, "NonNumericInputError", theClasses.nonNumericInputError)
	})
	reg("Cheetah.Utils.Misc", func(m py.Value) {
		setAttr(m, "useOrRaise", pyDef("Cheetah.Utils.Misc", "useOrRaise",
			fn{name: "useOrRaise", params: []string{"thing", "errmsg"}, defaults: []py.Value{py.String("")}},
			func(a []py.Value) py.Value { return useOrRaise(a[0], str(a[1])) }))
	})
	reg("Cheetah.convertTmplPathToModuleName", func(m py.Value) {
		setAttr(m, "convertTmplPathToModuleName", pyDef("Cheetah.convertTmplPathToModuleName",
			"convertTmplPathToModuleName", fn{name: "convertTmplPathToModuleName", params: []string{"tmplPath"}},
			func(a []py.Value) py.Value {
				return py.String(convertTmplPathToModuleName(strArg("convertTmplPathToModuleName", 1, a[0])))
			}))
	})
	reg(templateModule, fillTemplateModule)
}

func fillTemplateModule(m py.Value) {
	c := theClasses
	for name, v := range map[string]py.Value{
		"Template": c.template, "T": c.template, "Error": c.templateError, "PreprocessError": c.preprocessError,
		"CompileCacheItem": c.compileCacheItem, "TemplatePreprocessor": c.templatePreprocessor, "Lock": c.lock,
		"Servlet": c.servlet, "Unspecified": c.unspecified, "NotFound": c.notFound, "ParseError": c.parseError,
		"SourceReader": c.sourceReader, "Compiler": c.moduleCompiler, "CacheRegion": c.cacheRegion,
		"MemoryCacheStore": c.memoryCacheStore, "Indenter": c.indenter, "NonNumericInputError": c.nonNumericInputError,
		"NoneType": py.TypeOf(py.None()), "PY2": py.Bool(false), "string_type": py.Builtin("str"),
		"unicode": py.Builtin("str"), "MinCompatibleVersion": py.String(cheetahMinCompatibleVersion),
		"MinCompatibleVersionTuple": cheetahMinCompatibleVersionTuple(),
		"__checkFileMtime":          py.Bool(true), "_formUsedByWebInput": py.None(),
	} {
		setAttr(m, name, v)
	}
	for _, name := range []string{"Filters", "ErrorCatchers"} {
		setAttr(m, name, must(py.ImportModule("Cheetah."+name, "")))
	}
	setAttr(m, "valueFromSearchList", makeNameMapperFuncs()["valueFromSearchList"])
	setAttr(m, "hashDict", pyDef(templateModule, "hashDict", fn{name: "hashDict", params: []string{"d"}},
		func(a []py.Value) py.Value { return hashDict(a[0]) }))
	setAttr(m, "hashList", pyDef(templateModule, "hashList", fn{name: "hashList", params: []string{"v_list"}},
		func(a []py.Value) py.Value { return hashList(a[0]) }))
	setAttr(m, "checkFileMtime", pyDef(templateModule, "checkFileMtime",
		fn{name: "checkFileMtime", params: []string{"value"}}, func(a []py.Value) py.Value {
			check(py.SetItem(py.ModuleDict(must(py.ImportModule(templateModule, ""))), py.String("__checkFileMtime"), a[0]))
			return nil
		}))
	setAttr(m, "genParserErrorFromPythonException", pyDef(templateModule, "genParserErrorFromPythonException",
		fn{name: "genParserErrorFromPythonException", params: []string{"source", "file", "generatedPyCode", "exception"}},
		func(a []py.Value) py.Value {
			return genParserErrorFromPythonException(a[0], a[1], str(a[2]), a[3])
		}))
}

// templateModuleGlobals is the namespace of Cheetah.Template, which holds
// the __checkFileMtime switch.
func templateModuleGlobals() py.Value {
	return py.ModuleDict(must(py.ImportModule(templateModule, "")))
}
