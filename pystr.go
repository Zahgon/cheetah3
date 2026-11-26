// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Parser.py, Cheetah/Compiler.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

// The str operations of Cheetah's parser and compiler that the pyuni package does not
// provide.

// lastRune is s[-1], with the IndexError of an empty s.
func lastRune(s string) rune {
	if s == "" {
		raise(pyErr("IndexError", "string index out of range"))
	}
	rs := []rune(s)
	return rs[len(rs)-1]
}

// dropLastRune is s[:-1].
func dropLastRune(s string) string {
	rs := []rune(s)
	if len(rs) == 0 {
		return ""
	}
	return string(rs[:len(rs)-1])
}
