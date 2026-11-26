// Ported from CPython 3.12 (Objects/typeobject.c) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// Assignment to __class__ (object_set_class): which classes an object may change to, decided by
// the layout of their instances as compatible_for_assignment decides it.

package py

// objectSetClass is setting obj.__class__ = value.
func objectSetClass(obj, value Value) error {
	newto, ok := value.(*classV)
	if !ok {
		return typeErr("__class__ must be set to a class, not '%s' object", typeName(value))
	}
	oldto := classOf(obj)
	module := classes["module"]
	if !(newto.subclassOf(module) && oldto.subclassOf(module)) && (!newto.isUser() || !oldto.isUser()) {
		return typeErr("__class__ assignment only supported for mutable types or ModuleType subclasses")
	}
	if err := compatibleForAssignment(oldto, newto); err != nil {
		return err
	}
	switch x := obj.(type) {
	case *instV:
		x.cls = newto
		return nil
	case *excV:
		x.cls, x.Class = newto, newto.name
		return nil
	case *moduleV:
		if newto == module {
			x.cls = nil
		} else {
			x.cls = newto
		}
		return nil
	}
	return typeErr("__class__ assignment only supported for mutable types or ModuleType subclasses")
}

// compatibleForAssignment is compatible_for_assignment: the instances of
// both classes must have the same layout, made by the same base with the
// same slots added, and the same fields kept before the object.
func compatibleForAssignment(oldto, newto *classV) error {
	newbase, oldbase := layoutBase(newto), layoutBase(oldto)
	if newbase != oldbase && (layoutParent(newbase) != layoutParent(oldbase) || !sameSlotsAdded(newbase, oldbase)) ||
		preheader(newto) != preheader(oldto) {
		return typeErr("__class__ assignment: '%s' object layout differs from '%s'", newto.name, oldto.name)
	}
	return nil
}

// layoutParent is the base a class's instances extend (tp_base).
func layoutParent(k *classV) *classV {
	if k.base == nil && k != objectClass {
		return objectClass
	}
	return k.base
}

// layoutBase follows the bases of k for as long as a class lays out its
// instances as its base does (compatible_with_tp_base): to the class that
// adds slots, an instance dict or weak references, or to the builtin class
// whose instances have fields of their own.
func layoutBase(k *classV) *classV {
	for k.isUser() && !addedFields(k).any() {
		k = k.base
	}
	if !k.isUser() && isExcClass(k) {
		for !layoutExceptions[k.name] {
			k = k.base
		}
	}
	return k
}

// layoutFields are what the instances of a class made by Python code have beyond
// those of its base's instances: slots, and an instance dict and weak
// references, which CPython 3.12 keeps before the object ("managed") when
// the instances of the builtin base have no items.
type layoutFields struct {
	slots         int
	dict, weakref bool
	managed       bool
}

// any reports whether a class adds any field.
func (f layoutFields) any() bool { return f.slots > 0 || f.dict || f.weakref }

// addedFields are the fields the class k adds to those of its base.
func addedFields(k *classV) layoutFields {
	var f layoutFields
	wantDict, wantWeak := k.slots == nil, k.slots == nil
	for _, s := range k.slots {
		switch s {
		case "__dict__":
			wantDict = true
		case "__weakref__":
			wantWeak = true
		default:
			f.slots++
		}
	}
	f.dict = wantDict && !hasInstanceDict(k.base)
	f.weakref = wantWeak && !hasWeakrefs(k.base)
	switch k.builtinBase().name {
	case "int", "bool", "tuple", "bytes":
	default:
		f.managed = true
	}
	return f
}

// hasInstanceDict reports whether instances of k have a __dict__.
func hasInstanceDict(k *classV) bool {
	if !k.isUser() {
		// Exceptions and modules are the builtin objects with a __dict__
		// that classes can derive from.
		return isExcClass(k) || k == classes["module"]
	}
	return addedFields(k).dict || hasInstanceDict(k.base)
}

// hasWeakrefs reports whether instances of k can be weakly referenced.
func hasWeakrefs(k *classV) bool {
	if !k.isUser() {
		switch k.name {
		case "module", "set", "frozenset", "type":
			return true
		}
		return false
	}
	return addedFields(k).weakref || hasWeakrefs(k.base)
}

// preheader is what of the instance dict and the weak references the
// instances of k keep before the object (Py_TPFLAGS_PREHEADER).
func preheader(k *classV) [2]bool {
	var p [2]bool
	for c := k; c.isUser(); c = c.base {
		if f := addedFields(c); f.managed {
			p[0] = p[0] || f.dict
			p[1] = p[1] || f.weakref
		}
	}
	return p
}

// sameSlotsAdded is same_slots_added for two classes made by Python code
// on the same base: the same __slots__, in order, when both have them, and
// instances of the same size.
func sameSlotsAdded(a, b *classV) bool {
	if !a.isUser() || !b.isUser() {
		// Builtin classes lay out their instances each in their own way.
		return false
	}
	own := func(k *classV) []string {
		var out []string
		for _, s := range k.slots {
			if s != "__dict__" && s != "__weakref__" {
				out = append(out, s)
			}
		}
		return out
	}
	sa, sb := own(a), own(b)
	if len(sa) != len(sb) {
		return false
	}
	if a.slots != nil && b.slots != nil {
		for i := range sa {
			if sa[i] != sb[i] {
				return false
			}
		}
	}
	return true
}
