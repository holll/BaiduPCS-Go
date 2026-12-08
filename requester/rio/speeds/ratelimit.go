package speeds

import (
	"sync"
	"time"
)

// RateLimit throttles data over fixed time intervals.
type RateLimit struct {
	// MaxRate must be configured before the first use. Non-positive values disable throttling.
	MaxRate int64

	mu       sync.Mutex
	count    int64
	interval time.Duration
	ticker   *time.Ticker
	next     chan struct{}
	done     chan struct{}
	stopped  bool
}

func NewRateLimit(maxRate int64) *RateLimit {
	return &RateLimit{MaxRate: maxRate}
}

func (rl *RateLimit) SetInterval(i time.Duration) {
	if i <= 0 {
		i = time.Second
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.interval = i
	if rl.ticker != nil && !rl.stopped {
		rl.ticker.Reset(i)
	}
}

// Stop releases any blocked callers and permanently disables throttling.
func (rl *RateLimit) Stop() {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if rl.stopped {
		return
	}
	rl.stopped = true
	if rl.ticker != nil {
		rl.ticker.Stop()
		close(rl.done)
	}
}

// start starts the refill loop. The caller must hold rl.mu.
func (rl *RateLimit) start() {
	if rl.interval <= 0 {
		rl.interval = time.Second
	}
	rl.ticker = time.NewTicker(rl.interval)
	rl.next = make(chan struct{})
	rl.done = make(chan struct{})
	go rl.refill(rl.ticker.C, rl.done)
}

func (rl *RateLimit) refill(ticks <-chan time.Time, done <-chan struct{}) {
	for {
		select {
		case <-ticks:
			rl.mu.Lock()
			if rl.stopped {
				rl.mu.Unlock()
				return
			}
			rl.count = 0
			close(rl.next)
			rl.next = make(chan struct{})
			rl.mu.Unlock()
		case <-done:
			return
		}
	}
}

func (rl *RateLimit) Add(count int64) {
	for {
		rl.mu.Lock()
		if rl.stopped || rl.MaxRate <= 0 {
			rl.mu.Unlock()
			return
		}
		if rl.ticker == nil {
			rl.start()
		}
		if rl.count < rl.MaxRate {
			rl.count += count
			rl.mu.Unlock()
			return
		}
		next, done := rl.next, rl.done
		rl.mu.Unlock()
		select {
		case <-next:
		case <-done:
			return
		}
	}
}
