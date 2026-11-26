# Writes seeded random host cases (see record.py): python3 gen_host.py OUTDIR N [SEED] writes
# OUTDIR/<area>.jsonl with N cases per area.  The areas: classes deriving from the classes of
# hostlib (written in Go), __class__ assignment, imports of modules laid out as files, the frames
# Go functions see, tracebacks, module objects with code run in their namespace, and the standard
# modules os, os.path, time, types, io and importlib.
import json
import os
import random
import sys

R = '/tmp/cheetah/run'


def ind(text, n=1):
    return '\n'.join(('    ' * n + line) if line else line for line in text.split('\n'))


def pick(r, *xs):
    return r.choice(xs)


VALUES = ['1', '2.5', "'s'", "'x y'", 'None', 'True', '[1, 2]', '(3,)', "{'k': 1}", '-7', "'é'", '0', "''"]


# ---------------------------------------------------------------- classes

def gen_classes(r, i):
    lines = ['import hostlib', 'from hostlib import Base, Filter, NotFound', '']
    classes = []
    for c in range(r.randint(1, 4)):
        name = 'C%d' % c
        parents = ['Base'] + classes
        base = r.choice(parents)
        mixin = r.random() < 0.2
        body = []
        if mixin:
            lines.append('class M%d:\n    def body(self):\n        return "mixin%d " + super().body()\n' % (c, c))
            bases = 'M%d, %s' % (c, base)
        else:
            bases = base
        if r.random() < 0.5:
            body.append('kind = %s' % r.choice(VALUES))
        style = r.randint(0, 4)
        if style == 1:
            body.append('def __init__(self, *args, **KWs):\n    super(%s, self).__init__(*args, **KWs)\n    self.n = len(args)' % name)
        elif style == 2:
            body.append('def __init__(self, a=0, *rest, **kw):\n    super().__init__(a, *rest, **kw)\n    self.a = a')
        elif style == 3:
            body.append('def __init__(self, *args):\n    Base.__init__(self, *args, extra=len(args))')
        elif style == 4:
            body.append('def __init__(self):\n    self.args = ("own",)')
        kind = r.randint(0, 5)
        if kind == 0:
            body.append('def body(self):\n    return "%s:" + repr(self.args)' % name)
        elif kind == 1:
            body.append('def body(self):\n    return [str(a) for a in getattr(self, "args", ())]')
        elif kind == 2:
            body.append('def body(self):\n    return super().body() + "+%s"' % name)
        elif kind == 3:
            body.append('def body(self):\n    return self.lookup("kind", "nokind")')
        elif kind == 4:
            body.append('def body(self):\n    raise ValueError("body of %s")' % name)
        if r.random() < 0.3:
            body.append('def render(self):\n    return "<" + super().render() + ">"')
        if r.random() < 0.3:
            body.append('@property\ndef prop(self):\n    return self.render()')
        if r.random() < 0.3:
            body.append('@classmethod\ndef cm(cls, x=1):\n    return cls.__name__ + str(x)')
        if r.random() < 0.2:
            body.append('def __str__(self):\n    return "str:" + self.describe()')
        if not body:
            body.append('pass')
        lines.append('class %s(%s):\n%s\n' % (name, bases, ind('\n'.join(body))))
        classes.append(name)
    ops = []
    for k in range(r.randint(3, 9)):
        cls = r.choice(classes)
        args = ', '.join(r.sample(VALUES, r.randint(0, 2)))
        kw = ', '.join('%s=%s' % (n, r.choice(VALUES)) for n in r.sample('xyz', r.randint(0, 2)))
        call = ', '.join(x for x in (args, kw) if x)
        op = r.randint(0, 13)
        v = 'o%d' % k
        ops.append('try:\n    %s = %s(%s)\nexcept TypeError as e:\n    print("init", type(e).__name__, e)\n    %s = None' % (v, cls, call, v))
        test = {
            0: 'print(%s.render())',
            1: 'print(%s.describe(), getattr(%s, "args", None), getattr(%s, "opts", None))',
            2: 'print(type(%s).__name__, isinstance(%s, Base), [k.__name__ for k in type(%s).__mro__])',
            3: 'Base.plumb(type(%s))\nprint(str(%s), type(%s).__str__ is object.__str__)',
            4: 'print(sorted(vars(%s)), %s.lookup("kind"), %s.lookup("n", -1))',
            5: 'print(%s.make(*%s.args).describe() if hasattr(%s, "args") else "no args")',
            6: 'print(getattr(%s, "prop", "no prop"), hasattr(%s, "cm") and %s.cm(), type(%s).double(3))',
            7: 'print(str(%s) == object.__str__(%s), type(%s).__str__ == object.__str__)',
            8: 'print(%s.render == %s.render, %s.render.__func__ is type(%s).render, type(%s.render).__name__)',
            9: 'try:\n    %s.lookup()\nexcept TypeError as e:\n    print(e)\ntry:\n    %s.lookup(1)\nexcept TypeError as e:\n    print(e)',
            10: 'print(sorted(k for k in Base.__dict__ if not k.startswith("__")), %s is None or sorted(type(%s).__dict__))',
            11: 'print(Base.render.__qualname__, Base.make.__func__.__qualname__, type(Base.__dict__["make"]).__name__, Base.double(%s.lookup("kind", 2)))',
            12: 'other = r_other\n%s.become(other)\nprint(type(%s).__name__, %s.render())',
            13: 'print(%s.lookup("initialized"), Base.__doc__, Base.kind, Base._required)',
        }[op]
        n = test.count('%s')
        stmt = test % ((v,) * n)
        if op == 12:
            stmt = stmt.replace('r_other', r.choice(classes))
        ops.append('try:\n%s\nexcept (ValueError, AttributeError, TypeError) as e:\n    print(type(e).__name__, e)' % ind(stmt))
    if r.random() < 0.4:
        fname = 'F%d' % i
        ops.append('''class %s(Filter):
    def filter(self, val, **kw):
        s = super().filter(val, **kw)
        return s.%s() + repr(sorted(kw.items()))
''' % (fname, pick(r, 'upper', 'lower', 'title', 'strip')))
        ops.append('print(hostlib.apply_filter(%s, None, %s, rawExpr="$x"), hostlib.apply_filter(Filter, 1, %s))' % (
            fname, r.choice(VALUES), r.choice(VALUES)))
        ops.append('print(%s(%s).owner, Filter().owner)' % (fname, r.choice(VALUES)))
        ops.append('class T%d(Base):\n    filter = %s().filter\nprint(T%d().run_filter(%s, a=1))' % (i, fname, i, r.choice(VALUES)))
    if r.random() < 0.15:
        ops.append('%s().render()' % r.choice(classes))
    return {'src': '\n'.join(lines + ops) + '\n'}


