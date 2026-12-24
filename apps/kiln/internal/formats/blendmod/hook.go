package blendmod

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Hook and Warp flags.
const (
	hookInvert         = 2
	warpVolumePreserve = 1
	warpInvert         = 2
)

// Hook is the Hook modifier: its vertices, those it lists or else those of its vertex group (every vertex for a Grease Pencil hook, whose falloff takes the square root of the distance), follow the hook object, or the posed bone of it the hook names (its pose matrix, at its head), as it has moved since it was hooked (its world transform after the inverse stored when hooking), each by strength times its vertex group weight times the falloff of its distance from the centre. A modifier without a hook object moves nothing.
func Hook(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	target := md.Objects["object"]
	if target == nil {
		return m, nil
	}
	targetWorld, err := boneWorld(target, v.String("subtarget"))
	if err != nil {
		return nil, err
	}
	kind := v.Int("falloff_type")
	curve := falloffCurveOf(v, kind)
	var indices []int32
	if n := int(v.Int("totindex")); n > 0 {
		indices = v.Int32s("indexar")
		indices = indices[:min(n, len(indices))]
		if o.Mesh != nil && len(m.Positions) != len(o.Mesh.Positions) {
			return nil, errors.New("hooking vertices by index after a modifier that changes the vertex count is not evaluated")
		}
	}
	weights := groupWeights(o, m, v.String("name"), v.Int("flag")&hookInvert != 0)
	// A Grease Pencil hook (one without an index list) hooks every point, its influence weighing them, and measures its falloff by the square root of each point's distance from the centre, as Blender 5.2's does.
	gp := !v.Has("indexar")
	if indices == nil && weights == nil && !gp {
		return m, nil
	}
	inv, _ := o.World.Inverse()
	hook := inv.Mul(targetWorld).Mul(mat4(v.Floats("parentinv")))
	centre := floats3(v.Floats("cent"))
	strength, radius := v.Float("force"), v.Float("falloff")
	var hooked []bool
	if indices != nil {
		hooked = make([]bool, len(m.Positions))
		for _, i := range indices {
			if i >= 0 && int(i) < len(hooked) {
				hooked[i] = true
			}
		}
	}
	return moved(m, func(vi int, p [3]float64) [3]float64 {
		if hooked != nil && !hooked[vi] {
			return p
		}
		d := dist(p, centre)
		if gp {
			d = math.Sqrt(d)
		}
		w := strength * weightAt(weights, vi) * falloff(kind, curve, d, radius)
		if w == 0 {
			return p
		}
		return lerp3(p, hook.Point(p), w)
	}), nil
}

// Warp is the Warp modifier: every vertex moves by the transform taking the source object (or its posed bone, at its head) to the target (or its posed bone), by strength times its vertex group weight, its texture's intensity (sampled as blend.ModifierTexture does) and the falloff of its distance from the source object; with Preserve Volume it moves by that transform interpolated as volumeWarp does rather than toward where the whole transform takes it. A modifier without both objects moves nothing.
func Warp(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	src, dst := md.Objects["object_from"], md.Objects["object_to"]
	if src == nil || dst == nil {
		return m, nil
	}
	srcWorld, err := boneWorld(src, v.String("bone_from"))
	if err != nil {
		return nil, err
	}
	dstWorld, err := boneWorld(dst, v.String("bone_to"))
	if err != nil {
		return nil, err
	}
	inv, _ := o.World.Inverse()
	srcInv, _ := srcWorld.Inverse()
	warp := inv.Mul(dstWorld).Mul(srcInv).Mul(o.World)
	var vol *volumeWarp
	if v.Int("flag")&warpVolumePreserve != 0 {
		vol = newVolumeWarp(srcInv.Mul(dstWorld), srcInv.Mul(o.World), inv.Mul(srcWorld))
	}
	from := inv.Point([3]float64{srcWorld[12], srcWorld[13], srcWorld[14]})
	kind, strength, radius := v.Int("falloff_type"), v.Float("strength"), v.Float("falloff_radius")
	curve := falloffCurveOf(v, kind)
	weights := groupWeights(o, m, v.String("defgrp_name"), v.Int("flag")&warpInvert != 0)
	tex, err := blend.ModifierTexture(o, m, md, m.Positions)
	if err != nil {
		return nil, err
	}
	return moved(m, func(vi int, p [3]float64) [3]float64 {
		w := strength * weightAt(weights, vi) * falloff(kind, curve, dist(p, from), radius)
		if tex != nil {
			w *= float64(tex[vi].Intensity)
		}
		if w == 0 {
			return p
		}
		if vol != nil {
			return vol.at(p, w)
		}
		return lerp3(p, warp.Point(p), w)
	}), nil
}

