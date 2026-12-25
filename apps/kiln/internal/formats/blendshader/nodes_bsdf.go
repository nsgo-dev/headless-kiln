package blendshader

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
)

// The remaining shaders, reduced to glTF's lobes as Cycles' svm/closure.h sets up their closures: the Sheen BSDF to the sheen lobe, the Translucent BSDF to diffuse transmission, the Subsurface Scattering node to the subsurface lobe, and the BSDFs glTF has no lobe for (Toon, Hair, Principled Hair) to the nearest one, reported. Volume shaders give the extinction glTF's volume attenuation draws; the shaders of worlds and lights, Background and Emission, give the light they emit. The input nodes Cycles fills only on curves, points, particles and volume grids read as Cycles reads them on a mesh.

func init() {
	register(sheenBSDF, "ShaderNodeBsdfSheen")
	register(translucentBSDF, "ShaderNodeBsdfTranslucent")
	register(subsurfaceNode, "ShaderNodeSubsurfaceScattering")
	register(toonBSDF, "ShaderNodeBsdfToon")
	register(hairBSDF, "ShaderNodeBsdfHair")
	register(principledHairBSDF, "ShaderNodeBsdfHairPrincipled")
	register(eeveeSpecular, "ShaderNodeEeveeSpecular")
	register(holdout, "ShaderNodeHoldout")
	register(rayPortal, "ShaderNodeBsdfRayPortal")
	register(shaderToRGB, "ShaderNodeShaderToRGB")
	register(background, "ShaderNodeBackground")
	register(volumeNode, "ShaderNodeVolumeAbsorption", "ShaderNodeVolumeScatter")
	register(volumeCoefficients, "ShaderNodeVolumeCoefficients")
	register(principledVolume, "ShaderNodeVolumePrincipled")
	register(meshlessInfo, "ShaderNodeHairInfo", "ShaderNodePointInfo", "ShaderNodeVolumeInfo")
	register(particleInfo, "ShaderNodeParticleInfo")
	register(lightFalloff, "ShaderNodeLightFalloff")
	register(iesTexture, "ShaderNodeTexIES")
}

// sheenBSDF is the Sheen BSDF as glTF's sheen layer of its colour and roughness, over a black opaque base, so mixed with another BSDF it adds its sheen to that BSDF's base.
func sheenBSDF(x *nc) {
	col, rough, n := x.get("Color"), x.get("Roughness"), x.bsdfNormal("Normal")
	x.approx("layer", "drawn as glTF's sheen layer over the base of what it is mixed with, black on its own")
	r := x.cout()
	x.run(func(e *ectx) {
		c := bsdf(1, vec{}, 0, 1, safeNormalize(e.v(n)))
		c.sheen, c.sheenRough, c.sheenTint = 1, clamp01(e.f(rough)), e.v(col)
		e.clos[r] = c
	})
}

// translucentBSDF is the Translucent BSDF as glTF's diffuse transmission: light passes through diffusely in its colour, which is also the colour of the diffuse lobe it shares with reflection.
func translucentBSDF(x *nc) {
	col, n := x.get("Color"), x.bsdfNormal("Normal")
	r := x.cout()
	x.run(func(e *ectx) {
		cv := e.v(col)
		c := bsdf(1, cv, 0, 1, safeNormalize(e.v(n)))
		c.dt, c.dtColor = 1, cv
		e.clos[r] = c
	})
}

// subsurfaceNode is the Subsurface Scattering node as the subsurface lobe of a dielectric of its colour, scale, radius, roughness and IOR.
func subsurfaceNode(x *nc) {
	col, scale, rad := x.get("Color"), x.get("Scale"), x.get("Radius")
	rough, ior := x.get("Roughness"), x.get("IOR")
	n := x.bsdfNormal("Normal")
	r := x.cout()
	x.run(func(e *ectx) {
		c := bsdf(1, e.v(col), 0, clamp01(e.f(rough)), safeNormalize(e.v(n)))
		c.sss, c.sssScale, c.sssRadius = 1, e.f(scale), e.v(rad)
		if v := e.f(ior); v > 0 {
			c.ior = v
		}
		e.clos[r] = c
	})
}

// Toon BSDF components (SHD_TOON_*).
const toonGlossy = 1

