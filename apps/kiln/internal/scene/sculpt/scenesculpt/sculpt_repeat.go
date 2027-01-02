package scenesculpt

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// SculptRepeat is a primitive's repeat: Count copies of it, copy j at t = ease(j/(Count-1)) scaled uniformly by lerp(1, Scale, t) about Pivot, turned by t·Rot about Pivot and moved by t·Offset, with its colour faded towards Color by t when set. Offset, Rot, Scale and Color may instead be keys of t. With Along the copies are placed along a curve at arc-length fractions between T's two ends, turned with its rotation-minimising frame when Align is tangent, and Alternate changes every n-th copy. At lists the copies' places instead of Count, each [x, y, z] or [x, y, z, scale], the primitive being written about the origin as along a curve. On names what the copies of At or Along stand on: each moves up or down, or to the nearest ground where that is much nearer, until its place is on the surface.
type SculptRepeat struct {
	Count     int                    `yaml:"count"`
	At        [][]float64            `yaml:"at"`
	Offset    SculptRepeatVec        `yaml:"offset"`
	Rot       SculptRepeatVec        `yaml:"rot"`
	Scale     SculptCurve            `yaml:"scale"`
	Pivot     *[3]float64            `yaml:"pivot"`
	Color     SculptRepeatColor      `yaml:"color"`
	Ease      string                 `yaml:"ease"`
	Along     *SculptRepeatAlong     `yaml:"along"`
	On        string                 `yaml:"on"`
	T         *[2]float64            `yaml:"t"`
	Align     string                 `yaml:"align"`
	Closed    *bool                  `yaml:"closed"`
	Alternate *SculptRepeatAlternate `yaml:"alternate"`
	Jitter    *SculptRepeatJitter    `yaml:"jitter"`
}

// Repeat limits: the copies one repeat makes, and the primitives a sculpt may have once every repeat is expanded.
const (
	SculptRepeatMinCount        = 2
	SculptRepeatMaxCount        = 256
	SculptMaxExpandedPrimitives = 4096
)

// repeatXform is the transform of one repeated copy: a point p goes to pivot + s·R·(p - pivot) + off. geom is false for the first copy (t = 0), which keeps the authored geometry bit for bit; rotated is false when R is the identity. fade, when set, is the linear end colour the copy's colour moves towards by t.
type RepeatXform struct {
	T          float64 `json:"-" yaml:"-" xml:"-"`
	mix        float64
	Geom       bool
	S          float64 `json:"-" yaml:"-" xml:"-"`
	Rotated    bool
	R          [3][3]float64
	pivot, Off [3]float64   `json:"-" yaml:"-" xml:"-"`
	Fade       *math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	// stretch is the jittered length factor of a copied tube or capsule (stretchPrimitive), 0 for none.
	stretch float64
}

// point maps a point of the authored primitive to the copy.
func (x *RepeatXform) Point(p [3]float64) [3]float64 {
	if !x.Geom {
		return p
	}
	d := Scale3(scenecore3.Sub3(p, x.pivot), x.S)
	if x.Rotated {
		d = RotateAbout(x.R, [3]float64{}, d)
	}
	return [3]float64{x.pivot[0] + d[0] + x.Off[0], x.pivot[1] + d[1] + x.Off[1], x.pivot[2] + d[2] + x.Off[2]}
}

// unpoint maps a point of the copy back to the authored primitive.
func (x *RepeatXform) unpoint(p [3]float64) [3]float64 {
	if !x.Geom {
		return p
	}
	d := [3]float64{p[0] - x.pivot[0] - x.Off[0], p[1] - x.pivot[1] - x.Off[1], p[2] - x.pivot[2] - x.Off[2]}
	if x.Rotated {
		d = RotateAbout(transpose3(x.R), [3]float64{}, d)
	}
	d = Scale3(d, 1/x.S)
	return [3]float64{x.pivot[0] + d[0], x.pivot[1] + d[1], x.pivot[2] + d[2]}
}