# ---------------------------------------------------------------- __class__ assignment

CLASSDEFS = {
    'P1': 'class P1: pass', 'P2': 'class P2: pass', 'P3': 'class P3(P1): pass',
    'S1': 'class S1:\n    __slots__ = ("a",)', 'S2': 'class S2:\n    __slots__ = ("a",)',
    'S3': 'class S3:\n    __slots__ = ("b",)', 'S4': 'class S4:\n    __slots__ = ()',
    'S5': 'class S5:\n    __slots__ = ("a", "__dict__")', 'S6': 'class S6(S1): pass',
    'D1': 'class D1(dict): pass', 'D2': 'class D2(dict): pass', 'L1': 'class L1(list): pass',
    'E1': 'class E1(Exception): pass', 'E2': 'class E2(ValueError): pass', 'E3': 'class E3(KeyError): pass',
    'E4': 'class E4(OSError): pass', 'I1': 'class I1(int): pass',
    'B1': 'class B1(Base):\n    def body(self):\n        return "B1"', 'B2': 'class B2(Base):\n    def body(self):\n        return "B2"',
    'B3': 'class B3(B1):\n    __slots__ = ("z",)', 'M1': 'class M1(types.ModuleType): pass',
}
MAKE = {'D1': 'D1(a=1)', 'D2': 'D2()', 'L1': 'L1([1])', 'E1': 'E1("x")', 'E2': 'E2("v")', 'E3': 'E3("k")',
        'E4': 'E4(2, "no")', 'I1': 'I1(5)', 'M1': 'M1("m")'}


def gen_classassign(r, i):
    lines = ['import types', 'from hostlib import Base'] + list(CLASSDEFS.values())
    names = list(CLASSDEFS)
    for k in range(r.randint(4, 10)):
        src = r.choice(names + ['int', 'module'])
        if src == 'int':
            make = '7'
        elif src == 'module':
            make = 'types.ModuleType("plain")'
        else:
            make = MAKE.get(src, src + '()')
        tgt = r.choice(names + ['int', 'object', 'Base', '3', 'None', 'type', 'types.ModuleType', 'Exception'])
        lines.append('x = %s' % make)
        if r.random() < 0.1:
            lines.append('try:\n    del x.__class__\nexcept TypeError as e:\n    print("del", e)')
        lines.append('try:\n    x.__class__ = %s\n    print("ok", type(x).__name__, type(x) is %s)\nexcept TypeError as e:\n    print("TypeError", e)' % (tgt, tgt))
        if src.startswith('B') and tgt.startswith('B'):
            lines.append('print(x.render())')
        if src in ('D1', 'D2', 'L1', 'E1', 'E2', 'I1'):
            lines.append('print(repr(x), type(x).__name__)')
    return {'src': '\n'.join(lines) + '\n'}


# ---------------------------------------------------------------- imports

