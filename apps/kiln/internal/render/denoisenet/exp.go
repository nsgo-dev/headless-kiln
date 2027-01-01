package denoisenet

import "math"

// expParts is how many steps a power of two is cut into.
const expParts = 32

// expSteps has 2^(i/expParts).
var expSteps = func() (t [expParts]float64) {
	for i := range t {
		t[i] = math.Exp2(float64(i) / expParts)
	}
	return t
}()

// expBelow is float32(math.Exp(float64(x))) for x up to 0, in half the time.
func expBelow(x float32) float32 {
	if !(x >= -87) {
		// What is not a normal number rounds elsewhere.
		return float32(math.Exp(float64(x)))
	}
	// e^x is 2^(n/expParts) * e^r, where adding round leaves the integer n in the low bits.
	const round = 3 << 51
	v := float64(x)
	n := v*(expParts/math.Ln2) + round
	r := v - (n-round)*(math.Ln2/expParts)
	p := 1 + r*(1+r*(1./2+r*(1./6+r*(1./24+r*(1./120)))))
	i := int64(math.Float64bits(n))
	y := math.Float64bits(expSteps[i&(expParts-1)]*p) + uint64(i>>5)<<52
	// The polynomial is right to about 2^-48, far closer than a float32 needs except where the value lies as near to the middle between two of them as 2^-39.
	if d := y&(1<<29-1) - (1<<28 - 1<<14); d < 1<<15 {
		return float32(math.Exp(v))
	}
	return float32(math.Float64frombits(y))
}
