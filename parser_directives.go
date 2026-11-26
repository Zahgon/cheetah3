// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Parser.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"strconv"
	"strings"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyuni"
)

// directiveTable maps directive names to their parsers, in the order of
// Parser.directiveNamesAndParsers. A nil handler is a directive handled
// generically (the simple indenting and expression directives).
type directiveTable struct {
	order    []string
	handlers map[string]func()
}

func (t *directiveTable) set(name string, h func()) {
	if _, ok := t.handlers[name]; !ok {
		t.order = append(t.order, name)
	}
	t.handlers[name] = h
}

func (t *directiveTable) names() []string { return append([]string(nil), t.order...) }

func (t *directiveTable) has(name string) bool {
	_, ok := t.handlers[name]
	return ok
}

// endDirective is one entry of endDirectiveNamesAndHandlers.
type endDirective struct {
	name    string
	handler func()
}

// initDirectives is _HighLevelParser._initDirectives.
func (p *parser) initDirectives() {
	builtin := []struct {
		name    string
		handler func()
	}{
		{"import", nil}, {"from", nil}, {"extends", p.eatExtends}, {"implements", p.eatImplements},
		{"super", p.eatSuper}, {"slurp", p.eatSlurp}, {"raw", p.eatRaw}, {"include", p.eatInclude},
		{"cache", p.eatCache}, {"filter", p.eatFilter}, {"echo", nil}, {"silent", nil},
		{"transform", p.eatTransform}, {"call", p.eatCall}, {"arg", p.eatCallArg}, {"capture", p.eatCapture},
		{"attr", p.eatAttr}, {"def", p.eatDef}, {"block", p.eatBlock}, {"@", p.eatDecorator},
		{"defmacro", p.eatDefMacro}, {"closure", p.eatClosure}, {"set", p.eatSet}, {"del", nil},
		{"if", p.eatIf}, {"while", nil}, {"for", nil}, {"else", nil}, {"elif", nil}, {"pass", nil},
		{"break", nil}, {"continue", nil}, {"stop", nil}, {"return", nil}, {"yield", nil}, {"repeat", nil},
		{"unless", nil}, {"assert", nil}, {"raise", nil}, {"try", nil}, {"except", nil}, {"finally", nil},
		{"errorCatcher", p.eatErrorCatcher}, {"breakpoint", p.eatBreakPoint}, {"compiler", p.eatCompiler},
		{"compiler-settings", p.eatCompilerSettings}, {"shBang", p.eatShbang}, {"encoding", p.eatEncoding},
		{"end", p.eatEndDirective},
	}
	byName := map[string]func(){}
	t := &directiveTable{handlers: map[string]func(){}}
	for _, d := range builtin {
		byName[d.name] = d.handler
		t.set(d.name, d.handler)
	}
	custom := p.compiler.settingDefault("directiveNamesAndParsers", py.EmptyDict())
	keys, values := dictItems(custom)
	for i, k := range keys {
		name := must(py.Str(k))
		if isFalseOrZero(values[i]) {
			delete(t.handlers, name)
			continue
		}
		t.set(name, p.normalizeHandler(name, values[i]))
	}
	order := t.order[:0]
	for _, name := range t.order {
		if t.has(name) {
			order = append(order, name)
		}
	}
	t.order = order
	p.directives = t

	p.endDirectives = nil
	for _, name := range []string{"def", "block", "closure", "cache", "call", "capture", "filter", "errorCatcher",
		"while", "for", "if", "try", "repeat", "unless"} {
		var h func()
		if name == "def" {
			h = p.handleEndDef
		}
		p.endDirectives = append(p.endDirectives, endDirective{name, h})
	}
	customEnd := p.compiler.settingDefault("endDirectiveNamesAndHandlers", py.EmptyDict())
	keys, values = dictItems(customEnd)
	for i, k := range keys {
		name := must(py.Str(k))
		idx := -1
		for j, e := range p.endDirectives {
			if e.name == name {
				idx = j
			}
		}
		if isFalseOrZero(values[i]) {
			if idx >= 0 {
				p.endDirectives = append(p.endDirectives[:idx], p.endDirectives[idx+1:]...)
			}
			continue
		}
		h := p.normalizeHandler(name, values[i])
		if idx >= 0 {
			p.endDirectives[idx].handler = h
		} else {
			p.endDirectives = append(p.endDirectives, endDirective{name, h})
		}
	}

	p.closeableDirectives = []string{"def", "block", "closure", "defmacro", "call", "capture", "cache", "filter",
		"if", "unless", "for", "while", "repeat", "try"}
	extra := p.compiler.settingDefault("closeableDirectives", py.List())
	check(py.ForEach(extra, func(v py.Value) error {
		p.closeableDirectives = append(p.closeableDirectives, must(py.Str(v)))
		return nil
	}))
	macros := p.compiler.settingDefault("macroDirectives", py.EmptyDict())
	check(py.SetItem(macros, py.String("i18n"), py.None()))
	keys, values = dictItems(macros)
	for i, k := range keys {
		name := str(k)
		m := &macro{}
		if name != "i18n" {
			cb := values[i]
			if isInstance(cb, py.Builtin("type")) {
				cb = callKw(cb, nil, py.Keyword{Name: "parser", Value: p.value()})
			}
			if !truth(cb) {
				raise(assertErr())
			}
			m.fn = cb
		}
		p.setMacro(name, m)
		p.directives.set(name, p.eatMacroCall)
	}
}

