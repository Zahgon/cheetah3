// Ported from CPython 3.12 to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0

package py

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// hostRun is the directory a host case's files are laid out in, the first
// directory of sys.path and the working directory of its program. It is the
// directory the cases ran in under CPython: their expected outputs name it.
const hostRun = "/tmp/cheetah/run"

// hostCase is one line of testdata/host/*.jsonl, with what CPython 3.12 did
// with it.
type hostCase struct {
	ID     string            `json:"id"`
	Src    string            `json:"src"`
	Files  map[string]string `json:"files"`
	BFiles map[string]string `json:"bfiles"`
	Expect map[string]any    `json:"expect"`
}

// layOut empties the run directory and writes a case's files into it,
// those of bfiles given in hex.
func layOut(t *testing.T, files, bfiles map[string]string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Dir(hostRun)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(hostRun, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		path := filepath.Join(hostRun, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range files {
		write(name, []byte(text))
	}
	for name, h := range bfiles {
		data, err := hex.DecodeString(h)
		if err != nil {
			t.Fatal(err)
		}
		write(name, data)
	}
}

// runHostCase runs a case's program as __main__ with the module hostlib
// written in Go, and reports what was recorded for it under CPython: the
// output, and the exception that escaped with its traceback in the case's
// files, cause, context and syntax error position.
func runHostCase(t *testing.T, c hostCase) map[string]any {
	t.Helper()
	layOut(t, c.Files, c.BFiles)
	if err := os.Chdir(hostRun); err != nil {
		t.Fatal(err)
	}
	installHostlib()
	var out bytes.Buffer
	Init(Config{Stdout: &out, Path: []string{hostRun}})
	main := hostRun + "/main.py"
	r := map[string]any{}
	code, err := Compile(c.Src, main, "exec")
	if err == nil {
		err = code.Exec(StrDict([]string{"__name__", "__file__"}, []Value{String("__main__"), String(main)}))
	}
	if err != nil {
		e := err.(*Error)
		r["exc"] = []any{e.Class, e.Text}
		tb := [][]any{}
		for _, f := range Traceback(err) {
			if strings.HasPrefix(f.Filename, hostRun+"/") {
				tb = append(tb, []any{f.Filename, f.Name, f.Lineno})
			}
		}
		r["tb"] = tb
		for _, link := range []string{"__cause__", "__context__"} {
			if v, err := GetAttr(e.Value(), link); err == nil && !IsNone(v) {
				r[link[2:len(link)-2]] = TypeName(v)
			}
		}
		if si, ok := e.Syntax(); ok {
			r["syn"] = []any{si.Msg, si.Lineno, si.Offset}
		}
	}
	r["out"] = out.String()
	return r
}

// TestHost runs the programs of testdata/host, which use classes and
// functions written in Go (hostlib), modules imported from files, frames,
// tracebacks and the standard modules, and compares each outcome with what
// CPython did with the Python twin of hostlib.
func TestHost(t *testing.T) {
	if err := os.MkdirAll(hostRun, 0o755); err != nil {
		t.Skipf("cannot make %s: %v", hostRun, err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(wd); err != nil {
			t.Error(err)
		}
	}()
	dir := filepath.Join(wd, "testdata", "host")
	if d := os.Getenv("PYHOST_DIR"); d != "" {
		// Another directory of recorded cases, such as a larger sweep.
		dir = filepath.Join(wd, d)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no case files in " + dir)
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		total, bad := 0, 0
		for sc.Scan() {
			var c hostCase
			if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
				t.Fatal(err)
			}
			total++
			got := jsonRoundTrip(t, runHostCase(t, c))
			for _, f := range []string{"out", "exc", "tb", "cause", "context", "syn"} {
				if !reflect.DeepEqual(got[f], c.Expect[f]) {
					bad++
					if bad <= 25 {
						msg := jsonText(got[f]) + "\n  want " + jsonText(c.Expect[f])
						if f == "out" {
							g, _ := got[f].(string)
							w, _ := c.Expect[f].(string)
							msg = firstDifference(g, w) + "\n  exception " + jsonText(got["exc"]) + jsonText(got["tb"])
						}
						t.Errorf("%s %s: %s is %s", filepath.Base(path), c.ID, f, msg)
					}
					break
				}
			}
		}
		if err := sc.Err(); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d of %d cases identical", filepath.Base(path), total-bad, total)
	}
	if err := os.RemoveAll(filepath.Dir(hostRun)); err != nil {
		t.Error(err)
	}
}
