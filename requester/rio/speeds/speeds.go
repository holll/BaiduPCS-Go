// Package speeds 速度计算工具包
package speeds

import (
	"sync"
	"sync/atomic"
	"time"
)

type (
	// Speeds 统计速度
	Speeds struct {
		count    atomic.Int64
		interval time.Duration // 刷新周期
		nowTime  time.Time
		once     sync.Once
	}
)

func (sps *Speeds) initOnce() {
	sps.once.Do(func() {
		sps.nowTime = time.Now()
		if sps.interval <= 0 {
			sps.interval = 1 * time.Second
		}
	})
}

// SetInterval 设置刷新周期
func (sps *Speeds) SetInterval(interval time.Duration) {
	if interval <= 0 {
		return
	}
	sps.interval = interval
}

// Add 原子操作, 增加数据量
func (sps *Speeds) Add(count int64) {
	// 初始化
	sps.initOnce()
	sps.count.Add(count)
}

// GetSpeeds 结束统计速度, 并返回速度
func (sps *Speeds) GetSpeeds() (speeds int64) {
	sps.initOnce()

	since := time.Since(sps.nowTime)
	if since <= 0 {
		return 0
	}
	var count int64
	if since >= sps.interval {
		// Take the current interval's count without losing concurrent adds.
		count = sps.count.Swap(0)
		sps.nowTime = time.Now()
	} else {
		count = sps.count.Load()
	}
	return int64(float64(count) * sps.interval.Seconds() / since.Seconds())
}
