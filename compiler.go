// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Compiler.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyre"
	"github.com/CheetahTemplate3/cheetah-go/internal/pyuni"
)

const (
	noCache      = 0
	staticCache  = 1
	refreshCache = 2
)

var (
	barCommentRE = pyre.MustCompile(`#+$`, 0)
	elseIfRE     = pyre.MustCompile(`else[ \f\t]+if`, 0)
)

// initMethodInitCheetah is Compiler._initMethod_initCheetah.
var initMethodInitCheetah = strings.ReplaceAll(`if not self._CHEETAH__instanceInitialized:
    cheetahKWArgs = {}
    allowedKWs = 'searchList namespaces filter filtersLib errorCatcher'.split()
    for k,v in KWs.items():
        if k in allowedKWs: cheetahKWArgs[k] = v
    self._initCheetahInstance(**cheetahKWArgs)
`, "\n", "\n"+strings.Repeat(" ", 8))

// lineColText is '%s, col %s' % lineCol.
func lineColText(row, col int) string { return strconv.Itoa(row) + ", col " + strconv.Itoa(col) }

// titleCaseClassName converts a module name to a title-case class name.
func titleCaseClassName(name string) string {
	stripped := strings.TrimLeft(name, "_")
	lead := name[:len(name)-len(stripped)]
	parts := strings.Split(stripped, "_")
	for i, part := range parts {
		rs := []rune(part)
		if len(rs) > 0 {
			parts[i] = pyuni.Upper(string(rs[:1])) + string(rs[1:])
		}
	}
	className := lead + strings.Join(parts, "")
	if isPyKeyword(className) || className == "None" || className == "True" || className == "False" {
		className += "_"
	}
	return className
}

func isPyKeyword(s string) bool {
	return inStrings(s, []string{"False", "None", "True", "and", "as", "assert", "async", "await", "break",
		"class", "continue", "def", "del", "elif", "else", "except", "finally", "for", "from", "global", "if",
		"import", "in", "is", "lambda", "nonlocal", "not", "or", "pass", "raise", "return", "try", "while",
		"with", "yield"})
}

// genTimeInterval converts a cache interval ('30s', '5m', '2h', '1d', '1w'
// or minutes) to seconds.
func genTimeInterval(s string) float64 {
	rs := []rune(s)
	if len(rs) == 0 {
		raise(pyErr("IndexError", "string index out of range"))
	}
	num := func(t string) float64 {
		return must(py.ToFloat(must(py.Call(py.Builtin("float"), []py.Value{py.String(t)}, nil))))
	}
	head := string(rs[:len(rs)-1])
	switch rs[len(rs)-1] {
	case 's':
		return num(head)
	case 'm':
		return float64(num(head) * 60)
	case 'h':
		return float64(float64(num(head)*60) * 60)
	case 'd':
		return float64(float64(float64(num(head)*60)*60) * 24)
	case 'w':
		return float64(float64(float64(float64(num(head)*60)*60)*24) * 7)
	}
	return float64(num(s) * 60)
}

// ---------------------------------------------------------------- method compilers

// callRegion is the CallDetails of a #call region.
type callRegion struct {
	id, functionName, args string
	row, col               int
	usesKeywordArgs        bool
	currentArgname         string
}

type captureRegion struct {
	id, assignTo string
}

// methodCompiler is MethodCompiler, and AutoMethodCompiler when auto is set:
// the code of one method of the generated class.
type methodCompiler struct {
	class          *classCompiler
	auto           bool
	name           string
	initialComment string
	decorators     []string

	indentStep      string
	indentLev       int
	pendingStrConst []string
	signature       string // MethodCompiler's _methodSignature
	methodDefText   string
	docStringLines  []string
	bodyChunks      []string

	cacheRegions   []string
	callRegions    []*callRegion
	captureRegions []*captureRegion
	filterRegions  []string

	errorCatcherOn bool
	hasReturn      bool
	isGenerator    bool
	repeatCount    int

	argStringList    []defArg
	streamingEnabled bool
	kwargsName       string
}

func (c *classCompiler) newMethodCompiler(name string, auto bool, comment string) *methodCompiler {
	m := &methodCompiler{class: c, auto: auto, name: name, initialComment: comment, repeatCount: -1}
	m.indentStep = must(py.Str(c.module.setting("indentationStep")))
	m.indentLev = c.module.intSetting("initialMethIndentLevel")
	if auto {
		m.argStringList = []defArg{{name: "self"}}
		m.streamingEnabled = true
	}
	m.decorators = c.decoratorsForNextMethod
	c.decoratorsForNextMethod = nil
	return m
}

func (m *methodCompiler) mod() *moduleCompiler { return m.class.module }

func (m *methodCompiler) setting(name string) py.Value { return m.mod().setting(name) }

func (m *methodCompiler) truth(name string) bool { return m.mod().truth(name) }

func (m *methodCompiler) indentation() string {
	return strings.Repeat(m.indentStep, max(m.indentLev, 0))
}

func (m *methodCompiler) indent() { m.indentLev++ }

func (m *methodCompiler) dedent() {
	if m.indentLev == 0 {
		raise(compilerError("Attempt to dedent when the indentLev is 0"))
	}
	m.indentLev--
}

func (m *methodCompiler) methodDef() string {
	if m.methodDefText != "" {
		return m.methodDefText
	}
	m.commitStrConst()
	m.methodDefText = m.methodSignature() + "\n" + m.docString() + strings.Join(m.bodyChunks, "")
	return m.methodDefText
}

func (m *methodCompiler) docString() string {
	if len(m.docStringLines) == 0 {
		return ""
	}
	ind := m.indentStep + m.indentStep
	lines := make([]string, len(m.docStringLines))
	for i, l := range m.docStringLines {
		lines[i] = strings.ReplaceAll(l, `"""`, "'''")
	}
	return ind + "\"\"\"\n" + ind + strings.Join(lines, "\n"+ind) + "\n" + ind + "\"\"\"\n"
}

func (m *methodCompiler) addMethDocString(line string) {
	m.docStringLines = append(m.docStringLines, strings.ReplaceAll(line, "%", "%%"))
}

func (m *methodCompiler) addChunk(chunk string) {
	m.commitStrConst()
	m.bodyChunks = append(m.bodyChunks, "\n"+m.indentation()+chunk)
}

func (m *methodCompiler) appendToPrevChunk(s string) {
	if len(m.bodyChunks) == 0 {
		raise(pyErr("IndexError", "list index out of range"))
	}
	m.bodyChunks[len(m.bodyChunks)-1] += s
}

func (m *methodCompiler) addWriteChunk(chunk string) { m.addChunk("write(" + chunk + ")") }

// addFilteredChunk writes the value of chunk through the current filter.
// filterArgs nil is None; rawExpr "" is None; row 0 is no position.
func (m *methodCompiler) addFilteredChunk(chunk string, filterArgs *string, rawExpr string, row, col int) {
	args := ""
	if filterArgs != nil {
		args = *filterArgs
	}
	if m.truth("includeRawExprInFilterArgs") && rawExpr != "" {
		args += ", rawExpr=" + pyuni.ReprString(rawExpr)
	}
	if !m.truth("alwaysFilterNone") {
		if m.truth("useFilters") {
			m.addChunk("write(_filter(" + chunk + args + "))")
		} else {
			m.addChunk("write(str(" + chunk + "))")
		}
		return
	}
	if rawExpr != "" && !strings.ContainsAny(rawExpr, "\n\r") {
		m.addChunk("_v = " + chunk + " # " + pyuni.ReprString(rawExpr))
		if row != 0 {
			m.appendToPrevChunk(" on line " + lineColText(row, col))
		}
	} else {
		m.addChunk("_v = " + chunk)
	}
	if m.truth("useFilters") {
		m.addChunk("if _v is not None: write(_filter(_v" + args + "))")
	} else {
		m.addChunk("if _v is not None: write(str(_v))")
	}
}

// commitStrConst adds the code writing the pending text, as a triple-quoted
// string literal.
func (m *methodCompiler) commitStrConst() {
	if len(m.pendingStrConst) == 0 {
		return
	}
	s := strings.Join(m.pendingStrConst, "")
	m.pendingStrConst = nil
	if s == "" {
		return
	}
	r := []rune(pyuni.ReprString(s))
	body, err := escapedNewlineRE.Sub("\\1\n", r[1:len(r)-1], 0)
	if err != nil {
		raise(reError(err))
	}
	q := `"""`
	if r[0] == '\'' {
		q = "'''"
	}
	m.addWriteChunk(q + body + q)
}

func (m *methodCompiler) handleWSBeforeDirective() {
	if len(m.pendingStrConst) == 0 {
		return
	}
	last := []rune(m.pendingStrConst[len(m.pendingStrConst)-1])
	bol := 0
	for i := len(last) - 1; i >= 0; i-- {
		if last[i] == '\n' || last[i] == '\r' {
			bol = i + 1
			break
		}
	}
	if bol < len(last) {
		m.pendingStrConst[len(m.pendingStrConst)-1] = string(last[:bol])
	}
}

