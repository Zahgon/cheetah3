// Ported from CPython 3.12 to Go, 2026-11-25.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// What the standard modules written in Go share (math, re, string, itertools, functools,
// operator, collections and json): each registers itself with RegisterModule and builds its
// functions and classes with these helpers, to behave as CPython 3.12's: the same results, reprs,
// argument handling and exception messages.

package py

import (
	"fmt"
)

// fn is a builtin function of a module.
type fn = func(args []Value, kwargs []Keyword) (Value, error)

// raise returns the builtin exception class(msg).
func raise(class, format string, a ...any) error {
	if len(a) > 0 {
		format = fmt.Sprintf(format, a...)
	}
	return Raise(class, String(format))
}

// builder fills a module's namespace from its init function; the first
// error it meets is kept in err and stops the import.
type builder struct {
	mod Value
	err error
}

// set binds a module attribute.
func (b *builder) set(name string, v Value) {
	if b.err == nil {
		b.err = SetAttr(b.mod, name, v)
	}
}

// fn binds a builtin function (one CPython implements in C), whose
// __self__ is the module.
func (b *builder) fn(name string, f fn) {
	c := BuiltinFunc(name, f).(*callable)
	c.module = b.mod
	b.set(name, c)
}

// pyfn binds a function CPython's module writes in Python (see
// pyfnValue).
func (b *builder) pyfn(name string, sig FuncSpec, f fn) { b.set(name, b.pyfnValue(name, sig, f)) }

// pyfnValue is a function CPython's module writes in Python: its type is
// function, as a class attribute it binds like one, and its arguments bind
// to the parameters sig describes as those of a def do, with the same
// TypeErrors. f receives the arguments the call gave, those of positional
// parameters positionally while no earlier one was left to its default,
// the others as keywords; parameters left to their defaults are left out.
func (b *builder) pyfnValue(name string, sig FuncSpec, f fn) Value {
	if b.err != nil {
		return None()
	}
	modName, err := GetAttr(b.mod, "__name__")
	if err != nil {
		b.err = err
		return None()
	}
	sig.Name, sig.Module = name, ""
	if sig.Qualname == "" {
		sig.Qualname = name
	}
	sig.Module, _ = AsString(modName)
	positional := append(append([]string(nil), sig.PosOnly...), sig.Params...)
	firstDefault := len(positional) - len(sig.Defaults)
	return NewFunction(sig, func(bound []Value) (Value, error) {
		var args []Value
		var kwargs []Keyword
		gap := false
		i := 0
		for j, p := range positional {
			v := bound[i]
			i++
			if j >= firstDefault && Is(v, sig.Defaults[j-firstDefault]) {
				gap = true
				continue
			}
			if gap {
				kwargs = append(kwargs, Keyword{Name: p, Value: v})
			} else {
				args = append(args, v)
			}
		}
		if sig.VarArgs != "" {
			extra, _ := SeqItems(bound[i])
			args = append(args, extra...)
			i++
		}
		for _, k := range sig.KwOnly {
			v := bound[i]
			i++
			if d, ok := sig.KwDefaults[k]; ok && Is(v, d) {
				continue
			}
			kwargs = append(kwargs, Keyword{Name: k, Value: v})
		}
		if sig.VarKw != "" {
			keys, vals, _ := DictItems(bound[i])
			for j, k := range keys {
				name, _ := AsString(k)
				kwargs = append(kwargs, Keyword{Name: name, Value: vals[j]})
			}
		}
		return f(args, kwargs)
	})
}

// params is the FuncSpec of a def with the parameters names, the last of
// them having the defaults.
func params(names []string, defaults ...Value) FuncSpec {
	return FuncSpec{Params: names, Defaults: defaults}
}

// class makes a class of the module (__module__ the module's name,
// __qualname__ name) with the given bases and namespace, and binds it.
func (b *builder) class(name string, bases []Value, ms *methods) Value {
	cls := b.newClass(name, bases, ms)
	b.set(name, cls)
	return cls
}

// newClass is class without binding the class in the module.
func (b *builder) newClass(name string, bases []Value, ms *methods) Value {
	if b.err == nil {
		b.err = ms.err
	}
	if b.err != nil {
		return None()
	}
	modName, err := GetAttr(b.mod, "__name__")
	if err != nil {
		b.err = err
		return None()
	}
	// The methods are named after the class, as a class statement's are.
	for i, v := range ms.values {
		switch x := v.(type) {
		case *classmethodV:
			v = x.fn
		case *staticmethodV:
			v = x.fn
		}
		if g, ok := v.(*goFuncV); ok && g.qual == ms.names[i] {
			g.qual = name + "." + g.qual
		}
	}
	names := append([]string{"__module__", "__qualname__"}, ms.names...)
	values := append([]Value{modName, String(name)}, ms.values...)
	cls, err := NewClass(name, bases, StrDict(names, values))
	if err != nil {
		b.err = err
		return None()
	}
	return cls
}

// register makes the module name importable, filled by init.
func register(name string, init func(b *builder)) {
	RegisterModuleInit(name, func(m Value) error {
		b := &builder{mod: m}
		init(b)
		return b.err
	})
}

// methods is the namespace of a class written in Go, in definition order.
type methods struct {
	names  []string
	values []Value
	err    error
}