// dir turns a direction of the authored primitive into the copy's, and undir turns it back.
func (x *RepeatXform) Dir(v [3]float64) [3]float64 {
	if !x.Geom || !x.Rotated {
		return v
	}
	return RotateAbout(x.R, [3]float64{}, v)
}

func (x *RepeatXform) undir(v [3]float64) [3]float64 {
	if !x.Geom || !x.Rotated {
		return v
	}
	return RotateAbout(transpose3(x.R), [3]float64{}, v)
}

// length scales a length of the authored primitive to the copy's.
func (x *RepeatXform) InternalLength(v float64) float64 {
	if !x.Geom {
		return v
	}
	return v * x.S
}

// Stood is the transform with the copy turned by turn, nil for none, and its place, where the origin goes, at q.
func (x *RepeatXform) Stood(q [3]float64, turn *[3][3]float64) *RepeatXform {
	c := RepeatXform{S: 1}
	if x != nil {
		c = *x
	}
	if !c.Geom {
		c.Geom, c.S, c.Rotated, c.pivot, c.Off = true, 1, false, [3]float64{}, [3]float64{}
	}
	switch {
	case turn == nil:
	case c.Rotated:
		c.R = MulMat3(*turn, c.R)
	default:
		c.Rotated, c.R = true, *turn
	}
	at := c.Point([3]float64{})
	for k := range q {
		c.Off[k] += q[k] - at[k]
	}
	return &c
}

// color fades the copy's linear colour c towards the end colour by mix.
func (x *RepeatXform) Color(c math3d.Vec4) math3d.Vec4 {
	if x.Fade == nil {
		return c
	}
	if x.mix == 1 {
		return math3d.Vec4{X: x.Fade.X, Y: x.Fade.Y, Z: x.Fade.Z, W: c.W}
	}
	l := func(a, b float32) float32 { return float32((1-x.mix)*float64(a) + x.mix*float64(b)) }
	return math3d.Vec4{X: l(c.X, x.Fade.X), Y: l(c.Y, x.Fade.Y), Z: l(c.Z, x.Fade.Z), W: c.W}
}

// apply moves, turns and scales a compiled ellipsoid, box, torus, sphere or capsule to the copy, after its own rot. A tube's copy is made in compileTube, where its points are.
func (x *RepeatXform) Apply(cp *CompiledPrim) {
	if !x.Geom {
		return
	}
	switch cp.Shape {
	case "capsule":
		cp.A, cp.B = x.Point(cp.A), x.Point(cp.B)
		cp.R1, cp.R2 = x.InternalLength(cp.R1), x.InternalLength(cp.R2)
		return
	case "sphere":
		cp.R1 = x.InternalLength(cp.R1)
	case "ellipsoid":
		cp.Radii = Scale3(cp.Radii, x.S)
	case "box":
		cp.HalfSize = Scale3(cp.HalfSize, x.S)
		cp.Round = x.InternalLength(cp.Round)
	case "torus":
		cp.R1, cp.R2 = x.InternalLength(cp.R1), x.InternalLength(cp.R2)
	case "panel":
		pn := *cp.Panel
		pn.Scale *= x.S
		cp.Panel = &pn
	}
	cp.Pos = x.Point(cp.Pos)
	if x.Rotated && cp.Shape != "sphere" {
		// The copy's frame is the repeat's rotation after the primitive's own.
		if cp.Rotated {
			cp.Rot = MulMat3(x.R, cp.Rot)
		} else {
			cp.Rotated, cp.Rot = true, x.R
		}
	}
}

