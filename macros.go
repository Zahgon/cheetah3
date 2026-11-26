// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Parser.py, Cheetah/Macros/I18n.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyuni"
)

// i18nParams are the parameters of Macros.I18n.I18n.__call__.
var i18nParams = []string{"self", "src", "plural", "n", "id", "domain", "source", "target", "comment", "parser",
	"macros", "isShortForm", "EOLCharsInShortForm", "startPos", "endPos"}

// macro is a macro directive: the builtin #i18n (fn nil) or a template's
// callMacro made by #defmacro.
type macro struct {
	fn py.Value
}

// macroDict is self._macros as the Python dict a macro may receive.
func (p *parser) macroDict() py.Value {
	d := py.EmptyDict()
	for _, name := range p.macroOrder {
		m := p.macros[name]
		v := m.fn
		if v == nil {
			v = py.None()
		}
		check(py.SetItem(d, py.String(name), v))
	}
	return d
}

func (p *parser) setMacro(name string, m *macro) {
	if _, ok := p.macros[name]; !ok {
		p.macroOrder = append(p.macroOrder, name)
	}
	p.macros[name] = m
}

func (p *parser) eatDefMacro() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("defmacro"))
	p.ws()
	if p.matchAt(p.cheetahVarStartRE) != nil {
		p.getCheetahVarStartToken()
	}
	name := p.getIdentifier()
	p.ws()
	var args []defArg
	if p.peek() == '(' {
		args = p.getDefArgList(-1, false)
		p.advance(1)
		if len(args) > 0 && args[0].name == "self" {
			args = args[1:]
		}
	}
	if p.directives.has(name) {
		raise(assertErr())
	}
	none := "None"
	args = append([]defArg{{name: "src"}}, args...)
	for _, n := range []string{"parser", "macros", "compilerSettings", "isShortForm", "EOLCharsInShortForm",
		"startPos", "endPos"} {
		args = append(args, defArg{name: n, def: &none})
	}
	var src string
	if p.matchColonForSingleLineShortFormDirective() {
		p.advance(1)
		p.getWhiteSpace(1, blanks)
		src = p.readToEOL(false)
		p.readToEOL(true)
	} else {
		if p.peek() == ':' {
			p.advance(1)
		}
		p.ws()
		p.eatRestOfDirectiveTag(clear, endOfFirstLine)
		src = p.eatToThisEndDirective("defmacro")
	}
	sig := make([]string, len(args))
	for i, a := range args {
		sig[i] = a.name
		if a.def != nil && *a.def != "" {
			sig[i] = a.name + "=" + *a.def
		}
	}
	normalized := "%def callMacro(" + strings.Join(sig, ",") + ")\n" + src + "%end def"

	template := attr(must(py.ImportModule("Cheetah.Template", "")), "Template")
	apiClass := p.compiler.settingDefault("templateAPIClassForDefMacro", template)
	settings := p.compiler.settingDefault("compilerSettingsForDefMacro", py.EmptyDict())
	searchList := call(py.Builtin("list"), p.compiler.settingDefault("searchListForDefMacro", py.List()))
	extra := py.EmptyDict()
	check(py.SetItem(extra, py.String("macros"), p.macroDict()))
	check(py.SetItem(extra, py.String("parser"), p.value()))
	check(py.SetItem(extra, py.String("compilerSettings"), p.compiler.settings))
	callMethod(searchList, "append", extra)
	callKw(attr(apiClass, "_updateSettingsWithPreprocessTokens"), []py.Value{settings},
		py.Keyword{Name: "placeholderToken", Value: py.String("@")},
		py.Keyword{Name: "directiveToken", Value: py.String("%")})
	klass := callKw(attr(apiClass, "compile"), nil, py.Keyword{Name: "source", Value: py.String(normalized)},
		py.Keyword{Name: "compilerSettings", Value: settings})
	instance := callKw(klass, nil, py.Keyword{Name: "searchList", Value: searchList})
	p.setMacro(name, &macro{fn: attr(instance, "callMacro")})
	p.directives.set(name, p.eatMacroCall)
}

