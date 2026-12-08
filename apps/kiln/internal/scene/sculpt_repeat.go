package scene

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// SculptRepeat is a primitive's repeat: Count copies of it, copy j at t = ease(j/(Count-1)) scaled uniformly by lerp(1, Scale, t) about Pivot, turned by t·Rot about Pivot and moved by t·Offset, with its colour faded towards Color by t when set.
type SculptRepeat struct {
	Count  int         `yaml:"count"`
	Offset [3]float64  `yaml:"offset"`
	Rot    [3]float64  `yaml:"rot"`
	Scale  *float64    `yaml:"scale"`
	Pivot  *[3]float64 `yaml:"pivot"`
	Color  string      `yaml:"color"`
	Ease   string      `yaml:"ease"`
}

// Repeat limits: the copies one repeat makes, and the primitives a sculpt may have once every repeat is expanded.
const (
	SculptRepeatMinCount        = 2
	SculptRepeatMaxCount        = 256
	SculptMaxExpandedPrimitives = 4096
)

// repeatXform is the transform of one repeated copy: a point p goes to pivot + s·R·(p - pivot) + off. geom is false for the first copy (t = 0), which keeps the authored geometry bit for bit; rotated is false when R is the identity. fade, when set, is the linear end colour the copy's colour moves towards by t.
type repeatXform struct {
	t          float64
	geom       bool
	s          float64
	rotated    bool
	r          [3][3]float64
	pivot, off [3]float64
	fade       *math3d.Vec4
}

// point maps a point of the authored primitive to the copy.
func (x *repeatXform) point(p [3]float64) [3]float64 {
	if !x.geom {
		return p
	}
	d := scale3(sub3(p, x.pivot), x.s)
	if x.rotated {
		d = rotateAbout(x.r, [3]float64{}, d)
	}
	return [3]float64{x.pivot[0] + d[0] + x.off[0], x.pivot[1] + d[1] + x.off[1], x.pivot[2] + d[2] + x.off[2]}
}

// dir turns a direction of the authored primitive into the copy's, and undir turns it back.
func (x *repeatXform) dir(v [3]float64) [3]float64 {
	if !x.geom || !x.rotated {
		return v
	}
	return rotateAbout(x.r, [3]float64{}, v)
}

func (x *repeatXform) undir(v [3]float64) [3]float64 {
	if !x.geom || !x.rotated {
		return v
	}
	return rotateAbout(transpose3(x.r), [3]float64{}, v)
}

// length scales a length of the authored primitive to the copy's.
func (x *repeatXform) length(v float64) float64 {
	if !x.geom {
		return v
	}
	return v * x.s
}

// color fades the copy's linear colour c towards the end colour.
func (x *repeatXform) color(c math3d.Vec4) math3d.Vec4 {
	if x.fade == nil {
		return c
	}
	l := func(a, b float32) float32 { return float32((1-x.t)*float64(a) + x.t*float64(b)) }
	return math3d.Vec4{X: l(c.X, x.fade.X), Y: l(c.Y, x.fade.Y), Z: l(c.Z, x.fade.Z), W: c.W}
}

// apply moves, turns and scales a compiled ellipsoid, box, torus, sphere or capsule to the copy, after its own rot. A tube's copy is made in compileTube, where its points are.
func (x *repeatXform) apply(cp *compiledPrim) {
	if !x.geom {
		return
	}
	switch cp.shape {
	case "capsule":
		cp.a, cp.b = x.point(cp.a), x.point(cp.b)
		cp.r1, cp.r2 = x.length(cp.r1), x.length(cp.r2)
		return
	case "sphere":
		cp.r1 = x.length(cp.r1)
	case "ellipsoid":
		cp.radii = scale3(cp.radii, x.s)
	case "box":
		cp.halfSize = scale3(cp.halfSize, x.s)
		cp.round = x.length(cp.round)
	case "torus":
		cp.r1, cp.r2 = x.length(cp.r1), x.length(cp.r2)
	}
	cp.pos = x.point(cp.pos)
	if x.rotated && cp.shape != "sphere" {
		// The copy's frame is the repeat's rotation after the primitive's own.
		if cp.rotated {
			cp.rot = mulMat3(x.r, cp.rot)
		} else {
			cp.rotated, cp.rot = true, x.r
		}
	}
}

