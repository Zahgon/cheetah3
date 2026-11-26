// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Template.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// The Template class: what generated template classes derive from, with
// the compile classmethod and the methods compiled templates call at run
// time.

func makeTemplateClass(c *cheetahClasses) {
	t := newClassNS(templateModule, "Template")
	u := c.unspecified
	none := py.None()
	t.set("_CHEETAH_requiredCheetahMethods", py.StrTuple(requiredCheetahMethods...))
	t.set("_CHEETAH_requiredCheetahClassMethods", py.StrTuple("subclass"))
	t.set("_CHEETAH_requiredCheetahClassAttributes", py.StrTuple("cacheRegionClass", "cacheStore", "cacheStoreIdPrefix",
		"cacheStoreClass"))
	for name, v := range map[string]py.Value{
		"_CHEETAH_cacheModuleFilesForTracebacks":     py.Bool(false),
		"_CHEETAH_cacheDirForModuleFiles":            none,
		"_CHEETAH_compileCache":                      py.EmptyDict(),
		"_CHEETAH_compileLock":                       call(c.lock),
		"_CHEETAH_defaultMainMethodName":             none,
		"_CHEETAH_compilerSettings":                  none,
		"_CHEETAH_compilerClass":                     c.moduleCompiler,
		"_CHEETAH_compilerInstance":                  none,
		"_CHEETAH_cacheCompilationResults":           py.Bool(true),
		"_CHEETAH_useCompilationCache":               py.Bool(true),
		"_CHEETAH_keepRefToGeneratedCode":            py.Bool(true),
		"_CHEETAH_defaultBaseclassForTemplates":      none,
		"_CHEETAH_defaultClassNameForTemplates":      none,
		"_CHEETAH_defaultMainMethodNameForTemplates": none,
		"_CHEETAH_defaultModuleNameForTemplates":     py.String("DynamicallyCompiledCheetahTemplate"),
		"_CHEETAH_defaultModuleGlobalsForTemplates":  none,
		"_CHEETAH_preprocessors":                     none,
		"_CHEETAH_defaultPreprocessorClass":          c.templatePreprocessor,
		"_CHEETAH_generatedModuleCode":               none,
		"NonNumericInputError":                       c.nonNumericInputError,
		"_CHEETAH_cacheRegionClass":                  c.cacheRegion,
		"_CHEETAH_cacheStoreClass":                   c.memoryCacheStore,
		"_CHEETAH_cacheStore":                        none,
		"_CHEETAH_cacheStoreIdPrefix":                none,
	} {
		t.set(name, v)
	}

	sourceFile := fn{params: []string{"klass", "source", "file"}, defaults: []py.Value{none, none}}
	sourceFile.name = "_getCompilerClass"
	t.classmethod(sourceFile, func(a []py.Value) py.Value { return attr(a[0], "_CHEETAH_compilerClass") })
	sourceFile.name = "_getCompilerSettings"
	t.classmethod(sourceFile, func(a []py.Value) py.Value { return attr(a[0], "_CHEETAH_compilerSettings") })
	t.classmethod(fn{name: "compile", params: compileParams, defaults: compileDefaults(u)}, func(a []py.Value) py.Value {
		args := templateArgs{}
		for i, name := range compileParams {
			args[name] = a[i]
		}
		return templateCompile(args)
	})
	t.classmethod(fn{name: "subclass", params: []string{"klass"}, varArgs: "args", varKw: "kws"},
		func(a []py.Value) py.Value {
			kws := a[2]
			check(py.SetItem(kws, py.String("baseclass"), a[0]))
			api := c.template
			if isInstance(a[0], c.template) {
				api = a[0]
			}
			return must(py.Call(attr(api, "compile"), must(py.ToList(a[1])), kwItems(kws)))
		})
	t.classmethod(fn{name: "_preprocessSource", params: []string{"klass", "source", "file", "preprocessors"}},
		func(a []py.Value) py.Value {
			pre := a[3]
			if !isInstance(pre, py.Tuple(py.Builtin("list"), py.Builtin("tuple"))) {
				pre = py.List(pre)
			}
			source, file := a[1], a[2]
			check(py.ForEach(pre, func(p py.Value) error {
				return guard(func() {
					p = callMethod(a[0], "_normalizePreprocessorArg", p)
					sf := must(py.Unpack(callMethod(p, "preprocess", source, file), 2))
					source, file = sf[0], sf[1]
				})
			}))
			return py.Tuple(source, file)
		})
	t.classmethod(fn{name: "_normalizePreprocessorArg", params: []string{"klass", "arg"}}, normalizePreprocessorArg)
	t.classmethod(fn{name: "_normalizePreprocessorSettings", params: []string{"klass", "settings"}},
		normalizePreprocessorSettings)
	t.classmethod(fn{name: "_updateSettingsWithPreprocessTokens",
		params: []string{"klass", "compilerSettings", "placeholderToken", "directiveToken"}},
		func(a []py.Value) py.Value {
			updateSettingsWithPreprocessTokens(a[1], a[2], a[3])
			return nil
		})
	t.classmethod(fn{name: "_addCheetahPlumbingCodeToClass", params: []string{"klass", "concreteTemplateClass"}},
		func(a []py.Value) py.Value {
			addCheetahPlumbingCodeToClass(a[0], a[1])
			return nil
		})

	t.def(fn{name: "__init__", params: []string{"self", "source", "namespaces", "searchList", "file", "filter",
		"filtersLib", "errorCatcher", "compilerSettings", "_globalSetVars", "_preBuiltSearchList"},
		defaults: []py.Value{none, none, none, none, py.String("RawOrEncodedUnicode"), filtersModuleValue(),
			none, u, none, none}}, templateInit)
	self := func(name string) fn { return fn{name: name, params: []string{"self"}} }
	t.def(self("generatedModuleCode"), func(a []py.Value) py.Value {
		return attr(a[0], "_CHEETAH_generatedModuleCode")
	})
	t.def(self("generatedClassCode"), func(a []py.Value) py.Value {
		code := attr(a[0], "_CHEETAH_generatedModuleCode")
		start := callMethod(code, "find", py.String("\nclass "))
		end := callMethod(code, "find", py.String("\n## END CLASS DEFINITION"))
		return must(py.GetItem(code, call(py.Builtin("slice"), start, end)))
	})
	t.def(self("searchList"), func(a []py.Value) py.Value { return attr(a[0], "_CHEETAH__searchList") })
	t.def(self("errorCatcher"), func(a []py.Value) py.Value { return attr(a[0], "_CHEETAH__errorCatcher") })
	t.def(self("_getCacheStore"), func(a []py.Value) py.Value {
		s := a[0]
		if !truth(attr(s, "_CHEETAH__cacheStore")) {
			if store := attr(s, "_CHEETAH_cacheStore"); !py.IsNone(store) {
				setAttr(s, "_CHEETAH__cacheStore", store)
			} else {
				setAttr(s, "_CHEETAH__cacheStore", call(attr(s, "_CHEETAH_cacheStoreClass")))
			}
		}
		return attr(s, "_CHEETAH__cacheStore")
	})
	t.def(self("_getCacheStoreIdPrefix"), func(a []py.Value) py.Value {
		if p := attr(a[0], "_CHEETAH_cacheStoreIdPrefix"); !py.IsNone(p) {
			return p
		}
		return call(py.Builtin("str"), call(py.Builtin("id"), a[0]))
	})
	t.def(fn{name: "_createCacheRegion", params: []string{"self", "regionID"}}, func(a []py.Value) py.Value {
		s := a[0]
		return callKw(attr(s, "_CHEETAH_cacheRegionClass"), nil, py.Keyword{Name: "regionID", Value: a[1]},
			py.Keyword{Name: "templateCacheIdPrefix", Value: callMethod(s, "_getCacheStoreIdPrefix")},
			py.Keyword{Name: "cacheStore", Value: callMethod(s, "_getCacheStore")})
	})
	t.def(fn{name: "getCacheRegion", params: []string{"self", "regionID", "cacheInfo", "create"},
		defaults: []py.Value{none, py.Bool(true)}}, func(a []py.Value) py.Value {
		regions := attr(a[0], "_CHEETAH__cacheRegions")
		region := callMethod(regions, "get", a[1])
		if !truth(region) && truth(a[3]) {
			region = callMethod(a[0], "_createCacheRegion", a[1])
			check(py.SetItem(regions, a[1], region))
		}
		return region
	})
	t.def(self("getCacheRegions"), func(a []py.Value) py.Value {
		return callMethod(attr(a[0], "_CHEETAH__cacheRegions"), "copy")
	})
	t.def(fn{name: "refreshCache", params: []string{"self", "cacheRegionId", "cacheItemId"},
		defaults: []py.Value{none, none}}, func(a []py.Value) py.Value {
		if !truth(a[1]) {
			check(py.ForEach(callMethod(callMethod(a[0], "getCacheRegions"), "values"), func(r py.Value) error {
				_, err := py.CallMethod(r, "clear")
				return err
			}))
			return nil
		}
		region := callMethod(attr(a[0], "_CHEETAH__cacheRegions"), "get", a[1])
		if !truth(region) {
			return nil
		}
		if !truth(a[2]) {
			callMethod(region, "clear")
			return nil
		}
		if item := callMethod(region, "getCacheItem", a[2]); truth(item) {
			callMethod(item, "clear")
		}
		return nil
	})
	t.def(self("shutdown"), func(a []py.Value) py.Value {
		servletShutdown := attr(c.servlet, "shutdown")
		if _, err := py.Call(servletShutdown, []py.Value{a[0]}, nil); err != nil {
			if !py.IsException(err) {
				raise(err)
			}
			// An Exception from Servlet.shutdown does not stop the
			// shutdown (Template.shutdown's `except Exception`): it is
			// reported on standard error as an exception nobody can catch,
			// and the reference cycles below are broken all the same. A
			// BaseException that is not an Exception has propagated above.
			py.WriteUnraisable(servletShutdown, err)
		}
		setAttr(a[0], "_CHEETAH__searchList", none)
		setAttr(a[0], "__dict__", py.EmptyDict())
		return nil
	})
	varSpec := fn{params: []string{"self", "varName", "default", "autoCall"}, defaults: []py.Value{u, py.Bool(true)}}
	varSpec.name = "getVar"
	t.def(varSpec, func(a []py.Value) py.Value {
		name := strings.ReplaceAll(strArg("replace", 1, a[1]), "$", "")
		var v py.Value
		err := guard(func() { v = valueFromSearchList(callMethod(a[0], "searchList"), name, truth(a[3])) })
		if err != nil {
			if isInstance(py.ExceptionValue(err), c.notFound) && !py.Is(a[2], u) {
				return a[2]
			}
			raise(err)
		}
		return v
	})
	varExists := pyDef(templateModule, "Template.varExists",
		fn{name: "varExists", params: []string{"self", "varName", "autoCall"}, defaults: []py.Value{py.Bool(true)}},
		func(a []py.Value) py.Value {
			name := strings.ReplaceAll(strArg("replace", 1, a[1]), "$", "")
			err := guard(func() { valueFromSearchList(callMethod(a[0], "searchList"), name, truth(a[2])) })
			if err != nil {
				if isInstance(py.ExceptionValue(err), c.notFound) {
					return py.Bool(false)
				}
				raise(err)
			}
			return py.Bool(true)
		})
	t.set("varExists", varExists)
	t.set("hasVar", varExists)
	t.def(fn{name: "i18n", params: []string{"self", "message", "plural", "n", "id", "domain", "source", "target",
		"comment"}, defaults: []py.Value{none, none, none, none, none, none, none}},
		func(a []py.Value) py.Value { return a[1] })
	t.def(fn{name: "getFileContents", params: []string{"self", "path"}}, func(a []py.Value) py.Value {
		return py.String(must(py.ReadTextFile(str(call(py.Builtin("str"), a[1])), "")))
	})
	t.def(self("runAsMainProgram"), func(a []py.Value) py.Value {
		iface := attr(must(py.ImportModule("Cheetah.TemplateCmdLineIface", "")), "CmdLineIface")
		callMethod(callKw(iface, nil, py.Keyword{Name: "templateObj", Value: a[0]}), "run")
		return nil
	})
	t.def(fn{name: "_initCheetahInstance", params: []string{"self", "searchList", "namespaces", "filter",
		"filtersLib", "errorCatcher", "_globalSetVars", "compilerSettings", "_preBuiltSearchList"},
		defaults: []py.Value{none, none, py.String("RawOrEncodedUnicode"), filtersModuleValue(), none, none, none,
			none}}, initCheetahInstance)
	t.def(fn{name: "_compile", params: []string{"self", "source", "file", "compilerSettings", "moduleName",
		"mainMethodName"}, defaults: []py.Value{none, none, u, none, none}}, templateCompileInstance)
	t.def(fn{name: "_handleCheetahInclude", params: []string{"self", "srcArg", "trans", "includeFrom", "raw"},
		defaults: []py.Value{none, py.String("file"), py.Bool(false)}}, handleCheetahInclude)
	t.def(fn{name: "_getTemplateAPIClassForIncludeDirectiveCompilation", params: []string{"self", "source", "file"}},
		func(a []py.Value) py.Value {
			cls := py.TypeOf(a[0])
			if must(py.IsSubclass(cls, c.template)) {
				return cls
			}
			return c.template
		})
	t.def(fn{name: "webInput", params: []string{"self", "names", "namesMulti", "default", "src", "defaultInt",
		"defaultFloat", "badInt", "badFloat", "debug"}, defaults: []py.Value{py.Tuple(), py.String(""), py.String("f"),
		py.Int(0), py.Float(0), py.Int(0), py.Float(0), py.Bool(false)}}, webInput)
	c.template = t.build(c.servlet)
	setAttr(c.template, "Reserved_SearchList", templateReservedNames(c.template))
}

