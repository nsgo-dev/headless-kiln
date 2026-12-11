package scene

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// SculptMaxShapes is the most shapes a sculpt declares.
const SculptMaxShapes = 64

// SculptShape is one named shape key of a SculptDoc: the frames it moves or turns, each entry applied over the pose as a pose's entry is applied over the frame, and the primitives it changes, by name. kiln sculpt writes it as a morph target of the mesh named Name, the offsets that carry the mesh's vertices onto the surface the sculpt has with the shape applied.
type SculptShape struct {
	Name       string                     `yaml:"name"`
	Frames     map[string]SculptFramePose `yaml:"frames"`
	Primitives map[string]SculptShapeEdit `yaml:"primitives"`
}

// SculptShapeEdit is a shape's change to one primitive: Move is added to its position (pos, a capsule's a and b, a tube's points, its from and to or its strands' guides) in the coordinates it is written in, and every other key it sets replaces the primitive's own. Only the keys that shape the primitive's surface (sculptFitFields) can be set.
type SculptShapeEdit struct {
	Move       [3]float64  `yaml:"move"`
	Pos        *[3]float64 `yaml:"pos"`
	Rot        *[3]float64 `yaml:"rot"`
	A          *[3]float64 `yaml:"a"`
	B          *[3]float64 `yaml:"b"`
	Radii      *[3]float64 `yaml:"radii"`
	Size       *[3]float64 `yaml:"size"`
	Radius     *float64    `yaml:"radius"`
	RadiusB    *float64    `yaml:"radiusB"`
	TubeRadius *float64    `yaml:"tubeRadius"`
	Round      *float64    `yaml:"round"`
	K          *float64    `yaml:"k"`
}

// shapeEditEntry is one key a SculptShapeEdit sets and its numbers.
type shapeEditEntry struct {
	key string
	vs  []float64
}

// entries lists the keys e sets, in declaration order.
func (e *SculptShapeEdit) entries() []shapeEditEntry {
	var out []shapeEditEntry
	if e.Move != ([3]float64{}) {
		out = append(out, shapeEditEntry{"move", e.Move[:]})
	}
	for _, kv := range []struct {
		key string
		v   *[3]float64
	}{{"pos", e.Pos}, {"rot", e.Rot}, {"a", e.A}, {"b", e.B}, {"radii", e.Radii}, {"size", e.Size}} {
		if kv.v != nil {
			out = append(out, shapeEditEntry{kv.key, kv.v[:]})
		}
	}
	for _, kv := range []struct {
		key string
		v   *float64
	}{{"radius", e.Radius}, {"radiusB", e.RadiusB}, {"tubeRadius", e.TubeRadius}, {"round", e.Round}, {"k", e.K}} {
		if kv.v != nil {
			out = append(out, shapeEditEntry{kv.key, []float64{*kv.v}})
		}
	}
	return out
}

// apply changes p, a copy of a document's primitive, by e. The keys e sets are recorded as set, so the compiler checks them as it checks the file's.
func (e *SculptShapeEdit) apply(p *SculptPrimitive) {
	keys := maps.Clone(p.keys)
	if keys == nil {
		keys = map[string]bool{}
	}
	for _, en := range e.entries() {
		keys[en.key] = true
	}
	delete(keys, "move")
	p.keys = keys
	for _, kv := range []struct {
		src *[3]float64
		dst *[3]float64
	}{{e.Pos, &p.Pos}, {e.Rot, &p.Rot}, {e.A, &p.A}, {e.B, &p.B}, {e.Radii, &p.Radii}, {e.Size, &p.Size}} {
		if kv.src != nil {
			*kv.dst = *kv.src
		}
	}
	if e.Radius != nil {
		p.Radius, p.RadiusIn = *e.Radius, SculptCurve{Num: *e.Radius, Set: true}
	}
	for _, kv := range []struct {
		src *float64
		dst *float64
	}{{e.RadiusB, &p.RadiusB}, {e.TubeRadius, &p.TubeRadius}, {e.Round, &p.Round}} {
		if kv.src != nil {
			*kv.dst = *kv.src
		}
	}
	if e.K != nil {
		k := *e.K
		p.K = &k
	}
	m := e.Move
	if m == ([3]float64{}) {
		return
	}
	move := func(v *[3]float64) { *v = add3(*v, m) }
	switch strings.ToLower(strings.TrimSpace(p.Shape)) {
	case "capsule":
		move(&p.A)
		move(&p.B)
	case "tube":
		for _, end := range []**[3]float64{&p.From, &p.To} {
			if *end != nil {
				v := **end
				move(&v)
				*end = &v
			}
		}
		p.Points = slices.Clone(p.Points)
		for j := range p.Points {
			move(&p.Points[j].Pos)
		}
		if p.Strands != nil {
			st := *p.Strands
			st.Guides = make([][][3]float64, len(p.Strands.Guides))
			for g, guide := range p.Strands.Guides {
				st.Guides[g] = slices.Clone(guide)
				for k := range st.Guides[g] {
					move(&st.Guides[g][k])
				}
			}
			p.Strands = &st
		}
	default:
		move(&p.Pos)
	}
}

