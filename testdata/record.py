"""Record the render and compile fixtures of the Go tests with the original Cheetah.

Run in the recorder image (rec/py.sh gold/testdata python3 record.py): writes render.json from
render_cases.py and compile.json from compile_cases.json (templates with their compiler settings).
"""
import json
import re
import warnings

warnings.simplefilter('ignore')
from Cheetah.Template import Template  # noqa: E402
from Cheetah.Parser import ParseError  # noqa: E402
from render_cases import CASES  # noqa: E402

STAMP = re.compile(r'^__CHEETAH_gen(Time|Timestamp)__ = .*\n', re.M)


def describe(e):
    row = {'error': type(e).__name__}
    if isinstance(e, SyntaxError):
        row['syntax'] = e.msg
    elif isinstance(e, ParseError) and str(e.msg).startswith('Error in the Python code'):
        row['syntax'] = e.__context__.msg
    else:
        try:
            row['msg'] = str(e)
        except Exception as e2:
            row['strError'] = type(e2).__name__
    return row


def encode(v):
    """A value for the Go tests, a dict as {"d": [[key, value], ...]} to keep its order."""
    if isinstance(v, dict):
        return {'d': [[k, encode(x)] for k, x in v.items()]}
    if isinstance(v, list):
        return [encode(x) for x in v]
    if isinstance(v, float):
        return {'f': repr(v)}
    return v


def render():
    rows = []
    for name, src, sl, settings in CASES:
        encoded = encode(sl)
        kw = {'searchList': [sl]}
        if settings is not None:
            kw['compilerSettings'] = settings
        try:
            row = {'out': str(Template(src, **kw))}
        except Exception as e:
            row = describe(e)
        rows.append(dict(name=name, src=src, searchList=encoded, settings=encode(settings), **row))
    return rows


def compile_():
    rows = []
    for c in json.load(open('compile_cases.json')):
        try:
            code = Template.compile(c['src'], returnAClass=False, compilerSettings=dict(c['settings']))
            row = {'code': STAMP.sub('', code.decode('ascii'))}
        except Exception as e:
            row = describe(e)
        rows.append(dict(c, **row))
    return rows


json.dump(render(), open('render.json', 'w'), indent=0, ensure_ascii=True)
json.dump(compile_(), open('compile.json', 'w'), indent=0, ensure_ascii=True)