def gen_imports(r, i):
    files = {}
    mods = []
    pkgs = []
    for p in range(r.randint(0, 2)):
        pk = 'pk%d_%d' % (i, p)
        init = []
        if r.random() < 0.5:
            init.append('INIT = %r' % pk)
        if r.random() < 0.3:
            init.append('from . import sub0')
        if r.random() < 0.3:
            init.append('__all__ = ["INIT", "sub1"]')
        if r.random() < 0.8:
            files[pk + '/__init__.py'] = '\n'.join(init) + '\n'
        else:
            pkgs.append((pk, True))
            pk = pk
        if (pk, True) not in pkgs:
            pkgs.append((pk, False))
        for s in range(r.randint(1, 3)):
            body = ['NAME = %r' % ('%s.sub%d' % (pk, s)), 'def who():\n    return __name__ + "/" + str(__package__)']
            if s > 0 and r.random() < 0.5:
                body.append('from .sub0 import NAME as FIRST')
            if r.random() < 0.3:
                body.append('from .. import nothing_here')
            if r.random() < 0.2:
                body.append('_hidden = 1\n__all__ = ["NAME"]')
            files['%s/sub%d.py' % (pk, s)] = '\n'.join(body) + '\n'
            mods.append('%s.sub%d' % (pk, s))
    for m in range(r.randint(1, 3)):
        mn = 'mod%d_%d' % (i, m)
        body = ['VALUE = %s' % r.choice(VALUES), 'def f(x):\n    return (x, __name__)', '_private = 2']
        if m > 0 and r.random() < 0.5:
            body.append('import mod%d_0\nOTHER = mod%d_0.VALUE' % (i, i))
        if r.random() < 0.15:
            body.append('raise RuntimeError("import of %s failed")' % mn)
        if r.random() < 0.15:
            body.append('def broken(:\n    pass')
        if r.random() < 0.2 and m > 0:
            body.insert(0, 'from mod%d_%d import VALUE as BACK' % (i, m))
        if r.random() < 0.3:
            body.append('print("running", __name__, __file__)')
        files[mn + '.py'] = '\n'.join(body) + '\n'
        mods.append(mn)
    if r.random() < 0.3:
        files['lib/extra%d.py' % i] = 'EXTRA = "extra"\n'
    if r.random() < 0.2:
        # A module and a namespace directory of the same name: the module wins.
        files['dup%d.py' % i] = 'WHICH = "module"\n'
        files['dup%d/inner.py' % i] = 'WHICH = "inner"\n'
    if r.random() < 0.2:
        files['circa%d.py' % i] = 'import circb%d\nA = 1\n' % i
        files['circb%d.py' % i] = 'from circa%d import A\nB = 2\n' % i
    ops = ['import sys, importlib']
    names = mods + [p for p, _ in pkgs] + ['missing%d' % i, 'mod%d_0.nope' % i]
    for k in range(r.randint(3, 8)):
        target = r.choice(names)
        top = target.split('.')[0]
        form = r.randint(0, 9)
        if form == 0:
            stmt = 'import %s\nprint(%s.__name__)' % (target, target)
        elif form == 1:
            stmt = 'import %s as m\nprint(m.__name__, m.__package__, m.__file__.replace(%r, "R") if m.__file__ else None, m.__spec__.name, m.__spec__.parent)' % (target, R)
        elif form == 2:
            stmt = 'from %s import %s\nprint(%s)' % (top, r.choice(['VALUE', 'NAME', 'INIT', 'sub0', 'sub1', 'f', 'nope']),
                                                    'repr(locals().get("VALUE", locals().get("NAME", locals().get("INIT", "?"))))')
        elif form == 3:
            stmt = 'from %s import *\nprint(sorted(k for k in dir() if not k.startswith("__") and k not in ("sys", "importlib", "m", "e")))' % target
        elif form == 4:
            stmt = 'm = importlib.import_module(%r)\nprint(m.__name__, m is sys.modules[%r])' % (target, target)
        elif form == 5:
            stmt = 'm = __import__(%r)\nprint(m.__name__)' % target
        elif form == 6:
            stmt = 'import %s\nprint(repr(%s).replace(%r, "R"), sorted(k for k in vars(%s) if not k.startswith("__")))' % (target, target, R, target)
        elif form == 7:
            stmt = 'm = importlib.import_module(".sub0", %r)\nprint(m.NAME, m.who())' % top
        elif form == 8:
            stmt = 'import %s\ndel sys.modules[%r]\nimport %s as again\nprint(again is %s)' % (top, top, top, top)
        else:
            stmt = 'sys.path.append(%r)\nimport extra%d\nprint(extra%d.EXTRA)' % (R + '/lib', i, i)
        ops.append('try:\n%s\nexcept ImportError as e:\n    print(type(e).__name__, str(e).replace(%r, "R"), e.name)\nexcept Exception as e:\n    print("error", type(e).__name__, e)' % (ind(stmt), R))
    if 'dup%d.py' % i in files:
        ops.append('import dup%d\nprint(dup%d.WHICH)' % (i, i))
    if 'circa%d.py' % i in files:
        ops.append('try:\n    import circa%d\nexcept ImportError as e:\n    print(e)' % i)
    if r.random() < 0.2:
        ops.append('import %s' % r.choice(names))
    return {'src': '\n'.join(ops) + '\n', 'files': files}


# ---------------------------------------------------------------- frames

