package scene

import (
	"math"
	"runtime"
	"slices"
	"sync"
)

// texEval is a TextureStack instantiated at one size, pattern scale and seed. Every field is a pure function of the texel and of the height maps derived before its stage, so rows evaluate in parallel and the output depends only on the inputs and GOARCH.
type texEval struct {
	st *TextureStack
	// w and h are the texture's width and height; ax and ay, the factors (one of them 1) its longer side multiplies periods by so cells stay square on a non-square texture.
	w, h    int
	ax, ay  int
	seed    uint64
	px, py  []int
	derived []texDerived // by stage; stage 0 reads a flat height
	full    texPass
}

// texDerived holds the maps a stage's height-derived references read, nil when no layer of the stage reads one.
type texDerived struct {
	height, slope, curvature, cavity []float64
}

// texPass is the layers one evaluation computes fields for, in order, and the layers whose channels it applies.
type texPass struct {
	fields, writers []int
	heightOnly      bool
}

type texScratch struct {
	field []float64
	src   [][6]float64
	have  []bool
}

func (e *texEval) scratch() *texScratch {
	n := len(e.st.layers)
	return &texScratch{field: make([]float64, n), src: make([][6]float64, n), have: make([]bool, n)}
}

func newTexEval(st *TextureStack, w, h int, scale float64, seed int64) *texEval {
	e := &texEval{st: st, w: w, h: h, ax: max(1, w/h), ay: max(1, h/w), seed: uint64(seed+st.Seed) ^ 0x9e3779b97f4a7c15}
	eff := func(p, floor int) int {
		if p == 0 {
			return 0
		}
		return maxInt(max(floor, 1), int(math.Round(float64(p)*scale)))
	}
	for i := range st.layers {
		l := &st.layers[i]
		e.px = append(e.px, eff(l.period[0], l.floor[0])*e.ax)
		e.py = append(e.py, eff(l.period[1], l.floor[1])*e.ay)
	}
	e.derived = make([]texDerived, len(st.stages)+1)
	for s := 1; s <= len(st.stages); s++ {
		var writers []int
		for i := range st.stages[s-1] {
			if st.layers[i].height != 0 {
				writers = append(writers, i)
			}
		}
		heights := e.heightPass(e.plan(writers, true))
		e.derived[s] = e.derive(heights, s)
	}
	var writers []int
	for i := range st.layers {
		if st.layers[i].writes() {
			writers = append(writers, i)
		}
	}
	e.full = e.plan(writers, false)
	return e
}

// plan returns the pass applying writers: every field they, their masks and the tone read, in layer order.
func (e *texEval) plan(writers []int, heightOnly bool) texPass {
	need := make([]bool, len(e.st.layers))
	var mark func(r int)
	mark = func(r int) {
		if r < 0 || need[r] {
			return
		}
		need[r] = true
		l := &e.st.layers[r]
		mark(l.mask)
		mark(l.warp)
		mark(l.mathWith)
		for _, o := range l.of {
			mark(o)
		}
	}
	for _, w := range writers {
		mark(w)
	}
	if !heightOnly {
		mark(e.st.tone)
	}
	p := texPass{writers: writers, heightOnly: heightOnly}
	for i, n := range need {
		if n {
			p.fields = append(p.fields, i)
		}
	}
	return p
}

// rows runs fn over row bands in parallel.
func (e *texEval) rows(fn func(y0, y1 int)) {
	workers := max(min(runtime.GOMAXPROCS(0), e.h), 1)
	per := (e.h + workers - 1) / workers
	var wg sync.WaitGroup
	for y0 := 0; y0 < e.h; y0 += per {
		wg.Add(1)
		go func(y0, y1 int) {
			defer wg.Done()
			fn(y0, y1)
		}(y0, min(y0+per, e.h))
	}
	wg.Wait()
}

func (e *texEval) heightPass(p texPass) []float64 {
	h := make([]float64, e.w*e.h)
	invW, invH := 1.0/float64(e.w), 1.0/float64(e.h)
	e.rows(func(y0, y1 int) {
		sc := e.scratch()
		var surf texelSurface
		for y := y0; y < y1; y++ {
			v := (float64(y) + 0.5) * invH
			for x := 0; x < e.w; x++ {
				e.texel(&p, sc, x, y, (float64(x)+0.5)*invW, v, &surf)
				h[y*e.w+x] = surf.height
			}
		}
	})
	return h
}

