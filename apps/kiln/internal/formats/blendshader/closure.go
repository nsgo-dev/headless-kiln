package blendshader

// closure is a surface shader reduced to the parameters of glTF's lobes: a linear combination of BSDFs, as Mix Shader and Add Shader build it. Every lobe parameter is held as its sum weighted by w, the weight of the opaque BSDFs; t is the weight of transparency and emit the light given off. Mixing shaders by a factor blends their parameters by that factor, as Blender's glTF exporter does for the shaders it reads, and resolve divides the weights out.
type closure struct {
	w, t float32
	emit vec

	base         vec
	metal, rough float32
	// n is the weighted sum of the world-space normals of the BSDFs given one, nw their weight; the others take the point's normal. coatN and coatNW are the same for the coat.
	n, coatN   vec
	nw, coatNW float32

	coat, coatRough, coatIOR float32
	coatTint                 vec

	sheen, sheenRough float32
	sheenTint         vec

	trans, ior float32

	specLevel float32
	specTint  vec

	aniso, anisoRot float32

	film, filmIOR float32

	sss, sssScale float32
	sssRadius     vec

	// dt is the weight of diffuse transmission, as the Translucent BSDF gives it, and dtColor its colour times that weight.
	dt      float32
	dtColor vec

	// ext, scat and vemit are a volume shader's extinction and scattering coefficients and the light it emits, per unit of length; vaniso is the anisotropy of its scattering times the mean of its scattering coefficients.
	ext, scat, vemit vec
	vaniso           float32
}

func (c closure) scale(k float32) closure {
	c.w, c.t, c.emit = c.w*k, c.t*k, c.emit.Scale(k)
	c.base, c.metal, c.rough, c.n, c.nw = c.base.Scale(k), c.metal*k, c.rough*k, c.n.Scale(k), c.nw*k
	c.coat, c.coatRough, c.coatIOR, c.coatTint, c.coatN, c.coatNW = c.coat*k, c.coatRough*k, c.coatIOR*k, c.coatTint.Scale(k), c.coatN.Scale(k), c.coatNW*k
	c.sheen, c.sheenRough, c.sheenTint = c.sheen*k, c.sheenRough*k, c.sheenTint.Scale(k)
	c.trans, c.ior = c.trans*k, c.ior*k
	c.specLevel, c.specTint = c.specLevel*k, c.specTint.Scale(k)
	c.aniso, c.anisoRot = c.aniso*k, c.anisoRot*k
	c.film, c.filmIOR = c.film*k, c.filmIOR*k
	c.sss, c.sssScale, c.sssRadius = c.sss*k, c.sssScale*k, c.sssRadius.Scale(k)
	c.dt, c.dtColor = c.dt*k, c.dtColor.Scale(k)
	c.ext, c.scat, c.vemit, c.vaniso = c.ext.Scale(k), c.scat.Scale(k), c.vemit.Scale(k), c.vaniso*k
	return c
}

func (c closure) add(d closure) closure {
	c.w, c.t, c.emit = c.w+d.w, c.t+d.t, c.emit.Add(d.emit)
	c.base, c.metal, c.rough, c.n, c.nw = c.base.Add(d.base), c.metal+d.metal, c.rough+d.rough, c.n.Add(d.n), c.nw+d.nw
	c.coat, c.coatRough, c.coatIOR, c.coatTint, c.coatN, c.coatNW = c.coat+d.coat, c.coatRough+d.coatRough, c.coatIOR+d.coatIOR, c.coatTint.Add(d.coatTint), c.coatN.Add(d.coatN), c.coatNW+d.coatNW
	c.sheen, c.sheenRough, c.sheenTint = c.sheen+d.sheen, c.sheenRough+d.sheenRough, c.sheenTint.Add(d.sheenTint)
	c.trans, c.ior = c.trans+d.trans, c.ior+d.ior
	c.specLevel, c.specTint = c.specLevel+d.specLevel, c.specTint.Add(d.specTint)
	c.aniso, c.anisoRot = c.aniso+d.aniso, c.anisoRot+d.anisoRot
	c.film, c.filmIOR = c.film+d.film, c.filmIOR+d.filmIOR
	c.sss, c.sssScale, c.sssRadius = c.sss+d.sss, c.sssScale+d.sssScale, c.sssRadius.Add(d.sssRadius)
	c.dt, c.dtColor = c.dt+d.dt, c.dtColor.Add(d.dtColor)
	c.ext, c.scat, c.vemit, c.vaniso = c.ext.Add(d.ext), c.scat.Add(d.scat), c.vemit.Add(d.vemit), c.vaniso+d.vaniso
	return c
}

