package animclipedit

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type curvePlayback struct {
	source string
	loop   bool
	speed  float32
}

// RestoreCurves runs after spring and expression baking, which both require the regular sample grid. Keep their computed channels authoritative.
func (r curvePlayback) RestoreCurves(out *scenecore4.GLBNodeAnimation, doc *gltf.Document, springs, expressions bool) {
	if r.source == "" || len(out.Times) == 0 {
		return
	}
	duration := out.Times[len(out.Times)-1]
	end := duration * r.speed
	if !(end > 0 && r.speed > 0) || math.IsInf(float64(end), 0) {
		return
	}
	for _, a := range doc.Animations {
		if a.Name != r.source {
			continue
		}
		for _, ch := range a.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 || (ch.Path == gltf.PathWeights && expressions) || (ch.Path != gltf.PathWeights && springs) {
				continue
			}
			c := scenecore2.GLBNodeChannel{Node: ch.TargetNode, Path: string(ch.Path), Interpolation: string(ch.Interpolation)}
			switch ch.Interpolation {
			case gltf.InterpolationStep:
				if !copySteps(&c, ch, end, a.Duration, r.loop) {
					continue
				}
			case gltf.InterpolationLinear:
				if r.loop && end >= a.Duration || !cropInto(&c, ch, end) {
					continue
				}
			case gltf.InterpolationCubicSpline:
				if r.loop && end > a.Duration || !copyCubic(&c, ch, end, r.speed) {
					continue
				}
				if r.loop && end == a.Duration {
					w, n := ch.Stride, len(c.Values)
					if !slices.Equal(c.Values[w:2*w], c.Values[n-2*w:n-w]) {
						continue
					}
				}
			default:
				continue
			}
			if !retimeKeys(c.Times, r.speed, duration) {
				continue
			}
			idx := slices.IndexFunc(out.Channels, func(x scenecore2.GLBNodeChannel) bool { return x.Node == c.Node && x.Path == c.Path })
			if idx < 0 {
				out.Channels = append(out.Channels, c)
			} else {
				out.Channels[idx] = c
			}
		}
		return
	}
}

// Include a final key even for a cut hold so the animation retains its requested duration. At a loop boundary the first key wins.
func copySteps(dst *scenecore2.GLBNodeChannel, ch gltf.AnimationChannel, end, duration float32, loop bool) bool {
	if len(ch.Values) != len(ch.Times)*ch.Stride {
		return false
	}
	periods := 1
	if loop && duration > 0 {
		// Very short cycles can expand into millions of keys. Fall back to the sampled channel when the expanded data would exceed the bake budget.
		n := math.Floor(float64(end)/float64(duration)) + 1
		if n*float64(len(ch.Values)) > 1<<24 {
			return false
		}
		periods = int(n)
		if float32(periods)*duration <= end {
			periods++
		}
	}
	for cycle := range periods {
		base := float32(cycle) * duration
		for i, t := range ch.Times {
			at := base + t
			if cycle == 0 && i+1 < len(ch.Times) && ch.Times[i+1] <= 0 {
				continue
			}
			if i == 0 || at <= 0 {
				at = base
			}
			if at > end || cycle+1 < periods && at >= float32(cycle+1)*duration {
				break
			}
			if n := len(dst.Times); n > 0 && at <= dst.Times[n-1] {
				return false
			}
			dst.Times = append(dst.Times, at)
			dst.Values = append(dst.Values, ch.Values[i*ch.Stride:(i+1)*ch.Stride]...)
		}
	}
	if dst.Times[len(dst.Times)-1] < end {
		dst.Times = append(dst.Times, end)
		dst.Values = append(dst.Values, dst.Values[len(dst.Values)-ch.Stride:]...)
	}
	return true
}

// Convert source times only after clipping. If float32 cannot distinguish adjacent keys, keep the regular bake.
func retimeKeys(times []float32, speed, duration float32) bool {
	for i, t := range times {
		times[i] = t / speed
		if i == len(times)-1 {
			times[i] = duration
		}
		if i > 0 && !(times[i] > times[i-1]) {
			return false
		}
	}
	return true
}

// cropInto keeps ch's own keys up to end, with sharp changes of direction between bake frames.
func cropInto(dst *scenecore2.GLBNodeChannel, ch gltf.AnimationChannel, end float32) (ok bool) {
	dst.Times, dst.Values, ok = animslice.CropCurve(ch, 0, end)
	return ok
}

func copyCubic(dst *scenecore2.GLBNodeChannel, ch gltf.AnimationChannel, end, speed float32) bool {
	if !cropInto(dst, ch, end) {
		return false
	}
	// glTF tangents are derivatives per second. The new clip traverses speed source seconds per second.
	w := ch.Stride
	for i := range dst.Times {
		key := dst.Values[3*w*i : 3*w*(i+1)]
		for j := range w {
			key[j] *= speed
			key[2*w+j] *= speed
			if math.IsInf(float64(key[j]), 0) || math.IsInf(float64(key[2*w+j]), 0) {
				return false
			}
		}
	}
	return true
}
