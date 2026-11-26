// Ported from CPython 3.12 (Lib/types.py, Objects/namespaceobject.c, Objects/funcobject.c,
// Objects/classobject.c) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// The types module, which CPython writes in Python: the names of the types of the objects the
// interpreter makes, the dynamic class creation functions (new_class, resolve_bases,
// prepare_class), SimpleNamespace, and the constructors of the function and method types it
// exposes.

package py

func init() {
	classes["function"] = &classV{name: "function", base: objectClass, construct: newFunctionObject}
	classes["method"] = &classV{name: "method", base: objectClass, construct: newMethodObject}
	register("types", func(b *builder) {
		// types.py takes each type from an object of it (type(_f),
		// type(len), ...); these are the classes of the same objects, bound
		// in the order types.py binds them, which __all__ keeps.
		sys := mustImport(b, "sys")
		var appendMethod Value = none
		if b.err == nil {
			appendMethod, b.err = pyGetattr(newList(nil), "append")
		}
		bind := func(pairs ...any) {
			for i := 0; i < len(pairs); i += 2 {
				b.set(pairs[i].(string), pairs[i+1].(*classV))
			}
		}
		function := classOf(&funcV{})
		bind("FunctionType", function, "LambdaType", function, "CodeType", classOf(&codeV{}),
			"MappingProxyType", classOf(&mappingProxyV{}))
		ns := &namespaceType{}
		if cls, ok := b.cClass("SimpleNamespace", []Value{Builtin("object")}, simpleNamespaceMethods(ns)).(*classV); ok {
			ns.cls = cls
		}
		bind("GeneratorType", classOf(&genV{genCore: &genCore{kind: "generator"}}), "MethodType", classes["method"],
			"BuiltinFunctionType", classOf(Builtin("len")), "BuiltinMethodType", classOf(appendMethod),
			"ModuleType", classOf(sys), "TracebackType", classOf(&tracebackV{}), "FrameType", classOf(&frameObjV{}))
		b.pyfn("new_class", params([]string{"name", "bases", "kwds", "exec_body"}, newTuple(nil), none, none),
			newClassFn)
		b.pyfn("resolve_bases", params([]string{"bases"}), func(args []Value, _ []Keyword) (Value, error) {
			return resolveBases(args[0])
		})
		b.pyfn("prepare_class", params([]string{"name", "bases", "kwds"}, newTuple(nil), none),
			func(args []Value, kwargs []Keyword) (Value, error) {
				buf, err := ParseArgs("prepare_class", []string{"name", "bases", "kwds"}, 1, 3, args, kwargs)
				if err != nil {
					return nil, err
				}
				meta, ns, kw, err := prepareClass(buf[0], orDefault(buf[1], newTuple(nil)), buf[2])
				if err != nil {
					return nil, err
				}
				return newTuple([]Value{meta, ns, kw}), nil
			})
		bind("GenericAlias", genericAliasClass, "UnionType", unionClass, "EllipsisType", classOf(ellipsisV{}),
			"NoneType", classOf(none), "NotImplementedType", classOf(notImplementedV{}))
		if b.err == nil {
			keys, _ := dictPairs(ModuleDict(b.mod))
			var public []string
			for _, k := range keys {
				if name, ok := unsub(k).(strV); ok && (name == "" || name[0] != '_') {
					public = append(public, string(name))
				}
			}
			b.set("__all__", strList(public))
		}
	})
}

