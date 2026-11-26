// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Parser.py, Cheetah/Template.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"errors"
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyre"
)

// Cheetah's parser and compiler raise Python exceptions from deep inside
// their recursion, as the original does. Here raise panics with a pyRaise
// holding the exception, and every function that Python code or the public
// API calls recovers it with catch at its boundary, so that the exception
// propagates as a Go error from there on. Panics of any other kind are not
// touched.

type pyRaise struct{ err error }

func raise(err error) { panic(pyRaise{err}) }

// check raises err unless it is nil.
func check(err error) {
	if err != nil {
		raise(err)
	}
}

// must returns v, raising err unless it is nil.
func must[T any](v T, err error) T {
	check(err)
	return v
}

// catch stores the exception a raise of the deferring function's callees
// panicked with into *errp.
func catch(errp *error) {
	if r := recover(); r != nil {
		pr, ok := r.(pyRaise)
		if !ok {
			panic(r)
		}
		*errp = pr.err
	}
}

// guard runs f, returning what it raises as an error.
func guard(f func()) (err error) {
	defer catch(&err)
	f()
	return nil
}

// pyErr is class(msg) for a builtin exception class.
func pyErr(class, msg string) error { return py.Raise(class, py.String(msg)) }

// keyErr is KeyError(key).
func keyErr(key string) error { return py.Raise("KeyError", py.String(key)) }

// assertErr is the AssertionError of a failing bare assert.
func assertErr() error { return py.Raise("AssertionError") }

// reError is the re.error of an invalid regular expression built from the
// settings, or the Python exception the re module raises.
func reError(err error) error {
	var re *pyre.Error
	if errors.As(err, &re) {
		return newCheetahError(reErrorClass(), py.String(re.Message()))
	}
	var pe *pyre.PyError
	if errors.As(err, &pe) {
		return pyErr(pe.Class, pe.Msg)
	}
	return err
}

// newCheetahError is cls(*args) for an exception class defined by Cheetah's
// modules (or the standard modules it uses), raised.
func newCheetahError(cls py.Value, args ...py.Value) error {
	v, err := py.Call(cls, args, nil)
	if err != nil {
		return err
	}
	return py.RaiseValue(v)
}

func sourceReaderError(msg string) error {
	return newCheetahError(classes().sourceReaderError, py.String(msg))
}

func compilerError(msg string) error { return newCheetahError(classes().compilerError, py.String(msg)) }

// parseError is ParseError(self, msg=msg, extMsg=extMsg) raised by the
// parser at its current position.
func (p *parser) parseError(msg, extMsg string) error {
	return p.parseErrorOf(classes().parseError, msg, extMsg)
}

func (p *parser) parseErrorOf(cls py.Value, msg, extMsg string) error {
	v, err := py.Call(cls, []py.Value{p.value()}, []py.Keyword{{Name: "msg", Value: py.String(msg)},
		{Name: "extMsg", Value: py.String(extMsg)}})
	if err != nil {
		return err
	}
	return py.RaiseValue(v)
}

func forbiddenDirectiveClass() py.Value { return classes().forbiddenDirective }

// generatedCodeMessage starts the message of the ParseError raised for a
// generated module that does not compile.
const generatedCodeMessage = "Error in the Python code which Cheetah generated for this template"

// Error is an exception raised by Cheetah or by the Python a template runs.
// Every function of this package that fails returns an *Error.
type Error struct {
	// Class is type(e).__name__.
	Class string
	// Message is str(e).
	Message string
	// SyntaxMsg is set on a ParseError that Cheetah raises because the Python
	// module it generated for the template does not compile, and on a
	// SyntaxError: the msg of the SyntaxError CPython raised ("" when that
	// exception's attributes cannot be read). Message is then not part of the
	// contract (it quotes the generated module).
	SyntaxMsg string
	// Method is the name of the function of the innermost entry of the
	// exception's traceback that runs code of a module Cheetah generated for
	// a template (its main method, a #def, a #block, a nested function); ""
	// when the traceback has no such entry.
	Method string
}

// Error returns Message.
func (e *Error) Error() string { return e.Message }

// apiCall runs f for a function of the public API: what it raises comes
// back as an *Error.
func apiCall(f func()) error {
	classes()
	return publicError(guard(f))
}

// publicError describes a Python exception as an *Error.
func publicError(err error) error {
	if err == nil {
		return nil
	}
	var pe *py.Error
	if !errors.As(err, &pe) {
		return &Error{Class: "RuntimeError", Message: err.Error()}
	}
	e := &Error{Class: pe.Class, Message: pe.Text}
	exc := pe.Value()
	// Reading the attributes of the exception may raise in turn: that error
	// becomes an empty SyntaxMsg, and the error being converted is returned
	// with its class and text, as an API call cannot report two errors.
	if gerr := guard(func() {
		var syntax py.Value
		if isInstance(exc, py.Builtin("SyntaxError")) {
			syntax = exc
		} else if isInstance(exc, classes().parseError) {
			if msg, ok := py.AsString(attr(exc, "msg")); ok && strings.HasPrefix(msg, generatedCodeMessage) {
				syntax = attr(exc, "__context__")
			}
		}
		if syntax != nil && isInstance(syntax, py.Builtin("SyntaxError")) {
			e.SyntaxMsg = str(attr(syntax, "msg"))
		}
	}); gerr != nil {
		e.SyntaxMsg = ""
	}
	for _, f := range py.Traceback(err) {
		if f.Globals != nil {
			if _, ok := py.DictGet(f.Globals, "__CHEETAH_src__"); ok {
				e.Method = f.Name
			}
		}
	}
	return e
}
