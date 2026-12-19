package animrootmotion

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

// sampleNLAInfluence interpolates keys linearly at t, holding the first and last values outside them.
func sampleNLAInfluence(keys []animcore.NLAInfluenceKey, t float64) float64 {
	f := IKInfluence{Keys: make([]IKInfluenceKey, len(keys))}
	for i, k := range keys {
		f.Keys[i] = IKInfluenceKey(k)
	}
	return f.At(t)
}