// isFalseOrZero is `val in (False, 0)`.
func isFalseOrZero(v py.Value) bool {
	eq := must(py.Equal(v, py.Bool(false)))
	return eq || must(py.Equal(v, py.Int(0)))
}

// normalizeHandler is normalizeParserVal: a str names a method of the
// parser, a callable is called with no arguments, None is the generic
// handling.
func (p *parser) normalizeHandler(name string, v py.Value) func() {
	if s, ok := py.AsString(v); ok {
		if h := p.methodByName(s); h != nil {
			return h
		}
		raise(pyErr("AttributeError", "'_HighLevelParser' object has no attribute '"+s+"'"))
	}
	if py.IsNone(v) {
		return nil
	}
	if py.IsCallable(v) {
		return func() { must(py.Call(v, nil, nil)) }
	}
	raise(pyErr("Exception", "Invalid parser/handler value "+repr(v)+" for "+name))
	return nil
}

func (p *parser) methodByName(name string) func() {
	methods := map[string]func(){
		"eatExtends": p.eatExtends, "eatImplements": p.eatImplements, "eatSuper": p.eatSuper,
		"eatSlurp": p.eatSlurp, "eatRaw": p.eatRaw, "eatInclude": p.eatInclude, "eatCache": p.eatCache,
		"eatFilter": p.eatFilter, "eatTransform": p.eatTransform, "eatCall": p.eatCall,
		"eatCallArg": p.eatCallArg, "eatCapture": p.eatCapture, "eatAttr": p.eatAttr, "eatDef": p.eatDef,
		"eatBlock": p.eatBlock, "eatDecorator": p.eatDecorator, "eatDefMacro": p.eatDefMacro,
		"eatClosure": p.eatClosure, "eatSet": p.eatSet, "eatIf": p.eatIf, "eatErrorCatcher": p.eatErrorCatcher,
		"eatBreakPoint": p.eatBreakPoint, "eatCompiler": p.eatCompiler,
		"eatCompilerSettings": p.eatCompilerSettings, "eatShbang": p.eatShbang, "eatEncoding": p.eatEncoding,
		"eatEndDirective": p.eatEndDirective, "handleEndDef": p.handleEndDef, "eatMacroCall": p.eatMacroCall,
		"eatSlurpToken": p.eatEOLSlurpToken, "eatEOLSlurpToken": p.eatEOLSlurpToken, "eatPSP": p.eatPSP,
		"eatComment": p.eatComment, "eatMultiLineComment": p.eatMultiLineComment,
		"eatPlaceholder": p.eatPlaceholder, "eatPlainText": func() { p.eatPlainText() },
	}
	return methods[name]
}

// applyExpressionFilters passes an expression through the
// expressionFilterHooks setting's callables.
func (p *parser) applyExpressionFilters(expr, exprType string, rawExpr py.Value, startPos int) string {
	hooks := must(py.ToList(p.setting("expressionFilterHooks")))
	if len(hooks) == 0 {
		return expr
	}
	if rawExpr == nil {
		rawExpr = py.None()
	}
	v := py.String(expr)
	for _, h := range hooks {
		v = must(py.Call(h, nil, []py.Keyword{{Name: "parser", Value: p.value()}, {Name: "expr", Value: v},
			{Name: "exprType", Value: py.String(exprType)}, {Name: "rawExpr", Value: rawExpr},
			{Name: "startPos", Value: py.Int(int64(startPos))}}))
	}
	s, ok := py.AsString(v)
	if !ok {
		s = must(py.Str(v))
	}
	return s
}

// runHooks calls each callable of a hook-list setting with parser=self.
func (p *parser) runHooks(setting string, extra ...py.Keyword) {
	hooks := must(py.ToList(p.setting(setting)))
	for _, h := range hooks {
		must(py.Call(h, nil, append([]py.Keyword{{Name: "parser", Value: p.value()}}, extra...)))
	}
}

func (p *parser) filterDisabledDirectives(name string) {
	name = pyuni.Lower(name)
	disabled := must(py.Contains(p.setting("disabledDirectives"), py.String(name)))
	enabled := p.setting("enabledDirectives")
	if disabled || (must(py.Truth(enabled)) && !must(py.Contains(enabled, py.String(name)))) {
		p.runHooks("disabledDirectiveHooks", py.Keyword{Name: "directiveName", Value: py.String(name)})
		raise(p.parseErrorOf(forbiddenDirectiveClass(), "This "+pyuni.ReprString(name)+" directive is disabled", ""))
	}
}

