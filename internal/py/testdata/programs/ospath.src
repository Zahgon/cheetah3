import os
import os.path
import posixpath
import genericpath


class P:
    def __init__(self, p):
        self.p = p

    def __fspath__(self):
        return self.p

    def __repr__(self):
        return 'P(%r)' % (self.p,)


class S(str):
    pass


class B(bytes):
    pass


def show(f, *args):
    try:
        r = f(*args)
    except Exception as e:
        print(f.__name__, args, '->', type(e).__name__, e, e.__suppress_context__, type(e.__context__).__name__)
    else:
        print(f.__name__, args, '->', repr(r), type(r).__name__ if not isinstance(r, tuple) else [type(x).__name__ for x in r])


print(os.path is posixpath, os.path.__name__, posixpath.sep, posixpath.altsep, posixpath.curdir, posixpath.pardir,
      posixpath.extsep, posixpath.pathsep, posixpath.defpath, posixpath.devnull)
print([n for n in ('join', 'split', 'exists', 'abspath', 'normpath', 'getmtime') if n in posixpath.__all__])
print([n for n in ('exists', 'isfile', 'getmtime', 'samestat') if n in genericpath.__all__])
print(type(posixpath.join).__name__, posixpath.join.__module__, posixpath.exists.__module__,
      posixpath.join.__qualname__, type(posixpath.normpath).__name__, posixpath.normpath.__name__)
paths = ['', '/', '//', '///', 'a', '/a', 'a/', 'a/b', '/a/b/', '//a//b//', 'a/b/c.txt', '.bashrc', '..', '...',
         'a/.b', 'a.b/c', 'a/b.c.d', 'a/..b', '/..', 'x/./y/../z', b'', b'/x//y/', b'a.b', S('s/t.u'), B(b'b/c'),
         P('p/q.r'), P(b'pb/q')]
for f in [posixpath.split, posixpath.splitext, posixpath.basename, posixpath.dirname, posixpath.isabs,
          posixpath.splitdrive, posixpath.splitroot, posixpath.normcase, posixpath.normpath]:
    for p in paths:
        show(f, p)
s = S('keep')
print(posixpath.normcase(s) is s, posixpath.splitdrive(s)[1] is s, posixpath.splitext(s)[0] is s,
      posixpath.join(s) is s, posixpath.splitroot(s)[2] is s)
for args in [('a',), ('a', 'b'), ('a/', 'b'), ('', 'b'), ('a', ''), ('a', '/b', 'c'), ('/', 'x'), ('a', 'b/', 'c'),
             (b'a', b'b'), (S('a'), S('b')), (P('a'), P('b')), ('a', b'b'), (b'a', 'b'), ('a', 1), (1, 'a'),
             ('a', P(b'b')), ('a', None), (b'a', P('b')), ('', ''), ('a', S('/b'))]:
    show(posixpath.join, *args)
r = posixpath.join('a', S('/b'))
print(type(r).__name__)
for p in [1, None, [1], P(1)]:
    for f in [posixpath.split, posixpath.basename, posixpath.isabs, posixpath.abspath, posixpath.normpath]:
        show(f, p)
show(posixpath.exists, P(1))
show(posixpath.isfile, P(None))
for p in [None, [1], 1.5, 0, 99, -1, 2**40, -2**40, True]:
    show(posixpath.exists, p)
    if p in (0, 1) and isinstance(p, int):
        print(type(posixpath.getmtime(p)).__name__)
    else:
        show(posixpath.getmtime, p)
for p in [99, -1, b'missing', P('missing'), P(b'missing')]:
    show(os.stat, p)
try:
    os.stat(5, follow_symlinks=False)
except ValueError as e:
    print('ValueError', e)
print(os.stat(0).st_mode == os.fstat(0).st_mode if hasattr(os, 'fstat') else True)
cwd = os.getcwd()
for p in ['x', 'x/../y', '/abs/./p', '', '.', b'rel', b'/abs/b', S('s'), P('pp')]:
    r = posixpath.abspath(p)
    exp = posixpath.normpath(posixpath.join(cwd if isinstance(r, str) else cwd.encode(), os.fspath(p)))
    print(repr(p), type(r).__name__, r == exp)
for p in ['ospath.py', '.', 'missing', 'a\x00b', b'ospath.py', P('ospath.py'), '', 'ospath.py/x']:
    print(repr(p), posixpath.exists(p), posixpath.isfile(p), posixpath.isdir(p))
show(posixpath.getsize, 'missing')
show(posixpath.getmtime, 'missing')
show(posixpath.getmtime, 'a\x00b')
show(posixpath.getmtime, 3.5)
print(posixpath.getmtime('ospath.py') == os.stat('ospath.py').st_mtime, type(posixpath.getmtime('ospath.py')).__name__,
      posixpath.getsize('ospath.py') == os.stat('ospath.py').st_size, type(posixpath.getatime('.')).__name__,
      type(posixpath.getctime('.')).__name__)
print(posixpath.samefile('ospath.py', './ospath.py'), posixpath.samefile('.', 'ospath.py'))
st = os.stat('.')
print(posixpath.samestat(st, st), posixpath.samestat(st, os.stat('ospath.py')))
show(posixpath.samefile, 'missing', '.')
for m in [[], ['abc', 'abd', 'ab'], ['/usr/lib', '/usr/local'], [b'xy', b'xz'], [P('ab'), 'ac'], [[1, 2, 3], [1, 2, 4]],
          [(1, 2), (1, 3)], ['same', 'same'], ('one',), ['a', b'a'], [1, 2]]:
    show(posixpath.commonprefix, m)
show(posixpath.join)
show(posixpath.split, 'a', 'b')
show(posixpath.exists)
