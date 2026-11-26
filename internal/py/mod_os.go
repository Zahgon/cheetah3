// Ported from CPython 3.12 (Modules/posixmodule.c, Lib/os.py) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// The posix and os modules (the working directory, os.stat, os.fspath, normpath and the path
// constants; os.path is posixpath, in mod_posixpath.go) and the OSError of a failed operation on
// a file.

package py

import (
	"errors"
	iofs "io/fs"
	"math"
	"math/big"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// strerrors are the messages of glibc's strerror for the errno values a
// file operation reports.
var strerrors = map[syscall.Errno]string{
	syscall.EPERM: "Operation not permitted", syscall.ENOENT: "No such file or directory",
	syscall.EIO: "Input/output error", syscall.EBADF: "Bad file descriptor",
	syscall.EACCES: "Permission denied", syscall.EEXIST: "File exists", syscall.ENOTDIR: "Not a directory",
	syscall.EISDIR: "Is a directory", syscall.EINVAL: "Invalid argument", syscall.EMFILE: "Too many open files",
	syscall.ENOSPC: "No space left on device", syscall.EROFS: "Read-only file system",
	syscall.ENAMETOOLONG: "File name too long", syscall.ENOTEMPTY: "Directory not empty",
	syscall.ELOOP: "Too many levels of symbolic links", syscall.EFAULT: "Bad address",
}

// osError is the OSError CPython raises for a failed operation on the file
// filename: the subclass its errno picks (FileNotFoundError,
// IsADirectoryError, PermissionError, ...), whose str() is
// "[Errno N] message: 'filename'".
func osError(err error, filename string) error { return errnoError(err, strV(filename)) }

// errnoError is PyErr_SetFromErrno: OSError(errno, strerror, *extra) for
// the errno of err, as the subclass the errno picks.
func errnoError(err error, extra ...Value) error {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		switch {
		case errors.Is(err, iofs.ErrNotExist):
			errno = syscall.ENOENT
		case errors.Is(err, iofs.ErrPermission):
			errno = syscall.EACCES
		case errors.Is(err, iofs.ErrExist):
			errno = syscall.EEXIST
		default:
			errno = syscall.EIO
		}
	}
	msg, ok := strerrors[errno]
	if !ok {
		msg = "Unknown error " + strconv.Itoa(int(errno))
	}
	e, cerr := constructExc("OSError", append([]Value{mkInt(int64(errno)), strV(msg)}, extra...), nil)
	if cerr != nil {
		return cerr
	}
	return e.(*excV)
}

// fspath is os.fspath(path): a str or bytes as it is, else what the
// object's __fspath__ returns.
func fspath(path Value) (Value, error) {
	switch unsub(path).(type) {
	case strV, bytesV:
		return path, nil
	}
	m, ok := specialOf(path, "__fspath__")
	if !ok {
		return nil, typeErr("expected str, bytes or os.PathLike object, not %s", typeName(path))
	}
	r, err := callValue(nil, m, nil, nil)
	if err != nil {
		return nil, err
	}
	switch unsub(r).(type) {
	case strV, bytesV:
		return r, nil
	}
	return nil, typeErr("expected %s.__fspath__() to return str or bytes, not %s", typeName(path), typeName(r))
}

// pathArg is path_converter: the file name a function of the os module is
// given (a str, bytes or os.PathLike), as Go text.
func pathArg(fn string, path Value) (string, error) {
	p, err := pathConverter(fn, path, false)
	return p.name, err
}

// osPath is a path argument as path_converter converts it: a file name
// (isBytes when it was given as bytes, or by an os.PathLike returning
// bytes) or, where the function accepts one, a file descriptor. obj is the
// str, bytes or integer object it came from, which an OSError names.
type osPath struct {
	obj     Value
	name    string
	isBytes bool
	fd      int
	isFd    bool
}

// pathConverter is path_converter for the argument path of the function fn:
// a str, bytes or os.PathLike, or an integer (an object with __index__)
// when allowFd is set.
func pathConverter(fn string, path Value, allowFd bool) (osPath, error) {
	switch x := unsub(path).(type) {
	case strV:
		return checkNull(fn, osPath{obj: path, name: string(x)})
	case bytesV:
		return checkNull(fn, osPath{obj: path, name: string(x), isBytes: true})
	}
	if allowFd {
		if _, isInt := asInt(path); isInt || hasSpecial(path, "__index__") {
			fd, err := fdConverter(path)
			return osPath{obj: path, fd: fd, isFd: true}, err
		}
	}
	if !hasSpecial(path, "__fspath__") {
		what := "string, bytes or os.PathLike"
		if allowFd {
			what = "string, bytes, os.PathLike or integer"
		}
		return osPath{}, typeErr("%s: path should be %s, not %s", fn, what, typeName(path))
	}
	p, err := fspath(path)
	if err != nil {
		return osPath{}, err
	}
	return pathConverter(fn, p, false)
}

