package animslice

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type alfxQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// FixLoopChannel closes the seam between a channel's first and last keys and returns the edited copy with the number of keys it changed. Mode "snap" sets the last key to the first, "tail" blends the keys in the last blendFraction of the clip toward the first key with a smoothstep, and "symmetric" moves both ends to their midpoint, blending blendFraction/2 of the clip at each end.
func FixLoopChannel(ch animcore.AsliceChannel, mode string, blendFraction float64) (animcore.AsliceChannel, int) {
	out := animcore.AsliceChannel{
		Node:          ch.Node,
		Path:          ch.Path,
		Interpolation: ch.Interpolation,
		Times:         slices.Clone(ch.Times),
		Values:        slices.Clone(ch.Values),
		Stride:        ch.Stride,
	}

	n := len(out.Times)
	stride := out.Stride
	if n < 2 || stride <= 0 || len(out.Values) < n*stride {
		return out, 0
	}

	isRot := out.Path == string(gltf.PathRotation) && stride == 4
	startVal := slices.Clone(out.Values[:stride])
	endVal := slices.Clone(out.Values[(n-1)*stride : n*stride])

	if isRot {
		q0 := alfxNormQuat(alfxReadQuat(startVal))
		qEnd := alfxNormQuat(alfxReadQuat(endVal))
		alfxWriteQuat(startVal, q0)
		alfxWriteQuat(endVal, qEnd)
	}

	modified := 0

	switch mode {
	case "snap":
		dst := out.Values[(n-1)*stride : n*stride]
		if alfxKeyDiffers(dst, startVal, isRot) {
			copy(dst, startVal)
			modified++
		}

	case "tail":
		t0 := float64(out.Times[0])
		tEnd := float64(out.Times[n-1])
		dur := tEnd - t0
		blendStart := tEnd - dur*blendFraction
		span := tEnd - blendStart

		for k := 1; k < n; k++ {
			t := float64(out.Times[k])
			if k < n-1 && (span <= 0 || t <= blendStart) {
				continue
			}
			var w float64
			if k == n-1 {
				w = 1.0
			} else {
				w = alfxSmoothstep((t - blendStart) / span)
			}
			if w <= 0 {
				continue
			}
			dst := out.Values[k*stride : (k+1)*stride]
			blended := alfxBlendKey(dst, startVal, w, isRot)
			if alfxKeyDiffers(dst, blended, isRot) {
				copy(dst, blended)
				modified++
			}
		}

	case "symmetric":
		midVal := alfxBlendKey(startVal, endVal, 0.5, isRot)
		t0 := float64(out.Times[0])
		tEnd := float64(out.Times[n-1])
		dur := tEnd - t0
		halfWin := dur * (blendFraction * 0.5)
		headEnd := t0 + halfWin
		tailStart := tEnd - halfWin

		for k := 0; k < n; k++ {
			t := float64(out.Times[k])
			var w float64
			switch {
			case k == 0 || k == n-1:
				w = 1.0
			case halfWin > 0 && t < headEnd:
				w = alfxSmoothstep((headEnd - t) / halfWin)
			case halfWin > 0 && t > tailStart:
				w = alfxSmoothstep((t - tailStart) / halfWin)
			default:
				continue
			}
			if w <= 0 {
				continue
			}
			dst := out.Values[k*stride : (k+1)*stride]
			blended := alfxBlendKey(dst, midVal, w, isRot)
			if alfxKeyDiffers(dst, blended, isRot) {
				copy(dst, blended)
				modified++
			}
		}
	}

	if isRot {
		asliceUnwrapQuats(out.Values)
	}
	return out, modified
}

func alfxSmoothstep(x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	return x * x * (3.0 - 2.0*x)
}

func alfxBlendKey(a, b []float32, w float64, isRot bool) []float32 {
	out := make([]float32, len(a))
	if w >= 1.0 {
		copy(out, b)
		return out
	}
	if w <= 0.0 {
		copy(out, a)
		return out
	}
	if isRot && len(a) == 4 && len(b) == 4 {
		q := alfxSlerp(alfxReadQuat(a), alfxReadQuat(b), w)
		alfxWriteQuat(out, q)
		return out
	}
	omw := 1.0 - w
	for i := range a {
		out[i] = float32(omw*float64(a[i]) + w*float64(b[i]))
	}
	return out
}

func alfxKeyDiffers(a, b []float32, isRot bool) bool {
	if len(a) != len(b) {
		return true
	}
	if isRot && len(a) == 4 {
		return alfxQuatAngle(alfxReadQuat(a), alfxReadQuat(b)) > 1e-7
	}
	for i := range a {
		if math.Abs(float64(a[i])-float64(b[i])) > 1e-7 {
			return true
		}
	}
	return false
}

func alfxReadQuat(v []float32) alfxQuat {
	return alfxQuat{
		X: float64(v[0]),
		Y: float64(v[1]),
		Z: float64(v[2]),
		W: float64(v[3]),
	}
}

func alfxWriteQuat(dst []float32, q alfxQuat) {
	dst[0] = float32(q.X)
	dst[1] = float32(q.Y)
	dst[2] = float32(q.Z)
	dst[3] = float32(q.W)
}

func alfxNormQuat(q alfxQuat) alfxQuat {
	l := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if l < 1e-12 {
		return alfxQuat{W: 1}
	}
	inv := 1.0 / l
	return alfxQuat{X: q.X * inv, Y: q.Y * inv, Z: q.Z * inv, W: q.W * inv}
}

func alfxQuatAngle(a, b alfxQuat) float64 {
	qa := alfxNormQuat(a)
	qb := alfxNormQuat(b)
	dot := math.Abs(qa.X*qb.X + qa.Y*qb.Y + qa.Z*qb.Z + qa.W*qb.W)
	if dot > 1.0 {
		dot = 1.0
	}
	return 2.0 * math.Acos(dot)
}

func alfxSlerp(a, b alfxQuat, t float64) alfxQuat {
	qa := alfxNormQuat(a)
	qb := alfxNormQuat(b)
	dot := qa.X*qb.X + qa.Y*qb.Y + qa.Z*qb.Z + qa.W*qb.W
	if dot < 0 {
		qb = alfxQuat{X: -qb.X, Y: -qb.Y, Z: -qb.Z, W: -qb.W}
		dot = -dot
	}
	if dot > 0.999999 {
		return alfxNormQuat(alfxQuat{
			X: qa.X + t*(qb.X-qa.X),
			Y: qa.Y + t*(qb.Y-qa.Y),
			Z: qa.Z + t*(qb.Z-qa.Z),
			W: qa.W + t*(qb.W-qa.W),
		})
	}
	if dot > 1.0 {
		dot = 1.0
	}
	theta := math.Acos(dot)
	sinTheta := math.Sin(theta)
	wa := math.Sin((1.0-t)*theta) / sinTheta
	wb := math.Sin(t*theta) / sinTheta
	return alfxNormQuat(alfxQuat{
		X: wa*qa.X + wb*qb.X,
		Y: wa*qa.Y + wb*qb.Y,
		Z: wa*qa.Z + wb*qb.Z,
		W: wa*qa.W + wb*qb.W,
	})
}
