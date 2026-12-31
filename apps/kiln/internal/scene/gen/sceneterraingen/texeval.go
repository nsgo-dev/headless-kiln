package sceneterraingen

import (
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// texEval is a TextureStack instantiated at one size, pattern scale and seed. Every field is a pure function of the texel and of the height maps derived before its stage, so rows evaluate in parallel and the output depends only on the inputs and GOARCH.
type texEval struct {
	st *sceneassembly.TextureStack
	// w and h are the texture's width and height; ax and ay, the factors (one of them 1) its longer side multiplies periods by so cells stay square on a non-square texture.
	w, h   int
	ax, ay int
	seed   uint64
	// scale multiplies the 3D samplers' frequencies, as it does the patterns' periods.
	scale   float64
	px, py  []int
	derived []texDerived // by stage; stage 0 reads a flat height
	// maps holds each graph node of a derived kind's map over the tile, nil for the other layers.
	maps [][]float64
	full texPass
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
	// vec holds the vector graph nodes' values.
	vec [][3]float64
	// pos and nrm are the surface point and normal a spatial graph samples, indexed by space (object, world).
	pos, nrm [2][3]float64
}

func (e *texEval) scratch() *texScratch {
	n := len(e.st.Layers)
	sc := &texScratch{field: make([]float64, n), src: make([][6]float64, n), have: make([]bool, n)}
	if e.st.Graph {
		sc.vec = make([][3]float64, n)
	}
	return sc
}

func newTexEval(st *sceneassembly.TextureStack, w, h int, scale float64, seed int64) *texEval {
	e := &texEval{st: st, w: w, h: h, ax: max(1, w/h), ay: max(1, h/w), seed: uint64(seed+st.Seed) ^ 0x9e3779b97f4a7c15, scale: scale}
	eff := func(p, floor int) int {
		if p == 0 {
			return 0
		}
		return sceneproctex.MaxInt(max(floor, 1), int(math.Round(float64(p)*scale)))
	}
	for i := range st.Layers {
		l := &st.Layers[i]
		e.px = append(e.px, eff(l.Period[0], l.Floor[0])*e.ax)
		e.py = append(e.py, eff(l.Period[1], l.Floor[1])*e.ay)
	}
	e.derived = make([]texDerived, len(st.Stages)+1)
	for s := 1; s <= len(st.Stages); s++ {
		var writers []int
		for i := range st.Stages[s-1] {
			if st.Layers[i].Height != 0 {
				writers = append(writers, i)
			}
		}
		heights := e.heightPass(e.plan(writers, true))
		e.derived[s] = e.derive(heights, s)
	}
	// A graph's derived nodes read maps of a field; each follows the nodes it reads, so the maps it needs are made before it.
	for i := range st.Layers {
		if l := &st.Layers[i]; sceneassembly.IsDerivedMap(l.Kind) {
			if e.maps == nil {
				e.maps = make([][]float64, len(st.Layers))
			}
			e.maps[i] = e.derivedMap(l, e.fieldPass(l.Of[0]))
		}
	}
	var writers []int
	for i := range st.Layers {
		if st.Layers[i].Writes() {
			writers = append(writers, i)
		}
	}
	e.full = e.plan(writers, false)
	return e
}

// plan returns the pass applying writers: every field they, their masks and the tone read, in layer order.
func (e *texEval) plan(writers []int, heightOnly bool) texPass {
	need := make([]bool, len(e.st.Layers))
	var mark func(r int)
	mark = func(r int) {
		if r < 0 || need[r] {
			return
		}
		need[r] = true
		l := &e.st.Layers[r]
		mark(l.Mask)
		mark(l.Warp)
		mark(l.MathWith)
		mark(l.Vector)
		// A derived node reads its map, made before the pass, not its field.
		if sceneassembly.IsDerivedMap(l.Kind) {
			return
		}
		for _, o := range l.Of {
			mark(o)
		}
	}
	for _, w := range writers {
		mark(w)
	}
	if !heightOnly {
		mark(e.st.Tone)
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
		var surf sceneproctex.TexelSurface
		for y := y0; y < y1; y++ {
			v := (float64(y) + 0.5) * invH
			for x := 0; x < e.w; x++ {
				e.texel(&p, sc, x, y, (float64(x)+0.5)*invW, v, &surf)
				h[y*e.w+x] = surf.Height
			}
		}
	})
	return h
}

