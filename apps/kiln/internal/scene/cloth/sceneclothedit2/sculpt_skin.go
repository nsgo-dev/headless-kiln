package sceneclothedit2

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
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
		if t := f.Prims[i].Tube; t != nil && t.Chain != nil && t.Chain.Even && f.Prims[i].MirrorAxis != "" {
			f.evenWeights(i, [3]float64{x, y, z}, wi, s.Bone)
			continue
		}
		if t := f.Prims[i].Tube; t != nil && t.Chain != nil {
			b0, b1, w1 := t.Chain.Weights(f.boneParam(i, x, y, z), s.Mirrored[i])
			s.Bone[b0] += wi * (1 - w1)
			s.Bone[b1] += wi * w1
			continue
		}
		cp := &f.Prims[i]
		if cp.Lay != nil && cp.Bone < 0 {
			if b := f.boneUnder(s, i, [3]float64{x, y, z}, wi); b > 0 {
				unbound += b
			}
			continue
		}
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

// evenWeights adds primitive i's share w to the bones of it and of its reflection, by how near the surface of each is. Where the two meet, as thighs do, they share the surface, which would tear if it went with one a step this side of the plane and with the other a step beyond.
func (f *SculptField) evenWeights(i int, p [3]float64, w float64, bones []float64) {
	t := f.Prims[i].Tube
	q := p
	ax := scenesculpt.AxisIdx(f.Prims[i].MirrorAxis)
	q[ax] = -q[ax]
	t0, _ := t.BoneAt(p[0], p[1], p[2])
	t1, _ := t.BoneAt(q[0], q[1], q[2])
	_, d0 := t.ParamAt(p[0], p[1], p[2])
	_, d1 := t.ParamAt(q[0], q[1], q[2])
	h := min(max(0.5+(d0-d1)/(1.2*max(f.SkinBlend, 1e-9)), 0), 1)
	h = h * h * (3 - 2*h)
	for side, share := range [2]float64{1 - h, h} {
		if share == 0 {
			continue
		}
		b0, b1, w1 := t.Chain.Weights([2]float64{t0, t1}[side], side == 1)
		bones[b0] += w * share * (1 - w1)
		bones[b1] += w * share * w1
	}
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

// boneUnder gives primitive i, a band, a beard, an eye or feathers without a bone, the bones of the solid it lies on at the point of that under p, so the two move as one, adding their part of the weight w to s, and returns what falls to primitives without a bone.
func (f *SculptField) boneUnder(s *scenesculpt.SculptWeightScratch, i int, p [3]float64, w float64) (unbound float64) {
	cp := &f.Prims[i]
	if s.Mirrored[i] {
		ax := scenesculpt.AxisIdx(cp.MirrorAxis)
		p[ax] = -p[ax]
		p = cp.Lay.Ground(p)
		p[ax] = -p[ax]
	} else {
		p = cp.Lay.Ground(p)
	}
	if cp.OwnMesh() && cp.Shape != "eye" && cp.Shape != "plumage" {
		// A feather of a wing or a tail is stiff: it moves with the bone its root is nearest to.
		best, at := math.Inf(1), 0
		for j, b := range f.Bones {
			if d := scenesculpt.PointSegmentDist(p, b.Head, b.Tail); d < best {
				best, at = d, j
			}
		}
		s.Bone[at] += w
		return 0
	}
	type part struct {
		m        int32
		d        float64
		mirrored bool
	}
	var parts []part
	nearest := math.Inf(1)
	for _, m := range cp.Under {
		if q := &f.Prims[m]; q.Op != "union" {
			continue
		}
		d, mir := f.PrimDistance(int(m), p[0], p[1], p[2])
		parts, nearest = append(parts, part{m, d, mir}), min(nearest, d)
	}
	sum := 0.0
	for k := range parts {
		parts[k].d = scenesculpt.Sq(max(0, 1-(parts[k].d-nearest)/max(f.SkinBlend, 1e-9)))
		sum += parts[k].d
	}
	for _, q := range parts {
		wi := w * q.d / sum
		if wi == 0 {
			continue
		}
		b := &f.Prims[q.m]
		switch {
		case b.Tube != nil && b.Tube.Chain != nil:
			b0, b1, w1 := b.Tube.Chain.Weights(f.boneParam(int(q.m), p[0], p[1], p[2]), q.mirrored)
			s.Bone[b0] += wi * (1 - w1)
			s.Bone[b1] += wi * w1
		case q.mirrored && b.MirrorBone >= 0:
			s.Bone[b.MirrorBone] += wi
		case b.Bone >= 0:
			s.Bone[b.Bone] += wi
		case b.Lay != nil:
			was := s.Mirrored[q.m]
			s.Mirrored[q.m] = q.mirrored
			unbound += f.boneUnder(s, int(q.m), p, wi)
			s.Mirrored[q.m] = was
		default:
			unbound += wi
		}
	}
	return unbound
}

// stiffBands are notes on the bands and beards with a bone of their own where more than a quarter of the weight of what they lie on follows others, as on a trouser leg that bends at the knee: the band stays straight there and sinks into it.
func (f *SculptField) stiffBands() []scenesculpt.SculptNote {
	if len(f.Bones) < 2 {
		return nil
	}
	var notes []scenesculpt.SculptNote
	var s *scenesculpt.SculptWeightScratch
	for i := range f.Prims {
		cp := &f.Prims[i]
		if cp.Lay == nil || cp.Bone < 0 || cp.Shape == "eye" || cp.Op == "paint" {
			continue
		}
		if s == nil {
			s = &scenesculpt.SculptWeightScratch{Mirrored: make([]bool, len(f.Prims)), Bone: make([]float64, len(f.Bones))}
		}
		lo, hi := cp.Lay.Bounds()
		most, at := 0.25, -1
		for k := range 15 {
			// The middle, the six faces' middles and the eight corners of its bounds, each taken to the ground under it.
			var p [3]float64
			for c := range 3 {
				t := 0.5
				switch {
				case k >= 7:
					t = float64((k - 7) >> c & 1)
				case k > 0 && (k-1)/2 == c:
					t = float64((k - 1) % 2)
				}
				p[c] = lo[c] + t*(hi[c]-lo[c])
			}
			clear(s.Bone)
			f.boneUnder(s, i, p, 1)
			for b, w := range s.Bone {
				if b != cp.Bone && b != cp.MirrorBone && w > most {
					most, at = w, b
				}
			}
		}
		if at >= 0 {
			notes = append(notes, scenesculpt.SculptNote{Src: f.Srcs[i], Code: diag.CodeSculptBandBone, Field: f.Paths[i] + ".bone", Key: "bone",
				Why: fmt.Sprintf("bone %s holds it straight where what it lies on bends with %s, and it sinks in there", f.Bones[cp.Bone].Name, f.Bones[at].Name),
				Fix: "drop bone: without one it bends with what it lies on"})
		}
	}
	return notes
}
