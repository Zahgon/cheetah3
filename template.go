// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Template.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyre"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyuni"
)

const templateModule = "Cheetah.Template"

var (
	leadingUnderscoresRE = pyre.MustCompile(`^_+([^0-9])`, 0)
	cheetahPosRE         = pyre.MustCompile(`line (\d+), col (\d+)`, 0)
	uniqueModuleCounter  atomic.Int64
)

// requiredCheetahMethods is Template._CHEETAH_requiredCheetahMethods.
var requiredCheetahMethods = []string{"_initCheetahInstance", "searchList", "errorCatcher", "getVar", "varExists",
	"getFileContents", "i18n", "runAsMainProgram", "respond", "shutdown", "webInput", "serverSidePath",
	"generatedClassCode", "generatedModuleCode", "_getCacheStore", "_getCacheStoreIdPrefix", "_createCacheRegion",
	"getCacheRegion", "getCacheRegions", "refreshCache", "_handleCheetahInclude",
	"_getTemplateAPIClassForIncludeDirectiveCompilation"}

// isStr is isinstance(v, str).
func isStr(v py.Value) bool { return isInstance(v, py.Builtin("str")) }

// isNoneOrStr is isinstance(v, (NoneType, str)).
func isNoneOrStr(v py.Value) bool { return py.IsNone(v) || isStr(v) }

// isIntOrBool is isinstance(v, (int, bool)).
func isIntOrBool(v py.Value) bool { return isInstance(v, py.Builtin("int")) }

// isFileArg is isinstance(file, (NoneType, str, io.IOBase)).
func isFileArg(v py.Value) bool {
	if isNoneOrStr(v) {
		return true
	}
	return isInstance(v, attr(must(py.ImportModule("io", "")), "IOBase"))
}

func argError(name, what string) error {
	return pyErr("TypeError", "arg '"+name+"' must be "+what)
}

// hashList and hashDict are Template.hashList and hashDict: hashes of
// nested settings dicts, the keys sorted.
func hashList(list py.Value) py.Value {
	var hashed []py.Value
	check(py.ForEach(list, func(v py.Value) error {
		return guard(func() { hashed = append(hashed, hashNested(v)) })
	}))
	return py.Int(must(py.Hash(py.Tuple(hashed...))))
}

func hashDict(d py.Value) py.Value {
	items := call(py.Builtin("sorted"), callMethod(d, "items"))
	var hashed []py.Value
	check(py.ForEach(items, func(item py.Value) error {
		return guard(func() {
			kv := must(py.Unpack(item, 2))
			hashed = append(hashed, py.Tuple(kv[0], hashNested(kv[1])))
		})
	}))
	return py.Int(must(py.Hash(py.Tuple(hashed...))))
}

func hashNested(v py.Value) py.Value {
	switch {
	case isInstance(v, py.Builtin("dict")):
		return hashDict(v)
	case isInstance(v, py.Builtin("list")):
		return hashList(v)
	}
	return v
}

// genUniqueModuleName is _genUniqueModuleName: the name itself if no module
// has it yet, else a cheetah_<name>_<n>_<n>_<n> variant. The original takes
// the numbers from the time and a random draw; counters serve as well.
func genUniqueModuleName(base string) string {
	name := base
	for must(py.Contains(py.Modules(), py.String(name))) {
		n := uniqueModuleCounter.Add(1)
		name = fmt.Sprintf("cheetah_%s_%d_%d_%05d", base, 1700000000+n, n, 10000+n%89999)
	}
	return name
}

// templateArgs are the bound arguments of Template.compile, by name.
type templateArgs map[string]py.Value

var compileParams = []string{"klass", "source", "file", "returnAClass", "compilerSettings", "compilerClass",
	"moduleName", "className", "mainMethodName", "baseclass", "moduleGlobals", "cacheCompilationResults",
	"useCache", "preprocessors", "cacheModuleFilesForTracebacks", "cacheDirForModuleFiles", "commandlineopts",
	"keepRefToGeneratedCode"}