// texel evaluates pass p at texel (x, y), whose centre is (u, v), into out.
func (e *texEval) texel(p *texPass, sc *texScratch, x, y int, u, v float64, out *sceneproctex.TexelSurface) {
	st := e.st
	clear(sc.have)
	for _, i := range p.fields {
		sc.field[i] = e.Field(i, sc, x, y, u, v)
	}
	col, rough, metal, height, emis := st.BaseColor, st.BaseRough, st.BaseMetal, 0.0, st.BaseEmis
	for _, i := range p.writers {
		l := &st.Layers[i]
		f := sc.field[i]
		cov := l.Opacity
		if l.Mask != sceneassembly.RefNone {
			cov *= e.Ref(l.Mask, l.Stage, x, y, sc)
		}
		if l.Height != 0 {
			// The explicit conversions keep each product rounded on its own, as on GOARCHes without fused multiply-add, so the original presets match their pre-stack formulas there exactly.
			if cov == 1 {
				height += float64(l.Height * f)
			} else {
				height += float64(l.Height * f * cov)
			}
		}
		if p.heightOnly {
			continue
		}
		if len(l.Color) > 0 {
			c, a := rampColorEx(l.Color, l.ColorPos, l.RampInterp, f, cov)
			if l.HasHSV {
				c = applyHSV(c, l.Hsv)
			}
			if l.HasBC {
				c = applyBrightnessContrast(c, l.Bc)
			}
			col = blendColor(l.Blend, col, c, a)
		} else if l.HasHSV || l.HasBC {
			c := col
			if l.HasHSV {
				c = applyHSV(c, l.Hsv)
			}
			if l.HasBC {
				c = applyBrightnessContrast(c, l.Bc)
			}
			col = blendColor(l.Blend, col, c, cov*scenesculpt.ClampF64(f, 0, 1))
		}
		if len(l.Rough) > 0 {
			r, a := rampValue(l.Rough, f, cov)
			rough = mixValue(rough, r, a)
		}
		if len(l.Metal) > 0 {
			m, a := rampValue(l.Metal, f, cov)
			metal = mixValue(metal, m, a)
		}
		if len(l.Emissive) > 0 {
			c, a := rampColorEx(l.Emissive, l.EmissivePos, l.RampInterp, f, cov)
			emis = blendColor(l.Blend, emis, c, a)
		}
	}
	out.ColorLin = sceneproctex.ClampRGB(col)
	out.Roughness = rough
	out.Metallic = metal
	out.Height = height
	out.EmissiveLin = sceneproctex.ClampRGB(emis)
	out.DetailTone = 0
	if st.Tone != sceneassembly.RefNone {
		out.DetailTone = (sc.field[st.Tone] - 0.5) * st.ToneGain
	}
}

// rampColor returns the colour a layer paints at field value f and its coverage: one colour covers where f is high, a ramp of colours is selected by f.
func rampColor(stops [][3]float64, f, cov float64) ([3]float64, float64) {
	if len(stops) == 1 {
		return stops[0], cov * f
	}
	i, t := rampIndex(len(stops), f)
	return sceneproctex.LerpRGB(stops[i], stops[i+1], t), cov
}

func rampValue(stops []float64, f, cov float64) (float64, float64) {
	if len(stops) == 1 {
		return stops[0], cov * f
	}
	i, t := rampIndex(len(stops), f)
	return sceneproctex.LerpF64(stops[i], stops[i+1], t), cov
}

// rampIndex returns the segment of an n-stop ramp holding f and the position within it; a field outside 0..1 extends the end segments, so two stops lerp by f itself.
func rampIndex(n int, f float64) (int, float64) {
	s := f * float64(n-1)
	i := sceneproctex.ClampInt(int(math.Floor(s)), 0, n-2)
	return i, s - float64(i)
}

