package blendmod

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Hook and Warp flags.
const (
	hookInvert         = 2
	warpVolumePreserve = 1
	warpInvert         = 2
)

// Hook is the Hook modifier: its vertices, those it lists or else those of its vertex group, follow the hook object as it has moved since it was hooked (its world transform after the inverse stored when hooking), each by strength times its vertex group weight times the falloff of its distance from the centre. A modifier without a hook object moves nothing.
func Hook(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	target := md.Objects["object"]
	if target == nil {
		return m, nil
	}
	if bone := v.String("subtarget"); bone != "" {
		return nil, fmt.Errorf("hooking to the bone %q is not evaluated", bone)
	}
	kind := v.Int("falloff_type")
	if kind == falloffCurve {
		return nil, errors.New("a custom falloff curve is not evaluated")
	}
	var indices []int32
	if n := int(v.Int("totindex")); n > 0 {
		indices = v.Int32s("indexar")
		indices = indices[:min(n, len(indices))]
		if o.Mesh != nil && len(m.Positions) != len(o.Mesh.Positions) {
			return nil, errors.New("hooking vertices by index after a modifier that changes the vertex count is not evaluated")
		}
	}
	weights := groupWeights(o, m, v.String("name"), v.Int("flag")&hookInvert != 0)
	if indices == nil && weights == nil {
		return m, nil
	}
	inv, _ := o.World.Inverse()
	hook := inv.Mul(target.World).Mul(mat4(v.Floats("parentinv")))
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
		w := strength * weightAt(weights, vi) * falloff(kind, dist(p, centre), radius)
		if w == 0 {
			return p
		}
		return lerp3(p, hook.Point(p), w)
	}), nil
}

// Warp is the Warp modifier: every vertex moves by the transform taking the source object to the target, by strength times its vertex group weight times the falloff of its distance from the source object. A modifier without both objects moves nothing.
func Warp(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	src, dst := md.Objects["object_from"], md.Objects["object_to"]
	switch {
	case v.String("bone_from") != "" || v.String("bone_to") != "":
		return nil, errors.New("warping from or to a bone is not evaluated")
	case v.Ptr("texture") != 0:
		return nil, errors.New("a texture is not evaluated")
	case v.Int("flag")&warpVolumePreserve != 0:
		return nil, errors.New("preserving volume is not evaluated")
	case v.Int("falloff_type") == falloffCurve:
		return nil, errors.New("a custom falloff curve is not evaluated")
	}
	if src == nil || dst == nil {
		return m, nil
	}
	inv, _ := o.World.Inverse()
	srcInv, _ := src.World.Inverse()
	warp := inv.Mul(dst.World).Mul(srcInv).Mul(o.World)
	from := inv.Point([3]float64{src.World[12], src.World[13], src.World[14]})
	kind, strength, radius := v.Int("falloff_type"), v.Float("strength"), v.Float("falloff_radius")
	weights := groupWeights(o, m, v.String("defgrp_name"), v.Int("flag")&warpInvert != 0)
	return moved(m, func(vi int, p [3]float64) [3]float64 {
		w := strength * weightAt(weights, vi) * falloff(kind, dist(p, from), radius)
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
