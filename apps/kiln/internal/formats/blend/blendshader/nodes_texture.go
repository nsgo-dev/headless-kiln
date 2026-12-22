package blendshader

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
)

// Procedural texture nodes, evaluated by package blendfunc's ports of Cycles' svm/noisetex.h, voronoi.h, wave.h, magic.h, gradient.h, checker.h, brick.h, gabor.h, white_noise.h, radial_tiling.h, blackbody.h and wavelength.h, with the settings and the texture mapping Blender's Cycles sync gives them (intern/cycles/blender/shader.cpp) and the mapping's transform as Cycles builds it (scene/shader_nodes.cpp, TextureMapping).

func init() {
	register(noiseTexture, "ShaderNodeTexNoise")
	register(voronoiTexture, "ShaderNodeTexVoronoi")
	register(waveTexture, "ShaderNodeTexWave")
	register(magicTexture, "ShaderNodeTexMagic")
	register(gradientTexture, "ShaderNodeTexGradient")
	register(checkerTexture, "ShaderNodeTexChecker")
	register(brickTexture, "ShaderNodeTexBrick")
	register(gaborTexture, "ShaderNodeTexGabor")
	register(whiteNoiseTexture, "ShaderNodeTexWhiteNoise")
	register(radialTiling, "ShaderNodeRadialTiling")
	register(blackbodyNode, "ShaderNodeBlackbody")
	register(wavelengthNode, "ShaderNodeWavelength")
}

// texVector returns the operand of a texture node's Vector input: what feeds it, or the point's Generated coordinate, and the texture mapping its storage holds, nil when that mapping leaves the vector as it is.
func (x *nc) texVector(st blend.Value) (operand, func(vec) vec) {
	v := x.point(srcGenerated, "Vector")
	return v, texMapping(st.Sub("base").Sub("tex_mapping"))
}

// texMapping returns the transform of a texture node's mapping (TexMapping), as Cycles' TextureMapping::compute_transform builds it from what Blender's sync reads: the axis projection, then translation, rotation and scale as a point, texture, vector or normal. It returns nil for the identity mapping Cycles skips.
func texMapping(tm blend.Value) func(vec) vec {
	if !tm.Valid() {
		return nil
	}
	loc, rot, size := tm.Floats("loc"), tm.Floats("rot"), tm.Floats("size")
	if len(loc) != 3 || len(rot) != 3 || len(size) != 3 {
		return nil
	}
	proj := [3]int{int(tm.Int("projx")), int(tm.Int("projy")), int(tm.Int("projz"))}
	typ := int(tm.Int("type"))
	if loc[0] == 0 && loc[1] == 0 && loc[2] == 0 && rot[0] == 0 && rot[1] == 0 && rot[2] == 0 && size[0] == 1 && size[1] == 1 && size[2] == 1 && proj == [3]int{1, 2, 3} {
		return nil
	}
	const (
		mapPoint = iota
		mapTexture
		mapVector
		mapNormal
	)
	// The projection: row i of the input takes the axis proj[i] names, none for 0.
	var mm [3][3]float64
	for i, p := range proj {
		if p >= 1 && p <= 3 {
			mm[i][p-1] = 1
		}
	}
	s := [3]float64{size[0], size[1], size[2]}
	if typ == mapTexture || typ == mapNormal {
		// Keep the matrix invertible.
		for i := range s {
			if math.Abs(s[i]) < 1e-5 {
				s[i] = 1e-5
				if size[i] < 0 {
					s[i] = -1e-5
				}
			}
		}
	}
	r := eulerRows(vec{X: float32(rot[0]), Y: float32(rot[1]), Z: float32(rot[2])})
	// m is the 3x4 affine T R S, columns of R scaled by S.
	var m [3][4]float64
	for i := range 3 {
		row := [3]float32{r[i].X, r[i].Y, r[i].Z}
		for j := range 3 {
			m[i][j] = float64(row[j]) * s[j]
		}
		m[i][3] = loc[i]
	}
	switch typ {
	case mapTexture:
		m = invertAffine(m)
	case mapVector:
		m[0][3], m[1][3], m[2][3] = 0, 0, 0
	case mapNormal:
		m[0][3], m[1][3], m[2][3] = 0, 0, 0
		inv := invertAffine(m)
		for i := range 3 {
			for j := range 3 {
				m[i][j] = inv[j][i]
			}
		}
	}
	// The projection applies first: m * mm.
	var f [3][4]float32
	for i := range 3 {
		for j := range 3 {
			var acc float64
			for k := range 3 {
				acc += m[i][k] * mm[k][j]
			}
			f[i][j] = float32(acc)
		}
		f[i][3] = float32(m[i][3])
	}
	normal := typ == mapNormal
	return func(v vec) vec {
		out := vec{
			X: float32(f[0][0]*v.X) + float32(f[0][1]*v.Y) + float32(f[0][2]*v.Z) + f[0][3],
			Y: float32(f[1][0]*v.X) + float32(f[1][1]*v.Y) + float32(f[1][2]*v.Z) + f[1][3],
			Z: float32(f[2][0]*v.X) + float32(f[2][1]*v.Y) + float32(f[2][2]*v.Z) + f[2][3],
		}
		if normal {
			out = safeNormalize(out)
		}
		return out
	}
}

