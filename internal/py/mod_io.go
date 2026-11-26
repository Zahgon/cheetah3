// Ported from CPython 3.12 (Modules/_io/_iomodule.c, Modules/_io/textio.c,
// Modules/_io/bufferedio.c, Modules/_io/stringio.c, Lib/io.py, Lib/codecs.py) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// Files: open() and the file objects it returns (text files decoding with universal newlines,
// binary files), io.StringIO, and ReadTextFile, what open(path).read() and
// codecs.open(path, 'r', encoding).read() give Go code.

package py

import (
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
)

// errIsDir is the error of opening a directory as a file.
var errIsDir = syscall.EISDIR

// defaultEncoding is locale.getpreferredencoding(False) under the UTF-8
// locale CPython runs in: the encoding of text files opened without one.
const defaultEncoding = "utf-8"

// translateNewlines is the universal newlines mode of reading text: "\r\n"
// and "\r" become "\n".
func translateNewlines(s string) string {
	if !strings.Contains(s, "\r") {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// ReadTextFile is open(path, 'r').read() for an empty encoding: the file
// decoded as UTF-8 with universal newlines; otherwise it is
// codecs.open(path, 'r', encoding).read(): the file decoded with that codec
// as its StreamReader does, newlines kept as they are. The errors are
// CPython's: the OSError of opening the file (FileNotFoundError "[Errno 2]
// No such file or directory: 'x'", IsADirectoryError, PermissionError,
// ...), then LookupError for an unknown encoding and UnicodeDecodeError.
func ReadTextFile(path, encoding string) (string, error) {
	ensureInit()
	data, err := readFileBytes(path)
	if err != nil {
		return "", toError(err)
	}
	if encoding == "" {
		text, _, err := Decode(data, defaultEncoding, true)
		if err != nil {
			return "", err
		}
		return translateNewlines(text), nil
	}
	text, _, err := Decode(data, encoding, false)
	return text, err
}

// readFileBytes reads a whole file, with the OSError open() and read()
// raise.
func readFileBytes(path string) ([]byte, error) {
	if strings.ContainsRune(path, 0) {
		return nil, valueErr("embedded null byte")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, osError(err, path)
	}
	st, err := f.Stat()
	if err != nil {
		return nil, closeAfterError(f, osError(err, path))
	}
	if st.IsDir() {
		// CPython's open() refuses a directory after opening it.
		return nil, closeAfterError(f, osError(&os.PathError{Op: "open", Path: path, Err: errIsDir}, path))
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, closeAfterError(f, osError(err, path))
	}
	if err := f.Close(); err != nil {
		return nil, errnoError(err)
	}
	return data, nil
}

// closeAfterError closes f, which open() or a read gives up on because of
// err, and returns err; when closing fails too, it returns the OSError of the
// close with err as its __context__, as CPython's error paths leave them
// (internal_close, then _PyErr_ChainExceptions1).
func closeAfterError(f *os.File, err error) error {
	cerr := f.Close()
	if cerr == nil {
		return err
	}
	closeErr := errnoError(cerr)
	if x, ok := closeErr.(*excV); ok {
		x.context = asExc(err)
	}
	return closeErr
}

// fileState is an open file: the text or binary file object open() makes.
type fileState struct {
	f    *os.File
	name Value
	mode string
	// text files decode with encoding and errors, translating newlines
	// as newline says (nil for universal newlines); reading loads the rest
	// of the file into buf (decoded for a text file) at the first read.
	text     bool
	encoding string
	errors   string
	newline  *string
	reading  bool
	loaded   bool
	buf      string
	pos      int
	closed   bool
}

// errClosed is the ValueError of an operation on a closed file.
func errClosed() error { return raise("ValueError", "I/O operation on closed file.") }

// load reads the rest of the file into the buffer.
func (s *fileState) load() error {
	if s.loaded {
		return nil
	}
	data, err := io.ReadAll(s.f)
	if err != nil {
		return osError(err, s.f.Name())
	}
	s.loaded = true
	if !s.text {
		s.buf = string(data)
		return nil
	}
	text, err := codecsDecode(data, s.encoding, s.errors)
	if err != nil {
		return toError(fromLeaf(err))
	}
	if s.newline == nil {
		text = translateNewlines(text)
	}
	s.buf = text
	return nil
}

// value is a piece of the file's contents as str or bytes.
func (s *fileState) value(piece string) Value {
	if s.text {
		return String(piece)
	}
	return Bytes([]byte(piece))
}

// read is read(size): the rest of the file for a negative size.
func (s *fileState) read(size int) (Value, error) {
	if s.closed {
		return nil, errClosed()
	}
	if !s.reading {
		return nil, unsupportedOperation("not readable")
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	rest := s.buf[s.pos:]
	if s.text {
		rs := []rune(rest)
		if size >= 0 && size < len(rs) {
			rest = string(rs[:size])
		}
	} else if size >= 0 && size < len(rest) {
		rest = rest[:size]
	}
	s.pos += len(rest)
	return s.value(rest), nil
}

// emptyText reports whether v, a line a file or StringIO read, is "" or
// b"": the end of the file.
func emptyText(v Value) bool {
	switch x := unsub(v).(type) {
	case strV:
		return x == ""
	case bytesV:
		return x == ""
	}
	return false
}

// readline is readline(): up to and including the next "\n".
func (s *fileState) readline() (Value, error) {
	if s.closed {
		return nil, errClosed()
	}
	if !s.reading {
		return nil, unsupportedOperation("not readable")
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	rest := s.buf[s.pos:]
	if end := lineEnd(rest, s.text, s.newline); end >= 0 {
		rest = rest[:end]
	}
	s.pos += len(rest)
	return s.value(rest), nil
}

// lineEnd is the length of the first line of text, its end included, -1
// when the text has no line end: "\n" ends a line of a binary file and of a
// text file reading with universal newlines (translated to "\n") or
// newline="\n"; newline="" ends one at "\n", "\r" or "\r\n", and "\r" or
// "\r\n" at that sequence alone.
func lineEnd(text string, isText bool, newline *string) int {
	if !isText || newline == nil || *newline == "\n" {
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			return i + 1
		}
		return -1
	}
	if *newline != "" {
		if i := strings.Index(text, *newline); i >= 0 {
			return i + len(*newline)
		}
		return -1
	}
	i := strings.IndexAny(text, "\r\n")
	switch {
	case i < 0:
		return -1
	case text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n':
		return i + 2
	}
	return i + 1
}

// write is write(data): data encoded for a text file, which returns the
// number of characters written; a binary file returns that of bytes.
func (s *fileState) write(data Value) (Value, error) {
	if s.closed {
		return nil, errClosed()
	}
	if s.reading {
		return nil, unsupportedOperation("not writable")
	}
	var b []byte
	var n int
	if s.text {
		text, ok := unsub(data).(strV)
		if !ok {
			return nil, raise("TypeError", "write() argument must be str, not %s", TypeName(data))
		}
		out := string(text)
		if s.newline != nil && *s.newline != "" && *s.newline != "\n" {
			out = strings.ReplaceAll(out, "\n", *s.newline)
		}
		enc, err := encodeStr(out, s.encoding, s.errors)
		if err != nil {
			return nil, err
		}
		b, n = enc, len([]rune(string(text)))
	} else {
		raw, ok := bytesOf(data)
		if !ok {
			return nil, raise("TypeError", "a bytes-like object is required, not '%s'", TypeName(data))
		}
		b, n = []byte(raw), len(raw)
	}
	if _, err := s.f.Write(b); err != nil {
		return nil, osError(err, s.f.Name())
	}
	return Int(int64(n)), nil
}

// close closes the file; closing it again does nothing.
func (s *fileState) close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	if err := s.f.Close(); err != nil {
		return osError(err, s.f.Name())
	}
	return nil
}

// fileMethods are the methods of the file objects open() makes.
func fileMethods(className string) *methods {
	ms := &methods{}
	state := func(self Value, method string) (*fileState, error) {
		return stateOf[*fileState](self, className, method)
	}
	ms.method("read", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "read")
		if err != nil {
			return nil, err
		}
		buf, err := ParseArgs("read", []string{"size"}, 0, 1, args[1:], kwargs)
		if err != nil {
			return nil, err
		}
		size := -1
		if buf[0] != nil && !IsNone(buf[0]) {
			if size, err = Ssize(buf[0]); err != nil {
				return nil, err
			}
		}
		return s.read(size)
	})
	ms.method("readline", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "readline")
		if err != nil {
			return nil, err
		}
		if err := ArgsNone("readline", args[1:], kwargs); err != nil {
			return nil, err
		}
		return s.readline()
	})
	ms.method("readlines", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "readlines")
		if err != nil {
			return nil, err
		}
		if err := ArgsNone("readlines", args[1:], kwargs); err != nil {
			return nil, err
		}
		var lines []Value
		for {
			line, err := s.readline()
			if err != nil {
				return nil, err
			}
			if emptyText(line) {
				return List(lines...), nil
			}
			lines = append(lines, line)
		}
	})
	ms.method("write", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "write")
		if err != nil {
			return nil, err
		}
		if err := ArgsOne("write", args[1:], kwargs); err != nil {
			return nil, err
		}
		return s.write(args[1])
	})
	ms.method("close", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "close")
		if err != nil {
			return nil, err
		}
		return nil, s.close()
	})
	ms.method("flush", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "flush")
		if err != nil {
			return nil, err
		}
		if s.closed {
			return nil, errClosed()
		}
		return nil, nil
	})
	for _, name := range []string{"readable", "writable"} {
		want := name == "readable"
		ms.method(name, func(args []Value, kwargs []Keyword) (Value, error) {
			s, err := state(args[0], name)
			if err != nil {
				return nil, err
			}
			if s.closed {
				return nil, errClosed()
			}
			return Bool(s.reading == want), nil
		})
	}
	ms.method("__enter__", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "__enter__")
		if err != nil {
			return nil, err
		}
		if s.closed {
			return nil, errClosed()
		}
		return args[0], nil
	})
	ms.method("__exit__", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "__exit__")
		if err != nil {
			return nil, err
		}
		return nil, s.close()
	})
	ms.method("__iter__", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "__iter__")
		if err != nil {
			return nil, err
		}
		if s.closed {
			return nil, errClosed()
		}
		return args[0], nil
	})
	ms.method("__next__", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "__next__")
		if err != nil {
			return nil, err
		}
		line, err := s.readline()
		if err != nil {
			return nil, err
		}
		if emptyText(line) {
			return nil, Raise("StopIteration")
		}
		return line, nil
	})
	ms.property("closed", func(self Value) (Value, error) {
		s, err := state(self, "closed")
		if err != nil {
			return nil, err
		}
		return Bool(s.closed), nil
	})
	ms.property("name", func(self Value) (Value, error) {
		s, err := state(self, "name")
		if err != nil {
			return nil, err
		}
		return s.name, nil
	})
	ms.property("mode", func(self Value) (Value, error) {
		s, err := state(self, "mode")
		if err != nil {
			return nil, err
		}
		return String(s.mode), nil
	})
	ms.method("__repr__", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "__repr__")
		if err != nil {
			return nil, err
		}
		name, err := Repr(s.name)
		if err != nil {
			return nil, err
		}
		if !s.text {
			return String("<_io." + className + " name=" + name + ">"), nil
		}
		return String("<_io.TextIOWrapper name=" + name + " mode=" + strRepr(s.mode) + " encoding=" +
			strRepr(s.encoding) + ">"), nil
	})
	if className == "TextIOWrapper" {
		ms.property("encoding", func(self Value) (Value, error) {
			s, err := state(self, "encoding")
			if err != nil {
				return nil, err
			}
			return String(s.encoding), nil
		})
	}
	return ms
}