func filtersModuleValue() py.Value { return must(py.ImportModule(filtersModule, "")) }

// templateReservedNames is set(dir(Template)).
func templateReservedNames(cls py.Value) py.Value {
	names := must(py.Dir(cls))
	items := make([]py.Value, len(names))
	for i, n := range names {
		items[i] = py.String(n)
	}
	return must(py.Set(items...))
}

// templateInit is Template.__init__.
func templateInit(a []py.Value) py.Value {
	c := classes()
	self, source, namespaces, searchList, file := a[0], a[1], a[2], a[3], a[4]
	filter, filtersLib, errorCatcher, settings := a[5], a[6], a[7], a[8]
	globalSetVars, preBuilt := a[9], a[10]
	if !isNoneOrStr(source) {
		raise(argError("source", "string or None"))
	}
	if !isFileArg(file) {
		raise(argError("file", "string, file open for reading, or None"))
	}
	typ := py.Builtin("type")
	if !isStr(filter) && !isInstance(filter, typ) {
		raise(pyErr("TypeError", "arg 'filter' must be string or class\n(if class, must be subclass of "+
			"Cheetah.Filters.Filter)"))
	}
	if !isStr(filtersLib) && !py.IsModule(filtersLib) {
		raise(pyErr("TypeError", "arg 'filtersLib' must be string or module\n(if module, must contain "+
			"subclasses of Cheetah.Filters.Filter)"))
	}
	if !py.IsNone(errorCatcher) {
		ok := isStr(errorCatcher) || isInstance(errorCatcher, typ)
		if !ok {
			raise(pyErr("TypeError", "arg 'errorCatcher' must be string, class or None\n(if class, must be "+
				"subclass of Cheetah.ErrorCatchers.ErrorCatcher)"))
		}
	}
	if !py.Is(settings, c.unspecified) && !isInstance(settings, py.Builtin("dict")) {
		raise(argError("compilerSettings", "dictionary"))
	}
	if !py.IsNone(source) && !py.IsNone(file) {
		raise(pyErr("TypeError", "you must supply either a source string or the 'file' keyword argument, but not both"))
	}
	must(py.CallSuper(c.template, self, "__init__", nil, nil))
	checkCompiledVersion(self)
	callKw(attr(self, "_initCheetahInstance"), nil,
		py.Keyword{Name: "searchList", Value: searchList}, py.Keyword{Name: "namespaces", Value: namespaces},
		py.Keyword{Name: "filter", Value: filter}, py.Keyword{Name: "filtersLib", Value: filtersLib},
		py.Keyword{Name: "errorCatcher", Value: errorCatcher}, py.Keyword{Name: "_globalSetVars", Value: globalSetVars},
		py.Keyword{Name: "compilerSettings", Value: settings},
		py.Keyword{Name: "_preBuiltSearchList", Value: preBuilt})
	if !py.IsNone(source) || !py.IsNone(file) {
		callKw(attr(self, "_compile"), []py.Value{source, file}, py.Keyword{Name: "compilerSettings", Value: settings})
	}
	return nil
}

