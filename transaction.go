// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/DummyTransaction.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

const transactionModule = "Cheetah.DummyTransaction"

func makeTransactionClasses(c *cheetahClasses) {
	c.dummyResponseFailure = exceptionClass(transactionModule, "DummyResponseFailure", py.Builtin("Exception"))

	resp := newClassNS(transactionModule, "DummyResponse")
	resp.def(fn{name: "__init__", params: []string{"self"}}, func(a []py.Value) py.Value {
		setAttr(a[0], "_outputChunks", py.List())
		return nil
	})
	// DummyResponse writes to a list, so there is nothing to flush (its
	// flush is `pass`).
	resp.def(fn{name: "flush", params: []string{"self"}}, func([]py.Value) py.Value { return nil })
	resp.def(fn{name: "safeConvert", params: []string{"self", "chunk"}}, func(a []py.Value) py.Value {
		return safeConvert(a[1])
	})
	resp.def(fn{name: "write", params: []string{"self", "value"}}, func(a []py.Value) py.Value {
		callMethod(attr(a[0], "_outputChunks"), "append", a[1])
		return nil
	})
	resp.def(fn{name: "writeln", params: []string{"self", "txt"}}, func(a []py.Value) py.Value {
		callMethod(a[0], "write", a[1])
		callMethod(a[0], "write", py.String("\n"))
		return nil
	})
	resp.def(fn{name: "getvalue", params: []string{"self", "outputChunks"}, defaults: []py.Value{py.None()}},
		func(a []py.Value) py.Value {
			chunks := a[1]
			if !truth(chunks) {
				chunks = attr(a[0], "_outputChunks")
			}
			v, err := py.CallMethod(py.String(""), "join", chunks)
			if err != nil && py.ErrorIs(err, "UnicodeDecodeError") {
				converted := py.List()
				check(py.ForEach(chunks, func(ch py.Value) error {
					return guard(func() { callMethod(converted, "append", safeConvert(ch)) })
				}))
				return callMethod(py.String(""), "join", converted)
			}
			return must(v, err)
		})
	resp.def(fn{name: "writelines", params: []string{"self"}, varArgs: "lines"}, func(a []py.Value) py.Value {
		check(py.ForEach(a[1], func(l py.Value) error {
			return guard(func() { callMethod(a[0], "writeln", l) })
		}))
		return nil
	})
	c.dummyResponse = resp.build(py.Builtin("object"))

	trans := newClassNS(transactionModule, "DummyTransaction")
	trans.def(fn{name: "__init__", params: []string{"self"}, varArgs: "args", varKw: "kwargs"},
		func(a []py.Value) py.Value {
			setAttr(a[0], "_response", py.None())
			return nil
		})
	trans.def(fn{name: "response", params: []string{"self", "resp"}, defaults: []py.Value{py.None()}},
		func(a []py.Value) py.Value {
			if py.IsNone(attr(a[0], "_response")) {
				r := a[1]
				if !truth(r) {
					r = call(attr(must(py.ImportModule(transactionModule, "")), "DummyResponse"))
				}
				setAttr(a[0], "_response", r)
			}
			return attr(a[0], "_response")
		})
	c.dummyTransaction = trans.build(py.Builtin("object"))

	tresp := newClassNS(transactionModule, "TransformerResponse")
	tresp.def(fn{name: "__init__", params: []string{"self"}, varArgs: "args", varKw: "kwargs"},
		func(a []py.Value) py.Value {
			must(py.CallSuper(c.transformerResponse, a[0], "__init__", must(py.ToList(a[1])), kwItems(a[2])))
			setAttr(a[0], "_filter", py.None())
			return nil
		})
	tresp.def(fn{name: "getvalue", params: []string{"self"}, varKw: "kwargs"}, func(a []py.Value) py.Value {
		output := must(py.CallSuper(c.transformerResponse, a[0], "getvalue", nil, kwItems(a[1])))
		f := attr(a[0], "_filter")
		if !truth(f) {
			return output
		}
		if isInstance(f, py.Builtin("type")) {
			f = call(f)
		}
		return callMethod(f, "filter", output)
	})
	c.transformerResponse = tresp.build(c.dummyResponse)

	ttrans := newClassNS(transactionModule, "TransformerTransaction")
	ttrans.def(fn{name: "__init__", params: []string{"self"}, varArgs: "args", varKw: "kwargs"},
		func(a []py.Value) py.Value {
			setAttr(a[0], "_response", py.None())
			return nil
		})
	ttrans.def(fn{name: "response", params: []string{"self"}}, func(a []py.Value) py.Value {
		if r := attr(a[0], "_response"); truth(r) {
			return r
		}
		return call(c.transformerResponse)
	})
	c.transformerTransaction = ttrans.build(py.Builtin("object"))
}

// safeConvert is DummyResponse.safeConvert: a chunk as a str, bytes decoded
// as UTF-8, else Latin-1.
func safeConvert(chunk py.Value) py.Value {
	if !truth(chunk) {
		return py.String("")
	}
	if isInstance(chunk, py.Builtin("str")) {
		return chunk
	}
	decode, err := py.GetAttr(chunk, "decode")
	if err != nil {
		if py.ErrorIs(err, "AttributeError") {
			return callKw(py.Builtin("str"), []py.Value{chunk}, py.Keyword{Name: "errors", Value: py.String("ignore")})
		}
		raise(err)
	}
	for _, enc := range []string{"utf-8", "latin-1"} {
		v, err := py.Call(decode, []py.Value{py.String(enc), py.String("strict")}, nil)
		if err == nil {
			return v
		}
		if !py.ErrorIs(err, "UnicodeDecodeError") {
			raise(err)
		}
	}
	return call(decode, py.String("ascii"), py.String("ignore"))
}

func fillTransactionModule(m py.Value) {
	c := classes()
	for name, v := range map[string]py.Value{
		"DummyResponseFailure": c.dummyResponseFailure, "DummyResponse": c.dummyResponse,
		"DummyTransaction": c.dummyTransaction, "TransformerResponse": c.transformerResponse,
		"TransformerTransaction": c.transformerTransaction, "unicode": py.Builtin("str"),
	} {
		setAttr(m, name, v)
	}
}