// checkNull refuses a file name with a null character, which the C
// functions taking it cannot represent.
func checkNull(fn string, p osPath) (osPath, error) {
	if strings.ContainsRune(p.name, 0) {
		return osPath{}, valueErr("%s: embedded null character in path", fn)
	}
	return p, nil
}

// hasSpecial reports whether the type of v defines the special method name.
func hasSpecial(v Value, name string) bool {
	_, ok := specialOf(v, name)
	return ok
}

// fdConverter is _fd_converter: the file descriptor an integer stands for,
// which must fit a C int.
func fdConverter(v Value) (int, error) {
	n, err := Index(v)
	if err != nil {
		return 0, fromGoError(err)
	}
	switch {
	case n.Cmp(big.NewInt(math.MaxInt32)) > 0:
		return 0, newPyErr("OverflowError", "fd is greater than maximum")
	case n.Cmp(big.NewInt(math.MinInt32)) < 0:
		return 0, newPyErr("OverflowError", "fd is less than minimum")
	}
	return int(n.Int64()), nil
}

// statResultType is os.stat_result, made on first use.
var statResultType *classV

// statResultClass is os.stat_result.
func statResultClass() *classV {
	if statResultType != nil {
		return statResultType
	}
	// The time items are whole seconds; the attributes of the same names
	// are the times as floats, and the _ns ones in nanoseconds.
	statResultType = newStructSeqClass("os.stat_result", []string{"st_mode", "st_ino", "st_dev", "st_nlink",
		"st_uid", "st_gid", "st_size", "st_atime", "st_mtime", "st_ctime"},
		"st_atime", "st_mtime", "st_ctime", "st_atime_ns", "st_mtime_ns", "st_ctime_ns")
	return statResultType
}

// statResult is os.stat_result of a file's stat record.
func statResult(st *syscall.Stat_t) Value {
	atime, mtime, ctime := statAtime(st), statMtime(st), statCtime(st)
	u := func(n uint64) Value { return mkBig(new(big.Int).SetUint64(n)) }
	seconds := func(t syscall.Timespec) Value {
		return floatV(float64(t.Sec) + float64(float64(t.Nsec)*1e-9))
	}
	ns := func(t syscall.Timespec) Value { return mkInt(t.Sec*1_000_000_000 + t.Nsec) }
	inst := structSeqOf(statResultClass(), []Value{u(uint64(st.Mode)), u(uint64(st.Ino)), u(uint64(st.Dev)),
		u(uint64(st.Nlink)), u(uint64(st.Uid)), u(uint64(st.Gid)), mkInt(st.Size), mkInt(atime.Sec),
		mkInt(mtime.Sec), mkInt(ctime.Sec)}).(*instV)
	inst.native = []Value{seconds(atime), seconds(mtime), seconds(ctime), ns(atime), ns(mtime), ns(ctime)}
	return inst
}

// normpath is _Py_normpath: the path with redundant separators and up-level
// references collapsed: "." for an empty result; a leading "//" (exactly
// two slashes) is kept.
func normpath(p string) string {
	if p == "" {
		return "."
	}
	initial := ""
	switch {
	case strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//"), strings.HasPrefix(p, "///"):
		initial = "/"
	case strings.HasPrefix(p, "//"):
		initial = "//"
	}
	var comps []string
	for _, c := range strings.Split(p, "/") {
		switch {
		case c == "" || c == ".":
		case c != ".." || initial == "" && len(comps) == 0 || len(comps) > 0 && comps[len(comps)-1] == "..":
			comps = append(comps, c)
		case len(comps) > 0:
			comps = comps[:len(comps)-1]
		}
	}
	if out := initial + strings.Join(comps, "/"); out != "" {
		return out
	}
	return "."
}

// workingDir is the working directory as os.getcwd gives it, with its
// OSError (which names no file) when it is gone.
func workingDir() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", errnoError(err)
	}
	return wd, nil
}