// method adds a method; it receives the instance as args[0].
func (ms *methods) method(name string, f fn) {
	ms.add(name, Func(name, f))
}

// add adds any class attribute.
func (ms *methods) add(name string, v Value) {
	ms.names = append(ms.names, name)
	ms.values = append(ms.values, v)
}

// wrap adds the functions fs wrapped by the builtin descriptor class named
// desc: classmethod(f), property(f) or property(fget, fset).
func (ms *methods) wrap(desc, name string, fs ...Value) {
	d, err := Call(Builtin(desc), fs, nil)
	if err != nil {
		if ms.err == nil {
			ms.err = err
		}
		return
	}
	ms.add(name, d)
}

// getset adds a property of two Go functions, the getter and the setter.
func (ms *methods) getset(name string, get, set fn) {
	ms.wrap("property", name, Func("fget", get), Func("fset", set))
}

// classmethod adds a class method; it receives the class as args[0].
func (ms *methods) classmethod(name string, f fn) { ms.wrap("classmethod", name, Func(name, f)) }

// property adds a read-only property computed by get from the instance.
func (ms *methods) property(name string, get func(self Value) (Value, error)) {
	ms.wrap("property", name, Func(name, func(args []Value, _ []Keyword) (Value, error) { return get(args[0]) }))
}

// instance makes an instance of cls (a class of this package deriving from
// object) carrying the Go state.
func instance(cls Value, state any) (Value, error) {
	v, err := NewInstance(cls, nil)
	if err != nil {
		return nil, err
	}
	return v, SetNative(v, state)
}

// stateOf is the Go state of self, an instance of the class named
// className, with the TypeError a method raises for another receiver.
func stateOf[T any](self Value, className, method string) (T, error) {
	s, ok := Native(self).(T)
	if !ok {
		var zero T
		return zero, raise("TypeError", "descriptor '%s' for '%s' objects doesn't apply to a '%s' object",
			method, className, TypeName(self))
	}
	return s, nil
}

// definingClass is the class of the module named module and called name
// in the method resolution order of self's type: the class whose method is
// running, which super() in that method starts after (the type of self may
// be a subclass of it).
func definingClass(self Value, module, name string) Value {
	for _, k := range classOf(self).mroList() {
		if k.name == name && k.moduleName() == module {
			return k
		}
	}
	return TypeOf(self)
}

// kwarg returns the keyword argument name, or nil.
func kwarg(kwargs []Keyword, name string) Value {
	for _, k := range kwargs {
		if k.Name == name {
			return k.Value
		}
	}
	return nil
}

// call is f(*args), Call with the arguments listed and no keywords.
func call(f Value, args ...Value) (Value, error) { return Call(f, args, nil) }

// goIter is the state of an iterator object written in Go: next returns the
// next item, ok false at the end, after which the iterator stays exhausted;
// repr, when set, is the object's repr given its class name; data is what
// else a class keeps about its instances.
type goIter struct {
	next func() (v Value, ok bool, err error)
	repr func(className string) (string, error)
	data any
	done bool
}

// iterClass makes an iterator class of the module: newFn builds the state
// of an instance from the constructor's arguments, and more holds further
// class attributes. The class has __repr__ when withRepr is set.
func (b *builder) iterClass(name string, newFn func(args []Value, kwargs []Keyword) (*goIter, error),
	withRepr bool, more *methods) Value {
	ms := &methods{}
	if more != nil {
		*ms = *more
	}
	ms.method("__new__", func(args []Value, kwargs []Keyword) (Value, error) {
		st, err := newFn(args[1:], kwargs)
		if err != nil {
			return nil, err
		}
		return instance(args[0], st)
	})
	addIterMethods(ms, name)
	if withRepr {
		ms.method("__repr__", func(args []Value, _ []Keyword) (Value, error) {
			st, err := stateOf[*goIter](args[0], name, "__repr__")
			if err != nil {
				return nil, err
			}
			s, err := st.repr(ClassName(TypeOf(args[0])))
			if err != nil {
				return nil, err
			}
			return String(s), nil
		})
	}
	return b.cClass(name, []Value{Builtin("object")}, ms)
}

// cClass is class for a class CPython implements in C: error messages name
// its instances' type module.name, as its tp_name does.
func (b *builder) cClass(name string, bases []Value, ms *methods) Value {
	cls := b.class(name, bases, ms)
	if b.err == nil {
		modName, err := GetAttr(b.mod, "__name__")
		if err != nil {
			b.err = err
			return cls
		}
		mod, _ := AsString(modName)
		SetTypeName(cls, mod+"."+name)
	}
	return cls
}

// addIterMethods adds __iter__ and __next__ over a *goIter state.
func addIterMethods(ms *methods, name string) {
	ms.method("__iter__", func(args []Value, _ []Keyword) (Value, error) { return args[0], nil })
	ms.method("__next__", func(args []Value, _ []Keyword) (Value, error) {
		st, err := stateOf[*goIter](args[0], name, "__next__")
		if err != nil {
			return nil, err
		}
		return st.step()
	})
}

// step advances the iterator: the next item, or StopIteration.
func (st *goIter) step() (Value, error) {
	if st.done {
		return nil, Raise("StopIteration")
	}
	v, ok, err := st.next()
	if err != nil {
		return nil, err
	}
	if !ok {
		st.done = true
		return nil, Raise("StopIteration")
	}
	return v, nil
}
