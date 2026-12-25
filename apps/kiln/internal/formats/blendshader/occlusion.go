package blendshader

import "strings"

// Blender's shaders have no occlusion input: its glTF exporter takes the occlusion texture from the Occlusion input of a group node whose tree is named glTF Material Output (glTF Settings in older files), which draws nothing itself. The search follows get_socket_from_gltf_material_node (blender/exp/material/search_node_tree.py) and the strength __gather_occlusion_strength (blender/exp/material/texture_info.py) of io_scene_gltf2 (The glTF-Blender-IO authors, Apache-2.0).

// findOcclusion returns the input the occlusion comes from and its strength: the Occlusion input of the first glTF output group, those of the material's own tree before those inside its groups, seen past a Mix with white at a constant factor, which is the strength. It returns nil when nothing feeds it.
func findOcclusion(g *graph) (*input, float32) {
	var in *input
	for _, n := range g.nodes {
		if (in == nil || n.outer == nil) && isGLTFOutput(n) {
			if o := n.socket("Occlusion"); o != nil {
				in = o
				if n.outer == nil {
					break
				}
			}
		}
	}
	if in == nil || in.src == nil || !in.src.typ.data() {
		return nil, 0
	}
	a, b, fac, ok := plainMix(in.src.node)
	if !ok {
		return in, 1
	}
	k, ok := constantInput(fac)
	if !ok {
		return in, 1
	}
	k = clamp01(k)
	switch {
	case isWhite(a) && b.src != nil:
		return b, k
	case isWhite(b) && a.src != nil:
		return a, 1 - k
	}
	return in, 1
}

// isGLTFOutput reports whether n is a group node of the exporter's glTF output group that neither it nor a group it is inside is muted.
func isGLTFOutput(n *node) bool {
	if n.idname != "ShaderNodeGroup" {
		return false
	}
	for o := n; o != nil; o = o.outer {
		if o.muted {
			return false
		}
	}
	name := strings.ToLower(n.v.Get("id").IDName())
	return strings.HasPrefix(name, "gltf material output") || strings.HasPrefix(name, "gltf settings")
}

// plainMix returns the inputs of a Mix node that interpolates two colours or floats without clamping the result.
func plainMix(n *node) (a, b, fac *input, ok bool) {
	switch n.idname {
	case "ShaderNodeMix":
		st := n.v.Get("storage")
		switch sockType(st.Int("data_type")) {
		case sockColor:
			if st.Int("blend_type") != 0 {
				return nil, nil, nil, false
			}
			a, b = n.socket("A_Color"), n.socket("B_Color")
		case sockFloat:
			a, b = n.socket("A_Float"), n.socket("B_Float")
		}
		fac = n.socket("Factor_Float")
	case "ShaderNodeMixRGB":
		if n.v.Int("custom1") == 0 {
			a, b, fac = n.socket("Color1"), n.socket("Color2"), n.socket("Fac")
		}
	}
	return a, b, fac, a != nil && b != nil && fac != nil
}

// isWhite reports whether in is a constant one in every component.
func isWhite(in *input) bool {
	v := in.def
	if in.src != nil {
		switch in.src.node.idname {
		case "ShaderNodeValue", "ShaderNodeRGB", "constant":
			v = convert(in.src.def, in.src.typ, in.typ)
		default:
			return false
		}
	}
	if in.typ.scalar() {
		return v.X == 1
	}
	return v == vec{X: 1, Y: 1, Z: 1}
}

// occlusion compiles what feeds in and returns the register of the occlusion, -1 when it is not evaluated. A colour gives its red, the channel glTF and Blender's exporter read, rather than the grey Blender turns it into.
func (c *compiler) occlusion(in *input) int32 {
	x := &nc{c: c, n: c.g.output}
	o := x.in(in)
	if o.kind != srcReg {
		return -1
	}
	return o.reg
}

// occlusionVaries reports whether the material has an occlusion that varies over the surface.
func (s *Shader) occlusionVaries() bool { return s.p.occlusion >= 0 && s.p.vary[s.p.occlusion] }

// flatOcclusion reports an occlusion v the same all over the surface, unless it is none.
func (s *Shader) flatOcclusion(v float32) {
	if v = 1 + s.g.occlusionStrength*(clamp01(v)-1); v < 1-1.0/512 {
		s.warn("shader_node", "the occlusion is %.3g all over the surface; glTF has no factor for it, so it is left out", v)
	}
}

// occlusionMap returns the image whose red is the occlusion as it is: the Color of an image, or the Red of a Separate Color it feeds. The exporter copies the image's bytes whatever its colour space.
func (s *Shader) occlusionMap(tile int) *Map {
	in := s.g.occlusion
	if c := separated(in, 0); c != nil {
		in = c
	}
	m, _, t := s.flatImage(in, "Color", tile)
	if m == nil || t == nil || t.missing {
		return nil
	}
	return m
}

// metalRoughMap returns the image a lone Principled BSDF takes its roughness from the green of and its metalness from the blue of, as glTF reads them; one of the two may be a constant zero, which the factor keeps.
func (s *Shader) metalRoughMap(metalVaries, roughVaries bool, tile int) *Map {
	var m *Map
	for _, c := range []struct {
		name   string
		i      int
		varies bool
	}{{"Metallic", 2, metalVaries}, {"Roughness", 1, roughVaries}} {
		in := s.principled.socket(principledNames[c.name]...)
		if !c.varies {
			if in == nil || s.constant(in).X != 0 {
				return nil
			}
			continue
		}
		img, _, _ := s.imageMap(separated(in, c.i), "Color", true, tile)
		if img == nil || m != nil && *m != *img {
			return nil
		}
		m = img
	}
	return m
}

// separated returns the colour input of the Separate Color node whose RGB output i feeds in, nil when it is fed otherwise.
func separated(in *input, i int) *input {
	if in == nil || in.src == nil {
		return nil
	}
	n := in.src.node
	switch {
	case n.idname == "ShaderNodeSeparateRGB":
	case n.idname == "ShaderNodeSeparateColor" && n.v.Get("storage").Int("mode") == 0:
	default:
		return nil
	}
	if i >= len(n.out) || n.out[i] != in.src {
		return nil
	}
	return n.socket("Color", "Image")
}
