package animslice

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

const astrDefaultConstantTol = 1e-5

// astrCollapseConstantChannel collapses ch to [t_start, t_end] when it has more than 2 keys
// and every keyframe is within tol of key 0. Returns true when the channel was collapsed.
func astrCollapseConstantChannel(ch *animcore.AsliceChannel, tol float64) bool {
	n := len(ch.Times)
	if n <= 2 || ch.Stride <= 0 {
		return false
	}
	stride := ch.Stride

	if ch.Interpolation == "CUBICSPLINE" {
		keySpan := 3 * stride
		if len(ch.Values) < n*keySpan {
			return false
		}
		v0 := ch.Values[stride : 2*stride]
		for k := range n {
			base := k * keySpan
			vk := ch.Values[base+stride : base+2*stride]
			if !astrValuesWithinTol(vk, v0, ch.Path == "rotation", tol) {
				return false
			}
			// Check active tangents (in-tangent for k > 0, out-tangent for k < n-1).
			if k > 0 {
				for j := range stride {
					if math.Abs(float64(ch.Values[base+j])) > tol {
						return false
					}
				}
			}
			if k < n-1 {
				for j := range stride {
					if math.Abs(float64(ch.Values[base+2*stride+j])) > tol {
						return false
					}
				}
			}
		}
		collapsed := make([]float32, 2*stride)
		copy(collapsed[:stride], v0)
		copy(collapsed[stride:], v0)
		ch.Interpolation = "LINEAR"
		ch.Times = []float32{ch.Times[0], ch.Times[n-1]}
		ch.Values = collapsed
		return true
	}

	if len(ch.Values) < n*stride {
		return false
	}
	v0 := ch.Values[:stride]
	isRot := ch.Path == "rotation" && stride == 4
	for k := 1; k < n; k++ {
		vk := ch.Values[k*stride : (k+1)*stride]
		if !astrValuesWithinTol(vk, v0, isRot, tol) {
			return false
		}
	}
	collapsed := make([]float32, 2*stride)
	copy(collapsed[:stride], v0)
	copy(collapsed[stride:], v0)
	ch.Times = []float32{ch.Times[0], ch.Times[n-1]}
	ch.Values = collapsed
	return true
}

func astrValuesWithinTol(a, b []float32, isQuat bool, tol float64) bool {
	if len(a) != len(b) {
		return false
	}
	direct := true
	for i := range a {
		if math.Abs(float64(a[i])-float64(b[i])) > tol {
			direct = false
			break
		}
	}
	if direct {
		return true
	}
	if !isQuat {
		return false
	}
	for i := range a {
		if math.Abs(float64(a[i])+float64(b[i])) > tol {
			return false
		}
	}
	return true
}
