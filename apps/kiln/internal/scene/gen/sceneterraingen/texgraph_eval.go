package sceneterraingen

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// vector evaluates graph node l, whose value is a vector, at the sample whose texture UV is (u, v).
func (e *texEval) vector(l *sceneassembly.TexLayer, sc *texScratch, u, v float64) [3]float64 {
	switch l.Kind {
	case sceneassembly.PatUV:
		return [3]float64{u, v, 0}
	case sceneassembly.PatPosition:
		return sc.pos[l.Space]
	case sceneassembly.PatNormal:
		return sc.nrm[l.Space]
	case sceneassembly.PatVector:
		return l.Value
	case sceneassembly.PatCombine:
		return [3]float64{sc.field[l.Of[0]], sc.field[l.Of[1]], sc.field[l.Of[2]]}
	}
	a := sc.vec[l.Of[0]]
	b := sc.vec[l.Of[len(l.Of)-1]]
	switch l.VOp {
	case sceneassembly.VAdd:
		return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
	case sceneassembly.VSubtract:
		return scenecore3.Sub3(a, b)
	case sceneassembly.VMultiply:
		return [3]float64{a[0] * b[0], a[1] * b[1], a[2] * b[2]}
	case sceneassembly.VDivide:
		var out [3]float64
		for k := range 3 {
			if b[k] != 0 {
				out[k] = a[k] / b[k]
			}
		}
		return out
	case sceneassembly.VCross:
		return scenecore3.Cross3(a, b)
	case sceneassembly.VScale:
		return scenesculpt.Scale3(a, l.Factor)
	case sceneassembly.VNormalize:
		return scenesculpt.Unit3(a)
	case sceneassembly.VAbs:
		return [3]float64{math.Abs(a[0]), math.Abs(a[1]), math.Abs(a[2])}
	}
	return [3]float64{}
}

// vmathField is vmath operation op of a and b that gives a field.
func vmathField(op int, a, b [3]float64) float64 {
	switch op {
	case sceneassembly.VDot:
		return scenecore3.Dot3(a, b)
	case sceneassembly.VLength:
		return math.Sqrt(scenecore3.Dot3(a, a))
	case sceneassembly.VDistance:
		d := scenecore3.Sub3(a, b)
		return math.Sqrt(scenecore3.Dot3(d, d))
	}
	return 0
}

// sample3D evaluates 3D sampler l at its vector, or the object-space position, times its frequency and the pattern scale.
func (e *texEval) sample3D(l *sceneassembly.TexLayer, sc *texScratch) float64 {
	p := sc.pos[sceneassembly.SpaceObject]
	if l.Vector != sceneassembly.RefNone {
		p = sc.vec[l.Vector]
	}
	p = scenesculpt.Scale3(p, l.Freq*e.scale)
	seed := e.seed ^ l.Seed
	switch l.Kind {
	case sceneassembly.PatNoise3D:
		return Perlin3(p[0], p[1], p[2], seed)
	case sceneassembly.PatFBM3D:
		return FBM3(p[0], p[1], p[2], l.Octaves, l.Lacunarity, l.Gain, seed)
	}
	f1, edge, cell := Voronoi3(p[0], p[1], p[2], seed)
	return [3]float64{f1, edge, cell}[l.Output]
}

// fieldPass evaluates field src at every texel of the tile.
func (e *texEval) fieldPass(src int) []float64 {
	p := e.plan([]int{src}, true)
	out := make([]float64, e.w*e.h)
	invW, invH := 1.0/float64(e.w), 1.0/float64(e.h)
	e.rows(func(y0, y1 int) {
		sc := e.scratch()
		for y := y0; y < y1; y++ {
			v := (float64(y) + 0.5) * invH
			for x := 0; x < e.w; x++ {
				u := (float64(x) + 0.5) * invW
				clear(sc.have)
				for _, i := range p.fields {
					sc.field[i] = e.Field(i, sc, x, y, u, v)
				}
				out[y*e.w+x] = sc.field[src]
			}
		}
	})
	return out
}

// derivedMap is the map derived graph node l makes of field h, as a layer stack derives it from its height.
func (e *texEval) derivedMap(l *sceneassembly.TexLayer, h []float64) []float64 {
	switch l.Kind {
	case sceneassembly.PatHeightMap:
		return normalizedHeight(h)
	case sceneassembly.PatSlopeMap:
		return e.slopeMap(h)
	}
	curv, cav := e.curvatureMaps(h)
	if l.Kind == sceneassembly.PatCurvatureMap {
		return curv
	}
	return cav
}
