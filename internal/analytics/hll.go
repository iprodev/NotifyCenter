package analytics

import (
	"errors"
	"math"
	"math/bits"
)

// hllP is the precision: 2^12 registers, about 1.6% error, 4 KB a sketch.
const (
	hllP = 12
	hllM = 1 << hllP
)

// HLL is a HyperLogLog sketch that estimates how many distinct values were
// added. Sketches of single days merge into the count for a period without
// keeping a list of visitors.
type HLL struct{ reg [hllM]uint8 }

// Add adds a 64-bit hash of a value.
func (h *HLL) Add(x uint64) {
	idx := x >> (64 - hllP)
	rank := uint8(bits.LeadingZeros64(x<<hllP|1<<(hllP-1)) + 1)
	if rank > h.reg[idx] {
		h.reg[idx] = rank
	}
}

// Merge adds every value of o.
func (h *HLL) Merge(o *HLL) {
	for i, v := range o.reg {
		if v > h.reg[i] {
			h.reg[i] = v
		}
	}
}

// Count estimates the number of distinct values.
func (h *HLL) Count() int {
	sum, zeros := 0.0, 0
	for _, v := range h.reg {
		sum += 1 / float64(uint64(1)<<v)
		if v == 0 {
			zeros++
		}
	}
	m := float64(hllM)
	est := 0.7213 / (1 + 1.079/m) * m * m / sum
	if est <= 2.5*m && zeros > 0 {
		est = m * math.Log(m/float64(zeros)) // linear counting for small sets
	}
	return int(est + 0.5)
}

// MarshalBinary returns the registers.
func (h *HLL) MarshalBinary() []byte { return append([]byte(nil), h.reg[:]...) }

// UnmarshalHLL reads registers made by MarshalBinary. Empty data is an
// empty sketch.
func UnmarshalHLL(b []byte) (*HLL, error) {
	h := &HLL{}
	if len(b) == 0 {
		return h, nil
	}
	if len(b) != hllM {
		return nil, errors.New("analytics: bad sketch size")
	}
	copy(h.reg[:], b)
	return h, nil
}
