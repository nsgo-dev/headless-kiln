// Package blendmod evaluates Blender's deform modifiers on a .blend mesh: Simple Deform, Cast, Smooth, Hook (to an object or a bone), Lattice, Warp (between objects or bones), Wave, Corrective Smooth, Laplacian Smooth, Curve, Shrinkwrap, and Mesh Deform, Surface Deform and Laplacian Deform from their bind data, with the custom falloff curves of hooks and warps. Each moves the mesh's vertices and keeps everything else, its faces, attributes and weights, as Blender's do.
//
// The evaluators are written from Blender's manual and from the meshes Blender itself evaluates for the fixtures ../blend/testdata/gen/make_fixtures.py, make_deform2_fixtures.py and make_deform3_fixtures.py and this package's testdata/gen/make_shrinkwrap_target_normal.py make, which the tests compare against; no Blender source was read to write them.
package blendmod

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
)

// Modifiers evaluate the deform modifiers by blend.Modifier.Kind, as blend.Modifiers do the others: each takes the object, the mesh the modifiers before it made and the modifier, and returns the mesh with its vertices, and its shape keys' positions, moved. A setting an evaluator does not cover is an error naming it, which the importer reports.
var Modifiers = map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error){
	"simpledeform":     SimpleDeform,
	"cast":             Cast,
	"smooth":           Smooth,
	"hook":             Hook,
	"lattice":          Lattice,
	"warp":             Warp,
	"wave":             Wave,
	"correctivesmooth": CorrectiveSmooth,
	"laplaciansmooth":  LaplacianSmooth,
	"curve":            CurveDeform,
	"shrinkwrap":       Shrinkwrap,
	"meshdeform":       MeshDeform,
	"surfacedeform":    SurfaceDeform,
	"laplaciandeform":  LaplacianDeform,
}

// moved returns a copy of m with every position, and every shape key position, moved by f, given the vertex and its position.
func moved(m *blend.Mesh, f func(v int, p [3]float64) [3]float64) *blend.Mesh {
	return movedBy(m, func([][3]float32) func(int, [3]float64) [3]float64 { return f })
}

// movedBy is moved for a deform that measures the positions it moves, such as their bounds: prepare is given the mesh's positions, then each shape key's, and returns the move for that set, so each key deforms as Blender shows the mesh with that key at full value.
func movedBy(m *blend.Mesh, prepare func(ps [][3]float32) func(v int, p [3]float64) [3]float64) *blend.Mesh {
	out := *m
	out.Positions = movePositions(m.Positions, prepare(m.Positions))
	if len(m.ShapeKeys) > 0 {
		out.ShapeKeys = slices.Clone(m.ShapeKeys)
		for i := range out.ShapeKeys {
			ps := m.ShapeKeys[i].Positions
			out.ShapeKeys[i].Positions = movePositions(ps, prepare(ps))
		}
	}
	return &out
}

func movePositions(ps [][3]float32, f func(v int, p [3]float64) [3]float64) [][3]float32 {
	out := make([][3]float32, len(ps))
	for v, p := range ps {
		q := f(v, f64(p))
		out[v] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
	}
	return out
}

// groupWeights returns each vertex's weight in o's vertex group name, inverted when asked; a vertex outside the group weighs 0. It is nil, every vertex taking the modifier in full, when name is empty, names no group of o or the mesh holds no weights at all.
func groupWeights(o *blend.Object, m *blend.Mesh, name string, invert bool) []float64 {
	g := slices.Index(o.VertexGroups, name)
	if name == "" || g < 0 || m.Weights == nil {
		return nil
	}
	out := make([]float64, len(m.Positions))
	for v := range out {
		if v < len(m.Weights) {
			for _, w := range m.Weights[v] {
				if w.Group == g {
					out[v] = float64(w.Weight)
				}
			}
		}
		if invert {
			out[v] = 1 - out[v]
		}
	}
	return out
}

