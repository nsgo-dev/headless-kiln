package animcore

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Blender NLA blend modes beyond replace and add. Combine follows Blender's per-channel rules for additive layers: location adds the overlay's offset from the reference, scale multiplies by its ratio to the reference, and rotation post-multiplies the reference-relative quaternion raised to the influence. Subtract undoes add exactly. Multiply scales location, scale and morph weights component-wise by lerp(1, overlay, influence) and composes rotations as Combine does against an identity reference, since a per-component quaternion product has no meaning as a rotation.
const (
	NLAModeCombine  = "combine"
	NLAModeSubtract = "subtract"
	NLAModeMultiply = "multiply"
)

// NLAModes lists every LayerClips blend mode in the order help and errors name them.
var NLAModes = []string{NLAModeReplace, NLAModeAdd, NLAModeCombine, NLAModeSubtract, NLAModeMultiply}

// NLAInfluenceKey is one key of an animated strip influence, at Time seconds on the output timeline.
type NLAInfluenceKey struct {
	Time  float64 `json:"time"`
	Value float64 `json:"value"`
}

func NlaPeakInfluence(keys []NLAInfluenceKey) float64 {
	var peak float64
	for _, k := range keys {
		peak = max(peak, k.Value)
	}
	return peak
}

// nlaUsesRef reports whether mode measures the overlay against a reference pose.
func NlaUsesRef(mode string) bool {
	return mode == NLAModeAdd || mode == NLAModeSubtract || mode == NLAModeCombine
}

func PositiveHemisphere(q math3d.Quat) math3d.Quat {
	if q.W < 0 {
		return math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
	}
	return q
}

// blendNLAExtra blends one joint for the combine, subtract and multiply modes.
func BlendNLAExtra(mode string, b, ov, ref math3d.Transform, w float32) math3d.Transform {
	out := b
	bq := b.Rot.Norm()
	switch mode {
	case NLAModeCombine:
		out.Pos = b.Pos.Add(ov.Pos.Sub(ref.Pos).Scale(w))
		out.Scale = math3d.Vec3{
			X: combineScale(b.Scale.X, ov.Scale.X, ref.Scale.X, w),
			Y: combineScale(b.Scale.Y, ov.Scale.Y, ref.Scale.Y, w),
			Z: combineScale(b.Scale.Z, ov.Scale.Z, ref.Scale.Z, w),
		}
		delta := PositiveHemisphere(ref.Rot.Norm().Inverse().Mul(ov.Rot.Norm()).Norm())
		out.Rot = bq.Mul(math3d.QuatIdentity().Slerp(delta, w)).Norm()
	case NLAModeSubtract:
		out.Pos = b.Pos.Sub(ov.Pos.Sub(ref.Pos).Scale(w))
		out.Scale = b.Scale.Sub(ov.Scale.Sub(ref.Scale).Scale(w))
		delta := PositiveHemisphere(ov.Rot.Norm().Mul(ref.Rot.Norm().Inverse()).Norm())
		out.Rot = math3d.QuatIdentity().Slerp(delta, w).Norm().Inverse().Mul(bq).Norm()
	case NLAModeMultiply:
		one := math3d.Vec3{X: 1, Y: 1, Z: 1}
		out.Pos = b.Pos.Mul(one.Lerp(ov.Pos, w))
		out.Scale = b.Scale.Mul(one.Lerp(ov.Scale, w))
		out.Rot = bq.Mul(math3d.QuatIdentity().Slerp(PositiveHemisphere(ov.Rot.Norm()), w)).Norm()
	}
	return out
}

// combineScale is Blender's multiplicative combine, lower * (strip / ref)^w; a zero reference counts as 1 as in Blender, and a negative ratio, which has no real fractional power, blends linearly.
func combineScale(lower, strip, ref, w float32) float32 {
	if ref == 0 {
		ref = 1
	}
	ratio := float64(strip / ref)
	if ratio <= 0 {
		return lower * math3d.Lerp(1, float32(ratio), w)
	}
	return lower * float32(math.Pow(ratio, float64(w)))
}

// blendNLAMorphExtra blends one morph weight for the combine, subtract and multiply modes; combine adds as Blender does for shape keys.
func blendNLAMorphExtra(mode string, a, b, ref, w float32) float32 {
	switch mode {
	case NLAModeCombine:
		return a + (b-ref)*w
	case NLAModeSubtract:
		return a - (b-ref)*w
	case NLAModeMultiply:
		return a * math3d.Lerp(1, b, w)
	}
	return a
}
