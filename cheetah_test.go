// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Tests) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// The fixtures of testdata were recorded with the original Cheetah on CPython
// 3.12.15.

type fixture struct {
	Name       string  `json:"name"`
	Src        string  `json:"src"`
	SearchList any     `json:"searchList"`
	Settings   any     `json:"settings"`
	Out        *string `json:"out"`
	Code       *string `json:"code"`
	Class      string  `json:"error"`
	Msg        *string `json:"msg"`
	Syntax     string  `json:"syntax"`
	StrError   string  `json:"strError"`
}

func loadFixtures(t *testing.T, name string) []fixture {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var out []fixture
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// jsonValue makes the Python value of a decoded JSON value.
func jsonValue(v any) Value {
	switch x := v.(type) {
	case nil:
		return None()
	case bool:
		return Bool(x)
	case float64:
		return Int(int64(x))
	case string:
		return String(x)
	case []any:
		items := make([]Value, len(x))
		for i, e := range x {
			items[i] = jsonValue(e)
		}
		return List(items...)
	case map[string]any:
		if f, ok := x["f"].(string); ok {
			v, err := strconv.ParseFloat(f, 64)
			if err != nil {
				panic(err)
			}
			return Float(v)
		}
		var keys, values []Value
		for _, pair := range x["d"].([]any) {
			kv := pair.([]any)
			keys = append(keys, jsonValue(kv[0]))
			values = append(values, jsonValue(kv[1]))
		}
		d, err := NewDict(keys, values)
		if err != nil {
			panic(err)
		}
		return d
	}
	panic("unexpected JSON value")
}

// checkError compares a failure with the recorded one.
func checkError(t *testing.T, f fixture, err error) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Errorf("%s: error %v is not an *Error", f.Name, err)
		return
	}
	if e.Class != f.Class {
		t.Errorf("%s: error class %s, want %s (%s)", f.Name, e.Class, f.Class, e.Message)
		return
	}
	switch {
	case f.Syntax != "":
		if e.SyntaxMsg != f.Syntax {
			t.Errorf("%s: syntax message %q, want %q", f.Name, e.SyntaxMsg, f.Syntax)
		}
	case f.Msg != nil:
		if e.Message != *f.Msg {
			t.Errorf("%s: message\n%q\nwant\n%q", f.Name, e.Message, *f.Msg)
		}
	}
}

func TestRender(t *testing.T) {
	for _, f := range loadFixtures(t, "render.json") {
		opts := Options{SearchList: []Value{jsonValue(f.SearchList)}}
		if m, ok := f.Settings.(map[string]any); ok {
			for _, pair := range m["d"].([]any) {
				kv := pair.([]any)
				opts.CompilerSettings = append(opts.CompilerSettings, Var{Name: kv[0].(string), Value: jsonValue(kv[1])})
			}
		}
		tpl, err := NewTemplate(f.Src, opts)
		var out string
		if err == nil {
			out, err = tpl.Render()
		}
		if f.Out != nil {
			if err != nil {
				t.Errorf("%s: %v", f.Name, err)
			} else if out != *f.Out {
				t.Errorf("%s: output %q, want %q", f.Name, out, *f.Out)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: rendered %q, want %s", f.Name, out, f.Class)
			continue
		}
		checkError(t, f, err)
	}
}

// regionID matches the names of the cache, call, capture and filter regions,
// whose digits the original draws at random.
var regionID = regexp.MustCompile(`_[1-9][0-9]{7}([^0-9]|$)`)

func normalizeIDs(code string) string {
	ids := map[string]string{}
	return regionID.ReplaceAllStringFunc(code, func(m string) string {
		id, rest := m[:9], m[9:]
		if _, ok := ids[id]; !ok {
			ids[id] = "_ID" + strconv.Itoa(len(ids))
		}
		return ids[id] + rest
	})
}

var stampLine = regexp.MustCompile(`(?m)^__CHEETAH_gen(Time|Timestamp)__ = .*\n`)

func TestGeneratedCode(t *testing.T) {
	for _, f := range loadFixtures(t, "compile.json") {
		var code string
		err := guard(func() {
			settings := py.EmptyDict()
			for _, pair := range f.Settings.([]any) {
				kv := pair.([]any)
				check(py.SetItem(settings, py.String(kv[0].(string)), unwrap(jsonValue(kv[1]))))
			}
			src := f.Src
			mc := newModuleCompiler(compileSource{source: &src, moduleName: "DynamicallyCompiledCheetahTemplate",
				settings: settings})
			code, _ = mc.generatedCode()
		})
		if f.Code != nil {
			if err != nil {
				t.Errorf("%s: %v", f.Name, err)
				continue
			}
			got := normalizeIDs(stampLine.ReplaceAllString(code, ""))
			if want := normalizeIDs(*f.Code); got != want {
				t.Errorf("%s: generated code differs from the original's", f.Name)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: compiled, want %s", f.Name, f.Class)
			continue
		}
		if f.StrError != "" {
			var pe *py.Error
			if !errors.As(err, &pe) || pe.Class != f.Class {
				t.Errorf("%s: error %v, want %s", f.Name, err, f.Class)
			}
			continue
		}
		checkError(t, f, publicError(err))
	}
}

func TestAPI(t *testing.T) {
	if err := AddModule("apihelpers", "def twice(x):\n    return x * 2\n"); err != nil {
		t.Fatal(err)
	}
	cls, err := Compile("#from apihelpers import twice\n#def show(n)\n${twice(n)}#slurp\n#end def\n$show(4)",
		CompileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := cls.New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := tpl.Render(); err != nil || out != "8" {
		t.Errorf("Render() = %q, %v", out, err)
	}
	v, err := tpl.Call("show", []Value{String("ab")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := Repr(v); err != nil || r != "'abab'" {
		t.Errorf("Call(show) = %s, %v", r, err)
	}
	_, err = tpl.Call("show", nil, nil)
	var e *Error
	if !errors.As(err, &e) || e.Class != "TypeError" || e.Method != "" {
		t.Errorf("Call(show) without arguments: %#v", err)
	}
	_, err = NewTemplate("$nothere", Options{})
	if err != nil {
		t.Fatal(err)
	}
	tpl, err = NewTemplate("x $nothere", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tpl.Render(); !errors.As(err, &e) || e.Class != "NotFound" || e.Method != "respond" ||
		e.Message != "cannot find 'nothere'" {
		t.Errorf("Render of a missing name: %#v", err)
	}
}