func compileDefaults(unspecified py.Value) []py.Value {
	u := unspecified
	return []py.Value{py.None(), py.None(), py.Bool(true), u, u, py.None(), u, u, u, u, u, u, u, u, u, py.None(), u}
}

// templateCompile is Template.compile.
func templateCompile(a templateArgs) py.Value {
	c := classes()
	klass := a["klass"]
	unspecified := c.unspecified
	isU := func(v py.Value) bool { return py.Is(v, unspecified) }
	source, file := a["source"], a["file"]
	if !isNoneOrStr(source) {
		raise(argError("source", "string or None"))
	}
	if !isFileArg(file) {
		raise(argError("file", "string, file-like object, or None"))
	}
	baseclass := a["baseclass"]
	if isU(baseclass) {
		baseclass = attr(klass, "_CHEETAH_defaultBaseclassForTemplates")
	}
	if isInstance(baseclass, c.template) {
		baseclass = attr(baseclass, "__class__")
	}
	if !isNoneOrStr(baseclass) && !isInstance(baseclass, py.Builtin("type")) {
		raise(argError("baseclass", "string, class or None"))
	}
	cacheResults := a["cacheCompilationResults"]
	if isU(cacheResults) {
		cacheResults = attr(klass, "_CHEETAH_cacheCompilationResults")
	}
	if !isIntOrBool(cacheResults) {
		raise(argError("cacheCompilationResults", "boolean"))
	}
	useCache := a["useCache"]
	if isU(useCache) {
		useCache = attr(klass, "_CHEETAH_useCompilationCache")
	}
	if !isIntOrBool(useCache) {
		raise(argError("useCache", "boolean"))
	}
	settings := a["compilerSettings"]
	if isU(settings) {
		settings = callMethod(klass, "_getCompilerSettings", source, file)
		if !truth(settings) {
			settings = py.EmptyDict()
		}
	}
	if !isInstance(settings, py.Builtin("dict")) {
		raise(argError("compilerSettings", "dictionary"))
	}
	compilerClass := a["compilerClass"]
	if isU(compilerClass) {
		compilerClass = callMethod(klass, "_getCompilerClass", source, file)
	}
	preprocessors := a["preprocessors"]
	if isU(preprocessors) {
		preprocessors = attr(klass, "_CHEETAH_preprocessors")
	}
	keepRef := a["keepRefToGeneratedCode"]
	if isU(keepRef) {
		keepRef = attr(klass, "_CHEETAH_keepRefToGeneratedCode")
	}
	if !isIntOrBool(keepRef) {
		raise(argError("keepReftoGeneratedCode", "boolean"))
	}
	moduleName := a["moduleName"]
	if !isNoneOrStr(moduleName) {
		raise(argError("moduleName", "string or None"))
	}
	origFile := ""
	if !truth(moduleName) {
		if truth(file) && isStr(file) {
			moduleName = py.String(convertTmplPathToModuleName(str(file)))
			origFile = str(file)
		} else {
			moduleName = attr(klass, "_CHEETAH_defaultModuleNameForTemplates")
		}
	}
	className := a["className"]
	if isU(className) {
		className = attr(klass, "_CHEETAH_defaultClassNameForTemplates")
	}
	if !isNoneOrStr(className) {
		raise(argError("className", "string or None"))
	}
	if !truth(className) {
		className = moduleName
	}
	className = py.String(must(leadingUnderscoresRE.Sub(`\1`, []rune(str(className)), 0)))
	mainMethodName := a["mainMethodName"]
	if isU(mainMethodName) {
		mainMethodName = attr(klass, "_CHEETAH_defaultMainMethodNameForTemplates")
	}
	if !isNoneOrStr(mainMethodName) {
		raise(argError("mainMethodName", "string or None"))
	}
	moduleGlobals := a["moduleGlobals"]
	if isU(moduleGlobals) {
		moduleGlobals = attr(klass, "_CHEETAH_defaultModuleGlobalsForTemplates")
	}
	cacheModuleFiles := a["cacheModuleFilesForTracebacks"]
	if isU(cacheModuleFiles) {
		cacheModuleFiles = attr(klass, "_CHEETAH_cacheModuleFilesForTracebacks")
	}
	if !isIntOrBool(cacheModuleFiles) {
		raise(argError("cacheModuleFilesForTracebacks", "boolean"))
	}
	cacheDir := a["cacheDirForModuleFiles"]
	if isU(cacheDir) {
		cacheDir = attr(klass, "_CHEETAH_cacheDirForModuleFiles")
	}
	if !isNoneOrStr(cacheDir) {
		raise(argError("cacheDirForModuleFiles", "string or None"))
	}
	if truth(preprocessors) {
		sf := must(py.Unpack(callMethod(klass, "_preprocessSource", source, file, preprocessors), 2))
		source, file = sf[0], sf[1]
	}

	var baseclassValue, baseclassName py.Value = nil, py.None()
	if truth(baseclass) {
		if isStr(baseclass) {
			baseclassName = baseclass
		} else if isInstance(baseclass, py.Builtin("type")) {
			baseclassName = py.String("CHEETAH_dynamicallyAssignedBaseClass_" + str(attr(baseclass, "__name__")))
			baseclassValue = baseclass
		}
	}

	var cacheHash string
	if truth(source) || isStr(file) {
		var settingsHash, globalsHash, fileHash py.Value = py.None(), py.None(), py.None()
		if truth(settings) {
			settingsHash = hashDict(settings)
		}
		if truth(moduleGlobals) {
			globalsHash = hashDict(moduleGlobals)
		}
		if truth(file) {
			h := str(py.Int(must(py.Hash(file))))
			if truth(must(py.GetItem(templateModuleGlobals(), py.String("__checkFileMtime")))) {
				h += str(call(attr(osPath(), "getmtime"), file))
			}
			fileHash = py.String(h)
		}
		err := guard(func() {
			var b strings.Builder
			for _, v := range []py.Value{py.Int(must(py.Hash(source))), fileHash, className, moduleName,
				mainMethodName, py.Int(must(py.Hash(compilerClass))), py.Int(must(py.Hash(baseclass))), settingsHash,
				globalsHash, py.Int(must(py.Hash(cacheDir)))} {
				b.WriteString(str(v))
			}
			cacheHash = b.String()
		})
		if err != nil {
			if !py.IsException(err) {
				raise(err)
			}
			// An Exception making the hash (an argument that cannot be
			// hashed, a value whose str() fails) means the source is
			// compiled without the compile cache: cacheHash stays empty, as
			// Template.compile's `except Exception: pass` leaves it None.
			cacheHash = ""
		}
	}

	compileCache := attr(klass, "_CHEETAH_compileCache")
	var cacheItem, compiler py.Value
	var code py.Value
	outputEncoding := py.String("ascii")
	if truth(useCache) && cacheHash != "" && must(py.Contains(compileCache, py.String(cacheHash))) {
		cacheItem = must(py.GetItem(compileCache, py.String(cacheHash)))
		code = attr(cacheItem, "code")
	} else {
		compiler = callKw(compilerClass, []py.Value{source, file},
			py.Keyword{Name: "moduleName", Value: moduleName}, py.Keyword{Name: "mainClassName", Value: className},
			py.Keyword{Name: "baseclassName", Value: baseclassName},
			py.Keyword{Name: "mainMethodName", Value: mainMethodName},
			py.Keyword{Name: "settings", Value: orEmptyDict(settings)})
		if opts := a["commandlineopts"]; truth(opts) {
			callMethod(compiler, "setShBang", attr(opts, "shbang"))
		}
		callMethod(compiler, "compile")
		code = callMethod(compiler, "getModuleCode")
		outputEncoding = callMethod(compiler, "getModuleEncoding")
		if hasAttr(compiler, "mainClassName") {
			className = callMethod(compiler, "mainClassName")
		}
	}

	if !truth(a["returnAClass"]) {
		if enc := str(outputEncoding); enc != "ascii" {
			lines := must(py.ToList(callMethod(code, "split", py.String("\n"))))
			lines = append(lines[:1], append([]py.Value{py.String("# -*- coding: " + enc + " -*-")}, lines[1:]...)...)
			code = callMethod(py.String("\n"), "join", py.List(lines...))
		}
		return callMethod(code, "encode", outputEncoding)
	}
	if cacheItem != nil {
		setAttr(cacheItem, "lastCheckoutTime", pyNow())
		return attr(cacheItem, "klass")
	}

	uniqueName := genUniqueModuleName(str(moduleName))
	fileName := uniqueName + ".py"
	if truth(cacheModuleFiles) {
		if !truth(call(attr(osPath(), "exists"), cacheDir)) {
			raise(pyErr("Exception", str(cacheDir)+" does not exist"))
		}
		fileName = str(call(attr(osPath(), "join"), cacheDir, py.String(fileName)))
		// with open(__file__, 'w') as f: f.write(generatedModuleCode): the
		// file is closed whether or not the write succeeds.
		f := call(py.Builtin("open"), py.String(fileName), py.String("w"))
		werr := guard(func() { callMethod(f, "write", code) })
		check(guard(func() { callMethod(f, "close") }))
		check(werr)
	}
	mod := py.NewModule(uniqueName)
	if truth(moduleGlobals) {
		keys, values := dictItems(moduleGlobals)
		for i, k := range keys {
			setAttr(mod, str(k), values[i])
		}
	}
	setAttr(mod, "__file__", py.String(fileName))
	if origFile != "" && truth(call(attr(osPath(), "exists"), py.String(origFile))) {
		setAttr(mod, "__orig_file__", py.String(origFile))
	}
	if baseclassValue != nil {
		setAttr(mod, str(baseclassName), baseclassValue)
	}
	codeStr := str(code)
	co, err := py.Compile(codeStr, fileName, "exec")
	if err == nil {
		err = co.Exec(py.ModuleDict(mod))
	}
	if err != nil {
		exc := py.ExceptionValue(err)
		if isInstance(exc, py.Builtin("SyntaxError")) {
			var parseErr py.Value
			// An Exception turning the SyntaxError into a ParseError means
			// the SyntaxError itself is raised, with the generated code
			// attached, as Template.compile's `except Exception: raise e`
			// around genParserErrorFromPythonException does.
			if gerr := guard(func() { parseErr = genParserErrorFromPythonException(source, file, codeStr, exc) }); gerr != nil {
				if !py.IsException(gerr) {
					raise(gerr)
				}
				setAttr(exc, "generatedModuleCode", code)
				raise(err)
			}
			setAttr(parseErr, "__context__", exc)
			raise(py.RaiseValue(parseErr))
		}
		if py.IsException(err) && isInstance(exc, py.Builtin("Exception")) {
			setAttr(exc, "generatedModuleCode", code)
		}
		raise(err)
	}
	check(py.SetItem(py.Modules(), py.String(uniqueName), mod))
	templateClass := attr(mod, str(className))

	if truth(cacheResults) && cacheHash != "" && !must(py.Contains(compileCache, py.String(cacheHash))) {
		item := call(c.compileCacheItem)
		now := pyNow()
		setAttr(item, "cacheTime", now)
		setAttr(item, "lastCheckoutTime", now)
		setAttr(item, "code", code)
		setAttr(item, "klass", templateClass)
		setAttr(templateClass, "_CHEETAH_isInCompilationCache", py.Bool(true))
		check(py.SetItem(compileCache, py.String(cacheHash), item))
	} else {
		setAttr(templateClass, "_CHEETAH_isInCompilationCache", py.Bool(false))
	}
	if truth(keepRef) || truth(cacheResults) {
		setAttr(templateClass, "_CHEETAH_generatedModuleCode", code)
	}
	if compiler != nil {
		setAttr(templateClass, "_CHEETAH_compilerInstance", compiler)
	}
	return templateClass
}