// toonBSDF is the Toon BSDF as the smooth BSDF its bands step: a diffuse BSDF, or for its glossy component a metal as rough as its size.
func toonBSDF(x *nc) {
	col, size, n := x.get("Color"), x.get("Size"), x.bsdfNormal("Normal")
	glossy := x.n.v.Int("custom1") == toonGlossy
	what := map[bool]string{false: "diffuse BSDF", true: "metal as rough as its size"}[glossy]
	x.approx("bands "+what, "drawn as a smooth %s; glTF has no toon bands", what)
	r := x.cout()
	x.run(func(e *ectx) {
		if glossy {
			e.clos[r] = bsdf(1, e.v(col), 1, clamp01(e.f(size)), safeNormalize(e.v(n)))
			return
		}
		e.clos[r] = bsdf(1, e.v(col), 0, 1, safeNormalize(e.v(n)))
	})
}

// Hair BSDF components (SHD_HAIR_*).
const hairTransmission = 1

// hairBSDF is the Hair BSDF on a surface: its reflection as a metal of its colour and roughness along the strands, its transmission as diffuse transmission of its colour.
func hairBSDF(x *nc) {
	col, rough := x.get("Color"), x.get("RoughnessU")
	trans := x.n.v.Int("custom1") == hairTransmission
	what := map[bool]string{false: "a metal of its colour", true: "diffuse transmission of its colour"}[trans]
	x.approx("strands "+what, "a hair BSDF on a surface is drawn as %s; glTF has no hair shading", what)
	r := x.cout()
	x.run(func(e *ectx) {
		cv := e.v(col)
		if trans {
			c := bsdf(1, cv, 0, 1, vec{})
			c.dt, c.dtColor = 1, cv
			e.clos[r] = c
			return
		}
		e.clos[r] = bsdf(1, cv, 1, clamp01(e.f(rough)), vec{})
	})
}

// Principled Hair parametrizations and models (NodePrincipledHairParametrization, NodePrincipledHairModel).
const (
	hairReflectance = 0
	hairMelanin     = 1
	hairAbsorption  = 2
	hairChiang      = 0
)

// hairRoughnessScale is Cycles' bsdf_principled_hair_albedo_roughness_scale.
func hairRoughnessScale(x float32) float32 {
	return (((((0.245*x)+5.574)*x-10.73)*x+2.532)*x-0.215)*x + 5.969
}

// principledHairBSDF is the Principled Hair BSDF as a dielectric of the colour its absorption reflects and its roughness: the absorption coefficient as svm/closure.h derives it from the colour, the melanin or itself, turned back into a reflectance by the inverse of bsdf_principled_hair_sigma_from_reflectance.
func principledHairBSDF(x *nc) {
	st := x.n.v.Get("storage")
	param, model := int(st.Int("parametrization")), int(st.Int("model"))
	col, mel, red, tint, abs := x.get("Color"), x.get("Melanin"), x.get("Melanin Redness"), x.get("Tint"), x.get("Absorption Coefficient")
	rough, radial, ior := x.get("Roughness"), x.get("Radial Roughness"), x.get("IOR")
	x.approx("strands", "drawn as a dielectric of the colour its absorption reflects; glTF has no hair shading")
	r := x.cout()
	x.run(func(e *ectx) {
		ro := e.f(rough)
		rr := ro
		if model == hairChiang {
			rr = e.f(radial)
		}
		fromColor := func(c vec) vec {
			k := hairRoughnessScale(rr)
			f := func(v float32) float32 {
				l := float32(math.Log(float64(max(v, 0)))) / k
				return l * l
			}
			return vec{X: f(c.X), Y: f(c.Y), Z: f(c.Z)}
		}
		var sigma vec
		switch param {
		case hairAbsorption:
			sigma = e.v(abs)
		case hairMelanin:
			m := float32(-math.Log(math.Max(1-float64(e.f(mel)), 0.0001)))
			eu, ph := m*(1-e.f(red)), m*e.f(red)
			sigma = vec{X: 0.506, Y: 0.841, Z: 1.653}.Scale(eu).Add(vec{X: 0.343, Y: 0.733, Z: 1.924}.Scale(ph)).Add(fromColor(e.v(tint)))
		default:
			sigma = fromColor(e.v(col))
		}
		k := hairRoughnessScale(rr)
		back := func(s float32) float32 { return float32(math.Exp(-math.Sqrt(math.Max(float64(s), 0)) * float64(k))) }
		c := bsdf(1, vec{X: back(sigma.X), Y: back(sigma.Y), Z: back(sigma.Z)}, 0, clamp01(ro), vec{})
		c.ior = e.f(ior)
		e.clos[r] = c
	})
}