func (p *parser) eatMacroCall() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	start := p.pos
	p.getDirectiveStartToken()
	name := p.getIdentifier()
	m, ok := p.macros[name]
	if !ok {
		raise(keyErr(name))
	}
	if m.fn != nil && hasAttr(m.fn, "parse") {
		callKw(attr(m.fn, "parse"), nil, py.Keyword{Name: "parser", Value: p.value()},
			py.Keyword{Name: "startPos", Value: py.Int(int64(start))})
		return
	}
	var args py.Value
	if m.fn != nil && hasAttr(m.fn, "parseArgs") {
		args = callKw(attr(m.fn, "parseArgs"), nil, py.Keyword{Name: "parser", Value: p.value()},
			py.Keyword{Name: "startPos", Value: py.Int(int64(start))})
	} else {
		p.ws()
		args = py.String(pyuni.Strip(p.getExpression(false, nil, []string{":"}, py.Bool(false))))
	}
	shortForm := false
	var srcBlock, eolChars string
	if p.matchColonForSingleLineShortFormDirective() {
		shortForm = true
		p.advance(1)
		p.getWhiteSpace(1, blanks)
		srcBlock = p.readToEOL(false)
		eolChars = p.readToEOL(true)
	} else {
		if p.peek() == ':' {
			p.advance(1)
		}
		p.ws()
		p.eatRestOfDirectiveTag(clear, endOfFirstLine)
		srcBlock = p.eatToThisEndDirective(name)
	}
	var kwArgs py.Value
	if m.fn != nil && hasAttr(m.fn, "convertArgStrToDict") {
		kwArgs = callKw(attr(m.fn, "convertArgStrToDict"), []py.Value{args},
			py.Keyword{Name: "parser", Value: p.value()}, py.Keyword{Name: "startPos", Value: py.Int(int64(start))})
	} else {
		kwArgs = macroArgs(str(args))
	}
	if must(py.Contains(kwArgs, py.String("src"))) {
		raise(assertErr())
	}
	check(py.SetItem(kwArgs, py.String("src"), py.String(srcBlock)))
	available := i18nParams
	if m.fn != nil {
		available = macroParams(m.fn)
	}
	set := func(key string, v py.Value) {
		if inStrings(key, available) {
			check(py.SetItem(kwArgs, py.String(key), v))
		}
	}
	set("parser", p.value())
	set("macros", p.macroDict())
	set("compilerSettings", p.compiler.settings)
	set("isShortForm", py.Bool(shortForm))
	if shortForm {
		set("EOLCharsInShortForm", py.String(eolChars))
	}
	set("startPos", py.Int(int64(start)))
	set("endPos", py.Int(int64(p.pos)))
	var out string
	if m.fn == nil {
		out = i18nMacro(kwArgs, p.length())
	} else {
		keys, values := dictItems(kwArgs)
		kws := make([]py.Keyword, len(keys))
		for i, k := range keys {
			kws[i] = py.Keyword{Name: str(k), Value: values[i]}
		}
		res := must(py.Call(m.fn, nil, kws))
		s, ok := py.AsString(res)
		if !ok {
			raise(pyErr("TypeError", "object of type '"+py.TypeName(res)+"' has no len()"))
		}
		out = s
	}
	origSrc, origBP, origPos := p.src, p.breakPoint, p.pos
	p.src = []rune(out)
	p.setPos(0)
	p.setBreakPoint(len(p.src))
	p.parse(0, false)
	p.src = origSrc
	p.setBreakPoint(origBP)
	p.setPos(origPos)
}

// macroArgs is eval('getArgs(%s)' % args) with getArgs returning its keyword
// arguments.
func macroArgs(args string) py.Value {
	getArgs := py.Func("getArgs", func(_ []py.Value, kwargs []py.Keyword) (py.Value, error) {
		d := py.EmptyDict()
		for _, k := range kwargs {
			if err := py.SetItem(d, py.String(k.Name), k.Value); err != nil {
				return nil, err
			}
		}
		return d, nil
	})
	globals := py.EmptyDict()
	check(py.SetItem(globals, py.String("getArgs"), getArgs))
	code := must(py.Compile("getArgs("+args+")", "<string>", "eval"))
	return must(code.Eval(globals))
}

// macroParams is inspect.getargs(co)[0] of the macro's code object co, as
// the parser picks it: that of a bound method's __func__, of a callable
// object's __call__.__func__, or the macro's own __code__.
func macroParams(m py.Value) []string {
	var code py.Value
	switch {
	case isInstance(m, attr(must(py.ImportModule("types", "")), "MethodType")):
		code = attr(attr(m, "__func__"), "__code__")
	case hasAttr(m, "__call__") && hasAttr(attr(m, "__call__"), "__func__"):
		code = attr(attr(attr(m, "__call__"), "__func__"), "__code__")
	default:
		code = attr(m, "__code__")
	}
	n := intArg(attr(code, "co_argcount")) + intArg(attr(code, "co_kwonlyargcount"))
	names := must(py.ToList(attr(code, "co_varnames")))
	var out []string
	for i := 0; i < n && i < len(names); i++ {
		out = append(out, str(names[i]))
	}
	return out
}

// i18nMacro is Macros.I18n.I18n.__call__: the message itself (no
// translation catalogue is installed), with the line ending a short-form
// directive ate unless it ended the source.
func i18nMacro(kwArgs py.Value, parserLen int) string {
	keys, values := dictItems(kwArgs)
	get := map[string]py.Value{}
	for i, k := range keys {
		name := str(k)
		if !inStrings(name, i18nParams[1:]) {
			raise(pyErr("TypeError", "I18n.__call__() got an unexpected keyword argument '"+name+"'"))
		}
		get[name] = values[i]
	}
	src := get["src"]
	short, ok := get["isShortForm"]
	if ok && truth(short) && intArg(get["endPos"]) < parserLen {
		return str(must(py.BinaryOp("Add", src, get["EOLCharsInShortForm"])))
	}
	return str(src)
}