// parse is the main loop: it reads the source up to breakPoint (the end
// when it is 0) and hands each piece to the compiler.
func (p *parser) parse(breakPoint int, assertEmptyStack bool) {
	origBP := 0
	if breakPoint != 0 {
		origBP = p.breakPoint
		p.setBreakPoint(breakPoint)
		assertEmptyStack = false
	}
	for !p.atEnd() {
		switch {
		case p.matchAt(p.commentStartTokenRE) != nil:
			p.eatComment()
		case p.matchAt(p.multiLineCommentTokenStartRE) != nil:
			p.eatMultiLineComment()
		case p.matchAt(p.cheetahVarStartRE) != nil, p.matchAt(p.expressionPlaceholderStartRE) != nil:
			p.eatPlaceholder()
		case p.matchDirective() != "":
			p.eatDirective()
		case p.matchAt(p.pspStartTokenRE) != nil:
			p.eatPSP()
		case p.matchEOLSlurpToken() != nil:
			p.eatEOLSlurpToken()
		default:
			p.eatPlainText()
		}
	}
	if assertEmptyStack {
		p.assertEmptyOpenDirectivesStack()
	}
	if breakPoint != 0 {
		p.setBreakPoint(origBP)
	}
}

func (p *parser) eatPlainText() {
	start := p.pos
	for !p.atEnd() {
		if p.matchTopLevelToken() {
			break
		}
		p.advance(1)
	}
	s := p.readTo(p.pos, start)
	s = p.unescapeCheetahVars(s)
	s = p.unescapeDirectives(s)
	p.compiler.addStrConst(s)
}

func (p *parser) eatComment() {
	clear := p.isLineClearToStartToken()
	if clear {
		p.compiler.handleWSBeforeDirective()
	}
	p.getCommentStartToken()
	comm := p.readToEOL(clear)
	p.compiler.addComment(comm)
}

func (p *parser) eatMultiLineComment() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getMultiLineCommentStartToken()
	start := p.pos
	end := start
	level := 1
	for {
		end = p.pos
		if p.atEnd() {
			break
		}
		if p.matchAt(p.multiLineCommentTokenStartRE) != nil {
			p.getMultiLineCommentStartToken()
			level++
		} else if p.matchAt(p.multiLineCommentEndTokenRE) != nil {
			p.getMultiLineCommentEndToken()
			level--
		}
		if level == 0 {
			break
		}
		p.advance(1)
	}
	comm := p.readTo(end, start)
	if !p.atEnd() {
		p.getMultiLineCommentEndToken()
	}
	if !p.atEnd() && p.compiler.truth("gobbleWhitespaceAroundMultiLineComments") {
		rest := p.slice(p.pos, p.findEOL(false))
		if pyuni.Strip(rest) == "" {
			p.readToEOL(clear)
		}
		if clear && (p.atEnd() || p.pos > endOfFirstLine) {
			p.compiler.handleWSBeforeDirective()
		}
	}
	p.compiler.addComment(comm)
}

func (p *parser) eatPlaceholder() {
	_, ph := p.getPlaceholder(true, false)
	p.compiler.addPlaceholder(ph)
}

func (p *parser) eatPSP() {
	p.filterDisabledDirectives("psp")
	p.getPSPStartToken()
	endToken := p.settingStr("PSPEndToken")
	first := []rune(endToken)
	start := p.pos
	for !p.atEnd() {
		if len(first) == 0 {
			raise(pyErr("IndexError", "string index out of range"))
		}
		if p.peek() == first[0] && p.matchAt(p.pspEndTokenRE) != nil {
			break
		}
		p.advance(1)
	}
	psp := pyuni.Strip(p.readTo(p.pos, start))
	psp = p.applyExpressionFilters(psp, "psp", nil, start)
	p.compiler.addPSP(psp)
	p.getPSPEndToken()
}

var (
	simpleIndentingDirectives = []string{"else", "elif", "for", "while", "repeat", "unless", "try", "except", "finally"}
	simpleExprDirectives      = []string{"pass", "continue", "stop", "return", "yield", "break", "del", "assert",
		"raise", "silent", "echo", "import", "from"}
)

func (p *parser) eatDirective() {
	name := p.matchDirective()
	p.filterDisabledDirectives(name)
	p.runHooks("preparseDirectiveHooks", py.Keyword{Name: "directiveName", Value: py.String(name)})
	if h := p.directives.handlers[name]; h != nil {
		h()
	} else if inStrings(name, simpleIndentingDirectives) {
		p.eatSimpleIndentingDirective(name, p.compiler.indentingHandler(name))
	} else if inStrings(name, simpleExprDirectives) {
		include := name != "silent" && name != "echo"
		expr := p.eatSimpleExprDirective(name, include)
		p.compiler.exprHandler(name)(expr)
	}
	p.runHooks("postparseDirectiveHooks", py.Keyword{Name: "directiveName", Value: py.String(name)})
}

