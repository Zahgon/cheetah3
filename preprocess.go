// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Template.py, Cheetah/Utils/WebInputMixin.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// Template's preprocessors (TemplatePreprocessor and the normalisation of
// the preprocessors argument) and its webInput method.

func makeTemplatePreprocessorClass() py.Value {
	c := newClassNS(templateModule, "TemplatePreprocessor")
	c.def(fn{name: "__init__", params: []string{"self", "settings"}}, func(a []py.Value) py.Value {
		setAttr(a[0], "_settings", a[1])
		return nil
	})
	c.def(fn{name: "preprocess", params: []string{"self", "source", "file"}}, func(a []py.Value) py.Value {
		settings := attr(a[0], "_settings")
		source, file := a[1], a[2]
		if !truth(source) {
			if isStr(file) {
				source = py.String(must(py.ReadTextFile(str(file), "")))
			} else if hasAttr(file, "read") {
				source = callMethod(file, "read")
			}
			file = py.None()
		}
		api := attr(settings, "templateAPIClass")
		kwargs := []py.Keyword{{Name: "source", Value: source}, {Name: "file", Value: file}}
		for _, name := range compileParams {
			if name == "klass" || name == "source" || name == "file" {
				continue
			}
			if hasAttr(settings, name) {
				kwargs = append(kwargs, py.Keyword{Name: name, Value: attr(settings, name)})
			}
		}
		klass := callKw(attr(api, "compile"), nil, kwargs...)
		init := attr(settings, "templateInitArgs")
		instance := must(py.Call(klass, nil, kwItems(init)))
		out := call(attr(settings, "outputTransformer"), instance)
		return py.Tuple(out, py.None())
	})
	return c.build(py.Builtin("object"))
}

// normalizePreprocessorArg is Template._normalizePreprocessorArg.
func normalizePreprocessorArg(a []py.Value) py.Value {
	klass, arg := a[0], a[1]
	if hasAttr(arg, "preprocess") {
		return arg
	}
	if py.IsCallable(arg) {
		w := newClassNS(templateModule, "WrapperPreprocessor")
		w.def(fn{name: "preprocess", params: []string{"self", "source", "file"}}, func(b []py.Value) py.Value {
			return call(arg, b[1], b[2])
		})
		return call(w.build(py.Builtin("object")))
	}
	s := newClassNS(templateModule, "Settings")
	s.set("placeholderToken", py.None())
	s.set("directiveToken", py.None())
	settings := call(s.build(py.Builtin("object")))
	switch {
	case isStr(arg) || isInstance(arg, py.Tuple(py.Builtin("list"), py.Builtin("tuple"))):
		setAttr(settings, "tokens", arg)
	case isInstance(arg, py.Builtin("dict")):
		keys, values := dictItems(arg)
		for i, k := range keys {
			setAttr(settings, str(k), values[i])
		}
	default:
		settings = arg
	}
	settings = callMethod(klass, "_normalizePreprocessorSettings", settings)
	return call(attr(klass, "_CHEETAH_defaultPreprocessorClass"), settings)
}

// normalizePreprocessorSettings is Template._normalizePreprocessorSettings.
func normalizePreprocessorSettings(a []py.Value) py.Value {
	klass, settings := a[0], a[1]
	setAttr(settings, "keepRefToGeneratedCode", py.Bool(true))
	if hasAttr(settings, "tokens") {
		tokens := attr(settings, "tokens")
		switch {
		case isStr(tokens):
			tokens = callMethod(tokens, "split")
		case isInstance(tokens, py.Tuple(py.Builtin("list"), py.Builtin("tuple"))):
		default:
			raise(newCheetahError(classes().preprocessError, py.String("invalid tokens argument: "+repr(tokens))))
		}
		pair := must(py.Unpack(tokens, 2))
		setAttr(settings, "placeholderToken", pair[0])
		setAttr(settings, "directiveToken", pair[1])
	}
	opt := func(name string) py.Value { return must(py.GetAttrDefault(settings, name, py.None())) }
	if !truth(opt("compilerSettings")) && !truth(opt("placeholderToken")) {
		raise(pyErr("TypeError", `Preprocessor requires either a "tokens" or a "compilerSettings" arg. Neither was provided.`))
	}
	if !hasAttr(settings, "templateInitArgs") {
		setAttr(settings, "templateInitArgs", py.EmptyDict())
	}
	init := attr(settings, "templateInitArgs")
	if !must(py.Contains(init, py.String("searchList"))) {
		if !hasAttr(settings, "searchList") && hasAttr(settings, "namespaces") {
			setAttr(settings, "searchList", attr(settings, "namespaces"))
		} else if !hasAttr(settings, "searchList") {
			setAttr(settings, "searchList", py.List())
		}
		check(py.SetItem(init, py.String("searchList"), attr(settings, "searchList")))
	}
	sl := must(py.GetItem(init, py.String("searchList")))
	if !isInstance(sl, py.Tuple(py.Builtin("list"), py.Builtin("tuple"))) {
		sl = py.List(sl)
	}
	check(py.SetItem(init, py.String("searchList"), sl))
	if !hasAttr(settings, "outputTransformer") {
		setAttr(settings, "outputTransformer", py.Builtin("str"))
	}
	if !hasAttr(settings, "templateAPIClass") {
		ns := newClassNS(templateModule, "PreprocessTemplateAPIClass")
		setAttr(settings, "templateAPIClass", ns.build(klass))
	}
	if !hasAttr(settings, "compilerSettings") {
		setAttr(settings, "compilerSettings", py.EmptyDict())
	}
	updateSettingsWithPreprocessTokens(attr(settings, "compilerSettings"), attr(settings, "placeholderToken"),
		attr(settings, "directiveToken"))
	return settings
}

