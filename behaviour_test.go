// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Tests) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"errors"
	"strings"
	"testing"
)

// behaviourCase is a template rendered with its own modules: the Python
// modules (name, source) AddModule registers, the template modules (name,
// source) AddTemplateModule compiles, the search list and error catcher
// given as "module.attribute" names, and either the output (str() of the
// template) or the class and str() of the error that building or rendering
// it raises.
type behaviourCase struct {
	name         string
	modules      [][2]string
	templates    [][2]string
	searchList   []string
	errorCatcher string
	src          string
	out          string
	err, msg     string
}

// moduleAttr is the value a "module.attribute" name refers to.
func moduleAttr(t *testing.T, ref string) Value {
	t.Helper()
	i := strings.LastIndexByte(ref, '.')
	if i < 0 {
		t.Fatalf("%q is not a module.attribute name", ref)
	}
	mod, err := Import(ref[:i])
	if err != nil {
		t.Fatal(err)
	}
	v, err := Attr(mod, ref[i+1:])
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// TestBehaviour renders the templates of behaviourCases: NameMapper lookup
// and autocalling, filters, error catchers, inheritance, #include, #set
// scoping, the Template Lock and the reports of ParseErrors.
func TestBehaviour(t *testing.T) {
	for _, c := range behaviourCases {
		t.Run(c.name, func(t *testing.T) {
			for _, m := range c.modules {
				if err := AddModule(m[0], m[1]); err != nil {
					t.Fatal(err)
				}
			}
			for _, m := range c.templates {
				if err := AddTemplateModule(m[0], m[1], nil); err != nil {
					t.Fatal(err)
				}
			}
			var opts Options
			for _, ref := range c.searchList {
				opts.SearchList = append(opts.SearchList, moduleAttr(t, ref))
			}
			if c.errorCatcher != "" {
				opts.ErrorCatcher = moduleAttr(t, c.errorCatcher)
			}
			tpl, err := NewTemplate(c.src, opts)
			var out string
			if err == nil {
				out, err = tpl.Render()
			}
			if c.err == "" {
				if err != nil {
					t.Fatalf("error %v, want output %q", err, c.out)
				}
				if out != c.out {
					t.Errorf("output\n%s\nwant\n%s", out, c.out)
				}
				return
			}
			var e *Error
			switch {
			case !errors.As(err, &e):
				t.Errorf("error %v (output %q), want %s: %s", err, out, c.err, c.msg)
			case e.Class != c.err || e.Message != c.msg:
				t.Errorf("error %s:\n%s\nwant %s:\n%s", e.Class, e.Message, c.err, c.msg)
			}
		})
	}
}