// texel evaluates pass p at texel (x, y), whose centre is (u, v), into out.
func (e *texEval) texel(p *texPass, sc *texScratch, x, y int, u, v float64, out *texelSurface) {
	st := e.st
	clear(sc.have)
	for _, i := range p.fields {
		sc.field[i] = e.field(i, sc, x, y, u, v)
	}
	col, rough, metal, height, emis := st.baseColor, st.baseRough, st.baseMetal, 0.0, st.baseEmis
	for _, i := range p.writers {
		l := &st.layers[i]
		f := sc.field[i]
		cov := l.opacity
		if l.mask != refNone {
			cov *= e.ref(l.mask, l.stage, x, y, sc)
		}
		if l.height != 0 {
			// The explicit conversions keep each product rounded on its own, as on GOARCHes without fused multiply-add, so the original presets match their pre-stack formulas there exactly.
			if cov == 1 {
				height += float64(l.height * f)
			} else {
				height += float64(l.height * f * cov)
			}
		}
		if p.heightOnly {
			continue
		}
		if len(l.color) > 0 {
			c, a := rampColorEx(l.color, l.colorPos, l.rampInterp, f, cov)
			if l.hasHSV {
				c = applyHSV(c, l.hsv)
			}
			if l.hasBC {
				c = applyBrightnessContrast(c, l.bc)
			}
			col = blendColor(l.blend, col, c, a)
		} else if l.hasHSV || l.hasBC {
			c := col
			if l.hasHSV {
				c = applyHSV(c, l.hsv)
			}
			if l.hasBC {
				c = applyBrightnessContrast(c, l.bc)
			}
			col = blendColor(l.blend, col, c, cov*clampF64(f, 0, 1))
		}
		if len(l.rough) > 0 {
			r, a := rampValue(l.rough, f, cov)
			rough = mixValue(rough, r, a)
		}
		if len(l.metal) > 0 {
			m, a := rampValue(l.metal, f, cov)
			metal = mixValue(metal, m, a)
		}
		if len(l.emissive) > 0 {
			c, a := rampColorEx(l.emissive, l.emissivePos, l.rampInterp, f, cov)
			emis = blendColor(l.blend, emis, c, a)
		}
	}
	out.colorLin = clampRGB(col)
	out.roughness = rough
	out.metallic = metal
	out.height = height
	out.emissiveLin = clampRGB(emis)
	out.detailTone = 0
	if st.tone != refNone {
		out.detailTone = (sc.field[st.tone] - 0.5) * st.toneGain
	}
}

// rampColor returns the colour a layer paints at field value f and its coverage: one colour covers where f is high, a ramp of colours is selected by f.
func rampColor(stops [][3]float64, f, cov float64) ([3]float64, float64) {
	if len(stops) == 1 {
		return stops[0], cov * f
	}
	i, t := rampIndex(len(stops), f)
	return lerpRGB(stops[i], stops[i+1], t), cov
}

func rampValue(stops []float64, f, cov float64) (float64, float64) {
	if len(stops) == 1 {
		return stops[0], cov * f
	}
	i, t := rampIndex(len(stops), f)
	return lerpF64(stops[i], stops[i+1], t), cov
}

// rampIndex returns the segment of an n-stop ramp holding f and the position within it; a field outside 0..1 extends the end segments, so two stops lerp by f itself.
func rampIndex(n int, f float64) (int, float64) {
	s := f * float64(n-1)
	i := clampInt(int(math.Floor(s)), 0, n-2)
	return i, s - float64(i)
}

func mixValue(dst, v, a float64) float64 {
	if a == 1 {
		return v
	}
	return lerpF64(dst, v, a)
}

func blendColor(mode int, dst, c [3]float64, a float64) [3]float64 {
	var target [3]float64
	switch mode {
	case blendMultiply:
		for k := range 3 {
			dst[k] *= lerpF64(1, c[k], a)
		}
		return dst
	case blendAdd:
		for k := range 3 {
			dst[k] += c[k] * a
		}
		return dst
	case blendScreen:
		for k := range 3 {
			target[k] = 1 - (1-dst[k])*(1-c[k])
		}
	case blendOverlay:
		for k := range 3 {
			if dst[k] < 0.5 {
				target[k] = 2 * dst[k] * c[k]
			} else {
				target[k] = 1 - 2*(1-dst[k])*(1-c[k])
			}
		}
	case blendDarken:
		for k := range 3 {
			target[k] = min(dst[k], c[k])
		}
	case blendLighten:
		for k := range 3 {
			target[k] = max(dst[k], c[k])
		}
	case blendSoftLight:
		for k := range 3 {
			sc := 1 - (1-dst[k])*(1-c[k])
			target[k] = (1-dst[k])*dst[k]*c[k] + dst[k]*sc
		}
	case blendColorDodge:
		for k := range 3 {
			switch {
			case dst[k] <= 0:
				target[k] = 0
			case c[k] >= 1:
				target[k] = 1
			default:
				target[k] = min(1.0, dst[k]/(1.0-c[k]))
			}
		}
	case blendColorBurn:
		for k := range 3 {
			switch {
			case dst[k] >= 1:
				target[k] = 1
			case c[k] <= 0:
				target[k] = 0
			default:
				target[k] = max(0.0, 1.0-(1.0-dst[k])/c[k])
			}
		}
	case blendDifference:
		for k := range 3 {
			target[k] = math.Abs(dst[k] - c[k])
		}
	case blendExclusion:
		for k := range 3 {
			target[k] = dst[k] + c[k] - 2*dst[k]*c[k]
		}
	default:
		target = c
	}
	if a == 1 {
		return target
	}
	return lerpRGB(dst, target, a)
}