// volumeWarp is the transform a Warp modifier with Preserve Volume moves a vertex by: the transform taking the source to the target, in the source's space, split into its translation, a rotation and a scale along its axes, each interpolated from nothing by the vertex's weight, as Blender 5.2's evaluated meshes show it. Varying the source, target and mesh object's transforms and the strength in bpy and reading the evaluated vertices pins it down: a vertex p weighed w moves to S·(R(w)·D(w)·S⁻¹·p + w·t), S taking the source's space to the object's, t the translation of the source-to-target transform, D(w) the diagonal blending 1 toward the lengths of the columns of its linear part (negated when it mirrors) and R(w) the slerp from no rotation toward the rotation of the columns divided by those lengths. A negative weight, from a negative strength, blends the same way by -w toward the inverse of the linear part, its translation still scaled by w. Interpolating the target's and source's matrices, or the object-space transform, linearly or by a polar decomposition, misses Blender's vertices, and the rotation is taken from the divided columns even when the scale shears them out of square: their quaternion is the one of Mike Day's branch-on-the-diagonal method ("Converting a Rotation Matrix to a Quaternion", 2015), left unnormalised while its squared length is within 6e-4 of 1, and the slerp, which goes the shorter way and blends linearly when the quaternions' dot product exceeds 0.9999, is not normalised either; both match Blender's to the float precision it computes in, where a normalised quaternion or Shepperd's trace-first method miss it on sheared transforms.
type volumeWarp struct {
	toSrc, fromSrc blend.Mat4
	move           [3]float64
	// fwd splits the source-to-target transform's linear part, back its inverse, which a negative weight blends toward.
	fwd, back rotSize
}

// rotSize is a linear transform split into a rotation after a scale along the axes.
type rotSize struct {
	rot  quat
	size [3]float64
}

// newVolumeWarp splits warp, the source-to-target transform in the source's space, for volumeWarp.at; toSrc takes the mesh's space to the source's and fromSrc back.
func newVolumeWarp(warp, toSrc, fromSrc blend.Mat4) *volumeWarp {
	vw := &volumeWarp{toSrc: toSrc, fromSrc: fromSrc, move: [3]float64{warp[12], warp[13], warp[14]}}
	lin := warp
	lin[12], lin[13], lin[14] = 0, 0, 0
	vw.fwd = splitRotSize(lin)
	if inv, ok := lin.Inverse(); ok {
		vw.back = splitRotSize(inv)
	} else {
		vw.back = rotSize{rot: quat{1}, size: [3]float64{1, 1, 1}}
	}
	return vw
}

// splitRotSize splits m's linear part into the lengths of its columns, negated when m mirrors, and the rotation of the columns divided by them.
func splitRotSize(m blend.Mat4) rotSize {
	var rs rotSize
	var n [3][3]float64
	neg := m.Det3() < 0
	for c := range 3 {
		col := [3]float64{m[c*4], m[c*4+1], m[c*4+2]}
		l := sqrt3(col)
		if neg {
			l = -l
		}
		rs.size[c] = l
		if l != 0 {
			n[c] = [3]float64{col[0] / l, col[1] / l, col[2] / l}
		}
	}
	rs.rot = dayQuat(n)
	return rs
}

