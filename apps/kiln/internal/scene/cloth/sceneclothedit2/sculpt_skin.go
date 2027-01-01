package sceneclothedit2

import (
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// HasBones reports whether the sculpt declares a skeleton, which SkinSculpt binds the mesh to.
func (f *SculptField) HasBones() bool { return len(f.Bones) > 0 }

// boneWeights returns the four strongest bone influences at (x, y, z) in sculpt space, normalised by render3d.NormalizeSkinWeights. Each primitive's share of the surface comes from SculptField.Blend widened to the skin blend radius, so the weights change smoothly across max(k, skinBlend) even where shapes meet with a hard edge, and goes to the primitive's bone, or to its mirrorBone where its reflection is the nearer side. The share of primitives without a bone is spread over all bones by distance to their segments (envelopeWeights). Ties keep the lower bone index.
func (f *SculptField) BoneWeights(x, y, z float64, s *scenesculpt.SculptWeightScratch) ([4]uint16, math3d.Vec4) {
	return f.BoneWeightsOf(nil, x, y, z, s)
}

// BoneWeightsOf is BoneWeights blending only the primitives keep lists, or every one when keep is nil; NewKeeps with BlendBones and the field's SkinBlend gives lists it equals BoneWeights over.
func (f *SculptField) BoneWeightsOf(keep *scenesculpt.SculptKeep, x, y, z float64, s *scenesculpt.SculptWeightScratch) ([4]uint16, math3d.Vec4) {
	f.BlendOf(keep, x, y, z, f.SkinBlend, s.Prim, s.Mirrored, scenesculpt.BlendBones)
	clear(s.Bone)
	unbound := 0.0
	for i, wi := range s.Prim {
		if wi == 0 {
			continue
		}
		if t := f.Prims[i].Tube; t != nil && t.Chain != nil {
			b0, b1, w1 := t.Chain.Weights(f.tubeParam(i, x, y, z), s.Mirrored[i])
			s.Bone[b0] += wi * (1 - w1)
			s.Bone[b1] += wi * w1
			continue
		}
		cp := &f.Prims[i]
		if r := cp.Ride; r != nil {
			b0, b1 := r.B0, r.B1
			if s.Mirrored[i] {
				b0, b1 = r.M0, r.M1
			}
			s.Bone[b0] += wi * (1 - r.W)
			s.Bone[b1] += wi * r.W
			continue
		}
		b := cp.Bone
		if cp.MirrorBone >= 0 && (s.Mirrored[i] || cutsAcross(cp, [3]float64{x, y, z})) {
			b = cp.MirrorBone
		}
		if b < 0 {
			unbound += wi
			continue
		}
		s.Bone[b] += wi
	}
	if unbound > 0 {
		f.envelopeWeights([3]float64{x, y, z}, s.Env, s.Dists)
		for j, e := range s.Env {
			s.Bone[j] += unbound * e
		}
	}
	var idx [4]uint16
	var top [4]float64
	for j, w := range s.Bone {
		scenesculpt.InsertTop4(&idx, &top, uint16(j), w)
	}
	if !(top[0] > 0) {
		return [4]uint16{}, math3d.Vec4{X: 1}
	}
	scale := 1 / top[0]
	return idx, render3d.NormalizeSkinWeights(math3d.Vec4{X: float32(top[0] * scale), Y: float32(top[1] * scale), Z: float32(top[2] * scale), W: float32(top[3] * scale)})
}

// cutsAcross reports whether p lies on the far side of the mirror plane from a mirrored cut. Its reflection is the one that belongs there, yet a cut wide enough to reach over the plane, such as the box that flattens both soles, is as near as its reflection and would give one foot's sole to the other.
func cutsAcross(cp *scenesculpt.CompiledPrim, p [3]float64) bool {
	axis := strings.Index("xyz", cp.MirrorAxis)
	return cp.MirrorAxis != "" && axis >= 0 && cp.Tube == nil && (cp.Op == "subtract" || cp.Op == "intersect") && p[axis]*cp.Pos[axis] < 0
}

// envelopeWeights writes into env (one entry per bone, with dists as scratch of the same length) the envelope weights of point p in sculpt space, summing to 1 over the four strongest bones. Each bone weighs (h + envelopeFloor) / d², with d the distance to the bone's head-tail segment and h the cubic Hermite falloff (1-t)²(1+2t) of t = d over four skin blend radii (0 beyond them), so the weights stay local within the radius, fall back to inverse-square distance beyond every radius, and change continuously everywhere: unlike NSGo Game's computeEnvelopeWeights (pkg/scenemodel/envelope_skin.go), which normalises the Hermite term alone and switches to inverse-square only when no bone is in range, a vertex leaving the one bone in range does not jump from that bone's full weight to the inverse-square split. Ties keep the lower bone index; a degenerate case falls to the nearest bone.
func (f *SculptField) envelopeWeights(p [3]float64, env, dists []float64) {
	clear(env)
	radius := 4 * f.SkinBlend
	var idx [4]uint16
	var top [4]float64
	for j, bn := range f.Bones {
		d := scenesculpt.PointSegmentDist(p, bn.Head, bn.Tail)
		dists[j] = d
		h := 0.0
		if d < radius {
			t := d / radius
			h = (1 - t) * (1 - t) * (1 + 2*t)
		}
		scenesculpt.InsertTop4(&idx, &top, uint16(j), (h+scenesculpt.EnvelopeFloor)/(d*d+1e-12))
	}
	if !(top[0] > 0) || math.IsInf(top[0], 0) {
		best := 0
		for j, d := range dists {
			if d < dists[best] {
				best = j
			}
		}
		env[best] = 1
		return
	}
	sum := top[0] + top[1] + top[2] + top[3]
	for k := range 4 {
		if top[k] > 0 {
			env[idx[k]] += top[k] / sum
		}
	}
}
