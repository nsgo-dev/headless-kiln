package sceneexportmtlx

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// A texture graph exports as procedural MaterialX nodes the engine evaluates itself, so its 3D sampling and vector math stay live on any mesh. The arithmetic (sums, shaping, ramps, blends, vector math) maps node for node; the samplers are MaterialX's own noise3d, fractal3d and worleynoise3d, whose noise differs from Kiln's in its hash and so matches it in character, not texel for texel. The flat tile's 2D patterns and the maps derived over it have no MaterialX counterpart, so a graph using them bakes with kiln texture instead.

// mval is a value in the network: the node computing it, or a constant of one or three components.
type mval struct {
	node string
	c    []float64
}

func cval(c ...float64) mval { return mval{c: c} }

// isConst reports whether v is the constant k.
func (v mval) isConst(k float64) bool { return v.node == "" && len(v.c) == 1 && v.c[0] == k }

func (v mval) in(name string) MtlxIn {
	if v.node != "" {
		return MtlxLink(name, v.node)
	}
	return mtlxNum(name, v.c...)
}

// texGraphMtlx maps one texture graph onto the builder.
type texGraphMtlx struct {
	b    *mtlxBuilder
	st   *sceneassembly.TextureStack
	vals map[int]mval
	pos  string // the shared object-space position node
	err  error
}

func (x *texGraphMtlx) fail(i int, format string, args ...any) mval {
	if x.err == nil {
		name := x.st.Layers[i].Name()
		if name == "" {
			name = fmt.Sprint(i)
		}
		x.err = fmt.Errorf("materialx: node %s: %s", name, fmt.Sprintf(format, args...))
	}
	return cval(0)
}

func (x *texGraphMtlx) add(name, def string, ins ...MtlxIn) mval {
	return mval{node: x.b.Add(name, def, ins...)}
}

func (x *texGraphMtlx) binF(name, def string, a, b mval) mval {
	return x.add(name, def, a.in("in1"), b.in("in2"))
}

func (x *texGraphMtlx) clampF(name string, v mval, lo, hi float64) mval {
	return x.add(name, "ND_clamp_float", v.in("in"), mtlxNum("low", lo), mtlxNum("high", hi))
}

// mix is lerp(bg, fg, t), as MaterialX's mix computes fg*t + bg*(1-t).
func (x *texGraphMtlx) mix(name, def string, bg, fg, t mval) mval {
	if t.isConst(1) {
		return fg
	}
	return x.add(name, def, fg.in("fg"), bg.in("bg"), t.in("mix"))
}

// ifZero is 0 where field d is 0 and v elsewhere.
func (x *texGraphMtlx) ifZero(name string, d, v mval) mval {
	return x.add(name, "ND_ifequal_float", d.in("value1"), mtlxNum("value2", 0), mtlxNum("in1", 0), v.in("in2"))
}

// component is component k of vector v.
func (x *texGraphMtlx) component(name string, v mval, k int) mval {
	if v.node == "" {
		return cval(v.c[k])
	}
	return x.add(name+"_"+string("xyz"[k]), "ND_extract_vector3", v.in("in"), mtlxNum("index", float64(k)))
}

// divide is a/b by component, a component over a zero divisor being 0 as the evaluator makes it rather than the engine's infinity or NaN.
func (x *texGraphMtlx) divide(name string, a, b mval) mval {
	if b.node == "" && !slices.Contains(b.c, 0) {
		return x.add(name, "ND_divide_vector3", a.in("in1"), b.in("in2"))
	}
	var q [3]mval
	for k := range q {
		bk := x.component(name+"_b", b, k)
		if bk.isConst(0) {
			q[k] = cval(0)
			continue
		}
		ak := x.component(name+"_a", a, k)
		switch {
		case bk.node == "" && ak.node == "":
			q[k] = cval(ak.c[0] / bk.c[0])
		case bk.node == "":
			q[k] = x.binF(name+"_div", "ND_divide_float", ak, bk)
		default:
			q[k] = x.ifZero(name+"_guard", bk, x.binF(name+"_div", "ND_divide_float", ak, bk))
		}
	}
	return x.add(name, "ND_combine3_vector3", q[0].in("in1"), q[1].in("in2"), q[2].in("in3"))
}