// openFile is open(file, mode='r', buffering=-1, encoding=None,
// errors=None, newline=None, ...) for the modes reading or writing a file:
// 'r', 'w', 'a' and 'x', text ('t', the default) or binary ('b'); the
// update modes ('+') are refused as invalid.
func openFile(classes map[string]Value, args []Value, kwargs []Keyword) (Value, error) {
	buf, err := ParseArgs("open", []string{"file", "mode", "buffering", "encoding", "errors", "newline", "closefd",
		"opener"}, 1, 8, args, kwargs)
	if err != nil {
		return nil, err
	}
	mode := "r"
	if buf[1] != nil {
		m, ok := AsString(buf[1])
		if !ok {
			return nil, raise("TypeError", "open() argument 'mode' must be str, not %s", argTypeName(buf[1]))
		}
		mode = m
	}
	kind, text, plus := byte(0), true, false
	seen := map[rune]bool{}
	for _, c := range mode {
		if seen[c] || !strings.ContainsRune("rwaxbt+", c) {
			return nil, raise("ValueError", "invalid mode: '%s'", mode)
		}
		seen[c] = true
		switch c {
		case 'r', 'w', 'a', 'x':
			if kind != 0 {
				return nil, raise("ValueError", "must have exactly one of create/read/write/append mode")
			}
			kind = byte(c)
		case 'b':
			text = false
		case '+':
			plus = true
		}
	}
	if seen['b'] && seen['t'] {
		return nil, raise("ValueError", "can't have text and binary mode at once")
	}
	if kind == 0 {
		return nil, raise("ValueError", "Must have exactly one of create/read/write/append mode and at most one plus")
	}
	if plus {
		return nil, raise("ValueError", "invalid mode: '%s'", mode)
	}
	given := func(i int) bool { return buf[i] != nil && !IsNone(buf[i]) }
	encoding, errorsArg := defaultEncoding, "strict"
	var newline *string
	if !text {
		for i, what := range []string{"an encoding", "an errors", "a newline"} {
			if given(3 + i) {
				return nil, raise("ValueError", "binary mode doesn't take %s argument", what)
			}
		}
	}
	if given(4) {
		e, ok := AsString(buf[4])
		if !ok {
			return nil, raise("TypeError", "open() argument 'errors' must be str or None, not %s", argTypeName(buf[4]))
		}
		errorsArg = e
	}
	if given(5) {
		nl, ok := AsString(buf[5])
		if !ok {
			return nil, raise("TypeError", "open() argument 'newline' must be str or None, not %s", argTypeName(buf[5]))
		}
		switch nl {
		case "", "\n", "\r", "\r\n":
		default:
			r, err := Repr(buf[5])
			if err != nil {
				return nil, err
			}
			return nil, raise("ValueError", "illegal newline value: %s", r)
		}
		newline = &nl
	}
	if given(3) {
		e, ok := AsString(buf[3])
		if !ok {
			return nil, raise("TypeError", "open() argument 'encoding' must be str or None, not %s", argTypeName(buf[3]))
		}
		encoding = e
	}
	p, err := fspath(buf[0])
	if err != nil {
		return nil, toError(err)
	}
	path, err := pathArg("open", p)
	if err != nil {
		return nil, toError(err)
	}
	flags := os.O_RDONLY
	switch kind {
	case 'w':
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	case 'a':
		flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	case 'x':
		flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0o666)
	if err != nil {
		return nil, toError(osError(err, path))
	}
	// fileio_init refuses a directory once it is open, and tolerates an
	// fstat() failure other than EBADF (bpo-25717).
	info, err := f.Stat()
	switch {
	case err != nil && errors.Is(err, syscall.EBADF):
		return nil, toError(closeAfterError(f, osError(err, path)))
	case err == nil && info.IsDir():
		return nil, toError(closeAfterError(f, osError(&os.PathError{Op: "open", Path: path, Err: errIsDir}, path)))
	}
	if text {
		// TextIOWrapper looks the codec up once the file is open; as in
		// CPython, the file just opened is closed again when it fails.
		if _, err := lookupCodec(encoding); err != nil {
			return nil, toError(closeAfterError(f, fromLeaf(err)))
		}
	}
	st := &fileState{f: f, name: p, mode: mode, text: text, encoding: encoding, errors: errorsArg, newline: newline,
		reading: kind == 'r'}
	className := "TextIOWrapper"
	switch {
	case !text && kind == 'r':
		className = "BufferedReader"
	case !text:
		className = "BufferedWriter"
	}
	obj, err := instance(classes[className], st)
	if err != nil {
		return nil, toError(closeAfterError(f, fromGoError(err)))
	}
	return obj, nil
}

