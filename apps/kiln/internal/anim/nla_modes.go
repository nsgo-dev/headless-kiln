package anim

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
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

// ParseNLAInfluence parses influence keys written as ParseEnvelope's "time:value,time:value,..." (";" also separates keys) with values in [0, 1].
func ParseNLAInfluence(spec string) ([]NLAInfluenceKey, error) {
	pts, err := ParseEnvelope(strings.ReplaceAll(spec, ";", ","))
	if err != nil {
		return nil, err
	}
	keys := make([]NLAInfluenceKey, len(pts))
	for i, p := range pts {
		if p.Weight < 0 || p.Weight > 1 {
			return nil, fmt.Errorf("influence key %g:%g: value must be in [0, 1]", p.Time, p.Weight)
		}
		keys[i] = NLAInfluenceKey{Time: p.Time, Value: p.Weight}
	}
	return keys, nil
}

// sampleNLAInfluence interpolates keys linearly at t, holding the first and last values outside them.
func sampleNLAInfluence(keys []NLAInfluenceKey, t float64) float64 {
	f := IKInfluence{Keys: make([]IKInfluenceKey, len(keys))}
	for i, k := range keys {
		f.Keys[i] = IKInfluenceKey(k)
	}
	return f.at(t)
}

func nlaPeakInfluence(keys []NLAInfluenceKey) float64 {
	var peak float64
	for _, k := range keys {
		peak = max(peak, k.Value)
	}
	return peak
}

// nlaUsesRef reports whether mode measures the overlay against a reference pose.
func nlaUsesRef(mode string) bool {
	return mode == NLAModeAdd || mode == NLAModeSubtract || mode == NLAModeCombine
}

func positiveHemisphere(q math3d.Quat) math3d.Quat {
	if q.W < 0 {
		return math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
	}
	return q
}

// blendNLAExtra blends one joint for the combine, subtract and multiply modes.
func blendNLAExtra(mode string, b, ov, ref math3d.Transform, w float32) math3d.Transform {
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
		delta := positiveHemisphere(ref.Rot.Norm().Inverse().Mul(ov.Rot.Norm()).Norm())
		out.Rot = bq.Mul(math3d.QuatIdentity().Slerp(delta, w)).Norm()
	case NLAModeSubtract:
		out.Pos = b.Pos.Sub(ov.Pos.Sub(ref.Pos).Scale(w))
		out.Scale = b.Scale.Sub(ov.Scale.Sub(ref.Scale).Scale(w))
		delta := positiveHemisphere(ov.Rot.Norm().Mul(ref.Rot.Norm().Inverse()).Norm())
		out.Rot = math3d.QuatIdentity().Slerp(delta, w).Norm().Inverse().Mul(bq).Norm()
	case NLAModeMultiply:
		one := math3d.Vec3{X: 1, Y: 1, Z: 1}
		out.Pos = b.Pos.Mul(one.Lerp(ov.Pos, w))
		out.Scale = b.Scale.Mul(one.Lerp(ov.Scale, w))
		out.Rot = bq.Mul(math3d.QuatIdentity().Slerp(positiveHemisphere(ov.Rot.Norm()), w)).Norm()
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