func (p *parser) eatRestOfDirectiveTag(clear bool, endOfFirstLine int) {
	foundComment := false
	if p.matchAt(p.commentStartTokenRE) != nil {
		pos := p.pos
		p.advance(1)
		if p.matchDirective() == "" {
			p.setPos(pos)
			foundComment = true
			p.eatComment()
		} else {
			p.setPos(pos)
		}
	}
	if !foundComment && p.matchAt(p.directiveEndTokenRE) != nil {
		p.getDirectiveEndToken()
	} else if clear && !p.atEnd() && (p.peek() == '\r' || p.peek() == '\n') {
		p.readToEOL(true)
	}
	if clear && (p.atEnd() || p.pos > endOfFirstLine) {
		p.compiler.handleWSBeforeDirective()
	}
}

func (p *parser) eatToThisEndDirective(name string) string {
	start := p.pos
	finalPos, endRawPos := start, start
	directiveChar := []rune(p.settingStr("directiveStartToken"))
	if len(directiveChar) == 0 {
		raise(pyErr("IndexError", "string index out of range"))
	}
	clear := false
	for !p.atEnd() {
		if p.peek() == directiveChar[0] && p.matchDirective() == "end" {
			endRawPos = p.pos
			p.getDirectiveStartToken()
			p.advance(3)
			p.ws()
			if p.startswith(name) {
				if p.isLineClearToPos(endRawPos) {
					clear = true
					endRawPos = p.findBOL(endRawPos)
				}
				p.advance(pyuni.Len(name))
				p.ws()
				finalPos = p.pos
				break
			}
		}
		p.advance(1)
		finalPos, endRawPos = p.pos, p.pos
	}
	text := p.readTo(endRawPos, start)
	p.setPos(finalPos)
	endOfFirstLine := p.findEOL(false)
	if p.matchAt(p.directiveEndTokenRE) != nil {
		p.getDirectiveEndToken()
	} else if clear && !p.atEnd() && (p.peek() == '\r' || p.peek() == '\n') {
		p.readToEOL(true)
	}
	if clear && p.pos > endOfFirstLine {
		p.compiler.handleWSBeforeDirective()
	}
	return text
}

func (p *parser) eatSimpleExprDirective(name string, includeName bool) string {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	if !includeName {
		p.advance(pyuni.Len(name))
	}
	start := p.pos
	expr := pyuni.Strip(p.getExpression(false, nil, nil, nil))
	fields := pyuni.Fields(expr)
	if len(fields) == 0 {
		raise(pyErr("IndexError", "list index out of range"))
	}
	name = fields[0]
	expr = p.applyExpressionFilters(expr, name, nil, start)
	if inStrings(name, p.closeableDirectives) {
		p.pushToOpenDirectivesStack(name)
	}
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	return expr
}

// indentingCallback is the compiler method a simple indenting directive
// calls: expr, whether to dedent first (for else, elif, except and finally),
// and the directive's position.
type indentingCallback func(expr string, dedent bool, row, col int)

func (p *parser) eatSimpleIndentingDirective(name string, callback indentingCallback) {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	row, col := p.getRowCol(p.pos)
	p.getDirectiveStartToken()
	if !inStrings(name, []string{"else", "elif", "for", "while", "try", "except", "finally"}) {
		p.advance(pyuni.Len(name))
	}
	start := p.pos
	p.ws()
	expr := p.getExpression(false, nil, []string{":"}, nil)
	expr = p.applyExpressionFilters(expr, name, nil, start)
	if p.matchColonForSingleLineShortFormDirective() {
		p.advance(1)
		reindent := inStrings(name, []string{"else", "elif", "except", "finally"})
		callback(expr, !reindent, row, col)
		p.getWhiteSpace(1, blanks)
		p.parse(p.findEOL(true), true)
		p.compiler.commitStrConst()
		p.compiler.dedent()
		return
	}
	if p.peek() == ':' {
		p.advance(1)
	}
	p.ws()
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	if inStrings(name, p.closeableDirectives) {
		p.pushToOpenDirectivesStack(name)
	}
	callback(expr, true, row, col)
}

func (p *parser) eatEndDirective() {
	clear := p.isLineClearToStartToken()
	p.getDirectiveStartToken()
	p.advance(3)
	p.ws()
	pos := p.pos
	name := ""
	var handler func()
	for _, e := range p.endDirectives {
		if p.find(e.name, pos) == pos {
			name, handler = e.name, e.handler
			break
		}
	}
	if name == "" {
		raise(p.parseError("Invalid end directive", ""))
	}
	endOfFirstLine := p.findEOL(false)
	p.getExpression(false, nil, nil, nil)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	if inStrings(name, p.closeableDirectives) {
		p.popFromOpenDirectivesStack(name)
	}
	switch {
	case handler != nil:
		handler()
	case name == "block":
		p.compiler.closeBlock()
	case name == "capture":
		p.compiler.endCaptureRegion()
	case name == "cache":
		p.compiler.endCacheRegion()
	case name == "call":
		p.compiler.endCallRegion()
	case name == "filter":
		p.compiler.closeFilterBlock()
	case name == "errorCatcher":
		p.compiler.turnErrorCatcherOff()
	case inStrings(name, []string{"while", "for", "if", "try", "repeat", "unless"}):
		p.compiler.commitStrConst()
		p.compiler.dedent()
	case name == "closure":
		p.compiler.commitStrConst()
		p.compiler.dedent()
		p.restoreUseSearchList()
	}
}