// lobes are a closure's parameters at one point, with the weights divided out: what a texel of the baked maps holds.
type lobes struct {
	base                     vec
	alpha, metal, rough      float32
	n                        vec
	emit                     vec
	coat, coatRough, coatIOR float32
	coatTint, coatN          vec
	sheenRough               float32
	// sheen is the sheen colour, the Principled BSDF's weight times its tint.
	sheen           vec
	trans, ior      float32
	specLevel       float32
	specTint        vec
	aniso, anisoRot float32
	film, filmIOR   float32
	sss, sssScale   float32
	sssRadius       vec
	// dt is the diffuse transmission and dtColor its colour.
	dt      float32
	dtColor vec
	// occlusion is the material's occlusion there, which no closure carries.
	occlusion float32
}

// resolve divides out the closure's weights: alpha is what transparency leaves, and a closure with no opaque BSDF is black, as an emission alone is. n is the shading normal the BSDFs' normals average to, the point's own when they have none.
func (c closure) resolve(pointN vec) lobes {
	l := lobes{alpha: clamp01(1 - c.t), emit: c.emit, n: pointN, coatN: pointN, rough: 1, ior: 1.5, specLevel: 0.5, specTint: vec{X: 1, Y: 1, Z: 1}, coatIOR: 1.5, coatTint: vec{X: 1, Y: 1, Z: 1}, filmIOR: 1.33}
	if c.w <= 0 {
		return l
	}
	k := 1 / c.w
	l.base, l.metal, l.rough = c.base.Scale(k), c.metal*k, c.rough*k
	if n := safeNormalize(c.n.Add(pointN.Scale(c.w - c.nw))); !isZero(n) {
		l.n = n
	}
	l.coat, l.coatRough, l.coatIOR, l.coatTint = c.coat*k, c.coatRough*k, c.coatIOR*k, c.coatTint.Scale(k)
	if n := safeNormalize(c.coatN.Add(pointN.Scale(c.w - c.coatNW))); !isZero(n) {
		l.coatN = n
	}
	l.sheen, l.sheenRough = c.sheenTint.Scale(k), c.sheenRough*k
	if c.sheen > 0 {
		l.sheenRough = c.sheenRough / c.sheen
	}
	l.trans, l.ior = c.trans*k, c.ior*k
	l.specLevel, l.specTint = c.specLevel*k, c.specTint.Scale(k)
	l.aniso, l.anisoRot = c.aniso*k, c.anisoRot*k
	l.film, l.filmIOR = c.film*k, c.filmIOR*k
	l.sss, l.sssScale, l.sssRadius = c.sss*k, c.sssScale*k, c.sssRadius.Scale(k)
	l.dt = c.dt * k
	if c.dt > 0 {
		l.dtColor = c.dtColor.Scale(1 / c.dt)
	}
	return l
}

// bsdf is one opaque BSDF of weight w with the parameters glTF draws it with; a zero n is the point's own normal.
func bsdf(w float32, base vec, metal, rough float32, n vec) closure {
	c := closure{w: w, base: base.Scale(w), metal: metal * w, rough: rough * w}
	c.ior, c.specLevel, c.specTint = 1.5*w, 0.5*w, vec{X: w, Y: w, Z: w}
	c.coatIOR, c.coatTint, c.filmIOR = 1.5*w, vec{X: w, Y: w, Z: w}, 1.33*w
	c.setNormal(n, w)
	return c
}

// setNormal gives the closure normal n at weight w, unless n is zero; the coat takes it too.
func (c *closure) setNormal(n vec, w float32) {
	c.n, c.nw, c.coatN, c.coatNW = vec{}, 0, vec{}, 0
	if !isZero(n) {
		c.n, c.nw, c.coatN, c.coatNW = n.Scale(w), w, n.Scale(w), w
	}
}

// principledNames maps the Principled BSDF's Blender 4 and 5 input names to those of the same inputs before 4.0, which the node had until then.
var principledNames = map[string][]string{
	"Base Color":           {"Base Color"},
	"Subsurface Weight":    {"Subsurface Weight", "Subsurface"},
	"Subsurface Radius":    {"Subsurface Radius"},
	"Subsurface Scale":     {"Subsurface Scale"},
	"Metallic":             {"Metallic"},
	"Roughness":            {"Roughness"},
	"IOR":                  {"IOR"},
	"Alpha":                {"Alpha"},
	"Normal":               {"Normal"},
	"Specular IOR Level":   {"Specular IOR Level", "Specular"},
	"Specular Tint":        {"Specular Tint"},
	"Anisotropic":          {"Anisotropic"},
	"Anisotropic Rotation": {"Anisotropic Rotation"},
	"Transmission Weight":  {"Transmission Weight", "Transmission"},
	"Coat Weight":          {"Coat Weight", "Clearcoat"},
	"Coat Roughness":       {"Coat Roughness", "Clearcoat Roughness"},
	"Coat IOR":             {"Coat IOR"},
	"Coat Tint":            {"Coat Tint"},
	"Coat Normal":          {"Coat Normal", "Clearcoat Normal"},
	"Sheen Weight":         {"Sheen Weight", "Sheen"},
	"Sheen Roughness":      {"Sheen Roughness"},
	"Sheen Tint":           {"Sheen Tint"},
	"Emission Color":       {"Emission Color", "Emission"},
	"Emission Strength":    {"Emission Strength"},
	"Thin Film Thickness":  {"Thin Film Thickness"},
	"Thin Film IOR":        {"Thin Film IOR"},
}