// invertAffine inverts a 3x4 affine transform, returning zero for a singular one.
func invertAffine(m [3][4]float64) [3][4]float64 {
	a := m
	det := a[0][0]*(a[1][1]*a[2][2]-a[1][2]*a[2][1]) - a[0][1]*(a[1][0]*a[2][2]-a[1][2]*a[2][0]) + a[0][2]*(a[1][0]*a[2][1]-a[1][1]*a[2][0])
	var out [3][4]float64
	if det == 0 {
		return out
	}
	id := 1 / det
	out[0][0] = (a[1][1]*a[2][2] - a[1][2]*a[2][1]) * id
	out[0][1] = (a[0][2]*a[2][1] - a[0][1]*a[2][2]) * id
	out[0][2] = (a[0][1]*a[1][2] - a[0][2]*a[1][1]) * id
	out[1][0] = (a[1][2]*a[2][0] - a[1][0]*a[2][2]) * id
	out[1][1] = (a[0][0]*a[2][2] - a[0][2]*a[2][0]) * id
	out[1][2] = (a[0][2]*a[1][0] - a[0][0]*a[1][2]) * id
	out[2][0] = (a[1][0]*a[2][1] - a[1][1]*a[2][0]) * id
	out[2][1] = (a[0][1]*a[2][0] - a[0][0]*a[2][1]) * id
	out[2][2] = (a[0][0]*a[1][1] - a[0][1]*a[1][0]) * id
	for i := range 3 {
		out[i][3] = -(out[i][0]*a[0][3] + out[i][1]*a[1][3] + out[i][2]*a[2][3])
	}
	return out
}

// mapped reads a texture's vector operand through its mapping.
func mapped(e *ectx, v operand, tm func(vec) vec) vec {
	p := e.v(v)
	if tm != nil {
		p = tm(p)
	}
	return p
}

func noiseTexture(x *nc) {
	st := x.n.v.Get("storage")
	v, tm := x.texVector(st)
	w, scale, detail, rough, lac, off, gain, dist := x.get("W"), x.get("Scale"), x.get("Detail"), x.get("Roughness"), x.get("Lacunarity"), x.get("Offset"), x.get("Gain"), x.get("Distortion")
	dims, typ, norm := int(st.Int("dimensions")), blendfunc.NoiseType(st.Int("type")), st.Int("normalize") != 0
	fac, col := x.out("Fac"), x.out("Color")
	x.run(func(e *ectx) {
		p := blendfunc.NoiseTextureParams{Dimensions: dims, Scale: e.f(scale), Distortion: e.f(dist), FractalParams: blendfunc.FractalParams{
			Type: typ, Normalize: norm, Detail: e.f(detail), Roughness: e.f(rough), Lacunarity: e.f(lac), Offset: e.f(off), Gain: e.f(gain),
		}}
		f, c := blendfunc.NoiseTexture(p, mapped(e, v, tm), e.f(w))
		e.vals[fac], e.vals[col] = vec{X: f}, c
	})
}