// argTypeName is the type of a wrong argument as _PyArg_BadArgument names
// it: "None" for None.
func argTypeName(v Value) string {
	if IsNone(v) {
		return "None"
	}
	return TypeName(v)
}

// stringIOState is an io.StringIO: its text and the position in it, in
// characters.
type stringIOState struct {
	text   []rune
	pos    int
	closed bool
}

func stringIOMethods() *methods {
	ms := &methods{}
	state := func(self Value, method string) (*stringIOState, error) {
		s, err := stateOf[*stringIOState](self, "_io.StringIO", method)
		if err == nil && s.closed {
			// StringIO's message has no full stop, unlike the files'.
			return nil, raise("ValueError", "I/O operation on closed file")
		}
		return s, err
	}
	ms.method("__init__", func(args []Value, kwargs []Keyword) (Value, error) {
		buf, err := ParseArgs("StringIO", []string{"initial_value", "newline"}, 0, 2, args[1:], kwargs)
		if err != nil {
			return nil, err
		}
		s := &stringIOState{}
		if buf[0] != nil && !IsNone(buf[0]) {
			t, ok := AsString(buf[0])
			if !ok {
				return nil, raise("TypeError", "initial_value must be str or None, not %s", TypeName(buf[0]))
			}
			s.text = []rune(t)
		}
		return nil, SetNative(args[0], s)
	})
	ms.method("write", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "write")
		if err != nil {
			return nil, err
		}
		if err := ArgsOne("write", args[1:], kwargs); err != nil {
			return nil, err
		}
		t, ok := AsString(args[1])
		if !ok {
			return nil, raise("TypeError", "string argument expected, got '%s'", TypeName(args[1]))
		}
		rs := []rune(t)
		for len(s.text) < s.pos {
			s.text = append(s.text, 0)
		}
		end := s.pos + len(rs)
		if end > len(s.text) {
			s.text = append(s.text[:s.pos], rs...)
		} else {
			copy(s.text[s.pos:], rs)
		}
		s.pos = end
		return Int(int64(len(rs))), nil
	})
	ms.method("getvalue", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "getvalue")
		if err != nil {
			return nil, err
		}
		return String(string(s.text)), nil
	})
	ms.method("read", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "read")
		if err != nil {
			return nil, err
		}
		buf, err := ParseArgs("read", []string{"size"}, 0, 1, args[1:], kwargs)
		if err != nil {
			return nil, err
		}
		end := len(s.text)
		if buf[0] != nil && !IsNone(buf[0]) {
			n, err := Ssize(buf[0])
			if err != nil {
				return nil, err
			}
			if n >= 0 && s.pos+n < end {
				end = s.pos + n
			}
		}
		if s.pos >= end {
			return String(""), nil
		}
		out := string(s.text[s.pos:end])
		s.pos = end
		return String(out), nil
	})
	ms.method("readline", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "readline")
		if err != nil {
			return nil, err
		}
		if err := ArgsNone("readline", args[1:], kwargs); err != nil {
			return nil, err
		}
		end := s.pos
		for end < len(s.text) {
			end++
			if s.text[end-1] == '\n' {
				break
			}
		}
		if s.pos >= end {
			return String(""), nil
		}
		out := string(s.text[s.pos:end])
		s.pos = end
		return String(out), nil
	})
	ms.method("tell", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "tell")
		if err != nil {
			return nil, err
		}
		return Int(int64(s.pos)), nil
	})
	ms.method("seek", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := state(args[0], "seek")
		if err != nil {
			return nil, err
		}
		if err := CheckPositional("seek", len(args)-1, 1, 2); err != nil {
			return nil, err
		}
		if err := NoKeywords("seek", kwargs); err != nil {
			return nil, err
		}
		pos, err := Ssize(args[1])
		if err != nil {
			return nil, err
		}
		whence := 0
		if len(args) > 2 {
			if whence, err = Ssize(args[2]); err != nil {
				return nil, err
			}
		}
		switch whence {
		case 0:
			if pos < 0 {
				return nil, raise("ValueError", "Negative seek position %d", pos)
			}
			s.pos = pos
		case 1, 2:
			if pos != 0 {
				return nil, raise("OSError", "Can't do nonzero cur-relative seeks")
			}
			if whence == 2 {
				s.pos = len(s.text)
			}
		default:
			return nil, raise("ValueError", "Invalid whence (%d, should be 0, 1 or 2)", whence)
		}
		return Int(int64(s.pos)), nil
	})
	ms.method("close", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := stateOf[*stringIOState](args[0], "_io.StringIO", "close")
		if err != nil {
			return nil, err
		}
		s.closed = true
		return nil, nil
	})
	ms.property("closed", func(self Value) (Value, error) {
		s, err := stateOf[*stringIOState](self, "_io.StringIO", "closed")
		if err != nil {
			return nil, err
		}
		return Bool(s.closed), nil
	})
	ms.method("__enter__", func(args []Value, kwargs []Keyword) (Value, error) {
		if _, err := state(args[0], "__enter__"); err != nil {
			return nil, err
		}
		return args[0], nil
	})
	ms.method("__exit__", func(args []Value, kwargs []Keyword) (Value, error) {
		s, err := stateOf[*stringIOState](args[0], "_io.StringIO", "__exit__")
		if err != nil {
			return nil, err
		}
		s.closed = true
		return nil, nil
	})
	ms.method("__iter__", func(args []Value, kwargs []Keyword) (Value, error) {
		if _, err := state(args[0], "__iter__"); err != nil {
			return nil, err
		}
		return args[0], nil
	})
	ms.method("__next__", func(args []Value, kwargs []Keyword) (Value, error) {
		line, err := CallMethod(args[0], "readline")
		if err != nil {
			return nil, err
		}
		if _, ok := unsub(line).(strV); !ok {
			return nil, raise("OSError", "readline() should have returned a str object, not '%s'", typeName(line))
		}
		if emptyText(line) {
			return nil, Raise("StopIteration")
		}
		return line, nil
	})
	return ms
}