def gen_frames(r, i):
    lines = ['from hostlib import find, caller_names, NotFound, Base', 'import hostlib', 'G = "global G"', '',
             'def show(v):\n    return type(v).__name__ if callable(v) else v', '']
    params = r.choice(['a', 'a, b=2', 'a, *rest', 'a, *, k=3', 'a, **kw', 'a, b=1, *rest, k=0, **kw', '*args'])
    body = []
    pnames = [p.strip('*').split('=')[0].strip() for p in params.split(',') if p.strip() and p.strip() != '*']
    local_names = list(pnames)
    for k in range(r.randint(1, 4)):
        n = 'v%d' % k
        body.append('%s = %s' % (n, r.choice(VALUES)))
        local_names.append(n)
    if r.random() < 0.4:
        body.append('def inner():\n    return %s' % r.choice(local_names))
    if r.random() < 0.3:
        body.append('late = 1')
    probes = []
    for k in range(r.randint(2, 6)):
        nm = r.choice(local_names + ['G', 'len', 'nothing', 'late', 'inner', 'x'])
        sl = r.choice(['[]', '[{"x": "from sl"}]', '[{"%s": "sl first"}]' % nm, '[hostlib]', '[Base()]'])
        form = r.randint(0, 8)
        if form == 0:
            probes.append('print(show(find(%s, %r)))' % (sl, nm))
        elif form == 1:
            probes.append('print(caller_names())')
        elif form == 2:
            probes.append('print([show(find(%s, %r)) for x in range(2)])' % (sl, nm))
        elif form == 3:
            probes.append('print([caller_names() for x in range(1) if (w := x) == 0])')
        elif form == 4:
            probes.append('print({x: caller_names() for x in "a"})')
        elif form == 5:
            probes.append('print(list(caller_names()[0] for x in [1]))')
        elif form == 6:
            probes.append('print(sorted(locals()))')
        elif form == 7:
            probes.append('print((lambda q: caller_names())(1))')
        else:
            probes.append('print([[find([], "x"), find([], "y")] for x in range(2) for y in "ab"])')
    probes = ['try:\n%s\nexcept NotFound as e:\n    print("NotFound", e)' % ind(p) for p in probes]
    kind = r.randint(0, 3)
    call_args = {'a': '1', 'a, b=2': '1', 'a, *rest': '1, 2, 3', 'a, *, k=3': '1, k=4', 'a, **kw': '1, z=2',
                 'a, b=1, *rest, k=0, **kw': '1, 2, 3, k=5, q=6', '*args': '9, 8'}[params]
    if kind == 0:
        lines.append('def f(%s):\n%s\n%s\n    return 0\nf(%s)' % (params, ind('\n'.join(body)), ind('\n'.join(probes)), call_args))
    elif kind == 1:
        lines.append('def f(%s):\n%s\n%s\n    yield 1\nprint(list(f(%s)))' % (params, ind('\n'.join(body)), ind('\n'.join(probes)), call_args))
    elif kind == 2:
        lines.append('class K:\n    z = 1\n%s\n%s' % (ind('\n'.join(b for b in body if not b.startswith('def'))), ind('\n'.join(p for p in probes if '[' not in p.split('\n')[1] and '{' not in p.split('\n')[1]))))
    else:
        lines.append('class T(Base):\n    def body(self, %s):\n%s\n%s\n        return "done"\nprint(T().body(%s))' % (
            params.replace('*args', '*args'), ind('\n'.join(body), 2), ind('\n'.join(probes), 2), call_args))
    if r.random() < 0.5:
        lines.append('print(find([], "G"), caller_names()[1])')
    return {'src': '\n'.join(lines) + '\n'}


# ---------------------------------------------------------------- tracebacks

EXC = ['1/0', '{}["k"]', 'int("x")', '[][1]', 'None.attr', 'raise ValueError("v")', 'raise KeyError("q")',
       'undefined_name', '"a" + 1', 'raise LookupError("look")', 'hostlib.find([], "zz")']


def gen_tracebacks(r, i):
    files = {}
    lines = ['import hostlib', 'from hostlib import call_back, Base', 'import sys', '']
    helper = 'helper%d' % i
    hl = ['import hostlib', 'def h0(x):\n    %s\n    return x' % r.choice(EXC)]
    depth = r.randint(1, 4)
    for d in range(1, depth):
        how = r.randint(0, 2)
        if how == 0:
            hl.append('def h%d(x):\n    return h%d(x) + 1' % (d, d - 1))
        elif how == 1:
            hl.append('def h%d(x):\n    return hostlib.call_back(h%d, x)' % (d, d - 1))
        else:
            hl.append('def h%d(x):\n    try:\n        return h%d(x)\n    except Exception as e:\n        raise RuntimeError("wrapped at %d")%s' % (
                d, d - 1, d, r.choice([' from e', '', ' from None'])))
    files[helper + '.py'] = '\n\n'.join(hl) + '\n'
    lines.append('import %s' % helper)
    lines.append('''def walk(e):
    out = []
    t = e.__traceback__
    while t is not None:
        g = t.tb_frame.f_globals
        if g.get("__name__") != "hostlib":
            out.append((t.tb_frame.f_code.co_name, g.get("__name__"), t.tb_lineno))
        t = t.tb_next
    return out
''')
    lines.append('class T(Base):\n    def body(self):\n        return %s.h%d(1)' % (helper, depth - 1))
    entry = r.choice(['T().render()', '%s.h%d(1)' % (helper, depth - 1), 'call_back(%s.h%d, 1)' % (helper, depth - 1),
                      'str(T().render())', '[call_back(%s.h%d, x) for x in [1]]' % (helper, depth - 1)])
    if r.random() < 0.7:
        lines.append('''try:
    %s
except BaseException as e:
    print(type(e).__name__, e, walk(e))
    print(type(e.__context__).__name__, type(e.__cause__).__name__, e.__suppress_context__)
    if e.__context__ is not None:
        print(walk(e.__context__))''' % entry)
    if r.random() < 0.4:
        lines.append('''def g():
    try:
        %s
    except Exception:
        call_back(lambda: %s)
try:
    g()
except Exception as e:
    print(type(e).__name__, walk(e), type(e.__context__).__name__)''' % (entry, r.choice(['1/0', '{}[0]', 'int("z")'])))
    if r.random() < 0.3:
        lines.append('''def gen():
    yield 1
    %s
try:
    list(gen())
except Exception as e:
    print(type(e).__name__, walk(e))''' % r.choice(EXC))
    if r.random() < 0.3:
        lines.append(entry)
    return {'src': '\n'.join(lines) + '\n', 'files': files}