func (m *methodCompiler) addStrConst(s string) { m.pendingStrConst = append(m.pendingStrConst, s) }

func (m *methodCompiler) addMethComment(comm string) {
	m.addChunk("#" + strings.Repeat(" ", max(m.mod().intSetting("commentOffset"), 0)) + comm)
}

func (m *methodCompiler) addPlaceholder(ph *placeholder) {
	cacheInfo := m.genCacheInfo(ph.cacheParts)
	if cacheInfo != nil {
		r := []rune(pyuni.ReprString(ph.raw))
		check(py.SetItem(cacheInfo, py.String("ID"), py.String(string(r[1:len(r)-1]))))
		m.startCacheRegion(cacheInfo, ph.row, ph.col)
	}
	expr := ph.expr
	if m.errorCatcherOn {
		name := m.class.addErrorCatcherCall(expr, ph.raw, ph.row, ph.col)
		expr = "self." + name + "(localsDict=locals())"
	}
	if ph.silent {
		m.addChunk("try:")
		m.indent()
		m.addFilteredChunk(expr, ph.filterArgs, ph.raw, ph.row, ph.col)
		m.dedent()
		m.addChunk("except NotFound: pass")
	} else {
		m.addFilteredChunk(expr, ph.filterArgs, ph.raw, ph.row, ph.col)
	}
	if m.truth("outputRowColComments") {
		m.appendToPrevChunk(" # from line " + lineColText(ph.row, ph.col) + ".")
	}
	if cacheInfo != nil {
		m.endCacheRegion()
	}
}

// genCacheInfo deciphers a placeholder's cache token: nil when it has none.
func (m *methodCompiler) genCacheInfo(parts *pyre.Match) py.Value {
	if parts == nil {
		raise(keyErr("REFRESH_CACHE"))
	}
	if g, ok := parts.GroupByName("REFRESH_CACHE"); ok && g != "" {
		iv, _ := parts.GroupByName("interval")
		d := py.EmptyDict()
		check(py.SetItem(d, py.String("type"), py.Int(refreshCache)))
		check(py.SetItem(d, py.String("interval"), py.Float(genTimeInterval(iv))))
		return d
	}
	if g, ok := parts.GroupByName("STATIC_CACHE"); ok && g != "" {
		d := py.EmptyDict()
		check(py.SetItem(d, py.String("type"), py.Int(staticCache)))
		return d
	}
	return nil
}

func (m *methodCompiler) addSet(expr string, c setComponents, style int) {
	if style == setGlobal {
		lv := []rune(c.lvalue)
		p1, p2 := runeFind(lv, []rune("."), 0), runeFind(lv, []rune("["), 0)
		var split int
		switch {
		case p1 > 0 && p2 == -1:
			split = p1
		case p1 > 0 && p1 < max(p2, 0):
			split = p1
		default:
			split = p2
		}
		primary, secondary := c.lvalue, ""
		if split > 0 {
			primary, secondary = string(lv[:split]), string(lv[split:])
		}
		expr = `self._CHEETAH__globalSetVars["` + primary + `"]` + secondary + " " + c.op + " " + pyuni.Strip(c.rvalue)
	}
	if style == setModule {
		m.mod().addModuleGlobal(expr)
	} else {
		m.addChunk(expr)
	}
}

func (m *methodCompiler) addInclude(sourceExpr, includeFrom string, isRaw bool) {
	m.addChunk("self._handleCheetahInclude(" + sourceExpr + ", trans=trans, includeFrom=\"" + includeFrom +
		"\", raw=" + pyBoolRepr(isRaw) + ")")
}

