// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/SourceReader.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"strconv"

	"github.com/CheetahTemplate3/cheetah-go/internal/pyuni"
)

// sourceReader is Cheetah's SourceReader: a cursor over the template source
// with a break point, bookmarks and the line tables used for error reports.
// Positions are code point indices, as in Python.
type sourceReader struct {
	src        []rune
	filename   string // "" when the source does not come from a file
	srcLen     int    // the length of the source the reader was made with
	breakPoint int
	pos        int
	eols, bols []int
	lines      []string // src.splitlines(), computed on first use
}

func newSourceReader(src []rune, filename string) *sourceReader {
	r := &sourceReader{src: src, filename: filename, srcLen: len(src), breakPoint: len(src)}
	for pos := 0; pos < r.breakPoint; {
		start, end := r.eolMatch(pos)
		r.eols = append(r.eols, start)
		pos = end
	}
	for _, pos := range r.eols {
		r.bols = append(r.bols, r.findBOL(pos))
	}
	return r
}

// eolMatch is EOLZre.search(src, pos): the span of the first line ending at
// or after pos, or the empty span at the end of the source.
func (r *sourceReader) eolMatch(pos int) (int, int) {
	for i := pos; i < len(r.src); i++ {
		switch r.src[i] {
		case '\r':
			if i+1 < len(r.src) && r.src[i+1] == '\n' {
				return i, i + 2
			}
			return i, i + 1
		case '\n':
			return i, i + 1
		}
	}
	return len(r.src), len(r.src)
}

// length is len(reader): the break point.
func (r *sourceReader) length() int { return r.breakPoint }

// slice is reader[i:j], which checks the stop position.
func (r *sourceReader) slice(i, j int) string {
	r.checkPos(j)
	return pySlice(r.src, i, j)
}

// pySlice is s[i:j] for non-negative or negative i and j, as Python slices.
func pySlice(s []rune, i, j int) string {
	n := len(s)
	if i < 0 {
		i = max(i+n, 0)
	}
	if j < 0 {
		j = max(j+n, 0)
	}
	i, j = min(i, n), min(j, n)
	if i >= j {
		return ""
	}
	return string(s[i:j])
}

func (r *sourceReader) splitlines() []string {
	if r.lines == nil {
		r.lines = pyuni.SplitLines(string(r.src), false)
	}
	return r.lines
}

// lineNum returns the index of the line holding pos, or -1 where Python's
// loop falls through and returns None.
func (r *sourceReader) lineNum(pos int) int {
	for i := range r.bols {
		if pos >= r.bols[i] && pos <= r.eols[i] {
			return i
		}
	}
	return -1
}

func (r *sourceReader) getRowCol(pos int) (int, int) {
	n := r.lineNum(pos)
	if n < 0 {
		raise(pyErr("TypeError", "list indices must be integers or slices, not NoneType"))
	}
	return n + 1, pos - r.bols[n] + 1
}

// rowColLine is getRowColLine(pos).
func (r *sourceReader) rowColLine(pos int) (int, int, string) {
	row, col := r.getRowCol(pos)
	lines := r.splitlines()
	return row, col, lineAt(lines, row-1)
}

func (r *sourceReader) setPos(pos int) {
	r.checkPos(pos)
	r.pos = pos
}

func (r *sourceReader) validPos(pos int) bool { return pos <= r.breakPoint && pos >= 0 }

func (r *sourceReader) checkPos(pos int) {
	if !(pos <= r.breakPoint) {
		raise(sourceReaderError("pos (" + strconv.Itoa(pos) + ") is invalid: beyond the stream's end (" +
			strconv.Itoa(r.breakPoint-1) + ")"))
	} else if !(pos >= 0) {
		raise(sourceReaderError("pos (" + strconv.Itoa(pos) + ") is invalid: less than 0"))
	}
}

func (r *sourceReader) setBreakPoint(pos int) {
	if pos > r.srcLen {
		raise(sourceReaderError("New breakpoint (" + strconv.Itoa(pos) +
			") is invalid: beyond the end of stream's source string (" + strconv.Itoa(r.srcLen) + ")"))
	} else if !(pos >= 0) {
		raise(sourceReaderError("New breakpoint (" + strconv.Itoa(pos) + ") is invalid: less than 0"))
	}
	r.breakPoint = pos
}

func (r *sourceReader) atEnd() bool { return r.pos >= r.breakPoint }

