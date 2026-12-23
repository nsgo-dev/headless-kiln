package blendshader

import "math"

// Input nodes: constants and what the surface gives at the point, ported from Cycles' svm/tex_coord.h, svm/attribute.h, svm/vertex_color.h and svm/fresnel.h and from how Blender's Cycles sync reads the nodes (intern/cycles/blender/shader.cpp).

func init() {
	register(valueNode, "ShaderNodeValue")
	register(rgbNode, "ShaderNodeRGB")
	register(texCoord, "ShaderNodeTexCoord")
	register(uvMapNode, "ShaderNodeUVMap")
	register(attributeNode, "ShaderNodeAttribute")
	register(vertexColorNode, "ShaderNodeVertexColor")
	register(normalNode, "ShaderNodeNormal")
	register(fresnelNode, "ShaderNodeFresnel")
	register(layerWeight, "ShaderNodeLayerWeight")
	register(lightPath, "ShaderNodeLightPath")
}

// lightPath gives the Light Path node's outputs as a Cycles bake shades with them, measured from Blender 5.2's bakes: a camera ray of length one, of no other type, at every depth zero. glTF draws no rays, so a material that tells rays apart is drawn as the camera sees it, which is reported.
func lightPath(x *nc) {
	x.c.once("shader_node", "approx:"+x.n.label, "the Light Path node %s is read as the camera ray a bake shades with (Is Camera Ray and Ray Length 1, the other ray types and the depths 0), since glTF draws no rays", x.n.label)
	regs, vals := make([]int32, len(x.n.out)), make([]float32, len(x.n.out))
	for i, o := range x.n.out {
		regs[i] = x.outReg(i)
		if o.name == "Is Camera Ray" || o.name == "Ray Length" {
			vals[i] = 1
		}
	}
	x.run(func(e *ectx) {
		for i, r := range regs {
			e.vals[r] = vec{X: vals[i]}
		}
	})
}

func valueNode(x *nc) {
	k := vec{}
	if len(x.n.out) > 0 {
		k = vec{X: x.n.out[0].def.X}
	}
	r := x.outReg(0)
	x.run(func(e *ectx) { e.vals[r] = k })
}

func rgbNode(x *nc) {
	k := vec{}
	if len(x.n.out) > 0 {
		k = x.n.out[0].def
	}
	r := x.outReg(0)
	x.run(func(e *ectx) { e.vals[r] = k })
}

// texCoord gives Generated (the mesh's texture space), Normal and Object in object space, UV (the render UV map) and Reflection, which in a bake, seen along the normal, is the normal. Camera and Window need a view a bake has not.
func texCoord(x *nc) {
	x.varies()
	gen, nrm, uv, obj, cam, win, refl := x.out("Generated"), x.out("Normal"), x.out("UV"), x.out("Object"), x.out("Camera"), x.out("Window"), x.out("Reflection")
	used := x.c.used(x.n)
	if used["Generated"] || used["Normal"] || used["Object"] || used["Reflection"] {
		x.c.p.needs.mesh = true
	}
	if used["Camera"] || used["Window"] {
		x.approx("view", "the Camera and Window coordinates have no view in a bake; they read as zero")
	}
	if x.n.v.Deref("id") != nil && used["Object"] {
		x.approx("object", "Object coordinates of another object are read in the material's own object's space")
	}
	x.run(func(e *ectx) {
		p := e.p
		e.vals[gen], e.vals[nrm], e.vals[obj], e.vals[refl] = p.gen, p.Nobj, p.Pobj, p.N
		e.vals[cam], e.vals[win] = vec{}, vec{}
		if len(p.uv) > 0 {
			e.vals[uv] = p.uv[0]
		}
	})
}

// uvIndex returns the program's slot for the named UV map: 0, the render map, for an empty name, else a slot the surface fills with the map of that name.
func (c *compiler) uvIndex(name string) int {
	if name == "" {
		return 0
	}
	c.p.needs.mesh = true
	for i, n := range c.p.uvNames {
		if i > 0 && n == name {
			return i
		}
	}
	c.p.uvNames = append(c.p.uvNames, name)
	return len(c.p.uvNames) - 1
}

// colorIndex returns the program's slot for the named colour attribute, the render one for an empty name.
func (c *compiler) colorIndex(name string) int {
	c.p.needs.mesh = true
	for i, n := range c.p.colorNames {
		if n == name {
			return i
		}
	}
	c.p.colorNames = append(c.p.colorNames, name)
	return len(c.p.colorNames) - 1
}

func uvMapNode(x *nc) {
	x.varies()
	name := ""
	if st := x.n.v.Get("storage"); st.Valid() {
		name = st.String("uv_map")
	}
	i := x.c.uvIndex(name)
	x.c.p.needUV[i] = true
	r := x.out("UV")
	x.run(func(e *ectx) {
		e.vals[r] = vec{}
		if i < len(e.p.uv) {
			e.vals[r] = e.p.uv[i]
		}
	})
}

