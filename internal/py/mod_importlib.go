// Ported from CPython 3.12 (Lib/importlib/__init__.py) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0
//
// The importlib module: import_module, and invalidate_caches, which has nothing to do here as
// the path finder reads the directories anew on every search.

package py

func init() {
	register("importlib", func(b *builder) {
		b.pyfn("import_module", params([]string{"name", "package"}, None()), func(args []Value, kwargs []Keyword) (Value, error) {
			buf, err := ParseArgs("import_module", []string{"name", "package"}, 1, 2, args, kwargs)
			if err != nil {
				return nil, err
			}
			name, ok := AsString(buf[0])
			if !ok {
				return nil, raise("TypeError", "module name must be str, not %s", TypeName(buf[0]))
			}
			pkg := ""
			if buf[1] != nil && !IsNone(buf[1]) {
				p, ok := AsString(buf[1])
				if !ok && len(name) > 0 && name[0] == '.' {
					return nil, raise("TypeError", "__package__ not set to a string")
				}
				pkg = p
			}
			return ImportModule(name, pkg)
		})
		// The path finder here reads the directories at each import and
		// keeps no cache, so there is nothing to invalidate.
		b.pyfn("invalidate_caches", FuncSpec{}, func(args []Value, kwargs []Keyword) (Value, error) {
			return nil, ArgsNone("invalidate_caches", args, kwargs)
		})
	})
}
