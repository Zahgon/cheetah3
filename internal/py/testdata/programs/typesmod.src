import types
import sys


def f():
    pass


def g():
    yield 1


class C:
    def m(self):
        pass


print(types.FunctionType is type(f), types.LambdaType is type(lambda: 0), types.CodeType is type(f.__code__))
print(types.GeneratorType is type(g()), types.MethodType is type(C().m), types.MappingProxyType is type(C.__dict__))
print(types.BuiltinFunctionType is type(len), types.BuiltinMethodType is type([].append), types.ModuleType is type(sys))
try:
    raise ValueError
except ValueError as e:
    print(types.TracebackType is type(e.__traceback__), types.FrameType is type(e.__traceback__.tb_frame))
print(types.GenericAlias is type(list[int]), types.UnionType is type(int | str), types.EllipsisType is type(...),
      types.NoneType is type(None), types.NotImplementedType is type(NotImplemented))
print([n for n in types.__all__ if n in ('new_class', 'resolve_bases', 'prepare_class', 'SimpleNamespace',
                                          'FunctionType', 'NoneType', 'ModuleType')])
print(type(types.new_class).__name__, types.new_class.__module__, types.SimpleNamespace.__module__,
      types.SimpleNamespace.__name__, types.SimpleNamespace.__qualname__)
ns = types.SimpleNamespace(b=1, a='x')
print(repr(ns), ns.a, ns.b, ns == types.SimpleNamespace(b=1, a='x'), ns == types.SimpleNamespace(a='x', b=1),
      ns != types.SimpleNamespace(a=1), ns == 3, ns != 3)
ns.c = ns
print(repr(ns))
ns.__dict__[5] = 1
ns.__dict__[''] = 2
print(repr(ns))
print(repr(types.SimpleNamespace()))
try:
    types.SimpleNamespace({'a': 1})
except TypeError as e:
    print('TypeError', e)


class NS(types.SimpleNamespace):
    pass


n2 = NS(z=1)
print(repr(n2), n2 == types.SimpleNamespace(z=1), types.SimpleNamespace(z=1) == n2)
print(n2.__reduce__()[0] is NS, n2.__reduce__()[1], n2.__reduce__()[2])
print(isinstance(ns, types.SimpleNamespace), type(ns).__name__)


class Meta(type):
    @classmethod
    def __prepare__(mcs, name, bases, **kw):
        print('prepare', name, bases, kw)
        return {'prepared': True}

    def __new__(mcs, name, bases, ns, **kw):
        print('new', name, bases, sorted(ns), kw)
        return super().__new__(mcs, name, bases, ns)

    def __init__(cls, name, bases, ns, **kw):
        super().__init__(name, bases, ns)


def body(ns):
    ns['x'] = 1


K = types.new_class('K', (), {'metaclass': Meta, 'flag': 3}, body)
print(type(K).__name__, K.x, K.prepared, K.__name__)
K2 = types.new_class('K2')
print(K2.__bases__, type(K2).__name__, K2.__module__ if hasattr(K2, '__module__') else None)
K3 = types.new_class('K3', (K,))
print(type(K3).__name__, K3.__bases__[0] is K)
print(types.prepare_class('X'))
print(types.prepare_class('X', (int,), {'metaclass': type}))
m, ns2, kw = types.prepare_class('Y', (K,), {'a': 1})
print(m is Meta, ns2, kw)


class Entry:
    def __repr__(self):
        return 'Entry()'

    def __mro_entries__(self, bases):
        print('entries', bases)
        return (int, C)


e = Entry()
b = (e, str)
print(types.resolve_bases(b))
print(types.resolve_bases((int, str)) == (int, str))
t = (int,)
print(types.resolve_bases(t) is t)
N = types.new_class('N', (e,))
print(N.__bases__, N.__orig_bases__ == (e,))


class BadEntry:
    def __mro_entries__(self, bases):
        return [int]


try:
    types.resolve_bases((BadEntry(),))
except TypeError as ex:
    print('TypeError', ex)


class M1(type):
    pass


class M2(type):
    pass


A1 = M1('A1', (), {})
A2 = M2('A2', (), {})
try:
    types.new_class('Z', (A1, A2))
except TypeError as ex:
    print('TypeError', ex)
try:
    types.new_class()
except TypeError as ex:
    print('TypeError', ex)
