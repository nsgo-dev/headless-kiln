package scenesculpt

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// SculptMaxShapes is the most shapes a sculpt declares.
const SculptMaxShapes = 64

// SculptShape is one named shape key of a SculptDoc: the frames it moves or turns, each entry applied over the pose as a pose's entry is applied over the frame, and the primitives it changes, by name. kiln sculpt writes it as a morph target of the mesh named Name, the offsets that carry the mesh's vertices onto the surface the sculpt has with the shape applied.
type SculptShape struct {
	Name       string                     `yaml:"name"`
	Frames     map[string]SculptFramePose `yaml:"frames"`
	Primitives map[string]SculptShapeEdit `yaml:"primitives"`
	// Blink is whether the shape also closes the sculpt's eyes that blink, and Look where it turns them: to the viewer's right and up, each from -1 to 1 (sceneeyes).
	Blink bool       `yaml:"-"`
	Look  [2]float64 `yaml:"-"`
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

// EyesOnly reports whether the shape changes nothing but the eyes.
func (s *SculptShape) EyesOnly() bool {
	return len(s.Frames) == 0 && len(s.Primitives) == 0 && (s.Blink || s.Look != [2]float64{})
}

// shapeEditEntry is one key a SculptShapeEdit sets and its numbers.
type shapeEditEntry struct {
	Key string    `json:"-" yaml:"-" xml:"-"`
	Vs  []float64 `json:"-" yaml:"-" xml:"-"`
}

// entries lists the keys e sets, in declaration order.
func (e *SculptShapeEdit) Entries() []shapeEditEntry {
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
func (e *SculptShapeEdit) Apply(p *SculptPrimitive) {
	keys := maps.Clone(p.keys)
	if keys == nil {
		keys = map[string]bool{}
	}
	for _, en := range e.Entries() {
		keys[en.Key] = true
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
	move := func(v *[3]float64) { *v = scenecore1.Add3(*v, m) }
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

// shapeMove is a rigid motion x -> to + rot·(x - from).
type ShapeMove struct {
	from, to [3]float64
	Rot      [3][3]float64 `json:"-" yaml:"-" xml:"-"`
}

func (m *ShapeMove) Apply(x [3]float64) [3]float64 {
	return scenecore1.Add3(m.to, scenecore3.Sub3(RotateAbout(m.Rot, m.from, x), m.from))
}

// primAnchor is the point a compiled primitive turns about, its axis (a capsule's or tube's direction, else zero) and its rotation.
func primAnchor(cp *CompiledPrim) (c, axis [3]float64, rot [3][3]float64) {
	rot = scenecore3.Identity3
	switch {
	case cp.Tube != nil && len(cp.Tube.Segs) > 0:
		segs := cp.Tube.Segs
		for _, s := range segs {
			c = scenecore1.Add3(c, s.A)
		}
		c = Scale3(c, 1/float64(len(segs)))
		axis = scenecore3.Sub3(segs[len(segs)-1].B, segs[0].A)
	case cp.Shape == "capsule":
		c = Scale3(scenecore1.Add3(cp.A, cp.B), 0.5)
		axis = scenecore3.Sub3(cp.B, cp.A)
	default:
		c = cp.Pos
		if cp.Rotated {
			rot = cp.Rot
		}
	}
	return c, axis, rot
}

// primMove is the rigid motion that carries primitive a of the sculpt onto b, its compiled form in a shape: from a's anchor to b's, turned by the rotation from a's axis to b's for a capsule or tube and by b's rotation after a's inverse for the others. It is nil when the primitive did not move or turn.
func PrimMove(a, b *CompiledPrim) *ShapeMove {
	ca, axa, ra := primAnchor(a)
	cb, axb, rb := primAnchor(b)
	rot := scenecore3.Identity3
	switch {
	case axa != axb:
		rot = RotationBetween(Unit3(axa), Unit3(axb))
	case ra != rb:
		rot = MulMat3(rb, transpose3(ra))
	}
	if ca == cb && rot == scenecore3.Identity3 {
		return nil
	}
	return &ShapeMove{from: ca, to: cb, Rot: rot}
}

// primTravel is about the farthest m carries a point of cp's surface: its anchor's travel, and the turn times the reach of the primitive's bounds from the anchor.
func PrimTravel(cp *CompiledPrim, m *ShapeMove) float64 {
	lo, hi := primShapeBounds(cp)
	reach := 0.0
	for _, c := range [][3]float64{lo, hi} {
		reach = math.Max(reach, Dist3(c, m.from))
	}
	// The chord a turn by angle θ moves a point at distance r is 2r·sin(θ/2), and 2·sin(θ/2) is the Frobenius distance of the rotation from the identity over 2.
	var fro float64
	for i := range 3 {
		for j := range 3 {
			fro += Sq(m.Rot[i][j] - scenecore3.Identity3[i][j])
		}
	}
	return Dist3(m.from, m.to) + reach*math.Sqrt(fro)/2
}

// rotationBetween is the smallest rotation turning the unit vector u onto the unit vector v, about their cross product (Rodrigues), or a half turn about an axis perpendicular to u when they point opposite ways.
func RotationBetween(u, v [3]float64) [3][3]float64 {
	k := scenecore3.Cross3(u, v)
	c := scenecore3.Dot3(u, v)
	if c <= -1+1e-12 {
		p := scenecore3.Cross3(u, [3]float64{1, 0, 0})
		if Norm3(p) < 1e-6 {
			p = scenecore3.Cross3(u, [3]float64{0, 1, 0})
		}
		p = Unit3(p)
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
		return scenecore3.Identity3
	}
	kx := [3][3]float64{{0, -k[2], k[1]}, {k[2], 0, -k[0]}, {-k[1], k[0], 0}}
	kx2 := MulMat3(kx, kx)
	f := 1 / (1 + c)
	r := scenecore3.Identity3
	for i := range 3 {
		for j := range 3 {
			r[i][j] += kx[i][j] + kx2[i][j]*f
		}
	}
	return r
}

// Projection constants, in voxels of the sculpt's grid: the step of the central-difference gradient, the distance at which a point counts as on the surface, the most a point may stay off it and still count as matched, and the Newton steps taken.
const (
	ShapeGradStep  = 1e-3
	ShapeTolerance = 1e-4
	ShapeMatched   = 1e-2
	ShapeSteps     = 32
)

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
	UnmatchedAt       [3]float64  `json:"-" yaml:"-" xml:"-"`
	// Eyes is whether the shape moves the eyes.
	Eyes bool `json:"-" yaml:"-" xml:"-"`
	// EyesOnly is whether it moves nothing else.
	EyesOnly bool `json:"-" yaml:"-" xml:"-"`
}

// AuthoredShapes is how many of shapes change more than the eyes, which every sculpt with eyes has shapes for: what a format without morph targets loses of the file.
func AuthoredShapes(shapes []SculptShapeInfo) int {
	n := 0
	for i := range shapes {
		if !shapes[i].EyesOnly {
			n++
		}
	}
	return n
}

// SculptShapeDiagnostics reports, on each shape's line, a shape whose target moves no vertex (sculpt-shape-no-effect), one some vertices found no surface of (sculpt-shape-unmatched) and one that makes the mesh cross itself (sculpt-shape-self-intersect).
func SculptShapeDiagnostics(file string, data []byte, shapes []SculptShapeInfo) []diag.Diagnostic {
	var out []diag.Diagnostic
	add := func(s SculptShapeInfo, code, msg, fix string) {
		line, col := SculptFindField(data, s.Field)
		out = append(out, diag.Diagnostic{Severity: diag.Warning, Code: code, Stage: diag.StageBuild, File: file, Line: line, Column: col, Field: s.Field, Message: s.Field + ": " + msg, Fix: fix})
	}
	for _, s := range shapes {
		if s.Vertices == 0 && !s.EyesOnly {
			add(s, diag.CodeSculptShapeNoEffect, fmt.Sprintf("shape %q moves no vertex of the mesh by more than a hundredth of a voxel, so its morph target does nothing", s.Name),
				"change a primitive whose surface shows, by more than a voxel: a buried or cut-away primitive shapes nothing, and a snapped one snaps back onto its target")
		}
		if s.Unmatched > 0 {
			add(s, diag.CodeSculptShapeUnmatched, fmt.Sprintf("%d vertices, one at %s, found no surface of shape %q near where it carries them, so the target leaves them off the shape's surface", s.Unmatched, FmtVec3(s.UnmatchedAt), s.Name),
				"make the shape move and turn parts rather than add, remove, split or join them, which the same vertices cannot follow")
		}
		if s.SelfIntersections > 0 && s.Crossing != nil {
			add(s, diag.CodeSculptShapeSelfIntersect, fmt.Sprintf("shape %q at full weight makes %d triangle pairs of the mesh cross that do not cross at rest, one at %s", s.Name, s.SelfIntersections, FmtVec3(*s.Crossing)),
				"move the shape's parts less far, or so they slide along the surface they meet rather than through it")
		}
	}
	return out
}