// at moves p, in the mesh's space, by the transform interpolated to weight w.
func (vw *volumeWarp) at(p [3]float64, w float64) [3]float64 {
	rs, t := vw.fwd, w
	if w < 0 {
		rs, t = vw.back, -w
	}
	q := vw.toSrc.Point(p)
	for k := range 3 {
		q[k] *= 1 + t*(rs.size[k]-1)
	}
	q = slerpFromIdentity(rs.rot, t).rotate(q)
	for k := range 3 {
		q[k] += w * vw.move[k]
	}
	return vw.fromSrc.Point(q)
}

// dayQuat is the quaternion of the rotation n, its columns n[0] to n[2], by Day's method: the branch is picked by the signs of the diagonal, not the trace, so a matrix that is not quite orthonormal gives Blender's quaternion. It is normalised only when its squared length is 6e-4 or more from 1.
func dayQuat(n [3][3]float64) quat {
	var t float64
	var q quat
	if n[2][2] < 0 {
		if n[0][0] > n[1][1] {
			t = 1 + n[0][0] - n[1][1] - n[2][2]
			q = quat{n[1][2] - n[2][1], t, n[0][1] + n[1][0], n[2][0] + n[0][2]}
		} else {
			t = 1 - n[0][0] + n[1][1] - n[2][2]
			q = quat{n[2][0] - n[0][2], n[0][1] + n[1][0], t, n[1][2] + n[2][1]}
		}
	} else {
		if n[0][0] < -n[1][1] {
			t = 1 - n[0][0] - n[1][1] + n[2][2]
			q = quat{n[0][1] - n[1][0], n[2][0] + n[0][2], n[1][2] + n[2][1], t}
		} else {
			t = 1 + n[0][0] + n[1][1] + n[2][2]
			q = quat{t, n[1][2] - n[2][1], n[2][0] - n[0][2], n[0][1] - n[1][0]}
		}
	}
	if t <= 0 {
		return quat{1}
	}
	s := 0.5 / math.Sqrt(t)
	l := 0.0
	for i := range q {
		q[i] *= s
		l += q[i] * q[i]
	}
	if math.Abs(l-1) >= 6e-4 {
		l = math.Sqrt(l)
		for i := range q {
			q[i] /= l
		}
	}
	return q
}

// slerpFromIdentity interpolates spherically from no rotation to q by t, along the shorter arc and linearly when they are within a dot product of 0.9999, leaving the result unnormalised as Blender's does; quat.rotate turns a point by it as Blender's matrix of such a quaternion does.
func slerpFromIdentity(q quat, t float64) quat {
	c := q[0]
	if c < 0 {
		c, q = -c, quat{-q[0], -q[1], -q[2], -q[3]}
	}
	wa, wb := 1-t, t
	if c <= 0.9999 {
		th := math.Acos(c)
		s := math.Sin(th)
		wa, wb = math.Sin((1-t)*th)/s, math.Sin(t*th)/s
	}
	return quat{wa + wb*q[0], wb * q[1], wb * q[2], wb * q[3]}
}

func mat4(v []float64) blend.Mat4 {
	if len(v) != 16 {
		return blend.Identity()
	}
	return blend.Mat4(v)
}

func floats3(v []float64) [3]float64 {
	var out [3]float64
	copy(out[:], v)
	return out
}

func dist(a, b [3]float64) float64 {
	d := sub(a, b)
	return sqrt3(d)
}

// boneWorld returns the world transform of armature object ob's posed bone named bone, its pose matrix (blend.Object.PoseMat) at its head times the armature's world transform; ob's own world transform when bone is empty.
func boneWorld(ob *blend.Object, bone string) (blend.Mat4, error) {
	if bone == "" {
		return ob.World, nil
	}
	if ob.Type != "armature" {
		return ob.World, nil
	}
	if m, ok := ob.PoseMat(bone); ok {
		return ob.World.Mul(m), nil
	}
	return blend.Mat4{}, fmt.Errorf("the bone %q is not in %s's pose", bone, ob.Name)
}
