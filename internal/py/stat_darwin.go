// Ported from CPython 3.12 (Modules/posixmodule.c) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0

//go:build darwin

package py

import "syscall"

// statAtime, statMtime and statCtime are the access, modification and
// status change times of a file's stat record.
func statAtime(st *syscall.Stat_t) syscall.Timespec { return st.Atimespec }
func statMtime(st *syscall.Stat_t) syscall.Timespec { return st.Mtimespec }
func statCtime(st *syscall.Stat_t) syscall.Timespec { return st.Ctimespec }
