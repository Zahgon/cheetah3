// Ported from CPython 3.12 (Lib/posixpath.py, Lib/genericpath.py) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// os.path as CPython has it on POSIX systems: the posixpath module and the genericpath functions
// it re-exports. CPython writes both in Python; their functions are Python functions here too
// (type function, __module__ the module that defines them), with the same results and errors:
// a str or bytes argument gives a result of its type, an os.PathLike is replaced by what its
// __fspath__ returns, and mixing str and bytes, or another type, raises the TypeError CPython's
// raises.

package py

import "strings"

// genericpathAll and posixpathAll are the __all__ of the two modules.
var (
	genericpathAll = []string{"commonprefix", "exists", "getatime", "getctime", "getmtime", "getsize", "isdir",
		"isfile", "samefile", "samestat"}
	posixpathAll = []string{"normcase", "isabs", "join", "splitdrive", "splitroot", "split", "splitext",
		"basename", "dirname", "commonprefix", "getsize", "getmtime", "getatime", "getctime", "exists", "isdir",
		"isfile", "samefile", "samestat", "curdir", "pardir", "sep", "pathsep", "defpath", "altsep", "extsep",
		"devnull", "normpath", "abspath"}
)

// pathText is a path given to an os.path function after os.fspath: the
// object (a str or bytes, possibly of a subclass), its text, and whether it
// is bytes.
type pathText struct {
	obj     Value
	s       string
	isBytes bool
}

// fsPathText is os.fspath(v) as a pathText.
func fsPathText(v Value) (pathText, error) {
	p, err := fspath(v)
	if err != nil {
		return pathText{}, err
	}
	switch x := unsub(p).(type) {
	case strV:
		return pathText{obj: p, s: string(x)}, nil
	case bytesV:
		return pathText{obj: p, s: string(x), isBytes: true}, nil
	}
	return pathText{}, typeErr("expected str, bytes or os.PathLike object, not %s", typeName(p))
}

// of is a new str or bytes, the type of p, holding s: what slicing or
// concatenating p gives (an exact str or bytes even for a subclass).
func (p pathText) of(s string) Value {
	if p.isBytes {
		return bytesV(s)
	}
	return strV(s)
}

// tailStart is p.rfind('/') + 1: where the final component of the path p
// starts.
func tailStart(p string) int { return strings.LastIndexByte(p, '/') + 1 }

// basename is posixpath.basename of a path's text: the part after its last
// '/'.
func basename(p string) string { return p[tailStart(p):] }

// headOf is the directory part of split(): p[:i] without its trailing
// slashes, unless it is nothing but slashes.
func headOf(head string) string {
	end := len(head)
	for end > 0 && head[end-1] == '/' {
		end--
	}
	if end == 0 {
		return head
	}
	return head[:end]
}

// checkArgTypes is genericpath._check_arg_types: the TypeError for an
// argument that is neither str nor bytes, or for a mix of the two, raised
// `from None` while err is being handled; nil when the arguments are fine.
func checkArgTypes(funcname string, err error, args ...Value) error {
	hasStr, hasBytes := false, false
	var bad *excV
	for _, a := range args {
		switch unsub(a).(type) {
		case strV:
			hasStr = true
		case bytesV:
			hasBytes = true
		default:
			bad = typeErr("%s() argument must be str, bytes, or os.PathLike object, not %s", funcname,
				strRepr(classOf(a).name))
		}
		if bad != nil {
			break
		}
	}
	if bad == nil && hasStr && hasBytes {
		bad = typeErr("Can't mix strings and bytes in path components")
	}
	if bad == nil {
		return nil
	}
	bad.context, bad.cause, bad.suppressContext = asExc(err), nil, true
	return bad
}