# ---------------------------------------------------------------- module objects

SNIPPETS = [
    'X = 1\ndef f():\n    return X + 1\n',
    'class C:\n    def m(self):\n        return __name__\n    @staticmethod\n    def s():\n        return 2\n',
    'def deco(fn):\n    def wrap(*a, **k):\n        return ("wrapped", fn(*a, **k))\n    return wrap\n@deco\ndef g(x, y=2):\n    return x * y\n',
    'def gen(n):\n    for i in range(n):\n        yield i * i\n',
    'class Base2:\n    def hello(self):\n        return "base"\nclass Sub(Base2):\n    def hello(self):\n        return "sub+" + super().hello()\n',
    'import math\nR = math.sqrt(16)\n',
    'def boom():\n    return {}["missing"]\n',
    'items = [i for i in range(3)]\ntotal = sum(items)\n',
]
BAD = ['def f(:\n    pass\n', 'x = (1,\n', 'return 5\n', 'x = 1 +\n', 'if True\n    pass\n', 'class C:\npass\n',
       'f(**a, *b)\n', 'x = [1, 2\ny = 3\n', 'def f():\n  x = 1\n    y = 2\n', 'nonlocal x\n', "'abc\n"]


def gen_modules(r, i):
    lines = ['import types, sys', 'import hostlib', '']
    for k in range(r.randint(1, 4)):
        name = 'gen%d_%d' % (i, k)
        src = ''.join(r.sample(SNIPPETS, r.randint(1, 3)))
        if r.random() < 0.25:
            src += r.choice(BAD)
        how = r.randint(0, 2)
        if how == 0:
            lines.append('''m = types.ModuleType(%r%s)
m.__file__ = %r
try:
    exec(compile(%r, m.__file__, "exec"), m.__dict__)
except SyntaxError as e:
    print("SyntaxError", e.msg, e.lineno, e.offset, e.filename, e.text)
''' % (name, r.choice(['', ', "the doc"']), name + '.py', src))
        elif how == 1:
            lines.append('''try:
    m = hostlib.new_module(%r, %r)
except SyntaxError as e:
    print("SyntaxError", e.msg, e.lineno, e.offset, e.filename, e.text)
    m = types.ModuleType(%r)
''' % (name, src, name))
        else:
            lines.append('''m = types.ModuleType(%r)
code = compile(%r, "<%s>", "exec") if %r else None
if code is not None:
    exec(code, vars(m))
''' % (name, src if 'def f(:' not in src else 'pass\n', name, True))
        lines.append('''print(repr(m), m.__name__, m.__doc__, [k for k in m.__dict__ if not k.startswith("__")][:6], type(m.__dict__.get("__builtins__")).__name__)
for attr in ("f", "C", "g", "gen", "Sub", "R", "boom", "total"):
    if hasattr(m, attr):
        v = getattr(m, attr)
        try:
            if attr == "C":
                print(attr, v().m(), v.s(), v.__module__, v.__qualname__)
            elif attr == "Sub":
                print(attr, v().hello())
            elif attr == "gen":
                print(attr, list(v(4)), type(v(1)).__name__)
            elif attr == "g":
                print(attr, v(3), v.__name__, v.__qualname__)
            elif callable(v):
                print(attr, v(), v.__module__, v.__globals__ is m.__dict__)
            else:
                print(attr, v)
        except Exception as e:
            t = e.__traceback__
            names = []
            while t:
                names.append((t.tb_frame.f_code.co_name, t.tb_frame.f_code.co_filename, t.tb_lineno))
                t = t.tb_next
            print(attr, type(e).__name__, e, names[1:])
''')
        if r.random() < 0.3:
            lines.append('sys.modules[%r] = m\nimport %s\nprint(%s is m)\nfrom %s import *\n' % (name, name, name, name))
    if r.random() < 0.3:
        lines.append('m2 = types.ModuleType(%r)\nm2.y = 5\nprint(m2, m2.y, m2.__spec__, m2.__loader__, m2.__package__)\n' % ('doc%d' % i))
        lines.append('try:\n    m2.nothing\nexcept AttributeError as e:\n    print(e)\n')
    return {'src': '\n'.join(lines) + '\n'}


# ---------------------------------------------------------------- standard modules

PATHS = ['a/b', '/a/b/', 'a//b/./c/..', '', '.', '..', '/', '//x', '///y', 'x.py', '.bashrc', 'a/b.tar.gz', 'a.b/c',
         '../up', 'dir/', 'a/../../b', '/x/./y/../z', 'trail.', '..hidden', 'name.ext.']