// point is the point 3D sampler l reads: its vector or the object-space position, offset by its seed and scaled by its frequency.
func (x *texGraphMtlx) point(i int, l *sceneassembly.TexLayer) mval {
	var p mval
	if l.Vector != sceneassembly.RefNone {
		p = x.value(l.Vector)
	} else {
		if x.pos == "" {
			x.pos = x.b.Add("position", "ND_position_vector3", mtlxStr("space", "object"))
		}
		p = mval{node: x.pos}
	}
	// MaterialX noise takes no seed, so the seed moves the point to another part of the noise.
	if seed := uint64(x.st.Seed) ^ l.Seed; seed != 0 {
		var off [3]float64
		for k := range off {
			seed += 0x9e3779b97f4a7c15
			z := (seed ^ seed>>30) * 0xbf58476d1ce4e5b9
			z = (z ^ z>>27) * 0x94d049bb133111eb
			off[k] = float64((z^z>>31)%4096) + 0.5
		}
		p = x.add(l.Name()+"_seed", "ND_add_vector3", p.in("in1"), mtlxNum("in2", off[:]...))
	}
	if l.Freq != 1 {
		p = x.add(l.Name()+"_freq", "ND_multiply_vector3FA", p.in("in1"), mtlxNum("in2", l.Freq))
	}
	return p
}