// startswithMismatch is the TypeError of str.startswith or bytes.startswith
// given a prefix of the other type, which posixpath.join meets for mixed
// arguments.
func startswithMismatch(selfBytes bool) error {
	if selfBytes {
		return typeErr("startswith first arg must be bytes or a tuple of bytes, not str")
	}
	return typeErr("startswith first arg must be str or a tuple of str, not bytes")
}

// pathJoin is posixpath.join(a, *p).
func pathJoin(args []Value) (Value, error) {
	a, err := fsPathText(args[0])
	if err != nil {
		return nil, err
	}
	path, cur := a.obj, a.s
	for _, raw := range args[1:] {
		b, err := fsPathText(raw)
		if err == nil && b.isBytes != a.isBytes {
			err = startswithMismatch(b.isBytes)
		}
		if err != nil {
			// join's `except (TypeError, AttributeError, BytesWarning)`
			// names the offending argument, or raises the error again.
			if !isExc(err, "TypeError", "AttributeError") {
				return nil, err
			}
			if cerr := checkArgTypes("join", err, append([]Value{a.obj}, args[1:]...)...); cerr != nil {
				return nil, cerr
			}
			return nil, err
		}
		switch {
		case len(b.s) > 0 && b.s[0] == '/':
			path, cur = b.obj, b.s
		case cur == "" || cur[len(cur)-1] == '/':
			cur += b.s
			path = a.of(cur)
		default:
			cur += "/" + b.s
			path = a.of(cur)
		}
	}
	return path, nil
}

// pathSplitext is genericpath._splitext(p, '/', None, '.'): the extension is
// everything from the last dot of the final component, unless the
// component is nothing but dots up to it.
func pathSplitext(p pathText) Value {
	sepIndex := tailStart(p.s) - 1
	dotIndex := strings.LastIndexByte(p.s, '.')
	if dotIndex > sepIndex {
		for i := sepIndex + 1; i < dotIndex; i++ {
			if p.s[i] != '.' {
				return newTuple([]Value{p.of(p.s[:dotIndex]), p.of(p.s[dotIndex:])})
			}
		}
	}
	return newTuple([]Value{p.obj, p.of("")})
}

// pathAbspath is posixpath.abspath(path): path joined to the working
// directory when it is relative, then normpath.
func pathAbspath(v Value) (Value, error) {
	p, err := fsPathText(v)
	if err != nil {
		return nil, err
	}
	if p.s == "" || p.s[0] != '/' {
		cwd, err := workingDir()
		if err != nil {
			return nil, err
		}
		if cwd == "" || cwd[len(cwd)-1] != '/' {
			cwd += "/"
		}
		p.obj = p.of(cwd + p.s)
	}
	return pathNormpath(p.obj)
}

// pathCommonprefix is genericpath.commonprefix(m): the longest common
// leading part of the paths (or sequences) in m, found between min(m) and
// max(m).
func pathCommonprefix(m Value) (Value, error) {
	nonEmpty, err := truthy(m)
	if err != nil {
		return nil, err
	}
	if !nonEmpty {
		return strV(""), nil
	}
	first, err := pyGetitem(m, mkInt(0))
	if err != nil {
		return nil, err
	}
	seq, err := IsInstance(first, newTuple([]Value{Builtin("list"), Builtin("tuple")}))
	if err != nil {
		return nil, fromGoError(err)
	}
	if !seq {
		items, err := toSlice(m)
		if err != nil {
			return nil, err
		}
		paths := make([]Value, len(items))
		for i, it := range items {
			if paths[i], err = fspath(it); err != nil {
				return nil, err
			}
		}
		m = newTuple(paths)
	}
	s1, err := Call(Builtin("min"), []Value{m}, nil)
	if err != nil {
		return nil, fromGoError(err)
	}
	s2, err := Call(Builtin("max"), []Value{m}, nil)
	if err != nil {
		return nil, fromGoError(err)
	}
	cs, err := toSlice(s1)
	if err != nil {
		return nil, err
	}
	for i, c := range cs {
		other, err := pyGetitem(s2, mkInt(int64(i)))
		if err != nil {
			return nil, err
		}
		differ, err := pyCompare("!=", c, other)
		if err != nil {
			return nil, err
		}
		if differ {
			return pyGetitem(s1, &sliceV{start: none, stop: mkInt(int64(i)), step: none})
		}
	}
	return s1, nil
}

