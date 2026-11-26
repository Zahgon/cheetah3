// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Parser.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"strconv"
	"strings"
	"sync"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyre"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyuni"
)

const (
	identchars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_"
	namechars  = identchars + "0123456789"
	single3    = "'''"
	double3    = `"""`
)

const (
	setLocal = iota
	setGlobal
	setModule
)

var (
	// The Python operators getOperator and getAssignmentOperator accept.
	assignmentOps = []string{"=", "+=", "-=", "/=", "*=", "**=", "^=", "%=", ">>=", "<<=", "&=", "|="}
	operators     = append(append([]string{"**", "+", "-", "~", "+", "-", "/", "//", "%", ">>", "<<", "&", "|", "^"},
		assignmentOps...), "<", ">", "==", "!=", "<=", ">=", "<>", "is", "in", "and", "or", "not")

	tripleQuotedStringStarts = []string{"'''", `"""`,
		"r'''", `r"""`, "R'''", `R"""`,
		"u'''", `u"""`, "U'''", `U"""`,
		"ur'''", `ur"""`, "Ur'''", `Ur"""`,
		"uR'''", `uR"""`, "UR'''", `UR"""`}

	closurePairs    = map[rune]rune{')': '(', ']': '[', '}': '{'}
	closurePairsRev = map[rune]rune{'(': ')', '[': ']', '{': '}'}

	escapeRE           = pyre.MustCompile(`([\$\^\*\+\.\?\{\}\[\]\(\)\|\\])`, 0)
	identRE            = pyre.MustCompile(`[a-zA-Z_][a-zA-Z_0-9]*`, 0)
	parserEOLre        = pyre.MustCompile(`(?:\r\n|\r|\n)`, 0)
	specialVarRE       = pyre.MustCompile(`([a-zA-z_]+)@`, 0)
	unicodeDirectiveRE = pyre.MustCompile(`(?:^|\r\n|\r|\n)\s*#\s{0,5}unicode[:\s]*([-\w.]*)\s*(?:\r\n|\r|\n)`,
		pyre.MULTILINE)
	encodingDirectiveRE = pyre.MustCompile(`(?:^|\r\n|\r|\n)\s*#\s{0,5}encoding[:\s]*([-\w.]*)\s*(?:\r\n|\r|\n)`,
		pyre.MULTILINE)
	escapedNewlineRE = pyre.MustCompile(`(?<!\\)((\\\\)*)\\(n|012)`, 0)

	pseudoprog = pyre.MustCompile(pseudoTokenPattern(), 0)
)

const escCharLookBehind = `(?:(?<=\A)|(?<!\\))`

// tripleQuotedStringRE is makeTripleQuoteRe for each start of
// tripleQuotedStringStarts.
var tripleQuotedStringRE = func() map[string]*pyre.Pattern {
	m := map[string]*pyre.Pattern{}
	for _, start := range tripleQuotedStringStarts {
		end := start[len(start)-3:]
		m[start] = pyre.MustCompile(`(?:`+escapeRegexChars(start)+`).*?(?:`+escapeRegexChars(end)+`)`, pyre.DOTALL)
	}
	return m
}()

var (
	regexCacheMu sync.Mutex
	regexCache   = map[string]*pyre.Pattern{}
)

// cachedRegex is Parser.cachedRegex: re.compile with a cache keyed by the
// pattern.
func cachedRegex(pattern string) *pyre.Pattern {
	regexCacheMu.Lock()
	defer regexCacheMu.Unlock()
	if p, ok := regexCache[pattern]; ok {
		return p
	}
	p, err := pyre.Compile(pattern, 0)
	if err != nil {
		raise(reError(err))
	}
	regexCache[pattern] = p
	return p
}

// escapeRegexChars returns txt with the characters special in regular
// expressions escaped.
func escapeRegexChars(txt string) string {
	out, err := escapeRE.Sub(`\\\1`, []rune(txt), 0)
	if err != nil {
		raise(reError(err))
	}
	return out
}