// SculptShapeField is one compiled shape of a sculpt: the field the sculpt has with the shape applied, and how far and which way each primitive moved.
type SculptShapeField struct {
	// Name is the shape's name and Path its field path, shapes[i].
	Name, Path string
	field      *SculptField
	// moves holds, for each primitive of the sculpt, the rigid motion that carries it to its place in the shape, nil for one the shape leaves where it is.
	moves []*shapeMove
	// moved is whether any primitive moved, and band the width the moved primitives' weights blend over (carry).
	moved bool
	band  float64
}

// shapeMove is a rigid motion x -> to + rot·(x - from).
type shapeMove struct {
	from, to [3]float64
	rot      [3][3]float64
}

func (m *shapeMove) apply(x [3]float64) [3]float64 {
	return add3(m.to, sub3(rotateAbout(m.rot, m.from, x), m.from))
}

var identity3 = [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}

// CompileSculptShapes checks doc's shapes and compiles each into the field the sculpt has with it applied, at the resolution CompileSculpt compiled base for. A value problem is a *SculptFieldError naming the shape's key; a problem the shape causes elsewhere names the primitive's key and says which shape caused it.
func CompileSculptShapes(doc *SculptDoc, resOverride int, base *SculptField) ([]*SculptShapeField, error) {
	if len(doc.Shapes) == 0 {
		return nil, nil
	}
	if len(doc.Shapes) > SculptMaxShapes {
		return nil, sculptFieldErr("shapes", "declares %d shapes, more than the %d a sculpt may have", len(doc.Shapes), SculptMaxShapes)
	}
	byName := map[string]int{}
	for i, n := range base.names {
		if n != "" {
			byName[n] = i
		}
	}
	frames := map[string]bool{}
	for _, f := range doc.Frames {
		frames[strings.TrimSpace(f.Name)] = true
	}
	seen := map[string]int{}
	out := make([]*SculptShapeField, 0, len(doc.Shapes))
	for si := range doc.Shapes {
		s := &doc.Shapes[si]
		path := loaderr.Path("shapes", si)
		name := strings.TrimSpace(s.Name)
		switch {
		case name == "":
			return nil, sculptFieldErrFix(path, "add name: the morph target's name, which animations key as morph.<name>", "every shape needs a name")
		case !sculptNameRE.MatchString(name):
			return nil, sculptFieldErrFix(loaderr.Join(path, "name"), "use letters, digits, _, . and - only", "a shape's name is made of letters, digits, _, . and -, got %q", name)
		case len(s.Frames) == 0 && len(s.Primitives) == 0:
			return nil, sculptFieldErrFix(path, "list the frames or primitives it changes", "shape %q changes nothing", name)
		}
		if j, dup := seen[name]; dup {
			return nil, sculptFieldErrFix(loaderr.Join(path, "name"), "give each shape its own name", "shapes[%d] is already named %q", j, name)
		}
		seen[name] = si

		v := *doc
		v.Shapes = nil
		v.Primitives = slices.Clone(doc.Primitives)
		for _, fn := range slices.Sorted(maps.Keys(s.Frames)) {
			ff := func(key string) string { return loaderr.Join(path, "frames", fn, key) }
			if !frames[strings.TrimSpace(fn)] {
				return nil, sculptFieldErr(loaderr.Join(path, "frames", fn), "shape %q names unknown frame %q (declare it under frames)", name, fn)
			}
			if err := checkFramePose(ff, s.Frames[fn]); err != nil {
				return nil, err
			}
		}
		v.shapeFrames, v.shapePath = s.Frames, path
		// edited maps the path of each primitive key the shape sets to the shape's own, so an error on it points at the shape.
		edited := map[string]string{}
		for _, pn := range slices.Sorted(maps.Keys(s.Primitives)) {
			e := s.Primitives[pn]
			ef := func(key string) string { return loaderr.Join(path, "primitives", pn, key) }
			i, ok := byName[strings.TrimSpace(pn)]
			if !ok {
				return nil, sculptFieldErrFix(loaderr.Join(path, "primitives", pn), "give that primitive the name, or use a name under primitives", "shape %q names unknown primitive %q", name, pn)
			}
			p := &v.Primitives[i]
			if strings.ToLower(strings.TrimSpace(p.Op)) == "paint" {
				return nil, sculptFieldErr(loaderr.Join(path, "primitives", pn), "%q is a paint primitive, which changes no surface, so the shape has nothing to change on it", pn)
			}
			entries := e.entries()
			if len(entries) == 0 {
				return nil, sculptFieldErrFix(loaderr.Join(path, "primitives", pn), "set move or a key that shapes the primitive", "shape %q changes nothing on %q", name, pn)
			}
			sh := strings.ToLower(strings.TrimSpace(p.Shape))
			allowed := sculptFitFields[sh]
			for _, en := range entries {
				if en.key != "move" && !slices.Contains(allowed, en.key) {
					return nil, sculptFieldErrFix(ef(en.key), "change move or "+strings.Join(allowed, ", "), "a shape can change only what shapes a %s's surface, not %s", sh, en.key)
				}
				if err := checkFinite(ef(en.key), en.vs...); err != nil {
					return nil, err
				}
				edited[loaderr.Path("primitives", i, en.key)] = ef(en.key)
			}
			e.apply(p)
		}
		f, err := CompileSculpt(&v, resOverride)
		if err != nil {
			if fe, ok := errors.AsType[*SculptFieldError](err); ok {
				c := *fe
				if p, ok := edited[c.Field]; ok {
					c.Field = p
				}
				c.Msg = fmt.Sprintf("with shape %q: %s", name, c.Msg)
				return nil, &c
			}
			return nil, fmt.Errorf("with shape %q: %w", name, err)
		}
		if len(f.prims) != len(base.prims) || len(f.shells) != len(base.shells) {
			return nil, sculptFieldErr(path, "shape %q changes how many primitives or shells the sculpt has", name)
		}
		sf := &SculptShapeField{Name: name, Path: path, field: f, moves: make([]*shapeMove, len(base.prims))}
		sf.band = base.skinBlend
		for i := range base.prims {
			m := primMove(&base.prims[i], &f.prims[i])
			sf.moves[i] = m
			if m != nil {
				sf.moved = true
				// The blend is at least as wide as the farthest the primitive's surface travels, so a part that moves far stretches the surface over a band that wide rather than over its k.
				sf.band = math.Max(sf.band, primTravel(&base.prims[i], m))
			}
		}
		out = append(out, sf)
	}
	return out, nil
}