func (e *texEval) ref(r, stage, x, y int, sc *texScratch) float64 {
	if r >= 0 {
		return sc.field[r]
	}
	d := &e.derived[stage]
	idx := y*e.w + x
	switch r {
	case refHeight:
		if d.height != nil {
			return d.height[idx]
		}
	case refSlope:
		if d.slope != nil {
			return d.slope[idx]
		}
	case refCurvature:
		if d.curvature != nil {
			return d.curvature[idx]
		}
		return 0.5
	case refCavity:
		if d.cavity != nil {
			return d.cavity[idx]
		}
	}
	return 0
}

func (e *texEval) field(i int, sc *texScratch, x, y int, u, v float64) float64 {
	l := &e.st.layers[i]
	var f float64
	switch l.kind {
	case patSum:
		f = l.bias
		for k, r := range l.of {
			f = f + float64(l.weights[k]*e.ref(r, l.stage, x, y, sc))
		}
	case patProduct:
		f = 1
		for _, r := range l.of {
			f *= e.ref(r, l.stage, x, y, sc)
		}
	default:
		if !sc.have[l.src] {
			sc.src[l.src] = e.generate(i, sc, x, y, u, v)
			sc.have[l.src] = true
		}
		f = sc.src[l.src][l.output]
	}
	if l.hasLevels {
		f = smoothstep(l.levels[0], l.levels[1], f)
	}
	if l.hasMapRange {
		f = evalMapRange(f, l.mapRange, l.mapClamp, l.mapInterp, l.steps)
	}
	if l.mathOp != mathNone {
		b := l.mathVal
		if l.mathWith != refNone {
			b = e.ref(l.mathWith, l.stage, x, y, sc)
		}
		f = evalMathOp(l.mathOp, f, b)
	}
	if l.pow != 0 {
		f = math.Pow(max(f, 0), l.pow)
	}
	if l.steps != 0 && (!l.hasMapRange || l.mapInterp != mapInterpStepped) {
		f = float64(min(int(math.Floor(clampF64(f, 0, 1)*float64(l.steps))), l.steps-1)) / float64(l.steps-1)
	}
	if l.invert {
		f = 1.0 - f
	}
	return f
}

