import string

f = string.Formatter()
print(type(string.Formatter.format).__name__, string.Formatter.format.__qualname__, string.Formatter.__module__)
print(f.format('{} and {}', 1, 'two'))
print(f.format('{0}{1}{0}', 'a', 'b'))
print(f.format('{x.real} {y[1]} {y[0]!r} {z!s:>5} {z!a}', x=3, y=['p', 'q'], z='é'))
print(f.format('{:{w}.{p}f}', 3.14159, w=10, p=2))
print(f.format('{{}} {0:{1}}', 5, 'd'))
print(f.vformat('{a}-{0}', (1,), {'a': 2}))
for fmt, args, kw in [('{} {0}', (1, 2), {}), ('{0} {}', (1, 2), {}), ('{0!x}', (1,), {}), ('{', (), {}),
                      ('}', (), {}), ('{5}', (1,), {}), ('{a}', (), {}), ('{0:{1:{2}}}', (1, 2, 3), {}),
                      ('{0.nope}', (1,), {}), ('{:d}', ('s',), {})]:
    try:
        print(repr(f.format(fmt, *args, **kw)))
    except Exception as e:
        print(type(e).__name__, e)


class Upper(string.Formatter):
    def get_value(self, key, args, kwargs):
        print('get_value', repr(key))
        return super().get_value(key, args, kwargs)

    def format_field(self, value, spec):
        return str(value).upper() + spec

    def convert_field(self, value, conversion):
        print('convert', repr(conversion))
        return super().convert_field(value, conversion)

    def check_unused_args(self, used, args, kwargs):
        print('used', sorted(map(str, used)))

    def parse(self, s):
        items = list(super().parse(s))
        print('parse', items)
        return items


print(Upper().format('{} {x!r} {0}', 'ab', x='cd') if False else Upper().format('{x!r}-{y}', x='cd', y='e'))
print(Upper().format('{}{}', 'a', 'b'))
try:
    f.format()
except TypeError as e:
    print('TypeError', e)
try:
    f.vformat('x')
except TypeError as e:
    print('TypeError', e)
print(f.convert_field(5, None), f.get_value(0, ['z'], {}), f.get_value('k', [], {'k': 'v'}), f.get_field('0.imag', [2], {}))
print(f.check_unused_args(set(), (), {}), f.format_field(3, '03d'))
print(list(f.parse('a{b!r:c}d')))