// newClassFn is types.new_class(name, bases=(), kwds=None, exec_body=None):
// a class made as a class statement makes it, the body run by exec_body.
func newClassFn(args []Value, kwargs []Keyword) (Value, error) {
	buf, err := ParseArgs("new_class", []string{"name", "bases", "kwds", "exec_body"}, 1, 4, args, kwargs)
	if err != nil {
		return nil, err
	}
	name, bases := buf[0], orDefault(buf[1], newTuple(nil))
	resolved, err := resolveBases(bases)
	if err != nil {
		return nil, err
	}
	meta, ns, kw, err := prepareClass(name, resolved, buf[2])
	if err != nil {
		return nil, err
	}
	if body := buf[3]; body != nil && !isNoneV(body) {
		if _, err := call(body, ns); err != nil {
			return nil, err
		}
	}
	if !sameObject(resolved, bases) {
		if err := pySetitem(ns, strV("__orig_bases__"), bases); err != nil {
			return nil, err
		}
	}
	cls, err := callValue(nil, meta, []Value{name, resolved, ns}, kw)
	if err != nil {
		return nil, err
	}
	// type.__new__ takes __module__ from the globals of its caller, which is
	// new_class in types.py; a Python metaclass calls it from its own code.
	if k, ok := cls.(*classV); ok && meta == Value(classes["type"]) {
		if _, has := k.dict.getStr("__module__"); !has {
			k.dict.setStr("__module__", strV("types"))
		}
	}
	return cls, nil
}

// resolveBases is types.resolve_bases(bases): each base that is not a class
// but has __mro_entries__ replaced by the tuple that method returns (PEP
// 560); bases itself when there is none.
func resolveBases(bases Value) (Value, error) {
	items, err := toSlice(bases)
	if err != nil {
		return nil, err
	}
	var resolved []Value
	updated := false
	for _, base := range items {
		if _, isClass := base.(*classV); !isClass {
			entries, err := getattrOpt(base, "__mro_entries__")
			if err != nil {
				return nil, err
			}
			if entries != nil {
				r, err := call(entries, bases)
				if err != nil {
					return nil, err
				}
				t, ok := r.(*tupleV)
				if !ok {
					return nil, typeErr("__mro_entries__ must return a tuple")
				}
				resolved = append(resolved, t.items...)
				updated = true
				continue
			}
		}
		resolved = append(resolved, base)
	}
	if !updated {
		return bases, nil
	}
	return newTuple(resolved), nil
}

// prepareClass is types.prepare_class(name, bases, kwds): the metaclass
// (kwds' 'metaclass', else the class of the first base, else type, made
// the most derived one of the bases' metaclasses), the namespace its
// __prepare__ returns, and the keywords left for it.
func prepareClass(name, bases, kwds Value) (meta, ns Value, kw *dictV, err error) {
	kw = newDict()
	if kwds != nil && !isNoneV(kwds) {
		d, err := callValue(nil, Builtin("dict"), []Value{kwds}, nil)
		if err != nil {
			return nil, nil, nil, err
		}
		kw = d.(*dictV)
	}
	items, err := toSlice(bases)
	if err != nil {
		return nil, nil, nil, err
	}
	if m, ok, err := kw.pop(strV("metaclass")); err != nil {
		return nil, nil, nil, err
	} else if ok {
		meta = m
	} else if len(items) > 0 {
		meta = classOf(items[0])
	} else {
		meta = classes["type"]
	}
	if k, ok := meta.(*classV); ok {
		if meta, err = calculateMeta(k, items); err != nil {
			return nil, nil, nil, err
		}
	}
	prepare, err := getattrOpt(meta, "__prepare__")
	if err != nil {
		return nil, nil, nil, err
	}
	if prepare == nil {
		return meta, newDict(), kw, nil
	}
	if ns, err = callValue(nil, prepare, []Value{name, bases}, kw); err != nil {
		return nil, nil, nil, err
	}
	return meta, ns, kw, nil
}

// namespaceType is types.SimpleNamespace, once made, and the namespaces
// whose repr is being computed (Py_ReprEnter's list for them).
type namespaceType struct {
	cls      *classV
	printing []Value
}