// TurnOnto is the shortest rotation that takes the unit vector a onto the unit vector b.
func TurnOnto(a, b [3]float64) [3][3]float64 {
	v, c := scenecore3.Cross3(a, b), scenecore3.Dot3(a, b)
	if c < -1+1e-9 {
		// Opposite: half a turn about any axis square to a.
		k := Unit3(scenecore3.Cross3(a, [3]float64{1, 0, 0}))
		if k == [3]float64{} || math.Abs(a[0]) > .9 {
			k = Unit3(scenecore3.Cross3(a, [3]float64{0, 0, 1}))
		}
		var m [3][3]float64
		for i := range 3 {
			for j := range 3 {
				m[i][j] = 2 * k[i] * k[j]
			}
			m[i][i]--
		}
		return m
	}
	w := 1 / (1 + c)
	return [3][3]float64{
		{c + w*v[0]*v[0], w*v[0]*v[1] - v[2], w*v[0]*v[2] + v[1]},
		{w*v[0]*v[1] + v[2], c + w*v[1]*v[1], w*v[1]*v[2] - v[0]},
		{w*v[0]*v[2] - v[1], w*v[1]*v[2] + v[0], c + w*v[2]*v[2]},
	}
}

// mulMat3 is the matrix product a·b.
func MulMat3(a, b [3][3]float64) [3][3]float64 {
	var m [3][3]float64
	for i := range 3 {
		for j := range 3 {
			m[i][j] = a[i][0]*b[0][j] + a[i][1]*b[1][j] + a[i][2]*b[2][j]
		}
	}
	return m
}

// sculptEase maps u in [0, 1] by the named easing: linear, in (u²), out (1 - (1-u)²) or inOut (2u² below one half, 1 - 2(1-u)² above). Each gives exactly 0 at 0 and 1 at 1.
func sculptEase(ease string, u float64) float64 {
	switch ease {
	case "in":
		return u * u
	case "out":
		return 1 - (1-u)*(1-u)
	case "inout":
		if u < 0.5 {
			return 2 * u * u
		}
		return 1 - 2*(1-u)*(1-u)
	}
	return u
}

// expandedPrim is one primitive of the expanded list CompileSculpt folds: an authored primitive, or one copy of a repeated one. path is the field path diagnostics name it by, "primitives[i]" or "primitives[i]#j"; src is i, xf the transform from the authored primitive to sculpt space, the copy's and then its frame's (nil for neither), and frame the frame's alone (nil for none).
type expandedPrim struct {
	P    SculptPrimitive `json:"-" yaml:"-" xml:"-"`
	Path string
	Src  int `json:"-" yaml:"-" xml:"-"`
	// j is the copy's index, 0 for a primitive without repeat; it offsets the copy's detail seeds so the copies differ.
	J     int          `json:"-" yaml:"-" xml:"-"`
	Xf    *RepeatXform `json:"-" yaml:"-" xml:"-"`
	frame *RepeatXform
	// On names the ground the copy stands on, "" for a copy that stays where its repeat puts it.
	On string `json:"-" yaml:"-" xml:"-"`
	// Plate is whether a cover laid the primitive (LayCover), and Ride the bones of the chain it then follows, nil for none.
	Plate bool `json:"-" yaml:"-" xml:"-"`
	// Skirt is how far under a plate its solid goes on, to close the space down to its body (compiledCover.closeUnder), in the primitive's own units.
	Skirt float64    `json:"-" yaml:"-" xml:"-"`
	Ride  *PlateRide `json:"-" yaml:"-" xml:"-"`
	// Worn is the compiled paint of an ornament on the primitive before it, in place of P, nil for every other.
	Worn *CompiledPrim `json:"-" yaml:"-" xml:"-"`
	// Joints are the joints of a limb that begins with the primitive, by kiln rig's names for its landmarks, where they are in the sculpt.
	Joints map[string][3]float64 `json:"-" yaml:"-" xml:"-"`
	// Limb is how that limb runs, for the fur on it, nil for a primitive that begins none.
	Limb *Limb `json:"-" yaml:"-" xml:"-"`
}

// A Limb is an animal's leg in a sculpt: its line from the elbow or knee over the wrist or hock and the ball of the foot to the tips of the toes, and the animal's height at the withers. Seam is where the foot's own surface takes over from the leg's along Down, of length 1, which is none when they are one surface.
type Limb struct {
	Line       [4][3]float64
	Size       float64
	Seam, Down [3]float64
}

