package furcoat

import (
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