// useOrRaise is Utils.Misc.useOrRaise: thing raised when it is an
// exception class, returned otherwise.
func useOrRaise(thing py.Value, msg string) py.Value {
	if isInstance(thing, py.Builtin("type")) && must(py.IsSubclass(thing, py.Builtin("Exception"))) {
		raise(py.RaiseValue(call(thing, py.String(msg))))
	}
	return thing
}

// webInput is Template.webInput for a template run as a CGI script: the
// fields of the QUERY_STRING environment variable (the original's
// parse_qs branch); cookies and session variables raise as without Webware.
func webInput(a []py.Value) py.Value {
	self, names, namesMulti := a[0], a[1], a[2]
	src := strings.ToLower(str(a[4]))
	isCgi := !truth(attr(self, "_CHEETAH__isControlledByWebKit"))
	var form map[string][]string
	switch {
	case isCgi && (src == "f" || src == "v"):
		form = parseQS(os.Getenv("QUERY_STRING"))
	case isCgi && src == "c":
		raise(pyErr("RuntimeError", "can't get cookies from a CGI script"))
	case isCgi && src == "s":
		raise(pyErr("RuntimeError", "can't get session variables from a CGI script"))
	case src == "f" || src == "c" || src == "v" || src == "s":
		raise(pyErr("AttributeError", "'"+py.TypeName(self)+"' object has no attribute 'request'"))
	default:
		raise(pyErr("TypeError", "arg 'src' invalid"))
	}
	type converter struct {
		name          string
		fn            py.Value
		def, badValue py.Value
	}
	converters := map[string]converter{
		"":      {"string", nil, a[3], a[3]},
		"int":   {"int", py.Builtin("int"), a[5], a[7]},
		"float": {"float", py.Builtin("float"), a[6], a[8]},
	}
	lookup := func(name string, multi bool) (string, py.Value) {
		long, short, ext := name, name, ""
		if colon := strings.Index(name, ":"); colon != -1 {
			short, ext = name[:colon], name[colon+1:]
		}
		values := form[long]
		if long != short && len(values) == 0 {
			values = form[short]
		}
		conv, ok := converters[ext]
		if !ok {
			raise(pyErr("TypeError", "'"+ext+"' is not a valid converter name in '"+long+"'"))
		}
		items := make([]py.Value, len(values))
		for i, v := range values {
			items[i] = py.String(v)
			if conv.fn != nil {
				r, err := py.Call(conv.fn, []py.Value{items[i]}, nil)
				if err != nil && (py.ErrorIs(err, "TypeError") || py.ErrorIs(err, "ValueError")) {
					r = useOrRaise(conv.badValue, conv.name+" '"+v+"' contains invalid characters")
				} else {
					check(err)
				}
				items[i] = r
			}
		}
		if multi {
			return short, py.List(items...)
		}
		if len(items) == 0 {
			return short, useOrRaise(conv.def, "")
		}
		return short, items[0]
	}
	dic := py.EmptyDict()
	for _, group := range []struct {
		names py.Value
		multi bool
	}{{names, false}, {namesMulti, true}} {
		check(py.ForEach(group.names, func(n py.Value) error {
			return guard(func() {
				k, v := lookup(str(n), group.multi)
				check(py.SetItem(dic, py.String(k), v))
			})
		}))
	}
	// With debug set the original prints the values to standard output,
	// which is no part of a template's output.
	callMethod(callMethod(self, "searchList"), "insert", py.Int(0), dic)
	return dic
}

// parseQS is urllib.parse.parse_qs(qs) with its defaults: the fields of the
// query string between '&'s, a field without '=' or with an empty value left
// out, names and values unquoted by unquotePlus.
func parseQS(qs string) map[string][]string {
	form := map[string][]string{}
	for _, field := range strings.Split(qs, "&") {
		name, value, ok := strings.Cut(field, "=")
		if !ok || value == "" {
			continue
		}
		name, value = unquotePlus(name), unquotePlus(value)
		form[name] = append(form[name], value)
	}
	return form
}

// unquotePlus is urllib.parse.unquote(s.replace('+', ' ')): each run of
// ASCII characters has its %XX escapes (two hex digits) decoded to bytes,
// which are read as UTF-8 with errors="replace"; a '%' not followed by two
// hex digits stays as it is.
func unquotePlus(s string) string {
	s = strings.ReplaceAll(s, "+", " ")
	if !strings.Contains(s, "%") {
		return s
	}
	var out strings.Builder
	for len(s) > 0 {
		n := 0
		for n < len(s) && s[n] < utf8.RuneSelf {
			n++
		}
		if n == 0 {
			_, size := utf8.DecodeRuneInString(s)
			out.WriteString(s[:size])
			s = s[size:]
			continue
		}
		out.WriteString(decodeEscapes(s[:n]))
		s = s[n:]
	}
	return out.String()
}

// decodeEscapes is unquote_to_bytes(run).decode('utf-8', 'replace') for a run
// of ASCII characters.
func decodeEscapes(run string) string {
	if !strings.Contains(run, "%") {
		return run
	}
	var b []byte
	for i := 0; i < len(run); i++ {
		// A "%" not followed by two hex digits is kept as it is.
		if run[i] == '%' && i+2 < len(run) {
			if v, err := strconv.ParseUint(run[i+1:i+3], 16, 8); err == nil {
				b = append(b, byte(v))
				i += 2
				continue
			}
		}
		b = append(b, run[i])
	}
	return str(callMethod(py.Bytes(b), "decode", py.String("utf-8"), py.String("replace")))
}