// value is node i's value, a field or a vector, adding the nodes computing it the first time.
func (x *texGraphMtlx) value(i int) mval {
	if v, ok := x.vals[i]; ok {
		return v
	}
	l := &x.st.Layers[i]
	name := l.Name()
	var v mval
	switch l.Kind {
	case sceneassembly.PatField:
		v = x.value(l.Of[0])
	case sceneassembly.PatUV:
		// Kiln's v runs down the texture, MaterialX's up.
		tc := x.add(name+"_texcoord", "ND_texcoord_vector2", mtlxNum("index", 0))
		flip := x.add(name+"_flip", "ND_place2d_vector2", tc.in("texcoord"), mtlxNum("scale", 1, -1), mtlxNum("offset", 0, -1))
		v = x.add(name, "ND_convert_vector2_vector3", flip.in("in"))
	case sceneassembly.PatPosition, sceneassembly.PatNormal:
		def, space := "ND_position_vector3", "object"
		if l.Kind == sceneassembly.PatNormal {
			def = "ND_normal_vector3"
		}
		if l.Space == sceneassembly.SpaceWorld {
			space = "world"
		}
		v = x.add(name, def, mtlxStr("space", space))
	case sceneassembly.PatVector:
		v = cval(l.Value[:]...)
	case sceneassembly.PatCombine:
		v = x.add(name, "ND_combine3_vector3", x.value(l.Of[0]).in("in1"), x.value(l.Of[1]).in("in2"), x.value(l.Of[2]).in("in3"))
	case sceneassembly.PatSeparate:
		v = x.add(name, "ND_extract_vector3", x.value(l.Of[0]).in("in"), mtlxNum("index", float64(l.Output)))
	case sceneassembly.PatVMath:
		a := x.value(l.Of[0])
		b := x.value(l.Of[len(l.Of)-1])
		def := map[int]string{
			sceneassembly.VAdd: "ND_add_vector3", sceneassembly.VSubtract: "ND_subtract_vector3", sceneassembly.VMultiply: "ND_multiply_vector3",
			sceneassembly.VCross: "ND_crossproduct_vector3", sceneassembly.VDot: "ND_dotproduct_vector3", sceneassembly.VDistance: "ND_distance_vector3",
			sceneassembly.VNormalize: "ND_normalize_vector3", sceneassembly.VAbs: "ND_absval_vector3", sceneassembly.VLength: "ND_magnitude_vector3",
		}[l.VOp]
		switch {
		case l.VOp == sceneassembly.VDivide:
			v = x.divide(name, a, b)
		case l.VOp == sceneassembly.VScale:
			v = x.add(name, "ND_multiply_vector3FA", a.in("in1"), mtlxNum("in2", l.Factor))
		case sceneassembly.VNormalize == l.VOp || sceneassembly.VAbs == l.VOp || sceneassembly.VLength == l.VOp:
			v = x.add(name, def, a.in("in"))
		default:
			v = x.add(name, def, a.in("in1"), b.in("in2"))
		}
	case sceneassembly.PatNoise3D:
		v = x.add(name, "ND_noise3d_float", mtlxNum("amplitude", 0.5), mtlxNum("pivot", 0.5), x.point(i, l).in("position"))
	case sceneassembly.PatFBM3D:
		// Kiln's fbm3d is the octaves' mean in [0, 1]; fractal3d sums signed octaves, so it is halved over the amplitudes' sum and lifted by a half.
		norm, amp := 0.0, 1.0
		for range l.Octaves {
			norm += amp
			amp *= l.Gain
		}
		f := x.add(name+"_fractal", "ND_fractal3d_float", mtlxNum("amplitude", 0.5/norm), mtlxNum("octaves", float64(l.Octaves)), mtlxNum("lacunarity", l.Lacunarity), mtlxNum("diminish", l.Gain), x.point(i, l).in("position"))
		v = x.clampF(name, x.binF(name+"_lift", "ND_add_float", f, cval(0.5)), 0, 1)
	case sceneassembly.PatVoronoi3D:
		// Kiln scatters one point in the middle 0.7 of each cell, as worleynoise3d does at jitter 0.7.
		p := x.point(i, l)
		switch l.Output {
		case 0:
			v = x.clampF(name, x.add(name+"_f1", "ND_worleynoise3d_float", p.in("position"), mtlxNum("jitter", 0.7), mtlxNum("style", 0)), 0, 1)
		case 1:
			d := x.add(name+"_f", "ND_worleynoise3d_vector2", p.in("position"), mtlxNum("jitter", 0.7), mtlxNum("style", 0))
			f1 := x.add(name+"_f1", "ND_extract_vector2", d.in("in"), mtlxNum("index", 0))
			f2 := x.add(name+"_f2", "ND_extract_vector2", d.in("in"), mtlxNum("index", 1))
			v = x.clampF(name, x.binF(name+"_edge", "ND_subtract_float", f2, f1), 0, 1)
		default:
			v = x.add(name, "ND_worleynoise3d_float", p.in("position"), mtlxNum("jitter", 0.7), mtlxNum("style", 1))
		}
	case sceneassembly.PatSolid:
		v = cval(1)
	case sceneassembly.PatSum:
		v = cval(l.Bias)
		for k, r := range l.Of {
			term := x.value(r)
			if l.Weights[k] != 1 {
				term = x.binF(name+"_w", "ND_multiply_float", term, cval(l.Weights[k]))
			}
			if v.isConst(0) {
				v = term
			} else {
				v = x.binF(name+"_sum", "ND_add_float", v, term)
			}
		}
	case sceneassembly.PatProduct:
		v = x.value(l.Of[0])
		for _, r := range l.Of[1:] {
			v = x.binF(name+"_product", "ND_multiply_float", v, x.value(r))
		}
	default:
		if sceneassembly.IsDerivedMap(l.Kind) {
			return x.fail(i, "maps derived over the flat tile have no MaterialX counterpart; bake the graph with kiln texture")
		}
		return x.fail(i, "the flat tile's 2D patterns have no MaterialX counterpart; sample 3D noise instead, or bake the graph with kiln texture")
	}
	if !l.Vec && l.Kind != sceneassembly.PatField {
		v = x.shape(i, l, v)
	}
	x.vals[i] = v
	return v
}