func orEmptyDict(v py.Value) py.Value {
	if truth(v) {
		return v
	}
	return py.EmptyDict()
}

// genParserErrorFromPythonException is the ParseError the compilation
// raises when the module it generated does not compile: the SyntaxError,
// the generated lines around it and the template position it comes from.
func genParserErrorFromPythonException(source, file py.Value, code string, exc py.Value) py.Value {
	filename := ""
	if isStr(file) && truth(file) {
		filename = str(file)
	}
	pyLineno := attr(exc, "lineno")
	lines := pyuni.SplitLines(code, false)
	type numbered struct {
		row  int
		line string
	}
	var prev, next []numbered
	for i := 1; i < 4; i++ {
		if intArg(must(py.BinaryOp("Sub", pyLineno, py.Int(int64(i))))) <= 0 {
			break
		}
		n := intArg(pyLineno)
		prev = append(prev, numbered{n + 1 - i, lineAt(lines, n-i)})
	}
	n := intArg(pyLineno)
	for i := 1; i < 4; i++ {
		if !(n+i < len(lines)) {
			break
		}
		next = append(next, numbered{n + i, lines[n+i]})
	}
	var report strings.Builder
	report.WriteString("Line|Python Code\n")
	report.WriteString("----|-------------------------------------------------------------\n")
	for i := len(prev) - 1; i >= 0; i-- {
		fmt.Fprintf(&report, "%-4d|%s\n", prev[i].row, prev[i].line)
	}
	if hasAttr(exc, "offset") {
		off := 0
		if o := attr(exc, "offset"); truth(o) {
			off = intArg(o)
		}
		report.WriteString(strings.Repeat(" ", max(3+off, 0)) + "^\n")
	}
	for _, l := range next {
		fmt.Fprintf(&report, "%-4d|%s\n", l.row, l.line)
	}
	bar := strings.Repeat("=", 80)
	message := []string{"Error in the Python code which Cheetah generated for this template:", bar, "", str(exc), "",
		report.String(), bar}
	var lineno, col py.Value = py.None(), py.None()
	text := ""
	if t := attr(exc, "text"); isStr(t) {
		text = str(t)
	}
	if m := cheetahPosRE.Search([]rune(text), 0); m != nil {
		row, _ := m.Group(1)
		c, _ := m.Group(2)
		lineno, col = call(py.Builtin("int"), py.String(row)), call(py.Builtin("int"), py.String(c))
		message = append(message, "\nHere is the corresponding Cheetah code:\n")
	} else if m := cheetahPosRE.Search([]rune(strings.Join(lines[min(max(n-2, 0), len(lines)):], "\n")), 0); m != nil {
		row, _ := m.Group(1)
		c, _ := m.Group(2)
		lineno, col = call(py.Builtin("int"), py.String(row)), call(py.Builtin("int"), py.String(c))
		message = append(message, "\nHere is the corresponding Cheetah code.",
			"** I had to guess the line & column numbers, so they are probably incorrect:\n")
	}
	src, ok := py.AsString(source)
	if !ok {
		raise(pyErr("TypeError", "object of type '"+py.TypeName(source)+"' has no len()"))
	}
	reader := readerValue(newSourceReader([]rune(src), filename))
	return callKw(classes().parseError, []py.Value{reader, py.String(strings.Join(message, "\n"))},
		py.Keyword{Name: "lineno", Value: lineno}, py.Keyword{Name: "col", Value: col})
}

// convertTmplPathToModuleName replaces every character of a path that is
// not an ASCII letter or digit with '_'.
func convertTmplPathToModuleName(path string) string {
	var b strings.Builder
	for _, r := range path {
		if r < 0x80 && (r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		} else if r < 256 {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