// primAnchor is the point a compiled primitive turns about, its axis (a capsule's or tube's direction, else zero) and its rotation.
func primAnchor(cp *compiledPrim) (c, axis [3]float64, rot [3][3]float64) {
	rot = identity3
	switch {
	case cp.tube != nil && len(cp.tube.segs) > 0:
		segs := cp.tube.segs
		for _, s := range segs {
			c = add3(c, s.a)
		}
		c = scale3(c, 1/float64(len(segs)))
		axis = sub3(segs[len(segs)-1].b, segs[0].a)
	case cp.shape == "capsule":
		c = scale3(add3(cp.a, cp.b), 0.5)
		axis = sub3(cp.b, cp.a)
	default:
		c = cp.pos
		if cp.rotated {
			rot = cp.rot
		}
	}
	return c, axis, rot
}

// primMove is the rigid motion that carries primitive a of the sculpt onto b, its compiled form in a shape: from a's anchor to b's, turned by the rotation from a's axis to b's for a capsule or tube and by b's rotation after a's inverse for the others. It is nil when the primitive did not move or turn.
func primMove(a, b *compiledPrim) *shapeMove {
	ca, axa, ra := primAnchor(a)
	cb, axb, rb := primAnchor(b)
	rot := identity3
	switch {
	case axa != axb:
		rot = rotationBetween(unit3(axa), unit3(axb))
	case ra != rb:
		rot = mulMat3(rb, transpose3(ra))
	}
	if ca == cb && rot == identity3 {
		return nil
	}
	return &shapeMove{from: ca, to: cb, rot: rot}
}

