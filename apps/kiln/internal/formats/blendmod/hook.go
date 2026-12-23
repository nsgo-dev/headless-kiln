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

// Warp is the Warp modifier: every vertex moves by the transform taking the source object (or its posed bone, at its head) to the target (or its posed bone), by strength times its vertex group weight, its texture's intensity (sampled as blend.ModifierTexture does) and the falloff of its distance from the source object. A modifier without both objects moves nothing.
func Warp(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	src, dst := md.Objects["object_from"], md.Objects["object_to"]
	if v.Int("flag")&warpVolumePreserve != 0 {
		return nil, errors.New("preserving volume is not evaluated")
	}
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
		return lerp3(p, warp.Point(p), w)
	}), nil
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

// boneWorld returns the world transform of armature object ob's posed bone named bone, the pose matrix Blender saved for it at its head times the armature's world transform; ob's own world transform when bone is empty.
func boneWorld(ob *blend.Object, bone string) (blend.Mat4, error) {
	if bone == "" {
		return ob.World, nil
	}
	if ob.Type != "armature" {
		return ob.World, nil
	}
	for _, pc := range ob.Value.Get("pose").List("chanbase") {
		if pc.String("name") == bone {
			return ob.World.Mul(mat4(pc.Floats("pose_mat"))), nil
		}
	}
	return blend.Mat4{}, fmt.Errorf("the bone %q is not in %s's pose", bone, ob.Name)
}
