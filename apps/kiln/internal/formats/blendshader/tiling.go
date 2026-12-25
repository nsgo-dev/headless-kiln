package blendshader

import "math"

// A material whose images are all sampled through one Mapping of the render UV map draws them as glTF draws textures with KHR_texture_transform, so its maps are the images themselves, or are baked over the unit square the Mapping leads to, rather than over the UV map, where a texture repeated n times keeps one n-th of its texels.

// UVTransform is how a material's maps are sampled, KHR_texture_transform's offset, rotation (radians) and scale of the mesh's UVs.
type UVTransform struct {
	Offset, Scale [2]float32
	Rotation      float32
}

// uvMapping is a Mapping node's transform of the render UV map in Blender's UV space, V up: the scale, then the turn by rotation, then the offset.
type uvMapping struct {
	offset, scale [2]float32
	rotation      float32
}

// gltf is m as glTF's UV space, V down, has it: texture_transform_blender_to_gltf (blender/com/conversion.py) of io_scene_gltf2 (The glTF-Blender-IO authors, Apache-2.0).
func (m uvMapping) gltf() UVTransform {
	sin, cos := math.Sincos(float64(m.rotation))
	return UVTransform{Offset: [2]float32{m.offset[0] - m.scale[1]*float32(sin), 1 - m.offset[1] - m.scale[1]*float32(cos)}, Scale: m.scale, Rotation: m.rotation}
}

// readMapping returns the transform of Mapping node n when it is constant and keeps to the UV plane, as the exporter's get_texture_transform_from_mapping_node (blender/exp/material/search_node_tree.py) and inverted_trs_mapping_node (blender/com/conversion.py, both io_scene_gltf2, Apache-2.0) read it: a Texture mapping is inverted, which only a uniform scale survives when it turns too, and a Vector one does not move.
func readMapping(n *node) (uvMapping, bool) {
	loc, ok := constantVector(n.socket("Location"))
	rot, ok2 := constantVector(n.socket("Rotation"))
	scale, ok3 := constantVector(n.socket("Scale"))
	if !ok || !ok2 || !ok3 || rot.X != 0 || rot.Y != 0 {
		return uvMapping{}, false
	}
	m := uvMapping{offset: [2]float32{loc.X, loc.Y}, scale: [2]float32{scale.X, scale.Y}, rotation: rot.Z}
	switch n.v.Int("custom1") {
	case 0:
	case 1:
		if abs32(m.rotation) > 1e-5 && abs32(scale.X-scale.Y) > 1e-5 || abs32(scale.X) < 1e-5 || abs32(scale.Y) < 1e-5 {
			return uvMapping{}, false
		}
		sin, cos := math.Sincos(-float64(m.rotation))
		s, c := float32(sin), float32(cos)
		m = uvMapping{offset: [2]float32{(-c*loc.X + s*loc.Y) / scale.X, (-s*loc.X - c*loc.Y) / scale.Y}, scale: [2]float32{1 / scale.X, 1 / scale.Y}, rotation: -m.rotation}
	case 2:
		m.offset = [2]float32{}
	default:
		return uvMapping{}, false
	}
	return m, true
}

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }

// constantVector returns the value of a vector input that nothing feeds, or that a Value node or an unlinked group input does.
func constantVector(in *input) (vec, bool) {
	if in == nil {
		return vec{}, true
	}
	if in.src == nil {
		return in.def, true
	}
	switch in.src.node.idname {
	case "ShaderNodeValue", "constant":
		return convert(in.src.def, in.src.typ, in.typ), true
	}
	return vec{}, false
}

// renderUV reports whether o gives the render UV map.
func renderUV(o *output) bool {
	return o != nil && (o.node.idname == "ShaderNodeTexCoord" && o.name == "UV" || o.node.idname == "ShaderNodeUVMap" && o.node.v.Get("storage").String("uv_map") == "")
}

// mappedUV returns the Mapping node o comes from when it maps the render UV map itself, nil for none.
func mappedUV(o *output) *node {
	if o == nil || o.node.idname != "ShaderNodeMapping" {
		return nil
	}
	if in := o.node.socket("Vector"); in == nil || !renderUV(in.src) {
		return nil
	}
	return o.node
}

// tiled returns the shader baked in place of s, over the unit square the one Mapping its images are sampled through leads to, nil when they are not all sampled through the same constant one, when anything else reads the UV map or the mesh, or when a map has to be baked from an image that does not repeat.
func (s *Shader) tiled(cf compileFor) *Shader {
	n := s.p.needs
	if !n.images || n.mesh || n.tangent || s.UDIM() || (n.normalMap && s.principled == nil) {
		return nil
	}
	if d := s.g.output.socket("Displacement"); d != nil && d.src != nil {
		return nil
	}
	var m uvMapping
	mappings, repeats := map[*node]bool{}, true
	for n := range s.c.done {
		if n.idname == "ShaderNodeMapping" {
			continue
		}
		if n.idname != "ShaderNodeTexImage" {
			for _, in := range n.in {
				if in.avail && in.src != nil && (renderUV(in.src) || in.src.node.idname == "ShaderNodeMapping") {
					return nil
				}
			}
			continue
		}
		v, st := n.socket("Vector"), n.v.Get("storage")
		if v == nil || st.Int("projection") != projFlat {
			return nil
		}
		mp := mappedUV(v.src)
		if mp == nil {
			return nil
		}
		t, ok := readMapping(mp)
		if !ok || len(mappings) > 0 && t != m {
			return nil
		}
		m, mappings[mp] = t, true
		repeats = repeats && st.Int("extension") == 0
	}
	if len(mappings) == 0 {
		return nil
	}
	t := &Shader{Material: s.Material, g: s.g, opts: s.opts, principled: s.principled, mappings: mappings, uv: m.gltf()}
	cf.unmapped, cf.loaded = mappings, s.p.images
	// What compiling reports was reported for s.
	t.c = compile(s.g, s.opts, func(string, string, ...any) {}, cf)
	t.p = t.c.p
	t.p.matIndex = s.p.matIndex
	if n.normalMap && !t.normalMapPasses(0) {
		return nil
	}
	if repeats {
		return t
	}
	var varying [numChannels]bool
	pass := t.passThrough(nil, &varying, 0)
	for ch := range numChannels {
		if pass[ch] == nil && (varying[ch] || s.principled == nil) {
			return nil
		}
	}
	if t.occlusionVaries() && t.occlusionMap(0) == nil {
		return nil
	}
	return t
}

// maxTiledSize bounds the width and height maps grow to for the textures that repeat in them.
const maxTiledSize = 4096

// texels returns how many texels of a w by h image that node n samples cross the UV square in U and in V, more than its size when a constant Mapping repeats it.
func texels(n *node, w, h int) (float64, float64) {
	fw, fh := float64(w), float64(h)
	v := n.socket("Vector")
	if v == nil || n.v.Get("storage").Int("projection") != projFlat {
		return fw, fh
	}
	mp := mappedUV(v.src)
	if mp == nil {
		return fw, fh
	}
	m, ok := readMapping(mp)
	if !ok {
		return fw, fh
	}
	sin, cos := math.Sincos(float64(m.rotation))
	sx, sy := float64(m.scale[0]), float64(m.scale[1])
	return max(fw, math.Hypot(fw*sx*cos, fh*sx*sin)), max(fh, math.Hypot(fw*sy*sin, fh*sy*cos))
}

// KindResolution is the kind of a warning that baked maps hold textures at fewer texels than their images have, which a larger bake size keeps.
const KindResolution = "texture_resolution"
