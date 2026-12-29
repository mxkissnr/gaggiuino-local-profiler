package analytics

import (
	"slices"
	"sync"
)

// samplesCache keeps the samples of every machine from the last pass and the
// database version they belong to (#2655). The mutex is held during the pass,
// so several requests at once cause one pass.
type samplesCache struct {
	version   func() (int64, error)
	mu        sync.Mutex
	versionID int64
	valid     bool
	samples   []Sample
}

// WithCache adds the data_version source: while the version it reports stays
// the same, Samples returns the samples of the last pass without reading the
// shots again. Without one every call runs a pass.
func (s *Service) WithCache(version func() (int64, error)) *Service {
	s.cache = &samplesCache{version: version}
	return s
}

// samples returns the cached samples of machineID (0 = every machine),
// running the pass when the version changed or no cached set exists. The
// version is read before the pass and the samples stored under it, so a
// write during the pass costs one more pass and never serves old data.
func (c *samplesCache) samples(pass func() ([]Sample, error), machineID int64) ([]Sample, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	version, err := c.version()
	if err != nil {
		return pass()
	}
	if c.valid && c.versionID == version {
		return forMachine(c.samples, machineID), nil
	}
	all, err := pass()
	if err != nil {
		return nil, err
	}
	c.samples = all
	c.versionID = version
	c.valid = true
	return forMachine(all, machineID), nil
}

// forMachine returns machineID's samples (0 = every machine) as a fresh
// slice, so sorting the result in place cannot change the cached one.
func forMachine(samples []Sample, machineID int64) []Sample {
	if machineID == 0 {
		return slices.Clone(samples)
	}
	out := make([]Sample, 0, len(samples))
	for _, sample := range samples {
		if sample.MachineID == machineID {
			out = append(out, sample)
		}
	}
	return out
}