// checkCompiledVersion is the version check of Template.__init__: a class
// without _CHEETAH_versionTuple whose module records an older Cheetah
// version than this one accepts is refused.
func checkCompiledVersion(self py.Value) {
	if hasAttr(self, "_CHEETAH_versionTuple") {
		return
	}
	var tooOld bool
	var version string
	err := guard(func() {
		modName := attr(py.TypeOf(self), "__module__")
		mod := must(py.GetItem(py.Modules(), modName))
		version = str(attr(mod, "__CHEETAH_version__"))
		tuple := convertVersionStringToTuple(version)
		minimum := cheetahMinCompatibleVersionTuple()
		tooOld = must(py.Compare("<", tuple, minimum))
	})
	if err != nil {
		if !py.IsException(err) {
			raise(err)
		}
		// An Exception raised by the check itself (a module without
		// __CHEETAH_version__, a malformed version) means the version is
		// not checked and the template is accepted, as Template.__init__'s
		// `except Exception: pass` accepts it.
		tooOld = false
	}
	if tooOld {
		raise(py.Raise("AssertionError", py.String("This template was compiled with Cheetah version "+version+
			".Templates compiled before version "+cheetahMinCompatibleVersion+" must be recompiled.")))
	}
}

// initCheetahInstance is Template._initCheetahInstance: the instance state
// compiled templates use at run time.
func initCheetahInstance(a []py.Value) py.Value {
	c := classes()
	self, searchList, namespaces, filter, filtersLib, errorCatcher := a[0], a[1], a[2], a[3], a[4], a[5]
	globalSetVars, settings, preBuilt := a[6], a[7], a[8]
	if v, err := py.GetAttrDefault(self, "_CHEETAH__instanceInitialized", py.Bool(false)); truth(must(v, err)) {
		return nil
	}
	if !py.IsNone(namespaces) {
		if !py.IsNone(searchList) {
			raise(py.Raise("AssertionError", py.String(`Provide "namespaces" or "searchList", not both!`)))
		}
		searchList = namespaces
	}
	if !py.IsNone(searchList) && !isInstance(searchList, py.Tuple(py.Builtin("list"), py.Builtin("tuple"))) {
		searchList = py.List(searchList)
	}
	setAttr(self, "_CHEETAH__globalSetVars", py.EmptyDict())
	if !py.IsNone(globalSetVars) {
		setAttr(self, "_CHEETAH__globalSetVars", globalSetVars)
	}
	if !py.IsNone(preBuilt) {
		sl := call(py.Builtin("list"), preBuilt)
		callMethod(sl, "append", self)
		setAttr(self, "_CHEETAH__searchList", sl)
	} else {
		sl := py.List(attr(self, "_CHEETAH__globalSetVars"), self)
		setAttr(self, "_CHEETAH__searchList", sl)
		if !py.IsNone(searchList) {
			prioritize := false
			if isInstance(settings, py.Builtin("dict")) {
				prioritize = truth(callMethod(settings, "get", py.String("prioritizeSearchListOverSelf")))
			}
			if prioritize {
				setAttr(self, "_CHEETAH__searchList", must(py.BinaryOp("Add", searchList, sl)))
			} else {
				callMethod(sl, "extend", call(py.Builtin("list"), searchList))
			}
		}
	}
	setAttr(self, "_CHEETAH__cheetahIncludes", py.EmptyDict())
	setAttr(self, "_CHEETAH__cacheRegions", py.EmptyDict())
	setAttr(self, "_CHEETAH__indenter", call(c.indenter))
	setAttr(self, "_CHEETAH__filtersLib", filtersLib)
	filters := py.EmptyDict()
	setAttr(self, "_CHEETAH__filters", filters)
	var klass, filterName py.Value
	if isStr(filter) {
		filterName = filter
		klass = attr(attr(self, "_CHEETAH__filtersLib"), str(filter))
	} else {
		klass = filter
		filterName = attr(klass, "__name__")
	}
	current := attr(call(klass, self), "filter")
	setAttr(self, "_CHEETAH__currentFilter", current)
	check(py.SetItem(filters, filterName, current))
	setAttr(self, "_CHEETAH__initialFilter", attr(self, "_CHEETAH__currentFilter"))
	catchers := py.EmptyDict()
	setAttr(self, "_CHEETAH__errorCatchers", catchers)
	if truth(errorCatcher) {
		var catcherClass py.Value
		if isStr(errorCatcher) {
			catcherClass = attr(must(py.ImportModule(errorCatchersModule, "")), str(errorCatcher))
		} else if isInstance(errorCatcher, py.Builtin("type")) {
			catcherClass = errorCatcher
		} else {
			raise(pyErr("UnboundLocalError",
				"cannot access local variable 'errorCatcherClass' where it is not associated with a value"))
		}
		ec := call(catcherClass, self)
		setAttr(self, "_CHEETAH__errorCatcher", ec)
		check(py.SetItem(catchers, attr(attr(errorCatcher, "__class__"), "__name__"), ec))
	} else {
		setAttr(self, "_CHEETAH__errorCatcher", py.None())
	}
	setAttr(self, "_CHEETAH__initErrorCatcher", attr(self, "_CHEETAH__errorCatcher"))
	if !hasAttr(self, "transaction") {
		setAttr(self, "transaction", py.None())
	}
	setAttr(self, "_CHEETAH__instanceInitialized", py.Bool(true))
	setAttr(self, "_CHEETAH__isBuffering", py.Bool(false))
	setAttr(self, "_CHEETAH__isControlledByWebKit", py.Bool(false))
	setAttr(self, "_CHEETAH__cacheStore", py.None())
	if store := attr(self, "_CHEETAH_cacheStore"); !py.IsNone(store) {
		setAttr(self, "_CHEETAH__cacheStore", store)
	}
	return nil
}