// simpleNamespaceMethods are types.SimpleNamespace's, as namespaceobject.c
// defines them: keyword arguments become attributes, the repr lists them
// (as "namespace(...)" for one being printed already), and two namespaces
// are equal when their attributes are.
func simpleNamespaceMethods(t *namespaceType) *methods {
	ms := &methods{}
	ms.method("__init__", func(args []Value, kwargs []Keyword) (Value, error) {
		if len(args) > 1 {
			return nil, typeErr("no positional arguments expected")
		}
		d, err := namespaceDict(args[0])
		if err != nil {
			return nil, err
		}
		for _, k := range kwargs {
			d.setStr(k.Name, k.Value)
		}
		return none, nil
	})
	ms.method("__repr__", func(args []Value, _ []Keyword) (Value, error) {
		self := args[0]
		name := classOf(self).name
		if classOf(self) == t.cls {
			name = "namespace"
		}
		for _, p := range t.printing {
			if p == self {
				return strV(name + "(...)"), nil
			}
		}
		d, err := namespaceDict(self)
		if err != nil {
			return nil, err
		}
		t.printing = append(t.printing, self)
		defer func() { t.printing = t.printing[:len(t.printing)-1] }()
		var b []byte
		b = append(b, name...)
		b = append(b, '(')
		first := true
		for i, k := range d.keys {
			key, ok := unsub(k).(strV)
			if !ok || key == "" {
				continue
			}
			r, err := pyRepr(d.vals[i])
			if err != nil {
				return nil, err
			}
			if !first {
				b = append(b, ", "...)
			}
			first = false
			b = append(b, key...)
			b = append(b, '=')
			b = append(b, r...)
		}
		return strV(append(b, ')')), nil
	})
	compare := func(eq bool) fn {
		return func(args []Value, _ []Keyword) (Value, error) {
			if !classOf(args[0]).subclassOf(t.cls) || !classOf(args[1]).subclassOf(t.cls) {
				return notImplementedV{}, nil
			}
			a, err := namespaceDict(args[0])
			if err != nil {
				return nil, err
			}
			b, err := namespaceDict(args[1])
			if err != nil {
				return nil, err
			}
			op := "NotEq"
			if eq {
				op = "Eq"
			}
			return compareOp(op, a, b)
		}
	}
	ms.method("__eq__", compare(true))
	ms.method("__ne__", compare(false))
	ms.method("__reduce__", func(args []Value, _ []Keyword) (Value, error) {
		d, err := namespaceDict(args[0])
		if err != nil {
			return nil, err
		}
		return newTuple([]Value{classOf(args[0]), newTuple(nil), d}), nil
	})
	return ms
}

// namespaceDict is the attribute dict of a SimpleNamespace.
func namespaceDict(self Value) (*dictV, error) {
	if x, ok := self.(*instV); ok && x.dict != nil {
		return x.dict, nil
	}
	return nil, typeErr("descriptor '__init__' for 'types.SimpleNamespace' objects doesn't apply to a '%s' object",
		typeName(self))
}

// newFunctionObject is function(code, globals, name=None, argdefs=None,
// closure=None).
func newFunctionObject(c *callCtx, args []Value, kw *dictV) (Value, error) {
	buf, err := methodsArgsKwRequired("function", []string{"code", "globals", "name", "argdefs", "closure"}, 2, 5,
		args, kw)
	if err != nil {
		return nil, err
	}
	code, ok := buf[0].(*codeV)
	if !ok {
		return nil, typeErr("function() argument 'code' must be code, not %s", typeName(buf[0]))
	}
	for i := 2; i < 5; i++ {
		if buf[i] == nil {
			buf[i] = none
		}
	}
	fn, err := FunctionType(code.public(), buf[1], buf[2], buf[3], buf[4])
	if err != nil {
		return nil, fromGoError(err)
	}
	return fn, nil
}

// newMethodObject is method(function, instance), a bound method.
func newMethodObject(c *callCtx, args []Value, kw *dictV) (Value, error) {
	if err := noKw("method", kw); err != nil {
		return nil, err
	}
	if err := methodsCheckPositional("method", len(args), 2, 2); err != nil {
		return nil, err
	}
	if !isCallable(args[0]) {
		return nil, typeErr("first argument must be callable")
	}
	if isNoneV(args[1]) {
		return nil, typeErr("instance must not be None")
	}
	return &methodV{fn: args[0], self: args[1]}, nil
}
