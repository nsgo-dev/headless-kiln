package sceneimport

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// pathOf is the index of the transform path, translation, rotation or scale in that order, that the curve property prop sets, or -1 for none.
func pathOf(prop string) int {
	switch prop {
	case "location", "delta_location":
		return 0
	case "rotation_euler", "delta_rotation_euler", "rotation_quaternion", "delta_rotation_quaternion", "rotation_axis_angle":
		return 1
	case "scale", "delta_scale":
		return 2
	}
	return -1
}

// stepPaths reports, for translation, rotation and scale in that order, whether every curve of curves that sets it is stepped (blend.FCurve.Stepped), one set by no curve among them: Blender's glTF exporter writes a keyed path of an object or bone whose curves all step as a STEP channel, sampled at every frame as the others are, and one any other curve sets as LINEAR (optimizeChannels).
func stepPaths(curves map[string][]*blend.FCurve) [3]bool {
	step := [3]bool{true, true, true}
	for prop, cs := range curves {
		k := pathOf(prop)
		if k < 0 {
			continue
		}
		for _, c := range cs {
			if !c.Stepped() {
				step[k] = false
			}
		}
	}
	return step
}

// keyedPaths reports, for translation, rotation and scale in that order, whether any curve of curves sets it, which Blender's glTF exporter calls the path of an object or bone being animated.
func keyedPaths(curves map[string][]*blend.FCurve) [3]bool {
	var keyed [3]bool
	for prop, cs := range curves {
		if k := pathOf(prop); k >= 0 && len(cs) > 0 {
			keyed[k] = true
		}
	}
	return keyed
}

// holds reports whether each of the comps components of the keys vals holds within a peak-to-peak range under 1e-4, as Blender's glTF exporter decides that a channel's values are constant (fcurve_is_constant).
func holds(vals []float32, comps int) bool {
	if comps <= 0 || len(vals) < comps {
		return false
	}
	for c := range comps {
		lo, hi := vals[c], vals[c]
		for i := c; i < len(vals); i += comps {
			lo, hi = min(lo, vals[i]), max(hi, vals[i])
		}
		if float64(hi)-float64(lo) >= 1e-4 {
			return false
		}
	}
	return true
}

func vec3Floats(vs []math3d.Vec3) []float32 {
	out := make([]float32, 0, 3*len(vs))
	for _, v := range vs {
		out = append(out, v.X, v.Y, v.Z)
	}
	return out
}

func quatFloats(qs []math3d.Quat) []float32 {
	out := make([]float32, 0, 4*len(qs))
	for _, q := range qs {
		out = append(out, q.X, q.Y, q.Z, q.W)
	}
	return out
}

// sameFloat32 reports whether a and b are equal or one float32 ULP apart, as Blender's mathutils compares vectors and quaternions.
func sameFloat32(a, b float32) bool {
	if a == b {
		return true
	}
	ia, ib := int32(math.Float32bits(a)), int32(math.Float32bits(b))
	if (ia < 0) != (ib < 0) {
		return false
	}
	d := ia - ib
	return d == 1 || d == -1
}

// glbChannel describes the channel of animation anim that sets path of the node named node: step is whether every curve that keys it is stepped (stepPaths) and keyed whether any curve keys it at all (keyedPaths); a morph's weights count as keyed.
type glbChannel struct {
	anim, node, path string
	step, keyed      bool
}

// optimizeChannels thins the node channels of anims that chans describe and sets their interpolation as Blender's glTF exporter writes them with Optimize Animation Size on, its default (sampled/{object,armature,shapekeys}/keyframes.py and sampled/{object,armature}/sampler.py of io_scene_gltf2, ported under the Apache License 2.0, see LICENSE):
//   - a channel of more than two keys whose every component holds within a peak-to-peak range under 1e-4 (holds) keeps only its first and last keys, at its animation's first and last times (GLBChannel.Times);
//   - a translation, rotation or scale channel of more than two keys is STEP when it is keyed and every curve that keys it steps; of two, STEP when it is not keyed or its two values are the same (sameFloat32); of one, STEP when it is not keyed or its curves step; and LINEAR otherwise;
//   - a weights channel is LINEAR.
//
// An object's path that no curve keys and that holds is left out of its clip before export (builder.clip). Records of the same animation, node name and path are merged, stepping only when all do and keyed when any is.
func optimizeChannels(anims []scenemodel.GLBAnimation, chans []glbChannel) {
	type key struct{ anim, node, path string }
	type flags struct{ step, keyed bool }
	recs := map[key]flags{}
	for _, c := range chans {
		k := key{c.anim, c.node, c.path}
		if f, ok := recs[k]; ok {
			recs[k] = flags{f.step && c.step, f.keyed || c.keyed}
		} else {
			recs[k] = flags{c.step, c.keyed}
		}
	}
	for ai := range anims {
		a := &anims[ai]
		n := len(a.Times)
		for ci := range a.Channels {
			ch := &a.Channels[ci]
			if ch.Node == nil || len(ch.Times) > 0 {
				continue
			}
			f, ok := recs[key{a.Name, ch.Node.Name, string(ch.Path)}]
			if !ok {
				continue
			}
			var vals []float32
			switch ch.Path {
			case scenemodel.GLBPathTranslation:
				vals = vec3Floats(ch.Translations)
			case scenemodel.GLBPathRotation:
				vals = quatFloats(ch.Rotations)
			case scenemodel.GLBPathScale:
				vals = vec3Floats(ch.Scales)
			case scenemodel.GLBPathWeights:
				for _, w := range ch.Weights {
					vals = append(vals, w...)
				}
			}
			if n == 0 || len(vals) == 0 || len(vals)%n != 0 {
				continue
			}
			comps := len(vals) / n
			thin := n > 2 && holds(vals, comps)
			keys := n
			if thin {
				keys = 2
				ch.Times = []float32{a.Times[0], a.Times[n-1]}
				ch.Translations = firstLast(ch.Translations)
				ch.Rotations = firstLast(ch.Rotations)
				ch.Scales = firstLast(ch.Scales)
				ch.Weights = firstLast(ch.Weights)
			}
			step := false
			switch {
			case ch.Path == scenemodel.GLBPathWeights:
			case keys > 2:
				step = f.keyed && f.step
			case keys == 2:
				same := true
				for k := range comps {
					same = same && sameFloat32(vals[k], vals[(n-1)*comps+k])
				}
				step = !f.keyed || same
			default:
				step = !f.keyed || f.step
			}
			ch.Interpolation = gltf.InterpolationLinear
			if step {
				ch.Interpolation = gltf.InterpolationStep
			}
		}
	}
}

// firstLast keeps the first and last of the keys vs, nil for none.
func firstLast[T any](vs []T) []T {
	if len(vs) == 0 {
		return vs
	}
	return []T{vs[0], vs[len(vs)-1]}
}