// templateCompileInstance is Template._compile: it compiles the source,
// turns the instance into one of the compiled class and initialises it.
func templateCompileInstance(a []py.Value) py.Value {
	c := classes()
	self, source, file, settings, moduleName, mainMethodName := a[0], a[1], a[2], a[3], a[4], a[5]
	if py.Is(settings, c.unspecified) {
		settings = callMethod(self, "_getCompilerSettings", source, file)
		if !truth(settings) {
			settings = py.EmptyDict()
		}
	}
	if !truth(mainMethodName) {
		mainMethodName = attr(self, "_CHEETAH_defaultMainMethodName")
	}
	setAttr(self, "_fileMtime", py.None())
	setAttr(self, "_fileDirName", py.None())
	setAttr(self, "_fileBaseName", py.None())
	if truth(file) && isStr(file) {
		file = callMethod(self, "serverSidePath", file)
		setAttr(self, "_fileMtime", call(attr(osPath(), "getmtime"), file))
		parts := must(py.Unpack(call(attr(osPath(), "split"), file), 2))
		setAttr(self, "_fileDirName", parts[0])
		setAttr(self, "_fileBaseName", parts[1])
	}
	setAttr(self, "_filePath", file)
	templateClass := callKw(attr(self, "compile"), []py.Value{source, file},
		py.Keyword{Name: "moduleName", Value: moduleName}, py.Keyword{Name: "mainMethodName", Value: mainMethodName},
		py.Keyword{Name: "compilerSettings", Value: settings}, py.Keyword{Name: "keepRefToGeneratedCode", Value: py.Bool(true)})
	cls := py.TypeOf(self)
	if !must(py.Equal(cls, c.template)) {
		items := must(py.ToList(callMethod(attr(cls, "__dict__"), "items")))
		for _, item := range items {
			kv := must(py.Unpack(item, 2))
			name := str(kv[0])
			if !truth(kv[1]) || strings.HasPrefix(name, "__") {
				continue
			}
			setAttr(self, name, kv[1])
		}
	}
	setAttr(self, "__class__", templateClass)
	call(attr(templateClass, "__init__"), self)
	if !hasAttr(self, "transaction") {
		setAttr(self, "transaction", py.None())
	}
	return nil
}

