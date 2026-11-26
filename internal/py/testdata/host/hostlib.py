# The Python twin of the module host_test.go writes in Go: the same classes and functions, so that
# programs using them can be run on CPython and on the package and give the same output.
import sys


class NotFound(LookupError):
    pass


class Base:
    """Base of the host classes."""
    kind = 'base'
    _required = ('describe', 'render', 'lookup')

    def __init__(self, *args, **kw):
        self.args = args
        self.opts = kw
        self.initialized = True

    def render(self):
        return '[' + str(self.body()) + ']'

    def body(self):
        return 'base body'

    def describe(self):
        return '%s(%s)' % (type(self).__name__, ', '.join(repr(a) for a in self.args))

    def lookup(self, name, default=None):
        if not isinstance(name, str):
            raise TypeError("attribute name must be string, not '%s'" % type(name).__name__)
        return getattr(self, name, default)

    def become(self, klass):
        self.__class__ = klass
        klass.__init__(self)

    def run_filter(self, value, **kw):
        return self.filter(value, **kw)

    @classmethod
    def make(cls, *args, **kw):
        return cls(*args, **kw)

    @classmethod
    def plumb(cls, klass):
        for name in cls._required:
            if not hasattr(klass, name):
                setattr(klass, name, getattr(Base, name))
        if not hasattr(klass, '__str__') or klass.__str__ == object.__str__:
            def __str__(self):
                return self.render()
            setattr(klass, '__str__', __str__)

    @staticmethod
    def double(x):
        return x * 2


class Filter:
    def __init__(self, owner=None):
        self.owner = owner

    def filter(self, val, **kw):
        if val is None:
            return ''
        return str(val)


def apply_filter(klass, owner, val, **kw):
    return klass(owner).filter(val, **kw)


def find(searchList, name):
    """The caller's locals, then the search list, then the caller's globals and builtins."""
    frame = sys._getframe(1)
    if name in frame.f_locals:
        return frame.f_locals[name]
    for ns in searchList:
        if isinstance(ns, dict):
            if name in ns:
                return ns[name]
        elif hasattr(ns, name):
            return getattr(ns, name)
    if name in frame.f_globals:
        return frame.f_globals[name]
    if name in frame.f_builtins:
        return frame.f_builtins[name]
    raise NotFound("cannot find '%s'" % name)


def caller_names():
    # '.0', the iterator argument of a generator expression, is left out.
    frame = sys._getframe(1)
    return sorted(n for n in frame.f_locals if n != '.0'), frame.f_globals.get('__name__')


def call_back(fn, *args, **kw):
    return fn(*args, **kw)


def new_module(name, source):
    import types
    mod = types.ModuleType(name)
    mod.__file__ = name + '.py'
    exec(compile(source, mod.__file__, 'exec'), mod.__dict__)
    return mod


def read_text(path, encoding=''):
    """open(path).read(), or codecs.open(path, 'r', encoding).read()."""
    if not encoding:
        with open(path, 'r') as f:
            return f.read()
    import codecs
    with codecs.open(path, 'r', encoding) as f:
        return f.read()


def mapping_check(v):
    import ctypes
    f = ctypes.pythonapi.PyMapping_Check
    f.argtypes = [ctypes.py_object]
    return bool(f(v))


def mapping_has_key(v, key):
    import ctypes
    f = ctypes.pythonapi.PyMapping_HasKeyString
    f.argtypes = [ctypes.py_object, ctypes.c_char_p]
    return bool(f(v, key.encode()))


def has_attr_string(v, name):
    import ctypes
    f = ctypes.pythonapi.PyObject_HasAttrString
    f.argtypes = [ctypes.py_object, ctypes.c_char_p]
    return bool(f(v, name.encode()))


def tp_name(v):
    # tp_name is the fourth field of a type object, after the reference count, the type and the size.
    import ctypes
    return ctypes.c_char_p.from_address(id(type(v)) + 3 * ctypes.sizeof(ctypes.c_void_p)).value.decode()
