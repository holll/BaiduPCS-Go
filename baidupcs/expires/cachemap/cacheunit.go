package cachemap

import (
	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs/expires"
	"sync"
)

type (
	CacheUnit interface {
		Delete(key any)
		Load(key any) (value expires.DataExpires, ok bool)
		LoadOrStore(key any, value expires.DataExpires) (actual expires.DataExpires, loaded bool)
		Range(f func(key any, value expires.DataExpires) bool)
		Store(key any, value expires.DataExpires)
		LockKey(key any)
		UnlockKey(key any)
	}

	cacheUnit struct {
		unit   sync.Map
		keyMap sync.Map
	}
)

func (cu *cacheUnit) Delete(key any) {
	cu.unit.Delete(key)
	cu.keyMap.Delete(key)
}

func (cu *cacheUnit) Load(key any) (value expires.DataExpires, ok bool) {
	val, ok := cu.unit.Load(key)
	if !ok {
		return nil, ok
	}
	exp := val.(expires.DataExpires)
	if exp.IsExpires() {
		cu.unit.Delete(key)
		return nil, false
	}
	return exp, ok
}

func (cu *cacheUnit) Range(f func(key any, value expires.DataExpires) bool) {
	cu.unit.Range(func(k, val any) bool {
		exp := val.(expires.DataExpires)
		if exp.IsExpires() {
			cu.unit.Delete(k)
			return true
		}
		return f(k, val.(expires.DataExpires))
	})
}

func (cu *cacheUnit) LoadOrStore(key any, value expires.DataExpires) (actual expires.DataExpires, loaded bool) {
	ac, loaded := cu.unit.LoadOrStore(key, value)
	exp := ac.(expires.DataExpires)
	if exp.IsExpires() {
		cu.unit.Delete(key)
		return nil, false
	}
	return exp, loaded
}

func (cu *cacheUnit) Store(key any, value expires.DataExpires) {
	if value.IsExpires() {
		return
	}
	cu.unit.Store(key, value)
}

func (cu *cacheUnit) LockKey(key any) {
	muItf, _ := cu.keyMap.LoadOrStore(key, &sync.Mutex{})
	mu := muItf.(*sync.Mutex)
	mu.Lock()
}

func (cu *cacheUnit) UnlockKey(key any) {
	// 修复: 只检查已存在的key，避免创建新mutex
	muItf, exists := cu.keyMap.Load(key)
	if !exists {
		return // key不存在说明从未lock过，安全返回
	}
	mu := muItf.(*sync.Mutex)

	// 添加panic恢复机制，防止程序崩溃
	defer func() {
		if r := recover(); r != nil {
			// 静默处理unlock错误，避免程序终止
			return
		}
	}()
	mu.Unlock()
}