func (p *parser) eatBreakPoint() { p.setBreakPoint(p.pos) }

func (p *parser) eatShbang() {
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("shBang"))
	p.ws()
	start := p.pos
	s := p.readToEOL(true)
	s = p.applyExpressionFilters(s, "shbang", nil, start)
	p.compiler.setShBang(pyuni.Strip(s))
}

func (p *parser) eatEncoding() {
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("encoding"))
	p.ws()
	start := p.pos
	s := p.readToEOL(true)
	s = p.applyExpressionFilters(s, "encoding", nil, start)
	p.compiler.setModuleEncoding(pyuni.Strip(s))
}

func (p *parser) eatCompiler() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("compiler"))
	p.ws()
	start := p.pos
	name := p.getIdentifier()
	if pyuni.Lower(name) == "reset" {
		p.getExpression(false, nil, nil, nil)
		p.eatRestOfDirectiveTag(clear, endOfFirstLine)
		p.compiler.initializeSettings()
		p.configureParser()
		return
	}
	p.ws()
	if p.peek() == '=' {
		p.advance(1)
	} else {
		raise(p.parseError("Invalid Syntax", ""))
	}
	valueExpr := p.getExpression(false, nil, nil, nil)
	p.applyExpressionFilters(name+"="+pyuni.ReprString(valueExpr), "compiler", nil, start)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.compiler.setCompilerSetting(name, valueExpr)
}

func (p *parser) eatCompilerSettings() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("compiler-settings"))
	keywords := p.getTargetVarsList()
	p.getExpression(false, nil, nil, nil)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	if inStrings("reset", keywords) {
		p.compiler.initializeSettings()
		p.configureParser()
		return
	}
	start := p.pos
	settingsStr := p.eatToThisEndDirective("compiler-settings")
	settingsStr = p.applyExpressionFilters(settingsStr, "compilerSettings", nil, start)
	p.compiler.setCompilerSettings(keywords, settingsStr)
}

func (p *parser) eatAttr() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("attr"))
	p.ws()
	start := p.pos
	if p.matchAt(p.cheetahVarStartRE) != nil {
		p.getCheetahVarStartToken()
	}
	name := p.getIdentifier()
	p.ws()
	p.getAssignmentOperator()
	expr := p.getExpression(false, nil, nil, nil)
	expr = p.applyExpressionFilters(expr, "attr", nil, start)
	p.compiler.addAttribute(name, expr)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
}

func (p *parser) eatDecorator() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	start := p.pos
	expr := p.getExpression(false, nil, nil, nil)
	expr = p.applyExpressionFilters(expr, "decorator", nil, start)
	p.compiler.addDecorator(expr)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.ws()
	name := p.matchDirective()
	if name == "" || !inStrings(name, []string{"def", "block", "closure", "@"}) {
		raise(p.parseError("Expected #def, #block, #closure or another @decorator", ""))
	}
	p.eatDirective()
}

func (p *parser) eatDef() { p.eatDefOrBlock("def") }

func (p *parser) eatBlock() {
	start := p.pos
	p.eatDefOrBlock("block")
	p.getRowCol(start)
}

func (p *parser) eatClosure() { p.eatDefOrBlock("closure") }

// openDefCount is the number of open #def directives.
func (p *parser) openDefCount() int {
	n := 0
	for _, name := range p.openDirectivesStack {
		if name == "def" {
			n++
		}
	}
	return n
}

func (p *parser) eatDefOrBlock(directive string) string {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	start := p.pos
	p.getDirectiveStartToken()
	p.advance(pyuni.Len(directive))
	p.ws()
	if p.matchAt(p.cheetahVarStartRE) != nil {
		p.getCheetahVarStartToken()
	}
	methodName := p.getIdentifier()
	p.ws()
	var args []defArg
	if p.peek() == '(' {
		args = p.getDefArgList(-1, false)
		p.advance(1)
		if len(args) > 0 && args[0].name == "self" {
			args = args[1:]
		}
	}
	includeBlockMarkers := func() {
		if p.compiler.truth("includeBlockMarkers") {
			marker := p.setting("blockMarkerStart")
			m0 := must(py.Str(must(py.GetItem(marker, py.Int(0)))))
			m1 := must(py.Str(must(py.GetItem(marker, py.Int(1)))))
			p.compiler.addStrConst(m0 + methodName + m1)
		}
	}
	p.applyExpressionFilters(p.slice(start, p.pos), "def", nil, start)
	if p.matchColonForSingleLineShortFormDirective() {
		nested := p.compiler.truth("allowNestedDefScopes") && p.openDefCount() > 0
		p.getc()
		p.eatSingleLineDef(directive, methodName, args, start, endOfFirstLine)
		switch {
		case directive == "def" && !nested:
			p.compiler.closeDef()
		case directive == "block":
			includeBlockMarkers()
			p.compiler.closeBlock()
		case directive == "closure" || nested:
			p.compiler.dedent()
		}
		p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	} else {
		if p.peek() == ':' {
			p.getc()
		}
		p.pushToOpenDirectivesStack(directive)
		p.eatMultiLineDef(directive, methodName, args, start, clear)
		if directive == "block" {
			includeBlockMarkers()
		}
	}
	return methodName
}

