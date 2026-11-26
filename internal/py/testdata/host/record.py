# Records what CPython does with each case of the cases files given (default: the *.jsonl beside
# this script) and rewrites them with the outcome under "expect".  A case is {"id", "src",
# "files", "bfiles"} (bfiles in hex): the files are laid out in a fresh /tmp/cheetah/run, the first directory of
# sys.path, and src runs there as __main__ from /tmp/cheetah/run/main.py, with hostlib.py (the
# Python twin of the module host_test.go defines in Go) importable.  The outcome is what the
# program printed and, for an exception that escaped it, its class and str(), the (file,
# function, line) entries of its traceback in /tmp/cheetah/run, the classes of __cause__ and
# __context__, and for a SyntaxError its message and position.  Each case runs in its own
# process.  Run with the CPython the package follows (3.12).
import json
import os
import shutil
import subprocess
import sys

RUN = '/tmp/cheetah/run'
HERE = os.path.dirname(os.path.abspath(__file__))


def child(case_path, out_path):
    with open(case_path, encoding='utf-8') as f:
        case = json.load(f)
    sys.path[0] = RUN
    sys.path.append(HERE)
    os.chdir(RUN)
    res = {}
    try:
        exec(compile(case['src'], RUN + '/main.py', 'exec'), {'__name__': '__main__', '__file__': RUN + '/main.py'})
    except BaseException as e:  # noqa: BLE001
        try:
            text = str(e)
        except Exception as x:  # noqa: BLE001
            text = '<str failed: %s>' % type(x).__name__
        res['exc'] = [type(e).__name__, text]
        tb, t = [], e.__traceback__
        while t is not None:
            co = t.tb_frame.f_code
            if co.co_filename.startswith(RUN + '/'):
                tb.append([co.co_filename, co.co_name, t.tb_lineno or 0])
            t = t.tb_next
        res['tb'] = tb
        if e.__cause__ is not None:
            res['cause'] = type(e.__cause__).__name__
        if e.__context__ is not None:
            res['context'] = type(e.__context__).__name__
        if isinstance(e, SyntaxError):
            res['syn'] = [e.msg, e.lineno, e.offset]
    sys.stdout.flush()
    with open(out_path, 'w', encoding='utf-8') as f:
        json.dump(res, f)


def lay_out(files, bfiles):
    shutil.rmtree('/tmp/cheetah', ignore_errors=True)
    os.makedirs(RUN)
    for name, data in list(files.items()) + [(n, bytes.fromhex(h)) for n, h in bfiles.items()]:
        path = os.path.join(RUN, name)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        if isinstance(data, str):
            data = data.encode('utf-8')
        with open(path, 'wb') as f:
            f.write(data)


def main(path):
    with open(path, encoding='utf-8') as f:
        cases = [json.loads(line) for line in f]
    tmp = '/tmp/host-record'
    os.makedirs(tmp, exist_ok=True)
    for c in cases:
        lay_out(c.get('files', {}), c.get('bfiles', {}))
        with open(tmp + '/case.json', 'w', encoding='utf-8') as f:
            json.dump(c, f)
        p = subprocess.run([sys.executable, os.path.abspath(__file__), '--child', tmp + '/case.json', tmp + '/out.json'],
                           capture_output=True, timeout=60, env={'PYTHONHASHSEED': '0', 'PYTHONDONTWRITEBYTECODE': '1'})
        with open(tmp + '/out.json', encoding='utf-8') as f:
            res = json.load(f)
        os.remove(tmp + '/out.json')
        res['out'] = p.stdout.decode('utf-8', 'surrogateescape')
        c['expect'] = res
    with open(path, 'w', encoding='utf-8') as f:
        for c in cases:
            f.write(json.dumps(c, ensure_ascii=False) + '\n')


if __name__ == '__main__':
    if sys.argv[1:2] == ['--child']:
        child(sys.argv[2], sys.argv[3])
    else:
        import glob
        for path in sys.argv[1:] or sorted(glob.glob(os.path.join(HERE, '*.jsonl'))):
            main(path)