// primTravel is about the farthest m carries a point of cp's surface: its anchor's travel, and the turn times the reach of the primitive's bounds from the anchor.
func primTravel(cp *compiledPrim, m *shapeMove) float64 {
	lo, hi := primShapeBounds(cp)
	reach := 0.0
	for _, c := range [][3]float64{lo, hi} {
		reach = math.Max(reach, dist3(c, m.from))
	}
	// The chord a turn by angle θ moves a point at distance r is 2r·sin(θ/2), and 2·sin(θ/2) is the Frobenius distance of the rotation from the identity over 2.
	var fro float64
	for i := range 3 {
		for j := range 3 {
			fro += sq(m.rot[i][j] - identity3[i][j])
		}
	}
	return dist3(m.from, m.to) + reach*math.Sqrt(fro)/2
}

// rotationBetween is the smallest rotation turning the unit vector u onto the unit vector v, about their cross product (Rodrigues), or a half turn about an axis perpendicular to u when they point opposite ways.
func rotationBetween(u, v [3]float64) [3][3]float64 {
	k := cross3(u, v)
	c := dot3(u, v)
	if c <= -1+1e-12 {
		p := cross3(u, [3]float64{1, 0, 0})
		if norm3(p) < 1e-6 {
			p = cross3(u, [3]float64{0, 1, 0})
		}
		p = unit3(p)
		var r [3][3]float64
		for i := range 3 {
			for j := range 3 {
				r[i][j] = 2 * p[i] * p[j]
				if i == j {
					r[i][j]--
				}
			}
		}
		return r
	}
	if k == ([3]float64{}) {
		return identity3
	}
	kx := [3][3]float64{{0, -k[2], k[1]}, {k[2], 0, -k[0]}, {-k[1], k[0], 0}}
	kx2 := mulMat3(kx, kx)
	f := 1 / (1 + c)
	r := identity3
	for i := range 3 {
		for j := range 3 {
			r[i][j] += kx[i][j] + kx2[i][j]*f
		}
	}
	return r
}

// Projection constants, in voxels of the sculpt's grid: the step of the central-difference gradient, the distance at which a point counts as on the surface, the most a point may stay off it and still count as matched, and the Newton steps taken.
const (
	shapeGradStep  = 1e-3
	shapeTolerance = 1e-4
	shapeMatched   = 1e-2
	shapeSteps     = 32
)

// gradient is the field's central-difference gradient at p.
func (f *SculptField) gradient(p [3]float64, h float64) [3]float64 {
	var g [3]float64
	for c := range 3 {
		a, b := p, p
		a[c] += h
		b[c] -= h
		g[c] = (f.SDF(a[0], a[1], a[2]) - f.SDF(b[0], b[1], b[2])) / (2 * h)
	}
	return g
}