// Mirrored is l across the body, whose two sides lie along an axis.
func (l Limb) Mirrored(axis int) Limb {
	for i := range l.Line {
		l.Line[i][axis] *= -1
	}
	l.Seam[axis] *= -1
	l.Down[axis] *= -1
	return l
}

// PutJoint puts the joint name at into joints, which keeps the first of a name.
func PutJoint(joints map[string][3]float64, name string, at [3]float64) {
	if _, ok := joints[name]; !ok {
		joints[name] = at
	}
}

// OtherSide is the name of the joint across the body from the one called name.
func OtherSide(name string) string {
	if n, ok := strings.CutSuffix(name, ".L"); ok {
		return n + ".R"
	}
	if n, ok := strings.CutSuffix(name, ".R"); ok {
		return n + ".L"
	}
	return name
}

// At is where the point p of e, as it is written, is in the sculpt.
func (e *expandedPrim) At(p [3]float64) [3]float64 {
	if e.Xf == nil {
		return p
	}
	return e.Xf.Point(p)
}

// frameDir turns a snap's dir, written in the primitive's frame, into sculpt space; its gap and reach stay sculpt metres.
// ExpandedPrim is expandedPrim for the packages that lay ribs.
type ExpandedPrim = expandedPrim

// WornBy is the paint cp of an ornament that e wears, next in the list after it.
func (e *expandedPrim) WornBy(cp *CompiledPrim) []expandedPrim {
	return []expandedPrim{{Path: e.Path, Src: e.Src, J: e.J, Worn: cp}}
}

// Made is p, a primitive kiln made for e, in e's place in the list.
func (e *expandedPrim) Made(p SculptPrimitive) expandedPrim {
	out := *e
	out.P, out.P.keys = p, nil
	out.scalePoints()
	return out
}

// Scale is how many times as large e is built as it is written.
func (e *expandedPrim) Scale() float64 {
	if e.Xf == nil {
		return 1
	}
	return e.Xf.InternalLength(1)
}

func (e *expandedPrim) FrameDir(s *ResolvedSnap) {
	if e.frame != nil && s != nil && s.HasDir {
		s.Dir = e.frame.Dir(s.Dir)
	}
}

// PointsAt is where the points of p are in the sculpt, xf being the frame or the copy p is written in and each point's own frame going before it.
func (p *SculptPrimitive) PointsAt(xf *RepeatXform) [][3]float64 {
	if len(p.Points) == 0 {
		return nil
	}
	pts := make([][3]float64, len(p.Points))
	for j := range pts {
		if pts[j] = p.Points[j].Pos; xf != nil {
			pts[j] = xf.Point(pts[j])
		}
	}
	p.placeOwnFramePoints(pts)
	return pts
}

// scalePoints gives the primitive's tube points their own copy with radii and widths scaled by xf, or by the frame a point names, and a generated tube's radius and width curves with them.
func (e *expandedPrim) scalePoints() {
	if len(e.P.Points) == 0 || ((e.Xf == nil || !e.Xf.Geom) && e.P.pointFrames == nil) {
		return
	}
	pts := make([]SculptTubePoint, len(e.P.Points))
	for k, q := range e.P.Points {
		switch {
		case e.P.pointFrames != nil && e.P.pointFrames[k].own:
			if fx := e.P.pointFrames[k].xf; fx != nil {
				q.Radius, q.Width = fx.InternalLength(q.Radius), fx.InternalLength(q.Width)
			}
		case e.Xf != nil:
			q.Radius, q.Width = e.Xf.InternalLength(q.Radius), e.Xf.InternalLength(q.Width)
		}
		pts[k] = q
	}
	e.P.Points = pts
	if e.P.curves != nil {
		e.P.curves = e.P.curves.Scaled(e.Xf.InternalLength(1))
	}
}

// sub is the field path of key (and any further parts) under the expanded primitive.
func (e *expandedPrim) Sub(parts ...any) string { return SubPath(e.Path, parts...) }