func (p *parser) eatMultiLineDef(directive, methodName string, args []defArg, start int, clear bool) {
	p.getExpression(false, nil, nil, nil)
	signature := p.slice(start, p.pos)
	endOfFirstLine := p.findEOL(false)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	lines := pyuni.SplitLines(signature, false)
	for i, l := range lines {
		lines[i] = pyuni.Strip(l)
	}
	row, col := p.getRowCol(start)
	comment := "## CHEETAH: generated from " + strings.Join(lines, " ") + " at line " + strconv.Itoa(row) + ", col " +
		strconv.Itoa(col) + "."
	nested := p.compiler.truth("allowNestedDefScopes") && p.openDefCount() > 1
	if directive == "block" || (directive == "def" && !nested) {
		p.compiler.startMethodDef(methodName, args, comment)
	} else {
		p.useSearchListOrig = p.setting("useSearchList")
		p.setSetting("useSearchList", py.Bool(false))
		p.compiler.addClosure(methodName, args, comment)
	}
}

func (p *parser) eatSingleLineDef(directive, methodName string, args []defArg, start, end int) {
	full := p.slice(start, end)
	row, col := p.getRowCol(start)
	comment := "## Generated from " + full + " at line " + strconv.Itoa(row) + ", col " + strconv.Itoa(col) + "."
	nested := p.compiler.truth("allowNestedDefScopes") && p.openDefCount() > 0
	closure := !(directive == "block" || (directive == "def" && !nested))
	var orig py.Value
	if closure {
		orig = p.setting("useSearchList")
		p.setSetting("useSearchList", py.Bool(false))
		p.compiler.addClosure(methodName, args, comment)
	} else {
		p.compiler.startMethodDef(methodName, args, comment)
	}
	p.getWhiteSpace(1, blanks)
	p.parse(end, true)
	if closure {
		p.setSetting("useSearchList", orig)
	}
}

func (p *parser) eatExtends() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("extends"))
	p.ws()
	start := p.pos
	var base string
	if p.compiler.truth("allowExpressionsInExtendsDirective") {
		base = p.getExpression(false, nil, nil, nil)
	} else {
		base = strings.Join(p.getCommaSeparatedSymbols(), ", ")
	}
	base = p.applyExpressionFilters(base, "extends", nil, start)
	p.compiler.setBaseClass(base)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
}

// optionalArgs reads the (...) argument list after #implements or #super.
func (p *parser) optionalArgs() []defArg {
	if p.atEnd() || p.peek() != '(' {
		return nil
	}
	args := p.getDefArgList(-1, false)
	p.advance(1)
	if len(args) > 0 && args[0].name == "self" {
		args = args[1:]
	}
	return args
}

func (p *parser) eatImplements() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("implements"))
	p.ws()
	start := p.pos
	methodName := p.getIdentifier()
	args := p.optionalArgs()
	p.applyExpressionFilters(p.slice(start, p.pos), "implements", nil, start)
	p.compiler.setMainMethodName(methodName)
	p.compiler.setMainMethodArgs(args)
	p.getExpression(false, nil, nil, nil)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
}

func (p *parser) eatSuper() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("super"))
	p.ws()
	start := p.pos
	args := p.optionalArgs()
	p.applyExpressionFilters(p.slice(start, p.pos), "super", nil, start)
	p.getExpression(false, nil, nil, nil)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.compiler.addSuper(args)
}

// setComponents is the LVALUE, OP and RVALUE of a #set.
type setComponents struct{ lvalue, op, rvalue string }

func (p *parser) eatSet() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(3)
	p.ws()
	style := setLocal
	switch {
	case p.startswith("local"):
		p.getIdentifier()
		p.ws()
	case p.startswith("global"):
		p.getIdentifier()
		p.ws()
		style = setGlobal
	case p.startswith("module"):
		p.getIdentifier()
		p.ws()
		style = setModule
	}
	start := p.pos
	lvalue := pyuni.Strip(p.getExpression(false, nil, assignmentOps, py.Bool(false)))
	op := p.getAssignmentOperator()
	rvalue := p.getExpression(false, nil, nil, nil)
	expr := lvalue + " " + op + " " + pyuni.Strip(rvalue)
	expr = p.applyExpressionFilters(expr, "set", nil, start)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.compiler.addSet(expr, setComponents{lvalue, op, rvalue}, style)
}

func (p *parser) eatSlurp() {
	if p.isLineClearToStartToken() {
		p.compiler.handleWSBeforeDirective()
	}
	p.compiler.commitStrConst()
	p.readToEOL(true)
}

func (p *parser) eatEOLSlurpToken() { p.eatSlurp() }

func (p *parser) eatRaw() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("raw"))
	p.ws()
	var block string
	if p.matchColonForSingleLineShortFormDirective() {
		p.advance(1)
		p.getWhiteSpace(1, blanks)
		block = p.readToEOL(false)
	} else {
		if p.peek() == ':' {
			p.advance(1)
		}
		p.ws()
		p.eatRestOfDirectiveTag(clear, endOfFirstLine)
		block = p.eatToThisEndDirective("raw")
	}
	p.compiler.addRawText(block)
}

