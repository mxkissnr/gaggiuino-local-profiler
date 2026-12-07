package system

import "log"

// syncStallCycles is how many sync cycles in a row may end without a
// counter-reset verdict before the machine's sync counts as stalled (#2351):
// the machine no longer serves any shot GLP could compare, so without the
// user nothing would ever be imported again.
const syncStallCycles = 3

// noteResetVerdict records the outcome of one sync cycle's counter-reset
// check for machineID (#2351): decided false counts a cycle without a
// verdict, decided true ends the count. The moment the count reaches
// syncStallCycles is logged once.
func (p *Poller) noteResetVerdict(machineID int64, decided bool) {
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	ms := p.state.machine(machineID)
	if decided {
		ms.syncUndecided = 0
		return
	}
	ms.syncUndecided++
	if ms.syncUndecided == syncStallCycles {
		log.Printf("system: machine %d: sync stalled — no counter-reset verdict for %d cycles in a row, Settings → Machines asks the user", machineID, syncStallCycles)
	}
}