func inStrings(s string, list []string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// enclosure is an open bracket and its position.
type enclosure struct {
	char rune
	pos  int
}

// argList is ArgList: the arguments of a #def signature or of a directive,
// with their default values as source text.
type argList struct {
	arguments []string
	defaults  []*string
	count     int
}

func (a *argList) addArgument(name string) {
	a.arguments = append(a.arguments, name)
	a.defaults = append(a.defaults, nil)
}

func (a *argList) next() { a.count++ }

func (a *argList) addDefault(token string) {
	if a.count >= len(a.defaults) {
		raise(pyErr("IndexError", "list index out of range"))
	}
	if a.defaults[a.count] == nil {
		s := ""
		a.defaults[a.count] = &s
	}
	*a.defaults[a.count] += token
}

// defArg is one (name, default) pair of ArgList.merge(): def is nil for None.
type defArg struct {
	name string
	def  *string
}

// merge is ArgList.merge(): zip_longest of the stripped names and the
// stripped non-empty defaults.
func (a *argList) merge() []defArg {
	n := max(len(a.arguments), len(a.defaults))
	out := make([]defArg, n)
	for i := range n {
		if i < len(a.arguments) {
			out[i].name = pyuni.Strip(a.arguments[i])
		}
		if i < len(a.defaults) && a.defaults[i] != nil {
			if d := pyuni.Strip(*a.defaults[i]); d != "" {
				out[i].def = &d
			}
		}
	}
	return out
}

// nameChunk is one (dottedName, autoCall, rest) part of a $placeholder.
type nameChunk struct {
	name     string
	autoCall bool
	rest     string
}

// parser is Cheetah's _HighLevelParser (with _LowLevelParser): it reads the
// template source and drives the module compiler.
type parser struct {
	*sourceReader
	compiler *moduleCompiler

	cacheTokenRE                       *pyre.Pattern
	silentPlaceholderTokenRE           *pyre.Pattern
	cheetahVarStartRE                  *pyre.Pattern
	cheetahVarStartToken               string
	cheetahVarStartTokenRE             *pyre.Pattern
	cheetahVarInExpressionStartTokenRE *pyre.Pattern
	expressionPlaceholderStartRE       *pyre.Pattern
	eolSlurpRE                         *pyre.Pattern
	commentStartTokenRE                *pyre.Pattern
	multiLineCommentTokenStartRE       *pyre.Pattern
	multiLineCommentEndTokenRE         *pyre.Pattern
	directiveStartTokenRE              *pyre.Pattern
	directiveEndTokenRE                *pyre.Pattern
	pspStartTokenRE                    *pyre.Pattern
	pspEndTokenRE                      *pyre.Pattern
	possibleNonStrConstantChars        string

	directives          *directiveTable
	endDirectives       []endDirective
	closeableDirectives []string
	macros              map[string]*macro
	macroOrder          []string
	openDirectivesStack []string
	useSearchListOrig   py.Value
	pyValue             py.Value // the parser as a Python object, made on first use
}

func newParser(src []rune, filename string, compiler *moduleCompiler) *parser {
	p := &parser{sourceReader: newSourceReader(src, filename), compiler: compiler, macros: map[string]*macro{}}
	p.configureParser()
	return p
}

func (p *parser) setting(name string) py.Value { return p.compiler.setting(name) }

func (p *parser) settingStr(name string) string { return p.compiler.str(name) }

func (p *parser) setSetting(name string, v py.Value) { p.compiler.setSetting(name, v) }

// firstChar is self.setting(name)[0].
func (p *parser) firstChar(name string) string {
	v := must(py.GetItem(p.setting(name), py.Int(0)))
	s, ok := py.AsString(v)
	if !ok {
		raise(pyErr("TypeError", "can only concatenate str (not \""+py.TypeName(v)+"\") to str"))
	}
	return s
}

func (p *parser) configureParser() {
	p.makeCheetahVarREs()
	p.makeCommentREs()
	p.makeDirectiveREs()
	p.makePspREs()
	p.possibleNonStrConstantChars = p.firstChar("commentStartToken") + p.firstChar("multiLineCommentStartToken") +
		p.firstChar("cheetahVarStartToken") + p.firstChar("directiveStartToken") + p.firstChar("PSPStartToken")
	p.initDirectives()
}

func (p *parser) makeCheetahVarREs() {
	num := `[0-9\.]+`
	interval := `(?P<interval>` + num + `s|` + num + `m|` + num + `h|` + num + `d|` + num + `w|` + num + `)`
	cacheToken := `(?:(?P<REFRESH_CACHE>\*` + interval + `\*)|(?P<STATIC_CACHE>\*)|(?P<NO_CACHE>))`
	p.cacheTokenRE = cachedRegex(cacheToken)
	silent := `(?:(?P<SILENT>` + escapeRegexChars("!") + `)|(?P<NOT_SILENT>))`
	p.silentPlaceholderTokenRE = cachedRegex(silent)
	p.cheetahVarStartRE = cachedRegex(escCharLookBehind + `(?P<startToken>` +
		escapeRegexChars(p.settingStr("cheetahVarStartToken")) + `)` +
		`(?P<silenceToken>` + silent + `)` + `(?P<cacheToken>` + cacheToken + `)` +
		`(?P<enclosure>|(?:(?:\{|\(|\[)[ \t\f]*))` + `(?=[A-Za-z_])`)
	p.cheetahVarStartToken = p.settingStr("cheetahVarStartToken")
	p.cheetahVarStartTokenRE = cachedRegex(escCharLookBehind +
		escapeRegexChars(p.settingStr("cheetahVarStartToken")) + `(?=[A-Za-z_\*!\{\(\[])`)
	p.cheetahVarInExpressionStartTokenRE = cachedRegex(
		escapeRegexChars(p.settingStr("cheetahVarStartToken")) + `(?=[A-Za-z_])`)
	p.expressionPlaceholderStartRE = cachedRegex(escCharLookBehind + `(?P<startToken>` +
		escapeRegexChars(p.settingStr("cheetahVarStartToken")) + `)` + `(?P<cacheToken>` + cacheToken + `)` +
		`(?:\{|\(|\[)[ \t\f]*` + `(?=[^\)\}\]])`)
	if p.compiler.truth("EOLSlurpToken") {
		p.eolSlurpRE = cachedRegex(escapeRegexChars(p.settingStr("EOLSlurpToken")) + `[ \t\f]*` +
			`(?:\r\n|\n|\r)`)
	} else {
		p.eolSlurpRE = nil
	}
}

func (p *parser) makeCommentREs() {
	p.commentStartTokenRE = cachedRegex(escCharLookBehind + escapeRegexChars(p.settingStr("commentStartToken")))
	start := escapeRegexChars(p.settingStr("multiLineCommentStartToken"))
	end := escapeRegexChars(p.settingStr("multiLineCommentEndToken"))
	p.multiLineCommentTokenStartRE = cachedRegex(escCharLookBehind + start)
	p.multiLineCommentEndTokenRE = cachedRegex(escCharLookBehind + end)
}

func (p *parser) makeDirectiveREs() {
	start := escapeRegexChars(p.settingStr("directiveStartToken"))
	end := escapeRegexChars(p.settingStr("directiveEndToken"))
	parts := escCharLookBehind + start
	if p.compiler.truth("allowWhitespaceAfterDirectiveStartToken") {
		parts += "[ \t]*"
	}
	p.directiveStartTokenRE = cachedRegex(parts + `(?=[A-Za-z_@])`)
	p.directiveEndTokenRE = cachedRegex(escCharLookBehind + end)
}

func (p *parser) makePspREs() {
	p.pspStartTokenRE = cachedRegex(escCharLookBehind + escapeRegexChars(p.settingStr("PSPStartToken")))
	p.pspEndTokenRE = cachedRegex(escCharLookBehind + escapeRegexChars(p.settingStr("PSPEndToken")))
}

// matchAt is pattern.match(self.src(), self.pos()).
func (p *parser) matchAt(re *pyre.Pattern) *pyre.Match { return re.Match(p.src, p.pos) }

func (p *parser) unescapeCheetahVars(s string) string {
	t := p.settingStr("cheetahVarStartToken")
	return strings.ReplaceAll(s, `\`+t, t)
}

func (p *parser) unescapeDirectives(s string) string {
	t := p.settingStr("directiveStartToken")
	return strings.ReplaceAll(s, `\`+t, t)
}

func (p *parser) isLineClearToStartToken() bool { return p.isLineClearToPos(p.pos) }

// matchTopLevelToken reports whether one of the non-text tokens starts at
// the current position.
func (p *parser) matchTopLevelToken() bool {
	if !strings.ContainsRune(p.possibleNonStrConstantChars, p.peek()) {
		return false
	}
	return p.matchAt(p.commentStartTokenRE) != nil ||
		p.matchAt(p.multiLineCommentTokenStartRE) != nil ||
		p.matchAt(p.cheetahVarStartRE) != nil ||
		p.matchAt(p.expressionPlaceholderStartRE) != nil ||
		p.matchDirective() != "" ||
		p.matchAt(p.pspStartTokenRE) != nil ||
		p.matchEOLSlurpToken() != nil
}

func (p *parser) matchPyToken() *pyre.Match {
	m := pseudoprog.Match(p.src, p.pos)
	if m != nil {
		g, _ := m.Group(0)
		if inStrings(g, tripleQuotedStringStarts) {
			if tqs := tripleQuotedStringRE[g].Match(p.src, p.pos); tqs != nil {
				return tqs
			}
		}
	}
	return m
}

func (p *parser) getPyToken() string {
	m := p.matchPyToken()
	if m == nil {
		raise(p.parseError("Invalid Syntax", ""))
	}
	if g, _ := m.Group(0); inStrings(g, tripleQuotedStringStarts) {
		raise(p.parseError("Malformed triple-quoted string", ""))
	}
	return p.readTo(m.End(0), p.pos)
}

func (p *parser) matchEOLSlurpToken() *pyre.Match {
	if p.eolSlurpRE == nil {
		return nil
	}
	return p.matchAt(p.eolSlurpRE)
}

func (p *parser) getToken(re *pyre.Pattern, msg string) string {
	m := p.matchAt(re)
	if m == nil {
		raise(p.parseError(msg, ""))
	}
	return p.readTo(m.End(0), p.pos)
}

func (p *parser) getCommentStartToken() string {
	return p.getToken(p.commentStartTokenRE, "Invalid single-line comment start token")
}

func (p *parser) getMultiLineCommentStartToken() string {
	return p.getToken(p.multiLineCommentTokenStartRE, "Invalid multi-line comment start token")
}

func (p *parser) getMultiLineCommentEndToken() string {
	return p.getToken(p.multiLineCommentEndTokenRE, "Invalid multi-line comment end token")
}

func (p *parser) getDirectiveStartToken() string {
	return p.getToken(p.directiveStartTokenRE, "Invalid directive start token")
}

func (p *parser) getDirectiveEndToken() string {
	return p.getToken(p.directiveEndTokenRE, "Invalid directive end token")
}

func (p *parser) getPSPStartToken() string {
	return p.getToken(p.pspStartTokenRE, "Invalid psp start token")
}

func (p *parser) getPSPEndToken() string { return p.getToken(p.pspEndTokenRE, "Invalid psp end token") }

func (p *parser) getCheetahVarStartToken() string {
	return p.getToken(p.cheetahVarStartTokenRE, "Expected Cheetah $var start token")
}

func (p *parser) getCommaSeparatedSymbols() []string {
	srcLen := p.length()
	var pieces, chunks []string
	if !strings.ContainsRune(identchars, p.peek()) {
		raise(p.parseError("Invalid Syntax", ""))
	}
	for p.pos < srcLen {
		c := p.peek()
		switch {
		case strings.ContainsRune(namechars, c):
			chunks = append(chunks, p.getIdentifier())
		case c == '.':
			if p.pos+1 < srcLen && strings.ContainsRune(identchars, p.peekAt(1)) {
				chunks = append(chunks, string(p.getc()))
			} else {
				return appendJoined(pieces, chunks)
			}
		case c == ',':
			p.getc()
			pieces = append(pieces, strings.Join(chunks, ""))
			chunks = nil
		case c == ' ' || c == '\t':
			p.getc()
		default:
			return appendJoined(pieces, chunks)
		}
	}
	return appendJoined(pieces, chunks)
}

func appendJoined(pieces, chunks []string) []string {
	if len(chunks) > 0 {
		pieces = append(pieces, strings.Join(chunks, ""))
	}
	return pieces
}

func (p *parser) getDottedName() string {
	srcLen := p.length()
	var chunks []string
	if !strings.ContainsRune(identchars, p.peek()) {
		raise(p.parseError("Invalid Syntax", ""))
	}
	for p.pos < srcLen {
		c := p.peek()
		if strings.ContainsRune(namechars, c) {
			chunks = append(chunks, p.getIdentifier())
		} else if c == '.' && p.pos+1 < srcLen && strings.ContainsRune(identchars, p.peekAt(1)) {
			chunks = append(chunks, string(p.getc()))
		} else {
			break
		}
	}
	return strings.Join(chunks, "")
}

func (p *parser) matchIdentifier() *pyre.Match { return p.matchAt(identRE) }

func (p *parser) getIdentifier() string { return p.getToken(identRE, "Invalid identifier") }

func (p *parser) getAssignmentOperator() string {
	m := p.matchPyToken()
	if m != nil {
		if g, _ := m.Group(0); !inStrings(g, assignmentOps) {
			m = nil
		}
	}
	if m == nil {
		raise(p.parseError("Expected assignment operator", ""))
	}
	return p.readTo(m.End(0), p.pos)
}

// matchDirective returns the name of the directive at the current position,
// or "".
func (p *parser) matchDirective() string {
	start := p.pos
	if p.matchAt(p.directiveStartTokenRE) == nil {
		return ""
	}
	p.getDirectiveStartToken()
	name := p.matchDirectiveName()
	p.setPos(start)
	return name
}

func (p *parser) matchDirectiveName() string {
	const nameChars = identchars + "0123456789-@"
	start := p.pos
	possible := p.directives.names()
	name := ""
	match := ""
	for !p.atEnd() {
		c := p.getc()
		if !strings.ContainsRune(nameChars, c) {
			break
		}
		name += string(c)
		if name == "@" {
			if !p.atEnd() && strings.ContainsRune(identchars, p.peek()) {
				match = "@"
			}
			break
		}
		var kept []string
		for _, dn := range possible {
			if strings.HasPrefix(dn, name) {
				kept = append(kept, dn)
			}
		}
		possible = kept
		if len(possible) == 0 {
			break
		}
		if inStrings(name, possible) && (p.atEnd() || !strings.ContainsRune(nameChars, p.peek())) {
			match = name
			break
		}
	}
	p.setPos(start)
	return match
}

func (p *parser) matchColonForSingleLineShortFormDirective() bool {
	if !p.atEnd() && p.peek() == ':' {
		rest := pyuni.Strip(p.slice(p.pos+1, p.findEOL(false)))
		if rest == "" {
			return false
		}
		return p.commentStartTokenRE.Match([]rune(rest), 0) == nil
	}
	return false
}

func (p *parser) getCacheToken() string {
	m := p.matchAt(p.cacheTokenRE)
	if m == nil {
		raise(p.parseError("Expected cache token", ""))
	}
	p.setPos(m.End(0))
	g, _ := m.Group(0)
	return g
}

func (p *parser) getSilentPlaceholderToken() string {
	m := p.matchAt(p.silentPlaceholderTokenRE)
	if m == nil {
		raise(p.parseError("Expected silent placeholder token", ""))
	}
	p.setPos(m.End(0))
	g, _ := m.Group(0)
	return g
}

func (p *parser) getTargetVarsList() []string {
	var names []string
	for !p.atEnd() {
		c := p.peek()
		switch {
		case isWS(c, " \t\f"):
			p.ws()
		case c == '\r' || c == '\n':
			return names
		case p.startswith(","):
			p.advance(1)
		case p.startswith("in ") || p.startswith("in\t"):
			return names
		case p.matchAt(p.cheetahVarInExpressionStartTokenRE) != nil:
			p.getCheetahVarStartToken()
			p.getSilentPlaceholderToken()
			p.getCacheToken()
			names = append(names, p.getDottedName())
		case p.matchIdentifier() != nil:
			names = append(names, p.getDottedName())
		default:
			return names
		}
	}
	return names
}

func (p *parser) getCheetahVar(plain, skipStartToken bool) string {
	if !skipStartToken {
		p.getCheetahVarStartToken()
	}
	p.getSilentPlaceholderToken()
	p.getCacheToken()
	return p.compiler.genCheetahVar(p.getCheetahVarNameChunks(), plain)
}

func (p *parser) getCheetahVarNameChunks() []nameChunk {
	var chunks []nameChunk
	for p.pos < p.length() {
		rest := ""
		autoCall := true
		c := p.peek()
		if !strings.ContainsRune(identchars+".", c) {
			break
		}
		if c == '.' {
			if p.pos+1 < p.length() && strings.ContainsRune(identchars, p.peekAt(1)) {
				p.advance(1)
			} else {
				break
			}
		}
		dotted := p.getDottedName()
		if !p.atEnd() && (p.peek() == '(' || p.peek() == '[') {
			if p.peek() == '(' {
				rest = p.getCallArgString(nil, nil)
			} else {
				rest = p.getExpression(true, nil, nil, nil)
			}
			if period := strings.LastIndexByte(dotted, '.'); period > 0 {
				chunks = append(chunks, nameChunk{dotted[:period], autoCall, ""})
				dotted = dotted[period+1:]
			}
			if rest != "" && rest[0] == '(' {
				autoCall = false
			}
		}
		chunks = append(chunks, nameChunk{dotted, autoCall, rest})
	}
	return chunks
}

// withUseNameMapper runs f with the useNameMapper setting temporarily set,
// as the parser's methods with a useNameMapper argument do; a nil value
// leaves the setting alone. The setting is not restored when f raises.
func (p *parser) withUseNameMapper(v py.Value, f func()) {
	if v == nil {
		f()
		return
	}
	orig := p.setting("useNameMapper")
	p.setSetting("useNameMapper", v)
	f()
	p.setSetting("useNameMapper", orig)
}

// getCallArgString reads a call's argument list. encl is the list of open
// enclosures when the caller has one (and is updated), nil otherwise.
func (p *parser) getCallArgString(encl *[]enclosure, useNameMapper py.Value) string {
	var out string
	p.withUseNameMapper(useNameMapper, func() { out = p.callArgString(encl) })
	return out
}

func (p *parser) callArgString(encl *[]enclosure) string {
	if encl == nil || len(*encl) == 0 {
		if p.peek() != '(' {
			raise(p.parseError("Expected '('", ""))
		}
		start := p.pos
		p.getc()
		encl = &[]enclosure{{'(', start}}
	}
	var b strings.Builder
	b.WriteString("(")
	for {
		if p.atEnd() {
			last := (*encl)[len(*encl)-1]
			p.setPos(last.pos)
			raise(p.parseError("EOF was reached before a matching '"+string(closurePairsRev[last.char])+
				"' was found for the '"+string(last.char)+"'", ""))
		}
		c := p.peek()
		switch {
		case c == ')' || c == '}' || c == ']':
			if len(*encl) == 0 {
				raise(p.parseError("Invalid Syntax", ""))
			}
			c = p.getc()
			if (*encl)[len(*encl)-1].char == closurePairs[c] {
				*encl = (*encl)[:len(*encl)-1]
				b.WriteString(")")
				return b.String()
			}
			raise(p.parseError("Invalid Syntax", ""))
		case isWS(c, " \t\f\r\n"):
			b.WriteRune(p.getc())
		case p.matchAt(p.cheetahVarInExpressionStartTokenRE) != nil:
			start := p.pos
			code := p.getCheetahVar(false, false)
			ws := p.ws()
			if !p.atEnd() && p.peek() == '=' {
				next := p.getPyToken()
				if next == "=" {
					end := p.pos
					p.setPos(start)
					code = p.getCheetahVar(true, false)
					p.setPos(end)
				}
				b.WriteString(code + ws + next)
			} else {
				b.WriteString(code + ws)
			}
		case p.matchAt(p.cheetahVarStartRE) != nil:
			p.raiseErrorAboutInvalidCheetahVarSyntaxInExpr()
		default:
			before := p.pos
			token := p.getPyToken()
			if token == "{" || token == "(" || token == "[" {
				p.rev(1)
				token = p.getExpression(true, nil, nil, nil)
			}
			b.WriteString(p.transformToken(token, before))
		}
	}
}

// getDefArgList reads the argument list of a #def (or of a directive taking
// keyword arguments) up to its ')' or the end of the line. exitPos < 0 is
// None.
func (p *parser) getDefArgList(exitPos int, useNameMapper bool) []defArg {
	if p.peek() == '(' {
		p.advance(1)
	} else {
		exitPos = p.findEOL(false)
	}
	args := &argList{}
	onDefVal := false
	orig := p.setting("useNameMapper")
	p.setSetting("useNameMapper", py.Bool(useNameMapper))
	for {
		if p.atEnd() {
			raise(p.parseError("EOF was reached before a matching ')' was found for the '('", ""))
		}
		if p.pos == exitPos {
			break
		}
		c := p.peek()
		if c == ')' || p.matchAt(p.directiveEndTokenRE) != nil || c == ':' {
			break
		}
		switch {
		case isWS(c, " \t\f\r\n"):
			if onDefVal {
				args.addDefault(string(c))
			}
			p.advance(1)
		case c == '=':
			onDefVal = true
			p.advance(1)
		case c == ',':
			args.next()
			onDefVal = false
			p.advance(1)
		case p.startswith(p.cheetahVarStartToken) && !onDefVal:
			p.advance(pyuni.Len(p.cheetahVarStartToken))
		case p.matchIdentifier() != nil && !onDefVal:
			args.addArgument(p.getIdentifier())
		case onDefVal:
			var token string
			if p.matchAt(p.cheetahVarInExpressionStartTokenRE) != nil {
				token = p.getCheetahVar(false, false)
			} else if p.matchAt(p.cheetahVarStartRE) != nil {
				p.raiseErrorAboutInvalidCheetahVarSyntaxInExpr()
			} else {
				before := p.pos
				token = p.getPyToken()
				if token == "{" || token == "(" || token == "[" {
					p.rev(1)
					token = p.getExpression(true, nil, nil, nil)
				}
				token = p.transformToken(token, before)
			}
			args.addDefault(token)
		case c == '*' && !onDefVal:
			name := string(p.getc())
			if p.peek() == '*' {
				name += string(p.getc())
			}
			if p.matchIdentifier() == nil {
				raise(p.parseError("Invalid Syntax", ""))
			}
			name += p.getIdentifier()
			args.addArgument(name)
		default:
			raise(p.parseError("Invalid Syntax", ""))
		}
	}
	p.setSetting("useNameMapper", orig)
	return args.merge()
}

// getExpressionParts reads a Cheetah expression (Python with $placeholders)
// up to a directive end token, the end of an enclosure or of the line, or
// one of breakAt. encl is the caller's list of open enclosures, or nil.
func (p *parser) getExpressionParts(enclosed bool, encl *[]enclosure, breakAt []string,
	useNameMapper py.Value) []string {
	var parts []string
	p.withUseNameMapper(useNameMapper, func() { parts = p.expressionParts(enclosed, encl, breakAt) })
	return parts
}

func (p *parser) expressionParts(enclosed bool, encl *[]enclosure, breakAt []string) []string {
	if encl == nil {
		encl = &[]enclosure{}
	}
	srcLen := p.length()
	var bits []string
	for {
		if p.atEnd() {
			if len(*encl) > 0 {
				last := (*encl)[len(*encl)-1]
				p.setPos(last.pos)
				raise(p.parseError("EOF was reached before a matching '"+string(closurePairsRev[last.char])+
					"' was found for the '"+string(last.char)+"'", ""))
			}
			break
		}
		c := p.peek()
		if c == '{' || c == '(' || c == '[' {
			bits = append(bits, string(c))
			*encl = append(*encl, enclosure{c, p.pos})
			p.advance(1)
			continue
		}
		if enclosed && len(*encl) == 0 {
			break
		}
		switch {
		case c == ']' || c == ')' || c == '}':
			if len(*encl) == 0 {
				raise(p.parseError("Invalid Syntax", ""))
			}
			last := (*encl)[len(*encl)-1]
			if last.char == closurePairs[c] {
				*encl = (*encl)[:len(*encl)-1]
				bits = append(bits, string(c))
			} else {
				row, col := p.getRowCol(p.pos)
				p.setPos(last.pos)
				raise(p.parseError("A '"+string(c)+"' was found at line "+strconv.Itoa(row)+", col "+strconv.Itoa(col)+
					" before a matching '"+string(closurePairsRev[last.char])+"' was found\nfor the '"+
					string(last.char)+"'", ""))
			}
			p.advance(1)
		case isWS(c, " \f\t"):
			bits = append(bits, p.ws())
		case p.matchAt(p.directiveEndTokenRE) != nil && len(*encl) == 0:
			return bits
		case c == '\\' && p.pos+1 < srcLen:
			m := parserEOLre.Match(p.src, p.pos+1)
			if m == nil {
				p.advance(1)
				raise(p.parseError("Line ending expected", ""))
			}
			p.setPos(m.End(0))
		case c == '\r' || c == '\n':
			if len(*encl) == 0 {
				return bits
			}
			p.advance(1)
		case p.matchAt(p.cheetahVarInExpressionStartTokenRE) != nil:
			bits = append(bits, p.getCheetahVar(false, false))
		case p.matchAt(p.cheetahVarStartRE) != nil:
			p.raiseErrorAboutInvalidCheetahVarSyntaxInExpr()
		default:
			before := p.pos
			token := p.getPyToken()
			if len(*encl) == 0 && len(breakAt) > 0 && inStrings(token, breakAt) {
				p.setPos(before)
				return bits
			}
			token = p.transformToken(token, before)
			bits = append(bits, token)
			if identRE.Match([]rune(token), 0) != nil {
				if token == "for" {
					bits = append(bits, p.getExpression(false, nil, []string{"in"}, py.Bool(false)))
				} else {
					bits = append(bits, p.ws())
					if !p.atEnd() && p.peek() == '(' {
						bits = append(bits, p.getCallArgString(nil, nil))
					}
				}
			}
		}
	}
	return bits
}

// getExpression is getExpressionParts joined.
func (p *parser) getExpression(enclosed bool, encl *[]enclosure, breakAt []string, useNameMapper py.Value) string {
	return strings.Join(p.getExpressionParts(enclosed, encl, breakAt, useNameMapper), "")
}

// transformToken turns a c'...' string with $placeholders into the
// expression joining its parts.
func (p *parser) transformToken(token string, before int) string {
	if token != "c" || p.atEnd() || (p.peek() != '\'' && p.peek() != '"') {
		return token
	}
	next := p.getPyToken()
	theStr := evalExpr(next)
	end := p.pos
	if !must(py.Truth(theStr)) {
		return next
	}
	startIdx := 1
	if strings.HasPrefix(next, single3) || strings.HasPrefix(next, double3) {
		startIdx = 3
	}
	p.setPos(before + startIdx + 1)
	var exprs []string
	strConst := ""
	for p.pos < end-startIdx {
		if p.matchAt(p.cheetahVarStartRE) != nil || p.matchAt(p.expressionPlaceholderStartRE) != nil {
			if strConst != "" {
				exprs = append(exprs, pyuni.ReprString(strConst))
				strConst = ""
			}
			expr, _ := p.getPlaceholder(false, false)
			exprs = append(exprs, "str("+expr+")")
		} else {
			strConst += string(p.getc())
		}
	}
	p.setPos(end)
	if strConst != "" {
		exprs = append(exprs, pyuni.ReprString(strConst))
	}
	return "''.join([" + strings.Join(exprs, ",") + "])"
}

func (p *parser) raiseErrorAboutInvalidCheetahVarSyntaxInExpr() {
	m := p.matchAt(p.cheetahVarStartRE)
	if g, _ := m.GroupByName("cacheToken"); g != "" {
		raise(p.parseError("Cache tokens are not valid inside expressions. Use them in top-level $placeholders only.", ""))
	}
	if g, _ := m.GroupByName("enclosure"); g != "" {
		raise(p.parseError("Long-form placeholders - ${}, $(), $[], etc. are not valid inside expressions. "+
			"Use them in top-level $placeholders only.", ""))
	}
	raise(p.parseError("This form of $placeholder syntax is not valid here.", ""))
}

// placeholder is what getPlaceholder(returnEverything=True) returns.
type placeholder struct {
	expr, raw    string
	row, col     int
	cacheParts   *pyre.Match // nil: no cache token was read
	filterArgs   *string
	silent       bool
	hasFilterArg bool
}

// getPlaceholder reads a $placeholder and returns its Python expression and
// details.
func (p *parser) getPlaceholder(allowCacheTokens, plain bool) (string, *placeholder) {
	p.runHooks("preparsePlaceholderHooks")
	start := p.pos
	row, col := p.getRowCol(start)
	p.getCheetahVarStartToken()
	ph := &placeholder{row: row, col: col}
	ph.silent = p.getSilentPlaceholderToken() != ""
	if allowCacheTokens {
		tok := p.getCacheToken()
		ph.cacheParts = p.cacheTokenRE.Match([]rune(tok), 0)
	}
	var encl []enclosure
	var openChar rune
	if c := p.peek(); c == '(' || c == '{' || c == '[' {
		pos := p.pos
		openChar = p.getc()
		encl = []enclosure{{openChar, pos}}
		p.ws()
	}
	var expr string
	if p.matchIdentifier() != nil {
		chunks := p.getCheetahVarNameChunks()
		expr = p.compiler.genCheetahVar(chunks, plain)
		if len(encl) > 0 {
			expr += p.ws()
			if p.compiler.truth("allowPlaceholderFilterArgs") && p.peek() == ',' {
				s := p.getCallArgString(&encl, nil)
				rs := []rune(s)
				args := string(rs[1 : len(rs)-1])
				ph.filterArgs = &args
			} else if p.peek() == closurePairsRev[openChar] {
				p.getc()
			} else {
				rest := p.getExpression(true, &encl, nil, nil)
				if lastRune(rest) == closurePairsRev[openChar] {
					rest = dropLastRune(rest)
				}
				expr += rest
			}
		}
	} else {
		expr = p.getExpression(true, &encl, nil, nil)
		last := lastRune(expr)
		if openChar == 0 {
			raise(pyErr("UnboundLocalError",
				"cannot access local variable 'enclosureOpenChar' where it is not associated with a value"))
		}
		if last == closurePairsRev[openChar] {
			expr = dropLastRune(expr)
		}
	}
	ph.raw = p.slice(start, p.pos)
	expr = p.applyExpressionFilters(expr, "placeholder", py.String(ph.raw), start)
	p.runHooks("postparsePlaceholderHooks")
	ph.expr = expr
	return expr, ph
}