// shape applies field l's levels, mapRange, math, pow, steps and invert to f, in the order the evaluator does.
func (x *texGraphMtlx) shape(i int, l *sceneassembly.TexLayer, f mval) mval {
	name := l.Name()
	if l.HasLevels {
		f = x.add(name+"_levels", "ND_smoothstep_float", f.in("in"), mtlxNum("low", l.Levels[0]), mtlxNum("high", l.Levels[1]))
	}
	if l.HasMapRange {
		r := l.MapRange
		switch {
		case l.MapInterp != sceneassembly.MapInterpLinear:
			return x.fail(i, "only a linear mapRange exports")
		case r[0] == r[1]:
			f = cval(r[2])
		default:
			f = x.add(name+"_map", "ND_remap_float", f.in("in"), mtlxNum("inlow", r[0]), mtlxNum("inhigh", r[1]), mtlxNum("outlow", r[2]), mtlxNum("outhigh", r[3]))
			if l.MapClamp {
				f = x.clampF(name+"_mapclamp", f, min(r[2], r[3]), max(r[2], r[3]))
			}
		}
	}
	if l.MathOp != sceneassembly.MathNone {
		b := cval(l.MathVal)
		if l.MathWith != sceneassembly.RefNone {
			b = x.value(l.MathWith)
		}
		switch l.MathOp {
		case sceneassembly.MathAbs, sceneassembly.MathSin, sceneassembly.MathCos:
			def := map[int]string{sceneassembly.MathAbs: "ND_absval_float", sceneassembly.MathSin: "ND_sin_float", sceneassembly.MathCos: "ND_cos_float"}[l.MathOp]
			f = x.add(name+"_math", def, f.in("in"))
		case sceneassembly.MathFract:
			f = x.binF(name+"_fract", "ND_modulo_float", f, cval(1))
		case sceneassembly.MathSnap:
			// The evaluator snaps to 0 on a zero step, where floor(f/0)*0 is not a number.
			if b.isConst(0) {
				f = cval(0)
				break
			}
			q := x.add(name+"_snap", "ND_floor_float", x.binF(name+"_div", "ND_divide_float", f, b).in("in"))
			f = x.binF(name+"_snapped", "ND_multiply_float", q, b)
			if b.node != "" {
				f = x.ifZero(name+"_snapguard", b, f)
			}
		case sceneassembly.MathMin:
			f = x.binF(name+"_min", "ND_min_float", f, b)
		case sceneassembly.MathMax:
			f = x.binF(name+"_max", "ND_max_float", f, b)
		default:
			return x.fail(i, "math %s has no MaterialX counterpart", "pingpong")
		}
	}
	if l.Pow != 0 {
		f = x.binF(name+"_pow", "ND_power_float", x.binF(name+"_pos", "ND_max_float", f, cval(0)), cval(l.Pow))
	}
	if l.Steps != 0 && (!l.HasMapRange || l.MapInterp != sceneassembly.MapInterpStepped) {
		n := float64(l.Steps)
		q := x.add(name+"_step", "ND_floor_float", x.binF(name+"_steps", "ND_multiply_float", x.clampF(name+"_unit", f, 0, 1), cval(n)).in("in"))
		f = x.binF(name+"_stepped", "ND_divide_float", x.binF(name+"_top", "ND_min_float", q, cval(n-1)), cval(n-1))
	}
	if l.Invert {
		f = x.binF(name+"_invert", "ND_subtract_float", cval(1), f)
	}
	return f
}

// ramp is the value a paint step's ramp of stops (one component each for a float channel, three for a colour) takes at field f, and its coverage, as the evaluator's rampColorEx and rampValue compute them.
func (x *texGraphMtlx) ramp(i int, name string, stops [][]float64, pos []float64, interp int, f, cov mval) (mval, mval) {
	def := "ND_mix_float"
	if len(stops[0]) == 3 {
		def = "ND_mix_color3"
	}
	n := len(stops)
	if n == 1 {
		if cov.isConst(1) {
			return cval(stops[0]...), f
		}
		return cval(stops[0]...), x.binF(name+"_cover", "ND_multiply_float", cov, f)
	}
	if interp != sceneassembly.RampLinear {
		return x.fail(i, "only a linear ramp exports"), cov
	}
	// The stops mix in turn, each segment's weight clamped so a field in one segment leaves the others at their ends; evenly spaced stops extend their end segments past 0 and 1, as the evaluator's do.
	out := cval(stops[0]...)
	for k := range n - 1 {
		var t mval
		if len(pos) == 0 {
			t = x.binF(name+"_seg", "ND_subtract_float", x.binF(name+"_scaled", "ND_multiply_float", f, cval(float64(n-1))), cval(float64(k)))
			switch {
			case n == 2:
			case k == 0:
				t = x.binF(name+"_upto", "ND_min_float", t, cval(1))
			case k == n-2:
				t = x.binF(name+"_from", "ND_max_float", t, cval(0))
			default:
				t = x.clampF(name+"_t", t, 0, 1)
			}
		} else {
			if pos[k+1] <= pos[k] {
				return x.fail(i, "ramp stops sharing a position do not export"), cov
			}
			t = x.clampF(name+"_t", x.add(name+"_seg", "ND_remap_float", f.in("in"), mtlxNum("inlow", pos[k]), mtlxNum("inhigh", pos[k+1]), mtlxNum("outlow", 0), mtlxNum("outhigh", 1)), 0, 1)
		}
		out = x.mix(name+"_ramp", def, out, cval(stops[k+1]...), t)
	}
	return out, cov
}

