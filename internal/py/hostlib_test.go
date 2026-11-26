// Ported from CPython 3.12 to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0

package py

import (
	"sort"
	"sync"
)

// The module hostlib, written in Go with the public interface of the package as a program
// building on it would: classes Python code subclasses, functions reading the frame that calls
// them, and modules made and run from Go. The recorded cases ran on a Python module of the
// same interface under CPython.

var registerHostlib sync.Once

// hostArgs checks the number of positional arguments of a host function.
func hostArgs(name string, args []Value, min, max int) error {
	return CheckPositional(name, len(args), min, max)
}

// hostKwDict is a dict of keyword arguments.
func hostKwDict(kwargs []Keyword) Value {
	names := make([]string, len(kwargs))
	vals := make([]Value, len(kwargs))
	for i, k := range kwargs {
		names[i], vals[i] = k.Name, k.Value
	}
	return StrDict(names, vals)
}

func installHostlib() {
	registerHostlib.Do(func() { RegisterModuleInit("hostlib", initHostlib) })
}

func initHostlib(m Value) error {
	set := func(name string, v Value) error { return SetAttr(m, name, v) }
	notFound, err := NewClass("NotFound", []Value{Builtin("LookupError")},
		StrDict([]string{"__module__", "__qualname__"}, []Value{String("hostlib"), String("NotFound")}))
	if err != nil {
		return err
	}
	if err := set("NotFound", notFound); err != nil {
		return err
	}
	var base Value
	method := func(name string, fn func(args []Value, kwargs []Keyword) (Value, error)) Value {
		return FuncQual(name, "Base."+name, "hostlib", fn)
	}
	// wrap is a descriptor (classmethod or staticmethod) of a method; the
	// first error stops the module's import.
	var wrapErr error
	wrap := func(desc, name string, fn func(args []Value, kwargs []Keyword) (Value, error)) Value {
		d, err := Call(Builtin(desc), []Value{method(name, fn)}, nil)
		if err != nil && wrapErr == nil {
			wrapErr = err
		}
		return d
	}
	classmethod := func(name string, fn func(args []Value, kwargs []Keyword) (Value, error)) Value {
		return wrap("classmethod", name, fn)
	}
	required := Tuple(String("describe"), String("render"), String("lookup"))
	names := []string{"__module__", "__qualname__", "__doc__", "kind", "_required"}
	vals := []Value{String("hostlib"), String("Base"), String("Base of the host classes."), String("base"), required}
	add := func(name string, v Value) {
		names = append(names, name)
		vals = append(vals, v)
	}
	add("__init__", method("__init__", func(args []Value, kwargs []Keyword) (Value, error) {
		self := args[0]
		if err := SetAttr(self, "args", Tuple(args[1:]...)); err != nil {
			return nil, err
		}
		if err := SetAttr(self, "opts", hostKwDict(kwargs)); err != nil {
			return nil, err
		}
		return nil, SetAttr(self, "initialized", Bool(true))
	}))
	add("render", method("render", func(args []Value, kwargs []Keyword) (Value, error) {
		if err := ArgsNone("render", args[1:], kwargs); err != nil {
			return nil, err
		}
		body, err := CallMethod(args[0], "body")
		if err != nil {
			return nil, err
		}
		s, err := Str(body)
		if err != nil {
			return nil, err
		}
		return String("[" + s + "]"), nil
	}))
	add("body", method("body", func(args []Value, kwargs []Keyword) (Value, error) {
		return String("base body"), nil
	}))
	add("describe", method("describe", func(args []Value, kwargs []Keyword) (Value, error) {
		a, err := GetAttr(args[0], "args")
		if err != nil {
			return nil, err
		}
		items, _ := SeqItems(a)
		text := ClassName(TypeOf(args[0])) + "("
		for i, it := range items {
			r, err := Repr(it)
			if err != nil {
				return nil, err
			}
			if i > 0 {
				text += ", "
			}
			text += r
		}
		return String(text + ")"), nil
	}))
	add("lookup", NewFunction(FuncSpec{Name: "lookup", Qualname: "Base.lookup", Module: "hostlib",
		Params: []string{"self", "name", "default"}, Defaults: []Value{None()}}, func(bound []Value) (Value, error) {
		name, ok := AsString(bound[1])
		if !ok {
			return nil, Raise("TypeError", String("attribute name must be string, not '"+TypeName(bound[1])+"'"))
		}
		return GetAttrDefault(bound[0], name, bound[2])
	}))
	add("become", method("become", func(args []Value, kwargs []Keyword) (Value, error) {
		if err := hostArgs("become", args, 2, 2); err != nil {
			return nil, err
		}
		if err := SetAttr(args[0], "__class__", args[1]); err != nil {
			return nil, err
		}
		return CallMethod(args[1], "__init__", args[0])
	}))
	add("run_filter", method("run_filter", func(args []Value, kwargs []Keyword) (Value, error) {
		if err := hostArgs("run_filter", args, 2, 2); err != nil {
			return nil, err
		}
		return CallMethodKw(args[0], "filter", args[1:], kwargs)
	}))
	add("make", classmethod("make", func(args []Value, kwargs []Keyword) (Value, error) {
		return Call(args[0], args[1:], kwargs)
	}))
	add("plumb", classmethod("plumb", func(args []Value, kwargs []Keyword) (Value, error) {
		if err := hostArgs("plumb", args, 2, 2); err != nil {
			return nil, err
		}
		cls, klass := args[0], args[1]
		req, err := GetAttr(cls, "_required")
		if err != nil {
			return nil, err
		}
		err = ForEach(req, func(item Value) error {
			name, _ := AsString(item)
			has, err := HasAttr(klass, name)
			if err != nil || has {
				return err
			}
			fn, err := GetAttr(base, name)
			if err != nil {
				return err
			}
			return SetAttr(klass, name, fn)
		})
		if err != nil {
			return nil, err
		}
		has, err := HasAttr(klass, "__str__")
		if err != nil {
			return nil, err
		}
		if has {
			own, err := GetAttr(klass, "__str__")
			if err != nil {
				return nil, err
			}
			objStr, err := GetAttr(Builtin("object"), "__str__")
			if err != nil {
				return nil, err
			}
			if has, err = Equal(own, objStr); err != nil {
				return nil, err
			}
			has = !has
		}
		if has {
			return nil, nil
		}
		return nil, SetAttr(klass, "__str__", FuncQual("__str__", "Base.plumb.<locals>.__str__", "hostlib",
			func(args []Value, kwargs []Keyword) (Value, error) {
				return CallMethod(args[0], "render")
			}))
	}))
	add("double", wrap("staticmethod", "double", func(args []Value, kwargs []Keyword) (Value, error) {
		if err := hostArgs("double", args, 1, 1); err != nil {
			return nil, err
		}
		return BinaryOp("Mult", args[0], Int(2))
	}))
	if wrapErr != nil {
		return wrapErr
	}
	base, err = NewClass("Base", []Value{Builtin("object")}, StrDict(names, vals))
	if err != nil {
		return err
	}
	if err := set("Base", base); err != nil {
		return err
	}
	filter, err := NewClass("Filter", nil, StrDict(
		[]string{"__module__", "__qualname__", "__init__", "filter"},
		[]Value{String("hostlib"), String("Filter"),
			FuncQual("__init__", "Filter.__init__", "hostlib", func(args []Value, kwargs []Keyword) (Value, error) {
				buf, err := ParseArgs("__init__", []string{"self", "owner"}, 1, 2, args, kwargs)
				if err != nil {
					return nil, err
				}
				owner := buf[1]
				if owner == nil {
					owner = None()
				}
				return nil, SetAttr(buf[0], "owner", owner)
			}),
			FuncQual("filter", "Filter.filter", "hostlib", func(args []Value, kwargs []Keyword) (Value, error) {
				if err := hostArgs("filter", args, 2, 2); err != nil {
					return nil, err
				}
				if IsNone(args[1]) {
					return String(""), nil
				}
				s, err := Str(args[1])
				return String(s), err
			})}))
	if err != nil {
		return err
	}
	if err := set("Filter", filter); err != nil {
		return err
	}
	fns := map[string]func(args []Value, kwargs []Keyword) (Value, error){
		"apply_filter": func(args []Value, kwargs []Keyword) (Value, error) {
			if err := hostArgs("apply_filter", args, 3, 3); err != nil {
				return nil, err
			}
			f, err := Call(args[0], args[1:2], nil)
			if err != nil {
				return nil, err
			}
			return CallMethodKw(f, "filter", args[2:3], kwargs)
		},
		"find": func(args []Value, kwargs []Keyword) (Value, error) {
			if err := hostArgs("find", args, 2, 2); err != nil {
				return nil, err
			}
			name, _ := AsString(args[1])
			frame := CallerFrame()
			if v, ok := DictGet(frame.Locals(), name); ok {
				return v, nil
			}
			var found Value
			err := ForEach(args[0], func(ns Value) error {
				if found != nil {
					return nil
				}
				if IsDict(ns) {
					has, err := Contains(ns, args[1])
					if err != nil || !has {
						return err
					}
					found, err = GetItem(ns, args[1])
					return err
				}
				v, err := GetAttrDefault(ns, name, nil)
				found = v
				return err
			})
			if err != nil || found != nil {
				return found, err
			}
			for _, ns := range []Value{frame.Globals(), frame.Builtins()} {
				if v, ok := DictGet(ns, name); ok {
					return v, nil
				}
			}
			exc, err := Call(notFound, []Value{String("cannot find '" + name + "'")}, nil)
			if err != nil {
				return nil, err
			}
			return nil, RaiseValue(exc)
		},
		"caller_names": func(args []Value, kwargs []Keyword) (Value, error) {
			frame := CallerFrame()
			keys, _, _ := DictItems(frame.Locals())
			names := make([]string, len(keys))
			for i, k := range keys {
				names[i], _ = AsString(k)
			}
			sort.Strings(names)
			out := make([]Value, len(names))
			for i, n := range names {
				out[i] = String(n)
			}
			g, ok := DictGet(frame.Globals(), "__name__")
			if !ok {
				g = None()
			}
			return Tuple(List(out...), g), nil
		},
		"call_back": func(args []Value, kwargs []Keyword) (Value, error) {
			if err := hostArgs("call_back", args[:1], 1, 1); err != nil {
				return nil, err
			}
			return Call(args[0], args[1:], kwargs)
		},
		"mapping_check": func(args []Value, kwargs []Keyword) (Value, error) {
			return Bool(MappingCheck(args[0])), nil
		},
		"mapping_has_key": func(args []Value, kwargs []Keyword) (Value, error) {
			key, _ := AsString(args[1])
			return Bool(MappingHasKey(args[0], key)), nil
		},
		"has_attr_string": func(args []Value, kwargs []Keyword) (Value, error) {
			name, _ := AsString(args[1])
			return Bool(HasAttrString(args[0], name)), nil
		},
		"tp_name": func(args []Value, kwargs []Keyword) (Value, error) {
			return String(TpName(args[0])), nil
		},
		"read_file_text": func(args []Value, kwargs []Keyword) (Value, error) {
			buf, err := ParseArgs("read_file_text", []string{"path", "encoding"}, 1, 2, args, kwargs)
			if err != nil {
				return nil, err
			}
			path, _ := AsString(buf[0])
			enc := ""
			if buf[1] != nil {
				enc, _ = AsString(buf[1])
			}
			text, err := ReadTextFile(path, enc)
			return String(text), err
		},
		"new_module": func(args []Value, kwargs []Keyword) (Value, error) {
			if err := hostArgs("new_module", args, 2, 2); err != nil {
				return nil, err
			}
			name, _ := AsString(args[0])
			src, _ := AsString(args[1])
			mod := NewModule(name)
			if err := SetAttr(mod, "__file__", String(name+".py")); err != nil {
				return nil, err
			}
			code, err := Compile(src, name+".py", "exec")
			if err != nil {
				return nil, err
			}
			return mod, code.Exec(ModuleDict(mod))
		},
	}
	fnames := make([]string, 0, len(fns))
	for n := range fns {
		fnames = append(fnames, n)
	}
	sort.Strings(fnames)
	for _, n := range fnames {
		if err := set(n, FuncQual(n, n, "hostlib", fns[n])); err != nil {
			return err
		}
	}
	return nil
}
