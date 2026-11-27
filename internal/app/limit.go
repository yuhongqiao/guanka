package app

import (
	"net/netip"
	"sync"
	"time"
)

type windowLimit struct {
	mu     sync.Mutex
	hits   map[string][]time.Time
	max    int
	window time.Duration
	now    func() time.Time
}

func newWindow(now func() time.Time, max int, window time.Duration) *windowLimit {
	return &windowLimit{hits: map[string][]time.Time{}, max: max, window: window, now: now}
}

func (w *windowLimit) allow(key string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	if len(w.hits) > 256 {
		w.sweep(now)
	}
	cut := now.Add(-w.window)
	kept := w.hits[key][:0]
	for _, at := range w.hits[key] {
		if at.After(cut) {
			kept = append(kept, at)
		}
	}
	if len(kept) == 0 {
		delete(w.hits, key)
	}
	if len(kept) >= w.max {
		w.hits[key] = kept
		return false
	}
	w.hits[key] = append(kept, now)
	return true
}

func (w *windowLimit) sweep(now time.Time) {
	cut := now.Add(-w.window)
	for key, times := range w.hits {
		kept := times[:0]
		for _, at := range times {
			if at.After(cut) {
				kept = append(kept, at)
			}
		}
		if len(kept) == 0 {
			delete(w.hits, key)
			continue
		}
		w.hits[key] = kept
	}
}

// loginLimitKey counts an IPv4 address as itself and an IPv6 address as its /64.
func loginLimitKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "unknown"
	}
	addr = addr.Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}