// generate evaluates layer i's generator, returning its outputs in texOutputs order.
func (e *texEval) generate(i int, sc *texScratch, x, y int, u, v float64) [6]float64 {
	l := &e.st.layers[i]
	px, py := e.px[i], e.py[i]
	seed := e.seed ^ l.seed
	warp := 0.0
	if l.warp != refNone {
		warp = (e.ref(l.warp, l.stage, x, y, sc) - 0.5) * l.warpAmt
		if l.kind != patStripes && l.kind != patWave {
			u += warp / float64(px)
			v += warp / float64(py)
		}
	}
	switch l.kind {
	case patNoise:
		return [6]float64{periodicValueNoiseAniso(u, v, px, py, seed)}
	case patFBM:
		if l.lacunarity == 2 && l.gain == 0.5 {
			return [6]float64{periodicFBMAniso(u, v, px, py, l.octaves, seed)}
		}
		return [6]float64{periodicFBMCustom(u, v, px, py, l.octaves, l.lacunarity, l.gain, seed)}
	case patPerlin:
		return [6]float64{periodicPerlinFBM(u, v, px, py, l.octaves, l.lacunarity, l.gain, seed)}
	case patMusgrave:
		return [6]float64{periodicMusgrave(u, v, px, py, l.octaves, l.lacunarity, l.gain, seed)}
	case patRidged:
		return [6]float64{periodicRidged(u, v, px, py, l.octaves, l.lacunarity, l.gain, seed)}
	case patHeteroTerrain:
		return [6]float64{periodicHeteroTerrain(u, v, px, py, l.octaves, l.lacunarity, l.gain, seed)}
	case patVoronoi:
		// Voronoi cells are round: one period, the column count, on both axes of a square texture.
		return periodicVoronoiEx(u, v, px, px/e.ax*e.ay, seed, l.metric, l.smoothness)
	case patBricks, patTiles, patPlanks:
		b := texBricks(l, u, v, px, py, seed)
		return [6]float64{b[0], b[1], b[2], b[3]}
	case patStripes:
		p := u * float64(px)
		if py != 0 {
			p += v * float64(py)
		}
		if l.warp != refNone {
			p += warp
		}
		t := p - math.Floor(p)
		switch l.wave {
		case 1:
			return [6]float64{1 - math.Abs(2*t-1)}
		case 2:
			return [6]float64{t}
		case 3:
			if t < l.width {
				return [6]float64{1}
			}
			return [6]float64{}
		}
		return [6]float64{0.5 + 0.5*math.Sin(p*2.0*math.Pi)}
	case patWave:
		return texWave(l, u, v, px, py, seed, warp)
	case patChecker:
		return [6]float64{texChecker(u, v, px, py)}
	case patGradient:
		fx := u*float64(px) - math.Floor(u*float64(px))
		fy := v*float64(py) - math.Floor(v*float64(py))
		return [6]float64{1 - clampF64(math.Hypot(fx-0.5, fy-0.5)*2, 0, 1)}
	case patLinearGradient:
		return [6]float64{texLinearGradient(u, v, px, py, l.angle)}
	case patSphericalGradient:
		return [6]float64{texSphericalGradient(u, v, px, py)}
	case patDiagonalGradient:
		return [6]float64{texDiagonalGradient(u, v, px, py)}
	case patScratches:
		return [6]float64{texScratches(l, u, v, px, py, seed)}
	case patWeave:
		h, weft := texWeave(u, v, float64(px), float64(px/e.ax*e.ay))
		return [6]float64{h, weft}
	}
	return [6]float64{}
}

// texBricks evaluates a bricks, tiles or planks grid of px columns and py rows: height (a bevelled profile, lowered per cell by jitter), mask (1 on a cell, 0 in the gap), cell (a random value per cell) and edge (0 at a cell's border to 1 at its middle). Gap and bevel are fractions of the shorter cell side.
func texBricks(l *texLayer, u, v float64, px, py int, seed uint64) [4]float64 {
	cols, rows := float64(px), float64(py)
	gy := v * rows
	row := math.Floor(gy)
	fy := gy - row
	ri := modInt(int(row), py)
	var shift float64
	if l.kind == patPlanks {
		shift = hash2D(ri, 0, seed^0x5eed5eed)
	} else {
		s := float64(ri) * l.offset
		shift = s - math.Floor(s)
	}
	gx := u*cols + shift
	col := math.Floor(gx)
	fx := gx - col
	ci := modInt(int(col), px)
	side := min(1/cols, 1/rows)
	d := min(min(fx, 1-fx)/cols, min(fy, 1-fy)/rows) / side
	half := l.gap / 2
	mask := 1.0
	if half > 0 {
		mask = smoothstep(half-0.01, half+0.01, d)
	}
	edge := 1.0
	if l.bevel > 0 {
		edge = clampF64((d-half)/l.bevel, 0, 1)
	} else if d < half {
		edge = 0
	}
	cell := hash2D(ci, ri, seed^0xb71c4e5d)
	height := smoothstep(0, 1, edge) * (1 - l.jitter*cell)
	return [4]float64{height, mask, cell, clampF64((d-half)/(0.5-half), 0, 1)}
}

// texScratches draws count straight scratches per cell, each a random segment of up to length cells at angle plus a random turn of up to jitter half-turns, returning the strongest within width cells of (u, v).
func texScratches(l *texLayer, u, v float64, px, py int, seed uint64) float64 {
	x, y := u*float64(px), v*float64(py)
	cx, cy := int(math.Floor(x)), int(math.Floor(y))
	best := 0.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx, ny := cx+dx, cy+dy
			wx, wy := modInt(nx, px), modInt(ny, py)
			for k := range l.count {
				s := seed + uint64(k)*0x100000001b3
				ox := float64(nx) + hash2D(wx, wy, s^0x1)
				oy := float64(ny) + hash2D(wx, wy, s^0x2)
				ang := l.angle + (hash2D(wx, wy, s^0x3)-0.5)*l.jitter*math.Pi
				half := l.length * 0.5 * (0.5 + 0.5*hash2D(wx, wy, s^0x4))
				dc, ds := math.Cos(ang), math.Sin(ang)
				rx, ry := x-ox, y-oy
				t := clampF64(rx*dc+ry*ds, -half, half)
				ex, ey := rx-t*dc, ry-t*ds
				if dist := math.Sqrt(ex*ex + ey*ey); dist < l.width {
					best = max(best, (1-dist/l.width)*(0.5+0.5*hash2D(wx, wy, s^0x5)))
				}
			}
		}
	}
	return best
}

