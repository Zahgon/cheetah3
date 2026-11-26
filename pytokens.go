// Ported from CPython 3.12 to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// The regular expressions of CPython 3.12's Lib/tokenize.py that Cheetah's
// parser matches Python tokens with (tokenize.PseudoToken, compiled as
// tokenize._compile does) and that its settings reader recognises numbers
// with (tokenize.Number).

package cheetah

import (
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/pyre"
)

func reGroup(choices ...string) string { return "(" + strings.Join(choices, "|") + ")" }
func reMaybe(choices ...string) string { return reGroup(choices...) + "?" }

const (
	tokWhitespace = `[ \f\t]*`
	tokComment    = `#[^\r\n]*`
	tokName       = `\w+`
	tokHexnumber  = `0[xX](?:_?[0-9a-fA-F])+`
	tokBinnumber  = `0[bB](?:_?[01])+`
	tokOctnumber  = `0[oO](?:_?[0-7])+`
	tokDecnumber  = `(?:0(?:_?0)*|[1-9](?:_?[0-9])*)`
	tokExponent   = `[eE][-+]?[0-9](?:_?[0-9])*`
	tokExpfloat   = `[0-9](?:_?[0-9])*` + tokExponent
)

var (
	tokIntnumber   = reGroup(tokHexnumber, tokBinnumber, tokOctnumber, tokDecnumber)
	tokPointfloat  = reGroup(`[0-9](?:_?[0-9])*\.(?:[0-9](?:_?[0-9])*)?`, `\.[0-9](?:_?[0-9])*`) + reMaybe(tokExponent)
	tokFloatnumber = reGroup(tokPointfloat, tokExpfloat)
	tokImagnumber  = reGroup(`[0-9](?:_?[0-9])*[jJ]`, tokFloatnumber+`[jJ]`)
	// tokNumber is tokenize.Number.
	tokNumber = reGroup(tokImagnumber, tokFloatnumber, tokIntnumber)
)

// stringPrefixes is tokenize._all_string_prefixes(): the empty prefix and
// every case and order variant of b, r, u, f, br and fr. (tokenize builds a
// set; the order of the alternatives does not change what the group matches,
// since at most one of them can end where the quotes begin.)
func stringPrefixes() []string {
	seen := map[string]bool{"": true}
	out := []string{""}
	var permute func(prefix, rest string)
	permute = func(prefix, rest string) {
		if rest == "" {
			for _, v := range caseVariants(prefix) {
				if !seen[v] {
					seen[v] = true
					out = append(out, v)
				}
			}
			return
		}
		for i, c := range rest {
			permute(prefix+string(c), rest[:i]+rest[i+1:])
		}
	}
	for _, p := range []string{"b", "r", "u", "f", "br", "fr"} {
		permute("", p)
	}
	return out
}

func caseVariants(s string) []string {
	if s == "" {
		return []string{""}
	}
	var out []string
	for _, tail := range caseVariants(s[1:]) {
		out = append(out, s[:1]+tail, strings.ToUpper(s[:1])+tail)
	}
	return out
}

// exactTokens is token.EXACT_TOKEN_TYPES, sorted in reverse as tokenize
// orders them so that a long operator comes before its prefixes.
var exactTokens = []string{
	"~", "}", "|=", "|", "{", "^=", "^", "]", "[", "@=", "@", ">>=", ">>", ">=", ">", "==", "=",
	"<=", "<<=", "<<", "<", ";", ":=", ":", "/=", "//=", "//", "/", "...", ".", "->", "-=", "-",
	",", "+=", "+", "*=", "**=", "**", "*", ")", "(", "&=", "&", "%=", "%", "!=", "!",
}

// pseudoTokenPattern is tokenize.PseudoToken.
func pseudoTokenPattern() string {
	prefix := reGroup(stringPrefixes()...)
	triple := reGroup(prefix+"'''", prefix+`"""`)
	special := make([]string, len(exactTokens))
	for i, t := range exactTokens {
		special[i] = pyre.Escape(t)
	}
	funny := reGroup(`\r?\n`, reGroup(special...))
	contStr := reGroup(prefix+`'[^\n'\\]*(?:\\.[^\n'\\]*)*`+reGroup("'", `\\\r?\n`),
		prefix+`"[^\n"\\]*(?:\\.[^\n"\\]*)*`+reGroup(`"`, `\\\r?\n`))
	pseudoExtras := reGroup(`\\\r?\n|\Z`, tokComment, triple)
	return tokWhitespace + reGroup(pseudoExtras, tokNumber, funny, contStr, tokName)
}
