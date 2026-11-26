// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from C and Python (Cheetah/c/_namemapper.c, Cheetah/NameMapper.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"strconv"
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// NameMapper as Cheetah installs it: the lookups of the C extension
// _namemapper (its PyMapping_Check-based key test, its autocall test and its
// wrapping of NotFound errors), with the module's Python-level helpers.

// maxChunks is MAXCHUNKS of _namemapper.h.
const maxChunks = 15

// nameChunks is getNameChunks: the name split at its periods, without the
// empty chunk a trailing period leaves; TooManyPeriodsInName for a name with
// too many of them.
func nameChunks(name string) []string {
	if strings.ContainsRune(name, 0) {
		raise(pyErr("ValueError", "embedded null character"))
	}
	var chunks []string
	cur := 0
	for i := 0; i < len(name); i++ {
		if name[i] == '.' {
			if len(chunks) >= maxChunks-2 {
				raise(newCheetahError(classes().tooManyPeriods, py.String(name)))
			}
			chunks = append(chunks, name[cur:i])
			cur = i + 1
		}
	}
	if len(name) > cur {
		chunks = append(chunks, name[cur:])
	}
	if len(chunks) == 0 {
		raise(pyErr("ValueError", "Invalid lookup of empty name"))
	}
	return chunks
}

func notFound(key string) error {
	return newCheetahError(classes().notFound, py.String("cannot find '"+key+"'"))
}

// isInstanceOrClass is the C isInstanceOrClass: true for the values
// autocalling leaves alone although they are callable.
func isInstanceOrClass(v py.Value) bool {
	if !py.HasAttrString(v, "__class__") {
		return false
	}
	if isInstance(v, py.Builtin("type")) || py.HasAttrString(v, "mro") {
		return true
	}
	if py.TpName(v) == "function" {
		return false
	}
	if py.HasAttrString(v, "__func__") || py.HasAttrString(v, "__code__") || py.HasAttrString(v, "__self__") {
		return false
	}
	return !py.HasAttrString(v, "mro") && py.HasAttrString(v, "__init__")
}

// hasKey is PyNamemapper_hasKey.
func hasKey(obj py.Value, key string) bool {
	if py.MappingCheck(obj) && py.MappingHasKey(obj, key) {
		return true
	}
	return py.HasAttrString(obj, key)
}

// valueForChunks is PyNamemapper_valueForName.
func valueForChunks(obj py.Value, chunks []string, executeCallables bool) py.Value {
	cur := obj
	for _, key := range chunks {
		var next py.Value
		if py.MappingCheck(cur) && py.MappingHasKey(cur, key) {
			next = must(py.GetItem(cur, py.String(key)))
		} else {
			v, err := py.GetAttr(cur, key)
			if err != nil {
				if py.ErrorIs(err, "AttributeError") {
					raise(notFound(key))
				}
				raise(err)
			}
			next = v
		}
		if executeCallables && py.IsCallable(next) && !isInstanceOrClass(next) {
			cur = call(next)
		} else {
			cur = next
		}
	}
	return cur
}

// wrapNotFound is wrapInternalNotFoundException: a NotFound leaving a lookup
// of fullName is raised again, as an exception of its class, with
// " while searching for 'fullName'" added to its text unless it has it
// already, and with its traceback.
func wrapNotFound(err error, fullName string) error {
	if err == nil {
		return nil
	}
	exc := py.ExceptionValue(err)
	if !isInstance(exc, classes().notFound) {
		return err
	}
	// _namemapper.c clears any error of building the new text (PyErr_Clear:
	// it "only costs the added context") and raises the NotFound unchanged.
	text, serr := py.Str(exc)
	if serr != nil || strings.Contains(text, "while searching") {
		return err
	}
	cls := py.TypeOf(exc)
	wrapped, cerr := py.Call(cls, []py.Value{py.String(text + " while searching for '" + fullName + "'")}, nil)
	if cerr != nil {
		return cerr
	}
	if tb, terr := py.GetAttr(exc, "__traceback__"); terr == nil && !py.IsNone(tb) {
		if _, werr := py.CallMethod(wrapped, "with_traceback", tb); werr != nil {
			return werr
		}
	}
	return py.RaiseValue(wrapped)
}

// lookupIn is checkForNameInNameSpaceAndReturnIfFound: found is false when
// the namespace does not have the first chunk.
func lookupIn(ns py.Value, name string, chunks []string, executeCallables bool) (v py.Value, found bool, err error) {
	if !hasKey(ns, chunks[0]) {
		return nil, false, nil
	}
	err = guard(func() { v = valueForChunks(ns, chunks, executeCallables) })
	return v, true, wrapNotFound(err, name)
}