func (p *parser) eatInclude() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("include"))
	p.ws()
	from := "file"
	isRaw := false
	if p.startswith("raw") {
		p.advance(3)
		isRaw = true
	}
	p.ws()
	if p.startswith("source") {
		p.advance(pyuni.Len("source"))
		from = "str"
		p.ws()
		if p.peek() != '=' {
			raise(p.parseError("Invalid Syntax", ""))
		}
		p.advance(1)
	}
	start := p.pos
	expr := p.getExpression(false, nil, nil, nil)
	expr = p.applyExpressionFilters(expr, "include", nil, start)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.compiler.addInclude(expr, from, isRaw)
}

func (p *parser) eatCache() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	row, col := p.getRowCol(p.pos)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("cache"))
	start := p.pos
	args := p.filterArgList(p.getDefArgList(-1, true), start)
	startCache := func() { p.compiler.startCacheRegion(p.compiler.genCacheInfoFromArgList(args), row, col, "") }
	if p.matchColonForSingleLineShortFormDirective() {
		p.advance(1)
		p.getWhiteSpace(1, blanks)
		startCache()
		p.parse(p.findEOL(true), true)
		p.compiler.endCacheRegion()
		return
	}
	if p.peek() == ':' {
		p.advance(1)
	}
	p.ws()
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.pushToOpenDirectivesStack("cache")
	startCache()
}

func (p *parser) eatCall() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	row, col := p.getRowCol(p.pos)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("call"))
	start := p.pos
	orig := p.setting("useAutocalling")
	p.setSetting("useAutocalling", py.Bool(false))
	p.ws()
	var fn string
	if p.matchAt(p.cheetahVarStartRE) != nil {
		fn = p.getCheetahVar(false, false)
	} else {
		fn = p.getCheetahVar(true, true)
	}
	p.setSetting("useAutocalling", orig)
	p.applyExpressionFilters(p.slice(start, p.pos), "call", nil, start)
	p.ws()
	args := pyuni.Strip(p.getExpression(false, nil, []string{":"}, nil))
	if p.matchColonForSingleLineShortFormDirective() {
		p.advance(1)
		p.compiler.startCallRegion(fn, args, row, col)
		p.getWhiteSpace(1, blanks)
		p.parse(p.findEOL(false), true)
		p.compiler.endCallRegion()
		return
	}
	if p.peek() == ':' {
		p.advance(1)
	}
	p.ws()
	p.pushToOpenDirectivesStack("call")
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.compiler.startCallRegion(fn, args, row, col)
}

func (p *parser) eatCallArg() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getRowCol(p.pos)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("arg"))
	start := p.pos
	p.ws()
	name := p.getIdentifier()
	p.ws()
	name = p.applyExpressionFilters(name, "arg", nil, start)
	p.compiler.setCallArg(name)
	if p.peek() == ':' {
		p.getc()
	} else {
		p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	}
}

func (p *parser) eatFilter() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("filter"))
	p.ws()
	start := p.pos
	var theFilter string
	isKlass := false
	if p.matchAt(p.cheetahVarStartRE) != nil {
		isKlass = true
		theFilter = p.getExpression(false, nil, []string{":"}, nil)
	} else {
		theFilter = p.getIdentifier()
		p.ws()
	}
	theFilter = p.applyExpressionFilters(theFilter, "filter", nil, start)
	if p.matchColonForSingleLineShortFormDirective() {
		p.advance(1)
		p.getWhiteSpace(1, blanks)
		p.compiler.setFilter(theFilter, isKlass)
		p.parse(p.findEOL(false), true)
		p.compiler.closeFilterBlock()
		return
	}
	if p.peek() == ':' {
		p.advance(1)
	}
	p.ws()
	p.pushToOpenDirectivesStack("filter")
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.compiler.setFilter(theFilter, isKlass)
}

func (p *parser) eatTransform() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("transform"))
	p.ws()
	start := p.pos
	var transformer string
	if p.matchAt(p.cheetahVarStartRE) != nil {
		transformer = p.getExpression(false, nil, []string{":"}, nil)
	} else {
		transformer = p.getIdentifier()
		p.ws()
	}
	transformer = p.applyExpressionFilters(transformer, "transform", nil, start)
	if p.peek() == ':' {
		p.advance(1)
	}
	p.ws()
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.compiler.setTransform(transformer)
}

func (p *parser) eatErrorCatcher() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("errorCatcher"))
	p.ws()
	start := p.pos
	name := p.getIdentifier()
	name = p.applyExpressionFilters(name, "errorcatcher", nil, start)
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.compiler.setErrorCatcher(name)
}