// pathSamestat is genericpath.samestat(s1, s2):
// `s1.st_ino == s2.st_ino and s1.st_dev == s2.st_dev`.
func pathSamestat(s1, s2 Value) (Value, error) {
	var r Value
	for _, field := range []string{"st_ino", "st_dev"} {
		a, err := pyGetattr(s1, field)
		if err != nil {
			return nil, err
		}
		b, err := pyGetattr(s2, field)
		if err != nil {
			return nil, err
		}
		if r, err = compareOp("Eq", a, b); err != nil {
			return nil, err
		}
		t, err := truthy(r)
		if err != nil {
			return nil, err
		}
		if !t {
			return r, nil
		}
	}
	return r, nil
}

// statExists is the try/except of genericpath's exists, isfile and isdir:
// os.stat(path), with ok false where it raises OSError or ValueError (a
// missing file, a name with a null character); other errors propagate.
func statExists(path Value) (st Value, ok bool, err error) {
	st, err = statPath("stat", path, true)
	if err != nil {
		if isExc(err, "OSError", "ValueError") {
			return nil, false, nil
		}
		return nil, false, err
	}
	return st, true, nil
}

// statFileType is os.stat(path).st_mode & 0o170000 == fileType, False when
// the stat fails (genericpath's isfile and isdir).
func statFileType(path Value, fileType uint64) (Value, error) {
	st, ok, err := statExists(path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return pyBool(false), nil
	}
	mode, err := pyGetattr(st, "st_mode")
	if err != nil {
		return nil, err
	}
	n, err := Index(mode)
	if err != nil {
		return nil, fromGoError(err)
	}
	return pyBool(n.Uint64()&0o170000 == fileType), nil
}

// statField is os.stat(filename).<field>: getsize and the get*time
// functions.
func statField(field string) fn {
	return func(args []Value, _ []Keyword) (Value, error) {
		st, err := statPath("stat", args[0], true)
		if err != nil {
			return nil, err
		}
		return pyGetattr(st, field)
	}
}

// pathFn is a posixpath function of one path argument p (os.fspath'd).
func pathFn(f func(p pathText) Value) fn {
	return func(args []Value, _ []Keyword) (Value, error) {
		p, err := fsPathText(args[0])
		if err != nil {
			return nil, err
		}
		return f(p), nil
	}
}