// project moves p onto the field's surface by Newton steps along the gradient, each the closest-point step of an exact distance and at most four times the distance long, so a shallow gradient inside a smooth blend cannot fling the point to a far surface. It returns the point, the gradient there and whether the point is within the matched distance of the surface.
func (f *SculptField) project(p [3]float64, voxel float64) ([3]float64, [3]float64, bool) {
	h, tol := shapeGradStep*voxel, shapeTolerance*voxel
	var g [3]float64
	d := 0.0
	for range shapeSteps {
		d = f.SDF(p[0], p[1], p[2])
		g = f.gradient(p, h)
		if math.Abs(d) <= tol {
			return p, g, true
		}
		gg := dot3(g, g)
		if gg < 1e-12 {
			break
		}
		step := d / gg
		if l := math.Abs(d) / math.Sqrt(gg); l > 4*math.Abs(d) {
			step *= 4 * math.Abs(d) / l
		}
		p = sub3(p, scale3(g, step))
	}
	d = f.SDF(p[0], p[1], p[2])
	g = f.gradient(p, h)
	return p, g, math.Abs(d) <= shapeMatched*voxel
}

// SculptShapeInfo is what one shape does to the final mesh of a sculpt.
type SculptShapeInfo struct {
	// Name is the shape's name, which is its morph target's, Field its path, shapes[i], and Line its line in the file.
	Name  string `json:"name"`
	Field string `json:"field"`
	Line  int    `json:"line,omitempty"`
	// Vertices is how many of the mesh's vertices the shape moves by more than a hundredth of a voxel, and MaxMove the farthest one moves, in the mesh's units.
	Vertices int     `json:"vertices"`
	MaxMove  float64 `json:"maxMove"`
	// Unmatched is how many vertices found no surface of the shape to move onto.
	Unmatched int `json:"unmatched,omitempty"`
	// SelfIntersections counts the triangle pairs of the mesh that cross with the shape at full weight but not at rest, and Crossing is a point, in the mesh's space, where two do.
	SelfIntersections int         `json:"selfIntersections,omitempty"`
	Crossing          *[3]float64 `json:"crossing,omitempty"`
	unmatchedAt       [3]float64
}

// SculptMorphs is the morph targets of a sculpt's final mesh, one per shape.
type SculptMorphs struct {
	// Names are the shapes' names, in file order, and Targets the targets of each part of the mesh, indexed by part and then shape, aligned with the part's vertices.
	Names   []string
	Targets [][]render3d.MorphTarget
	Shapes  []SculptShapeInfo
}

// MorphSculpt computes the morph target of every shape for the final mesh of sc, a sculpt built by WrapSculptAsScene or BuildSculptShellScene whose modifiers applied toWorld. Each vertex is first moved onto the sculpt's own surface (smoothing and decimation leave it a little off) and then carried towards the shape: by the rigid motions of the primitives the shape moves, blended by their shape weights there as bone weights blend a skin, and onto the shape's surface by Newton steps along the field's gradient. Its offset is the difference of the two surface points, so a vertex keeps the place smoothing gave it, and its normal turns by the rotation between the two surfaces' normals, so split and smoothed normals stay as they are. A vertex the shape does not reach keeps an offset of exactly zero. The drawable's parts get the targets through Drawable.SetMorphTargets, named after the shapes. data is the sculpt file, for the shapes' lines.
func MorphSculpt(sc *Scene, base *SculptField, shapes []*SculptShapeField, toWorld math3d.Mat4, data []byte) (*SculptMorphs, error) {
	return MorphSculptCtx(context.Background(), sc, base, shapes, toWorld, data)
}