// subPath appends the loaderr path of parts to base.
func SubPath(base string, parts ...any) string {
	if len(parts) == 0 {
		return base
	}
	p := loaderr.Path(parts...)
	if base == "" {
		return p
	}
	if strings.HasPrefix(p, "[") {
		return base + p
	}
	return base + "." + p
}

// repeatPivot is the point a primitive's own rot turns it about, the default pivot of its repeat: a capsule's midpoint, a tube's centroid, any other shape's pos.
func repeatPivot(p *SculptPrimitive) [3]float64 {
	switch strings.ToLower(strings.TrimSpace(p.Shape)) {
	case "capsule":
		return [3]float64{(p.A[0] + p.B[0]) * 0.5, (p.A[1] + p.B[1]) * 0.5, (p.A[2] + p.B[2]) * 0.5}
	case "tube":
		var c [3]float64
		n := float64(len(p.Points))
		for _, q := range p.Points {
			for k := range 3 {
				c[k] += q.Pos[k] / n
			}
		}
		return c
	}
	return p.Pos
}

// expandSculptPrimitives validates every repeat and every tube written with from, and expands doc.Primitives into the list CompileSculpt folds: each repeated primitive becomes its copies, in index order at its own position, so groups, order rules and snaps see them as if written out by hand. frameOf gives primitive i's frame transform, which applies after the repeat: a repeat steps in frame coordinates. A tube's point radii and widths are scaled here; every other length and position is mapped as the primitive compiles, after its own rot. A primitive with cover stays one entry here, since its plates lie on the solid the entries before it build: the compile puts them in its place when it gets there (LayCover).
func ExpandSculptPrimitives(doc *SculptDoc, frameOf func(i int, p *SculptPrimitive) (*RepeatXform, error), frameByName func(field, name string) (*RepeatXform, error)) ([]expandedPrim, error) {
	total := 0
	lastRepeat := -1
	for i := range doc.Primitives {
		if st := doc.Primitives[i].Strands; st != nil && st.Count >= 2 && st.Count <= SculptStrandsMaxCount {
			lastRepeat = i
			total += st.Count
			continue
		}
		if lk := doc.Primitives[i].Locks; lk != nil && lk.Count >= 1 && lk.Count <= SculptStrandsMaxCount && doc.Primitives[i].Strands == nil {
			lastRepeat = i
			total += lk.Count
			continue
		}
		if r := doc.Primitives[i].Repeat; r != nil {
			lastRepeat = i
			if len(r.At) > 0 {
				total += len(r.At)
				continue
			}
			if r.Count >= SculptRepeatMinCount && r.Count <= SculptRepeatMaxCount {
				total += r.Count
				continue
			}
		}
		total++
	}
	x, err := newExpandContext(doc, frameOf, frameByName)
	if err != nil {
		return nil, err
	}
	out := make([]expandedPrim, 0, min(total, SculptMaxExpandedPrimitives))
	for i := range doc.Primitives {
		p := doc.Primitives[i]
		p.pointFrames = x.pointFrames[i]
		path := loaderr.Path("primitives", i)
		if p.Strands != nil || p.Locks != nil {
			frame, err := frameOf(i, &p)
			if err != nil {
				return nil, err
			}
			key := "locks"
			var strands []expandedPrim
			if p.Locks != nil {
				strands, err = expandLocks(x, i, &p, frame)
			} else {
				key = "strands"
				strands, err = expandStrands(x, i, &p, frame)
			}
			if err != nil {
				return nil, err
			}
			if len(out)+len(strands) > SculptMaxExpandedPrimitives || (i == lastRepeat && total > SculptMaxExpandedPrimitives) {
				return nil, SculptFieldErrFix(SubPath(path, key, "count"), "use fewer strands, locks, copies or primitives", "the sculpt expands to %d primitives with its repeats, strands and locks, more than the %d kiln compiles", total, SculptMaxExpandedPrimitives)
			}
			out = append(out, strands...)
			continue
		}
		if p.Ribs != nil {
			// The ribs take their centre lines from the body built before them (LayRibs).
			if strings.ToLower(strings.TrimSpace(p.Shape)) != "tube" {
				return nil, SculptFieldErrFix(SubPath(path, "ribs"), "write shape: tube with a radius", "only a tube makes ribs, not a %s", p.Shape)
			}
			frame, err := frameOf(i, &p)
			if err != nil {
				return nil, err
			}
			out = append(out, expandedPrim{P: p, Path: path, Src: i, Xf: frame, frame: frame})
			continue
		}
		// A tube written with from becomes the tube of the points it generates before anything reads its points: its repeat pivots about their centroid and scales their radii.
		if err := ResolveTubeParams(path, &p, x.profiles); err != nil {
			return nil, err
		}
		frame, err := frameOf(i, &p)
		if err != nil {
			return nil, err
		}
		r := p.Repeat
		if r == nil || p.Cover != nil {
			e := expandedPrim{P: p, Path: path, Src: i, Xf: frame, frame: frame}
			e.scalePoints()
			out = append(out, e)
			continue
		}
		field := func(key string) string { return loaderr.Path("primitives", i, "repeat", key) }
		count := "count"
		if r.At != nil {
			if r, err = repeatAt(field, r); err != nil {
				return nil, err
			}
			p.Repeat, count = r, "at"
		} else if r.Count < SculptRepeatMinCount || r.Count > SculptRepeatMaxCount {
			return nil, SculptFieldErrFix(field("count"), fmt.Sprintf("set count between %d and %d, or drop repeat for a single primitive", SculptRepeatMinCount, SculptRepeatMaxCount), "a repeat makes %d to %d copies, got %d", SculptRepeatMinCount, SculptRepeatMaxCount, r.Count)
		}
		if len(out)+r.Count > SculptMaxExpandedPrimitives || (i == lastRepeat && total > SculptMaxExpandedPrimitives) {
			return nil, SculptFieldErrFix(field(count), "use fewer copies, or fewer primitives", "the sculpt expands to %d primitives with its repeats, more than the %d kiln compiles", total, SculptMaxExpandedPrimitives)
		}
		if strings.TrimSpace(r.On) != "" && r.Along == nil && r.At == nil {
			return nil, SculptFieldErrFix(field("on"), "list the copies' places under at, or give a curve under along, and write the primitive about the origin", "on stands each copy's place on a surface, and copies of a count and an offset have no place")
		}
		copyXform, err := compileRepeat(x, i, &p, frame)
		if err != nil {
			return nil, err
		}
		for j := range r.Count {
			xf := copyXform(j)
			cp := p
			cp.Repeat = nil
			stretchPrimitive(&cp, xf.stretch)
			e := expandedPrim{P: cp, Path: path + "#" + strconv.Itoa(j), Src: i, J: j, Xf: composeXform(frame, xf), frame: frame, On: strings.TrimSpace(r.On)}
			e.scalePoints()
			out = append(out, e)
		}
	}
	return out, nil
}