def gen_stdlib(r, i):
    files = {'data/one.txt': 'line1\nline2\r\nline3\rend', 'data/empty.txt': '', 'data/u.txt': 'caf\u00e9 \u2603\n'}
    bfiles = {'data/bad.bin': 'ff41420a', 'data/latin.txt': 'e9e80a', 'data/u16.txt': 'fffe6100620063000a00',
              'data/trunc.txt': '41c3', 'data/u7.txt': '2b414745782b4147'}
    lines = ['import os, os.path, time, types, io, sys, importlib', 'import hostlib', '']
    for k in range(r.randint(4, 10)):
        area = r.randint(0, 7)
        if area == 0:
            p = r.choice(PATHS)
            q = r.choice(PATHS)
            fn = r.choice(['join(%r, %r)' % (p, q), 'split(%r)' % p, 'splitext(%r)' % p, 'basename(%r)' % p,
                           'dirname(%r)' % p, 'normpath(%r)' % p, 'isabs(%r)' % p, 'abspath(%r)' % p,
                           'join(%r)' % p, 'join(%r, %r, %r)' % (p, q, r.choice(PATHS)), 'normcase(%r)' % p,
                           'splitroot(%r)' % p, 'commonprefix([%r, %r])' % (p, q), 'join(%r, 5)' % p,
                           'join(b"x", %r)' % p, 'basename(7)', 'split(b"/a/b")', 'exists(%r)' % p])
            lines.append('try:\n    print(%r, os.path.%s)\nexcept TypeError as e:\n    print("TypeError", e)' % (fn, fn))
        elif area == 1:
            p = r.choice(['data/one.txt', 'data', 'nope.txt', 'data/empty.txt', R + '/data/u.txt', 'data/one.txt/x'])
            fn = r.choice(['exists', 'isfile', 'isdir', 'getsize'])
            lines.append('try:\n    print(%r, os.path.%s(%r))\nexcept OSError as e:\n    print(type(e).__name__, e, e.errno, e.filename)' % (fn, fn, p))
            lines.append('try:\n    print(type(os.path.getmtime(%r)).__name__)\nexcept OSError as e:\n    print(type(e).__name__, e)' % p)
        elif area == 2:
            secs = r.choice([0, 86399, 1000000000, 1700000000.5, -1, 2**31, 951782400])
            fmt = r.choice(['%Y-%m-%d %H:%M:%S', '%a %A %b %B %j %w %U %W', '%c|%x|%X', '%y%%%p%I', '%d/%m', 'plain', '%e|%Z'])
            lines.append('t = time.gmtime(%r)\nprint(t, tuple(t), t.tm_year, t.tm_yday)\nprint(time.strftime(%r, t), time.asctime(t))' % (secs, fmt))
            lines.append('print(time.strftime(%r, (2024, 2, 29, 13, 5, 9, 3, 60, 0)))' % fmt)
            lines.append('try:\n    time.strftime("%%Y", (2024, 13, 1, 0, 0, 0, 0, 1, 0))\nexcept ValueError as e:\n    print(e)')
            lines.append('print(type(time.time()).__name__, time.localtime(%r).tm_hour == time.gmtime(%r).tm_hour, time.mktime(time.gmtime(%r)))' % (secs, secs, int(secs)))
        elif area == 3:
            lines.append('''class K:
    def m(self, x=1):
        return ("m", x)
def free(self, y):
    return ("free", y, type(self).__name__)
k = K()
bm = types.MethodType(free, k)
print(bm(3), bm.__self__ is k, bm.__func__ is free, type(bm).__name__)
try:
    types.MethodType(free, None)
except TypeError as e:
    print(e)
try:
    types.MethodType(1, k)
except TypeError as e:
    print(e)
f2 = types.FunctionType(free.__code__, {"__name__": "other"}, "renamed")
print(f2.__name__, f2(k, 2), type(f2) is types.FunctionType, types.FunctionType.__name__)
print(types.ModuleType("q"), isinstance(sys, types.ModuleType), types.NoneType, types.GeneratorType.__name__)
print(isinstance(K().m, types.MethodType), isinstance(len, types.BuiltinFunctionType), isinstance(free, types.LambdaType))
ns = types.SimpleNamespace(a=1, b="x")
print(ns, ns.a)
''')
        elif area == 4:
            init = r.choice(['', '"abc\\nde"', '"x"', 'None'])
            lines.append('''s = io.StringIO(%s)
print(repr(s.read()), s.tell())
print(s.write("hello\\nworld"), s.getvalue(), s.tell())
s.seek(0)
print(repr(s.readline()), repr(s.read(3)), list(s))
s.seek(2)
s.write("ZZ")
print(repr(s.getvalue()))
try:
    s.write(5)
except TypeError as e:
    print(e)
s.close()
print(s.closed)
try:
    s.getvalue()
except ValueError as e:
    print(e)
''' % init)
        elif area == 5:
            p = r.choice(['data/one.txt', 'data/u.txt', 'data/empty.txt', 'data/bad.bin', 'data/latin.txt', 'nope', 'data'])
            mode = r.choice(['r', 'rb', 'rt'])
            nl = r.choice(['', ', newline=""', ', newline="\\r\\n"', ', encoding="latin-1"', ', encoding="nope"'])
            if 'b' in mode:
                nl = ''
            lines.append('''try:
    with open(%r, %r%s) as fh:
        print(type(fh).__name__, fh.name, fh.mode, fh.closed)
        print(repr(fh.readline()), repr(fh.read()))
    print(fh.closed)
except (OSError, UnicodeDecodeError, LookupError, ValueError) as e:
    print(type(e).__name__, e)''' % (p, mode, nl))
            lines.append('''try:
    with open(%r, %r) as fh:
        print([l for l in fh])
except (OSError, UnicodeDecodeError) as e:
    print(type(e).__name__, e)''' % (p, mode))
        elif area == 6:
            p = r.choice(['data/one.txt', 'data/u.txt', 'data/bad.bin', 'data/latin.txt', 'data/u16.txt', 'data/trunc.txt',
                          'nope.txt', 'data', R + '/data/one.txt', 'data/u7.txt'])
            enc = r.choice(['', 'utf-8', 'latin-1', 'utf-16', 'ascii', 'bogus', 'utf-8-sig', 'cp1252', 'utf-7'])
            lines.append('''try:
    print(repr(hostlib.read_text(%r, %r)))
except (OSError, UnicodeError, LookupError) as e:
    print(type(e).__name__, e)''' % (p, enc))
        else:
            lines.append('''print(os.getcwd(), os.sep, os.curdir, os.name, os.fspath("p"), os.path is sys.modules["os.path"], os.path.__name__)
try:
    os.fspath(3)
except TypeError as e:
    print(e)
try:
    os.stat("missing/file")
except FileNotFoundError as e:
    print(e, e.errno, e.strerror, e.filename)
print(os.stat("data/one.txt").st_size, os.stat("data").st_mode & 0o170000 == 0o040000)
with open("out.txt", "w") as w:
    print(w.write("written\\n"), w.writable(), w.readable())
with open("out.txt") as rd:
    print(repr(rd.read()))
print(importlib.import_module("os.path") is os.path, importlib.import_module("math").sqrt(4))
''')
    return {'src': '\n'.join(lines) + '\n', 'files': files, 'bfiles': bfiles}


