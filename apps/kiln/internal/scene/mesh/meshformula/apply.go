package meshformula

import (
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacequery"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Domain is what a formula is computed once for.
type Domain string

const (
	// Vertex computes a formula once per vertex; a position stays shared by every vertex at one place, so seams, hard edges and material borders do not open.
	Vertex Domain = "vertex"
	// Corner computes a formula once per corner of each triangle, so neighbours can differ and a position can tear them apart.
	Corner Domain = "corner"
	// Face computes a formula once per triangle, whose centre is x y z and u v; a position or texture coordinate moves the triangle as a whole.
	Face Domain = "face"
)

// Domains are the values of Options.On.
var Domains = []string{string(Vertex), string(Corner), string(Face)}

// Options are what Apply runs.
type Options struct {
	// Formulas are the formulas, "name = formula" each or "let name = formula" for a value the later ones use.
	Formulas []string
	// Where, when not empty, is a formula from 0, which leaves a vertex as it is, to 1, which gives it the full result.
	Where string
	// On is what the formulas are computed per; empty is Vertex.
	On Domain
	// Part, when not empty, limits the edit to the parts whose node, object or material has this name or matches this glob pattern.
	Part string
	// To is the model dist, tx, ty and tz measure to.
	To *scenemodel.Built
}

// Change is what one formula did.
type Change struct {
	Formula string `json:"formula"`
	// Changed is how many vertices, corners or triangles (Report.On) it changed, and MaxChange the largest change to one of what it sets.
	Changed   int     `json:"changed"`
	MaxChange float64 `json:"maxChange"`
	// Min and Max are the least and the greatest value it gave.
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// Report is what Apply did.
type Report struct {
	On       Domain   `json:"on"`
	Formulas []Change `json:"formulas"`
	// Parts, Vertices and Triangles count what the formulas ran over, at the finest detail level, and are followed by the counts after it.
	Parts        int `json:"parts"`
	Vertices     int `json:"vertices"`
	Triangles    int `json:"triangles"`
	VerticesOut  int `json:"verticesOut"`
	TrianglesOut int `json:"trianglesOut"`
	// Selected is how many vertices, corners or triangles Where chose, wholly or in part, when it is given.
	Selected int `json:"selected,omitempty"`
	// Mirrored is how many parts the formulas turned inside out, whose triangles were turned back.
	Mirrored     int        `json:"mirrored,omitempty"`
	Levels       int        `json:"lodLevels,omitempty"`
	MorphTargets int        `json:"morphTargets,omitempty"`
	Skinned      bool       `json:"skinned,omitempty"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

// Changed reports whether any formula changed anything.
func (r Report) Changed() bool {
	return r.Triangles != r.TrianglesOut || slices.ContainsFunc(r.Formulas, func(c Change) bool { return c.Changed > 0 })
}

// run is one Apply.
type run struct {
	*program
	to       *scenesurfacequery.SurfaceQuery
	min, max vec3
	report   Report
	vars     []float64
	stack    []float64
	jointIdx map[*scenemodel.Skin]map[string]int

	// island is the connected piece of each place of the drawable the formulas run on, and count and faces the vertices and triangles of the level.
	island       []int
	count, faces int
}

// Matches reports whether pattern names part pi of d: its node, object or material, by name or as a glob pattern; an empty one names every part.
func Matches(d *scenemodel.Drawable, pi int, pattern string) bool {
	if pattern == "" {
		return true
	}
	for _, name := range []string{d.Node.Name, d.Object, d.Parts[pi].Material.Name, d.Parts[pi].SourceMaterialName()} {
		if name == pattern {
			return true
		}
		if ok, err := path.Match(pattern, name); err == nil && ok {
			return true
		}
	}
	return false
}

// Apply runs opts on the visible parts of b. An error leaves b as it was.
func Apply(b *scenemodel.Built, opts Options) (Report, error) {
	if opts.On == "" {
		opts.On = Vertex
	}
	if !slices.Contains(Domains, string(opts.On)) {
		return Report{}, fmt.Errorf("-on %q must be vertex, corner or face", opts.On)
	}
	sc := &scope{on: opts.On, hasTo: opts.To != nil}
	var names []string
	seen := map[string]bool{}
	var levels [][][]*surface // by level, then by drawable
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	ordinal, targets := 0, 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		var byLevel [][]*surface
		for pi := range d.Parts {
			p := &d.Parts[pi]
			names = append(names, d.Node.Name)
			for _, name := range []string{p.Material.Name, p.SourceMaterialName()} {
				if name != "" && !seen[name] {
					seen[name] = true
					names = append(names, name)
				}
			}
			if len(p.Mesh.Positions) == 0 || !Matches(d, pi, opts.Part) {
				continue
			}
			for level := range max(1, len(p.LODs)) {
				extras := 0
				if level > 0 {
					extras = len(p.LODs[level].Extra)
				}
				for extra := -1; extra < extras; extra++ {
					s := &surface{d: d, part: pi, level: level, extra: extra}
					if lv := s.lod(); lv != nil && len(lv.Mesh.Positions) == 0 {
						continue
					}
					s, err := newSurface(d, pi, level, extra, opts.On != Vertex, jms)
					if err != nil {
						return Report{}, err
					}
					s.ordinal = ordinal
					for len(byLevel) <= level {
						byLevel = append(byLevel, nil)
					}
					byLevel[level] = append(byLevel[level], s)
					targets = max(targets, len(s.morphs))
					sc.read(s)
				}
			}
			ordinal++
		}
		for level, ss := range byLevel {
			for len(levels) <= level {
				levels = append(levels, nil)
			}
			levels[level] = append(levels[level], ss)
		}
	}
	if ordinal == 0 {
		if opts.Part != "" {
			slices.Sort(names)
			return Report{}, fmt.Errorf("-part %q matches no part; nodes and materials: %s", opts.Part, list(slices.Compact(names), 60))
		}
		return Report{}, errors.New("the model has no visible mesh to edit")
	}
	sc.name()
	prog, err := compile(opts.Formulas, opts.Where, sc)
	if err != nil {
		return Report{}, err
	}
	for _, name := range sc.custom {
		if comps := sc.components[name]; comps > 1 {
			return Report{}, fmt.Errorf("attribute %s holds %d numbers per vertex: a formula sets one, so give yours another name", name, comps)
		}
	}
	r := &run{program: prog, vars: make([]float64, prog.size), jointIdx: map[*scenemodel.Skin]map[string]int{}}
	r.report = Report{On: opts.On, Parts: ordinal, MorphTargets: targets, Skinned: len(sc.joints) > 0, Formulas: make([]Change, len(prog.rules))}
	for i := range prog.rules {
		r.report.Formulas[i] = Change{Formula: strings.TrimSpace(prog.rules[i].src), Min: math.Inf(1), Max: math.Inf(-1)}
	}
	if opts.To != nil {
		q, err := query(opts.To)
		if err != nil {
			return Report{}, err
		}
		r.to = q
	}
	r.min, r.max = vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, ss := range levels[0] {
		for _, s := range ss {
			r.report.Triangles += len(s.tris)
			r.report.Vertices += len(s.d.Parts[s.part].Mesh.Positions)
			for _, p := range s.pos {
				for k := range 3 {
					r.min[k], r.max[k] = math.Min(r.min[k], p[k]), math.Max(r.max[k], p[k])
				}
			}
		}
	}
	var done []*result
	for level, ds := range levels {
		count, faces, pieces := 0, 0, 0
		for _, ss := range ds {
			for _, s := range ss {
				s.first, s.firstFace = count, faces
				count += len(s.pos)
				faces += len(s.tris)
			}
		}
		for _, ss := range ds {
			r.count, r.faces = count, faces
			out, n, err := r.edit(ss, level, pieces)
			if err != nil {
				return Report{}, err
			}
			pieces += n
			done = append(done, out...)
		}
	}
	r.report.Levels = len(levels) - 1
	left := 0
	for _, res := range done {
		if res.s.level == 0 {
			left += len(res.tris)
		}
	}
	if left == 0 && r.report.Triangles > 0 {
		return Report{}, errors.New("the formulas delete every triangle of the model")
	}
	if err := write(b, done); err != nil {
		return Report{}, err
	}
	for _, res := range done {
		if res.s.level == 0 {
			r.report.VerticesOut += len(res.mesh.Positions)
			r.report.TrianglesOut += len(res.tris)
		}
	}
	for i := range r.report.Formulas {
		if c := &r.report.Formulas[i]; c.Min > c.Max {
			c.Min, c.Max = 0, 0
		}
	}
	if box, ok := scenemesh.RestWorldBounds(b); ok {
		r.report.BoundsMin, r.report.BoundsMax = toVec(box.Min), toVec(box.Max)
	}
	return r.report, nil
}

// query indexes the visible surface of b.
func query(b *scenemodel.Built) (*scenesurfacequery.SurfaceQuery, error) {
	var tris [][3]vec3
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) == 0 {
				continue
			}
			s, err := newSurface(d, pi, 0, -1, false, jms)
			if err != nil {
				return nil, err
			}
			for _, t := range s.tris {
				tris = append(tris, [3]vec3{s.pos[t[0]], s.pos[t[1]], s.pos[t[2]]})
			}
		}
	}
	if len(tris) == 0 {
		return nil, errors.New("the -to model has no visible mesh")
	}
	return scenesurfacequery.NewSurfaceQuery(tris), nil
}

// result is what became of a surface.
type result struct {
	s      *surface
	mesh   render3d.Mesh
	colors []math3d.Vec4
	skin   *scenemodel.PartSkin
	morphs []scenemodel.MorphTarget
	tris   [][3]int
	faces  []uint32
	// touched reports that anything changed.
	touched bool
}

// face returns the triangle vertex v of s is a corner of, and its vertices.
func (s *surface) face(v int) (int, [3]int) {
	t := v / 3
	return t, s.tris[t]
}

// load sets the variables the formulas read to what vertex v of s has, at position p and with normal n in the world.
func (r *run) load(s *surface, v int, p, n vec3) {
	x, on := r.vars, r.scope.on
	var uv, uv2 math3d.Vec2
	col := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	if s.mesh.UVs != nil {
		uv = s.mesh.UVs[v]
	}
	if s.mesh.UV2s != nil {
		uv2 = s.mesh.UV2s[v]
	}
	if s.colors != nil {
		col = s.colors[v]
	}
	x[vI], x[vN] = float64(s.first+v), float64(r.count)
	if on != Vertex {
		t, c := s.face(v)
		a, b, d := s.pos[c[0]], s.pos[c[1]], s.pos[c[2]]
		f := cross(sub(b, a), sub(d, a))
		mid, fn := scale(add(add(a, b), d), 1.0/3), unit(f)
		x[vFace], x[vCorner] = float64(s.firstFace+t), float64(v%3)
		x[vFX], x[vFY], x[vFZ] = mid[0], mid[1], mid[2]
		x[vFNX], x[vFNY], x[vFNZ] = fn[0], fn[1], fn[2]
		x[vArea] = length(f) / 2
		if on == Face {
			uv, uv2 = meanUV(s.mesh.UVs, c), meanUV(s.mesh.UV2s, c)
			if s.colors != nil {
				col = s.colors[c[0]].Add(s.colors[c[1]]).Add(s.colors[c[2]]).Scale(1.0 / 3)
			}
			x[vI], x[vN] = float64(s.firstFace+t), float64(r.faces)
		}
	}
	x[vX], x[vY], x[vZ] = p[0], p[1], p[2]
	x[vNX], x[vNY], x[vNZ] = n[0], n[1], n[2]
	x[vSlope] = math.Acos(math.Max(-1, math.Min(1, n[1]))) * 180 / math.Pi
	x[vU], x[vV], x[vU2], x[vV2] = float64(uv.X), float64(uv.Y), float64(uv2.X), float64(uv2.Y)
	x[vR], x[vG], x[vB], x[vA] = float64(col.X), float64(col.Y), float64(col.Z), float64(col.W)
	for k := range 3 {
		size := r.max[k] - r.min[k]
		x[vCX+k], x[vSX+k], x[vMinX+k], x[vMaxX+k] = (r.min[k]+r.max[k])/2, size, r.min[k], r.max[k]
		x[vBX+k] = 0
		if size > 0 {
			x[vBX+k] = (p[k] - r.min[k]) / size
		}
	}
	x[vH] = x[vBY]
	x[vPart] = float64(s.ordinal)
	if r.island != nil {
		x[vIsland] = float64(r.island[s.point[v]])
	}
	if r.to != nil && (r.uses[vDist] || r.uses[vTX] || r.uses[vTY] || r.uses[vTZ]) {
		q, _, _ := r.to.Nearest(p)
		x[vDist], x[vTX], x[vTY], x[vTZ] = length(sub(p, q)), q[0], q[1], q[2]
	}
	for j := range r.scope.joints {
		if at := r.scope.jointAt(j); r.uses[at] {
			x[at] = r.jointWeight(s, v, j)
		}
	}
	for c, name := range r.scope.custom {
		at := r.scope.customAt(c)
		x[at] = 0
		if a, ok := s.mesh.Custom[name]; ok && r.uses[at] {
			x[at] = float64(a.Data[v])
			if on == Face {
				_, c := s.face(v)
				x[at] = float64(a.Data[c[0]]+a.Data[c[1]]+a.Data[c[2]]) / 3
			}
		}
	}
	for i := range r.lets {
		x[r.lets[i].at] = r.lets[i].prog.Eval(x, &r.stack)
	}
}

func meanUV(uvs []math3d.Vec2, c [3]int) math3d.Vec2 {
	if uvs == nil {
		return math3d.Vec2{}
	}
	a, b, d := uvs[c[0]], uvs[c[1]], uvs[c[2]]
	return math3d.Vec2{X: (a.X + b.X + d.X) / 3, Y: (a.Y + b.Y + d.Y) / 3}
}

// joint returns the index in d's skin of joint j of the scope, -1 when that skin has no such joint.
func (r *run) joint(d *scenemodel.Drawable, j int) int {
	idx, ok := r.jointIdx[d.Skin]
	if !ok {
		idx = map[string]int{}
		for i, n := range d.Skin.Joints {
			if n != nil {
				if _, dup := idx[n.Name]; !dup {
					idx[n.Name] = i
				}
			}
		}
		r.jointIdx[d.Skin] = idx
	}
	if i, ok := idx[r.scope.joints[j]]; ok {
		return i
	}
	return -1
}

// parents returns for each joint of skin the nearest joint above it in the skeleton, -1 for none.
func parents(skin *scenemodel.Skin) []int {
	at := make(map[*scene3d.Node]int, len(skin.Joints))
	for j, n := range skin.Joints {
		at[n] = j
	}
	out := make([]int, len(skin.Joints))
	for j, n := range skin.Joints {
		out[j] = -1
		for p := n.Parent(); p != nil; p = p.Parent() {
			if k, ok := at[p]; ok {
				out[j] = k
				break
			}
		}
	}
	return out
}

// jointWeight returns the weight joint j of the scope has on vertex v, or on its triangle.
func (r *run) jointWeight(s *surface, v, j int) float64 {
	if s.skin == nil {
		return 0
	}
	ji := r.joint(s.d, j)
	if ji < 0 {
		return 0
	}
	at := func(v int) float64 {
		sum := 0.0
		for _, e := range scenecore6.UnpackInfluences(s.skin.Joints[v], s.skin.Weights[v]) {
			if int(e.Joint) == ji {
				sum += e.Weight
			}
		}
		return sum
	}
	if r.scope.on != Face {
		return at(v)
	}
	_, c := s.face(v)
	return (at(c[0]) + at(c[1]) + at(c[2])) / 3
}

// mask is how much of a result the vertex loaded in r takes.
func (r *run) mask(s *surface, v int) (float64, error) {
	if r.where == nil {
		return 1, nil
	}
	m := r.where.Eval(r.vars, &r.stack)
	if math.IsNaN(m) {
		return 0, r.notFinite(r.whereSrc, m, s, v)
	}
	return saturate(m), nil
}

func (r *run) notFinite(src string, val float64, s *surface, v int) error {
	return &Error{Formula: src, Msg: fmt.Sprintf("gives %v on %s at x %.4g, y %.4g, z %.4g: keep the value finite there, such as with a condition: x > 0 ? sqrt(x) : 0", val, s.d.Node.Name, r.vars[vX], r.vars[vY], r.vars[vZ])}
}

// value computes rule i for the vertex loaded in r, whose target now holds old, at mask m.
func (r *run) value(i int, old, m float64, s *surface, v int) (float64, error) {
	ru := &r.rules[i]
	val := ru.prog.Eval(r.vars, &r.stack)
	switch ru.op {
	case '+':
		val = old + val
	case '-':
		val = old - val
	case '*':
		val = old * val
	case '/':
		val = old / val
	}
	if m == 0 {
		return old, nil
	}
	if math.IsNaN(val) || math.IsInf(val, 0) || math.Abs(val) > math.MaxFloat32 {
		return 0, r.notFinite(ru.src, val, s, v)
	}
	if m < 1 {
		val = old + (val-old)*m
	}
	return val, nil
}

// note records that rule i turned old into val on a vertex of the finest level.
func (r *run) note(i int, s *surface, old, val float64) {
	if s.level > 0 {
		return
	}
	c := &r.report.Formulas[i]
	c.Min, c.Max = math.Min(c.Min, val), math.Max(c.Max, val)
	if float32(old) != float32(val) {
		c.Changed++
		c.MaxChange = math.Max(c.MaxChange, math.Abs(val-old))
	}
}

// sets reports whether a rule sets one of the targets from a to b.
func (r *run) sets(a, b target) bool {
	return slices.ContainsFunc(r.rules, func(ru rule) bool {
		return slices.ContainsFunc(ru.targets, func(t target) bool { return t >= a && t <= b })
	})
}

// move returns where the position formulas take the vertex loaded in r from p.
func (r *run) move(s *surface, v int, p vec3, note bool) (vec3, error) {
	m, err := r.mask(s, v)
	if err != nil {
		return p, err
	}
	return r.moveBy(s, v, p, m, note)
}

// moveBy is move at mask m.
func (r *run) moveBy(s *surface, v int, p vec3, m float64, note bool) (vec3, error) {
	out := p
	for i := range r.rules {
		for _, t := range r.rules[i].targets {
			if t > tZ {
				continue
			}
			val, err := r.value(i, p[t], m, s, v)
			if err != nil {
				return p, err
			}
			if note {
				r.note(i, s, p[t], val)
			}
			out[t] = val
		}
	}
	return out, nil
}

// edit runs the formulas on the surfaces of one drawable at one level. pieces is how many connected pieces the drawables before it have; edit returns how many it has.
func (r *run) edit(ss []*surface, level, pieces int) ([]*result, int, error) {
	on := r.scope.on
	points := weld(ss)
	r.island = nil
	found := 0
	if r.uses[vIsland] {
		r.island, found = islands(ss, points, pieces)
	}
	moves := r.sets(tX, tZ)
	var smooth []vec3
	if moves && on == Vertex {
		smooth = pointNormals(ss, points)
	}
	// normalOf is the normal position formulas read at vertex v: the smooth one of its place, so that the vertices a hard edge splits move as one.
	normalOf := func(s *surface, v int) vec3 {
		switch on {
		case Vertex:
			return smooth[s.point[v]]
		case Face:
			_, c := s.face(v)
			return unit(cross(sub(s.pos[c[1]], s.pos[c[0]]), sub(s.pos[c[2]], s.pos[c[0]])))
		}
		return s.normal[v]
	}
	// shift returns the positions the formulas give the vertices at pos.
	shift := func(pos [][]vec3, note bool) ([][]vec3, error) {
		out := make([][]vec3, len(ss))
		sum, num := make([]vec3, points), make([]int, points)
		for k, s := range ss {
			out[k] = make([]vec3, len(s.pos))
			for v := range s.pos {
				p := pos[k][v]
				if on == Face {
					if v%3 != 0 {
						continue
					}
					_, c := s.face(v)
					mid := scale(add(add(pos[k][c[0]], pos[k][c[1]]), pos[k][c[2]]), 1.0/3)
					r.load(s, v, mid, normalOf(s, v))
					q, err := r.move(s, v, mid, note)
					if err != nil {
						return nil, err
					}
					for _, w := range c {
						out[k][w] = add(pos[k][w], sub(q, mid))
					}
					continue
				}
				r.load(s, v, p, normalOf(s, v))
				q, err := r.move(s, v, p, note)
				if err != nil {
					return nil, err
				}
				out[k][v] = q
				if on == Vertex {
					// The mean of the moves, which leaves an unmoved vertex exactly where it was.
					sum[s.point[v]] = add(sum[s.point[v]], sub(q, p))
					num[s.point[v]]++
				}
			}
		}
		if on == Vertex {
			for k, s := range ss {
				for v, pt := range s.point {
					out[k][v] = add(pos[k][v], scale(sum[pt], 1/float64(num[pt])))
				}
			}
		}
		return out, nil
	}
	at := make([][]vec3, len(ss))
	for k, s := range ss {
		at[k] = s.pos
	}
	moved := at
	var flip []bool
	if moves {
		var err error
		if moved, err = shift(at, true); err != nil {
			return nil, 0, err
		}
		flip = r.insideOut(ss, moved, normalOf)
	}
	// Morph targets are shapes the formulas move as they move the base shape.
	shapes := 0
	for _, s := range ss {
		shapes = max(shapes, len(s.morphs))
	}
	var morphed [][][]vec3 // by target, then by surface
	var before [][][]vec3
	if moves {
		for t := range shapes {
			pos := make([][]vec3, len(ss))
			for k, s := range ss {
				pos[k] = s.pos
				if t < len(s.morphs) {
					pos[k] = make([]vec3, len(s.pos))
					for v, dp := range s.morphs[t].Positions {
						pos[k][v] = add(s.pos[v], toVec(s.mats[v].TransformDir(dp)))
					}
				}
			}
			out, err := shift(pos, false)
			if err != nil {
				return nil, 0, fmt.Errorf("on morph target %d: %w", t, err)
			}
			before, morphed = append(before, pos), append(morphed, out)
		}
	}
	var results []*result
	for k, s := range ss {
		res := &result{s: s, mesh: s.mesh, colors: s.colors, skin: s.skin, morphs: s.morphs, tris: s.tris, faces: s.faces}
		if err := r.attributes(res); err != nil {
			return nil, 0, err
		}
		if err := r.place(res, moved[k], flip != nil && flip[k], before, morphed, k); err != nil {
			return nil, 0, err
		}
		if level == 0 && flip != nil && flip[k] {
			r.report.Mirrored++
		}
		results = append(results, res)
	}
	return results, found, nil
}

// insideOut reports for each surface whether the position formulas mirror it, such as x = -x does, so that its triangles have to be turned to face outward again: whether they take a point just above the surface below it, over most of its area.
func (r *run) insideOut(ss []*surface, moved [][]vec3, normalOf func(*surface, int) vec3) []bool {
	eps := 1e-3 * length(sub(r.max, r.min))
	out := make([]bool, len(ss))
	if eps == 0 || r.scope.on == Face {
		return out
	}
	for k, s := range ss {
		side, total := 0.0, 0.0
		for _, t := range s.tris {
			mid := scale(add(add(s.pos[t[0]], s.pos[t[1]]), s.pos[t[2]]), 1.0/3)
			n := unit(cross(sub(s.pos[t[1]], s.pos[t[0]]), sub(s.pos[t[2]], s.pos[t[0]])))
			f := cross(sub(moved[k][t[1]], moved[k][t[0]]), sub(moved[k][t[2]], moved[k][t[0]]))
			r.load(s, t[0], mid, normalOf(s, t[0]))
			m, err := r.mask(s, t[0])
			if err != nil {
				continue
			}
			from, err := r.moveBy(s, t[0], mid, m, false)
			if err != nil {
				// A value that is not finite beside the vertices says nothing about the side.
				continue
			}
			above := add(mid, scale(n, eps))
			r.load(s, t[0], above, normalOf(s, t[0]))
			to, err := r.moveBy(s, t[0], above, m, false)
			if err != nil {
				continue
			}
			a := length(f)
			total += a
			side += a * math.Max(-1, math.Min(1, dot(sub(to, from), unit(f))/eps))
		}
		out[k] = side < -0.1*total && total > 0
	}
	return out
}

// attributes computes everything but positions on res.
func (r *run) attributes(res *result) error {
	s, on := res.s, r.scope.on
	nv := len(s.pos)
	var others []int
	joints := false
	for i := range r.rules {
		for _, t := range r.rules[i].targets {
			if t > tZ {
				others = append(others, i)
				joints = joints || t >= tJoint && int(t-tJoint) < len(r.scope.joints)
				break
			}
		}
	}
	if len(others) == 0 && r.where == nil {
		return nil
	}
	if joints && s.skin == nil && s.level == 0 {
		return fmt.Errorf("%s is not skinned, so it has no joint weights to set: choose the skinned parts with -part", s.d.Node.Name)
	}
	if r.sets(tU, tV) {
		res.mesh.UVs = cloneOr(res.mesh.UVs, nv, math3d.Vec2{})
	}
	if r.sets(tU2, tV2) {
		res.mesh.UV2s = cloneOr(res.mesh.UV2s, nv, math3d.Vec2{})
	}
	if r.sets(tR, tA) {
		res.colors = cloneOr(res.colors, nv, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	}
	if joints && s.skin != nil {
		res.skin = &scenemodel.PartSkin{Joints: slices.Clone(s.skin.Joints), Weights: slices.Clone(s.skin.Weights)}
	}
	custom := map[target][]float32{}
	for c, name := range r.scope.custom {
		t := tJoint + target(len(r.scope.joints)+c)
		if !r.sets(t, t) {
			continue
		}
		if len(custom) == 0 {
			old := res.mesh.Custom
			res.mesh.Custom = make(map[string]render3d.VertexAttribute, len(old)+1)
			for k, a := range old {
				res.mesh.Custom[k] = a
			}
		}
		a, ok := res.mesh.Custom[name]
		if !ok {
			a = render3d.VertexAttribute{Components: 1, Data: make([]float32, nv)}
		}
		// The values a formula gives need not fit a normalized byte or short.
		a.Format, a.Data = render3d.VertexAttributeFloat, slices.Clone(a.Data)
		res.mesh.Custom[name] = a
		custom[t] = a.Data
	}
	var cut []bool
	if r.sets(tDelete, tDelete) {
		cut = make([]bool, nv)
	}
	type jw struct {
		joint  int
		weight float64
	}
	var ups []int
	for v := range nv {
		if on == Face && v%3 != 0 {
			continue
		}
		p, n := s.pos[v], s.normal[v]
		verts := [3]int{v, v, v}
		each := verts[:1]
		if on == Face {
			_, verts = s.face(v)
			each = verts[:]
			f := cross(sub(s.pos[verts[1]], s.pos[verts[0]]), sub(s.pos[verts[2]], s.pos[verts[0]]))
			p, n = scale(add(add(s.pos[verts[0]], s.pos[verts[1]]), s.pos[verts[2]]), 1.0/3), unit(f)
		}
		r.load(s, v, p, n)
		m, err := r.mask(s, v)
		if err != nil {
			return err
		}
		if m > 0 && s.level == 0 && r.where != nil {
			r.report.Selected++
		}
		var weights []jw
		for _, i := range others {
			for _, t := range r.rules[i].targets {
				old := 0.0
				switch {
				case t <= tZ || t >= tNX && t <= tNZ:
					// Normals wait for the positions they are on.
					continue
				case t >= tU && t <= tA:
					old = r.vars[int(t)-int(tU)+vU]
				case t >= tJoint:
					if j := int(t - tJoint); j < len(r.scope.joints) {
						if s.skin == nil || r.joint(s.d, j) < 0 {
							continue
						}
						old = r.jointWeight(s, v, j)
					} else if d := s.mesh.Custom[r.scope.custom[j-len(r.scope.joints)]].Data; d != nil {
						old = float64(d[v])
						if on == Face {
							old = float64(d[verts[0]]+d[verts[1]]+d[verts[2]]) / 3
						}
					}
				}
				val, err := r.value(i, old, m, s, v)
				if err != nil {
					return err
				}
				switch {
				case t >= tR && t <= tA:
					val = saturate(val)
				case t == tDelete:
					val = btof(val >= 0.5)
				case t >= tJoint && int(t-tJoint) < len(r.scope.joints) && m > 0:
					val = saturate(val)
					weights = append(weights, jw{r.joint(s.d, int(t-tJoint)), val})
				}
				r.note(i, s, old, val)
				for _, w := range each {
					switch {
					case t == tU:
						res.mesh.UVs[w].X = float32(shiftOr(on, res.mesh.UVs[w].X, old, val))
					case t == tV:
						res.mesh.UVs[w].Y = float32(shiftOr(on, res.mesh.UVs[w].Y, old, val))
					case t == tU2:
						res.mesh.UV2s[w].X = float32(shiftOr(on, res.mesh.UV2s[w].X, old, val))
					case t == tV2:
						res.mesh.UV2s[w].Y = float32(shiftOr(on, res.mesh.UV2s[w].Y, old, val))
					case t == tR:
						res.colors[w].X = float32(val)
					case t == tG:
						res.colors[w].Y = float32(val)
					case t == tB:
						res.colors[w].Z = float32(val)
					case t == tA:
						res.colors[w].W = float32(val)
					case t == tDelete:
						cut[w] = val > 0
					case custom[t] != nil:
						custom[t][w] = float32(val)
					}
				}
			}
		}
		for _, w := range each {
			if len(weights) == 0 {
				break
			}
			set := map[uint16]bool{}
			var all []scenecore3.JointWeight
			taken := 0.0
			for _, e := range weights {
				set[uint16(e.joint)] = true
				taken += e.weight
				all = append(all, scenecore3.JointWeight{Joint: uint16(e.joint), Weight: e.weight})
			}
			rest := 0.0
			old := scenecore6.UnpackInfluences(s.skin.Joints[w], s.skin.Weights[w])
			for _, e := range old {
				if !set[e.Joint] {
					rest += e.Weight
				}
			}
			if rest <= 0 && taken < 1 {
				// No other joint holds the vertex, so what the formulas leave goes to the nearest joint above.
				if ups == nil {
					ups = parents(s.d.Skin)
				}
				up := ups[weights[0].joint]
				for up >= 0 && set[uint16(up)] {
					up = ups[up]
				}
				if up >= 0 {
					old, rest = []scenecore3.JointWeight{{Joint: uint16(up), Weight: 1}}, 1
				} else if taken <= 0 {
					// Nothing would be left to hold the vertex, so it keeps its joints.
					continue
				}
			}
			for _, e := range old {
				if !set[e.Joint] && rest > 0 && taken < 1 {
					all = append(all, scenecore3.JointWeight{Joint: e.Joint, Weight: e.Weight / rest * (1 - taken)})
				}
			}
			res.skin.Joints[w], res.skin.Weights[w], _ = scenecore7.PackInfluences(all, 4, scenelod.FallbackJointFor(s.skin.Joints[w], len(s.d.Skin.Joints)))
		}
	}
	if len(others) > 0 {
		res.touched = true
	}
	if r.sets(tU, tV) {
		// Tangents follow the texture's direction on the surface, so new coordinates need new ones, which every glTF reader derives.
		res.mesh.Tangents = nil
	}
	if cut != nil {
		res.tris = nil
		var left []int
		var groups []render3d.MeshGroup
		starts := make([]int, len(s.tris)+1)
		for t, tri := range s.tris {
			gone := cut[tri[0]] || cut[tri[1]] || cut[tri[2]]
			starts[t+1] = starts[t]
			if !gone {
				res.tris = append(res.tris, tri)
				left = append(left, t)
				starts[t+1]++
			}
		}
		res.faces = meshfaces.Pick(s.faces, len(s.tris), left)
		for _, g := range res.mesh.Groups {
			a, b := starts[min(int(g.Start)/3, len(s.tris))], starts[min(int(g.Start+g.Count)/3, len(s.tris))]
			if b > a {
				g.Start, g.Count = uint32(3*a), uint32(3*(b-a))
				groups = append(groups, g)
			}
		}
		res.mesh.Groups = groups
	}
	return nil
}

// shiftOr returns val for a vertex, or cur moved as the centre of its triangle moves from old to val.
func shiftOr(on Domain, cur float32, old, val float64) float64 {
	if on == Face {
		return float64(cur) + val - old
	}
	return val
}

// cloneOr returns a copy of vs, or n copies of def when there are none.
func cloneOr[T any](vs []T, n int, def T) []T {
	if vs != nil {
		return slices.Clone(vs)
	}
	out := make([]T, n)
	for i := range out {
		out[i] = def
	}
	return out
}
