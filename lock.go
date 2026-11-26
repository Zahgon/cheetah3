// Ported from CPython 3.12 (Modules/_threadmodule.c) to Go, 2026-11-26.
// Copyright 2001 Python Software Foundation.
// SPDX-License-Identifier: PSF-2.0

package cheetah

import (
	"math"
	"time"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

// threadLock is the state of a Cheetah.Template.Lock, which is
// threading.Lock: a channel that holds a token while the lock is held.
type threadLock struct{ held chan struct{} }

// lockState is the lock of self, made unlocked on first use.
func lockState(self py.Value) *threadLock {
	if l, ok := py.Native(self).(*threadLock); ok {
		return l
	}
	l := &threadLock{held: make(chan struct{}, 1)}
	check(py.SetNative(self, l))
	return l
}

// acquire is lock.acquire(blocking, timeout): whether the lock was taken,
// waiting for it at most timeout seconds (-1: as long as it takes) when
// blocking, not at all otherwise.
func (l *threadLock) acquire(blocking bool, timeout float64) bool {
	switch {
	case !blocking || timeout == 0:
		select {
		case l.held <- struct{}{}:
			return true
		default:
			return false
		}
	case timeout < 0:
		l.held <- struct{}{}
		return true
	}
	t := time.NewTimer(time.Duration(float64(timeout * float64(time.Second))))
	defer t.Stop()
	select {
	case l.held <- struct{}{}:
		return true
	case <-t.C:
		return false
	}
}

// release is lock.release(), with the RuntimeError of a lock that is not
// held.
func (l *threadLock) release() {
	select {
	case <-l.held:
	default:
		raise(pyErr("RuntimeError", "release unlocked lock"))
	}
}

// lockTimeout checks acquire's arguments as lock_PyThread_acquire_lock
// does: the timeout in seconds, 0 for a non-blocking call.
func lockTimeout(blocking bool, timeoutArg py.Value) float64 {
	timeout := must(py.ToFloat(timeoutArg))
	switch {
	case !blocking && timeout != -1:
		raise(pyErr("ValueError", "can't specify a timeout for a non-blocking call"))
	case timeout < 0 && timeout != -1:
		raise(pyErr("ValueError", "timeout value must be a non-negative number"))
	case timeout > float64(math.MaxInt64)/float64(time.Second):
		raise(pyErr("OverflowError", "timeout value is too large"))
	}
	if !blocking {
		return 0
	}
	return timeout
}

// makeLockClass is Cheetah.Template.Lock, threading.Lock as Template.py
// imports it: acquire, release, locked and the context manager methods.
func makeLockClass() py.Value {
	lock := newClassNS(templateModule, "Lock")
	lock.def(fn{name: "acquire", params: []string{"self", "blocking", "timeout"},
		defaults: []py.Value{py.Bool(true), py.Int(-1)}}, func(a []py.Value) py.Value {
		blocking := truth(a[1])
		return py.Bool(lockState(a[0]).acquire(blocking, lockTimeout(blocking, a[2])))
	})
	lock.def(fn{name: "release", params: []string{"self"}}, func(a []py.Value) py.Value {
		lockState(a[0]).release()
		return nil
	})
	lock.def(fn{name: "locked", params: []string{"self"}}, func(a []py.Value) py.Value {
		return py.Bool(len(lockState(a[0]).held) == 1)
	})
	lock.def(fn{name: "__enter__", params: []string{"self"}}, func(a []py.Value) py.Value {
		return py.Bool(lockState(a[0]).acquire(true, -1))
	})
	lock.def(fn{name: "__exit__", params: []string{"self"}, varArgs: "args"}, func(a []py.Value) py.Value {
		lockState(a[0]).release()
		return nil
	})
	return lock.build(py.Builtin("object"))
}