// repeatAt is the repeat r with the count its places give it, each place checked.
func repeatAt(field func(key string) string, r *SculptRepeat) (*SculptRepeat, error) {
	n := len(r.At)
	switch {
	case r.Count != 0 && r.Count != n:
		return nil, SculptFieldErrFix(field("count"), "drop count: at says how many copies there are", "at lists %d places, not %d", n, r.Count)
	case n < 1 || n > SculptRepeatMaxCount:
		return nil, SculptFieldErr(field("at"), "a repeat makes 1 to %d copies at the places it lists, got %d", SculptRepeatMaxCount, n)
	case r.Along != nil:
		return nil, SculptFieldErrFix(field("at"), "keep at or along, and drop the other", "the copies go to the places at lists or along a curve, not both")
	}
	for k, q := range r.At {
		at := SubPath(field("at"), k)
		if len(q) != 3 && len(q) != 4 {
			return nil, SculptFieldErrFix(at, "write [x, y, z] or [x, y, z, scale]", "a place has 3 or 4 numbers, got %d", len(q))
		}
		if err := CheckFinite(at, q...); err != nil {
			return nil, err
		}
		if len(q) == 4 && q[3] <= 0 {
			return nil, SculptFieldErr(SubPath(at, 3), "a copy's scale must be positive, got %v", q[3])
		}
	}
	c := *r
	c.Count = n
	return &c, nil
}

