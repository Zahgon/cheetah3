// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/Compiler.py, Cheetah/Template.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// readTemplateFile is how ModuleCompiler reads a template file: open(path,
// 'r').read() without an encoding setting, codecs.open(path, 'r',
// encoding).read() with one.
func readTemplateFile(path, encoding string) string {
	return must(py.ReadTextFile(path, encoding))
}

// osPath is the os.path module.
func osPath() py.Value { return must(py.ImportModule("os.path", "")) }

// fileMtime is os.path.getmtime(path).
func fileMtime(path string) float64 {
	return must(py.ToFloat(call(attr(osPath(), "getmtime"), py.String(path))))
}