// attributeNode reads a geometry attribute by name, as a colour attribute when the mesh has one of that name and else as a UV map. Object, instancer and view layer attributes, and the mesh's other generic attributes, are not read.
func attributeNode(x *nc) {
	x.varies()
	name, typ := "", int64(0)
	if st := x.n.v.Get("storage"); st.Valid() {
		name, typ = st.String("name"), st.Int("type")
	}
	col, fac, vecR, alpha := x.out("Color"), x.out("Fac"), x.out("Vector"), x.out("Alpha")
	if typ != 0 {
		x.approx("type", "object, instancer and view layer attributes are not read; %q reads as zero", name)
		x.run(func(e *ectx) {})
		return
	}
	if name == "" {
		x.run(func(e *ectx) {})
		return
	}
	ci, ui := x.c.colorIndex(name), x.c.uvIndex(name)
	x.c.p.attrs = append(x.c.p.attrs, attrSlots{name: name, col: ci, uv: ui})
	x.run(func(e *ectx) {
		s := e.p.s
		switch {
		case s != nil && ci < len(s.cols) && s.cols[ci] != nil:
			c := e.p.col[ci]
			v := vec{X: c[0], Y: c[1], Z: c[2]}
			e.vals[col], e.vals[vecR], e.vals[fac], e.vals[alpha] = v, v, vec{X: (v.X + v.Y + v.Z) / 3}, vec{X: c[3]}
		case s != nil && ui < len(s.uvs) && s.uvs[ui] != nil:
			v := e.p.uv[ui]
			e.vals[col], e.vals[vecR], e.vals[fac], e.vals[alpha] = v, v, vec{X: v.X}, vec{X: 1}
		default:
			e.vals[col], e.vals[vecR], e.vals[fac], e.vals[alpha] = vec{}, vec{}, vec{}, vec{}
		}
	})
}

func vertexColorNode(x *nc) {
	x.varies()
	name := ""
	if st := x.n.v.Get("storage"); st.Valid() {
		name = st.String("layer_name")
	}
	ci := x.c.colorIndex(name)
	x.c.p.needColor[ci] = true
	col, alpha := x.out("Color"), x.out("Alpha")
	x.run(func(e *ectx) {
		e.vals[col], e.vals[alpha] = vec{}, vec{}
		if ci < len(e.p.col) {
			c := e.p.col[ci]
			e.vals[col], e.vals[alpha] = vec{X: c[0], Y: c[1], Z: c[2]}, vec{X: c[3]}
		}
	})
}

// normalNode gives its direction, kept on its Normal output, and that direction's dot product with its input.
func normalNode(x *nc) {
	dir := vec{Z: 1}
	if i := x.n.outIndex("Normal"); i >= 0 {
		dir = x.n.out[i].def
	}
	dir = dir.Normalize()
	in := x.get("Normal")
	nr, dot := x.out("Normal"), x.out("Dot")
	x.run(func(e *ectx) {
		e.vals[nr] = dir
		e.vals[dot] = vec{X: dir.Dot(e.v(in).Normalize())}
	})
}

// fresnelDielectric is Cycles' fresnel_dielectric_cos.
func fresnelDielectric(cosi, eta float32) float32 {
	c := float32(math.Abs(float64(cosi)))
	g := eta*eta - 1 + c*c
	if g > 0 {
		g = float32(math.Sqrt(float64(g)))
		a := (g - c) / (g + c)
		b := (c*(g+c) - 1) / (c*(g-c) + 1)
		return 0.5 * a * a * (1 + b*b)
	}
	return 1
}

// fresnelNode, like a Cycles bake, looks along the point's shading normal, so an unperturbed normal sees the surface head on.
func fresnelNode(x *nc) {
	ior := x.get("IOR")
	n := x.point(srcNormal, "Normal")
	r := x.out("Fac")
	x.varies()
	x.c.p.needs.mesh = true
	x.run(func(e *ectx) {
		eta := max(e.f(ior), 1e-5)
		e.vals[r] = vec{X: fresnelDielectric(e.p.N.Dot(e.v(n)), eta)}
	})
}

func layerWeight(x *nc) {
	blend := x.get("Blend")
	n := x.point(srcNormal, "Normal")
	fr, fa := x.out("Fresnel"), x.out("Facing")
	x.varies()
	x.c.p.needs.mesh = true
	x.run(func(e *ectx) {
		b := e.f(blend)
		nin := e.v(n)
		cosi := e.p.N.Dot(nin)
		eta := max(1-b, 1e-5)
		e.vals[fr] = vec{X: fresnelDielectric(cosi, 1/eta)}
		f := float32(math.Abs(float64(cosi)))
		if b != 0.5 {
			b = min(max(b, 0), 1-1e-5)
			if b < 0.5 {
				b *= 2
			} else {
				b = 0.5 / (1 - b)
			}
			f = float32(math.Pow(float64(f), float64(b)))
		}
		e.vals[fa] = vec{X: 1 - f}
	})
}