func (p *parser) eatCapture() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	row, col := p.getRowCol(p.pos)
	p.getDirectiveStartToken()
	p.advance(pyuni.Len("capture"))
	start := p.pos
	p.ws()
	expr := p.getExpression(false, nil, []string{":"}, nil)
	expr = p.applyExpressionFilters(expr, "capture", nil, start)
	if p.matchColonForSingleLineShortFormDirective() {
		p.advance(1)
		p.compiler.startCaptureRegion(expr, row, col)
		p.getWhiteSpace(1, blanks)
		p.parse(p.findEOL(false), true)
		p.compiler.endCaptureRegion()
		return
	}
	if p.peek() == ':' {
		p.advance(1)
	}
	p.ws()
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.pushToOpenDirectivesStack("capture")
	p.compiler.startCaptureRegion(expr, row, col)
}

func (p *parser) eatIf() {
	clear := p.isLineClearToStartToken()
	endOfFirstLine := p.findEOL(false)
	row, col := p.getRowCol(p.pos)
	p.getDirectiveStartToken()
	start := p.pos
	parts := p.getExpressionParts(false, nil, []string{":"}, nil)
	expr := pyuni.Strip(strings.Join(parts, ""))
	expr = p.applyExpressionFilters(expr, "if", nil, start)
	if inStrings("then", parts) && inStrings("else", parts) {
		var cond, yes, no []string
		cur := &cond
		for _, part := range parts {
			switch pyuni.Strip(part) {
			case "then":
				cur = &yes
			case "else":
				cur = &no
			default:
				*cur = append(*cur, part)
			}
		}
		p.eatRestOfDirectiveTag(clear, endOfFirstLine)
		p.compiler.addTernaryExpr(strings.Join(cond, ""), strings.Join(yes, ""), strings.Join(no, ""), row, col)
		return
	}
	if p.matchColonForSingleLineShortFormDirective() {
		p.advance(1)
		p.compiler.addIf(expr, row, col)
		p.getWhiteSpace(1, blanks)
		p.parse(p.findEOL(true), true)
		p.compiler.commitStrConst()
		p.compiler.dedent()
		return
	}
	if p.peek() == ':' {
		p.advance(1)
	}
	p.ws()
	p.eatRestOfDirectiveTag(clear, endOfFirstLine)
	p.pushToOpenDirectivesStack("if")
	p.compiler.addIf(expr, row, col)
}

func (p *parser) handleEndDef() {
	nested := p.compiler.truth("allowNestedDefScopes") && p.openDefCount() > 0
	if !nested {
		p.compiler.closeDef()
		return
	}
	p.restoreUseSearchList()
	p.compiler.commitStrConst()
	p.compiler.dedent()
}

// restoreUseSearchList puts back the useSearchList setting a multi-line
// closure (or nested #def) turned off.
func (p *parser) restoreUseSearchList() {
	if p.useSearchListOrig == nil {
		raise(pyErr("AttributeError", "'_HighLevelParser' object has no attribute '_useSearchList_orig'"))
	}
	p.setSetting("useSearchList", p.useSearchListOrig)
}

// filterArgList passes the #cache arguments through the
// expressionFilterHooks as the list of (name, default) pairs the original
// gives them.
func (p *parser) filterArgList(args []defArg, start int) []defArg {
	hooks := must(py.ToList(p.setting("expressionFilterHooks")))
	if len(hooks) == 0 {
		return args
	}
	items := make([]py.Value, len(args))
	for i, a := range args {
		def := py.None()
		if a.def != nil {
			def = py.String(*a.def)
		}
		items[i] = py.Tuple(py.String(a.name), def)
	}
	v := py.List(items...)
	for _, h := range hooks {
		v = callKw(h, nil, py.Keyword{Name: "parser", Value: p.value()}, py.Keyword{Name: "expr", Value: v},
			py.Keyword{Name: "exprType", Value: py.String("cache")}, py.Keyword{Name: "rawExpr", Value: py.None()},
			py.Keyword{Name: "startPos", Value: py.Int(int64(start))})
	}
	var out []defArg
	check(py.ForEach(v, func(item py.Value) error {
		return guard(func() {
			kv := must(py.Unpack(item, 2))
			a := defArg{name: str(kv[0])}
			if !py.IsNone(kv[1]) {
				d := str(kv[1])
				a.def = &d
			}
			out = append(out, a)
		})
	}))
	return out
}

func (p *parser) pushToOpenDirectivesStack(name string) {
	if !inStrings(name, p.closeableDirectives) {
		raise(assertErr())
	}
	p.openDirectivesStack = append(p.openDirectivesStack, name)
}

func (p *parser) popFromOpenDirectivesStack(name string) {
	if len(p.openDirectivesStack) == 0 {
		raise(p.parseError("#end found, but nothing to end", ""))
	}
	top := p.openDirectivesStack[len(p.openDirectivesStack)-1]
	if top != name {
		raise(p.parseError("#end "+name+" found, expected #end "+top, ""))
	}
	p.openDirectivesStack = p.openDirectivesStack[:len(p.openDirectivesStack)-1]
}

func (p *parser) assertEmptyOpenDirectivesStack() {
	if len(p.openDirectivesStack) > 0 {
		raise(p.parseError("Some #directives are missing their corresponding #end ___ tag: "+
			strings.Join(p.openDirectivesStack, ", "), ""))
	}
}
