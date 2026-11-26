# Writes the hand-written host cases (python3 hand_cases.py OUT.jsonl); record.py records them.
import json, sys
cases = []


def case(id, src, files=None):
    cases.append({'id': id, 'src': src, 'files': files or {}})


case('class1', '''
import hostlib
from hostlib import Base, Filter, NotFound
class T(Base):
    kind = 'T'
    def __init__(self, *args, **KWs):
        super(T, self).__init__(*args, **KWs)
        self.extra = len(args)
    def body(self):
        return 'T body %s %s' % (self.kind, self.extra)
t = T(1, 'a', x=2)
print(t.args, t.opts, t.initialized, t.extra)
print(t.render(), t.describe())
print(T.make(5).describe(), T.double(21), t.double('ab'))
print(type(t).__name__, isinstance(t, Base), issubclass(T, Base), T.__mro__[1] is Base)
print(Base.__name__, Base.__qualname__, Base.__module__, Base.__doc__, Base.kind)
print(type(Base.render).__name__, Base.render.__name__, Base.render.__qualname__)
print(type(t.render).__name__, t.render.__self__ is t, t.render.__func__ is Base.render)
print(t.lookup('kind'), t.lookup('missing', 'dflt'), t.lookup('missing'))
print(str(t) == object.__str__(t), T.__str__ == object.__str__, Base.__str__ is object.__str__)
Base.plumb(T)
print(str(t), T.__str__ == object.__str__)
class P:
    def body(self):
        return 'P body'
Base.plumb(P)
p = P()
print(sorted(k for k in P.__dict__ if not k.startswith('__')))
print(p.render(), str(p), p.describe() if hasattr(p, 'args') else 'no args')
''')

case('class2', '''
from hostlib import Base, Filter
class Upper(Filter):
    def filter(self, val, **kw):
        s = super(Upper, self).filter(val, **kw)
        return s.upper() + repr(sorted(kw.items()))
class T(Base):
    filter = Upper().filter
t = T()
print(t.run_filter('abc', rawExpr='$x'))
import hostlib
print(hostlib.apply_filter(Upper, t, None), hostlib.apply_filter(Filter, t, 42), hostlib.apply_filter(Upper, None, 'q', a=1))
f = Upper(t)
print(f.owner is t, Filter().owner)
class Gen(Base):
    def body(self):
        return ''.join(x for x in self.items())
    def items(self):
        yield 'a'
        yield 'b'
print(Gen().render())
class Deco(Base):
    @staticmethod
    def s(x): return x + 1
    @classmethod
    def c(cls): return cls.__name__
    @property
    def p(self): return 'prop'
d = Deco()
print(d.s(1), d.c(), Deco.c(), d.p)
''')

case('class3', '''
from hostlib import Base
class A(Base):
    def body(self):
        return 'A'
class B(Base):
    def body(self):
        return 'B:' + str(getattr(self, 'tag', None))
a = A(1)
print(a.render(), type(a).__name__)
a.become(B)
print(a.render(), type(a).__name__, a.args, a.initialized)
a.__class__ = A
print(a.render())
class S:
    __slots__ = ('x',)
class S2:
    __slots__ = ('x',)
class S3:
    __slots__ = ('y',)
s = S()
s.__class__ = S2
print(type(s).__name__)
for target in [S3, int, 3, object]:
    try:
        s.__class__ = target
    except TypeError as e:
        print('TypeError', e)
try:
    a.__class__ = S
except TypeError as e:
    print('TypeError', e)
try:
    del a.__class__
except TypeError as e:
    print('TypeError', e)
try:
    (1).__class__ = A
except TypeError as e:
    print('TypeError', e)
class E1(Exception): pass
class E2(Exception): pass
e = E1('x')
e.__class__ = E2
print(type(e).__name__, e.args)
class D(dict): pass
class D2(dict): pass
d = D(a=1)
d.__class__ = D2
print(type(d).__name__, d)
try:
    d.__class__ = A
except TypeError as e:
    print('TypeError', e)
import types
m = types.ModuleType('mm')
class MM(types.ModuleType): pass
m.__class__ = MM
print(type(m).__name__)
''')

case('frames1', '''
from hostlib import find, caller_names, NotFound
import hostlib
g1 = 'global g1'
def f(a, b=2):
    c = a + b
    print(find([{'x': 'sl x'}, hostlib], 'c'), find([{'x': 'sl x'}], 'x'), find([], 'g1'), find([], 'len'))
    print(caller_names())
    print([find([], 'c') for i in range(2)])
    print([caller_names() for i in range(1)])
    try:
        find([], 'nope')
    except NotFound as e:
        print('NotFound', e, isinstance(e, LookupError), type(e).__module__)
    def inner():
        return find([], 'c'), caller_names()
    print(inner())
    print(sorted(locals()), sorted(k for k in globals() if not k.startswith('__')))
    return c
f(1)
print(caller_names())
class K:
    z = 1
    print(caller_names(), find([], 'z'))
''')

