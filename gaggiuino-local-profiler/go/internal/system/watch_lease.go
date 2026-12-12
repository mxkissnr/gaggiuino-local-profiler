package system

import (
	"sync"
	"time"
)

// restWatchLease is how long one REST read of a non-default machine's live
// data or preheat status keeps that machine polled (#2253). The Live tab
// falls back to polling those routes every second when its SSE connection
// fails, so a lease that runs out means nobody is looking any more. A var so
// tests can shorten it.
var restWatchLease = 10 * time.Second

// watchLeaseStore holds the REST watch leases (#2253): machine id -> the time
// the lease runs out. An entry exists while a lease is held and its expiry
// timer is pending. Its own lock, like preheatHistoryStore: no access here
// needs Poller.state or a RuntimeState.
type watchLeaseStore struct {
	mu    sync.Mutex
	until map[int64]time.Time
}

// leaseWatch renews t's REST watch lease (#2253): while it is held,
// reconcileOtherPolling treats the machine as watched, exactly like an open
// api/events?machineId connection. The default machine is always polled and
// takes no lease. Only the first request of a lease re-evaluates polling;
// renewals just move the expiry.
func (p *Poller) leaseWatch(t liveTarget) {
	if t.isDefault || t.id == 0 {
		return
	}
	p.leases.mu.Lock()
	if p.leases.until == nil {
		p.leases.until = map[int64]time.Time{}
	}
	_, held := p.leases.until[t.id]
	p.leases.until[t.id] = time.Now().Add(restWatchLease)
	p.leases.mu.Unlock()
	if held {
		return
	}
	id := t.id
	time.AfterFunc(restWatchLease, func() { p.expireWatchLease(id) })
	p.reconcileOtherPolling()
}

// expireWatchLease runs when machine id's lease timer fires: a renewed lease
// waits for its new expiry, a lapsed one is dropped and polling re-evaluated,
// which stops the machine's loop unless something else still needs it.
func (p *Poller) expireWatchLease(id int64) {
	p.leases.mu.Lock()
	if left := time.Until(p.leases.until[id]); left > 0 {
		p.leases.mu.Unlock()
		time.AfterFunc(left, func() { p.expireWatchLease(id) })
		return
	}
	delete(p.leases.until, id)
	p.leases.mu.Unlock()
	p.reconcileOtherPolling()
}

// leasedMachines returns the machine ids with a REST watch lease that has not
// run out (#2253).
func (p *Poller) leasedMachines() map[int64]bool {
	p.leases.mu.Lock()
	defer p.leases.mu.Unlock()
	out := map[int64]bool{}
	now := time.Now()
	for id, until := range p.leases.until {
		if now.Before(until) {
			out[id] = true
		}
	}
	return out
}
