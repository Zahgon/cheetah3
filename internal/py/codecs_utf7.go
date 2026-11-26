// Ported from CPython 3.12 (Objects/unicodeobject.c) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0

package py

import (
	"strings"
)

// The UTF-7 codec of RFC 2152 as CPython implements it: characters of
// sets D and O and whitespace are written as themselves, '+' as "+-", and
// every other character in a base-64 shift sequence of UTF-16 code units.

const base64Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// utf7Category classifies the ASCII characters: 0 for set D (alphanumeric
// and '(),-./:?), 1 for set O, 2 for whitespace, 3 for those that are always
// base-64 encoded.
var utf7Category = [128]byte{
	3, 3, 3, 3, 3, 3, 3, 3, 3, 2, 2, 3, 3, 2, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	2, 1, 1, 1, 1, 1, 1, 0, 0, 0, 1, 3, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 0,
	1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 3, 1, 1, 1,
	1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 3, 3,
}

func isBase64(c rune) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/'
}

func fromBase64(c byte) uint32 {
	return uint32(strings.IndexByte(base64Alphabet, c))
}

// utf7Direct reports whether the encoder writes a character as itself:
// sets D and O and whitespace.
func utf7Direct(c rune) bool {
	return c > 0 && c < 128 && utf7Category[c] < 3
}

// encodeUTF7 is _PyUnicode_EncodeUTF7 with sets O and whitespace written
// directly; every code point, a lone surrogate included, can be encoded.
func encodeUTF7(text []rune) []byte {
	var out []byte
	inShift := false
	bits := 0
	var buf uint32
	put := func(unit uint32) {
		bits += 16
		buf = buf<<16 | unit
		for bits >= 6 {
			out = append(out, base64Alphabet[(buf>>(bits-6))&0x3f])
			bits -= 6
		}
	}
	for _, ch := range text {
		if inShift && utf7Direct(ch) {
			if bits > 0 {
				out = append(out, base64Alphabet[(buf<<(6-bits))&0x3f])
				buf, bits = 0, 0
			}
			inShift = false
			// A character outside the base-64 set ends the shift
			// sequence by itself; '-' and base-64 characters need a '-'.
			if isBase64(ch) || ch == '-' {
				out = append(out, '-')
			}
			out = append(out, byte(ch))
			continue
		}
		if !inShift {
			switch {
			case ch == '+':
				out = append(out, '+', '-')
				continue
			case utf7Direct(ch):
				out = append(out, byte(ch))
				continue
			}
			out = append(out, '+')
			inShift = true
		}
		if ch >= 0x10000 {
			put(uint32(0xD800 | (ch-0x10000)>>10))
			ch = 0xDC00 | (ch-0x10000)&0x3ff
		}
		put(uint32(ch))
	}
	if bits > 0 {
		out = append(out, base64Alphabet[(buf<<(6-bits))&0x3f])
	}
	if inShift {
		out = append(out, '-')
	}
	return out
}

// decodeUTF7 is PyUnicode_DecodeUTF7Stateful. Without final an unfinished
// shift sequence at the end is left undecoded; consumed counts the bytes
// decoded. Errors name the codec "utf7", as CPython's do.
func decodeUTF7(b []byte, errors string, final bool) (string, int, error) {
	const name = "utf7"
	var sb strings.Builder
	write := func(r rune) { sb.Write(appendRune(nil, r)) }
	inShift := false
	bits := 0
	var buf uint32
	var surrogate rune
	start, shiftOutStart := 0, 0
	i := 0
	fail := func(end int, reason string) error {
		next, err := decodeFailure(&sb, errors, name, b, start, end, reason)
		i = next
		return err
	}
	for i < len(b) {
		ch := b[i]
		switch {
		case inShift && isBase64(rune(ch)):
			buf = buf<<6 | fromBase64(ch)
			bits += 6
			i++
			if bits < 16 {
				continue
			}
			unit := rune(buf >> (bits - 16))
			bits -= 16
			buf &= 1<<bits - 1
			if surrogate != 0 {
				if unit >= 0xDC00 && unit <= 0xDFFF {
					write(0x10000 + (surrogate-0xD800)<<10 + (unit - 0xDC00))
					surrogate = 0
					continue
				}
				write(surrogate)
				surrogate = 0
			}
			if unit >= 0xD800 && unit <= 0xDBFF {
				surrogate = unit
			} else {
				write(unit)
			}
		case inShift:
			// Leaving a base-64 section.
			inShift = false
			if bits > 6 {
				if err := fail(i+1, "partial character in shift sequence"); err != nil {
					return "", 0, err
				}
				continue
			}
			if buf != 0 {
				if err := fail(i+1, "non-zero padding bits in shift sequence"); err != nil {
					return "", 0, err
				}
				continue
			}
			if surrogate != 0 && ch < 128 && ch != '+' {
				write(surrogate)
			}
			surrogate = 0
			if ch == '-' {
				// The '-' ending a shift sequence is absorbed.
				i++
			}
		case ch == '+':
			start = i
			i++
			switch {
			case i < len(b) && b[i] == '-':
				i++
				write('+')
			case i < len(b) && !isBase64(rune(b[i])):
				i++
				if err := fail(i, "ill-formed sequence"); err != nil {
					return "", 0, err
				}
			default:
				inShift, surrogate = true, 0
				shiftOutStart = sb.Len()
				bits, buf = 0, 0
			}
		case ch < 128:
			i++
			write(rune(ch))
		default:
			start = i
			i++
			if err := fail(i, "unexpected special character"); err != nil {
				return "", 0, err
			}
		}
	}
	if inShift && final {
		inShift = false
		if surrogate != 0 || bits >= 6 || bits > 0 && buf != 0 {
			if err := fail(len(b), "unterminated shift sequence"); err != nil {
				return "", 0, err
			}
		}
	}
	if inShift {
		// The output of the unfinished shift sequence is backed off.
		return sb.String()[:shiftOutStart], start, nil
	}
	return sb.String(), i, nil
}