func mixValue(dst, v, a float64) float64 {
	if a == 1 {
		return v
	}
	return sceneproctex.LerpF64(dst, v, a)
}

func blendColor(mode int, dst, c [3]float64, a float64) [3]float64 {
	var target [3]float64
	switch mode {
	case sceneassembly.BlendMultiply:
		for k := range 3 {
			dst[k] *= sceneproctex.LerpF64(1, c[k], a)
		}
		return dst
	case sceneassembly.BlendAdd:
		for k := range 3 {
			dst[k] += c[k] * a
		}
		return dst
	case sceneassembly.BlendScreen:
		for k := range 3 {
			target[k] = 1 - (1-dst[k])*(1-c[k])
		}
	case sceneassembly.BlendOverlay:
		for k := range 3 {
			if dst[k] < 0.5 {
				target[k] = 2 * dst[k] * c[k]
			} else {
				target[k] = 1 - 2*(1-dst[k])*(1-c[k])
			}
		}
	case sceneassembly.BlendDarken:
		for k := range 3 {
			target[k] = min(dst[k], c[k])
		}
	case sceneassembly.BlendLighten:
		for k := range 3 {
			target[k] = max(dst[k], c[k])
		}
	case sceneassembly.BlendSoftLight:
		for k := range 3 {
			sc := 1 - (1-dst[k])*(1-c[k])
			target[k] = (1-dst[k])*dst[k]*c[k] + dst[k]*sc
		}
	case sceneassembly.BlendColorDodge:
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
	case sceneassembly.BlendColorBurn:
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
	case sceneassembly.BlendDifference:
		for k := range 3 {
			target[k] = math.Abs(dst[k] - c[k])
		}
	case sceneassembly.BlendExclusion:
		for k := range 3 {
			target[k] = dst[k] + c[k] - 2*dst[k]*c[k]
		}
	default:
		target = c
	}
	if a == 1 {
		return target
	}
	return sceneproctex.LerpRGB(dst, target, a)
}

func (e *texEval) Ref(r, stage, x, y int, sc *texScratch) float64 {
	if r >= 0 {
		return sc.field[r]
	}
	d := &e.derived[stage]
	idx := y*e.w + x
	switch r {
	case sceneassembly.RefHeight:
		if d.height != nil {
			return d.height[idx]
		}
	case sceneassembly.RefSlope:
		if d.slope != nil {
			return d.slope[idx]
		}
	case sceneassembly.RefCurvature:
		if d.curvature != nil {
			return d.curvature[idx]
		}
		return 0.5
	case sceneassembly.RefCavity:
		if d.cavity != nil {
			return d.cavity[idx]
		}
	}
	return 0
}

