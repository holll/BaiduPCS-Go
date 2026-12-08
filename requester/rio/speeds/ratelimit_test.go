package speeds_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/qjfoidnh/BaiduPCS-Go/requester/rio/speeds"
)

func TestRateLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := speeds.NewRateLimit(100)
		defer r.Stop()
		r.Add(101) // One write may cross the limit, but the next must wait.
		done := make(chan struct{})
		go func() {
			r.Add(100)
			close(done)
		}()
		synctest.Wait()
		mustBlock(t, done)
		r.SetInterval(2 * time.Second)
		synctest.Sleep(time.Second)
		mustBlock(t, done)
		synctest.Sleep(2 * time.Second)
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("blocked Add was not released on refill")
		}

		r.Add(101)
		done = make(chan struct{})
		go func() {
			r.Add(1)
			close(done)
		}()
		synctest.Wait()
		mustBlock(t, done)
		r.Stop()
		r.Stop()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("blocked Add was not released on Stop")
		}
	})
}

func mustBlock(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
		t.Fatal("Add returned before its quota was refilled")
	default:
	}
}