// valueForName is _namemapper.valueForName.
func valueForName(obj py.Value, name string, executeCallables bool) py.Value {
	chunks := nameChunks(name)
	var v py.Value
	err := guard(func() { v = valueForChunks(obj, chunks, executeCallables) })
	check(wrapNotFound(err, name))
	return v
}

// valueFromNamespaces looks name up in each namespace in turn, then raises
// NotFound for its first chunk.
func valueFromNamespaces(name string, chunks []string, executeCallables bool, namespaces func(yield func(py.Value) bool)) py.Value {
	var result py.Value
	done := false
	namespaces(func(ns py.Value) bool {
		v, found, err := lookupIn(ns, name, chunks, executeCallables)
		if !found {
			return true
		}
		check(err)
		result, done = v, true
		return false
	})
	if done {
		return result
	}
	raise(notFound(chunks[0]))
	return nil
}

// searchListItems iterates over a search list, with the C module's
// TypeError for one that is not iterable.
func searchListItems(searchList py.Value, yield func(py.Value) bool) {
	it, err := py.Iter(searchList)
	if err != nil {
		// The C module replaces whatever PyObject_GetIter raised.
		raise(pyErr("TypeError", "This searchList is not iterable!"))
	}
	for {
		v, ok, err := it.Next()
		check(err)
		if !ok || !yield(v) {
			return
		}
	}
}

// valueFromSearchList is _namemapper.valueFromSearchList.
func valueFromSearchList(searchList py.Value, name string, executeCallables bool) py.Value {
	chunks := nameChunks(name)
	return valueFromNamespaces(name, chunks, executeCallables, func(yield func(py.Value) bool) {
		searchListItems(searchList, yield)
	})
}

// valueFromFrameOrSearchList is _namemapper.valueFromFrameOrSearchList: the
// calling frame's locals, the search list, the frame's globals and builtins.
func valueFromFrameOrSearchList(searchList py.Value, name string, executeCallables bool) py.Value {
	chunks := nameChunks(name)
	frame := py.CallerFrame()
	return valueFromNamespaces(name, chunks, executeCallables, func(yield func(py.Value) bool) {
		if !yield(frame.Locals()) {
			return
		}
		stopped := false
		searchListItems(searchList, func(ns py.Value) bool {
			stopped = !yield(ns)
			return !stopped
		})
		if stopped || !yield(frame.Globals()) {
			return
		}
		yield(frame.Builtins())
	})
}

// valueFromFrame is _namemapper.valueFromFrame.
func valueFromFrame(name string, executeCallables bool) py.Value {
	chunks := nameChunks(name)
	frame := py.CallerFrame()
	return valueFromNamespaces(name, chunks, executeCallables, func(yield func(py.Value) bool) {
		if yield(frame.Locals()) && yield(frame.Globals()) {
			yield(frame.Builtins())
		}
	})
}

// valueForKey is _namemapper.valueForKey.
func valueForKey(obj py.Value, key string) py.Value {
	if py.MappingCheck(obj) && py.MappingHasKey(obj, key) {
		return must(py.GetItem(obj, py.String(key)))
	}
	if py.HasAttrString(obj, key) {
		return attr(obj, key)
	}
	raise(notFound(key))
	return nil
}

// strArg is a C "s" argument: a str.
func strArg(fname string, pos int, v py.Value) string {
	s, ok := py.AsString(v)
	if !ok {
		raise(pyErr("TypeError", fname+"() argument "+strconv.Itoa(pos)+" must be str, not "+py.TypeName(v)))
	}
	return s
}

// intFlag is a C "i" argument read as a truth value.
func intFlag(v py.Value) bool {
	if v == nil {
		return false
	}
	if _, ok := py.AsInt(v); !ok {
		raise(pyErr("TypeError", "'"+py.TypeName(v)+"' object cannot be interpreted as an integer"))
	}
	return truth(v)
}

// nameMapperFunc makes one of the C module's functions: names are its
// keyword parameters, the first required of them required.
func nameMapperFunc(name string, names []string, required int, body func(a []py.Value) py.Value) py.Value {
	return py.BuiltinFunc(name, func(args []py.Value, kwargs []py.Keyword) (v py.Value, err error) {
		defer catch(&err)
		a := must(py.ParseArgs(name, names, required, len(names), args, kwargs))
		return body(a), nil
	})
}

