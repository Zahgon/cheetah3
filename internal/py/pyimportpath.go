// Ported from CPython 3.12 (Lib/importlib/_bootstrap_external.py) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// Modules written in Python: the path finder looking for name.py, packages (name/__init__.py)
// and namespace packages in the directories of sys.path or of a package's __path__, modules
// whose source Go code registers with RegisterSource, and the source loader running them.

package py

import (
	"errors"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
)

// sourceLoaderV is a SourceFileLoader: the loader of a module written in
// Python, found as a file or registered with RegisterSource.
type sourceLoaderV struct {
	name, path string
}

var sourceLoaderClass = &classV{name: "SourceFileLoader", module: "_frozen_importlib_external", base: objectClass}

func init() {
	classes["SourceFileLoader"] = sourceLoaderClass
}

func (*sourceLoaderV) pyType() string { return "SourceFileLoader" }

func (l *sourceLoaderV) repr(*reprState) (string, error) {
	return "<_frozen_importlib_external.SourceFileLoader object at " + objAddr(l) + ">", nil
}

func (l *sourceLoaderV) getAttr(name string) (Value, error) {
	switch name {
	case "name":
		return strV(l.name), nil
	case "path":
		return strV(l.path), nil
	}
	return nil, nil
}

// namespaceLoaderV is the NamespaceLoader of a namespace package.
type namespaceLoaderV struct {
	path *listV
}

func (*namespaceLoaderV) pyType() string { return "NamespaceLoader" }

func (l *namespaceLoaderV) repr(*reprState) (string, error) {
	return "<_frozen_importlib_external.NamespaceLoader object at " + objAddr(l) + ">", nil
}

// registeredSources holds the modules RegisterSource made importable: their
// file names and source text.
var registeredSources = map[string]registeredSource{}

type registeredSource struct {
	filename, source string
}

// RegisterSource makes a module written in Python importable under name
// without a file: its first import runs source as the code of the file
// filename (its __file__, the name its tracebacks and SyntaxErrors give),
// as if that file were found on sys.path. Registering a name again replaces
// its source for later first imports. A dotted name is a submodule of a
// package that must be importable itself.
func RegisterSource(name, filename, source string) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registeredSources[name] = registeredSource{filename: filename, source: source}
}

func registeredSourceOf(name string) (registeredSource, bool) {
	registryMu.Lock()
	defer registryMu.Unlock()
	s, ok := registeredSources[name]
	return s, ok
}

// cachedPath is importlib.util.cache_from_source: the byte-code file
// CPython 3.12 would write for a source file.
func cachedPath(path string) string {
	dir, base := filepath.Split(path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	return dir + "__pycache__/" + base + ".cpython-312.pyc"
}

// sourceSpec is spec_from_file_location for a source file; pkgDir is the
// directory of a package (its __path__), "" for a plain module.
func sourceSpec(name, path, pkgDir string) *moduleSpecV {
	spec := &moduleSpecV{name: name, loader: &sourceLoaderV{name: name, path: path}, origin: path,
		cached: cachedPath(path)}
	if pkgDir != "" {
		spec.searchLocations = newList([]Value{strV(pkgDir)})
	}
	return spec
}

// pathEntries are the directories a module is looked for in: sys.path for
// a top-level module, the package's __path__ for a submodule.
func pathEntries(path Value) ([]string, error) {
	if path == nil {
		p, ok := interp.sys.dict.getStr("path")
		if !ok {
			return nil, newPyErr("ImportError", "sys.path must be a list of directory names")
		}
		path = p
	}
	items, err := toSlice(path)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		// PathFinder skips the entries that are not str (or bytes).
		if s, ok := unsub(it).(strV); ok {
			out = append(out, string(s))
		}
	}
	return out, nil
}

// isFile and isDir are importlib's _path_isfile and _path_isdir: whether
// path is a regular file or a directory, false when it cannot be stat'ed
// (_path_is_mode_type's `except OSError: return False`; every error os.Stat
// returns is an OSError there).
func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// findPathSpec is PathFinder.find_spec: the module name.py or the package
// name/__init__.py in the first directory of path having one, else a
// namespace package made of the directories named after the module; nil
// when there is neither.
func findPathSpec(fullname string, path Value) (*moduleSpecV, error) {
	entries, err := pathEntries(path)
	if err != nil {
		return nil, err
	}
	tail := fullname[strings.LastIndexByte(fullname, '.')+1:]
	var portions []Value
	for _, entry := range entries {
		dir := entry
		if dir == "" {
			wd, err := os.Getwd()
			if err != nil {
				// PathFinder._path_importer_cache skips the '' entry when
				// the working directory is gone (`except
				// FileNotFoundError: return None`); other errors raise.
				if errors.Is(err, iofs.ErrNotExist) {
					continue
				}
				return nil, errnoError(err)
			}
			dir = wd
		}
		base := filepath.Join(dir, tail)
		namespace := false
		if isDir(base) {
			if init := filepath.Join(base, "__init__.py"); isFile(init) {
				return sourceSpec(fullname, init, base), nil
			}
			namespace = true
		}
		if file := base + ".py"; isFile(file) {
			return sourceSpec(fullname, file, ""), nil
		}
		if namespace {
			portions = append(portions, strV(base))
		}
	}
	if len(portions) == 0 {
		return nil, nil
	}
	return &moduleSpecV{name: fullname, loader: none, searchLocations: newList(portions)}, nil
}

// runSourceModule is SourceLoader.exec_module: the module's source compiled
// with its file name and run in its namespace.
func runSourceModule(spec *moduleSpecV, m *moduleV) error {
	l := spec.loader.(*sourceLoaderV)
	var src string
	if r, ok := registeredSourceOf(spec.name); ok && r.filename == l.path {
		src = r.source
	} else {
		data, err := os.ReadFile(l.path)
		if err != nil {
			return osError(err, l.path)
		}
		src = string(data)
	}
	code, err := compileSource(bytesV(src), l.path, "exec")
	if err != nil {
		return err
	}
	_, err = runCode("exec", code, m.dict, m.dict, false)
	return err
}