case('imports1', '''
import helpers
print(helpers.VALUE, helpers.double(4), helpers.__name__, helpers.__file__, helpers.__package__)
print(repr(helpers)[:40], helpers.__spec__.name, helpers.__spec__.origin, helpers.__cached__)
import helpers as h2
print(h2 is helpers)
from pkg.mod import thing, other
print(thing, other())
import pkg.mod as pm
print(pm.thing, pm.__name__, pm.__package__)
import pkg
print(pkg.__name__, pkg.__path__, pkg.__file__, pkg.INIT, pkg.mod.thing)
from pkg import sub
print(sub.NAME)
try:
    import missing_mod
except ImportError as e:
    print(type(e).__name__, e, e.name)
try:
    from helpers import nope
except ImportError as e:
    print(type(e).__name__, e, e.name, e.path)
try:
    import helpers.sub
except ImportError as e:
    print(type(e).__name__, e)
try:
    import pkg.missing
except ImportError as e:
    print(type(e).__name__, e)
from helpers import *
print(double(1), 'VALUE' in dir(), '_private' in dir())
from pkg.mod import *
print(thing, 'other' in dir())
import ns.leaf
print(ns.leaf.LEAF, ns.__file__)
import sys
print(sys.path[0], 'helpers' in sys.modules, sys.modules['pkg.mod'] is pm)
import bad
''', {
 'helpers.py': 'VALUE = 7\n_private = 1\ndef double(x):\n    return x * 2\nprint("helpers ran", __name__)\n',
 'pkg/__init__.py': 'INIT = "init"\nprint("pkg init", __name__, __package__)\n',
 'pkg/mod.py': '__all__ = ["thing"]\nthing = "the thing"\ndef other():\n    return "other " + __name__\n',
 'pkg/sub.py': 'NAME = "sub " + __name__\n',
 'ns/leaf.py': 'LEAF = "leaf"\n',
 'bad.py': 'x = 1\ndef f():\n    return 1/0\nf()\n',
})

case('imports2', '''
import synerr
''', {'synerr.py': 'x = (1,\ny = 2\n'})

case('modules1', '''
import types, sys
m = types.ModuleType('gen_mod')
print(m, m.__dict__.keys(), m.__name__, m.__doc__)
m.__file__ = 'gen_mod.py'
co = compile('X = 1\\nclass C:\\n    def f(self):\\n        return __name__\\ndef g():\\n    return 1/0\\n', m.__file__, 'exec')
exec(co, m.__dict__)
print(m.X, m.C().f(), sorted(m.__dict__)[:3], type(m.__dict__['__builtins__']).__name__)
sys.modules['gen_mod'] = m
import gen_mod
print(gen_mod is m)
from gen_mod import X
print(X)
import hostlib
m2 = hostlib.new_module('made', 'Y = 2\\ndef h():\\n    raise ValueError("in made")\\n')
print(m2.Y, m2.__name__, m2.__file__)
try:
    m2.h()
except ValueError as e:
    t = e.__traceback__
    names = []
    while t:
        names.append((t.tb_frame.f_code.co_name, t.tb_frame.f_globals.get('__name__'), t.tb_lineno))
        t = t.tb_next
    print(names)
try:
    hostlib.new_module('bad', 'def f(:\\n  pass\\n')
except SyntaxError as e:
    print(type(e).__name__, e.msg, e.lineno, e.offset, e.filename)
m.g()
''')

case('tb1', '''
from hostlib import call_back, Base
def boom(x):
    return {}[x]
def mid():
    return call_back(boom, 'k')
class T(Base):
    def body(self):
        return mid()
try:
    T().render()
except KeyError as e:
    t = e.__traceback__
    out = []
    while t:
        if t.tb_frame.f_globals.get('__name__') != 'hostlib':
            out.append(t.tb_frame.f_code.co_name)
        t = t.tb_next
    print(out)
def chain():
    try:
        call_back(boom, 1)
    except KeyError as e:
        raise ValueError('wrapped') from e
try:
    chain()
except ValueError as e:
    print(type(e.__cause__).__name__, type(e.__context__).__name__)
def chain2():
    try:
        call_back(boom, 1)
    except KeyError:
        call_back(lambda: 1/0)
chain2()
''')

with open(sys.argv[1], 'w') as f:
    for c in cases:
        f.write(json.dumps(c) + '\n')