func voronoiTexture(x *nc) {
	st := x.n.v.Get("storage")
	v, tm := x.texVector(st)
	w, scale, detail, rough, lac, smooth, exp, rnd := x.get("W"), x.get("Scale"), x.get("Detail"), x.get("Roughness"), x.get("Lacunarity"), x.get("Smoothness"), x.get("Exponent"), x.get("Randomness")
	dims, feature, metric, norm := int(st.Int("dimensions")), blendfunc.VoronoiFeature(st.Int("feature")), blendfunc.VoronoiMetric(st.Int("distance")), st.Int("normalize") != 0
	dist, col, pos, wr, rad := x.out("Distance"), x.out("Color"), x.out("Position"), x.out("W"), x.out("Radius")
	x.run(func(e *ectx) {
		r := blendfunc.VoronoiTexture(blendfunc.VoronoiParams{
			Dimensions: dims, Feature: feature, Metric: metric, Normalize: norm, Scale: e.f(scale), Detail: e.f(detail), Roughness: e.f(rough),
			Lacunarity: e.f(lac), Smoothness: e.f(smooth), Exponent: e.f(exp), Randomness: e.f(rnd),
		}, mapped(e, v, tm), e.f(w))
		e.vals[dist], e.vals[col], e.vals[pos], e.vals[wr], e.vals[rad] = vec{X: r.Distance}, r.Color, r.Position, vec{X: r.W}, vec{X: r.Radius}
	})
}

func waveTexture(x *nc) {
	st := x.n.v.Get("storage")
	v, tm := x.texVector(st)
	scale, dist, detail, dscale, drough, phase := x.get("Scale"), x.get("Distortion"), x.get("Detail"), x.get("Detail Scale"), x.get("Detail Roughness"), x.get("Phase Offset")
	typ, bands, rings, profile := blendfunc.WaveType(st.Int("wave_type")), blendfunc.WaveDirection(st.Int("bands_direction")), blendfunc.WaveDirection(st.Int("rings_direction")), blendfunc.WaveProfile(st.Int("wave_profile"))
	col, fac := x.out("Color"), x.out("Fac")
	x.run(func(e *ectx) {
		f := blendfunc.WaveTexture(blendfunc.WaveParams{
			Type: typ, BandsDirection: bands, RingsDirection: rings, Profile: profile, Scale: e.f(scale), Distortion: e.f(dist),
			Detail: e.f(detail), DetailScale: e.f(dscale), DetailRoughness: e.f(drough), PhaseOffset: e.f(phase),
		}, mapped(e, v, tm))
		e.vals[fac], e.vals[col] = vec{X: f}, vec{X: f, Y: f, Z: f}
	})
}

func magicTexture(x *nc) {
	st := x.n.v.Get("storage")
	v, tm := x.texVector(st)
	scale, dist := x.get("Scale"), x.get("Distortion")
	depth := int(st.Int("depth"))
	col, fac := x.out("Color"), x.out("Fac")
	x.run(func(e *ectx) {
		f, c := blendfunc.MagicTexture(mapped(e, v, tm), e.f(scale), depth, e.f(dist))
		e.vals[fac], e.vals[col] = vec{X: f}, c
	})
}

func gradientTexture(x *nc) {
	st := x.n.v.Get("storage")
	v, tm := x.texVector(st)
	typ := blendfunc.GradientType(st.Int("gradient_type"))
	col, fac := x.out("Color"), x.out("Fac")
	x.run(func(e *ectx) {
		f := blendfunc.GradientTexture(typ, mapped(e, v, tm))
		e.vals[fac], e.vals[col] = vec{X: f}, vec{X: f, Y: f, Z: f}
	})
}

func checkerTexture(x *nc) {
	st := x.n.v.Get("storage")
	v, tm := x.texVector(st)
	c1, c2, scale := x.get("Color1"), x.get("Color2"), x.get("Scale")
	col, fac := x.out("Color"), x.out("Fac")
	x.run(func(e *ectx) {
		f, c := blendfunc.CheckerTexture(mapped(e, v, tm), e.f(scale), rgba(e.v(c1)), rgba(e.v(c2)))
		e.vals[fac], e.vals[col] = vec{X: f}, c.RGB()
	})
}

