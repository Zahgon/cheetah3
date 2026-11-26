// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Template.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

// Package cheetah is Cheetah3, the template engine whose templates compile to
// Python: placeholders, directive arguments and code blocks are Python 3.12,
// and a compiled template is a Python class run with CPython's semantics.
package cheetah

import (
	"path/filepath"
	"regexp"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// AddModule makes a Python module importable under name, as a file name.py
// holding source in a directory on sys.path would be: templates import it
// with #import and #from, #extends and baseclass find classes in it, and
// Import returns it. Its code runs the first time it is imported. A module
// may import Cheetah's own modules (Cheetah.Template, Cheetah.Filters,
// Cheetah.ErrorCatchers, Cheetah.NameMapper) and the standard modules a
// template may import.
func AddModule(name, source string) error {
	return apiCall(func() { py.RegisterSource(name, modulePath(name), source) })
}

// modulePath is the file name.py in the working directory, which is first
// on sys.path.
func modulePath(name string) string {
	return filepath.Join(must(py.WorkingDir()), name+".py")
}

// codingLineRE finds the encoding a generated module declares on its
// second line.
var codingLineRE = regexp.MustCompile(`\A[^\n]*\n# -\*- coding: (\S+) -\*-`)

// AddTemplateModule compiles a template into a module importable under name
// whose template class is also called name, as the `cheetah compile` command
// writing name.py does: the module is the code of
// Template.compile(source, moduleName=name, className=name,
// compilerSettings=settings, returnAClass=False) in a directory on sys.path,
// so that `#extends name` and `#from name import name` find the class. nil
// settings is Unspecified. A template that fails to compile returns the error
// Template.compile raises.
func AddTemplateModule(name, source string, settings []Var) error {
	return apiCall(func() {
		kw := []py.Keyword{{Name: "moduleName", Value: py.String(name)}, {Name: "className", Value: py.String(name)},
			{Name: "returnAClass", Value: py.Bool(false)}}
		if settings != nil {
			kw = append(kw, py.Keyword{Name: "compilerSettings", Value: varsDict(settings)})
		}
		code := callKw(attr(classes().template, "compile"), []py.Value{py.String(source)}, kw...)
		data, _ := py.AsBytes(code)
		encoding := "utf-8"
		if m := codingLineRE.FindSubmatch(data); m != nil {
			encoding = string(m[1])
		}
		text, _, err := py.Decode(data, encoding, true)
		check(err)
		py.RegisterSource(name, modulePath(name), text)
	})
}

// Import is importlib.import_module(name).
func Import(name string) (Value, error) {
	var v py.Value
	err := apiCall(func() { v = must(py.ImportModule(name, "")) })
	return wrapResult(v, err)
}

// Attr is getattr(v, name).
func Attr(v Value, name string) (Value, error) {
	var r py.Value
	err := apiCall(func() { r = attr(unwrap(v), name) })
	return wrapResult(r, err)
}

// Str is str(v).
func Str(v Value) (string, error) {
	var s string
	err := apiCall(func() { s = str(unwrap(v)) })
	return s, err
}

// Repr is repr(v).
func Repr(v Value) (string, error) {
	var s string
	err := apiCall(func() { s = repr(unwrap(v)) })
	return s, err
}

// Options holds the keyword arguments of Template(...) and of a compiled
// template class's constructor. The zero value gives the original's defaults.
type Options struct {
	// SearchList is searchList, in order; nil is None.
	SearchList []Value
	// CompilerSettings is compilerSettings, a dict in this order; nil is
	// Unspecified.
	CompilerSettings []Var
	// Filter is filter: a str naming a class of FiltersLib, or a subclass of
	// Cheetah.Filters.Filter; nil is 'RawOrEncodedUnicode'.
	Filter Value
	// FiltersLib is filtersLib, a module; nil is Cheetah.Filters.
	FiltersLib Value
	// ErrorCatcher is errorCatcher: a str naming a class of
	// Cheetah.ErrorCatchers, or a subclass of
	// Cheetah.ErrorCatchers.ErrorCatcher; nil is None.
	ErrorCatcher Value
}

// keywords are the options as keyword arguments, the unset ones left out.
func (o Options) keywords() []py.Keyword {
	var kw []py.Keyword
	if o.SearchList != nil {
		items := make([]py.Value, len(o.SearchList))
		for i, v := range o.SearchList {
			items[i] = unwrap(v)
		}
		kw = append(kw, py.Keyword{Name: "searchList", Value: py.List(items...)})
	}
	if o.CompilerSettings != nil {
		kw = append(kw, py.Keyword{Name: "compilerSettings", Value: varsDict(o.CompilerSettings)})
	}
	for _, opt := range []struct {
		name string
		v    Value
	}{{"filter", o.Filter}, {"filtersLib", o.FiltersLib}, {"errorCatcher", o.ErrorCatcher}} {
		if opt.v != nil {
			kw = append(kw, py.Keyword{Name: opt.name, Value: unwrap(opt.v)})
		}
	}
	return kw
}

// Template is a template instance.
type Template struct {
	impl any
}

func (t *Template) obj() py.Value { return t.impl.(py.Value) }

// NewTemplate is Template(source, **options) of Cheetah.Template.
func NewTemplate(source string, opts Options) (*Template, error) {
	return newTemplate(func() py.Value {
		return callKw(classes().template, []py.Value{py.String(source)}, opts.keywords()...)
	})
}

// NewTemplateFile is Template(file=path, **options) of Cheetah.Template.
func NewTemplateFile(path string, opts Options) (*Template, error) {
	return newTemplate(func() py.Value {
		kw := append([]py.Keyword{{Name: "file", Value: py.String(path)}}, opts.keywords()...)
		return callKw(classes().template, nil, kw...)
	})
}

func newTemplate(make func() py.Value) (*Template, error) {
	var v py.Value
	if err := apiCall(func() { v = make() }); err != nil {
		return nil, err
	}
	return &Template{impl: v}, nil
}

// Render is str(t): the output of the template's main method.
func (t *Template) Render() (string, error) {
	var s string
	err := apiCall(func() { s = str(t.obj()) })
	return s, err
}

// Call is getattr(t, name)(*args, **kwargs), kwargs in order.
func (t *Template) Call(name string, args []Value, kwargs []Var) (Value, error) {
	var r py.Value
	err := apiCall(func() {
		a := make([]py.Value, len(args))
		for i, v := range args {
			a[i] = unwrap(v)
		}
		kw := make([]py.Keyword, len(kwargs))
		for i, v := range kwargs {
			kw[i] = py.Keyword{Name: v.Name, Value: unwrap(v.Value)}
		}
		r = must(py.Call(attr(t.obj(), name), a, kw))
	})
	return wrapResult(r, err)
}

// Value returns the template instance as a Python value, for a search list or
// an argument.
func (t *Template) Value() Value { return value{t.obj()} }

// CompileOptions holds the keyword arguments of Template.compile. The zero
// value gives the original's defaults.
type CompileOptions struct {
	// CompilerSettings is compilerSettings, a dict in this order; nil is
	// Unspecified.
	CompilerSettings []Var
	// ClassName is className; "" is Unspecified.
	ClassName string
	// MainMethodName is mainMethodName; "" is Unspecified.
	MainMethodName string
	// Baseclass is baseclass: a class, or a str naming one; nil is
	// Unspecified.
	Baseclass Value
}

func (o CompileOptions) keywords() []py.Keyword {
	var kw []py.Keyword
	if o.CompilerSettings != nil {
		kw = append(kw, py.Keyword{Name: "compilerSettings", Value: varsDict(o.CompilerSettings)})
	}
	if o.ClassName != "" {
		kw = append(kw, py.Keyword{Name: "className", Value: py.String(o.ClassName)})
	}
	if o.MainMethodName != "" {
		kw = append(kw, py.Keyword{Name: "mainMethodName", Value: py.String(o.MainMethodName)})
	}
	if o.Baseclass != nil {
		kw = append(kw, py.Keyword{Name: "baseclass", Value: unwrap(o.Baseclass)})
	}
	return kw
}

// Class is a template class, as Template.compile returns it.
type Class struct {
	impl any
}

func (c *Class) obj() py.Value { return c.impl.(py.Value) }

// Compile is Template.compile(source, **options) of Cheetah.Template.
func Compile(source string, opts CompileOptions) (*Class, error) {
	return compileClass(func() py.Value {
		return callKw(attr(classes().template, "compile"), []py.Value{py.String(source)}, opts.keywords()...)
	})
}

// CompileFile is Template.compile(file=path, **options) of Cheetah.Template.
func CompileFile(path string, opts CompileOptions) (*Class, error) {
	return compileClass(func() py.Value {
		kw := append([]py.Keyword{{Name: "file", Value: py.String(path)}}, opts.keywords()...)
		return callKw(attr(classes().template, "compile"), nil, kw...)
	})
}

func compileClass(make func() py.Value) (*Class, error) {
	var v py.Value
	if err := apiCall(func() { v = make() }); err != nil {
		return nil, err
	}
	return &Class{impl: v}, nil
}

// New is klass(**options): a new instance of the template class.
func (c *Class) New(opts Options) (*Template, error) {
	return newTemplate(func() py.Value { return callKw(c.obj(), nil, opts.keywords()...) })
}

// Value returns the class as a Python value, for a baseclass, a search list
// or an argument.
func (c *Class) Value() Value { return value{c.obj()} }