# ---------------------------------------------------------------- the abstract protocol of C code

CAPI_VALUES = ['1', '2.5', '"str"', 'b"by"', 'bytearray(b"x")', '[1, 2]', '(1,)', '{"k": 1}', '{1}', 'frozenset()',
               'range(3)', 'None', 'int', 'Plain', 'Plain()', 'GetItem()', 'Raising()', 'AttrRaising()', 'Prop()',
               'types', 'len', 'lambda: 0', 'collections.deque([1])', 'collections.OrderedDict(k=1)',
               'collections.Counter("kk")', 'collections.defaultdict(int)', 're.match("a", "a")', 'Plain.__dict__',
               '{}.keys()', 'functools.partial(len)', 'collections.namedtuple("P", "k")(1)', 'list[int]',
               'iter([])', 'ValueError("k")', 'Base()', 'Base', 'Base.render', 'Base().render', 'Meta',
               'WithMeta', 'D(k=2)', 'S("k")', 'hostlib', 'hostlib.find', 'Base.make', 'type(None)',
               'ExcGet("e")', 'math.sqrt', 'str.upper', '"k".upper']

CAPI_CLASSES = '''
class Plain:
    k = "class attr"
class GetItem:
    def __getitem__(self, key):
        return key * 2
class Raising:
    def __getitem__(self, key):
        raise ValueError("no item")
    def __getattr__(self, name):
        raise KeyError(name)
class AttrRaising:
    def __getattr__(self, name):
        raise AttributeError(name)
class Prop:
    @property
    def k(self):
        raise ZeroDivisionError("prop")
    @property
    def ok(self):
        return 1
class Meta(type):
    def __getitem__(cls, key):
        return key
class WithMeta(metaclass=Meta):
    pass
class D(dict):
    pass
class S(str):
    pass
class ExcGet(Exception):
    def __getitem__(self, key):
        return key
'''


def gen_capi(r, i):
    lines = ['import types, collections, re, functools, math, hostlib', 'from hostlib import Base', CAPI_CLASSES]
    for k in range(r.randint(5, 12)):
        v = r.choice(CAPI_VALUES)
        key = r.choice(['k', 'keys', 'mro', '__class__', '__func__', '__code__', '__self__', '__init__', 'ok', 'upper',
                        'items', 'append', 'real', 'x'])
        lines.append('v = %s' % v)
        lines.append('print(%r, hostlib.mapping_check(v), hostlib.mapping_has_key(v, %r), '
                     'hostlib.has_attr_string(v, %r), hostlib.tp_name(v))' % (v, key, key))
    return {'src': '\n'.join(lines) + '\n'}


# ---------------------------------------------------------------- modules shaped like Cheetah's