// handleCheetahInclude is Template._handleCheetahInclude, which runs an
// #include: the included template (compiled with the includer's class,
// sharing its search list and #set global variables) or text, made once per
// source argument.
func handleCheetahInclude(a []py.Value) py.Value {
	self, srcArg, trans, includeFrom, raw := a[0], a[1], a[2], a[3], truth(a[4])
	includes := attr(self, "_CHEETAH__cheetahIncludes")
	fromFile := must(py.Equal(includeFrom, py.String("file")))
	if !must(py.Contains(includes, srcArg)) {
		switch {
		case !raw:
			source, file := py.None(), py.None()
			if fromFile {
				if isStr(srcArg) {
					if hasAttr(self, "serverSidePath") {
						file = callMethod(self, "serverSidePath", srcArg)
					} else {
						file = call(attr(osPath(), "normpath"), srcArg)
					}
				} else {
					file = srcArg
				}
			} else {
				source = srcArg
			}
			api := callMethod(self, "_getTemplateAPIClassForIncludeDirectiveCompilation", source, file)
			nestedClass := callKw(attr(api, "compile"), nil, py.Keyword{Name: "source", Value: source},
				py.Keyword{Name: "file", Value: file})
			nested := callKw(nestedClass, nil, py.Keyword{Name: "_preBuiltSearchList", Value: callMethod(self, "searchList")},
				py.Keyword{Name: "_globalSetVars", Value: attr(self, "_CHEETAH__globalSetVars")})
			setAttr(nested, "_CHEETAH__initialFilter", attr(self, "_CHEETAH__initialFilter"))
			setAttr(nested, "_CHEETAH__currentFilter", attr(self, "_CHEETAH__initialFilter"))
			check(py.SetItem(includes, srcArg, nested))
		case fromFile:
			path := callMethod(self, "serverSidePath", srcArg)
			check(py.SetItem(includes, srcArg, callMethod(self, "getFileContents", path)))
		default:
			check(py.SetItem(includes, srcArg, srcArg))
		}
	}
	included := must(py.GetItem(includes, srcArg))
	if !raw {
		callMethod(included, "respond", trans)
	} else {
		callMethod(callMethod(trans, "response"), "write", included)
	}
	return nil
}

