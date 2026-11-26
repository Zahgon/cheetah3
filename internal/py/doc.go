// Ported from CPython 3.12 to Go, 2026-11-25.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0

// Package py is a CPython 3.12 runtime: the tokenizer and the PEG parser of
// CPython with every one of its error messages and positions, the checks of
// its compiler, an evaluator running the syntax trees with Python's scoping,
// exceptions and generators, CPython's values and their methods, and the
// standard modules Python code may import.
//
// # The interpreter
//
// Init starts (or restarts) the one interpreter of the process from a
// Config: the Go reader input() reads, the writers print() and warnings
// write to, the number of frames of the launching program that count
// towards the recursion limit (1000, as in CPython) and sys.path. The
// package starts itself with an empty Config when used before Init. The sys
// module has sys.modules, sys.path, the version, the recursion limit
// functions, sys._getframe and sys.exception().
//
// # Compiling and running code
//
// Compile is compile(source, filename, mode) for "exec" and "eval": it
// raises the SyntaxError, IndentationError or TabError CPython 3.12 raises,
// with the same msg, lineno, offset, end_lineno, end_offset and text
// (Error.Syntax gives them), including the errors of the compiler's checks
// ('return' outside function, nonlocal and global errors, duplicate
// arguments, ...). Code.Exec and Code.Eval are exec(code, globals) and
// eval(code, globals). Parse is ast.parse for modes "exec" and "eval", and
// Node is a node of the tree it builds.
//
// # Tokenizing
//
// GenerateTokens is tokenize.generate_tokens(io.StringIO(source).readline):
// a TokenStream whose Next gives CPython's TokenInfo values one at a time,
// reading the source only as far as needed, and the TokenError,
// IndentationError or TabError tokenize raises.
//
// # Modules and imports
//
// Import statements, __import__ and importlib.import_module find a module
// as CPython's meta path does: first the modules written in Go
// (RegisterModule and RegisterModuleInit; a dotted name is a submodule, and
// a module with registered submodules is a package), then the modules
// written in Python whose source Go code registers with RegisterSource,
// then the files of the directories of sys.path (name.py, the package
// name/__init__.py, or a namespace package made of directories named
// name), and a submodule in its package's __path__. The first import runs
// the module and enters it in sys.modules (Modules); the ModuleSpec,
// __file__, __cached__, __package__ and the ImportError and
// ModuleNotFoundError messages are CPython's. NewModule is
// types.ModuleType(name); ModuleDict is its namespace, which code compiled
// by Compile runs in with Code.Exec.
//
// # Standard modules
//
// Python code can import math, re (on package pyre), string, itertools,
// functools, operator, collections (with collections.abc), json, os and
// os.path (posixpath, with the genericpath functions, on os.stat), time,
// types, io (StringIO and the file objects of the builtin open()) and
// importlib, written in Go with CPython's results, reprs and error
// messages; the functions and classes CPython writes in Python are Python
// functions and classes here too. ReadTextFile is what
// open(path).read() and codecs.open(path, 'r', encoding).read() give, with
// CPython's OSError, LookupError and UnicodeDecodeError. Float results are
// those of CPython 3.12 on 64-bit ARM Linux: exp, exp2, log, log2, log10,
// pow, expm1, log1p and the hyperbolic functions and their inverses are the
// C library's (glibc 2.36) bit for bit, gamma, lgamma, hypot, dist, fsum
// and complex arithmetic are CPython's own, and the trigonometric
// functions, cbrt, erf and erfc are correctly rounded, which the C library
// is for nearly all arguments of the trigonometric ones.
//
// # Values
//
// Value is a Python value. The constructors are None, Bool, Int, BigInt,
// Float, Complex, String, Bytes, List, Tuple, Set, NewDict, EmptyDict and
// StrDict.
//
// The operations are Python's: Repr, Str, TypeName, Truth, Len, Equal, Hash,
// GetAttr, HasAttr, SetAttr, GetItem, SetItem, DelItem, Contains, Call,
// CallMethod, BinaryOp, Compare, RichCompare, Iter (an Iterator), ForEach,
// ToList and Unpack (`a, b = v`); TypeCheck is PyObject_TypeCheck;
// Builtin(name) is a builtin function, class or constant. SetAttr of
// __class__ is object.__class__'s assignment, with CPython's checks of the
// two classes' instance layouts. The abstract protocol as C code uses it,
// whose error handling differs from Python's, is MappingCheck
// (PyMapping_Check), MappingHasKey (PyMapping_HasKeyString), HasAttrString
// (PyObject_HasAttrString), DictGet (PyDict_GetItemString) and TpName
// (tp_name). The inspections
// are AsString (str and its subclasses), IsNumber, AsInt, AsFloat, AsBool,
// IsNone, IsCallable, IsFunction, IsDict, IsList, IsTuple, SeqItems and
// DictItems.
//
// # Generators
//
// A generator's body runs as a coroutine (iter.Pull2), started when the
// generator first runs, and keeps its own exception state, as CPython's
// frames do. A paused generator that Python code can no longer reach is
// finalized as CPython finalizes it: closed, GeneratorExit raised at its
// yield so that its finally blocks and the __exit__ of its with statements
// run, with what that raises reported as unraisable on stderr. It is
// finalized where CPython's reference counting would drop it, when that is
// known exactly: when the frame holding it returns, when the name, attribute
// or item holding it is rebound or deleted, when a call it was a temporary
// argument of returns, when the handler of an exception whose traceback
// holds its frame ends, and when a for loop over it is left early; and at
// the latest when Python code next starts to run from Go. Reachability is
// decided by a collection at those points, never by when Go's collector
// happens to run, so the output does not depend on it.
//
// # Functions and code objects
//
// FunctionCode is fn.__code__ as a *Code (one per code object, so == tells
// code objects apart); Code gives co_name, co_qualname, co_filename and
// co_firstlineno, and WithLines makes the code object CodeType would with
// another file name, first line and line table. FunctionType is
// types.FunctionType(code, globals, name, argdefs, closure) and
// RebindFunction re-binds a function to another globals dict. Traceback
// lists the frames an exception left with their code objects and lines.
// Dir is dir(v).
//
// # Functions and classes written in Go
//
// Func (and FuncQual, which sets __qualname__ and __module__) makes a
// Python function whose body is Go code; it binds as a method when it is a
// class attribute, receiving the instance as args[0]. NewFunction makes one
// that binds its arguments as a def with the parameters of a FuncSpec does,
// with the same TypeErrors. BuiltinFunc makes a
// builtin function, which does not bind. NewClass is type(name, bases, ns):
// ns is a dict holding __module__ (and optionally __qualname__, __doc__), the
// methods as Funcs, class attributes, and descriptors made by calling the
// builtins classmethod, staticmethod and property. NewInstance(cls, base)
// builds an instance, SetNative and Native attach Go state to it.
// NewIterator makes an iterator object from a Go function. NewModule and
// RegisterModule make modules written in Go, importable by Python code.
// EnterRecursiveCall counts Go code that stands for a Python frame towards
// the recursion limit. Python classes derive from classes made by NewClass
// as from any class, and such a class's methods bind, are found by
// attribute lookup on its instances and subclasses (in Go code calling
// GetAttr too) and can be copied onto another class with SetAttr, as
// functions written in Python can; special methods set on a class later
// take effect. A function written in Go adds no entry to tracebacks.
//
// # Frames
//
// CallerFrame is the frame of the Python code calling the Go function that
// asks: its Locals are PyEval_GetLocals (the snapshot dict of a function's
// variables, those of a comprehension running inlined in it included, or
// the namespace of module and class code), and Globals and Builtins are
// PyEval_GetGlobals and PyEval_GetBuiltins.
//
// # Exceptions
//
// Every error the exported functions return for a Python exception is an
// *Error: Class is type(e).__name__, Text is str(e), Value the exception
// object, and IsInstance tests its class; ErrorIs tests an error. Raise
// makes class(*args) of a builtin exception class and RaiseValue raises any
// exception instance or class for Go code to return. ExceptionValue turns
// any error into the exception object (a RuntimeError holding the text of
// an error that is not a Python exception). Exceptions carry __cause__,
// __context__ and __suppress_context__; Traceback lists the Python frames
// an exception left, outermost first, each with its code object, line and
// globals.
package py