// blend is colour c painted over dst at coverage a in blend mode, as the evaluator's blendColor paints it.
func (x *texGraphMtlx) blend(i int, name string, mode int, dst, c, a mval) mval {
	switch mode {
	case sceneassembly.BlendMultiply:
		return x.add(name+"_multiply", "ND_multiply_color3", dst.in("in1"), x.mix(name+"_tint", "ND_mix_color3", cval(1, 1, 1), c, a).in("in2"))
	case sceneassembly.BlendAdd:
		return x.add(name+"_add", "ND_add_color3", dst.in("in1"), x.add(name+"_scaled", "ND_multiply_color3FA", c.in("in1"), a.in("in2")).in("in2"))
	case sceneassembly.BlendScreen:
		return x.add(name+"_screen", "ND_screen_color3", c.in("fg"), dst.in("bg"), a.in("mix"))
	case sceneassembly.BlendDifference:
		return x.add(name+"_difference", "ND_difference_color3", c.in("fg"), dst.in("bg"), a.in("mix"))
	case sceneassembly.BlendDarken, sceneassembly.BlendLighten:
		def := "ND_min_color3"
		if mode == sceneassembly.BlendLighten {
			def = "ND_max_color3"
		}
		return x.mix(name+"_paint", "ND_mix_color3", dst, x.add(name+"_target", def, dst.in("in1"), c.in("in2")), a)
	case 0:
		return x.mix(name+"_paint", "ND_mix_color3", dst, c, a)
	}
	return x.fail(i, "blend %s has no MaterialX counterpart; use mix, multiply, add, screen, darken, lighten or difference", sceneassembly.TexBlends[mode])
}

func colorStops(cs [][3]float64) [][]float64 {
	out := make([][]float64, len(cs))
	for i, c := range cs {
		out[i] = []float64{c[0], c[1], c[2]}
	}
	return out
}

func valueStops(vs []float64) [][]float64 {
	out := make([][]float64, len(vs))
	for i, v := range vs {
		out[i] = []float64{v}
	}
	return out
}

