// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Servlet.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

const servletModule = "Cheetah.Servlet"

// serverSidePath is Servlet.serverSidePath: the normalised absolute form of
// path, or of the template's _filePath when path is empty; normpath and
// abspath are the functions to use, os.path's when nil.
func serverSidePath(self, path, normpath, abspath py.Value) py.Value {
	if normpath == nil || py.IsNone(normpath) {
		normpath = attr(osPath(), "normpath")
	}
	if abspath == nil || py.IsNone(abspath) {
		abspath = attr(osPath(), "abspath")
	}
	if truth(path) {
		p := callMethod(path, "replace", py.String(`\`), py.String("/"))
		return call(normpath, call(abspath, p))
	}
	if hasAttr(self, "_filePath") {
		if fp := attr(self, "_filePath"); truth(fp) {
			return call(normpath, call(abspath, fp))
		}
	}
	return py.None()
}

func makeServletClass(c *cheetahClasses) {
	s := newClassNS(servletModule, "Servlet")
	s.set("__doc__", py.String("\n        This class is an abstract baseclass for Cheetah.Template.Template.\n    "))
	for _, name := range []string{"transaction", "application", "request", "session"} {
		s.set(name, py.None())
	}
	s.def(fn{name: "respond", params: []string{"self", "trans"}, defaults: []py.Value{py.None()}},
		func([]py.Value) py.Value {
			raise(py.Raise("NotImplementedError", py.String("couldn't find the template's main method.  If you "+
				"are using #extends\nwithout #implements, try adding '#implements respond' to your template\n"+
				"definition.")))
			return nil
		})
	s.def(fn{name: "sleep", params: []string{"self", "transaction"}}, func(a []py.Value) py.Value {
		must(py.CallSuper(c.servlet, a[0], "sleep", []py.Value{a[1]}, nil))
		for _, name := range []string{"session", "request", "_request", "response", "transaction"} {
			setAttr(a[0], name, py.None())
		}
		return nil
	})
	// Servlet.shutdown has nothing to release (its body is `pass`); Template
	// extends it.
	s.def(fn{name: "shutdown", params: []string{"self"}}, func([]py.Value) py.Value { return nil })
	s.def(fn{name: "serverSidePath", params: []string{"self", "path", "normpath", "abspath"},
		defaults: []py.Value{py.None(), py.None(), py.None()}}, func(a []py.Value) py.Value {
		return serverSidePath(a[0], a[1], a[2], a[3])
	})
	c.servlet = s.build(py.Builtin("object"))
}

func fillServletModule(m py.Value) {
	setAttr(m, "Servlet", classes().servlet)
	setAttr(m, "os", must(py.ImportModule("os", "")))
}
