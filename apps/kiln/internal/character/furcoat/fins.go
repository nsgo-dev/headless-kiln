package furcoat

import (
	"math"
	"os"
	"strconv"
)

func tryNum(name string, d float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil {
		return v
	}
	return d
}

var (
	tryWave = tryNum("KT_WAVE", 1)
	tryLift = tryNum("KT_LIFT", 2)
)

// swell is how far shell k rises or dips at p, from -1 to 1.
func swell(p [3]float64, k int) float64 {
	h := uint64(k)
	for _, v := range p {
		h = mix(h ^ math.Float64bits(v))
	}
	return 2*unitFloat(h) - 1
}