func makeNameMapperFuncs() map[string]py.Value {
	return map[string]py.Value{
		"valueForKey": nameMapperFunc("valueForKey", []string{"obj", "key"}, 2, func(a []py.Value) py.Value {
			return valueForKey(a[0], strArg("valueForKey", 2, a[1]))
		}),
		"valueForName": nameMapperFunc("valueForName", []string{"obj", "name", "executeCallables"}, 2,
			func(a []py.Value) py.Value {
				return valueForName(a[0], strArg("valueForName", 2, a[1]), intFlag(a[2]))
			}),
		"valueFromSearchList": nameMapperFunc("valueFromSearchList", []string{"searchList", "name", "executeCallables"},
			2, func(a []py.Value) py.Value {
				return valueFromSearchList(a[0], strArg("valueFromSearchList", 2, a[1]), intFlag(a[2]))
			}),
		"valueFromFrameOrSearchList": nameMapperFunc("valueFromFrameOrSearchList",
			[]string{"searchList", "name", "executeCallables"}, 2, func(a []py.Value) py.Value {
				return valueFromFrameOrSearchList(a[0], strArg("valueFromFrameOrSearchList", 2, a[1]), intFlag(a[2]))
			}),
		"valueFromFrame": nameMapperFunc("valueFromFrame", []string{"name", "executeCallables"}, 1,
			func(a []py.Value) py.Value {
				return valueFromFrame(strArg("valueFromFrame", 1, a[0]), intFlag(a[1]))
			}),
	}
}

// mappingClass is collections.abc.Mapping, which NameMapper's Python-level
// hasKey tests with.
func mappingClass() py.Value { return attr(must(py.ImportModule("collections.abc", "")), "Mapping") }

// hasKeyPy is NameMapper.hasKey (Python code, kept by the module next to
// the C functions): isinstance(obj, Mapping) and key in obj, or hasattr.
func hasKeyPy(obj, key py.Value) bool {
	if isInstance(obj, mappingClass()) && must(py.Contains(obj, key)) {
		return true
	}
	name, ok := py.AsString(key)
	if !ok {
		raise(pyErr("TypeError", "attribute name must be string, not '"+py.TypeName(key)+"'"))
	}
	return hasAttr(obj, name)
}

func makeNameMapperModule(m py.Value) {
	c := classes()
	set := func(name string, v py.Value) { setAttr(m, name, v) }
	set("NotFound", c.notFound)
	set("TooManyPeriodsInName", c.tooManyPeriods)
	for name, f := range makeNameMapperFuncs() {
		set(name, f)
	}
	set("C_VERSION", py.Bool(true))
	set("_INCLUDE_NAMESPACE_REPR_IN_NOTFOUND_EXCEPTIONS", py.Bool(false))
	set("_ALLOW_WRAPPING_OF_NOTFOUND_EXCEPTIONS", py.Bool(true))
	all := []py.Value{}
	for _, n := range []string{"NotFound", "hasKey", "valueForKey", "valueForName", "valueFromSearchList",
		"valueFromFrameOrSearchList", "valueFromFrame"} {
		all = append(all, py.String(n))
	}
	set("__all__", py.List(all...))
	mod := "Cheetah.NameMapper"
	set("hasKey", pyDef(mod, "hasKey", fn{name: "hasKey", params: []string{"obj", "key"}}, func(a []py.Value) py.Value {
		return py.Bool(hasKeyPy(a[0], a[1]))
	}))
	set("hasName", pyDef(mod, "hasName", fn{name: "hasName", params: []string{"obj", "name"}}, func(a []py.Value) py.Value {
		first := must(py.GetItem(callMethod(a[1], "split", py.String(".")), py.Int(0)))
		if !hasKeyPy(a[0], first) {
			return py.Bool(false)
		}
		err := guard(func() { valueForName(a[0], strArg("valueForName", 2, a[1]), false) })
		if err != nil {
			if isInstance(py.ExceptionValue(err), c.notFound) {
				return py.Bool(false)
			}
			raise(err)
		}
		return py.Bool(true)
	}))
	mixin := newClassNS(mod, "Mixin")
	mixin.def(fn{name: "valueForName", params: []string{"self", "name"}}, func(a []py.Value) py.Value {
		return valueForName(a[0], strArg("valueForName", 2, a[1]), false)
	})
	mixin.def(fn{name: "valueForKey", params: []string{"self", "key"}}, func(a []py.Value) py.Value {
		return valueForKey(a[0], strArg("valueForKey", 2, a[1]))
	})
	set("Mixin", mixin.build())
}
