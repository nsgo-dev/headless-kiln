package mediatrimsheet

// twrlWrapCell wraps a cell index into [0, cells), so a cellular pattern repeats every cells cells.
func twrlWrapCell(c, cells int) int {
	m := c % cells
	if m < 0 {
		m += cells
	}
	return m
}

// twrlHashCell hashes a cell's coordinates, a seed and a salt into a well-mixed 64-bit value (SplitMix64 finalizer).
func twrlHashCell(cx, cy int, seed int64, salt uint64) uint64 {
	z := uint64(cx)*0x9e3779b97f4a7c15 ^
		uint64(cy)*0xbf58476d1ce4e5b9 ^
		uint64(seed)*0x94d049bb133111eb ^
		salt*0x6a09e667f3bcc908
	z += 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// twrlHashToFloat maps a hash to a float64 in [0, 1) from its top 53 bits.
func twrlHashToFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}
