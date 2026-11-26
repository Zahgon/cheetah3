// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Template.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"math/big"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// Value is a Python value. It is implemented only by the values this package
// creates.
type Value interface {
	pyValue()
}

// value is a Python value of the runtime.
type value struct{ v py.Value }

// pyValue marks value as the one implementation of Value.
func (value) pyValue() {}

// unwrap is the runtime value of v; a nil Value is None.
func unwrap(v Value) py.Value {
	if w, ok := v.(value); ok {
		return w.v
	}
	return py.None()
}

func wrapResult(v py.Value, err error) (Value, error) {
	if err != nil {
		return nil, err
	}
	return value{v}, nil
}

// made runs a constructor of the runtime once the runtime is started.
func made(f func() py.Value) Value {
	classes()
	return value{f()}
}

// None returns None.
func None() Value { return made(py.None) }

// Bool returns True or False.
func Bool(b bool) Value { return made(func() py.Value { return py.Bool(b) }) }

// Int returns an int.
func Int(i int64) Value { return made(func() py.Value { return py.Int(i) }) }

// BigInt returns an int of any size. The argument is copied.
func BigInt(i *big.Int) Value { return made(func() py.Value { return py.BigInt(i) }) }

// Float returns a float.
func Float(f float64) Value { return made(func() py.Value { return py.Float(f) }) }

// String returns a str holding s, which must be valid UTF-8.
func String(s string) Value { return made(func() py.Value { return py.String(s) }) }

// Bytes returns a bytes object. The argument is copied.
func Bytes(b []byte) Value { return made(func() py.Value { return py.Bytes(b) }) }

func unwrapAll(items []Value) []py.Value {
	out := make([]py.Value, len(items))
	for i, v := range items {
		out[i] = unwrap(v)
	}
	return out
}

// List returns a new list holding the items.
func List(items ...Value) Value { return made(func() py.Value { return py.List(unwrapAll(items)...) }) }

// Tuple returns a tuple holding the items.
func Tuple(items ...Value) Value {
	return made(func() py.Value { return py.Tuple(unwrapAll(items)...) })
}

// Set returns a new set holding the items, or the TypeError Python raises for
// an unhashable item.
func Set(items ...Value) (Value, error) {
	var v py.Value
	err := apiCall(func() { v = must(py.Set(unwrapAll(items)...)) })
	return wrapResult(v, err)
}

// NewDict returns dict(zip(keys, values)), or the TypeError Python raises for an
// unhashable key.
func NewDict(keys, values []Value) (Value, error) {
	var v py.Value
	err := apiCall(func() {
		n := min(len(keys), len(values))
		v = must(py.NewDict(unwrapAll(keys[:n]), unwrapAll(values[:n])))
	})
	return wrapResult(v, err)
}

// Var is a name and a value: one compiler setting, or one keyword argument.
type Var struct {
	Name  string
	Value Value
}

// varsDict is the dict of vars, in their order.
func varsDict(vars []Var) py.Value {
	d := py.EmptyDict()
	for _, v := range vars {
		check(py.SetItem(d, py.String(v.Name), unwrap(v.Value)))
	}
	return d
}