// mulMat3 is the matrix product a·b.
func mulMat3(a, b [3][3]float64) [3][3]float64 {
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
	p    SculptPrimitive
	path string
	src  int
	// j is the copy's index, 0 for a primitive without repeat; it offsets the copy's detail seeds so the copies differ.
	j     int
	xf    *repeatXform
	frame *repeatXform
}

// frameDir turns a snap's dir, written in the primitive's frame, into sculpt space; its gap and reach stay sculpt metres.
func (e *expandedPrim) frameDir(s *resolvedSnap) {
	if e.frame != nil && s != nil && s.hasDir {
		s.dir = e.frame.dir(s.dir)
	}
}

// scalePoints gives the primitive's tube points their own copy with radii and widths scaled by xf, and a generated tube's radius and width curves with them.
func (e *expandedPrim) scalePoints() {
	if len(e.p.Points) == 0 || e.xf == nil || !e.xf.geom {
		return
	}
	pts := make([]SculptTubePoint, len(e.p.Points))
	for k, q := range e.p.Points {
		q.Radius, q.Width = e.xf.length(q.Radius), e.xf.length(q.Width)
		pts[k] = q
	}
	e.p.Points = pts
	if e.p.curves != nil {
		e.p.curves = e.p.curves.scaled(e.xf.length(1))
	}
}

// sub is the field path of key (and any further parts) under the expanded primitive.
func (e *expandedPrim) sub(parts ...any) string { return subPath(e.path, parts...) }