// statPath is os.stat(path) (os.lstat when follow is false), fn naming the
// function in its errors: path is a file name or a file descriptor, which
// the OSError of a failure names.
func statPath(fn string, path Value, follow bool) (Value, error) {
	p, err := pathConverter(fn, path, true)
	if err != nil {
		return nil, err
	}
	var st syscall.Stat_t
	switch {
	case p.isFd && p.fd > 0 && !follow:
		return nil, valueErr("%s: cannot use fd and follow_symlinks together", fn)
	case p.isFd && p.fd == -1:
		// -1 is path_t's "no descriptor": CPython then calls stat() with no
		// file name, which fails with EFAULT.
		err = syscall.EFAULT
	case p.isFd:
		err = syscall.Fstat(p.fd, &st)
	case follow:
		err = syscall.Stat(p.name, &st)
	default:
		err = syscall.Lstat(p.name, &st)
	}
	if err != nil {
		return nil, errnoError(err, p.obj)
	}
	return statResult(&st), nil
}

// pathNormpath is posix._path_normpath(path) (os.path.normpath): a str
// or bytes as the path is.
func pathNormpath(path Value) (Value, error) {
	p, err := pathConverter("_path_normpath", path, false)
	if err != nil {
		return nil, err
	}
	if p.isBytes {
		return bytesV(normpath(p.name)), nil
	}
	return strV(normpath(p.name)), nil
}

// WorkingDir is os.getcwd(): the working directory, or the OSError CPython
// raises when it is gone.
func WorkingDir() (string, error) {
	wd, err := workingDir()
	return wd, toError(err)
}

// getcwd is os.getcwd, as str or as bytes.
func getcwd(name string, asBytes bool) fn {
	return func(args []Value, kwargs []Keyword) (Value, error) {
		if err := ArgsNone("posix."+name, args, kwargs); err != nil {
			return nil, err
		}
		wd, err := workingDir()
		if err != nil {
			return nil, err
		}
		if asBytes {
			return Bytes([]byte(wd)), nil
		}
		return String(wd), nil
	}
}

func init() {
	// The os module is the posix module and the path constants.
	register("posix", func(b *builder) {
		b.fn("getcwd", getcwd("getcwd", false))
		b.fn("getcwdb", getcwd("getcwdb", true))
		b.fn("fspath", func(args []Value, kwargs []Keyword) (Value, error) {
			buf, err := ParseArgs("fspath", []string{"path"}, 1, 1, args, kwargs)
			if err != nil {
				return nil, err
			}
			r, err := fspath(buf[0])
			return r, toError(err)
		})
		b.fn("stat", func(args []Value, kwargs []Keyword) (Value, error) {
			buf, err := ParseArgs("stat", []string{"path", "dir_fd", "follow_symlinks"}, 1, 1, args, kwargs)
			if err != nil {
				return nil, err
			}
			if buf[1] != nil && !IsNone(buf[1]) {
				// CPython built without fstatat refuses dir_fd with this
				// error (dir_fd_unavailable); so does this build, which has
				// no portable fstatat in Go's standard library.
				return nil, raise("NotImplementedError", "dir_fd unavailable on this platform")
			}
			follow := true
			if buf[2] != nil {
				if follow, err = Truth(buf[2]); err != nil {
					return nil, err
				}
			}
			st, err := statPath("stat", buf[0], follow)
			return st, toError(err)
		})
		b.fn("_path_normpath", func(args []Value, kwargs []Keyword) (Value, error) {
			buf, err := ParseArgs("_path_normpath", []string{"path"}, 1, 1, args, kwargs)
			if err != nil {
				return nil, err
			}
			r, err := pathNormpath(buf[0])
			return r, toError(err)
		})
		b.set("stat_result", statResultClass())
		b.set("error", classes["OSError"])
	})
	register("os", func(b *builder) {
		posix, err := ImportModule("posix", "")
		if err != nil {
			b.err = err
			return
		}
		for _, name := range []string{"getcwd", "getcwdb", "fspath", "stat", "stat_result", "error"} {
			v, err := GetAttr(posix, name)
			if err != nil {
				b.err = err
				return
			}
			b.set(name, v)
		}
		b.set("name", String("posix"))
		b.set("sep", String("/"))
		b.set("altsep", None())
		b.set("curdir", String("."))
		b.set("pardir", String(".."))
		b.set("extsep", String("."))
		b.set("pathsep", String(":"))
		b.set("linesep", String("\n"))
		b.set("defpath", String("/bin:/usr/bin"))
		b.set("devnull", String("/dev/null"))
		if b.err != nil {
			return
		}
		path, err := ImportModule("posixpath", "")
		if err != nil {
			b.err = err
			return
		}
		b.set("path", path)
		// os.py makes os.path importable as a submodule of os.
		b.err = SetItem(Modules(), String("os.path"), path)
	})
}