func init() {
	register(principledBSDF, "ShaderNodeBsdfPrincipled")
	register(diffuseBSDF, "ShaderNodeBsdfDiffuse")
	register(glossyBSDF, "ShaderNodeBsdfAnisotropic", "ShaderNodeBsdfGlossy", "ShaderNodeBsdfMetallic")
	register(glassBSDF, "ShaderNodeBsdfGlass", "ShaderNodeBsdfRefraction")
	register(transparentBSDF, "ShaderNodeBsdfTransparent")
	register(emission, "ShaderNodeEmission")
	register(mixShader, "ShaderNodeMixShader")
	register(addShader, "ShaderNodeAddShader")
}

// pin returns the Principled BSDF's input by its current name, or by the name it had before 4.0; a missing input takes def.
func pin(x *nc, name string, def vec) operand {
	in := x.n.socket(principledNames[name]...)
	if in == nil {
		return operand{kind: srcConst, k: def, from: sockColor, to: sockColor}
	}
	return x.in(in)
}

func principledBSDF(x *nc) {
	base := pin(x, "Base Color", vec{X: 0.8, Y: 0.8, Z: 0.8})
	metal, rough, ior, alpha := pin(x, "Metallic", vec{}), pin(x, "Roughness", vec{X: 0.5}), pin(x, "IOR", vec{X: 1.5}), pin(x, "Alpha", vec{X: 1})
	n := x.bsdfNormal("Normal")
	sss, sssR, sssS := pin(x, "Subsurface Weight", vec{}), pin(x, "Subsurface Radius", vec{X: 1, Y: 0.2, Z: 0.1}), pin(x, "Subsurface Scale", vec{X: 0.05})
	spec, specTint := pin(x, "Specular IOR Level", vec{X: 0.5}), pin(x, "Specular Tint", vec{X: 1, Y: 1, Z: 1})
	aniso, anisoRot := pin(x, "Anisotropic", vec{}), pin(x, "Anisotropic Rotation", vec{})
	trans := pin(x, "Transmission Weight", vec{})
	coat, coatRough, coatIOR, coatTint := pin(x, "Coat Weight", vec{}), pin(x, "Coat Roughness", vec{X: 0.03}), pin(x, "Coat IOR", vec{X: 1.5}), pin(x, "Coat Tint", vec{X: 1, Y: 1, Z: 1})
	coatN := x.coatNormal(principledNames["Coat Normal"]...)
	sheen, sheenRough, sheenTint := pin(x, "Sheen Weight", vec{}), pin(x, "Sheen Roughness", vec{X: 0.5}), pin(x, "Sheen Tint", vec{X: 1, Y: 1, Z: 1})
	emitC, emitS := pin(x, "Emission Color", vec{}), pin(x, "Emission Strength", vec{X: 1})
	film, filmIOR := pin(x, "Thin Film Thickness", vec{}), pin(x, "Thin Film IOR", vec{X: 1.33})
	// Before 4.0 the sheen tint was a float mixing white towards the base colour, and the specular tint likewise; they read here as grey colours.
	clip := x.c.g.clip
	if clip != nil && clip.bsdf != x.n {
		clip = nil
	}
	if clip != nil && !x.c.varies(alpha) {
		clip.folded = true
	}
	r := x.cout()
	x.run(func(e *ectx) {
		a := clamp01(e.f(alpha))
		t := 1 - a
		switch {
		case clip != nil && clip.folded:
			a = 0
			if clip.keeps(e.f(alpha)) {
				a = 1
			}
			t = 1 - a
		case clip != nil:
			// The alpha is the alpha before the clip, which glTF's mask cuts, and the BSDF is drawn whole where the mask keeps it; where it cuts, the BSDF's own values keep the edges of filtered maps from darkening.
			a = 1
		}
		c := bsdf(a, e.v(base), clamp01(e.f(metal)), clamp01(e.f(rough)), safeNormalize(e.v(n)))
		c.t = t
		c.ior = e.f(ior) * a
		c.sss, c.sssScale, c.sssRadius = clamp01(e.f(sss))*a, e.f(sssS)*a, e.v(sssR).Scale(a)
		c.specLevel, c.specTint = max(e.f(spec), 0)*a, e.v(specTint).Scale(a)
		c.aniso, c.anisoRot = clamp01(e.f(aniso))*a, e.f(anisoRot)*a
		c.trans = clamp01(e.f(trans)) * a
		c.coat, c.coatRough, c.coatIOR, c.coatTint = max(e.f(coat), 0)*a, clamp01(e.f(coatRough))*a, e.f(coatIOR)*a, e.v(coatTint).Scale(a)
		c.coatN, c.coatNW = vec{}, 0
		if cn := safeNormalize(e.v(coatN)); !isZero(cn) {
			c.coatN, c.coatNW = cn.Scale(a), a
		}
		sw := max(e.f(sheen), 0)
		c.sheen, c.sheenRough, c.sheenTint = sw*a, clamp01(e.f(sheenRough))*sw*a, e.v(sheenTint).Scale(sw*a)
		c.emit = e.v(emitC).Scale(e.f(emitS) * a)
		c.film, c.filmIOR = max(e.f(film), 0)*a, e.f(filmIOR)*a
		e.clos[r] = c
	})
}

