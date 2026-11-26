// Ported from CPython 3.12 (Objects/abstract.c, Objects/object.c) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// The abstract object protocol as C extensions use it: PyMapping_Check, PyMapping_HasKeyString
// and PyObject_HasAttrString, whose error handling differs from Python's hasattr and `in`, and
// lookups in a dict by a str key.

package py

// MappingCheck is PyMapping_Check: whether the type of v has the mapping
// subscript slot, which every type whose instances support v[key] has
// (dict, list, tuple, str, bytes, range, a class defining __getitem__, ...)
// apart from collections.deque, whose subscript is only the sequence one.
func MappingCheck(v Value) bool {
	switch x := v.(type) {
	case *instV:
		if x.cls.tpName == "collections.deque" {
			return false
		}
		if _, ok := x.cls.lookupUser("__getitem__"); ok {
			return true
		}
		return x.base != nil && MappingCheck(x.base)
	case *excV:
		if x.cls != nil {
			_, ok := x.cls.lookupUser("__getitem__")
			return ok
		}
		return false
	case *classV:
		if x.meta != nil {
			_, ok := x.meta.lookupUser("__getitem__")
			return ok
		}
		return false
	case *dictV, *listV, *tupleV, strV, bytesV, *bytearrayV, rangeV, *mappingProxyV, *genericAliasV:
		return true
	}
	return false
}

// MappingHasKey is PyMapping_HasKeyString of CPython 3.12: whether v[key]
// succeeds, with any exception the subscription raises cleared (false).
func MappingHasKey(v Value, key string) bool {
	_, err := pyGetitem(v, strV(key))
	return err == nil
}

// HasAttrString is PyObject_HasAttrString of CPython 3.12: whether
// getattr(v, name) succeeds, with any exception the lookup raises cleared
// (false), where hasattr lets those other than AttributeError through.
func HasAttrString(v Value, name string) bool {
	a, err := getattrOpt(v, name)
	return err == nil && a != nil
}

// DictGet is d.get(key) for a str key of a dict: ok is false when the key
// is not there or d is not a dict. The key's hash and comparison cannot
// fail or run Python code, as with PyDict_GetItemString.
func DictGet(d Value, key string) (v Value, ok bool) {
	x, isDict := d.(*dictV)
	if !isDict {
		return nil, false
	}
	return x.getStr(key)
}

// TpName is Py_TYPE(v)->tp_name: the name of the type of v, which for a
// builtin type of an extension module includes the module
// ("collections.deque", "functools.partial") and for a class made by
// Python code is its __name__.
func TpName(v Value) string {
	k := classOf(v)
	if k.tpName != "" {
		return k.tpName
	}
	return k.name
}