// MorphSculptCtx is MorphSculpt that stops promptly when ctx is cancelled.
func MorphSculptCtx(ctx context.Context, sc *Scene, base *SculptField, shapes []*SculptShapeField, toWorld math3d.Mat4, data []byte) (*SculptMorphs, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 {
		return nil, errors.New("sculpt shapes: expected one drawable")
	}
	if err := takeShellTags(sc, base); err != nil {
		return nil, err
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return nil, errors.New("sculpt shapes: the mesh transform is not invertible")
	}
	scale := float64(toWorld.TransformDir(math3d.Vec3{X: 1}).Len())
	voxel := base.voxel
	parts := sc.Built.Drawables[0].Parts
	out := &SculptMorphs{Targets: make([][]render3d.MorphTarget, len(parts))}
	// rest is each vertex in sculpt space moved onto the sculpt's surface, and restG the field's gradient there.
	rest := make([][][3]float64, len(parts))
	restG := make([][][3]float64, len(parts))
	for pi := range parts {
		pos := parts[pi].Mesh.Positions
		rest[pi] = make([][3]float64, len(pos))
		restG[pi] = make([][3]float64, len(pos))
		if err := parallelChunksCtx(ctx, len(pos), func(lo, hi int) {
			for v := lo; v < hi; v++ {
				if (v&63) == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(pos[v])
				rest[pi][v], restG[pi][v], _ = base.surfaceField(sc.shellTag(pi, v)).project([3]float64{float64(q.X), float64(q.Y), float64(q.Z)}, voxel)
			}
		}); err != nil {
			return nil, err
		}
		out.Targets[pi] = make([]render3d.MorphTarget, len(shapes))
	}
	for si, s := range shapes {
		out.Names = append(out.Names, s.Name)
		line, _ := sculptFindField(data, s.Path)
		info := SculptShapeInfo{Name: s.Name, Field: s.Path, Line: line}
		for pi := range parts {
			m := &parts[pi].Mesh
			n := len(m.Positions)
			hasNormals := len(m.Normals) == n
			t := render3d.MorphTarget{Positions: make([]math3d.Vec3, n)}
			if hasNormals {
				t.Normals = make([]math3d.Vec3, n)
			}
			matched := make([]bool, n)
			if err := parallelChunksCtx(ctx, n, func(lo, hi int) {
				w := make([]float64, len(base.prims))
				mirrored := make([]bool, len(base.prims))
				for v := lo; v < hi; v++ {
					if (v&63) == 0 && ctx.Err() != nil {
						return
					}
					tag := sc.shellTag(pi, v)
					p := rest[pi][v]
					goal := p
					if s.moved {
						goal = s.carry(base.surfaceField(tag), p, w, mirrored)
					}
					q, g, ok := s.field.surfaceField(tag).project(goal, voxel)
					matched[v] = ok
					d := sub3(q, p)
					if norm3(d) <= shapeTolerance*voxel {
						continue
					}
					t.Positions[v] = toWorld.TransformDir(math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])})
					if hasNormals {
						r := rotationBetween(unit3(restG[pi][v]), unit3(g))
						nv := m.Normals[v]
						rn := rotateAbout(r, [3]float64{}, [3]float64{float64(nv.X), float64(nv.Y), float64(nv.Z)})
						t.Normals[v] = math3d.Vec3{X: float32(rn[0]) - nv.X, Y: float32(rn[1]) - nv.Y, Z: float32(rn[2]) - nv.Z}
					}
				}
			}); err != nil {
				return nil, err
			}
			for v := range n {
				l := float64(t.Positions[v].Len())
				if l > shapeMatched*voxel*scale {
					info.Vertices++
				}
				info.MaxMove = math.Max(info.MaxMove, l)
				if !matched[v] {
					if info.Unmatched == 0 {
						q := m.Positions[v]
						info.unmatchedAt = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
					}
					info.Unmatched++
				}
			}
			out.Targets[pi][si] = t
		}
		info.MaxMove = roundSig(info.MaxMove)
		out.Shapes = append(out.Shapes, info)
	}
	// The drawable carries the targets, so the exporter writes them and morph.<name> poses the drawable.
	d := sc.Built.Drawables[0]
	for pi := range parts {
		ts := make([]scenemodel.MorphTarget, len(shapes))
		for si, t := range out.Targets[pi] {
			ts[si] = scenemodel.MorphTarget{Name: out.Names[si], Positions: t.Positions, Normals: t.Normals}
		}
		if err := d.SetMorphTargets(pi, ts); err != nil {
			return nil, fmt.Errorf("sculpt shapes: %w", err)
		}
	}
	return out, nil
}

