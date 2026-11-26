// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/*.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// The helpers Cheetah's classes written in Go are built with: a class is a
// namespace dict of functions binding their arguments as the original defs
// do, made into a class with py.NewClass.

// fn describes a def: its parameters (a trailing "=" marks the start of the
// parameters with defaults, given in defaults), *args and **kwargs names.
type fn struct {
	name     string
	params   []string
	defaults []py.Value
	varArgs  string
	varKw    string
	kwOnly   []string
	kwDefs   map[string]py.Value
}

// pyDef makes the Python function for d, with qualname qual and module mod;
// body receives the bound arguments in parameter order and may raise.
func pyDef(mod, qual string, d fn, body func(a []py.Value) py.Value) py.Value {
	spec := py.FuncSpec{Name: d.name, Qualname: qual, Module: mod, Params: d.params, Defaults: d.defaults,
		VarArgs: d.varArgs, VarKw: d.varKw, KwOnly: d.kwOnly, KwDefaults: d.kwDefs}
	return py.NewFunction(spec, func(bound []py.Value) (v py.Value, err error) {
		defer catch(&err)
		v = body(bound)
		if v == nil {
			v = py.None()
		}
		return v, nil
	})
}

// classNS builds a class namespace: __module__, __qualname__ and the
// methods, which are named "Class.method" as qualnames.
type classNS struct {
	mod, name string
	ns        py.Value
}

func newClassNS(mod, name string) *classNS {
	c := &classNS{mod: mod, name: name, ns: py.EmptyDict()}
	c.set("__module__", py.String(mod))
	c.set("__qualname__", py.String(name))
	return c
}

func (c *classNS) set(name string, v py.Value) { check(py.SetItem(c.ns, py.String(name), v)) }

// def adds a method.
func (c *classNS) def(d fn, body func(a []py.Value) py.Value) {
	c.set(d.name, pyDef(c.mod, c.name+"."+d.name, d, body))
}

// classmethod adds a classmethod.
func (c *classNS) classmethod(d fn, body func(a []py.Value) py.Value) {
	f := pyDef(c.mod, c.name+"."+d.name, d, body)
	c.set(d.name, must(py.Call(py.Builtin("classmethod"), []py.Value{f}, nil)))
}

// build makes the class.
func (c *classNS) build(bases ...py.Value) py.Value {
	return must(py.NewClass(c.name, bases, c.ns))
}

// attr is getattr(v, name), raising.
func attr(v py.Value, name string) py.Value { return must(py.GetAttr(v, name)) }

// setAttr is setattr(v, name, x), raising.
func setAttr(v py.Value, name string, x py.Value) { check(py.SetAttr(v, name, x)) }

// call is v(*args), raising.
func call(v py.Value, args ...py.Value) py.Value { return must(py.Call(v, args, nil)) }

// callKw is v(*args, **kwargs), raising.
func callKw(v py.Value, args []py.Value, kwargs ...py.Keyword) py.Value {
	return must(py.Call(v, args, kwargs))
}

// callMethod is v.name(*args), raising.
func callMethod(v py.Value, name string, args ...py.Value) py.Value {
	return must(py.CallMethod(v, name, args...))
}

// dictItems is the keys and values of d.items(), in iteration order: the
// entries of a dict, or the pairs the items method of another mapping
// returns.
func dictItems(d py.Value) (keys, values []py.Value) {
	if k, v, ok := py.DictItems(d); ok {
		return k, v
	}
	for _, item := range must(py.ToList(callMethod(d, "items"))) {
		pair := must(py.Unpack(item, 2))
		keys, values = append(keys, pair[0]), append(values, pair[1])
	}
	return keys, values
}

// truth is bool(v), raising.
func truth(v py.Value) bool { return must(py.Truth(v)) }

// str is str(v), raising.
func str(v py.Value) string { return must(py.Str(v)) }

// repr is repr(v), raising.
func repr(v py.Value) string { return must(py.Repr(v)) }

// isInstance is isinstance(v, cls), raising.
func isInstance(v, cls py.Value) bool { return must(py.IsInstance(v, cls)) }

// hasAttr is hasattr(v, name), raising what hasattr does not swallow.
func hasAttr(v py.Value, name string) bool { return must(py.HasAttr(v, name)) }

// intArg is the int a value holds, raising TypeError for other values.
func intArg(v py.Value) int {
	i, ok := py.AsInt(v)
	if !ok || !i.IsInt64() {
		raise(pyErr("TypeError", "'"+py.TypeName(v)+"' object cannot be interpreted as an integer"))
	}
	return int(i.Int64())
}

// pyStrOrNone is s, or None for "".
func pyStrOrNone(s string) py.Value {
	if s == "" {
		return py.None()
	}
	return py.String(s)
}
