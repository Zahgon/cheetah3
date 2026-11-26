// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/*.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"os"
	"sync"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// cheetahClasses holds the classes and objects of Cheetah's modules.
type cheetahClasses struct {
	unspecified                                                          py.Value
	sourceReader, sourceReaderError                                      py.Value
	parseError, forbiddenSyntax, forbiddenExpression, forbiddenDirective py.Value
	compilerError, moduleCompiler                                        py.Value
	configparser                                                         map[string]py.Value

	notFound, tooManyPeriods py.Value

	filter, markdown, codeHighlighter, maxLen, webSafe, strip, stripSqueeze, webSafeEntities py.Value

	errorCatchersError, errorCatcher, bigEcho, keyErrorCatcher, listErrors py.Value

	dummyResponseFailure, dummyResponse, dummyTransaction, transformerResponse, transformerTransaction py.Value

	cacheStoreError, abstractCacheStore, memoryCacheStore, cacheItem, cacheDataStoreWrapper, cacheRegion py.Value

	indenter, nonNumericInputError                                            py.Value
	servlet, template, templateError, preprocessError, compileCacheItem, lock py.Value
	templatePreprocessor                                                      py.Value
}

var (
	runtimeMu  sync.Mutex
	theClasses *cheetahClasses
)

// classes returns Cheetah's classes, starting the Python runtime and making
// them on first use. While they are being made it returns the ones made so
// far, which is all the classes made later need.
func classes() *cheetahClasses {
	if theClasses == nil {
		startRuntime()
	}
	return theClasses
}

// startRuntime starts the interpreter, with the working directory first on
// sys.path, and registers Cheetah's modules.
func startRuntime() {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()
	if theClasses != nil {
		return
	}
	cwd, err := os.Getwd()
	if err != nil {
		// "" is the sys.path entry CPython's command line puts first for
		// the working directory; it is resolved at each import, when the
		// directory may exist again.
		cwd = ""
	}
	py.Init(py.Config{Path: []string{cwd}})
	registerModules()
	c := &cheetahClasses{}
	theClasses = c
	if err := guard(func() { makeClasses(c) }); err != nil {
		panic("cheetah: cannot make its classes: " + err.Error())
	}
}

// exceptionClass is `class name(base): pass` in module mod.
func exceptionClass(mod, name string, base py.Value) py.Value {
	return newClassNS(mod, name).build(base)
}

func makeClasses(c *cheetahClasses) {
	exc := py.Builtin("Exception")
	obj := py.Builtin("object")

	u := newClassNS("Cheetah.Unspecified", "_Unspecified")
	for _, name := range []string{"__repr__", "__str__"} {
		u.def(fn{name: name, params: []string{"self"}}, func([]py.Value) py.Value { return py.String("Unspecified") })
	}
	c.unspecified = call(u.build(obj))

	c.sourceReader = makeSourceReaderClass()
	c.sourceReaderError = exceptionClass("Cheetah.SourceReader", "Error", exc)
	c.parseError = makeParseErrorClass()
	c.forbiddenSyntax = exceptionClass("Cheetah.Parser", "ForbiddenSyntax", c.parseError)
	c.forbiddenExpression = exceptionClass("Cheetah.Parser", "ForbiddenExpression", c.forbiddenSyntax)
	c.forbiddenDirective = exceptionClass("Cheetah.Parser", "ForbiddenDirective", c.forbiddenSyntax)
	c.compilerError = exceptionClass(compilerModule, "Error", exc)
	c.moduleCompiler = makeModuleCompilerClass()

	cp := map[string]py.Value{}
	cp["Error"] = exceptionClass("configparser", "Error", exc)
	for _, name := range []string{"ParsingError", "DuplicateSectionError", "DuplicateOptionError",
		"InterpolationError"} {
		cp[name] = exceptionClass("configparser", name, cp["Error"])
	}
	for _, name := range []string{"InterpolationSyntaxError", "InterpolationMissingOptionError",
		"InterpolationDepthError"} {
		cp[name] = exceptionClass("configparser", name, cp["InterpolationError"])
	}
	c.configparser = cp

	// _namemapper's PyErr_NewException("NameMapper.NotFound", ...): module
	// NameMapper, class NotFound.
	c.notFound = exceptionClass("NameMapper", "NotFound", py.Builtin("LookupError"))
	c.tooManyPeriods = exceptionClass("NameMapper", "TooManyPeriodsInName", exc)

	makeFilterClasses(c)
	makeErrorCatcherClasses(c)
	makeTransactionClasses(c)
	makeCacheClasses(c)
	c.indenter = makeIndenterClass()
	c.nonNumericInputError = exceptionClass("Cheetah.Utils.WebInputMixin", "NonNumericInputError",
		py.Builtin("ValueError"))

	c.templateError = exceptionClass(templateModule, "Error", exc)
	c.preprocessError = exceptionClass(templateModule, "PreprocessError", c.templateError)
	c.compileCacheItem = newClassNS(templateModule, "CompileCacheItem").build(obj)
	lock := newClassNS(templateModule, "Lock")
	for _, name := range []string{"acquire", "release"} {
		lock.def(fn{name: name, params: []string{"self"}}, func([]py.Value) py.Value { return nil })
	}
	c.lock = lock.build(obj)
	c.templatePreprocessor = makeTemplatePreprocessorClass()
	makeServletClass(c)
	makeTemplateClass(c)
}

func configparserClass(name string) py.Value { return classes().configparser[name] }

// reErrorClass is re.error.
func reErrorClass() py.Value { return attr(must(py.ImportModule("re", "")), "error") }
