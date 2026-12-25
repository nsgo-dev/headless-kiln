package blendshader

// glTF gives every texture its own UV map (texCoord) and transform (KHR_texture_transform), so a map that is an image as it is, sampled on a UV map through a constant Mapping, stays there, as Blender's exporter writes it, beside maps on other UV maps and maps baked over the render one.

// maxUVSet is the highest UV map of a mesh, by its index in Mesh.UVs, that a kept image is sampled through, as NSGo Game's materials read no more than two.
const maxUVSet = 1

// uvSource returns the UV map o gives, "" for the render one; ok is false when it gives anything else.
func uvSource(o *output) (name string, ok bool) {
	if o == nil {
		return "", false
	}
	if renderUV(o) {
		return "", true
	}
	st := o.node.v.Get("storage")
	switch o.node.idname {
	case "ShaderNodeUVMap":
		return st.String("uv_map"), true
	case "ShaderNodeAttribute":
		name = st.String("name")
		return name, (o.name == "Vector" || o.name == "Color") && st.Int("type") == 0 && name != ""
	}
	return "", false
}

// textureUV returns the UV map that v, the vector an image is sampled at, comes from and how a Mapping node moves it, the identity for none; ok is false when it comes from anything but a UV map or through a Mapping that glTF cannot write.
func textureUV(v *output) (name string, t UVTransform, ok bool) {
	t = identityUV
	if v != nil && v.node.idname == "ShaderNodeMapping" {
		m, constant := readMapping(v.node)
		in := v.node.socket("Vector")
		if !constant || in == nil {
			return "", t, false
		}
		v, t = in.src, m.gltf()
	}
	name, ok = uvSource(v)
	return name, t, ok
}

// identityUV leaves UVs as they are.
var identityUV = UVTransform{Scale: [2]float32{1, 1}}

// uvSet returns the index of the UV map of the name among those of the mesh, 0 for the render one (""); ok is false for a name when s does not keep images on other UV maps, when the mesh has no such map, or when a colour attribute takes the name, which an Attribute node reads first.
func (s *Shader) uvSet(name string) (set int, ok bool) {
	if name == "" {
		return 0, true
	}
	if s.kept == nil {
		return 0, false
	}
	for _, c := range s.kept.Colors {
		if c.Name == name {
			return 0, false
		}
	}
	for _, uv := range s.kept.UVs {
		switch {
		case len(uv.Data) != len(s.kept.CornerVerts): // glTF leaves it out
			if uv.Name == name {
				return 0, false
			}
		case uv.Name == name:
			return set, set <= maxUVSet
		default:
			set++
		}
	}
	return 0, false
}

// onUVSets returns the shader baked in place of s for surf when an image names the UV map it is sampled on, which keeps each image that is a map as it is on its own UV map and through its own transform, nil otherwise.
func (s *Shader) onUVSets(surf *Surface) *Shader {
	if surf == nil || s.principled == nil || s.UDIM() {
		return nil
	}
	for n := range s.c.textures {
		if v := n.socket("Vector"); v != nil {
			if name, _, ok := textureUV(v.src); ok && name != "" {
				k := *s
				k.kept = surf.Mesh
				return &k
			}
		}
	}
	return nil
}

// framed reports whether a normal map sampled as m is shades as Blender's: the renderer mirrors its directions where the transform mirrors the texture, and turns anisotropic highlights to the UV map it is on, neither of which Cycles does.
func (s *Shader) framed(m *Map) bool {
	if s.kept == nil {
		return true
	}
	aniso := s.principled.socket(principledNames["Anisotropic"]...)
	flat := aniso == nil || !s.inputVaries("Anisotropic") && s.constant(aniso).X <= 0
	return m.Transform.Scale[0] >= 0 && m.Transform.Scale[1] >= 0 && (m.UVSet == 0 || flat)
}

// bakes returns the nodes the maps that are not images as they are, by channel, are baked from.
func (s *Shader) bakes(varying [numChannels]bool, pass [numChannels]*Map) map[*node]bool {
	seen := map[*node]bool{}
	var walk func(in *input)
	walk = func(in *input) {
		if in == nil || in.src == nil || seen[in.src.node] {
			return
		}
		seen[in.src.node] = true
		for _, next := range in.src.node.in {
			walk(next)
		}
	}
	for ch := range numChannels {
		if varying[ch] && pass[ch] == nil {
			for _, name := range channelInputs[ch] {
				walk(s.principled.socket(principledNames[name]...))
			}
			if ch == chOcclusion {
				walk(s.g.occlusion)
			}
		}
	}
	return seen
}