// addCheetahPlumbingCodeToClass is Template._addCheetahPlumbingCodeToClass:
// a class that does not derive from Template gets Template's methods and
// class attributes, and a class whose __str__ is object's gets one running
// its main method.
func addCheetahPlumbingCodeToClass(klass, concrete py.Value) {
	c := classes()
	for _, name := range requiredCheetahMethods {
		if !hasAttr(concrete, name) {
			method := attr(c.template, name)
			// getattr(method, '__func__', method)
			if f, err := py.GetAttr(method, "__func__"); err == nil {
				method = f
			} else if !py.ErrorIs(err, "AttributeError") {
				raise(err)
			}
			setAttr(concrete, name, method)
		}
	}
	for _, name := range must(py.ToList(attr(klass, "_CHEETAH_requiredCheetahClassMethods"))) {
		n := str(name)
		if !hasAttr(concrete, n) {
			meth := attr(klass, n)
			setAttr(concrete, n, call(py.Builtin("classmethod"), attr(meth, "__func__")))
		}
	}
	for _, name := range must(py.ToList(attr(klass, "_CHEETAH_requiredCheetahClassAttributes"))) {
		n := "_CHEETAH_" + str(name)
		if !hasAttr(concrete, n) {
			setAttr(concrete, n, attr(klass, n))
		}
	}
	if hasAttr(concrete, "__str__") && !must(py.Equal(attr(concrete, "__str__"), attr(py.Builtin("object"), "__str__"))) {
		return
	}
	mainAttr := "_mainCheetahMethod_for_" + str(attr(concrete, "__name__"))
	mainName := must(py.GetAttrDefault(concrete, mainAttr, py.None()))
	qual := "Template._addCheetahPlumbingCodeToClass.<locals>.__unicode__"
	var body func(self py.Value) py.Value
	switch {
	case truth(mainName):
		name := str(mainName)
		body = func(self py.Value) py.Value { return call(attr(self, name)) }
	case hasAttr(concrete, "respond") && !must(py.Equal(attr(concrete, "respond"), attr(c.servlet, "respond"))):
		body = func(self py.Value) py.Value { return callMethod(self, "respond") }
	default:
		body = func(self py.Value) py.Value {
			if hasAttr(self, mainAttr) {
				return call(attr(self, mainAttr))
			}
			if hasAttr(self, "respond") {
				return callMethod(self, "respond")
			}
			sup := call(py.Builtin("super"), py.TypeOf(self), self)
			return callMethod(sup, "__unicode__")
		}
	}
	unicode := pyDef(templateModule, qual, fn{name: "__unicode__", params: []string{"self"}},
		func(a []py.Value) py.Value { return body(a[0]) })
	setAttr(concrete, "__str__", unicode)
	setAttr(concrete, "__unicode__", unicode)
}