func init() {
	// The builtin open is _io.open.
	builtinsTable["open"] = newBuiltin("open", func(c *callCtx, args []Value, kw *dictV) (Value, error) {
		m, err := importModule("_io")
		if err != nil {
			return nil, err
		}
		open, err := pyGetattr(m, "open")
		if err != nil {
			return nil, err
		}
		return callValue(c, open, args, kw)
	})
	register("_io", func(b *builder) {
		b.set("DEFAULT_BUFFER_SIZE", Int(8192))
		unsupported := b.class("UnsupportedOperation", []Value{classes["OSError"], classes["ValueError"]},
			&methods{})
		// _IOBase is the base of the file classes and of StringIO, which is
		// what isinstance(f, io.IOBase) tests.
		base := []Value{b.cClass("_IOBase", []Value{Builtin("object")}, &methods{})}
		classes := map[string]Value{}
		for _, name := range []string{"TextIOWrapper", "BufferedReader", "BufferedWriter"} {
			classes[name] = b.cClass(name, base, fileMethods(name))
		}
		b.cClass("StringIO", base, stringIOMethods())
		b.fn("open", func(args []Value, kwargs []Keyword) (Value, error) { return openFile(classes, args, kwargs) })
		if b.err == nil {
			ioUnsupported = unsupported
		}
	})
	register("io", func(b *builder) {
		m, err := ImportModule("_io", "")
		if err != nil {
			b.err = err
			return
		}
		for _, name := range []string{"DEFAULT_BUFFER_SIZE", "UnsupportedOperation", "TextIOWrapper", "BufferedReader",
			"BufferedWriter", "StringIO", "open"} {
			v, err := GetAttr(m, name)
			if err != nil {
				b.err = err
				return
			}
			b.set(name, v)
		}
		iobase, err := GetAttr(m, "_IOBase")
		if err != nil {
			b.err = err
			return
		}
		b.set("IOBase", iobase)
		b.set("SEEK_SET", Int(0))
		b.set("SEEK_CUR", Int(1))
		b.set("SEEK_END", Int(2))
		if b.err == nil {
			b.err = SetAttr(ioUnsupported, "__module__", String("io"))
		}
	})
}

// ioUnsupported is io.UnsupportedOperation of the current interpreter.
var ioUnsupported Value

// unsupportedOperation is io.UnsupportedOperation(msg).
func unsupportedOperation(msg string) error {
	e, err := Call(ioUnsupported, []Value{String(msg)}, nil)
	if err != nil {
		return err
	}
	return RaiseValue(e)
}