STMTS = [
    'x = {v}',
    'for i in range({n}):\n    _v = VFFSL(SL, "i")\n    if _v is not None: write(str(_v))',
    '_v = VFFSL(SL, "{name}")\nif _v is not None: write(str(_v))',
    'write(str([VFFSL(SL, "i") for i in range({n})]))',
    'write(str({{k: VFFSL(SL, "k") for k in "ab"}}))',
    'y = [x for x in range({n})]\nwrite(str(VFFSL(SL, "y")))',
    'def helper(a, b={v}):\n    return VFFSL([], "a"), b\nwrite(str(helper(1)))',
    'write(self.part({v}))',
    'write("".join(self.gen({n})))',
    'try:\n    write(str(VFFSL(SL, "nothing")))\nexcept NotFound as e:\n    write("NF:" + str(e))',
    'write(str(VFFSL(SL, "len")([1, 2])))',
    'write(str(VFFSL(SL, "G")))',
    'z = {v}\ndel z',
    'write(str(sorted(locals())))',
    'write(str({expr}))',
    'if {v}:\n    write("t")\nelse:\n    write("f")',
    'with_v = {v}\nwrite(repr(with_v))',
    'write(str(self.deco({n})))',
]
EXPRS = ['1/0', '{}["key"]', 'int("q")', '[1][5]', 'None.x', 'VFFSL(SL, "missing")', 'self.part("p")', '2 ** 10',
         '"%s-%d" % ("a", 3)', 'f"{1 + 1:>4}"', 'divmod(-7, 2)', 'round(2.5)', 'sorted({3, 1, 2})']


def gen_cheetahlike(r, i):
    body = []
    for k in range(r.randint(3, 9)):
        st = r.choice(STMTS).format(v=r.choice(VALUES), n=r.randint(0, 3), name=r.choice(['x', 'i', 'G', 'k', 'zz', 'name']),
                                    expr=r.choice(EXPRS))
        body.append(st)
    gen_src = '''import sys
import os
import os.path
try:
    import builtins as builtin
except ImportError:
    import __builtin__ as builtin
from os.path import getmtime, exists
import time
import types
from io import StringIO
from hostlib import Base, NotFound
from hostlib import find as VFFSL
G = "module global"
__CHEETAH_src__ = None

class Gen(Base):

    def __init__(self, *args, **KWs):
        super(Gen, self).__init__(*args, **KWs)
        self._searchList = [KWs]

    def part(self, v="d", **KWS):
        out = StringIO()
        write = out.write
        SL = self._searchList
        _v = VFFSL(SL, "v")
        write("part(" + str(_v) + ")")
        return out.getvalue()

    def gen(self, n):
        for i in range(n):
            yield str(VFFSL([], "i"))

    @staticmethod
    def deco_inner(f):
        def wrapper(*a, **k):
            return ("deco", f(*a, **k))
        return wrapper

    def respond(self, trans=None):
        out = StringIO()
        write = out.write
        SL = self._searchList
%s
        return out.getvalue()

Gen.deco = Gen.deco_inner(lambda self, n: n * 2)

if not hasattr(Gen, "_initCheetahAttributes"):
    Base.plumb(Gen)
''' % ind('\n'.join(body), 2)
    how = r.choice(['exec', 'new_module', 'file'])
    files = {}
    lines = ['import types, sys, hostlib']
    if how == 'exec':
        lines.append('mod = types.ModuleType("cheetah_gen_%d")\nmod.__file__ = "cheetah_gen_%d.py"\nexec(compile(%r, mod.__file__, "exec"), mod.__dict__)\nsys.modules[mod.__name__] = mod' % (i, i, gen_src))
    elif how == 'new_module':
        lines.append('mod = hostlib.new_module("cheetah_gen_%d", %r)' % (i, gen_src))
    else:
        files['tmpl%d.py' % i] = gen_src
        lines.append('import tmpl%d as mod' % i)
    lines.append('''def where(e):
    t, name = e.__traceback__, ""
    while t is not None:
        if "__CHEETAH_src__" in t.tb_frame.f_globals:
            name = t.tb_frame.f_code.co_name
        t = t.tb_next
    return name
''')
    for k in range(r.randint(1, 3)):
        kw = ', '.join('%s=%s' % (n, r.choice(VALUES)) for n in r.sample(['x', 'name', 'k', 'v', 'zz'], r.randint(0, 3)))
        lines.append('''try:
    t = mod.Gen(%s)
    print(str(t))
    print(t.respond(), t.part(), t.describe())
except Exception as e:
    print(type(e).__name__, e, repr(where(e)))''' % kw)
    if r.random() < 0.2:
        lines.append('print(mod.Gen().respond())')
    return {'src': '\n'.join(lines) + '\n', 'files': files}


AREAS = {'classes': gen_classes, 'classassign': gen_classassign, 'imports': gen_imports, 'frames': gen_frames,
         'tracebacks': gen_tracebacks, 'modules': gen_modules, 'stdlib': gen_stdlib, 'capi': gen_capi,
         'cheetahlike': gen_cheetahlike}


def main():
    out, n = sys.argv[1], int(sys.argv[2])
    seed = int(sys.argv[3]) if len(sys.argv) > 3 else 1
    os.makedirs(out, exist_ok=True)
    for area, gen in AREAS.items():
        with open(os.path.join(out, area + '.jsonl'), 'w', encoding='utf-8') as f:
            for i in range(n):
                r = random.Random('%s-%d-%d' % (area, seed, i))
                case = gen(r, i)
                case['id'] = '%s-%d' % (area, i)
                f.write(json.dumps(case, ensure_ascii=False) + '\n')


if __name__ == '__main__':
    main()