func pyBoolRepr(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

func (m *methodCompiler) addIndentingDirective(expr string, row, col int) {
	if expr != "" && lastRune(expr) != ':' {
		expr += ":"
	}
	m.addChunk(expr)
	if row != 0 {
		m.appendToPrevChunk(" # generated from line " + lineColText(row, col))
	}
	m.indent()
}

func (m *methodCompiler) addReIndentingDirective(expr string, dedent bool, row, col int) {
	m.commitStrConst()
	if dedent {
		m.dedent()
	}
	if lastRune(expr) != ':' {
		expr += ":"
	}
	m.addChunk(expr)
	if row != 0 {
		m.appendToPrevChunk(" # generated from line " + lineColText(row, col))
	}
	m.indent()
}

func (m *methodCompiler) addTernaryExpr(cond, yes, no string, row, col int) {
	m.addIndentingDirective(cond, row, col)
	m.addFilteredChunk(yes, nil, "", 0, 0)
	m.dedent()
	m.addIndentingDirective("else", 0, 0)
	m.addFilteredChunk(no, nil, "", 0, 0)
	m.dedent()
}

func (m *methodCompiler) addElse(expr string, dedent bool, row, col int) {
	expr, err := elseIfRE.Sub("elif", []rune(expr), 0)
	if err != nil {
		raise(reError(err))
	}
	m.addReIndentingDirective(expr, dedent, row, col)
}

func (m *methodCompiler) addRepeat(expr string, row, col int) {
	m.repeatCount++
	m.addIndentingDirective("for __i"+strconv.Itoa(m.repeatCount)+" in range("+expr+")", row, col)
}

func (m *methodCompiler) addUnless(expr string) { m.addIndentingDirective("if not ("+expr+")", 0, 0) }

func argString(args []defArg, sep string) string {
	chunks := make([]string, len(args))
	for i, a := range args {
		chunks[i] = a.name
		if a.def != nil {
			chunks[i] += "=" + *a.def
		}
	}
	return strings.Join(chunks, sep)
}

func (m *methodCompiler) addClosure(name string, args []defArg, comment string) {
	m.addIndentingDirective("def "+name+"("+argString(args, ",")+"):", 0, 0)
	m.addChunk("#" + comment)
}

func (m *methodCompiler) addReturn(expr string) {
	if m.isGenerator {
		raise(assertErr())
	}
	m.addChunk(expr)
	m.hasReturn = true
}

func (m *methodCompiler) addYield(expr string) {
	if m.hasReturn {
		raise(assertErr())
	}
	m.isGenerator = true
	if pyuni.Strip(strings.ReplaceAll(expr, "yield", "")) != "" {
		m.addChunk(expr)
		return
	}
	m.addChunk("if _dummyTrans:")
	m.indent()
	m.addChunk("yield trans.response().getvalue()")
	m.addChunk("trans = DummyTransaction()")
	m.addChunk("write = trans.response().write")
	m.dedent()
	m.addChunk("else:")
	m.indent()
	m.addChunk(`raise TypeError("This method cannot be called with a trans arg")`)
	m.dedent()
}

func (m *methodCompiler) addStop() {
	m.addChunk(`return _dummyTrans and trans.response().getvalue() or ""`)
}

func (m *methodCompiler) addPSP(psp string) {
	m.commitStrConst()
	rs := []rune(psp)
	if len(rs) == 0 {
		raise(pyErr("IndexError", "string index out of range"))
	}
	autoIndent := false
	switch {
	case rs[0] == '=':
		if len(rs) > 1 {
			m.addWriteChunk("_filter(" + string(rs[1:]) + ")")
		}
		return
	case pyuni.Lower(psp) == "end":
		m.dedent()
		return
	case rs[len(rs)-1] == '$':
		autoIndent = true
		psp = string(rs[:len(rs)-1])
	case rs[len(rs)-1] == ':':
		autoIndent = true
	}
	for _, line := range pyuni.SplitLines(psp, false) {
		m.addChunk(line)
	}
	if autoIndent {
		m.indent()
	}
}

// startCacheRegion begins a #cache region or a cached placeholder: cacheInfo
// is the dict the compiler records in the generated code.
func (m *methodCompiler) startCacheRegion(cacheInfo py.Value, row, col int) {
	get := func(key string) (py.Value, bool) {
		ok := must(py.Contains(cacheInfo, py.String(key)))
		if !ok {
			return nil, false
		}
		return must(py.GetItem(cacheInfo, py.String(key))), true
	}
	id := m.mod().nextCacheID()
	if v, ok := get("id"); ok && must(py.Truth(v)) {
		id = must(py.Str(v))
	}
	varyBy := pyuni.ReprString(id)
	if v, ok := get("varyBy"); ok {
		varyBy = must(py.Str(v))
	}
	m.cacheRegions = append(m.cacheRegions, id)
	m.addChunk("")
	m.addChunk("## START CACHE REGION: ID=" + id + ". line " + lineColText(row, col) + " in the source.")
	m.addChunk("_RECACHE_" + id + " = False")
	m.addChunk("_cacheRegion_" + id + " = self.getCacheRegion(regionID=" + pyuni.ReprString(id) + ", cacheInfo=" +
		must(py.Repr(cacheInfo)) + ")")
	m.addChunk("if _cacheRegion_" + id + ".isNew():")
	m.indent()
	m.addChunk("_RECACHE_" + id + " = True")
	m.dedent()
	m.addChunk("_cacheItem_" + id + " = _cacheRegion_" + id + ".getCacheItem(" + varyBy + ")")
	m.addChunk("if _cacheItem_" + id + ".hasExpired():")
	m.indent()
	m.addChunk("_RECACHE_" + id + " = True")
	m.dedent()
	if test, ok := get("test"); ok && must(py.Truth(test)) {
		m.addChunk("if " + must(py.Str(test)) + ":")
		m.indent()
		m.addChunk("_RECACHE_" + id + " = True")
		m.dedent()
	}
	m.addChunk("if (not _RECACHE_" + id + ") and _cacheItem_" + id + ".getRefreshTime():")
	m.indent()
	m.addChunk("try:")
	m.indent()
	m.addChunk("_output = _cacheItem_" + id + ".renderOutput()")
	m.dedent()
	m.addChunk("except KeyError:")
	m.indent()
	m.addChunk("_RECACHE_" + id + " = True")
	m.dedent()
	m.addChunk("else:")
	m.indent()
	m.addWriteChunk("_output")
	m.addChunk("del _output")
	m.dedent()
	m.dedent()
	m.addChunk("if _RECACHE_" + id + " or not _cacheItem_" + id + ".getRefreshTime():")
	m.indent()
	m.addChunk("_orig_trans" + id + " = trans")
	m.addChunk("trans = _cacheCollector_" + id + " = DummyTransaction()")
	m.addChunk("write = _cacheCollector_" + id + ".response().write")
	if interval, ok := get("interval"); ok && must(py.Truth(interval)) {
		m.addChunk("_cacheItem_" + id + ".setExpiryTime(currentTime() +" + must(py.Str(interval)) + ")")
	}
}

func (m *methodCompiler) endCacheRegion() {
	if len(m.cacheRegions) == 0 {
		raise(pyErr("IndexError", "pop from empty list"))
	}
	id := m.cacheRegions[len(m.cacheRegions)-1]
	m.cacheRegions = m.cacheRegions[:len(m.cacheRegions)-1]
	m.addChunk("trans = _orig_trans" + id)
	m.addChunk("write = trans.response().write")
	m.addChunk("_cacheData = _cacheCollector_" + id + ".response().getvalue()")
	m.addChunk("_cacheItem_" + id + ".setData(_cacheData)")
	m.addWriteChunk("_cacheData")
	m.addChunk("del _cacheData")
	m.addChunk("del _cacheCollector_" + id)
	m.addChunk("del _orig_trans" + id)
	m.dedent()
	m.addChunk("## END CACHE REGION: " + id)
	m.addChunk("")
}

func (m *methodCompiler) startCallRegion(functionName, args string, row, col int) {
	id := m.mod().nextCacheID()
	m.callRegions = append(m.callRegions, &callRegion{id: id, functionName: functionName, args: args, row: row, col: col})
	m.addChunk("## START CALL REGION: " + id + " of " + functionName + " at line " + lineColText(row, col) +
		" in the source.")
	m.addChunk("_orig_trans" + id + " = trans")
	m.addChunk("_wasBuffering" + id + " = self._CHEETAH__isBuffering")
	m.addChunk("self._CHEETAH__isBuffering = True")
	m.addChunk("trans = _callCollector" + id + " = DummyTransaction()")
	m.addChunk("write = _callCollector" + id + ".response().write")
}

func (m *methodCompiler) topCallRegion() *callRegion {
	if len(m.callRegions) == 0 {
		raise(pyErr("IndexError", "list index out of range"))
	}
	return m.callRegions[len(m.callRegions)-1]
}

func (m *methodCompiler) setCallArg(name string) {
	cr := m.topCallRegion()
	if cr.usesKeywordArgs {
		m.endCallArg()
	} else {
		cr.usesKeywordArgs = true
		m.addChunk("_callKws" + cr.id + " = {}")
		m.addChunk("_currentCallArgname" + cr.id + " = " + pyuni.ReprString(name))
	}
	cr.currentArgname = name
}

func (m *methodCompiler) endCallArg() {
	cr := m.topCallRegion()
	m.addChunk("_callKws" + cr.id + "[" + pyuni.ReprString(cr.currentArgname) + "] = _callCollector" + cr.id +
		".response().getvalue()")
	m.addChunk("del _callCollector" + cr.id)
	m.addChunk("trans = _callCollector" + cr.id + " = DummyTransaction()")
	m.addChunk("write = _callCollector" + cr.id + ".response().write")
}

func (m *methodCompiler) endCallRegion() {
	cr := m.topCallRegion()
	id := cr.id
	reset := func() {
		m.addChunk("trans = _orig_trans" + id)
		m.addChunk("write = trans.response().write")
		m.addChunk("self._CHEETAH__isBuffering = _wasBuffering" + id + " ")
		m.addChunk("del _wasBuffering" + id)
		m.addChunk("del _orig_trans" + id)
	}
	args := cr.args
	if !cr.usesKeywordArgs {
		reset()
		m.addChunk("_callArgVal" + id + " = _callCollector" + id + ".response().getvalue()")
		m.addChunk("del _callCollector" + id)
		if args != "" {
			args = ", " + args
		}
		m.addFilteredChunk(cr.functionName+"(_callArgVal"+id+args+")", nil, "", 0, 0)
		m.addChunk("del _callArgVal" + id)
	} else {
		if args != "" {
			args += ", "
		}
		m.endCallArg()
		reset()
		m.addFilteredChunk(cr.functionName+"("+args+"**_callKws"+id+")", nil, "", 0, 0)
		m.addChunk("del _callKws" + id)
	}
	m.addChunk("## END CALL REGION: " + id + " of " + cr.functionName + " at line " + lineColText(cr.row, cr.col) +
		" in the source.")
	m.addChunk("")
	m.callRegions = m.callRegions[:len(m.callRegions)-1]
}

func (m *methodCompiler) startCaptureRegion(assignTo string, row, col int) {
	id := m.mod().nextCacheID()
	m.captureRegions = append(m.captureRegions, &captureRegion{id: id, assignTo: assignTo})
	m.addChunk("## START CAPTURE REGION: " + id + " " + assignTo + " at line " + lineColText(row, col) +
		" in the source.")
	m.addChunk("_orig_trans" + id + " = trans")
	m.addChunk("_wasBuffering" + id + " = self._CHEETAH__isBuffering")
	m.addChunk("self._CHEETAH__isBuffering = True")
	m.addChunk("trans = _captureCollector" + id + " = DummyTransaction()")
	m.addChunk("write = _captureCollector" + id + ".response().write")
}

func (m *methodCompiler) endCaptureRegion() {
	if len(m.captureRegions) == 0 {
		raise(pyErr("IndexError", "pop from empty list"))
	}
	cr := m.captureRegions[len(m.captureRegions)-1]
	m.captureRegions = m.captureRegions[:len(m.captureRegions)-1]
	id := cr.id
	m.addChunk("trans = _orig_trans" + id)
	m.addChunk("write = trans.response().write")
	m.addChunk("self._CHEETAH__isBuffering = _wasBuffering" + id + " ")
	m.addChunk(cr.assignTo + " = _captureCollector" + id + ".response().getvalue()")
	m.addChunk("del _orig_trans" + id)
	m.addChunk("del _captureCollector" + id)
	m.addChunk("del _wasBuffering" + id)
}

func (m *methodCompiler) setErrorCatcher(name string) {
	m.errorCatcherOn = true
	m.addChunk(`if "` + name + `" in self._CHEETAH__errorCatchers:`)
	m.indent()
	m.addChunk(`self._CHEETAH__errorCatcher = self._CHEETAH__errorCatchers["` + name + `"]`)
	m.dedent()
	m.addChunk("else:")
	m.indent()
	m.addChunk(`self._CHEETAH__errorCatcher = self._CHEETAH__errorCatchers["` + name + `"] = ErrorCatchers.` +
		name + "(self)")
	m.dedent()
}

func (m *methodCompiler) setTransform(transformer string) {
	m.addChunk("trans = TransformerTransaction()")
	m.addChunk("trans._response = trans.response()")
	m.addChunk("trans._response._filter = " + transformer)
	m.addChunk("write = trans._response.write")
}

func (m *methodCompiler) setFilter(theFilter string, isKlass bool) {
	id := m.mod().nextCacheID()
	m.filterRegions = append(m.filterRegions, id)
	m.addChunk("_orig_filter" + id + " = _filter")
	switch {
	case isKlass:
		m.addChunk("_filter = self._CHEETAH__currentFilter = " + pyuni.Strip(theFilter) + "(self).filter")
	case pyuni.Lower(theFilter) == "none":
		m.addChunk("_filter = self._CHEETAH__initialFilter")
	default:
		m.addChunk("filterName = " + pyuni.ReprString(theFilter))
		m.addChunk(`if "` + theFilter + `" in self._CHEETAH__filters:`)
		m.indent()
		m.addChunk("_filter = self._CHEETAH__currentFilter = self._CHEETAH__filters[filterName]")
		m.dedent()
		m.addChunk("else:")
		m.indent()
		m.addChunk("_filter = self._CHEETAH__currentFilter = \\\n\t\t\tself._CHEETAH__filters[filterName] = " +
			"getattr(self._CHEETAH__filtersLib, filterName)(self).filter")
		m.dedent()
	}
}

func (m *methodCompiler) closeFilterBlock() {
	if len(m.filterRegions) == 0 {
		raise(pyErr("IndexError", "pop from empty list"))
	}
	id := m.filterRegions[len(m.filterRegions)-1]
	m.filterRegions = m.filterRegions[:len(m.filterRegions)-1]
	m.addChunk("_filter = self._CHEETAH__currentFilter = _orig_filter" + id)
}

// ---- AutoMethodCompiler

func (m *methodCompiler) useKWsDictArgForPassingTrans() bool {
	for _, a := range m.argStringList {
		if a.name == "trans" {
			return false
		}
	}
	return m.name != "respond" && m.truth("useKWsDictArgForPassingTrans")
}

func (m *methodCompiler) isClassMethod() bool { return inStrings("@classmethod", m.decorators) }

func (m *methodCompiler) isStaticMethod() bool { return inStrings("@staticmethod", m.decorators) }

func (m *methodCompiler) cleanupState() {
	if !m.auto {
		return
	}
	m.commitStrConst()
	if len(m.cacheRegions) > 0 {
		m.endCacheRegion()
	}
	if len(m.callRegions) > 0 {
		m.endCallRegion()
	}
	if m.streamingEnabled {
		kwargsName, positional := "", ""
		for _, a := range m.argStringList {
			n := pyuni.Strip(a.name)
			if strings.HasPrefix(n, "**") {
				kwargsName = strings.ReplaceAll(n, "**", "")
				break
			} else if strings.HasPrefix(n, "*") {
				positional = strings.ReplaceAll(n, "*", "")
			}
		}
		if kwargsName == "" && m.useKWsDictArgForPassingTrans() {
			kwargsName = "KWS"
			m.addMethArg("**KWS", nil)
		}
		m.kwargsName = kwargsName
		if !m.useKWsDictArgForPassingTrans() {
			if kwargsName == "" && positional == "" {
				none := "None"
				m.addMethArg("trans", &none)
			} else {
				m.streamingEnabled = false
			}
		}
	}
	m.indentLev = m.mod().intSetting("initialMethIndentLevel")
	main := m.bodyChunks
	m.bodyChunks = nil
	m.addAutoSetupCode()
	m.bodyChunks = append(m.bodyChunks, main...)
	m.addAutoCleanupCode()
}

func (m *methodCompiler) addAutoSetupCode() {
	if m.initialComment != "" {
		m.addChunk(m.initialComment)
	}
	if m.streamingEnabled && !m.isClassMethod() && !m.isStaticMethod() {
		if m.useKWsDictArgForPassingTrans() && m.kwargsName != "" {
			m.addChunk(`trans = ` + m.kwargsName + `.get("trans")`)
		}
		m.addChunk("if (not trans and not self._CHEETAH__isBuffering and not callable(self.transaction)):")
		m.indent()
		m.addChunk("trans = self.transaction # is None unless self.awake() was called")
		m.dedent()
		m.addChunk("if not trans:")
		m.indent()
		m.addChunk("trans = DummyTransaction()")
		if m.truth("autoAssignDummyTransactionToSelf") {
			m.addChunk("self.transaction = trans")
		}
		m.addChunk("_dummyTrans = True")
		m.dedent()
		m.addChunk("else: _dummyTrans = False")
	} else {
		m.addChunk("trans = DummyTransaction()")
		m.addChunk("_dummyTrans = True")
	}
	m.addChunk("write = trans.response().write")
	if m.truth("useNameMapper") {
		var names []string
		for _, a := range m.argStringList {
			names = append(names, a.name)
		}
		allowSL := m.truth("allowSearchListAsMethArg")
		switch {
		case allowSL && inStrings("SL", names):
		case allowSL && inStrings("searchList", names):
			m.addChunk("SL = searchList")
		case !m.isClassMethod() && !m.isStaticMethod():
			m.addChunk("SL = self._CHEETAH__searchList")
		default:
			m.addChunk("SL = [KWS]")
		}
	}
	if m.truth("useFilters") {
		if m.isClassMethod() || m.isStaticMethod() {
			m.addChunk("_filter = lambda x, **kwargs: unicode(x)")
		} else {
			m.addChunk("_filter = self._CHEETAH__currentFilter")
		}
	}
	m.addChunk("")
	m.addChunk(strings.Repeat("#", 40))
	m.addChunk("## START - generated method body")
	m.addChunk("")
}

func (m *methodCompiler) addAutoCleanupCode() {
	m.addChunk("")
	m.addChunk(strings.Repeat("#", 40))
	m.addChunk("## END - generated method body")
	m.addChunk("")
	if !m.isGenerator {
		m.addStop()
	}
	m.addChunk("")
}

func (m *methodCompiler) addMethArg(name string, def *string) {
	m.argStringList = append(m.argStringList, defArg{name: name, def: def})
}

func (m *methodCompiler) methodSignature() string {
	if !m.auto {
		return m.indentStep + m.signature + ":"
	}
	var chunks []string
	for _, a := range m.argStringList {
		chunk := a.name
		if chunk == "self" && m.isClassMethod() {
			chunk = "cls"
		}
		if chunk == "self" && m.isStaticMethod() {
			continue
		}
		if a.def != nil {
			chunk += "=" + *a.def
		}
		chunks = append(chunks, chunk)
	}
	var b strings.Builder
	for _, d := range m.decorators {
		b.WriteString(m.indentStep + d + "\n")
	}
	b.WriteString(m.indentStep + "def " + m.name + "(" + strings.Join(chunks, ", ") + "):\n\n")
	return b.String()
}

// ---------------------------------------------------------------- class compiler

// classCompiler is ClassCompiler: the generated template class.
type classCompiler struct {
	module                  *moduleCompiler
	fileName                string
	className               string
	mainMethodName          string
	classDefText            string
	decoratorsForNextMethod []string
	activeMethods           []*methodCompiler
	finishedMethods         []*methodCompiler
	methodsIndex            map[string]*methodCompiler
	baseClass               string
	classDocStringLines     []string
	generatedAttribs        []string
	initMethChunks          []string
	errorCatcherCount       int
	errorCatcherMethods     map[string]string
}

func newClassCompiler(module *moduleCompiler, className, mainMethodName, fileName string) *classCompiler {
	c := &classCompiler{module: module, className: className, mainMethodName: mainMethodName, fileName: fileName,
		methodsIndex: map[string]*methodCompiler{}, baseClass: "Template", errorCatcherMethods: map[string]string{}}
	c.generatedAttribs = []string{"_CHEETAH__instanceInitialized = False", "_CHEETAH_version = __CHEETAH_version__",
		"_CHEETAH_versionTuple = __CHEETAH_versionTuple__"}
	if module.truth("addTimestampsToCompilerOutput") {
		c.generatedAttribs = append(c.generatedAttribs, "_CHEETAH_genTime = __CHEETAH_genTime__",
			"_CHEETAH_genTimestamp = __CHEETAH_genTimestamp__")
	}
	c.generatedAttribs = append(c.generatedAttribs, "_CHEETAH_src = __CHEETAH_src__",
		"_CHEETAH_srcLastModified = __CHEETAH_srcLastModified__")
	if meta := module.setting("templateMetaclass"); must(py.Truth(meta)) {
		c.generatedAttribs = append(c.generatedAttribs, "__metaclass__ = "+must(py.Str(meta)))
	}
	main := c.spawnMethodCompiler(mainMethodName, true, "## CHEETAH: main method generated for this template")
	c.activeMethods = append(c.activeMethods, main)
	if fileName != "" && module.truth("monitorSrcFile") {
		c.addSourceFileMonitoring(fileName)
	}
	return c
}

// active is the method compiler at the top of the active methods stack,
// which the class compiler's attribute lookups reach.
func (c *classCompiler) active(attr string) *methodCompiler {
	if len(c.activeMethods) == 0 {
		raise(pyErr("AttributeError", attr))
	}
	return c.activeMethods[len(c.activeMethods)-1]
}

func (c *classCompiler) spawnMethodCompiler(name string, auto bool, comment string) *methodCompiler {
	m := c.newMethodCompiler(name, auto, comment)
	c.methodsIndex[name] = m
	return m
}

func (c *classCompiler) swallowMethodCompiler(m *methodCompiler, front bool) {
	m.cleanupState()
	if front {
		c.finishedMethods = append([]*methodCompiler{m}, c.finishedMethods...)
	} else {
		c.finishedMethods = append(c.finishedMethods, m)
	}
}

func (c *classCompiler) cleanupState() {
	for len(c.activeMethods) > 0 {
		m := c.activeMethods[len(c.activeMethods)-1]
		c.activeMethods = c.activeMethods[:len(c.activeMethods)-1]
		c.swallowMethodCompiler(m, false)
	}
	c.setupInitMethod()
	if c.mainMethodName == "respond" && c.module.truth("setup__str__method") {
		c.generatedAttribs = append(c.generatedAttribs, "def __str__(self): return self.respond()")
	}
	c.addAttribute("_mainCheetahMethod_for_" + c.className + " = " + pyuni.ReprString(c.mainMethodName))
}

func (c *classCompiler) setupInitMethod() {
	init := c.spawnMethodCompiler("__init__", false, "")
	init.signature = "def __init__(self, *args, **KWs)"
	init.addChunk("super(" + c.className + ", self).__init__(*args, **KWs)")
	init.addChunk(initMethodInitCheetah)
	for _, chunk := range c.initMethChunks {
		init.addChunk(chunk)
	}
	c.swallowMethodCompiler(init, true)
}

func (c *classCompiler) addSourceFileMonitoring(fileName string) {
	c.initMethChunks = append(c.initMethChunks, "self._filePath = "+pyuni.ReprString(fileName),
		"self._fileMtime = "+must(py.Str(py.Float(c.module.fileMtime))))
	m := c.active("addChunk")
	m.addChunk("if exists(self._filePath) and getmtime(self._filePath) > self._fileMtime:")
	m.indent()
	m.addChunk("self._compile(file=self._filePath, moduleName=" + c.className + ")")
	m.addChunk("write(getattr(self, self._mainCheetahMethod_for_" + c.className + ")(trans=trans))")
	m.addStop()
	m.dedent()
}

func (c *classCompiler) setMainMethodName(name string) {
	if name == c.mainMethodName {
		return
	}
	main, ok := c.methodsIndex[c.mainMethodName]
	if !ok {
		raise(keyErr(c.mainMethodName))
	}
	main.name = name
	c.methodsIndex[name] = main
	old := "write(self." + c.mainMethodName + "(trans=trans))"
	for i, chunk := range main.bodyChunks {
		if chunk == old {
			main.bodyChunks[i] = "write(self." + name + "(trans=trans))"
		}
	}
	delete(c.methodsIndex, c.mainMethodName)
	c.mainMethodName = name
}

func (c *classCompiler) setMainMethodArgs(args []defArg) {
	main, ok := c.methodsIndex[c.mainMethodName]
	if !ok {
		raise(keyErr(c.mainMethodName))
	}
	for _, a := range args {
		main.addMethArg(a.name, a.def)
	}
}

func (c *classCompiler) startMethodDef(name string, args []defArg, comment string) {
	m := c.spawnMethodCompiler(name, true, comment)
	c.activeMethods = append(c.activeMethods, m)
	for _, a := range args {
		m.addMethArg(a.name, a.def)
	}
}

func (c *classCompiler) addAttribute(expr string) {
	if strings.Contains(expr, "VFN(") || strings.Contains(expr, "VFFSL(") || strings.Contains(expr, "VFSL(") {
		raise(compilerError("Invalid #attr directive. It should only contain simple Python literals."))
	}
	c.generatedAttribs = append(c.generatedAttribs, expr)
}

func (c *classCompiler) addSuper(args []defArg) {
	m := c.active("addFilteredChunk")
	m.addFilteredChunk("super("+c.className+", self)."+m.name+"("+argString(args, ",")+")", nil, "", 0, 0)
}

func (c *classCompiler) addErrorCatcherCall(code, rawCode string, row, col int) string {
	if name, ok := c.errorCatcherMethods[rawCode]; ok {
		if !c.module.truth("outputRowColComments") {
			c.methodsIndex[name].addMethDocString("plus at line " + lineColText(row, col))
		}
		return name
	}
	c.errorCatcherCount++
	name := "__errorCatcher" + strconv.Itoa(c.errorCatcherCount)
	c.errorCatcherMethods[rawCode] = name
	m := c.spawnMethodCompiler(name, false, "")
	m.signature = "def " + name + "(self, localsDict={})"
	m.addChunk("try:")
	m.indent()
	m.addChunk("return eval('''" + code + "''', globals(), localsDict)")
	m.dedent()
	m.addChunk("except self._CHEETAH__errorCatcher.exceptions() as e:")
	m.indent()
	m.addChunk("return self._CHEETAH__errorCatcher.warn(exc_val=e, code= " + pyuni.ReprString(code) + " , rawCode= " +
		pyuni.ReprString(rawCode) + " , lineCol=(" + strconv.Itoa(row) + ", " + strconv.Itoa(col) + "))")
	c.swallowMethodCompiler(m, false)
	return name
}

func (c *classCompiler) closeDef() {
	c.active("commitStrConst").commitStrConst()
	m := c.activeMethods[len(c.activeMethods)-1]
	c.activeMethods = c.activeMethods[:len(c.activeMethods)-1]
	c.swallowMethodCompiler(m, false)
}

func (c *classCompiler) closeBlock() {
	c.active("commitStrConst").commitStrConst()
	m := c.activeMethods[len(c.activeMethods)-1]
	c.activeMethods = c.activeMethods[:len(c.activeMethods)-1]
	if c.module.truth("includeBlockMarkers") {
		marker := c.module.setting("blockMarkerEnd")
		m0 := must(py.Str(must(py.GetItem(marker, py.Int(0)))))
		m1 := must(py.Str(must(py.GetItem(marker, py.Int(1)))))
		m.addStrConst(m0 + m.name + m1)
	}
	c.swallowMethodCompiler(m, false)
	c.active("addChunk").addChunk("self." + m.name + "(trans=trans)")
}

func (c *classCompiler) classDef() string {
	if c.classDefText != "" {
		return c.classDefText
	}
	ind := must(py.Str(c.module.setting("indentationStep")))
	chunks := []string{"class " + c.className + "(" + c.baseClass + "):", c.classDocstring(ind)}
	methods := []string{ind + strings.Repeat("#", 50), ind + "## CHEETAH GENERATED METHODS", "\n", c.methodDefs()}
	attribs := []string{ind + strings.Repeat("#", 50), ind + "## CHEETAH GENERATED ATTRIBUTES", "\n", c.attributes(ind)}
	if c.module.truth("outputMethodsBeforeAttributes") {
		chunks = append(append(chunks, methods...), attribs...)
	} else {
		chunks = append(append(chunks, attribs...), methods...)
	}
	c.classDefText = strings.Join(chunks, "\n")
	return c.classDefText
}

func (c *classCompiler) classDocstring(ind string) string {
	if len(c.classDocStringLines) == 0 {
		return ""
	}
	return ind + "\"\"\"\n" + ind + strings.Join(c.classDocStringLines, "\n"+ind) + "\n" + ind + "\"\"\"\n"
}

func (c *classCompiler) methodDefs() string {
	defs := make([]string, len(c.finishedMethods))
	for i, m := range c.finishedMethods {
		defs[i] = m.methodDef()
	}
	return strings.Join(defs, "\n\n")
}

func (c *classCompiler) attributes(ind string) string {
	attribs := make([]string, len(c.generatedAttribs))
	for i, a := range c.generatedAttribs {
		attribs[i] = ind + a
	}
	return strings.Join(attribs, "\n\n")
}

// ---------------------------------------------------------------- module compiler

// moduleCompiler is ModuleCompiler: it owns the settings and the parser and
// assembles the generated module. Attribute lookups the original forwards to
// the active class compiler (and from there to its active method compiler)
// are the forwarding methods below.
type moduleCompiler struct {
	settingsManager
	parser              *parser
	compiled            bool
	moduleName          string
	mainClassName       string
	titleCaseClassNames bool
	mainMethodNameArg   string
	baseclassName       string
	filePath            string
	fileMtime           float64

	activeClasses    []*classCompiler
	finishedClasses  []*classCompiler
	moduleDef        string
	moduleShBang     string
	moduleEncoding   string
	headerLines      []string
	docStringLines   []string
	specialVars      map[string]string
	importStatements []string
	importedVarNames []string
	moduleConstants  []string
	nextID           int
	timestamps       func() (genTime float64, stamp string)
}

func (mc *moduleCompiler) intSetting(name string) int {
	v := mc.setting(name)
	i, ok := py.AsInt(v)
	if !ok || !i.IsInt64() {
		raise(pyErr("TypeError", "can't multiply sequence by non-int of type '"+py.TypeName(v)+"'"))
	}
	return int(i.Int64())
}

func (mc *moduleCompiler) setupCompilerState() {
	mc.moduleShBang = "#!/usr/bin/env python"
	mc.moduleEncoding = "ascii"
	mc.specialVars = map[string]string{}
	mc.importStatements = []string{
		"import sys",
		"import os",
		"import os.path",
		"try:",
		"    import builtins as builtin",
		"except ImportError:",
		"    import __builtin__ as builtin",
		"from os.path import getmtime, exists",
		"import time",
		"import types",
		"from Cheetah.Version import MinCompatibleVersion as RequiredCheetahVersion",
		"from Cheetah.Version import MinCompatibleVersionTuple as RequiredCheetahVersionTuple",
		"from Cheetah.Template import Template",
		"from Cheetah.DummyTransaction import *",
		"from Cheetah.NameMapper import NotFound, valueForName, valueFromSearchList, valueFromFrameOrSearchList",
		"from Cheetah.CacheRegion import CacheRegion",
		"import Cheetah.Filters as Filters",
		"import Cheetah.ErrorCatchers as ErrorCatchers",
		"from Cheetah.compat import unicode",
	}
	mc.importedVarNames = []string{"sys", "os", "os.path", "time", "types", "Template", "DummyTransaction",
		"NotFound", "Filters", "ErrorCatchers", "CacheRegion"}
	mc.moduleConstants = []string{"VFFSL=valueFromFrameOrSearchList", "VFSL=valueFromSearchList",
		"VFN=valueForName", "currentTime=time.time"}
}

// nextCacheID names a cache, call, capture or filter region. The original
// draws the digits at random; any distinct names of the same form do.
func (mc *moduleCompiler) nextCacheID() string {
	mc.nextID++
	return fmt.Sprintf("_%03d%05d", 100+mc.nextID/89999%899, 10000+mc.nextID%89999)
}

func (mc *moduleCompiler) activeClass(attr string) *classCompiler {
	if len(mc.activeClasses) == 0 {
		raise(pyErr("AttributeError", attr))
	}
	return mc.activeClasses[len(mc.activeClasses)-1]
}

// method is the active method compiler of the active class compiler.
func (mc *moduleCompiler) method(attr string) *methodCompiler {
	return mc.activeClass(attr).active(attr)
}

func (mc *moduleCompiler) compile() {
	cc := newClassCompiler(mc, mc.mainClassName, must(py.Str(mc.setting("mainMethodName"))), mc.filePath)
	if mc.baseclassName != "" {
		cc.baseClass = mc.baseclassName
	}
	mc.activeClasses = append(mc.activeClasses, cc)
	mc.parser.parse(0, true)
	cc = mc.activeClasses[len(mc.activeClasses)-1]
	mc.activeClasses = mc.activeClasses[:len(mc.activeClasses)-1]
	cc.cleanupState()
	mc.finishedClasses = append(mc.finishedClasses, cc)
	mc.compiled = true
}

// The GenUtils methods the parser calls on the module compiler.

func (mc *moduleCompiler) genCheetahVar(chunks []nameChunk, plain bool) string {
	if len(chunks) == 0 {
		raise(pyErr("IndexError", "list index out of range"))
	}
	if must(py.Contains(mc.setting("gettextTokens"), py.String(chunks[0].name))) {
		mc.addGetTextVar(chunks)
	}
	if mc.truth("useNameMapper") && !plain {
		return mc.genNameMapperVar(chunks)
	}
	return genPlainVar(chunks)
}

func (mc *moduleCompiler) addGetTextVar(chunks []nameChunk) {
	m := mc.method("addChunk")
	m.addChunk("if False:")
	m.indent()
	m.addChunk(genPlainVar(chunks))
	m.dedent()
}

func genPlainVar(chunks []nameChunk) string {
	code := chunks[0].name + chunks[0].rest
	for _, c := range chunks[1:] {
		code += "." + c.name + c.rest
	}
	return code
}

func (mc *moduleCompiler) genNameMapperVar(chunks []nameChunk) string {
	defaultUseAC := mc.setting("useAutocalling")
	useSearchList := mc.truth("useSearchList")
	// repr(defaultUseAC and useAC)
	useACRepr := func(useAC bool) string {
		if !must(py.Truth(defaultUseAC)) {
			return must(py.Repr(defaultUseAC))
		}
		return pyBoolRepr(useAC)
	}
	first := chunks[0]
	var code string
	switch {
	case !useSearchList:
		if dot := strings.IndexByte(first.name, '.'); dot != -1 {
			code = "VFN(" + first.name[:dot] + `,"` + first.name[dot+1:] + `",` + useACRepr(first.autoCall) + ")" + first.rest
		} else {
			code = first.name + first.rest
		}
	case mc.truth("useStackFrames"):
		code = `VFFSL(SL,"` + first.name + `",` + useACRepr(first.autoCall) + ")" + first.rest
	default:
		code = `VFSL([locals()]+SL+[globals(), builtin],"` + first.name + `",` + useACRepr(first.autoCall) + ")" +
			first.rest
	}
	for _, c := range chunks[1:] {
		code = "VFN(" + code + `,"` + c.name + `",` + useACRepr(c.autoCall) + ")" + c.rest
	}
	return code
}

func (mc *moduleCompiler) genCacheInfoFromArgList(args []defArg) py.Value {
	info := py.EmptyDict()
	check(py.SetItem(info, py.String("type"), py.Int(refreshCache)))
	for _, a := range args {
		if a.def == nil {
			raise(pyErr("TypeError", "'NoneType' object is not subscriptable"))
		}
		key, val := a.name, *a.def
		rs := []rune(val)
		if len(rs) == 0 {
			raise(pyErr("IndexError", "string index out of range"))
		}
		if rs[0] == '"' || rs[0] == '\'' {
			val = pySlice(rs, 1, -1)
		}
		v := py.String(val)
		if key == "timer" {
			key = "interval"
			v = py.Float(genTimeInterval(val))
		}
		check(py.SetItem(info, py.String(key), v))
	}
	return info
}

// The methods the parser reaches through the module compiler's attribute
// forwarding.

func (mc *moduleCompiler) addStrConst(s string) { mc.method("addStrConst").addStrConst(s) }
func (mc *moduleCompiler) addRawText(s string)  { mc.method("addRawText").addStrConst(s) }
func (mc *moduleCompiler) commitStrConst()      { mc.method("commitStrConst").commitStrConst() }
func (mc *moduleCompiler) dedent()              { mc.method("dedent").dedent() }
func (mc *moduleCompiler) handleWSBeforeDirective() {
	mc.method("handleWSBeforeDirective").handleWSBeforeDirective()
}
func (mc *moduleCompiler) addPlaceholder(ph *placeholder) {
	mc.method("addPlaceholder").addPlaceholder(ph)
}
func (mc *moduleCompiler) addPSP(s string) { mc.method("addPSP").addPSP(s) }
func (mc *moduleCompiler) addSet(expr string, c setComponents, style int) {
	mc.method("addSet").addSet(expr, c, style)
}
func (mc *moduleCompiler) addInclude(expr, from string, isRaw bool) {
	mc.method("addInclude").addInclude(expr, from, isRaw)
}
func (mc *moduleCompiler) addIf(expr string, row, col int) {
	mc.method("addIf").addIndentingDirective(expr, row, col)
}
func (mc *moduleCompiler) addTernaryExpr(cond, yes, no string, row, col int) {
	mc.method("addTernaryExpr").addTernaryExpr(cond, yes, no, row, col)
}
func (mc *moduleCompiler) addClosure(name string, args []defArg, comment string) {
	mc.method("addClosure").addClosure(name, args, comment)
}
func (mc *moduleCompiler) startCacheRegion(info py.Value, row, col int, _ string) {
	mc.method("startCacheRegion").startCacheRegion(info, row, col)
}
func (mc *moduleCompiler) endCacheRegion() { mc.method("endCacheRegion").endCacheRegion() }
func (mc *moduleCompiler) startCallRegion(fn, args string, row, col int) {
	mc.method("startCallRegion").startCallRegion(fn, args, row, col)
}
func (mc *moduleCompiler) endCallRegion()         { mc.method("endCallRegion").endCallRegion() }
func (mc *moduleCompiler) setCallArg(name string) { mc.method("setCallArg").setCallArg(name) }
func (mc *moduleCompiler) startCaptureRegion(assignTo string, row, col int) {
	mc.method("startCaptureRegion").startCaptureRegion(assignTo, row, col)
}
func (mc *moduleCompiler) endCaptureRegion() { mc.method("endCaptureRegion").endCaptureRegion() }
func (mc *moduleCompiler) setErrorCatcher(name string) {
	mc.method("setErrorCatcher").setErrorCatcher(name)
}
func (mc *moduleCompiler) turnErrorCatcherOff() {
	mc.method("turnErrorCatcherOff").errorCatcherOn = false
}
func (mc *moduleCompiler) setFilter(f string, isKlass bool) {
	mc.method("setFilter").setFilter(f, isKlass)
}
func (mc *moduleCompiler) closeFilterBlock()      { mc.method("closeFilterBlock").closeFilterBlock() }
func (mc *moduleCompiler) setTransform(t string)  { mc.method("setTransform").setTransform(t) }
func (mc *moduleCompiler) closeDef()              { mc.activeClass("closeDef").closeDef() }
func (mc *moduleCompiler) closeBlock()            { mc.activeClass("closeBlock").closeBlock() }
func (mc *moduleCompiler) addDecorator(d string)  { mc.activeClass("addDecorator").addDecorator(d) }
func (mc *moduleCompiler) addSuper(args []defArg) { mc.activeClass("addSuper").addSuper(args) }
func (mc *moduleCompiler) startMethodDef(name string, args []defArg, comment string) {
	mc.activeClass("startMethodDef").startMethodDef(name, args, comment)
}
func (mc *moduleCompiler) setMainMethodName(name string) {
	mc.activeClass("setMainMethodName").setMainMethodName(name)
}
func (mc *moduleCompiler) setMainMethodArgs(args []defArg) {
	mc.activeClass("setMainMethodArgs").setMainMethodArgs(args)
}

func (c *classCompiler) addDecorator(d string) {
	c.decoratorsForNextMethod = append(c.decoratorsForNextMethod, d)
}

// indentingHandler is the compiler method `'add' + name.capitalize()` of a
// simple indenting directive.
func (mc *moduleCompiler) indentingHandler(name string) indentingCallback {
	return func(expr string, dedent bool, row, col int) {
		m := mc.method("add" + capitalize(name))
		switch name {
		case "else", "elif":
			m.addElse(expr, dedent, row, col)
		case "except", "finally":
			m.addReIndentingDirective(expr, dedent, row, col)
		case "repeat":
			m.addRepeat(expr, row, col)
		case "unless":
			m.addUnless(expr)
		default:
			m.addIndentingDirective(expr, row, col)
		}
	}
}

// exprHandler is the compiler method a simple expression directive calls
// with its expression.
func (mc *moduleCompiler) exprHandler(name string) func(string) {
	if name == "import" || name == "from" {
		return mc.addImportStatement
	}
	return func(expr string) {
		m := mc.method("add" + capitalize(name))
		switch name {
		case "echo":
			m.addFilteredChunk(expr, nil, "", 0, 0)
		case "stop":
			m.addStop()
		case "return":
			m.addReturn(expr)
		case "yield":
			m.addYield(expr)
		default:
			m.addChunk(expr)
		}
	}
}

func capitalize(s string) string {
	rs := []rune(s)
	if len(rs) == 0 {
		return s
	}
	return pyuni.Upper(string(rs[:1])) + pyuni.Lower(string(rs[1:]))
}

func (mc *moduleCompiler) addImportedVarNames(names []string, raw string) {
	if len(names) == 0 {
		return
	}
	legacy := must(py.Truth(mc.settingDefault("useLegacyImportMode", py.None())))
	if !legacy {
		m := mc.method("_methodBodyChunks")
		if raw != "" && len(m.bodyChunks) > 0 {
			m.addChunk(raw)
		}
		return
	}
	mc.importedVarNames = append(mc.importedVarNames, names...)
}

func (mc *moduleCompiler) setBaseClass(baseClassName string) {
	if mc.mainMethodNameArg != "" {
		mc.setMainMethodName(mc.mainMethodNameArg)
	} else {
		mc.setMainMethodName(must(py.Str(mc.setting("mainMethodNameForSubclasses"))))
	}
	cc := mc.activeClass("setBaseClass")
	if h := mc.setting("handlerForExtendsDirective"); must(py.Truth(h)) {
		v := must(py.Call(h, nil, []py.Keyword{{Name: "compiler", Value: py.None()},
			{Name: "baseClassName", Value: py.String(baseClassName)}}))
		cc.baseClass = must(py.Str(v))
		return
	}
	if !mc.truth("autoImportForExtendsDirective") || baseClassName == "object" ||
		inStrings(baseClassName, mc.importedVarNames) {
		cc.baseClass = baseClassName
		return
	}
	var bases []string
	for _, klass := range strings.Split(baseClassName, ",") {
		klass = pyuni.Strip(klass)
		chunks := strings.Split(klass, ".")
		if len(chunks) == 1 {
			if inStrings(klass, mc.importedVarNames) {
				bases = append(bases, klass)
				continue
			}
			modName := klass
			if mc.titleCaseClassNames {
				klass = titleCaseClassName(klass)
			}
			bases = append(bases, klass)
			mc.addImportStatement("from " + modName + " import " + klass)
			mc.addImportedVarNames([]string{klass}, "")
			continue
		}
		need := true
		modName := chunks[0]
		for _, chunk := range chunks[1 : len(chunks)-1] {
			if inStrings(modName, mc.importedVarNames) {
				need = false
				bases = append(bases, strings.ReplaceAll(klass, modName+".", ""))
				break
			}
			modName += "." + chunk
		}
		if need {
			modName = strings.Join(chunks[:len(chunks)-1], ".")
			final := chunks[len(chunks)-1]
			if final != chunks[len(chunks)-2] {
				modName = strings.Join(chunks, ".")
			}
			if mc.titleCaseClassNames {
				final = titleCaseClassName(final)
			}
			bases = append(bases, final)
			mc.addImportStatement("from " + modName + " import " + final)
			mc.addImportedVarNames([]string{final}, "")
		}
	}
	cc.baseClass = strings.Join(bases, ", ")
}

func (mc *moduleCompiler) setCompilerSetting(key, valueExpr string) {
	mc.setSetting(key, evalExpr(valueExpr))
	mc.parser.configureParser()
}

func (mc *moduleCompiler) setCompilerSettings(keywords []string, settingsStr string) {
	if inStrings("reset", keywords) {
		mc.initializeSettings()
		mc.parser.configureParser()
		return
	}
	if inStrings("python", keywords) {
		mc.updateSettingsFromPySrcStr(settingsStr)
	} else {
		mc.updateSettingsFromConfigStr(settingsStr)
	}
	mc.parser.configureParser()
}

func (mc *moduleCompiler) setShBang(s string)          { mc.moduleShBang = s }
func (mc *moduleCompiler) setModuleEncoding(s string)  { mc.moduleEncoding = s }
func (mc *moduleCompiler) addModuleHeader(line string) { mc.headerLines = append(mc.headerLines, line) }
func (mc *moduleCompiler) addModuleDocString(line string) {
	mc.docStringLines = append(mc.docStringLines, line)
}
func (mc *moduleCompiler) addModuleGlobal(line string) {
	mc.moduleConstants = append(mc.moduleConstants, line)
}

func (mc *moduleCompiler) addImportStatement(stmt string) {
	legacy := must(py.Truth(mc.settingDefault("useLegacyImportMode", py.None())))
	if len(mc.method("_methodBodyChunks").bodyChunks) == 0 || legacy {
		mc.importStatements = append(mc.importStatements, stmt)
	}
	rs := []rune(stmt)
	from := runeFind(rs, []rune("import"), 0) + pyuni.Len("import")
	var names []string
	for _, piece := range strings.Split(pySlice(rs, from, len(rs)), ",") {
		fields := pyuni.Fields(piece)
		if len(fields) == 0 {
			raise(pyErr("IndexError", "list index out of range"))
		}
		if name := fields[len(fields)-1]; name != "*" {
			names = append(names, name)
		}
	}
	mc.addImportedVarNames(names, stmt)
}

func (mc *moduleCompiler) addAttribute(name, expr string) {
	mc.activeClass("addAttribute").addAttribute(name + " =" + expr)
}

func (mc *moduleCompiler) addComment(comm string) {
	if barCommentRE.Match([]rune(comm), 0) != nil {
		return
	}
	if m := specialVarRE.Match([]rune(comm), 0); m != nil {
		name, _ := m.Group(1)
		mc.specialVars["__"+name+"__"] = pyuni.Strip(string([]rune(comm)[m.End(0):]))
		return
	}
	addLine := func(line string) { mc.method("addMethComment").addMethComment(line) }
	for _, p := range []struct {
		prefix string
		add    func(string)
	}{
		{"doc:", func(l string) { mc.method("addMethDocString").addMethDocString(l) }},
		{"doc-method:", func(l string) { mc.method("addMethDocString").addMethDocString(l) }},
		{"doc-module:", mc.addModuleDocString},
		{"doc-class:", func(l string) {
			cc := mc.activeClass("addClassDocString")
			cc.classDocStringLines = append(cc.classDocStringLines, strings.ReplaceAll(l, "%", "%%"))
		}},
		{"header:", mc.addModuleHeader},
	} {
		if strings.HasPrefix(comm, p.prefix) {
			addLine = p.add
			comm = pyuni.Strip(comm[len(p.prefix):])
			break
		}
	}
	for _, line := range pyuni.SplitLines(comm, false) {
		addLine(line)
	}
}

// getModuleCode returns the generated module's source.
func (mc *moduleCompiler) getModuleCode() string {
	if !mc.compiled {
		mc.compile()
	}
	if mc.moduleDef != "" {
		return mc.moduleDef
	}
	return mc.wrapModuleDef()
}

func (mc *moduleCompiler) wrapModuleDef() string {
	mc.specialVars["__CHEETAH_docstring__"] = pyuni.Strip(must(py.Str(mc.setting("defDocStrMsg"))))
	mc.addModuleGlobal("__CHEETAH_version__ = " + pyuni.ReprString(cheetahVersion))
	mc.addModuleGlobal("__CHEETAH_versionTuple__ = " + repr(cheetahVersionTuple()))
	if mc.truth("addTimestampsToCompilerOutput") {
		genTime, stamp := mc.timestamps()
		mc.addModuleGlobal("__CHEETAH_genTime__ = " + must(py.Repr(py.Float(genTime))))
		mc.addModuleGlobal("__CHEETAH_genTimestamp__ = " + pyuni.ReprString(stamp))
	}
	if mc.filePath != "" {
		mc.addModuleGlobal("__CHEETAH_src__ = " + pyuni.ReprString(mc.filePath))
		mc.addModuleGlobal("__CHEETAH_srcLastModified__ = " + pyuni.ReprString(asctime(mc.fileMtime)))
	} else {
		mc.addModuleGlobal("__CHEETAH_src__ = None")
		mc.addModuleGlobal("__CHEETAH_srcLastModified__ = None")
	}
	classDefs := make([]string, len(mc.finishedClasses))
	for i, c := range mc.finishedClasses {
		classDefs[i] = c.classDef()
	}
	name := mc.mainClassName
	mc.moduleDef = mc.moduleHeader() + "\n" + mc.moduleDocstring() + `

##################################################
## DEPENDENCIES
` + strings.Join(mc.importStatements, "\n") + `

##################################################
## MODULE CONSTANTS
` + strings.Join(mc.moduleConstants, "\n") + "\n" + mc.specialVarsText() + `

if __CHEETAH_versionTuple__ < RequiredCheetahVersionTuple:
    raise AssertionError(
      'This template was compiled with Cheetah version'
      ' %s. Templates compiled before version %s must be recompiled.'%(
         __CHEETAH_version__, RequiredCheetahVersion))

##################################################
## CLASSES

` + strings.Join(classDefs, "\n\n") + `

## END CLASS DEFINITION

if not hasattr(` + name + `, '_initCheetahAttributes'):
    templateAPIClass = getattr(` + name + `,
                               '_CHEETAH_templateClass',
                               Template)
    templateAPIClass._addCheetahPlumbingCodeToClass(` + name + `)

` + `
# CHEETAH was developed by Tavis Rudd and Mike Orr
# with code, advice and input from many other volunteers.
# For more information visit https://cheetahtemplate.org/

##################################################
## if run from command line:
if __name__ == '__main__':
    from Cheetah.TemplateCmdLineIface import CmdLineIface
    CmdLineIface(templateObj=` + name + `()).run()

` + "\n"
	return mc.moduleDef
}

func (mc *moduleCompiler) moduleHeader() string {
	header := mc.moduleShBang + "\n\n"
	if len(mc.headerLines) > 0 {
		off := strings.Repeat(" ", max(mc.intSetting("commentOffset"), 0))
		header += "#" + off + strings.Join(mc.headerLines, "\n#"+off) + "\n"
	}
	return header
}

func (mc *moduleCompiler) moduleDocstring() string {
	if len(mc.docStringLines) == 0 {
		return ""
	}
	return `"""` + strings.Join(mc.docStringLines, "\n") + "\n\"\"\"\n"
}

func (mc *moduleCompiler) specialVarsText() string {
	keys := make([]string, 0, len(mc.specialVars))
	for k := range mc.specialVars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, len(keys))
	for i, k := range keys {
		lines[i] = k + " = " + pyuni.ReprString(mc.specialVars[k])
	}
	return strings.Join(lines, "\n")
}