// sculptNameRE is the form of a primitive's name.
var SculptNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// sculptPrimitiveNames validates the names of doc's primitives, each optional, of sculptNameRE's form and unique, and returns them indexed like doc.Primitives.
func SculptPrimitiveNames(doc *SculptDoc) ([]string, error) {
	names := make([]string, len(doc.Primitives))
	seen := map[string]int{}
	for i := range doc.Primitives {
		n := doc.Primitives[i].Name
		if n == "" && !doc.Primitives[i].keys["name"] {
			continue
		}
		field := loaderr.Path("primitives", i, "name")
		if !SculptNameRE.MatchString(n) {
			return nil, SculptFieldErrFix(field, "use letters, digits, _, . and - only", "a primitive's name is made of letters, digits, _, . and -, got %q", n)
		}
		if j, dup := seen[n]; dup {
			return nil, SculptFieldErrFix(field, "give each primitive its own name", "primitives[%d] is already named %q", j, n)
		}
		seen[n] = i
		names[i] = n
	}
	return names, nil
}

// labelSculptPath prints the name of the primitive a field path starts with after its index, so "primitives[3]#2.radius" of a primitive named wing reads "primitives[3]#2(wing#2).radius"; a path of anything else, or of a primitive without a name, is returned as it is. names is indexed like the file's primitives list.
func LabelSculptPath(path string, names []string) string {
	rest, ok := strings.CutPrefix(path, "primitives[")
	if !ok {
		return path
	}
	end := strings.IndexByte(rest, ']')
	if end < 0 {
		return path
	}
	i, err := strconv.Atoi(rest[:end])
	if err != nil || i < 0 || i >= len(names) || names[i] == "" {
		return path
	}
	head := len("primitives[") + end + 1
	copyEnd := head
	if copyEnd < len(path) && path[copyEnd] == '#' {
		copyEnd++
		for copyEnd < len(path) && path[copyEnd] >= '0' && path[copyEnd] <= '9' {
			copyEnd++
		}
	}
	return path[:copyEnd] + "(" + names[i] + path[head:copyEnd] + ")" + path[copyEnd:]
}

// sculptTagRE matches what sculptTag keeps of a group's or frame's name.
var sculptTagRE = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// sculptTag is how diagnostics and legends name a primitive: its name, or for one without, its group's name, else its frame's, and its shape, joined by a dot, such as crest.ellipsoid, or the shape alone, so an unnamed primitive still says what it is. Characters a name could not hold become _, so the tag reads back off a path as a name does.
func sculptTag(name, shape, group, frame string) string {
	if name != "" {
		return name
	}
	shape = strings.ToLower(strings.TrimSpace(shape))
	if !SculptNameRE.MatchString(shape) {
		shape = "primitive"
	}
	owner := strings.TrimSpace(group)
	if owner == "" {
		owner = strings.TrimSpace(frame)
	}
	if owner == "" {
		return shape
	}
	return sculptTagRE.ReplaceAllString(owner, "_") + "." + shape
}

// sculptPrimitiveTags is sculptTag of each of doc's primitives, names their validated names.
func SculptPrimitiveTags(doc *SculptDoc, names []string) []string {
	tags := make([]string, len(doc.Primitives))
	for i := range doc.Primitives {
		p := &doc.Primitives[i]
		tags[i] = sculptTag(names[i], p.Shape, p.Group, p.Frame)
	}
	return tags
}