// carry moves p, a point on the surface of f, by the rigid motions of the primitives the shape moves, each weighted by its shape weight at p (a mirrored primitive's reflection by its reflected motion), leaving the share of the primitives that stay where they are at p.
func (s *SculptShapeField) carry(f *SculptField, p [3]float64, w []float64, mirrored []bool) [3]float64 {
	f.blendOf(nil, p[0], p[1], p[2], s.band, w, mirrored, blendShape)
	out := p
	for i, m := range s.moves {
		if m == nil || w[i] == 0 {
			continue
		}
		q := p
		ax := -1
		if mirrored[i] {
			ax = axisIdx(f.prims[i].mirrorAxis)
		}
		if ax >= 0 {
			q[ax] = -q[ax]
		}
		q = m.apply(q)
		if ax >= 0 {
			q[ax] = -q[ax]
		}
		out = add3(out, scale3(sub3(q, p), w[i]))
	}
	return out
}

// Apply adds the targets of shape si at weight to the positions and normals of sc's parts, as a renderer evaluating the morph target would, so a preview can show the shape.
func (m *SculptMorphs) Apply(sc *Scene, si int, weight float32) {
	parts := sc.Built.Drawables[0].Parts
	for pi := range parts {
		mesh := &parts[pi].Mesh
		t := m.Targets[pi][si]
		pos := slices.Clone(mesh.Positions)
		for v, d := range t.Positions {
			pos[v] = pos[v].Add(d.Scale(weight))
		}
		mesh.Positions = pos
		if len(t.Normals) == len(mesh.Normals) && len(t.Normals) > 0 {
			nrm := slices.Clone(mesh.Normals)
			for v, d := range t.Normals {
				nrm[v] = nrm[v].Add(d.Scale(weight)).Norm()
			}
			mesh.Normals = nrm
		}
	}
}

// SculptShapeDiagnostics reports, on each shape's line, a shape whose target moves no vertex (sculpt-shape-no-effect), one some vertices found no surface of (sculpt-shape-unmatched) and one that makes the mesh cross itself (sculpt-shape-self-intersect).
func SculptShapeDiagnostics(file string, data []byte, shapes []SculptShapeInfo) []diag.Diagnostic {
	var out []diag.Diagnostic
	add := func(s SculptShapeInfo, code, msg, fix string) {
		line, col := sculptFindField(data, s.Field)
		out = append(out, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageBuild, File: file, Line: line, Column: col, Field: s.Field, Message: s.Field + ": " + msg, Fix: fix})
	}
	for _, s := range shapes {
		if s.Vertices == 0 {
			add(s, diag.CodeSculptShapeNoEffect, fmt.Sprintf("shape %q moves no vertex of the mesh by more than a hundredth of a voxel, so its morph target does nothing", s.Name),
				"change a primitive whose surface shows, by more than a voxel: a buried or cut-away primitive shapes nothing, and a snapped one snaps back onto its target")
		}
		if s.Unmatched > 0 {
			add(s, diag.CodeSculptShapeUnmatched, fmt.Sprintf("%d vertices, one at %s, found no surface of shape %q near where it carries them, so the target leaves them off the shape's surface", s.Unmatched, fmtVec3(s.unmatchedAt), s.Name),
				"make the shape move and turn parts rather than add, remove, split or join them, which the same vertices cannot follow")
		}
		if s.SelfIntersections > 0 && s.Crossing != nil {
			add(s, diag.CodeSculptShapeSelfIntersect, fmt.Sprintf("shape %q at full weight makes %d triangle pairs of the mesh cross that do not cross at rest, one at %s", s.Name, s.SelfIntersections, fmtVec3(*s.Crossing)),
				"move the shape's parts less far, or so they slide along the surface they meet rather than through it")
		}
	}
	return out
}
