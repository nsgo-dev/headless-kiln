package animcore

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
)

// selectGLTFClip is the clip of a glTF animation track active at at, its local time and its blend weight: the clip covering at, else the last one to end when it holds with no ease-out.
func SelectGLTFClip(clips []cutscene.Clip, at, length time.Duration) (*cutscene.Clip, time.Duration, float64) {
	var lastEnded *cutscene.Clip
	for i := range clips {
		cl := &clips[i]
		start, dur := time.Duration(cl.Start), time.Duration(cl.Duration)
		end := start + dur
		if at < start {
			break
		}
		if at < end || (at == length && end == length) {
			local := at - start
			return cl, local, clipWeight(local, dur, time.Duration(cl.EaseIn), time.Duration(cl.EaseOut), cl.Easing)
		}
		lastEnded = cl
	}
	if lastEnded != nil && lastEnded.Hold != nil && *lastEnded.Hold && lastEnded.EaseOut == 0 {
		return lastEnded, time.Duration(lastEnded.Duration), 1
	}
	return nil, 0, 0
}

func clipWeight(local, dur, easeIn, easeOut time.Duration, easing cutscene.Easing) float64 {
	if dur <= 0 {
		return 1
	}
	w := 1.0
	if easeIn > 0 && local < easeIn {
		w = min(w, easing.At(float64(local)/float64(easeIn)))
	}
	if easeOut > 0 && dur-local < easeOut {
		w = min(w, easing.At(float64(dur-local)/float64(easeOut)))
	}
	return min(max(w, 0), 1)
}

// gltfSampleTime is the clip's time at local: its offset plus local scaled by its speed.
func GltfSampleTime(cl cutscene.Clip, local time.Duration) time.Duration {
	delta := local
	if cl.Speed != nil && *cl.Speed != 1 {
		scaled := float64(local) * float64(*cl.Speed)
		delta = time.Duration(math.Round(min(max(scaled, math.MinInt64), math.MaxInt64)))
	}
	return time.Duration(cl.ClipOffset) + delta
}