func init() {
	register("genericpath", func(b *builder) {
		b.set("os", mustImport(b, "os"))
		b.set("__all__", strList(genericpathAll))
		b.pyfn("exists", params([]string{"path"}), func(args []Value, _ []Keyword) (Value, error) {
			_, ok, err := statExists(args[0])
			return pyBool(ok), err
		})
		b.pyfn("isfile", params([]string{"path"}), func(args []Value, _ []Keyword) (Value, error) {
			return statFileType(args[0], 0o100000)
		})
		b.pyfn("isdir", params([]string{"s"}), func(args []Value, _ []Keyword) (Value, error) {
			return statFileType(args[0], 0o040000)
		})
		b.pyfn("getsize", params([]string{"filename"}), statField("st_size"))
		b.pyfn("getmtime", params([]string{"filename"}), statField("st_mtime"))
		b.pyfn("getatime", params([]string{"filename"}), statField("st_atime"))
		b.pyfn("getctime", params([]string{"filename"}), statField("st_ctime"))
		b.pyfn("commonprefix", params([]string{"m"}), func(args []Value, _ []Keyword) (Value, error) {
			return pathCommonprefix(args[0])
		})
		b.pyfn("samestat", params([]string{"s1", "s2"}), func(args []Value, _ []Keyword) (Value, error) {
			return pathSamestat(args[0], args[1])
		})
		b.pyfn("samefile", params([]string{"f1", "f2"}), func(args []Value, _ []Keyword) (Value, error) {
			s1, err := statPath("stat", args[0], true)
			if err != nil {
				return nil, err
			}
			s2, err := statPath("stat", args[1], true)
			if err != nil {
				return nil, err
			}
			return pathSamestat(s1, s2)
		})
	})
	register("posixpath", func(b *builder) {
		for _, c := range [][2]string{{"curdir", "."}, {"pardir", ".."}, {"extsep", "."}, {"sep", "/"},
			{"pathsep", ":"}, {"defpath", "/bin:/usr/bin"}, {"devnull", "/dev/null"}} {
			b.set(c[0], strV(c[1]))
		}
		b.set("altsep", none)
		b.set("os", mustImport(b, "os"))
		generic := mustImport(b, "genericpath")
		b.set("genericpath", generic)
		for _, name := range genericpathAll {
			if b.err == nil {
				v, err := pyGetattr(generic, name)
				b.err = err
				b.set(name, v)
			}
		}
		b.set("__all__", strList(posixpathAll))
		b.pyfn("normcase", params([]string{"s"}), func(args []Value, _ []Keyword) (Value, error) {
			return fspath(args[0])
		})
		b.pyfn("isabs", params([]string{"s"}), pathFn(func(p pathText) Value {
			return pyBool(len(p.s) > 0 && p.s[0] == '/')
		}))
		b.pyfn("join", FuncSpec{Params: []string{"a"}, VarArgs: "p"}, func(args []Value, _ []Keyword) (Value, error) {
			return pathJoin(args)
		})
		b.pyfn("split", params([]string{"p"}), pathFn(func(p pathText) Value {
			i := tailStart(p.s)
			return newTuple([]Value{p.of(headOf(p.s[:i])), p.of(p.s[i:])})
		}))
		b.pyfn("splitext", params([]string{"p"}), pathFn(pathSplitext))
		b.pyfn("splitdrive", params([]string{"p"}), pathFn(func(p pathText) Value {
			return newTuple([]Value{p.of(""), p.obj})
		}))
		b.pyfn("splitroot", params([]string{"p"}), pathFn(func(p pathText) Value {
			empty := p.of("")
			switch {
			case len(p.s) == 0 || p.s[0] != '/':
				return newTuple([]Value{empty, empty, p.obj})
			case len(p.s) == 1 || p.s[1] != '/' || len(p.s) > 2 && p.s[2] == '/':
				return newTuple([]Value{empty, p.of("/"), p.of(p.s[1:])})
			}
			return newTuple([]Value{empty, p.of(p.s[:2]), p.of(p.s[2:])})
		}))
		b.pyfn("basename", params([]string{"p"}), pathFn(func(p pathText) Value {
			return p.of(basename(p.s))
		}))
		b.pyfn("dirname", params([]string{"p"}), pathFn(func(p pathText) Value {
			return p.of(headOf(p.s[:tailStart(p.s)]))
		}))
		// posixpath imports normpath from posix (`from posix import
		// _path_normpath as normpath`), so it is a builtin function.
		posix := mustImport(b, "posix")
		if b.err == nil {
			normpath, err := pyGetattr(posix, "_path_normpath")
			b.err = err
			b.set("normpath", normpath)
		}
		b.pyfn("abspath", params([]string{"path"}), func(args []Value, _ []Keyword) (Value, error) {
			return pathAbspath(args[0])
		})
	})
}

// mustImport is the module name for a module's import statement, the
// error kept in b.
func mustImport(b *builder, name string) Value {
	if b.err != nil {
		return none
	}
	m, err := ImportModule(name, "")
	if err != nil {
		b.err = err
		return none
	}
	return m
}
