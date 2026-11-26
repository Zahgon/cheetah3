// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Tests) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

// nameMapperModule is the module of the NameMapper cases.
const nameMapperModule = `
class Obj:
    a = 'attr-a'
    def meth(self):
        return 'called meth'
    def twice(self, x):
        return x * 2
    @property
    def prop(self):
        return 'property value'

class Cls:
    pass

def func():
    return 'called func'

class KeyAndAttr(dict):
    items_attr = 'attribute'

first = {'a': 'from first', 'd': {'k': 'dict value'}}
second = Obj()
third = {'b': 'from third', 'func': func, 'Cls': Cls, 'obj': Obj()}
both = {'both': KeyAndAttr(items='key wins')}
`

// filterModule is the module of the filter cases.
const filterModule = `
from Cheetah.Filters import Filter

class Shout(Filter):
    def filter(self, val, **kw):
        return str(val).upper() + '!'

data = {'s': '<a href="x">&</a>', 'n': None, 'long': 'abcdefgh', 'Shout': Shout}
`

// catcherModule is the module of the error catcher cases.
const catcherModule = `
from Cheetah.ErrorCatchers import ErrorCatcher

class Brackets(ErrorCatcher):
    def warn(self, exc_val, code, rawCode, lineCol):
        return '[' + rawCode + ' at ' + str(lineCol) + ']'

data = {'here': 'present', 'Brackets': Brackets}
`

// baseTemplate is the template module the inheritance cases extend.
const baseTemplate = `#def title
Base title#slurp
#end def
#def greet(name)
Hello, $name#slurp
#end def
<$title()>
#block content
base content
#end block content
$greet("you")
`

// includeModule is the module of the #include and #set cases.
const includeModule = `
data = {'snippet': 'included $value', 'value': 42}
`