// weightAt is vertex v's weight in ws, 1 for no group.
func weightAt(ws []float64, v int) float64 {
	if ws == nil {
		return 1
	}
	if v < len(ws) {
		return ws[v]
	}
	return 0
}

// localTo returns the matrix taking o's local space to target's, and its inverse.
func localTo(o, target *blend.Object) (to, from blend.Mat4) {
	inv, _ := target.World.Inverse()
	to = inv.Mul(o.World)
	from, _ = to.Inverse()
	return to, from
}

// falloff weighs a vertex at distance d from a hook's centre or a warp's source by the falloff type, as Blender's falloff menu names them: none, custom curve (curve, mapping one less d over the radius), sharp, smooth, root, linear, constant, sphere and inverse square. A radius of 0 or less leaves every vertex at full weight.
func falloff(kind int64, curve *blendfunc.CurveMapping, d, radius float64) float64 {
	if kind == falloffNone || radius <= 0 {
		return 1
	}
	if d >= radius {
		return 0
	}
	t := 1 - d/radius
	switch kind {
	case falloffSharp:
		return t * t
	case falloffSmooth:
		return t * t * (3 - 2*t)
	case falloffRoot:
		return math.Sqrt(t)
	case falloffLinear:
		return t
	case falloffSphere:
		return math.Sqrt(t * (2 - t))
	case falloffInverseSquare:
		return t * (2 - t)
	case falloffCurve:
		if curve != nil {
			return float64(curve.Evaluate(0, float32(t)))
		}
	}
	return 1
}

// The falloff types hooks and warps store.
const (
	falloffNone          = 0
	falloffCurve         = 1
	falloffSharp         = 2
	falloffSmooth        = 3
	falloffRoot          = 4
	falloffLinear        = 5
	falloffConstant      = 6
	falloffSphere        = 7
	falloffInverseSquare = 8
)

func lerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1]), a[2] + t*(b[2]-a[2])}
}

func f64(p [3]float32) [3]float64 { return [3]float64{float64(p[0]), float64(p[1]), float64(p[2])} }

func sqrt3(d [3]float64) float64 { return math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2]) }

// falloffCurveOf reads the custom falloff curve of a hook or warp whose falloff type is the curve, nil otherwise.
func falloffCurveOf(v blend.Value, kind int64) *blendfunc.CurveMapping {
	if kind != falloffCurve {
		return nil
	}
	return curveMapping(v.Get("curfalloff"))
}

// curveMapping reads a CurveMapping's first curve, its clip rectangle and its extrapolation; an absent or empty curve passes values through.
func curveMapping(v blend.Value) *blendfunc.CurveMapping {
	m := &blendfunc.CurveMapping{}
	var c blendfunc.CurveMap
	if v.Valid() {
		m.Extrapolate, m.Clip = v.Int("flag")&blendfunc.CurveMappingExtrapolate != 0, v.Int("flag")&blendfunc.CurveMappingClip != 0
		clip := v.Sub("clipr")
		m.ClipMin = [2]float32{float32(clip.Float("xmin")), float32(clip.Float("ymin"))}
		m.ClipMax = [2]float32{float32(clip.Float("xmax")), float32(clip.Float("ymax"))}
		cm := v.Index(0, "cm")
		pts := cm.Elems("curve")
		pts = pts[:min(len(pts), max(0, int(cm.Int("totpoint"))))]
		for _, pv := range pts {
			// The flag's bits 2 and 4 are the point's handle type.
			c.Points = append(c.Points, blendfunc.CurvePoint{X: float32(pv.Float("x")), Y: float32(pv.Float("y")), Handle: blendfunc.CurveHandle(pv.Int("flag") & 6)})
		}
	}
	if len(c.Points) == 0 {
		c.Points = []blendfunc.CurvePoint{{X: 0, Y: 0}, {X: 1, Y: 1}}
		m.ClipMax = [2]float32{1, 1}
	}
	m.Curves = []blendfunc.CurveMap{c}
	m.Init()
	return m
}