// char is self._src[i] for a position the caller has checked against the
// break point only: the source may end before it, which raises IndexError.
func (r *sourceReader) char(i int) rune {
	if i < 0 {
		i += len(r.src)
	}
	if i < 0 || i >= len(r.src) {
		raise(pyErr("IndexError", "string index out of range"))
	}
	return r.src[i]
}

func (r *sourceReader) peek() rune { return r.peekAt(0) }

func (r *sourceReader) peekAt(offset int) rune {
	r.checkPos(r.pos + offset)
	return r.char(r.pos + offset)
}

func (r *sourceReader) getc() rune {
	pos := r.pos
	if r.validPos(pos + 1) {
		r.pos++
	}
	return r.char(pos)
}

func (r *sourceReader) advance(offset int) {
	r.checkPos(r.pos + offset)
	r.pos += offset
}

func (r *sourceReader) rev(offset int) {
	r.checkPos(r.pos - offset)
	r.pos -= offset
}

// readTo moves to the position to and returns the source from start to it.
func (r *sourceReader) readTo(to, start int) string {
	r.checkPos(to)
	r.pos = to
	return pySlice(r.src, start, to)
}

// readToEOL reads from the current position to the end of the line, the line
// ending included when gobble is set.
func (r *sourceReader) readToEOL(gobble bool) string {
	start, end := r.eolMatch(r.pos)
	if gobble {
		return r.readTo(end, r.pos)
	}
	return r.readTo(start, r.pos)
}

// find is src.find(it, pos).
func (r *sourceReader) find(it string, pos int) int { return runeFind(r.src, []rune(it), pos) }

// startswith is the reader's startswith(it): whether src.find(it, pos) is
// the current position.
func (r *sourceReader) startswith(it string) bool { return r.find(it, r.pos) == r.pos }

func (r *sourceReader) findBOL(pos int) int {
	bol := 0
	for i := min(pos, len(r.src)) - 1; i >= 0; i-- {
		if r.src[i] == '\n' || r.src[i] == '\r' {
			bol = i + 1
			break
		}
	}
	return bol
}

func (r *sourceReader) findEOL(gobble bool) int { return r.findEOLAt(r.pos, gobble) }

func (r *sourceReader) findEOLAt(pos int, gobble bool) int {
	start, end := r.eolMatch(pos)
	if gobble {
		return end
	}
	return start
}

func (r *sourceReader) isLineClearToPos(pos int) bool {
	r.checkPos(pos)
	bol := r.findBOL(r.pos)
	return bol == pos || pyuni.IsSpaceString(pySlice(r.src, bol, pos))
}

func isWS(c rune, chars string) bool {
	for _, w := range chars {
		if c == w {
			return true
		}
	}
	return false
}

const blanks = " \f\t"

func (r *sourceReader) matchWhiteSpace(chars string) bool {
	return !r.atEnd() && isWS(r.peek(), chars)
}

// getWhiteSpace reads up to limit (all when limit is negative) characters of
// chars.
func (r *sourceReader) getWhiteSpace(limit int, chars string) string {
	if !r.matchWhiteSpace(chars) {
		return ""
	}
	start := r.pos
	bp := r.breakPoint
	if limit >= 0 {
		bp = min(bp, r.pos+limit)
	}
	for r.pos < bp {
		r.advance(1)
		if !r.matchWhiteSpace(chars) {
			break
		}
	}
	return pySlice(r.src, start, r.pos)
}

// ws is getWhiteSpace() with its defaults.
func (r *sourceReader) ws() string { return r.getWhiteSpace(-1, blanks) }

// runeFind is s.find(sub, start) on code points.
func runeFind(s, sub []rune, start int) int {
	if start < 0 {
		start = max(start+len(s), 0)
	}
	for i := start; i+len(sub) <= len(s); i++ {
		if runesAt(s, i, sub) {
			return i
		}
	}
	return -1
}

func runesAt(s []rune, i int, sub []rune) bool {
	if i+len(sub) > len(s) {
		return false
	}
	for k, c := range sub {
		if s[i+k] != c {
			return false
		}
	}
	return true
}

// lineAt is lines[i] with Python's IndexError.
func lineAt(lines []string, i int) string {
	if i < 0 {
		i += len(lines)
	}
	if i < 0 || i >= len(lines) {
		raise(pyErr("IndexError", "list index out of range"))
	}
	return lines[i]
}