// subPath appends the loaderr path of parts to base.
func subPath(base string, parts ...any) string {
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

// expandSculptPrimitives validates every repeat and every tube written with from, and expands doc.Primitives into the list CompileSculpt folds: each repeated primitive becomes its copies, in index order at its own position, so groups, order rules and snaps see them as if written out by hand. frameOf gives primitive i's frame transform, which applies after the repeat: a repeat steps in frame coordinates. A tube's point radii and widths are scaled here; every other length and position is mapped as the primitive compiles, after its own rot.
func expandSculptPrimitives(doc *SculptDoc, frameOf func(i int, p *SculptPrimitive) (*repeatXform, error)) ([]expandedPrim, error) {
	total := 0
	lastRepeat := -1
	for i := range doc.Primitives {
		if r := doc.Primitives[i].Repeat; r != nil {
			lastRepeat = i
			if r.Count >= SculptRepeatMinCount && r.Count <= SculptRepeatMaxCount {
				total += r.Count
				continue
			}
		}
		total++
	}
	profiles, err := compileSculptProfiles(doc)
	if err != nil {
		return nil, err
	}
	out := make([]expandedPrim, 0, min(total, SculptMaxExpandedPrimitives))
	for i := range doc.Primitives {
		p := doc.Primitives[i]
		path := loaderr.Path("primitives", i)
		// A tube written with from becomes the tube of the points it generates before anything reads its points: its repeat pivots about their centroid and scales their radii.
		if err := resolveTubeParams(path, &p, profiles); err != nil {
			return nil, err
		}
		frame, err := frameOf(i, &p)
		if err != nil {
			return nil, err
		}
		r := p.Repeat
		if r == nil {
			e := expandedPrim{p: p, path: path, src: i, xf: frame, frame: frame}
			e.scalePoints()
			out = append(out, e)
			continue
		}
		field := func(key string) string { return loaderr.Path("primitives", i, "repeat", key) }
		if r.Count < SculptRepeatMinCount || r.Count > SculptRepeatMaxCount {
			return nil, sculptFieldErrFix(field("count"), fmt.Sprintf("set count between %d and %d, or drop repeat for a single primitive", SculptRepeatMinCount, SculptRepeatMaxCount), "a repeat makes %d to %d copies, got %d", SculptRepeatMinCount, SculptRepeatMaxCount, r.Count)
		}
		if len(out)+r.Count > SculptMaxExpandedPrimitives || (i == lastRepeat && total > SculptMaxExpandedPrimitives) {
			return nil, sculptFieldErrFix(field("count"), "use fewer copies, or fewer primitives", "the sculpt expands to %d primitives with its repeats, more than the %d kiln compiles", total, SculptMaxExpandedPrimitives)
		}
		for _, fv := range []struct {
			key string
			vs  []float64
		}{{"offset", r.Offset[:]}, {"rot", r.Rot[:]}} {
			if err := checkFinite(field(fv.key), fv.vs...); err != nil {
				return nil, err
			}
		}
		scale := 1.0
		if r.Scale != nil {
			if err := checkFinite(field("scale"), *r.Scale); err != nil {
				return nil, err
			}
			if *r.Scale <= 0 {
				return nil, sculptFieldErr(field("scale"), "must be positive, got %v", *r.Scale)
			}
			scale = *r.Scale
		}
		pivot := repeatPivot(&p)
		if r.Pivot != nil {
			if err := checkFinite(field("pivot"), r.Pivot[:]...); err != nil {
				return nil, err
			}
			pivot = *r.Pivot
		}
		ease := strings.ToLower(strings.TrimSpace(r.Ease))
		switch ease {
		case "":
			ease = "linear"
		case "linear", "in", "out", "inout":
		default:
			return nil, sculptFieldErr(field("ease"), "unknown ease %q (want linear, in, out or inOut)", r.Ease)
		}
		var fade *math3d.Vec4
		if strings.TrimSpace(r.Color) != "" {
			c, err := parseSculptColor(field("color"), r.Color)
			if err != nil {
				return nil, err
			}
			fade = &c
		}
		for j := range r.Count {
			// Every copy is computed in float64 from its own index, never from the copy before it, so copy j is the same whatever the count of copies before it adds up to.
			t := sculptEase(ease, float64(j)/float64(r.Count-1))
			xf := &repeatXform{t: t, geom: t != 0, s: (1 - t) + t*scale, pivot: pivot, off: scale3(r.Offset, t), fade: fade}
			if rot := scale3(r.Rot, t); rot != [3]float64{} {
				xf.rotated, xf.r = true, sculptRotation(rot)
			}
			cp := p
			cp.Repeat = nil
			e := expandedPrim{p: cp, path: path + "#" + strconv.Itoa(j), src: i, j: j, xf: composeXform(frame, xf), frame: frame}
			e.scalePoints()
			out = append(out, e)
		}
	}
	return out, nil
}

// sculptNameRE is the form of a primitive's name.
var sculptNameRE = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// sculptPrimitiveNames validates the names of doc's primitives, each optional, of sculptNameRE's form and unique, and returns them indexed like doc.Primitives.
func sculptPrimitiveNames(doc *SculptDoc) ([]string, error) {
	names := make([]string, len(doc.Primitives))
	seen := map[string]int{}
	for i := range doc.Primitives {
		n := doc.Primitives[i].Name
		if n == "" && !doc.Primitives[i].keys["name"] {
			continue
		}
		field := loaderr.Path("primitives", i, "name")
		if !sculptNameRE.MatchString(n) {
			return nil, sculptFieldErrFix(field, "use letters, digits, _, . and - only", "a primitive's name is made of letters, digits, _, . and -, got %q", n)
		}
		if j, dup := seen[n]; dup {
			return nil, sculptFieldErrFix(field, "give each primitive its own name", "primitives[%d] is already named %q", j, n)
		}
		seen[n] = i
		names[i] = n
	}
	return names, nil
}

// labelSculptPath prints the name of the primitive a field path starts with after its index, so "primitives[3]#2.radius" of a primitive named wing reads "primitives[3]#2(wing#2).radius"; a path of anything else, or of a primitive without a name, is returned as it is. names is indexed like the file's primitives list.
func labelSculptPath(path string, names []string) string {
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

// label is field path p with its primitive's name, as labelSculptPath prints it.
func (f *SculptField) label(p string) string { return labelSculptPath(p, f.names) }

// sculptLabelRE matches the name labelSculptPath adds to a path.
var sculptLabelRE = regexp.MustCompile(`\([A-Za-z0-9_.#-]*\)`)

// sculptFindField places a sculpt field path in data, also one labelSculptPath has named: a repeated copy's path, "primitives[i]#j" and what follows it, is placed on the authored primitive's key, and the copy itself on its repeat.
func sculptFindField(data []byte, field string) (line, col int) {
	field = sculptLabelRE.ReplaceAllString(field, "")
	head, rest, ok := strings.Cut(field, "#")
	if !ok {
		return loaderr.FindField(data, field)
	}
	k := strings.IndexAny(rest, ".[")
	if k < 0 {
		return loaderr.FindField(data, head+".repeat")
	}
	return loaderr.FindField(data, head+rest[k:])
}
