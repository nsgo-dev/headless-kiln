package furcoat

import (
	"math"
	"os"
	"strconv"
)

// trial is a number of the trial from the environment.
func trial(name string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil {
		return v
	}
	return def
}

var (
	trialGuard = trial("KT_GUARD", 0)  // share of guard hairs
	trialWool  = trial("KT_WOOL", .78) // height of the undercoat's hairs beside them
	trialDark  = trial("KT_DARK", .45) // how much darker a guard hair is
	trialBand  = trial("KT_BAND", 0)   // strength of the bands along a hair
	trialTone  = trial("KT_TONE", 0)   // spread of the tone from hair to hair
	trialLean  = trial("KT_LEAN", 1)   // how much flatter the fur lies
	trialThin  = trial("KT_THIN", 1)   // width of a hair in its cell
)

// banded is the brightness of a hair at height h: a dark root, a pale band and a dark tip.
func banded(h float64) float64 {
	bump := math.Exp(-math.Pow((h-.58)/.24, 2))
	return 1 - trialBand*(1-bump)
}
