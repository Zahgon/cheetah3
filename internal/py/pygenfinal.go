// Ported from CPython 3.12 (Objects/genobject.c: _PyGen_Finalize, gen_close) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// Finalizing paused generators nothing refers to any more. CPython finalizes a generator when its
// last reference goes: a paused one is closed, GeneratorExit raised at its yield so that its
// finally blocks and the __exit__ of its with statements run, and what that raises is reported as
// unraisable. Without reference counts, the interpreter finds those generators at the points of
// the program where CPython's reference counting would have dropped them, and at the start of each
// run of Python code from Go: there it collects the garbage (runtime.GC, which returns once the
// unreachable objects are known) and closes the paused generators whose objects are gone, in the
// order they were made, on its own goroutine. Which generators are unreachable at a given point of
// the program does not depend on when Go's collector would have run.

package py

import (
	"runtime"
	"slices"
	"weak"
)

// pausedGen is a paused generator: started, not finished, and the weak
// reference to its object, which tells when Python code can no longer reach
// it.
type pausedGen struct {
	core   *genCore
	handle weak.Pointer[genV]
}

// frameCleared unwinds the body of a generator whose frame is cleared: a
// panic raised at its paused yield and recovered where the body began, so
// that none of the body's code runs on the way (no except handler, finally
// block or __exit__), as CPython clears the frame of a generator that
// ignored the GeneratorExit its finalization raised.
type frameCleared struct{}

// pause records a generator that has just yielded as paused, the first time.
func pause(g *genCore) {
	if g.regIndex >= 0 {
		return
	}
	g.regIndex = len(interp.paused)
	interp.paused = append(interp.paused, pausedGen{core: g, handle: g.handle})
	if owner := g.owner.Value(); owner != nil {
		owner.pausedMade++
	}
}

// unpause forgets a generator that is no longer paused.
func unpause(g *genCore) {
	i := g.regIndex
	if i < 0 {
		return
	}
	last := len(interp.paused) - 1
	interp.paused[i] = interp.paused[last]
	interp.paused[i].core.regIndex = i
	// The vacated slot is cleared so that it does not keep the generator
	// alive.
	interp.paused[last] = pausedGen{}
	interp.paused = interp.paused[:last]
	g.regIndex = -1
	if owner := g.owner.Value(); owner != nil {
		owner.pausedMade--
	}
}

// isPausedGen reports whether v is a paused generator, which dropping the
// last reference to finalizes.
func isPausedGen(v Value) bool {
	g, ok := v.(*genV)
	return ok && g.regIndex >= 0
}

// peekAttr is the value an attribute store or delete replaces in an
// instance's own dict, nil when there is none.
func peekAttr(o Value, name string) Value {
	if x, ok := o.(*instV); ok && x.dict != nil {
		v, _ := x.dict.getStr(name)
		return v
	}
	return nil
}

// peekItem is the value an item store or delete replaces in a dict with a
// str or int key or a list, nil when there is none or finding it could run
// Python code.
func peekItem(o, k Value) Value {
	switch x := o.(type) {
	case *dictV:
		switch k.(type) {
		case strV, intV:
			// Hashing and comparing a str or an int cannot fail.
			if v, ok, err := x.get(k); err == nil && ok {
				return v
			}
		}
	case *listV:
		if i, ok := k.(intV); ok && i.v.IsInt64() {
			n := i.v.Int64()
			if n < 0 {
				n += int64(len(x.items))
			}
			if n >= 0 && n < int64(len(x.items)) {
				return x.items[n]
			}
		}
	}
	return nil
}

// pausedSince reports whether a generator made after the first serial
// generators by code running in frame owner is paused.
func pausedSince(serial uint64, owner *frame) bool {
	if interp.generators == serial {
		return false
	}
	w := weak.Make(owner)
	for _, p := range interp.paused {
		if p.core.serial > serial && p.core.owner == w {
			return true
		}
	}
	return false
}

// tracebackOwnsPaused reports whether one of the frames the exception x
// left made a generator that is paused: frames an exception's traceback
// keeps, together with their variables, until the exception is dropped.
func tracebackOwnsPaused(x *excV) bool {
	if len(interp.paused) == 0 {
		return false
	}
	for _, t := range x.tb {
		if t.fr.pausedMade > 0 {
			return true
		}
	}
	return false
}

// freeChecks is the number of collections in a row that may find nothing
// to finalize before finalizeDropped starts passing over points, and
// maxCheckGap bounds how many it then passes over.
const (
	freeChecks  = 16
	maxCheckGap = 63
)

// finalizeDropped finalizes the paused generators Python code can no
// longer reach, oldest first, until none is left (finalizing one may drop
// others). It does nothing while it is already finalizing. A collection
// costs time in proportion to the heap: after freeChecks collections in a
// row that found nothing, the next points within the program's run are
// passed over, twice as many each time up to maxCheckGap, until a
// collection finds something again; the start of a run from Go (atStart)
// always collects. Which points are passed over depends on the program
// alone.
func finalizeDropped(atStart bool) {
	if interp.finalizing || len(interp.paused) == 0 {
		return
	}
	if interp.checkSkip > 0 && !atStart {
		interp.checkSkip--
		return
	}
	interp.finalizing = true
	defer func() { interp.finalizing = false }()
	found := false
	defer func() {
		switch {
		case found:
			interp.fruitless, interp.checkGap = 0, 0
		case interp.fruitless < freeChecks:
			interp.fruitless++
		default:
			interp.checkGap = min(2*interp.checkGap+1, maxCheckGap)
		}
		interp.checkSkip = interp.checkGap
	}()
	for len(interp.paused) > 0 {
		runtime.GC()
		var dropped []*genCore
		for _, p := range interp.paused {
			if p.handle.Value() == nil {
				dropped = append(dropped, p.core)
			}
		}
		if len(dropped) == 0 {
			return
		}
		found = true
		slices.SortFunc(dropped, func(a, b *genCore) int {
			switch {
			case a.serial < b.serial:
				return -1
			case a.serial > b.serial:
				return 1
			}
			return 0
		})
		for _, g := range dropped {
			finalizeGenerator(&genV{genCore: g})
		}
	}
}

// finalizeGenerator is _PyGen_Finalize of a paused generator: close() it,
// reporting what that raises as unraisable (RuntimeError "generator ignored
// GeneratorExit" for a body that yields again); the frame of a body that
// is still paused then is cleared.
func finalizeGenerator(g *genV) {
	if err := g.close(); err != nil {
		WriteUnraisable(g, err)
	}
	if !g.done {
		g.clearFrame()
	}
}

// clearFrame ends a paused body without running any more of its code: it
// unwinds from its yield (frameCleared) with its own exception state and
// frame, which are restored afterwards.
func (g *genCore) clearFrame() {
	outer := interp.handled
	interp.handled = append([]*excV(nil), g.state.handled...)
	g.state.handled = nil
	leave := g.frame.enter()
	g.finish()
	leave()
	g.frame.back = nil
	interp.handled = outer
}

// clearPaused ends the bodies of all paused generators without running
// their code, when the interpreter starts again.
func clearPaused() {
	for len(interp.paused) > 0 {
		interp.paused[len(interp.paused)-1].core.clearFrame()
	}
}