func brickTexture(x *nc) {
	st := x.n.v.Get("storage")
	v, tm := x.texVector(st)
	c1, c2, mortar, scale, msize, msmooth, bias, bw, rh := x.get("Color1"), x.get("Color2"), x.get("Mortar"), x.get("Scale"), x.get("Mortar Size"), x.get("Mortar Smooth"), x.get("Bias"), x.get("Brick Width"), x.get("Row Height")
	offset, squash := float32(st.Float("offset")), float32(st.Float("squash"))
	offFreq, sqFreq := int(st.Int("offset_freq")), int(st.Int("squash_freq"))
	col, fac := x.out("Color"), x.out("Fac")
	x.run(func(e *ectx) {
		f, c := blendfunc.BrickTexture(blendfunc.BrickParams{
			Scale: e.f(scale), MortarSize: e.f(msize), MortarSmooth: e.f(msmooth), Bias: e.f(bias), BrickWidth: e.f(bw), RowHeight: e.f(rh),
			Offset: offset, OffsetFrequency: offFreq, Squash: squash, SquashFrequency: sqFreq,
			Color1: rgba(e.v(c1)), Color2: rgba(e.v(c2)), Mortar: rgba(e.v(mortar)),
		}, mapped(e, v, tm))
		e.vals[fac], e.vals[col] = vec{X: f}, c.RGB()
	})
}

func gaborTexture(x *nc) {
	st := x.n.v.Get("storage")
	v, tm := x.texVector(st)
	scale, freq, aniso, o2, o3 := x.get("Scale"), x.get("Frequency"), x.get("Anisotropy"), x.get("Orientation 2D"), x.get("Orientation 3D")
	typ := blendfunc.GaborType(st.Int("type"))
	val, phase, inten := x.out("Value"), x.out("Phase"), x.out("Intensity")
	x.run(func(e *ectx) {
		r := blendfunc.GaborTexture(blendfunc.GaborParams{Type: typ, Scale: e.f(scale), Frequency: e.f(freq), Anisotropy: e.f(aniso), Orientation2D: e.f(o2), Orientation3D: e.v(o3)}, mapped(e, v, tm))
		e.vals[val], e.vals[phase], e.vals[inten] = vec{X: r.Value}, vec{X: r.Phase}, vec{X: r.Intensity}
	})
}

// whiteNoiseTexture reads its Vector input's own value when nothing feeds it, as Cycles does; it has no texture mapping.
func whiteNoiseTexture(x *nc) {
	v, w := x.get("Vector"), x.get("W")
	dims := int(x.n.v.Int("custom1"))
	val, col := x.out("Value"), x.out("Color")
	x.run(func(e *ectx) {
		f, c := blendfunc.WhiteNoiseTexture(dims, e.v(v), e.f(w))
		e.vals[val], e.vals[col] = vec{X: f}, c
	})
}

func radialTiling(x *nc) {
	norm := x.n.v.Get("storage").Int("normalize") != 0
	v, sides, round := x.get("Vector"), x.get("Sides"), x.get("Roundness")
	coord, id, width, rot := x.out("Segment Coordinates"), x.out("Segment ID"), x.out("Segment Width"), x.out("Segment Rotation")
	x.run(func(e *ectx) {
		r := blendfunc.RadialTiling(e.v(v), e.f(sides), e.f(round), norm)
		e.vals[coord], e.vals[id], e.vals[width], e.vals[rot] = r.SegmentCoordinates, vec{X: r.SegmentID}, vec{X: r.SegmentWidth}, vec{X: r.SegmentRotation}
	})
}

func blackbodyNode(x *nc) {
	t := x.get("Temperature")
	r := x.out("Color")
	x.run(func(e *ectx) { e.vals[r] = blendfunc.Blackbody(e.f(t)) })
}

func wavelengthNode(x *nc) {
	l := x.get("Wavelength")
	r := x.out("Color")
	x.run(func(e *ectx) { e.vals[r] = blendfunc.Wavelength(e.f(l)) })
}