// updateSettingsWithPreprocessTokens is
// Template._updateSettingsWithPreprocessTokens: the token settings of the
// preprocess syntax a dict lacks.
func updateSettingsWithPreprocessTokens(settings, placeholderToken, directiveToken py.Value) {
	setDefault := func(key string, v func() py.Value) {
		if !must(py.Contains(settings, py.String(key))) {
			check(py.SetItem(settings, py.String(key), v()))
		}
	}
	if truth(placeholderToken) {
		setDefault("cheetahVarStartToken", func() py.Value { return placeholderToken })
	}
	if truth(directiveToken) {
		add := func(a, b py.Value) py.Value { return must(py.BinaryOp("Add", a, b)) }
		setDefault("directiveStartToken", func() py.Value { return directiveToken })
		setDefault("directiveEndToken", func() py.Value { return directiveToken })
		setDefault("commentStartToken", func() py.Value { return must(py.BinaryOp("Mult", directiveToken, py.Int(2))) })
		setDefault("multiLineCommentStartToken", func() py.Value { return add(directiveToken, py.String("*")) })
		setDefault("multiLineCommentEndToken", func() py.Value { return add(py.String("*"), directiveToken) })
		setDefault("EOLSlurpToken", func() py.Value { return directiveToken })
	}
}

// convertVersionStringToTuple is Version.convertVersionStringToTuple.
func convertVersionStringToTuple(s string) py.Value {
	num := []int{0, 0, 0}
	releaseType := "final"
	sub := "0"
	numStr := s
	split := func(sep string) {
		parts := strings.Split(s, sep)
		if len(parts) != 2 {
			raise(pyErr("ValueError", "too many values to unpack (expected 2)"))
		}
		numStr, sub = parts[0], parts[1]
	}
	switch {
	case strings.Contains(s, "a"):
		split("a")
		releaseType = "alpha"
	case strings.Contains(s, "b"):
		split("b")
		releaseType = "beta"
	case strings.Contains(s, "rc"):
		split("rc")
		releaseType = "candidate"
	}
	for i, part := range strings.Split(numStr, ".") {
		v := intArg(call(py.Builtin("int"), py.String(part)))
		if i >= len(num) {
			raise(pyErr("IndexError", "list assignment index out of range"))
		}
		num[i] = v
	}
	subNum := call(py.Builtin("int"), py.String(sub))
	return py.Tuple(py.Int(int64(num[0])), py.Int(int64(num[1])), py.Int(int64(num[2])), py.String(releaseType), subNum)
}
