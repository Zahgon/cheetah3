// Ported from CPython 3.12 (Python/ceval.c, Objects/frameobject.c) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// The running Python frame as Go code called from Python sees it: PyEval_GetLocals,
// PyEval_GetGlobals and PyEval_GetBuiltins.

package py

// Frame is a frame of Python code that is running: the frame calling the Go
// function that asks for it. The zero Frame stands for no frame (Go code
// that Python code did not call).
type Frame struct {
	f *frame
}

// CallerFrame is the innermost running Python frame, the code that called
// the Go function asking; Valid is false outside Python code.
func CallerFrame() Frame {
	return Frame{f: interp.cur}
}

// Valid reports whether the frame stands for a running frame.
func (fr Frame) Valid() bool { return fr.f != nil }

// Locals is PyEval_GetLocals: the namespace of module code and of a class
// body (the mapping it runs with), and for a function the dict holding a
// snapshot of its bound local variables and of the cells it uses, as
// locals() returns it; nil for the zero Frame.
func (fr Frame) Locals() Value {
	if fr.f == nil {
		return nil
	}
	return frameLocals(fr.f)
}

// Globals is PyEval_GetGlobals, nil for the zero Frame.
func (fr Frame) Globals() Value {
	if fr.f == nil {
		return nil
	}
	return fr.f.vm.globals
}

// Builtins is PyEval_GetBuiltins: the dict of the builtins module (the
// builtins of the code running in the frame), nil for the zero Frame.
func (fr Frame) Builtins() Value {
	if fr.f == nil {
		return nil
	}
	return interp.builtins.dict
}

// Code is the code object running in the frame, nil for the zero Frame.
func (fr Frame) Code() *Code {
	if fr.f == nil {
		return nil
	}
	if co := fr.f.codeObj(); co != nil {
		return co.public()
	}
	return nil
}

// Back is the frame that called this one, the zero Frame for the outermost.
func (fr Frame) Back() Frame {
	if fr.f == nil {
		return fr
	}
	for b := fr.f.back; b != nil; b = b.back {
		if b.co != nil {
			return Frame{f: b}
		}
	}
	return Frame{}
}
