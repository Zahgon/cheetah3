// Copyright (c) 2001-2026 The Cheetah Development Team
// (LICENSE in the Cheetah3 repository).
// Ported from Python (Cheetah/CacheRegion.py, Cheetah/CacheStore.py) to Go, 2026-11-26.
// SPDX-License-Identifier: MIT

package cheetah

import (
	"crypto/md5"
	"encoding/hex"
	"time"

	"github.com/CheetahTemplate3/cheetah-go/internal/py"
)

const (
	cacheRegionModule = "Cheetah.CacheRegion"
	cacheStoreModule  = "Cheetah.CacheStore"
)

func pyNow() py.Value { return py.Float(float64(time.Now().UnixNano()) / 1e9) }

// hashKey is CacheRegion._hashKey: the md5 hex digest of the key, a str
// being encoded as UTF-8.
func hashKey(key py.Value) string {
	data, ok := py.AsBytes(key)
	if !ok {
		data = []byte(str(key))
	}
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func makeCacheClasses(c *cheetahClasses) {
	c.cacheStoreError = exceptionClass(cacheStoreModule, "Error", py.Builtin("Exception"))
	abstract := newClassNS(cacheStoreModule, "AbstractCacheStore")
	notImpl := func(name string, params ...string) {
		abstract.def(fn{name: name, params: append([]string{"self"}, params...)}, func([]py.Value) py.Value {
			raise(py.Raise("NotImplementedError"))
			return nil
		})
	}
	for _, name := range []string{"set", "add", "replace"} {
		abstract.def(fn{name: name, params: []string{"self", "key", "val", "time"}, defaults: []py.Value{py.None()}},
			func([]py.Value) py.Value {
				raise(py.Raise("NotImplementedError"))
				return nil
			})
	}
	notImpl("delete", "key")
	notImpl("get", "key")
	c.abstractCacheStore = abstract.build(py.Builtin("object"))

	mem := newClassNS(cacheStoreModule, "MemoryCacheStore")
	data := func(self py.Value) py.Value { return attr(self, "_data") }
	setSpec := func(name string) fn {
		return fn{name: name, params: []string{"self", "key", "val", "time"}, defaults: []py.Value{py.Int(0)}}
	}
	mem.def(fn{name: "__init__", params: []string{"self"}}, func(a []py.Value) py.Value {
		setAttr(a[0], "_data", py.EmptyDict())
		return nil
	})
	mem.def(setSpec("set"), func(a []py.Value) py.Value {
		check(py.SetItem(data(a[0]), a[1], py.Tuple(a[2], a[3])))
		return nil
	})
	mem.def(setSpec("add"), func(a []py.Value) py.Value {
		if must(py.Contains(data(a[0]), a[1])) {
			raise(newCheetahError(c.cacheStoreError, py.String("a value for key "+repr(a[1])+" is already in the cache")))
		}
		check(py.SetItem(data(a[0]), a[1], py.Tuple(a[2], a[3])))
		return nil
	})
	mem.def(setSpec("replace"), func(a []py.Value) py.Value {
		if !must(py.Contains(data(a[0]), a[1])) {
			raise(newCheetahError(c.cacheStoreError, py.String("a value for key "+repr(a[1])+" is not in the cache")))
		}
		check(py.SetItem(data(a[0]), a[1], py.Tuple(a[2], a[3])))
		return nil
	})
	mem.def(fn{name: "delete", params: []string{"self", "key"}}, func(a []py.Value) py.Value {
		check(py.DelItem(data(a[0]), a[1]))
		return nil
	})
	mem.def(fn{name: "get", params: []string{"self", "key"}}, func(a []py.Value) py.Value {
		entry := must(py.Unpack(must(py.GetItem(data(a[0]), a[1])), 2))
		if truth(entry[1]) && must(py.Compare(">", pyNow(), entry[1])) {
			check(py.DelItem(data(a[0]), a[1]))
			raise(py.Raise("KeyError", a[1]))
		}
		return entry[0]
	})
	mem.def(fn{name: "clear", params: []string{"self"}}, func(a []py.Value) py.Value {
		return callMethod(data(a[0]), "clear")
	})
	c.memoryCacheStore = mem.build(c.abstractCacheStore)

	item := newClassNS(cacheRegionModule, "CacheItem")
	item.def(fn{name: "__init__", params: []string{"self", "cacheItemID", "cacheStore"}}, func(a []py.Value) py.Value {
		setAttr(a[0], "_cacheItemID", a[1])
		setAttr(a[0], "_cacheStore", a[2])
		setAttr(a[0], "_refreshTime", py.None())
		setAttr(a[0], "_expiryTime", py.Int(0))
		return nil
	})
	item.def(fn{name: "hasExpired", params: []string{"self"}}, func(a []py.Value) py.Value {
		exp := attr(a[0], "_expiryTime")
		if !truth(exp) {
			return exp
		}
		return py.Bool(must(py.Compare(">", pyNow(), exp)))
	})
	item.def(fn{name: "setExpiryTime", params: []string{"self", "time"}}, func(a []py.Value) py.Value {
		setAttr(a[0], "_expiryTime", a[1])
		return nil
	})
	item.def(fn{name: "getExpiryTime", params: []string{"self"}}, func(a []py.Value) py.Value {
		return attr(a[0], "_expiryTime")
	})
	item.def(fn{name: "setData", params: []string{"self", "data"}}, func(a []py.Value) py.Value {
		setAttr(a[0], "_refreshTime", pyNow())
		callMethod(attr(a[0], "_cacheStore"), "set", attr(a[0], "_cacheItemID"), a[1], attr(a[0], "_expiryTime"))
		return nil
	})
	item.def(fn{name: "getRefreshTime", params: []string{"self"}}, func(a []py.Value) py.Value {
		return attr(a[0], "_refreshTime")
	})
	item.def(fn{name: "getData", params: []string{"self"}}, func(a []py.Value) py.Value {
		if !truth(attr(a[0], "_refreshTime")) {
			raise(assertErr())
		}
		return callMethod(attr(a[0], "_cacheStore"), "get", attr(a[0], "_cacheItemID"))
	})
	item.def(fn{name: "renderOutput", params: []string{"self"}}, func(a []py.Value) py.Value {
		if v := callMethod(a[0], "getData"); truth(v) {
			return v
		}
		return py.String("")
	})
	item.def(fn{name: "clear", params: []string{"self"}}, func(a []py.Value) py.Value {
		callMethod(attr(a[0], "_cacheStore"), "delete", attr(a[0], "_cacheItemID"))
		setAttr(a[0], "_refreshTime", py.None())
		return nil
	})
	c.cacheItem = item.build(py.Builtin("object"))

	wrapper := newClassNS(cacheRegionModule, "_CacheDataStoreWrapper")
	wrapper.def(fn{name: "__init__", params: []string{"self", "dataStore", "keyPrefix"}}, func(a []py.Value) py.Value {
		setAttr(a[0], "_dataStore", a[1])
		setAttr(a[0], "_keyPrefix", a[2])
		return nil
	})
	prefixed := func(self, key py.Value) py.Value { return must(py.BinaryOp("Add", attr(self, "_keyPrefix"), key)) }
	wrapper.def(fn{name: "get", params: []string{"self", "key"}}, func(a []py.Value) py.Value {
		return callMethod(attr(a[0], "_dataStore"), "get", prefixed(a[0], a[1]))
	})
	wrapper.def(fn{name: "delete", params: []string{"self", "key"}}, func(a []py.Value) py.Value {
		callMethod(attr(a[0], "_dataStore"), "delete", prefixed(a[0], a[1]))
		return nil
	})
	wrapper.def(fn{name: "set", params: []string{"self", "key", "val", "time"}, defaults: []py.Value{py.Int(0)}},
		func(a []py.Value) py.Value {
			callKw(attr(attr(a[0], "_dataStore"), "set"), []py.Value{prefixed(a[0], a[1]), a[2]},
				py.Keyword{Name: "time", Value: a[3]})
			return nil
		})
	c.cacheDataStoreWrapper = wrapper.build(py.Builtin("object"))

	region := newClassNS(cacheRegionModule, "CacheRegion")
	region.set("_cacheItemClass", c.cacheItem)
	region.def(fn{name: "__init__", params: []string{"self", "regionID", "templateCacheIdPrefix", "cacheStore"},
		defaults: []py.Value{py.String(""), py.None()}}, func(a []py.Value) py.Value {
		self := a[0]
		setAttr(self, "_isNew", py.Bool(true))
		setAttr(self, "_regionID", a[1])
		setAttr(self, "_templateCacheIdPrefix", a[2])
		store := a[3]
		if !truth(store) {
			store = call(c.memoryCacheStore)
		}
		setAttr(self, "_cacheStore", store)
		prefix := must(py.BinaryOp("Add", must(py.BinaryOp("Add", must(py.BinaryOp("Add", a[2], py.String(":"))),
			a[1])), py.String(":")))
		setAttr(self, "_wrappedCacheDataStore", callKw(c.cacheDataStoreWrapper, []py.Value{store},
			py.Keyword{Name: "keyPrefix", Value: prefix}))
		setAttr(self, "_cacheItems", py.EmptyDict())
		return nil
	})
	region.def(fn{name: "isNew", params: []string{"self"}}, func(a []py.Value) py.Value { return attr(a[0], "_isNew") })
	region.def(fn{name: "clear", params: []string{"self"}}, func(a []py.Value) py.Value {
		items := attr(a[0], "_cacheItems")
		for _, id := range must(py.ToList(callMethod(items, "keys"))) {
			callMethod(must(py.GetItem(items, id)), "clear")
			check(py.DelItem(items, id))
		}
		return nil
	})
	region.def(fn{name: "getCacheItem", params: []string{"self", "cacheItemID"}}, func(a []py.Value) py.Value {
		self := a[0]
		id := py.String(hashKey(a[1]))
		items := attr(self, "_cacheItems")
		if !must(py.Contains(items, id)) {
			it := callKw(attr(self, "_cacheItemClass"), nil, py.Keyword{Name: "cacheItemID", Value: id},
				py.Keyword{Name: "cacheStore", Value: attr(self, "_wrappedCacheDataStore")})
			check(py.SetItem(items, id, it))
			setAttr(self, "_isNew", py.Bool(false))
		}
		return must(py.GetItem(items, id))
	})
	c.cacheRegion = region.build(py.Builtin("object"))
}

func fillCacheRegionModule(m py.Value) {
	c := classes()
	setAttr(m, "CacheItem", c.cacheItem)
	setAttr(m, "_CacheDataStoreWrapper", c.cacheDataStoreWrapper)
	setAttr(m, "CacheRegion", c.cacheRegion)
	setAttr(m, "CacheStore", must(py.ImportModule(cacheStoreModule, "")))
}

func fillCacheStoreModule(m py.Value) {
	c := classes()
	setAttr(m, "Error", c.cacheStoreError)
	setAttr(m, "AbstractCacheStore", c.abstractCacheStore)
	setAttr(m, "MemoryCacheStore", c.memoryCacheStore)
}