// eeveeSpecular is EEVEE's Specular BSDF, which Cycles does not render, drawn as EEVEE draws it: a dielectric of its base colour whose specular colour is the reflectance at normal incidence, which glTF's specular colour scales from 0.04, with its coat, emission and transparency.
func eeveeSpecular(x *nc) {
	base, spec, rough := x.get("Base Color"), x.get("Specular"), x.get("Roughness")
	emit, transp := x.get("Emissive Color"), x.get("Transparency")
	coat, coatRough := x.get("Clear Coat"), x.get("Clear Coat Roughness")
	n, coatN := x.bsdfNormal("Normal"), x.coatNormal("Clear Coat Normal")
	x.approx("eevee", "Cycles does not render EEVEE's Specular BSDF; it is drawn as EEVEE draws it")
	r := x.cout()
	x.run(func(e *ectx) {
		a := clamp01(1 - e.f(transp))
		c := bsdf(a, e.v(base), 0, clamp01(e.f(rough)), safeNormalize(e.v(n)))
		c.t = 1 - a
		// KHR_materials_specular's colour factor scales the 0.04 a dielectric of IOR 1.5 reflects, and the specular level 0.5 leaves it as it is.
		c.specLevel, c.specTint = 0.5*a, e.v(spec).Scale(25*a)
		c.coat, c.coatRough = clamp01(e.f(coat))*a, clamp01(e.f(coatRough))*a
		c.coatN, c.coatNW = vec{}, 0
		if cn := safeNormalize(e.v(coatN)); !isZero(cn) {
			c.coatN, c.coatNW = cn.Scale(a), a
		}
		c.emit = e.v(emit).Scale(a)
		e.clos[r] = c
	})
}

// holdout cuts the surface out of the render, which glTF can only draw as transparency.
func holdout(x *nc) {
	x.approx("holdout", "drawn as transparent: glTF has no holdout, which cuts the object out of the render")
	r := x.cout()
	x.run(func(e *ectx) { e.clos[r] = closure{t: 1} })
}

// rayPortal passes rays on to another place, which glTF can only draw as transparency of its colour.
func rayPortal(x *nc) {
	col := x.get("Color")
	x.approx("portal", "drawn as transparent: glTF has no ray portal, which sends rays on from its position and direction")
	r := x.cout()
	x.run(func(e *ectx) {
		c := e.v(col)
		e.clos[r] = closure{t: clamp01((c.X + c.Y + c.Z) / 3)}
	})
}

// shaderToRGB is EEVEE's Shader to RGB, which Cycles leaves out, read as the colour a shader shows unlit: its base colour, faded by its transparency, plus its emission.
func shaderToRGB(x *nc) {
	sh := x.shader("Shader")
	x.approx("unlit", "Cycles leaves EEVEE's Shader to RGB out; it reads as the shader's base colour plus emission, unlit")
	col, alpha := x.out("Color"), x.out("Alpha")
	x.run(func(e *ectx) {
		c := e.c(sh)
		l := c.resolve(vec{Z: 1})
		e.vals[col] = l.base.Scale(l.alpha).Add(l.emit)
		e.vals[alpha] = vec{X: l.alpha}
	})
}

// background is the world's light: its colour times its strength.
func background(x *nc) {
	col, s := x.get("Color"), x.get("Strength")
	r := x.cout()
	x.run(func(e *ectx) { e.clos[r] = closure{emit: e.v(col).Scale(e.f(s))} })
}

// volumeNode is the Volume Absorption or Volume Scatter shader: absorption removes one less its colour times its density, scattering its colour times its density, and both count towards the extinction.
func volumeNode(x *nc) {
	col, dens, aniso := x.get("Color"), x.get("Density"), x.get("Anisotropy")
	scatter := x.n.idname == "ShaderNodeVolumeScatter"
	r := x.cout()
	x.run(func(e *ectx) {
		d := max(e.f(dens), 0)
		cv := e.v(col)
		var c closure
		if scatter {
			c.scat = cv.Scale(d)
			c.ext = c.scat
			c.vaniso = max(-1, min(1, e.f(aniso))) * (c.scat.X + c.scat.Y + c.scat.Z) / 3
		} else {
			c.ext = vec{X: 1 - cv.X, Y: 1 - cv.Y, Z: 1 - cv.Z}.Scale(d)
		}
		e.clos[r] = c
	})
}

// volumeCoefficients is the Volume Coefficients shader: its absorption and scattering coefficients, and its emission.
func volumeCoefficients(x *nc) {
	abs, sc, em := x.get("Absorption Coefficients"), x.get("Scatter Coefficients"), x.get("Emission Coefficients")
	r := x.cout()
	x.run(func(e *ectx) {
		var c closure
		c.scat = e.v(sc)
		c.ext = c.scat.Add(e.v(abs))
		c.vemit = e.v(em)
		e.clos[r] = c
	})
}