func diffuseBSDF(x *nc) {
	col, n := x.get("Color"), x.bsdfNormal("Normal")
	x.approx("spec", "a Diffuse BSDF is drawn with glTF's dielectric specular at roughness 1")
	r := x.cout()
	x.run(func(e *ectx) {
		c := bsdf(1, e.v(col), 0, 1, safeNormalize(e.v(n)))
		e.clos[r] = c
	})
}

// glossyBSDF reads Glossy (Anisotropic) and Metallic BSDFs as glTF metals of their colour, roughness and anisotropy.
func glossyBSDF(x *nc) {
	col := x.get("Color", "Base Color")
	rough, aniso, rot := x.get("Roughness"), x.get("Anisotropy"), x.get("Rotation")
	n := x.bsdfNormal("Normal")
	if x.n.idname == "ShaderNodeBsdfMetallic" {
		// custom2 is the Fresnel type: F82 tint (0) or physical conductor (1), whose complex IOR glTF has no term for.
		if x.n.v.Int("custom2") == 1 {
			x.approx("ior", "a physical conductor's complex IOR is drawn as a metal of its base colour")
		} else if x.linked("Edge Tint") || x.n.socket("Edge Tint") != nil && x.n.socket("Edge Tint").def != (vec{X: 1, Y: 1, Z: 1}) {
			x.approx("tint", "the edge tint is left out")
		}
	}
	r := x.cout()
	x.run(func(e *ectx) {
		c := bsdf(1, e.v(col), 1, clamp01(e.f(rough)), safeNormalize(e.v(n)))
		c.aniso, c.anisoRot = clamp01(e.f(aniso)), e.f(rot)
		e.clos[r] = c
	})
}

func glassBSDF(x *nc) {
	col, rough, ior := x.get("Color"), x.get("Roughness"), x.get("IOR")
	n := x.bsdfNormal("Normal")
	if x.n.idname == "ShaderNodeBsdfRefraction" {
		x.approx("refl", "a Refraction BSDF is drawn as glass, with its reflection")
	}
	r := x.cout()
	x.run(func(e *ectx) {
		c := bsdf(1, e.v(col), 0, clamp01(e.f(rough)), safeNormalize(e.v(n)))
		c.trans, c.ior = 1, e.f(ior)
		e.clos[r] = c
	})
}

// transparentBSDF is transparency by the average of its colour: white lets everything through, black nothing.
func transparentBSDF(x *nc) {
	col := x.get("Color")
	r := x.cout()
	x.run(func(e *ectx) {
		c := e.v(col)
		e.clos[r] = closure{t: clamp01((c.X + c.Y + c.Z) / 3)}
	})
}

func emission(x *nc) {
	col, s := x.get("Color"), x.get("Strength")
	r := x.cout()
	x.run(func(e *ectx) { e.clos[r] = closure{emit: e.v(col).Scale(e.f(s))} })
}

func mixShader(x *nc) {
	fac := x.get("Fac")
	a, b := x.closure(x.input(1)), x.closure(x.input(2))
	r := x.cout()
	x.run(func(e *ectx) {
		f := clamp01(e.f(fac))
		e.clos[r] = e.c(a).scale(1 - f).add(e.c(b).scale(f))
	})
}

func addShader(x *nc) {
	a, b := x.closure(x.input(0)), x.closure(x.input(1))
	r := x.cout()
	x.run(func(e *ectx) { e.clos[r] = e.c(a).add(e.c(b)) })
}