// sculptLabelRE matches the name labelSculptPath adds to a path.
var sculptLabelRE = regexp.MustCompile(`\([A-Za-z0-9_.#-]*\)`)

// sculptFindField places a sculpt field path in data, also one labelSculptPath has named: a repeated copy's path, "primitives[i]#j" and what follows it, is placed on the authored primitive's key, and the copy itself on its repeat or cover.
func SculptFindField(data []byte, field string) (line, col int) {
	field = sculptLabelRE.ReplaceAllString(field, "")
	head, rest, ok := strings.Cut(field, "#")
	if !ok {
		return diag.FindField(data, field)
	}
	k := strings.IndexAny(rest, ".[")
	if k < 0 {
		// A key the primitive does not have is placed on the primitive itself.
		at, atCol := diag.FindField(data, head)
		if line, col = diag.FindField(data, head+".cover"); line != at || col != atCol {
			return line, col
		}
		return diag.FindField(data, head+".repeat")
	}
	return diag.FindField(data, head+rest[k:])
}

// expandContext is what expanding a sculpt's primitives reads besides the primitive at hand: the document, each primitive's frame, the tube profiles, and each primitive's tube points' own frames, indexed like the file's primitives.
type expandContext struct {
	doc         *SculptDoc
	frameOf     func(i int, p *SculptPrimitive) (*RepeatXform, error)
	profiles    map[string]*SculptTubeProfile
	pointFrames [][]tubePointFrame
}

// newExpandContext compiles the profiles of doc's tubes and the frames their points name.
func newExpandContext(doc *SculptDoc, frameOf func(i int, p *SculptPrimitive) (*RepeatXform, error), frameByName func(field, name string) (*RepeatXform, error)) (*expandContext, error) {
	profiles, err := CompileSculptProfiles(doc)
	if err != nil {
		return nil, err
	}
	x := &expandContext{doc: doc, frameOf: frameOf, profiles: profiles, pointFrames: make([][]tubePointFrame, len(doc.Primitives))}
	for i := range doc.Primitives {
		if x.pointFrames[i], err = resolvePointFrames(i, &doc.Primitives[i], frameByName); err != nil {
			return nil, err
		}
	}
	return x, nil
}

// tubePointFrame is the frame one tube point is written in: own is whether the point names a frame of its own, and xf that frame's transform, nil for an identity frame; a point that names none follows its tube.
type tubePointFrame struct {
	own bool
	xf  *RepeatXform
}

// resolvePointFrames resolves the frames primitive i's tube points name with frameByName, nil when none names one. A tube whose points name frames has no rot or repeat, which would turn points of different frames about one centroid.
func resolvePointFrames(i int, p *SculptPrimitive, frameByName func(field, name string) (*RepeatXform, error)) ([]tubePointFrame, error) {
	var out []tubePointFrame
	for j, q := range p.Points {
		name := strings.TrimSpace(q.Frame)
		if name == "" {
			continue
		}
		field := loaderr.Path("primitives", i, "points", j, "frame")
		switch {
		case p.Rot != [3]float64{}:
			return nil, SculptFieldErrFix(field, "drop the tube's rot and turn the frames instead", "the point is placed by frame %q, so its tube cannot turn all its points by rot", name)
		case p.Repeat != nil:
			return nil, SculptFieldErrFix(field, "drop the repeat, or write each copy as a tube of its own", "the point is placed by frame %q, so its tube cannot repeat", name)
		}
		xf, err := frameByName(field, name)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = make([]tubePointFrame, len(p.Points))
		}
		out[j] = tubePointFrame{own: true, xf: xf}
	}
	return out, nil
}

// placeOwnFramePoints moves the points of pts that name a frame of their own to where that frame puts them, from their written positions.
func (p *SculptPrimitive) placeOwnFramePoints(pts [][3]float64) {
	for j, pf := range p.pointFrames {
		if !pf.own {
			continue
		}
		pts[j] = p.Points[j].Pos
		if pf.xf != nil {
			pts[j] = pf.xf.Point(pts[j])
		}
	}
}