// Cheetah.Version's Version and MinCompatibleVersion.
const (
	cheetahVersion              = "3.4.1a1"
	cheetahMinCompatibleVersion = "3.0.0a1"
)

// cheetahVersionTuple is Cheetah.Version.VersionTuple.
func cheetahVersionTuple() py.Value {
	return py.Tuple(py.Int(3), py.Int(4), py.Int(1), py.String("alpha"), py.Int(1))
}

// cheetahMinCompatibleVersionTuple is Cheetah.Version.MinCompatibleVersionTuple.
func cheetahMinCompatibleVersionTuple() py.Value {
	return py.Tuple(py.Int(3), py.Int(0), py.Int(0), py.String("alpha"), py.Int(1))
}

// asctime is time.asctime(time.localtime(t)).
func asctime(t float64) string {
	sec := math.Floor(t)
	return time.Unix(int64(sec), int64(float64(t-sec)*1e9)).Local().Format("Mon Jan _2 15:04:05 2006")
}

// compileSource describes one compilation: ModuleCompiler's arguments.
type compileSource struct {
	source         *string // nil: None
	file           string  // "": None
	moduleName     string
	mainClassName  string
	mainMethodName string
	baseclassName  string
	settings       py.Value // a dict, or nil
}

// newModuleCompiler is ModuleCompiler.__init__.
func newModuleCompiler(cs compileSource) *moduleCompiler {
	mc := &moduleCompiler{settingsManager: settingsManager{settings: py.EmptyDict()}}
	mc.initializeSettings()
	if cs.settings != nil && truth(cs.settings) {
		mc.updateSettings(cs.settings, true)
	}
	mc.timestamps = func() (float64, string) {
		now := time.Now()
		t := float64(now.UnixNano()) / 1e9
		return t, asctime(t)
	}
	mc.moduleName = cs.moduleName
	mc.titleCaseClassNames = mc.truth("titleCaseClassNames")
	className := cs.mainClassName
	if className == "" {
		className = cs.moduleName
	}
	if mc.titleCaseClassNames {
		className = titleCaseClassName(className)
	}
	mc.mainClassName = className
	mc.mainMethodNameArg = cs.mainMethodName
	if cs.mainMethodName != "" {
		mc.setSetting("mainMethodName", py.String(cs.mainMethodName))
	}
	mc.baseclassName = cs.baseclassName

	var source string
	switch {
	case cs.file != "":
		enc := ""
		if v := must(py.CallMethod(mc.settings, "get", py.String("encoding"))); truth(v) {
			enc = str(v)
		}
		source = readTemplateFile(cs.file, enc)
		mc.filePath = cs.file
		mc.fileMtime = fileMtime(cs.file)
	case cs.source != nil:
		source = *cs.source
	default:
		source = "None"
	}
	if source != "" {
		rs := []rune(source)
		unicodeMatch := unicodeDirectiveRE.Search(rs, 0)
		encodingMatch := encodingDirectiveRE.Search(rs, 0)
		switch {
		case unicodeMatch != nil:
			if encodingMatch != nil {
				raise(compilerError("#encoding and #unicode are mutually exclusive! Use one or the other."))
			}
			source = must(unicodeDirectiveRE.Sub("", rs, 0))
		case encodingMatch != nil:
			enc, _ := encodingMatch.Group(1)
			source = reencodeSource(source, enc)
		}
	}
	if strings.Contains(source, "#indent") {
		source = indentize(source)
	}
	mc.parser = newParser([]rune(source), mc.filePath, mc)
	mc.setupCompilerState()
	return mc
}

// reencodeSource is eval(repr(source).encode("ascii", "backslashreplace")
// .decode(encoding)), what the compiler does to a source with an #encoding
// directive.
func reencodeSource(source, encoding string) string {
	var b strings.Builder
	for _, r := range pyuni.ReprString(source) {
		switch {
		case r < 0x80:
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	text, _, err := py.Decode([]byte(b.String()), encoding, true)
	check(err)
	v := evalExpr(text)
	s, ok := py.AsString(v)
	if !ok {
		s = str(v)
	}
	return s
}

// generatedCode is Template.compile(..., returnAClass=False) before the
// encoding to bytes: the module code with the coding line the original
// inserts for a non-ASCII module encoding, and that encoding.
func (mc *moduleCompiler) generatedCode() (code, encoding string) {
	code = mc.getModuleCode()
	encoding = mc.moduleEncoding
	if encoding != "ascii" {
		lines := strings.Split(code, "\n")
		lines = append(lines[:1], append([]string{"# -*- coding: " + encoding + " -*-"}, lines[1:]...)...)
		code = strings.Join(lines, "\n")
	}
	return code, encoding
}