// texWeave is a plain weave of tu warp threads across U and tv weft threads down V: the thread height and 1 where the weft passes over.
func texWeave(u, v, tu, tv float64) (float64, float64) {
	gu := u * tu
	gv := v * tv
	iu := int(math.Floor(gu))
	iv := int(math.Floor(gv))
	fu := gu - float64(iu)
	fv := gv - float64(iv)
	if ((iu + iv) & 1) == 0 {
		// Warp thread passes over: arched across fu, gentle dip across fv.
		arch := math.Sin(fu * math.Pi)
		cross := 0.35 + 0.65*math.Sin(fv*math.Pi)
		return arch * cross, 0.0
	}
	arch := math.Sin(fv * math.Pi)
	cross := 0.35 + 0.65*math.Sin(fu*math.Pi)
	return arch * cross, 1.0
}

// derive computes the height-derived maps stage s reads from heights.
func (e *texEval) derive(heights []float64, s int) texDerived {
	var kinds [5]bool
	for i := range e.st.layers {
		l := &e.st.layers[i]
		if l.stage != s {
			continue
		}
		for _, r := range append(slices.Clone(l.of), l.mask, l.warp, l.mathWith) {
			if r < 0 && r != refNone {
				kinds[-r] = true
			}
		}
	}
	var d texDerived
	if kinds[-refHeight] {
		d.height = normalizedHeight(heights)
	}
	if kinds[-refSlope] {
		d.slope = e.slopeMap(heights)
	}
	if kinds[-refCurvature] || kinds[-refCavity] {
		d.curvature, d.cavity = e.curvatureMaps(heights)
	}
	return d
}

func normalizedHeight(h []float64) []float64 {
	lo, hi := slices.Min(h), slices.Max(h)
	out := make([]float64, len(h))
	if hi > lo {
		for i, v := range h {
			out[i] = (v - lo) / (hi - lo)
		}
	}
	return out
}

// slopeMap is the height gradient's magnitude relative to the steepest texel.
func (e *texEval) slopeMap(h []float64) []float64 {
	n, mx, my := e.w, e.w-1, e.h-1
	out := make([]float64, e.w*e.h)
	e.rows(func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range n {
				gx := h[y*n+(x+1)&mx] - h[y*n+(x-1)&mx]
				gy := h[((y+1)&my)*n+x] - h[((y-1)&my)*n+x]
				out[y*n+x] = math.Sqrt(gx*gx+gy*gy) * 0.5
			}
		}
	})
	if m := slices.Max(out); m > 0 {
		for i := range out {
			out[i] /= m
		}
	}
	return out
}

// curvatureMaps compares the height with its periodic box blur over a radius of 1/64 of the texture's shorter side: curvature is 0.5 on flat ground, above on ridges and below in hollows; cavity is 0 except in hollows, reaching 1 in the deepest. Both are relative to the largest departure.
func (e *texEval) curvatureMaps(h []float64) ([]float64, []float64) {
	n, mx, my := e.w, e.w-1, e.h-1
	r := max(1, min(e.w, e.h)/64)
	inv := 1.0 / float64(2*r+1)
	tmp := make([]float64, e.w*e.h)
	blur := make([]float64, e.w*e.h)
	e.rows(func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range n {
				var s float64
				for k := -r; k <= r; k++ {
					s += h[y*n+(x+k)&mx]
				}
				tmp[y*n+x] = s * inv
			}
		}
	})
	e.rows(func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range n {
				var s float64
				for k := -r; k <= r; k++ {
					s += tmp[((y+k)&my)*n+x]
				}
				blur[y*n+x] = h[y*n+x] - s*inv
			}
		}
	})
	m := 0.0
	for _, d := range blur {
		m = max(m, math.Abs(d))
	}
	curv := make([]float64, len(blur))
	cav := make([]float64, len(blur))
	for i, d := range blur {
		curv[i] = 0.5
		if m > 0 {
			curv[i] = 0.5 + 0.5*d/m
			cav[i] = clampF64(-d/m, 0, 1)
		}
	}
	return curv, cav
}