func (e *texEval) Field(i int, sc *texScratch, x, y int, u, v float64) float64 {
	l := &e.st.Layers[i]
	if l.Vec {
		sc.vec[i] = e.vector(l, sc, u, v)
		return 0
	}
	var f float64
	switch l.Kind {
	case sceneassembly.PatField:
		f = e.Ref(l.Of[0], l.Stage, x, y, sc)
	case sceneassembly.PatHeightMap, sceneassembly.PatSlopeMap, sceneassembly.PatCurvatureMap, sceneassembly.PatCavityMap:
		f = e.maps[i][y*e.w+x]
	case sceneassembly.PatSeparate:
		f = sc.vec[l.Of[0]][l.Output]
	case sceneassembly.PatVMath:
		f = vmathField(l.VOp, sc.vec[l.Of[0]], sc.vec[l.Of[len(l.Of)-1]])
	case sceneassembly.PatNoise3D, sceneassembly.PatFBM3D, sceneassembly.PatVoronoi3D:
		f = e.sample3D(l, sc)
	case sceneassembly.PatSolid:
		f = 1
	case sceneassembly.PatSum:
		f = l.Bias
		for k, r := range l.Of {
			f = f + float64(l.Weights[k]*e.Ref(r, l.Stage, x, y, sc))
		}
	case sceneassembly.PatProduct:
		f = 1
		for _, r := range l.Of {
			f *= e.Ref(r, l.Stage, x, y, sc)
		}
	default:
		if !sc.have[l.Src] {
			pu, pv := u, v
			if l.Vector != sceneassembly.RefNone {
				pu, pv = sc.vec[l.Vector][0], sc.vec[l.Vector][1]
			}
			sc.src[l.Src] = e.generate(i, sc, x, y, pu, pv)
			sc.have[l.Src] = true
		}
		f = sc.src[l.Src][l.Output]
	}
	if l.HasLevels {
		f = sceneproctex.Smoothstep(l.Levels[0], l.Levels[1], f)
	}
	if l.HasMapRange {
		f = evalMapRange(f, l.MapRange, l.MapClamp, l.MapInterp, l.Steps)
	}
	if l.MathOp != sceneassembly.MathNone {
		b := l.MathVal
		if l.MathWith != sceneassembly.RefNone {
			b = e.Ref(l.MathWith, l.Stage, x, y, sc)
		}
		f = evalMathOp(l.MathOp, f, b)
	}
	if l.Pow != 0 {
		f = math.Pow(max(f, 0), l.Pow)
	}
	if l.Steps != 0 && (!l.HasMapRange || l.MapInterp != sceneassembly.MapInterpStepped) {
		f = float64(min(int(math.Floor(scenesculpt.ClampF64(f, 0, 1)*float64(l.Steps))), l.Steps-1)) / float64(l.Steps-1)
	}
	if l.Invert {
		f = 1.0 - f
	}
	return f
}

// generate evaluates layer i's generator, returning its outputs in texOutputs order.
func (e *texEval) generate(i int, sc *texScratch, x, y int, u, v float64) [6]float64 {
	l := &e.st.Layers[i]
	px, py := e.px[i], e.py[i]
	seed := e.seed ^ l.Seed
	warp := 0.0
	if l.Warp != sceneassembly.RefNone {
		warp = (e.Ref(l.Warp, l.Stage, x, y, sc) - 0.5) * l.WarpAmt
		if l.Kind != sceneassembly.PatStripes && l.Kind != sceneassembly.PatWave {
			u += warp / float64(px)
			v += warp / float64(py)
		}
	}
	switch l.Kind {
	case sceneassembly.PatNoise:
		return [6]float64{sceneproctex.PeriodicValueNoiseAniso(u, v, px, py, seed)}
	case sceneassembly.PatFBM:
		if l.Lacunarity == 2 && l.Gain == 0.5 {
			return [6]float64{sceneproctex.PeriodicFBMAniso(u, v, px, py, l.Octaves, seed)}
		}
		return [6]float64{periodicFBMCustom(u, v, px, py, l.Octaves, l.Lacunarity, l.Gain, seed)}
	case sceneassembly.PatPerlin:
		return [6]float64{periodicPerlinFBM(u, v, px, py, l.Octaves, l.Lacunarity, l.Gain, seed)}
	case sceneassembly.PatMusgrave:
		return [6]float64{periodicMusgrave(u, v, px, py, l.Octaves, l.Lacunarity, l.Gain, seed)}
	case sceneassembly.PatRidged:
		return [6]float64{periodicRidged(u, v, px, py, l.Octaves, l.Lacunarity, l.Gain, seed)}
	case sceneassembly.PatHeteroTerrain:
		return [6]float64{periodicHeteroTerrain(u, v, px, py, l.Octaves, l.Lacunarity, l.Gain, seed)}
	case sceneassembly.PatVoronoi:
		// Voronoi cells are round: one period, the column count, on both axes of a square texture.
		return periodicVoronoiEx(u, v, px, px/e.ax*e.ay, seed, l.Metric, l.Smoothness)
	case sceneassembly.PatBricks, sceneassembly.PatTiles, sceneassembly.PatPlanks:
		b := texBricks(l, u, v, px, py, seed)
		return [6]float64{b[0], b[1], b[2], b[3]}
	case sceneassembly.PatHexes:
		b := texHexes(l, u, v, px, py, float64(px*e.ay)/float64(py*e.ax), seed)
		return [6]float64{b[0], b[1], b[2], b[3]}
	case sceneassembly.PatStripes:
		p := u * float64(px)
		if py != 0 {
			p += v * float64(py)
		}
		if l.Warp != sceneassembly.RefNone {
			p += warp
		}
		t := p - math.Floor(p)
		switch l.Wave {
		case 1:
			return [6]float64{1 - math.Abs(2*t-1)}
		case 2:
			return [6]float64{t}
		case 3:
			if t < l.Width {
				return [6]float64{1}
			}
			return [6]float64{}
		}
		return [6]float64{0.5 + 0.5*math.Sin(p*2.0*math.Pi)}
	case sceneassembly.PatWave:
		return texWave(l, u, v, px, py, seed, warp)
	case sceneassembly.PatChecker:
		return [6]float64{texChecker(u, v, px, py)}
	case sceneassembly.PatGradient:
		fx := u*float64(px) - math.Floor(u*float64(px))
		fy := v*float64(py) - math.Floor(v*float64(py))
		return [6]float64{1 - scenesculpt.ClampF64(math.Hypot(fx-0.5, fy-0.5)*2, 0, 1)}
	case sceneassembly.PatLinearGradient:
		return [6]float64{texLinearGradient(u, v, px, py, l.Angle)}
	case sceneassembly.PatSphericalGradient:
		return [6]float64{texSphericalGradient(u, v, px, py)}
	case sceneassembly.PatDiagonalGradient:
		return [6]float64{texDiagonalGradient(u, v, px, py)}
	case sceneassembly.PatScratches:
		return [6]float64{texScratches(l, u, v, px, py, seed)}
	case sceneassembly.PatWeave:
		h, weft := texWeave(u, v, float64(px), float64(px/e.ax*e.ay))
		return [6]float64{h, weft}
	}
	return [6]float64{}
}

