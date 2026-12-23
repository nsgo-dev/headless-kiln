package sceneimport

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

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

// optimizeChannels thins the node channels of glb that chans describe and sets their interpolation as Blender's glTF exporter writes them with Optimize Animation Size on, its default (sampled/{object,armature,shapekeys}/keyframes.py and sampled/{object,armature}/sampler.py of io_scene_gltf2, ported under the Apache License 2.0, see LICENSE):
//   - a channel of more than two keys whose every component holds within a peak-to-peak range under 1e-4 (holds) keeps only its first and last keys;
//   - a translation, rotation or scale channel of more than two keys is STEP when it is keyed and every curve that keys it steps; of two, STEP when it is not keyed or its two values are the same (sameFloat32); of one, STEP when it is not keyed or its curves step; and LINEAR otherwise;
//   - a weights channel is LINEAR.
//
// An object's path that no curve keys and that holds is left out of its clip before export (builder.clip). Records of the same animation, node name and path are merged, stepping only when all do and keyed when any is.
//
// NSGo Game's ExportGLB writes every channel of an animation LINEAR at the animation's one set of times (scenemodel.GLBAnimation has one Times and GLBChannel no interpolation, https://github.com/nsgo-dev/nsgo-game/issues/4969), so the channels are found again by animation, node name and path; a thinned channel's output accessor is cut to its two keys in place, it samples a two-key accessor of its animation's first and last times, and the binary chunk is compacted.
func optimizeChannels(glb []byte, chans []glbChannel) ([]byte, error) {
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
	if len(recs) == 0 {
		return glb, nil
	}
	g, err := splitGLB(glb)
	if err != nil {
		return nil, err
	}
	var nodes []struct {
		Name string `json:"name"`
	}
	var accessors, views, buffers, anims []map[string]json.RawMessage
	for k, dst := range map[string]any{"nodes": &nodes, "accessors": &accessors, "bufferViews": &views, "buffers": &buffers, "animations": &anims} {
		if raw, ok := g.doc[k]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("GLB %s: %w", k, err)
			}
		}
	}
	if len(anims) == 0 {
		return glb, nil
	}
	num := func(m map[string]json.RawMessage, k string, def int) int {
		raw, ok := m[k]
		if !ok {
			return def
		}
		var v int
		if json.Unmarshal(raw, &v) != nil {
			return -1
		}
		return v
	}
	typeComps := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}
	// at is where the floats of accessor i start in the binary chunk, and how many there are, or -1 for an accessor that is not tightly packed FLOAT data there.
	at := func(i int) (int, int) {
		if i < 0 || i >= len(accessors) {
			return -1, 0
		}
		a := accessors[i]
		var typ string
		_ = json.Unmarshal(a["type"], &typ)
		v, n, c := num(a, "bufferView", -1), num(a, "count", -1), typeComps[typ]
		if _, sparse := a["sparse"]; sparse || num(a, "componentType", 0) != 5126 || c == 0 || n < 0 || v < 0 || v >= len(views) {
			return -1, 0
		}
		vw := views[v]
		if num(vw, "buffer", 0) != 0 || (num(vw, "byteStride", 4*c) != 4*c) {
			return -1, 0
		}
		off := num(vw, "byteOffset", 0) + num(a, "byteOffset", 0)
		if off < 0 || off+4*n*c > len(g.bin) || off+4*n*c > num(vw, "byteOffset", 0)+num(vw, "byteLength", 0) {
			return -1, 0
		}
		return off, n * c
	}
	read := func(i int) []float32 {
		off, n := at(i)
		if off < 0 {
			return nil
		}
		out := make([]float32, n)
		for k := range out {
			out[k] = math.Float32frombits(binary.LittleEndian.Uint32(g.bin[off+4*k:]))
		}
		return out
	}
	type plan struct {
		smp    map[string]json.RawMessage
		in     int
		out    int
		comps  int
		thin   bool
		interp string
	}
	var plans []plan
	inputUsers := map[int]int{}
	samplers := make([][]map[string]json.RawMessage, len(anims))
	for ai, a := range anims {
		var name string
		_ = json.Unmarshal(a["name"], &name)
		var channels []struct {
			Sampler int `json:"sampler"`
			Target  struct {
				Node *int   `json:"node"`
				Path string `json:"path"`
			} `json:"target"`
		}
		if err := json.Unmarshal(a["channels"], &channels); err != nil {
			return nil, fmt.Errorf("GLB animation %d channels: %w", ai, err)
		}
		if err := json.Unmarshal(a["samplers"], &samplers[ai]); err != nil {
			return nil, fmt.Errorf("GLB animation %d samplers: %w", ai, err)
		}
		smps := samplers[ai]
		users := make([]int, len(smps))
		for _, c := range channels {
			if c.Sampler >= 0 && c.Sampler < len(smps) {
				users[c.Sampler]++
			}
		}
		for _, s := range smps {
			inputUsers[num(s, "input", -1)]++
		}
		for _, c := range channels {
			if c.Target.Node == nil || *c.Target.Node < 0 || *c.Target.Node >= len(nodes) || c.Sampler < 0 || c.Sampler >= len(smps) || users[c.Sampler] != 1 {
				continue
			}
			f, ok := recs[key{name, nodes[*c.Target.Node].Name, c.Target.Path}]
			if !ok {
				continue
			}
			s := smps[c.Sampler]
			in, out := num(s, "input", -1), num(s, "output", -1)
			times, vals := read(in), read(out)
			n := len(times)
			if n == 0 || len(vals) == 0 || len(vals)%n != 0 {
				continue
			}
			p := plan{smp: s, in: in, out: out, comps: len(vals) / n}
			p.thin = n > 2 && holds(vals, p.comps)
			keys := n
			if p.thin {
				keys = 2
			}
			p.interp = "LINEAR"
			switch {
			case c.Target.Path == "weights":
			case keys > 2:
				if f.keyed && f.step {
					p.interp = "STEP"
				}
			case keys == 2:
				same := true
				for k := range p.comps {
					same = same && sameFloat32(vals[k], vals[(n-1)*p.comps+k])
				}
				if !f.keyed || same {
					p.interp = "STEP"
				}
			default:
				if !f.keyed || f.step {
					p.interp = "STEP"
				}
			}
			plans = append(plans, p)
		}
	}
	if len(plans) == 0 {
		return glb, nil
	}
	viewUsers := map[int]int{}
	for _, a := range accessors {
		viewUsers[num(a, "bufferView", -1)]++
	}
	bin := g.bin
	shrunk := false
	// cut keeps the first and last of the keys of accessor i, of comps floats each (a weights key holds one SCALAR element per morph target), rewriting it in place, and cuts its buffer view to them when no other accessor shares it.
	cut := func(i, comps int) {
		off, n := at(i)
		last := off + 4*(n-comps)
		copy(bin[off+4*comps:off+8*comps], bin[last:last+4*comps])
		var typ string
		_ = json.Unmarshal(accessors[i]["type"], &typ)
		accessors[i]["count"] = json.RawMessage(fmt.Sprint(2 * comps / typeComps[typ]))
		if v := num(accessors[i], "bufferView", -1); viewUsers[v] == 1 && num(accessors[i], "byteOffset", 0) == 0 {
			views[v]["byteLength"] = json.RawMessage(fmt.Sprint(8 * comps))
			shrunk = true
		}
	}
	thinnedInputs := map[int]int{}
	for _, p := range plans {
		if p.thin {
			thinnedInputs[p.in]++
		}
	}
	// twoKeys holds the two-key input accessor that replaces each thinned input.
	twoKeys := map[int]int{}
	for in, k := range thinnedInputs {
		if k == inputUsers[in] {
			cut(in, 1)
			twoKeys[in] = in
			continue
		}
		times := read(in)
		t0, t1 := times[0], times[len(times)-1]
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		view, _ := json.Marshal(map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": 8})
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(t0))
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(t1))
		var v map[string]json.RawMessage
		_ = json.Unmarshal(view, &v)
		views = append(views, v)
		acc, _ := json.Marshal(map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": 2, "type": "SCALAR", "min": []float32{t0}, "max": []float32{t1}})
		var a map[string]json.RawMessage
		_ = json.Unmarshal(acc, &a)
		accessors = append(accessors, a)
		twoKeys[in] = len(accessors) - 1
	}
	g.bin = bin
	for _, p := range plans {
		if p.thin {
			cut(p.out, p.comps)
			p.smp["input"] = json.RawMessage(fmt.Sprint(twoKeys[p.in]))
		}
		p.smp["interpolation"], _ = json.Marshal(p.interp)
	}
	if shrunk {
		// Every buffer view is copied to a new binary chunk, four-byte aligned, leaving out the bytes cut accessors no longer reach.
		var packed []byte
		for _, v := range views {
			if num(v, "buffer", 0) != 0 {
				continue
			}
			off, n := num(v, "byteOffset", 0), num(v, "byteLength", 0)
			for len(packed)%4 != 0 {
				packed = append(packed, 0)
			}
			v["byteOffset"] = json.RawMessage(fmt.Sprint(len(packed)))
			packed = append(packed, bin[off:off+n]...)
		}
		for len(packed)%4 != 0 {
			packed = append(packed, 0)
		}
		g.bin = packed
	}
	if len(buffers) > 0 {
		buffers[0]["byteLength"] = json.RawMessage(fmt.Sprint(len(g.bin)))
	}
	for ai, a := range anims {
		raw, err := json.Marshal(samplers[ai])
		if err != nil {
			return nil, err
		}
		a["samplers"] = raw
	}
	for k, v := range map[string]any{"accessors": accessors, "bufferViews": views, "buffers": buffers, "animations": anims} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		g.doc[k] = raw
	}
	return g.join()
}