// behaviourCases are the cases of TestBehaviour, each with the output or the error
// the original Cheetah gives for it on CPython 3.12.15 (with its C NameMapper).
var behaviourCases = []behaviourCase{
	{
		name:       "namemapper_order",
		modules:    [][2]string{{"nm_order", nameMapperModule}},
		searchList: []string{"nm_order.first", "nm_order.second", "nm_order.third"},
		src:        "$a $b $meth",
		out:        "from first from third called meth",
	},
	{
		name:       "namemapper_dotted",
		modules:    [][2]string{{"nm_dotted", nameMapperModule}},
		searchList: []string{"nm_dotted.first", "nm_dotted.third"},
		src:        "$d.k $obj.a $obj.prop $obj.twice(21)",
		out:        "dict value attr-a property value 42",
	},
	{
		name:       "namemapper_autocall",
		modules:    [][2]string{{"nm_call", nameMapperModule}},
		searchList: []string{"nm_call.third"},
		src:        "$func $func() $obj.meth $obj.meth()",
		out:        "called func called func called meth called meth",
	},
	{
		name:       "namemapper_class_not_called",
		modules:    [][2]string{{"nm_cls", nameMapperModule}},
		searchList: []string{"nm_cls.third"},
		src:        "$Cls.__name__ ${Cls is not None}",
		out:        "Cls True",
	},
	{
		name:       "namemapper_key_before_attribute",
		modules:    [][2]string{{"nm_key", nameMapperModule}},
		searchList: []string{"nm_key.both"},
		src:        "$both.items",
		out:        "key wins",
	},
	{
		name:       "namemapper_no_autocall_setting",
		modules:    [][2]string{{"nm_noauto", nameMapperModule}},
		searchList: []string{"nm_noauto.third"},
		src: `#compiler-settings
useAutocalling = False
#end compiler-settings
${func is not None} $func()`,
		out: "True called func",
	},
	{
		name:       "namemapper_notfound",
		modules:    [][2]string{{"nm_nf", nameMapperModule}},
		searchList: []string{"nm_nf.first"},
		src:        "before $missing after",
		err:        "NotFound",
		msg:        "cannot find 'missing'",
	},
	{
		name:       "namemapper_notfound_dotted",
		modules:    [][2]string{{"nm_nfd", nameMapperModule}},
		searchList: []string{"nm_nfd.first"},
		src:        "$d.nothere",
		err:        "NotFound",
		msg:        "cannot find 'nothere' while searching for 'd.nothere'",
	},
	{
		name:       "namemapper_locals_first",
		modules:    [][2]string{{"nm_loc", nameMapperModule}},
		searchList: []string{"nm_loc.first"},
		src: `#set a = "local"
$a`,
		out: "local",
	},
	{
		name:       "filter_websafe",
		modules:    [][2]string{{"flt_ws", filterModule}},
		searchList: []string{"flt_ws.data"},
		src: `#filter WebSafe
$s
#end filter
$s
`,
		out: `&lt;a href="x"&gt;&amp;&lt;/a&gt;
<a href="x">&</a>
`,
	},
	{
		name:       "filter_websafe_also",
		modules:    [][2]string{{"flt_also", filterModule}},
		searchList: []string{"flt_also.data"},
		src: `#filter WebSafe
${long, also="b"}|${s, also="x"}
#end filter
`,
		out: `a&#98;cdefgh|&lt;a href="&#120;"&gt;&amp;&lt;/a&gt;
`,
	},
	{
		name:       "filter_maxlen",
		modules:    [][2]string{{"flt_max", filterModule}},
		searchList: []string{"flt_max.data"},
		src: `#filter MaxLen
${long, maxlen=3}|$long
#end filter
`,
		out: `abc|abcdefgh
`,
	},
	{
		name:       "filter_none_value",
		modules:    [][2]string{{"flt_none", filterModule}},
		searchList: []string{"flt_none.data"},
		src: `[$n]
#filter None
[$n] [$s]
#end filter
`,
		out: `[]
[] [<a href="x">&</a>]
`,
	},
	{
		name:       "filter_custom_class",
		modules:    [][2]string{{"flt_custom", filterModule}},
		searchList: []string{"flt_custom.data"},
		src: `#filter $Shout
$long and $n
#end filter
`,
		out: `ABCDEFGH! and 
`,
	},
	{
		name:       "filter_name_only_from_filterslib",
		modules:    [][2]string{{"flt_imp", filterModule}},
		searchList: []string{"flt_imp.data"},
		src: `#from flt_imp import Shout
#filter Shout
$long
#end filter
`,
		err: "AttributeError",
		msg: "module 'Cheetah.Filters' has no attribute 'Shout'",
	},
	{
		name:       "catcher_echo",
		modules:    [][2]string{{"ec_echo", catcherModule}},
		searchList: []string{"ec_echo.data"},
		src: `#errorCatcher Echo
$here $nothere ${also.missing}`,
		out: "present $nothere ${also.missing}",
	},
	{
		name:       "catcher_bigecho",
		modules:    [][2]string{{"ec_big", catcherModule}},
		searchList: []string{"ec_big.data"},
		src: `#errorCatcher BigEcho
$nothere`,
		out: "===============&lt;$nothere could not be found&gt;===============",
	},
	{
		name:       "catcher_listerrors",
		modules:    [][2]string{{"ec_list", catcherModule}},
		searchList: []string{"ec_list.data"},
		src: `#errorCatcher ListErrors
$nothere|$here
#set errs = $self.errorCatcher().listErrors()
$len($errs) $errs[0]["code"] $errs[0]["rawCode"] $errs[0]["lineCol"]`,
		out: `$nothere|present
1 VFFSL(SL,"nothere",True) $nothere (2, 1)`,
	},
	{
		name:         "catcher_custom",
		modules:      [][2]string{{"ec_custom", catcherModule}},
		searchList:   []string{"ec_custom.data"},
		errorCatcher: "ec_custom.Brackets",
		src: `#errorCatcher type
$here $nothere
$here.upper() ${here.nope}`,
		out: `present [$nothere at (2, 7)]
PRESENT [${here.nope} at (3, 15)]`,
	},
	{
		name:       "catcher_none_raises",
		modules:    [][2]string{{"ec_off", catcherModule}},
		searchList: []string{"ec_off.data"},
		src:        "$here $nothere",
		err:        "NotFound",
		msg:        "cannot find 'nothere'",
	},
	{
		name:      "extends_override_block",
		templates: [][2]string{{"inh_base1", baseTemplate}},
		src: `#extends inh_base1
#block content
child content
#end block content
`,
		out: `<Base title>
child content
Hello, you
`,
	},
	{
		name:      "extends_override_def",
		templates: [][2]string{{"inh_base2", baseTemplate}},
		src: `#extends inh_base2
#def title
Child title#slurp
#end def
`,
		out: `<Child title>
base content
Hello, you
`,
	},
	{
		name:      "extends_super",
		templates: [][2]string{{"inh_base3", baseTemplate}},
		src: `#extends inh_base3
#def greet(name)
#super(name)
 and goodbye#slurp
#end def
`,
		out: `<Base title>
base content
Hello, you and goodbye
`,
	},
	{
		name:      "extends_implements",
		templates: [][2]string{{"inh_base4", baseTemplate}},
		src: `#extends inh_base4
#implements content
the child implements content: $title()
`,
		out: `<Base title>
the child implements content: Base title
Hello, you
`,
	},
	{
		name: "extends_python_class",
		modules: [][2]string{{"inh_py", `
from Cheetah.Template import Template

class Base(Template):
    def where(self):
        return 'method of the Python base class'
`}},
		src: `#from inh_py import Base
#extends Base
#implements respond
$where()`,
		out: "method of the Python base class",
	},
	{
		name: "extends_missing",
		src: `#extends inh_nosuch
x`,
		err: "ModuleNotFoundError",
		msg: "No module named 'inh_nosuch'",
	},
	{
		name:       "include_source",
		modules:    [][2]string{{"inc_src", includeModule}},
		searchList: []string{"inc_src.data"},
		src: `a #include source=$snippet
 b`,
		out: `a included 42
 b`,
	},
	{
		name:       "include_raw",
		modules:    [][2]string{{"inc_raw", includeModule}},
		searchList: []string{"inc_raw.data"},
		src: `a #include raw source=$snippet
 b`,
		out: `a included $value
 b`,
	},
	{
		name:       "set_local_and_global",
		modules:    [][2]string{{"set_lg", includeModule}},
		searchList: []string{"set_lg.data"},
		src: `#def f
#set loc = "l"
#set global g = "g"
$loc#slurp
#end def
$f() $g`,
		out: "l g",
	},
	{
		name:       "set_local_not_seen",
		modules:    [][2]string{{"set_hide", includeModule}},
		searchList: []string{"set_hide.data"},
		src: `#def f
#set hidden = 1
#end def
$f()$hidden`,
		err: "NotFound",
		msg: "cannot find 'hidden'",
	},
	{
		name:       "set_global_before_searchlist",
		modules:    [][2]string{{"set_gs", includeModule}},
		searchList: []string{"set_gs.data"},
		src: `#set global value = "global"
$value`,
		out: "global",
	},
	{
		name: "parse_error_unclosed_if",
		src: `line one
#if $x
body
`,
		err: "ParseError",
		msg: `

Some #directives are missing their corresponding #end ___ tag: if
Line 3, column 5

Line|Cheetah Code
----|-------------------------------------------------------------
2   |#if $x
3   |body
         ^
`,
	},
	{
		name: "parse_error_def_without_name",
		src: `text
#def
more
#end def
`,
		err: "ParseError",
		msg: `

Invalid identifier
Line 2, column 5

Line|Cheetah Code
----|-------------------------------------------------------------
2   |#def
         ^
3   |more
4   |#end def
`,
	},
	{
		name: "parse_error_unclosed_string",
		src: `text
#set x = "abc
more
`,
		err: "ParseError",
		msg: `

Invalid Syntax
Line 2, column 10

Line|Cheetah Code
----|-------------------------------------------------------------
2   |#set x = "abc
              ^
3   |more
`,
	},
	{
		name: "parse_error_unclosed_placeholder",
		src: `one
two ${a
three
`,
		err: "ParseError",
		msg: `

EOF was reached before a matching '}' was found for the '{'
Line 2, column 6

Line|Cheetah Code
----|-------------------------------------------------------------
2   |two ${a
          ^
3   |three
`,
	},
	{
		name: "parse_error_end_mismatch",
		src: `#for $i in range(2)
$i
#end if
`,
		err: "ParseError",
		msg: `

#end if found, expected #end for
Line 3, column 8

Line|Cheetah Code
----|-------------------------------------------------------------
2   |$i
3   |#end if
            ^
`,
	},
	{
		name: "template_lock",
		modules: [][2]string{{"lock_use", `
from Cheetah.Template import Lock

lock = Lock()
steps = [lock.acquire(), lock.acquire(False), lock.acquire(True, 0.01), lock.locked()]
lock.release()
steps.append(lock.locked())
try:
    lock.release()
except RuntimeError as e:
    steps.append('RuntimeError: %s' % e)
try:
    lock.acquire(False, 1)
except ValueError as e:
    steps.append('ValueError: %s' % e)
with lock:
    steps.append(lock.locked())
steps.append(lock.locked())
result = repr(steps)
`}},
		searchList: []string{"lock_use.__dict__"},
		src:        "$result",
		out:        "[True, False, False, True, False, 'RuntimeError: release unlocked lock', \"ValueError: can't specify a timeout for a non-blocking call\", True, False]",
	},
}