// texBricks evaluates a bricks, tiles or planks grid of px columns and py rows: height (a bevelled profile, lowered per cell by jitter), mask (1 on a cell, 0 in the gap), cell (a random value per cell) and edge (0 at a cell's border to 1 at its middle). Gap and bevel are fractions of the shorter cell side.
func texBricks(l *sceneassembly.TexLayer, u, v float64, px, py int, seed uint64) [4]float64 {
	cols, rows := float64(px), float64(py)
	gy := v * rows
	row := math.Floor(gy)
	fy := gy - row
	ri := sceneproctex.ModInt(int(row), py)
	var shift float64
	if l.Kind == sceneassembly.PatPlanks {
		shift = sceneproctex.Hash2D(ri, 0, seed^0x5eed5eed)
	} else {
		s := float64(ri) * l.Offset
		shift = s - math.Floor(s)
	}
	gx := u*cols + shift
	col := math.Floor(gx)
	fx := gx - col
	ci := sceneproctex.ModInt(int(col), px)
	side := min(1/cols, 1/rows)
	d := min(min(fx, 1-fx)/cols, min(fy, 1-fy)/rows) / side
	return texCell(l, d, sceneproctex.Hash2D(ci, ri, seed^0xb71c4e5d))
}

// texHexes evaluates a honeycomb of px columns and py rows of two staggered hexagons each, a row being aspect column widths tall, with the outputs of texBricks; gap and bevel are fractions of a hexagon's width.
func texHexes(l *sceneassembly.TexLayer, u, v float64, px, py int, aspect float64, seed uint64) [4]float64 {
	x, y := u*float64(px), v*float64(py)
	cx, cy := int(math.Floor(x)), int(math.Floor(y))
	// The centres around the point, offsets from it in column widths; the nearest owns the point.
	var pts [18][2]float64
	best, near, bi, bj := 0, math.Inf(1), 0, 0
	for k := range pts {
		i, j, half := cx+k%3-1, cy+k/3%3-1, k/9
		pts[k] = [2]float64{float64(i) + float64(half)*0.5 - x, (float64(j) + float64(half)*0.5 - y) * aspect}
		if d := pts[k][0]*pts[k][0] + pts[k][1]*pts[k][1]; d < near {
			best, near, bi, bj = k, d, 2*sceneproctex.ModInt(i, px)+half, sceneproctex.ModInt(j, py)
		}
	}
	// The distance to the nearest bisector between the owner and a neighbour.
	o, d := pts[best], math.Inf(1)
	for k, p := range pts {
		if k == best {
			continue
		}
		nx, ny := p[0]-o[0], p[1]-o[1]
		d = min(d, ((p[0]+o[0])*nx+(p[1]+o[1])*ny)/(2*math.Hypot(nx, ny)))
	}
	return texCell(l, max(d, 0), sceneproctex.Hash2D(bi, bj, seed^0xb71c4e5d))
}