// TextureGraphMtlx maps texture graph st onto a MaterialX network of shader (MtlxOpenPBR when empty, or MtlxStandardSurface): its paint steps paint the base colour, roughness, metalness and emission from the file's base values, and its height bends the normal through heighttonormal at the file's bump. It returns notes on what the network leaves out, and an error naming the first node MaterialX cannot express.
func TextureGraphMtlx(st *sceneassembly.TextureStack, shader string) (MtlxGraph, []string, error) {
	md, ok := MtlxModels[MtlxShader(shader)]
	if !ok {
		return MtlxGraph{}, nil, fmt.Errorf("materialx: unknown shader %q", shader)
	}
	if !st.Graph {
		return MtlxGraph{}, nil, fmt.Errorf("materialx: %q is a layer stack of 2D patterns; MaterialX export takes a texture graph", st.Name)
	}
	b := &mtlxBuilder{used: map[string]bool{}, cache: map[string]string{}, sh: map[string]MtlxIn{}}
	// Graph outputs take the names of the shader inputs they feed, so no node may take one.
	for _, in := range []string{md.baseColor, md.roughness, md.metalness, md.emitColor, md.normal} {
		if in != "" {
			b.used[in] = true
		}
	}
	x := &texGraphMtlx{b: b, st: st, vals: map[int]mval{}}
	col, rough, metal, emis := cval(st.BaseColor[:]...), cval(st.BaseRough), cval(st.BaseMetal), cval(st.BaseEmis[:]...)
	height := mval{}
	for i := range st.Layers {
		l := &st.Layers[i]
		if l.Kind != sceneassembly.PatField {
			continue
		}
		name := fmt.Sprintf("paint%d", i)
		f := x.value(i)
		if l.Height != 0 {
			height = f
			continue
		}
		cov := cval(l.Opacity)
		if l.Mask != sceneassembly.RefNone {
			m := x.value(l.Mask)
			if cov.isConst(1) {
				cov = m
			} else {
				cov = x.binF(name+"_mask", "ND_multiply_float", cov, m)
			}
		}
		if l.HasHSV || l.HasBC {
			x.fail(i, "hsv and brightnessContrast do not export")
		}
		if len(l.Color) > 0 {
			c, a := x.ramp(i, name+"_color", colorStops(l.Color), l.ColorPos, l.RampInterp, f, cov)
			col = x.blend(i, name+"_color", l.Blend, col, c, a)
		}
		if len(l.Rough) > 0 {
			r, a := x.ramp(i, name+"_roughness", valueStops(l.Rough), nil, sceneassembly.RampLinear, f, cov)
			rough = x.mix(name+"_roughness", "ND_mix_float", rough, r, a)
		}
		if len(l.Metal) > 0 {
			m, a := x.ramp(i, name+"_metallic", valueStops(l.Metal), nil, sceneassembly.RampLinear, f, cov)
			metal = x.mix(name+"_metallic", "ND_mix_float", metal, m, a)
		}
		if len(l.Emissive) > 0 {
			c, a := x.ramp(i, name+"_emissive", colorStops(l.Emissive), l.EmissivePos, l.RampInterp, f, cov)
			emis = x.blend(i, name+"_emissive", l.Blend, emis, c, a)
		}
	}
	if x.err != nil {
		return MtlxGraph{}, nil, x.err
	}

	// Channels the maps clamp, the network clamps too.
	b.Set(md.base, 1)
	setC := func(input, name string, v mval) {
		if v.node == "" {
			b.Set(input, v.c...)
			return
		}
		b.connect(input, x.add(name, "ND_clamp_color3FA", v.in("in"), mtlxNum("low", 0), mtlxNum("high", 1)).node)
	}
	setF := func(input, name string, v mval, lo, hi float64) {
		if v.node == "" {
			b.Set(input, v.c...)
			return
		}
		b.connect(input, x.clampF(name, v, lo, hi).node)
	}
	setC(md.baseColor, "base_color_out", col)
	setF(md.roughness, "roughness_out", rough, 0.04, 1)
	setF(md.metalness, "metalness_out", metal, 0, 1)
	b.Set(md.ior, 1.5)
	if emis.node != "" || slices.ContainsFunc(emis.c, func(c float64) bool { return c != 0 }) {
		setC(md.emitColor, "emission_out", emis)
		b.Set(md.emitAmount, 1)
	}
	var notes []string
	if height.node != "" {
		hn := x.add("height_normal", "ND_heighttonormal_vector3", height.in("in"), mtlxNum("scale", st.Spec.BumpStrength))
		b.connect(md.normal, x.add("normal_map", "ND_normalmap_float", hn.in("in")).node)
		notes = append(notes, "the height bends the normal through MaterialX's heighttonormal at the file's bump, which scales the slope otherwise than the baked normal map")
	}
	if st.Occlusion > 0 {
		notes = append(notes, "MaterialX surface shaders have no ambient occlusion input, so occlusion is left out")
	}
	// A shaping step that folds a field to a constant, such as a zero snap step, leaves the nodes computing the field unread.
	for {
		read := map[string]bool{}
		for _, o := range b.g.Outs {
			read[o.From] = true
		}
		for _, n := range b.g.Nodes {
			for _, in := range n.Ins {
				read[in.From] = true
			}
		}
		count := len(b.g.Nodes)
		if b.g.Nodes = slices.DeleteFunc(b.g.Nodes, func(n MtlxNode) bool { return !read[n.Name] }); len(b.g.Nodes) == count {
			break
		}
	}
	b.g.Shader.Def = md.def
	for _, p := range MtlxDefs[md.def].ins {
		if in, ok := b.sh[p.name]; ok {
			b.g.Shader.Ins = append(b.g.Shader.Ins, in)
		}
	}
	slices.SortStableFunc(b.g.Outs, func(p, q MtlxIn) int {
		return slices.IndexFunc(b.g.Shader.Ins, func(in MtlxIn) bool { return in.Name == p.Name }) - slices.IndexFunc(b.g.Shader.Ins, func(in MtlxIn) bool { return in.Name == q.Name })
	})
	return b.g, notes, nil
}