// principledVolume is the Principled Volume: scattering of its colour times its density, absorption of what neither the colour nor the square root of the absorption colour lets through, and emission of its colour and its blackbody glow. A mesh has none of the grid attributes it can read, so its own inputs are used.
func principledVolume(x *nc) {
	col, dens, absCol, aniso := x.get("Color"), x.get("Density"), x.get("Absorption Color"), x.get("Anisotropy")
	emS, emC := x.get("Emission Strength"), x.get("Emission Color")
	bbI, bbT, temp := x.get("Blackbody Intensity"), x.get("Blackbody Tint"), x.get("Temperature")
	r := x.cout()
	x.run(func(e *ectx) {
		var c closure
		if d := max(e.f(dens), 0); d > 0 {
			cv := e.v(col)
			ac := e.v(absCol)
			sq := func(v float32) float32 { return float32(math.Sqrt(math.Max(float64(v), 0))) }
			a := vec{X: max(1-cv.X, 0) * max(1-sq(ac.X), 0), Y: max(1-cv.Y, 0) * max(1-sq(ac.Y), 0), Z: max(1-cv.Z, 0) * max(1-sq(ac.Z), 0)}
			c.scat = cv.Scale(d)
			c.ext = cv.Add(a).Scale(d)
			c.vaniso = max(-1, min(1, e.f(aniso))) * (c.scat.X + c.scat.Y + c.scat.Z) / 3
		}
		c.vemit = e.v(emC).Scale(max(e.f(emS), 0))
		if b := e.f(bbI); b > 0 {
			// Stefan-Boltzmann's law, as Cycles scales it.
			t := float64(max(e.f(temp), 0))
			k := float32(5.670373e-8 * 1e-6 / math.Pi * (1 + (t*t*t*t-1)*float64(b)))
			bb := blendfunc.Blackbody(float32(t))
			c.vemit = c.vemit.Add(vec{X: bb.X, Y: bb.Y, Z: bb.Z}.Mul(e.v(bbT)).Scale(k))
		}
		e.clos[r] = c
	})
}

// meshlessInfo is the Hair Info, Point Info or Volume Info node on a mesh, where Cycles finds no curve, point or grid and every output reads zero.
func meshlessInfo(x *nc) {
	var regs []int32
	for i := range x.n.out {
		regs = append(regs, x.outReg(i))
	}
	x.run(func(e *ectx) {
		for _, r := range regs {
			e.vals[r] = vec{}
		}
	})
}

// particleInfo is the Particle Info node on an object no particle system instances: Cycles reads its dummy particle, all zero, whose random number is the hash of index 0.
func particleInfo(x *nc) {
	var regs []int32
	for i := range x.n.out {
		regs = append(regs, x.outReg(i))
	}
	rnd := x.n.outIndex("Random")
	random := float32(float64(blendfunc.HashUint2(0, 0)) / float64(math.MaxUint32))
	x.run(func(e *ectx) {
		for i, r := range regs {
			e.vals[r] = vec{}
			if i == rnd {
				e.vals[r] = vec{X: random}
			}
		}
	})
}

// lightFalloff is Cycles' svm_node_light_falloff at one unit from the light, where its three falloffs agree: its strength, softened by its smoothing. The quadratic falloff without smoothing is exact, as a light already falls off with the square of the distance.
func lightFalloff(x *nc) {
	s, smooth := x.get("Strength"), x.get("Smooth")
	if u := x.c.used(x.n); u["Linear"] || u["Constant"] || x.linked("Smooth") || x.n.socket("Smooth") != nil && x.n.socket("Smooth").def.X > 0 {
		x.approx("falloff", "it is read at one unit from the light; glTF lights fall off with the square of the distance, without its linear or constant falloff or its smoothing")
	}
	q, l, k := x.out("Quadratic"), x.out("Linear"), x.out("Constant")
	x.run(func(e *ectx) {
		v := e.f(s)
		if sm := e.f(smooth); sm > 0 {
			v /= sm + 1
		}
		e.vals[q], e.vals[l], e.vals[k] = vec{X: v}, vec{X: v}, vec{X: v}
	})
}

// iesTexture is the IES Texture node without its profile: its strength in every direction.
func iesTexture(x *nc) {
	s := x.get("Strength")
	x.approx("profile", "its photometric profile is left out and the light shines evenly at its strength; glTF lights have no profile (NSGo Game reads an .ies file as a point light's projector)")
	r := x.out("Fac", "Factor")
	x.run(func(e *ectx) { e.vals[r] = vec{X: e.f(s)} })
}