// texCell returns the height, mask, cell and edge outputs of a cell of random value cell at distance d from its border, in cell widths.
func texCell(l *sceneassembly.TexLayer, d, cell float64) [4]float64 {
	half := l.Gap / 2
	mask := 1.0
	if half > 0 {
		mask = sceneproctex.Smoothstep(half-0.01, half+0.01, d)
	}
	edge := 1.0
	if l.Bevel > 0 {
		edge = scenesculpt.ClampF64((d-half)/l.Bevel, 0, 1)
	} else if d < half {
		edge = 0
	}
	height := sceneproctex.Smoothstep(0, 1, edge) * (1 - l.Jitter*cell)
	return [4]float64{height, mask, cell, scenesculpt.ClampF64((d-half)/(0.5-half), 0, 1)}
}

// texScratches draws count straight scratches per cell, each a random segment of up to length cells at angle plus a random turn of up to jitter half-turns, returning the strongest within width cells of (u, v).
func texScratches(l *sceneassembly.TexLayer, u, v float64, px, py int, seed uint64) float64 {
	x, y := u*float64(px), v*float64(py)
	cx, cy := int(math.Floor(x)), int(math.Floor(y))
	best := 0.0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx, ny := cx+dx, cy+dy
			wx, wy := sceneproctex.ModInt(nx, px), sceneproctex.ModInt(ny, py)
			for k := range l.Count {
				s := seed + uint64(k)*0x100000001b3
				ox := float64(nx) + sceneproctex.Hash2D(wx, wy, s^0x1)
				oy := float64(ny) + sceneproctex.Hash2D(wx, wy, s^0x2)
				ang := l.Angle + (sceneproctex.Hash2D(wx, wy, s^0x3)-0.5)*l.Jitter*math.Pi
				half := l.Length * 0.5 * (0.5 + 0.5*sceneproctex.Hash2D(wx, wy, s^0x4))
				dc, ds := math.Cos(ang), math.Sin(ang)
				rx, ry := x-ox, y-oy
				t := scenesculpt.ClampF64(rx*dc+ry*ds, -half, half)
				ex, ey := rx-t*dc, ry-t*ds
				if dist := math.Sqrt(ex*ex + ey*ey); dist < l.Width {
					best = max(best, (1-dist/l.Width)*(0.5+0.5*sceneproctex.Hash2D(wx, wy, s^0x5)))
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
	for i := range e.st.Layers {
		l := &e.st.Layers[i]
		if l.Stage != s {
			continue
		}
		for _, r := range append(slices.Clone(l.Of), l.Mask, l.Warp, l.MathWith) {
			if r < 0 && r != sceneassembly.RefNone {
				kinds[-r] = true
			}
		}
	}
	var d texDerived
	if kinds[-sceneassembly.RefHeight] {
		d.height = normalizedHeight(heights)
	}
	if kinds[-sceneassembly.RefSlope] {
		d.slope = e.slopeMap(heights)
	}
	if kinds[-sceneassembly.RefCurvature] || kinds[-sceneassembly.RefCavity] {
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
			cav[i] = scenesculpt.ClampF64(-d/m, 0, 1)
		}
	}
	return curv, cav
}
