package meshformula

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Field computes one formula, of the names an edit with -on corner has, over the visible surface of b at its finest detail level: it returns the triangles in the world, each with three vertices of its own, and the value at each vertex.
func Field(b *scenemodel.Built, formula string) (verts [][3]float64, tris [][3]int32, values []float64, err error) {
	sc := &scope{on: Corner}
	var ss []*surface
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	r := &run{jointIdx: map[*scenemodel.Skin]map[string]int{}}
	r.min, r.max = vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) == 0 {
				continue
			}
			s, err := newSurface(d, pi, 0, -1, true, jms)
			if err != nil {
				return nil, nil, nil, err
			}
			s.ordinal, s.first, s.firstFace = len(ss), r.count, r.faces
			r.count += len(s.pos)
			r.faces += len(s.tris)
			for _, p := range s.pos {
				for k := range 3 {
					r.min[k], r.max[k] = math.Min(r.min[k], p[k]), math.Max(r.max[k], p[k])
				}
			}
			ss = append(ss, s)
			sc.read(s)
		}
	}
	if len(ss) == 0 {
		return nil, nil, nil, errors.New("the model has no visible mesh")
	}
	sc.name()
	if r.program, err = compile([]string{"r = " + formula}, "", sc); err != nil {
		var e *Error
		if errors.As(err, &e) {
			e.Formula, e.Column = formula, max(e.Column-len("r = "), 0)
		}
		return nil, nil, nil, err
	}
	r.vars = make([]float64, r.size)
	if r.uses[vIsland] {
		r.island, _ = islands(ss, weld(ss), 0)
	}
	for _, s := range ss {
		for v, p := range s.pos {
			r.load(s, v, p, s.normal[v])
			val := r.rules[0].prog.Eval(r.vars, &r.stack)
			if math.IsNaN(val) || math.IsInf(val, 0) {
				return nil, nil, nil, r.notFinite(formula, val, s, v)
			}
			verts = append(verts, p)
			values = append(values, val)
		}
		for _, t := range s.tris {
			at := int32(len(verts) - len(s.pos))
			tris = append(tris, [3]int32{at + int32(t[0]), at + int32(t[1]), at + int32(t[2])})
		}
	}
	return verts, tris, values, nil
}
