// Ported from CPython 3.12 to Go, 2026-11-25.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0

package py

import (
	"bytes"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// TestDroppedGeneratorsFinalized leaves many generators paused inside try,
// with and except blocks and drops them from Go: the next run of Python
// code finalizes them, oldest first, running their __exit__ methods and
// finally blocks, ends their coroutines' goroutines, and leaves the
// exception state of the code around them untouched.
func TestDroppedGeneratorsFinalized(t *testing.T) {
	var out bytes.Buffer
	Init(Config{Stdout: &out})
	before := runtime.NumGoroutine()
	g := execSource(t, `
import sys
class CM:
    def __enter__(self): return self
    def __exit__(self, *a): print('exit', a[0].__name__)
def gen(i):
    try:
        with CM():
            try:
                raise ValueError(i)
            except ValueError:
                yield i
                yield i
    finally:
        print('finally', i)
def outer(i):
    yield from gen(i)
keep = []
for i in range(500):
    g = outer(i) if i % 2 else gen(i)
    next(g)
    keep.append(g)
`)
	if paused := runtime.NumGoroutine() - before; paused < 500 {
		t.Fatalf("only %d goroutines for 500 paused generators", paused)
	}
	if out.Len() != 0 {
		t.Fatalf("generators finalized while still referred to: %q", out.String())
	}
	if err := DelItem(g, String("keep")); err != nil {
		t.Fatal(err)
	}
	if err := DelItem(g, String("g")); err != nil {
		t.Fatal(err)
	}
	code, err := Compile("r = sys.exc_info()\n", "<t>", "exec")
	if err != nil {
		t.Fatal(err)
	}
	if err := code.Exec(g); err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	for i := 0; i < 500; i++ {
		want.WriteString("exit GeneratorExit\nfinally " + strconv.Itoa(i) + "\n")
	}
	if out.String() != want.String() {
		t.Errorf("finalizing the dropped generators printed %q...", firstLines(out.String(), 4))
	}
	if left := runtime.NumGoroutine() - before; left > 50 {
		t.Errorf("%d of the paused generators' goroutines are left", left)
	}
	if got := reprText(t, lookup(t, g, "r")); got != "(None, None, None)" {
		t.Errorf("exception state after the drops: %s", got)
	}
}

func firstLines(s string, n int) string {
	lines := strings.SplitN(s, "\n", n+1)
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

// TestGeneratorFinalizationPoints drops paused generators where CPython's
// reference counting finalizes them: at the return of the frame that holds
// them, at the rebinding or deletion of the name, attribute or item, at
// the end of a call taking one as a temporary argument, at the end of the
// handler of an exception whose traceback holds the frame, and when a for
// loop over one is left. The output is CPython 3.12's; a generator that
// yields again while being closed is reported on stderr and its frame is
// cleared without running more of its code.
func TestGeneratorFinalizationPoints(t *testing.T) {
	var out, errOut bytes.Buffer
	Init(Config{Stdout: &out, Stderr: &errOut})
	execSource(t, `
class CM:
    def __init__(self, n): self.n = n
    def __enter__(self): print('enter', self.n); return self
    def __exit__(self, *a): print('exit', self.n, a[0].__name__ if a[0] else None); return False
def gen(n):
    try:
        with CM(n):
            yield 1
            yield 2
    finally:
        print('finally', n)
def f():
    g = gen('local'); next(g)
    print('f returns')
    return 0
f(); print('after f')
g = gen('rebind'); next(g); g = None; print('after rebind')
g = gen('del'); next(g); del g; print('after del')
print(any(x > 0 for x in [1, 2, 3])); print('after any')
print(next(gen('next'))); print('after next')
def bad():
    try:
        yield 1
    finally:
        yield 2
        print('not reached')
b = bad(); next(b); b = None; print('after bad')
def raiser():
    try:
        yield 1
    finally:
        raise ValueError('in finally')
r = raiser(); next(r); r = None; print('after raiser')
lst = [gen('list')]; next(lst[0]); del lst[0]; print('after item')
class Holder: pass
h = Holder(); h.g = gen('attr'); next(h.g); h.g = 0; print('after attr')
def holder():
    hg = gen('exc')
    next(hg)
    raise KeyError('x')
try:
    holder()
except KeyError:
    print('handling')
print('after holder')
for x in gen('loop'):
    break
print('end')
`)
	want := `enter local
f returns
exit local GeneratorExit
finally local
after f
enter rebind
exit rebind GeneratorExit
finally rebind
after rebind
enter del
exit del GeneratorExit
finally del
after del
True
after any
enter next
exit next GeneratorExit
finally next
1
after next
after bad
after raiser
enter list
exit list GeneratorExit
finally list
after item
enter attr
exit attr GeneratorExit
finally attr
after attr
enter exc
handling
exit exc GeneratorExit
finally exc
after holder
enter loop
exit loop GeneratorExit
finally loop
end
`
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	for _, report := range []string{"Exception ignored in: <generator object bad at ",
		"RuntimeError: generator ignored GeneratorExit\n", "Exception ignored in: <generator object raiser at ",
		"ValueError: in finally\n"} {
		if !strings.Contains(errOut.String(), report) {
			t.Errorf("stderr %q lacks %q", errOut.String(), report)
		}
	}
}
