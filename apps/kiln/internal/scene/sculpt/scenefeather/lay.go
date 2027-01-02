// Package scenefeather turns a sculpt's feathers, written as one primitive each with shape: wing, fan, plume or plumage, into the feathers sceneplume lays: it gives them the group and the material they need, finds where they go on their body, and makes their mesh.
package scenefeather

import (
	"errors"
	"hash/fnv"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

type vec = [3]float64

// Body is what feathers lie on: its solid, the box it fills, the line through it from the head to the tail, nil when nothing says how it runs, and where no feather may grow.
type Body struct {
	Dist func(p vec) float64
	// Skin is the surface the feathers lie on, that of the body with what is blended into it.
	Skin          func(p vec) float64
	Lo, Hi        vec
	Line          []vec
	Blocked, Bare func(p vec) bool
	Hidden        func(p, n vec) bool
	// Over is how high a folded wing stands over a place, and how much the plumage there goes over it.
	Over func(p, n vec) (high, share float64)
	// Coated is whether another plumage lies on it already.
	Coated bool
}

// Is reports whether p is made of feathers.
func Is(p *scenesculpt.SculptPrimitive) bool {
	return slices.Contains(sceneplume.Shapes, lower(p.Shape))
}

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Lay makes the feathers of p on its bodies, of which only a plumage takes more than one and the others none when they hang in the air. xf is the frame or the copy p is written in and color what its feathers are without colours of their own.
func Lay(p *scenesculpt.SculptPrimitive, xf *scenesculpt.RepeatXform, bodies []Body, color math3d.Vec4, field func(parts ...any) string) (*sceneplume.Plumage, error) {
	if err := refuse(p, field); err != nil {
		return nil, err
	}
	s := sceneplume.Spec{}
	if p.Feathers != nil {
		s = *p.Feathers
	}
	l := placer{p: p, xf: xf, field: field, s: &s}
	var out *sceneplume.Plumage
	var err error
	switch lower(p.Shape) {
	case "wing":
		out, err = l.wing(bodies)
	case "fan":
		out, err = l.fan(bodies)
	case "plume":
		out, err = l.plume(bodies)
	default:
		out, err = l.coat(bodies)
	}
	if pe, ok := errors.AsType[*sceneplume.Error](err); ok {
		key := field("feathers", pe.Key)
		if pe.Own {
			key = field(pe.Key)
		}
		return nil, scenesculpt.SculptFieldErrFix(key, pe.Fix, "%s", pe.Msg)
	}
	if err != nil {
		return nil, err
	}
	art, err := artOf(&s, color, field)
	if err != nil {
		return nil, err
	}
	out.Paint(art)
	return out, nil
}

// refuse turns away the keys feathers have no use for.
func refuse(p *scenesculpt.SculptPrimitive, field func(parts ...any) string) error {
	sh := lower(p.Shape)
	takes := map[string][]string{"wing": {"pos", "length", "dir", "rot", "points"}, "fan": {"pos", "length", "dir", "rot"}, "plume": {"points", "up"}, "plumage": {"points", "dir"}}[sh]
	for _, k := range []struct {
		key string
		set bool
	}{
		{"pos", p.Sets("pos", p.Pos != vec{})}, {"length", p.Sets("length", p.Length != 0)}, {"dir", p.Dir != nil}, {"rot", p.Sets("rot", p.Rot != vec{})}, {"points", p.Sets("points", len(p.Points) > 0)}, {"up", p.Up != nil},
		{"radius", p.Radius != 0}, {"radii", p.Radii != vec{}}, {"size", p.Size != vec{}}, {"a", p.A != vec{}}, {"b", p.B != vec{}}, {"tubeRadius", p.TubeRadius != 0}, {"snap", p.Snap != nil}, {"detail", len(p.Detail) > 0}, {"gradient", p.Gradient != nil},
	} {
		if k.set && !slices.Contains(takes, k.key) {
			return scenesculpt.SculptFieldErrFix(field(k.key), "drop "+k.key+"; a "+sh+" takes "+strings.Join(append(slices.Clone(takes), "on", "feathers"), ", "), "a %s takes no %s", sh, k.key)
		}
	}
	if op := lower(p.Op); op != "" && op != "union" {
		return scenesculpt.SculptFieldErrFix(field("op"), "drop op", "feathers are a surface of their own, not a %s", op)
	}
	for j := range p.Points {
		if q := &p.Points[j]; q.Radius != 0 || q.Width != 0 || q.Twist != 0 || q.Color != "" || q.Bone != "" || q.Snap != nil {
			return scenesculpt.SculptFieldErrFix(field("points", j), "write only pos, as in [0, 0.3, 0.1]", "a %s reads only where its points are", sh)
		}
	}
	return nil
}

func artOf(s *sceneplume.Spec, color math3d.Vec4, field func(parts ...any) string) (sceneplume.Art, error) {
	a := sceneplume.Art{Bars: s.Bars}
	rgb := func(c math3d.Vec4) sceneplume.RGB {
		return sceneplume.RGB{float64(c.X), float64(c.Y), float64(c.Z)}
	}
	for i, hex := range s.Colors {
		c, err := scenesculpt.ParseSculptColor(field("feathers", "colors", i), hex)
		if err != nil {
			return a, err
		}
		a.Run = append(a.Run, rgb(c))
	}
	if len(a.Run) == 0 {
		a.Run = []sceneplume.RGB{rgb(color)}
	}
	for _, k := range []struct {
		key, hex string
		to       **sceneplume.RGB
	}{{"tip", s.Tip, &a.Tip}, {"edge", s.Edge, &a.Edge}, {"shaft", s.Shaft, &a.Shaft}, {"bar", s.Bar, &a.Bar}} {
		if strings.TrimSpace(k.hex) == "" {
			continue
		}
		c, err := scenesculpt.ParseSculptColor(field("feathers", k.key), k.hex)
		if err != nil {
			return a, err
		}
		v := rgb(c)
		*k.to = &v
	}
	switch {
	case a.Bar != nil && a.Bars == 0:
		a.Bars = 5
	case a.Bar == nil && a.Bars > 0:
		return a, scenesculpt.SculptFieldErrFix(field("feathers", "bars"), "set bar to their colour, such as bar: '#3a332c'", "the bars have no colour")
	}
	return a, nil
}

// placer finds the place of the feathers of p.
type placer struct {
	p     *scenesculpt.SculptPrimitive
	xf    *scenesculpt.RepeatXform
	field func(parts ...any) string
	s     *sceneplume.Spec
}

func (l *placer) point(q vec) vec {
	if l.xf != nil {
		return l.xf.Point(q)
	}
	return q
}

func (l *placer) turn(v vec) vec {
	if l.xf != nil {
		return l.xf.Dir(v)
	}
	return v
}

// length is the length the primitive gives, or an error where it gives none.
func (l *placer) length(what string) (float64, error) {
	if err := scenesculpt.CheckFinite(l.field("length"), l.p.Length); err != nil {
		return 0, err
	}
	if !(l.p.Length > 0) {
		return 0, scenesculpt.SculptFieldErrFix(l.field("length"), "set length, "+what+" in metres", "a %s needs a length", lower(l.p.Shape))
	}
	if l.xf != nil {
		return l.xf.InternalLength(l.p.Length), nil
	}
	return l.p.Length, nil
}

// dir is the way the primitive's dir points, nil when it has none.
func (l *placer) dir() (*vec, error) {
	if l.p.Dir == nil {
		return nil, nil
	}
	if err := scenesculpt.CheckFinite(l.field("dir"), l.p.Dir[:]...); err != nil {
		return nil, err
	}
	d := *l.p.Dir
	if scenesculpt.Norm3(d) < 1e-9 {
		return nil, scenesculpt.SculptFieldErrFix(l.field("dir"), "give the way towards the tail, such as [0, -0.3, -1]", "has no direction")
	}
	d = scenesculpt.Unit3(l.turn(d))
	return &d, nil
}

func (l *placer) points() []vec {
	return l.p.PointsAt(l.xf)
}

// seed differs from one primitive to the next, and stays when others come or go as long as the primitive has a name.
func (l *placer) seed() int64 {
	h := fnv.New32a()
	if l.p.Name != "" {
		h.Write([]byte(l.p.Name))
	} else {
		h.Write([]byte(l.field()))
	}
	return int64(h.Sum32())
}

func dot(a, b vec) float64 { return scenecore3.Dot3(a, b) }
func add(a, b vec) vec     { return scenecore3.Vec3Add(a, b) }
func scale(a vec, s float64) vec {
	return scenesculpt.Scale3(a, s)
}
func sub(a, b vec) vec { return scenecore3.Sub3(a, b) }

// off is a without its part along the unit vector n, at length 1, or b where nothing is left.
func off(a, n, b vec) vec {
	v := sub(a, scale(n, dot(a, n)))
	if scenesculpt.Norm3(v) < 1e-6 {
		return b
	}
	return scenesculpt.Unit3(v)
}

// rearward is the way the body runs towards its tail from the place nearest p, over about the distance ahead, or straight back without a line.
func rearward(b *Body, p vec, ahead float64) vec {
	back := vec{0, 0, -1}
	if b == nil || len(b.Line) < 2 {
		return back
	}
	line := Towards(b.Line)
	best, at := math.Inf(1), 0
	for k, q := range line {
		if d := scenesculpt.Dist3(p, q); d < best {
			best, at = d, k
		}
	}
	// The last stretch says it where the line has no more ahead.
	to := at
	for to+1 < len(line) && scenesculpt.Dist3(line[to], line[at]) < ahead {
		to++
	}
	for at > 0 && scenesculpt.Dist3(line[to], line[at]) < .5*ahead {
		at--
	}
	d := sub(line[to], line[at])
	if scenesculpt.Norm3(d) < 1e-9 {
		return back
	}
	return scenesculpt.Unit3(d)
}

// Towards is line from the head to the tail: the end further to the front, or the higher one of a line that stands, is the head.
func Towards(line []vec) []vec {
	a, b := line[0], line[len(line)-1]
	if d := sub(b, a); d[2]-.5*d[1] <= 0 {
		return line
	}
	out := slices.Clone(line)
	slices.Reverse(out)
	return out
}

func (l *placer) wing(bodies []Body) (*sceneplume.Plumage, error) {
	p := l.p
	at := sceneplume.WingPlace{Shoulder: l.point(p.Pos), Up: vec{0, 1, 0}}
	pts := l.points()
	var err error
	if len(pts) > 0 {
		if len(pts) != 4 {
			return nil, scenesculpt.SculptFieldErrFix(l.field("points"), "give four points, or pos and length and let fold place the arm", "a wing's points are its shoulder, elbow, wrist and the tip of its hand, got %d", len(pts))
		}
		at.Shoulder, at.Joints = pts[0], pts
		if p.Sets("pos", p.Pos != vec{}) {
			return nil, scenesculpt.SculptFieldErrFix(l.field("pos"), "drop pos, or points", "the first of a wing's points is its shoulder")
		}
	}
	if len(pts) > 0 && p.Length == 0 {
		// The arm of a spread wing is a little over half of it.
		for k := 1; k < 4; k++ {
			at.Length += scenesculpt.Dist3(pts[k], pts[k-1]) / .58
		}
		if at.Length < 1e-6 {
			return nil, scenesculpt.SculptFieldErr(l.field("points"), "are all in one place")
		}
	} else if at.Length, err = l.length("from the shoulder to the tip of the spread wing,"); err != nil {
		return nil, err
	}
	var body *Body
	if len(bodies) > 0 {
		body = &bodies[0]
		at.Body = body.Skin
	}
	d, err := l.dir()
	if err != nil {
		return nil, err
	}
	at.Rear = l.turn(vec{0, 0, -1})
	if d != nil {
		at.Rear = *d
	}
	at.Back = at.Rear
	if d == nil && body != nil {
		at.Back = rearward(body, at.Shoulder, .6*at.Length)
	}
	side := vec{1, 0, 0}
	if at.Shoulder[0] < -1e-6 {
		side[0] = -1
	}
	at.Up = off(l.turn(at.Up), at.Rear, vec{0, 1, 0})
	at.Out = scenesculpt.Unit3(scenecore3.Cross3(at.Rear, at.Up))
	if dot(at.Out, side) < 0 {
		at.Out = scale(at.Out, -1)
	}
	at.Face = side
	if at.Body != nil {
		// The folded wing looks the way the body's side does under it, and a little upwards, for behind the shoulders its upper edge lies on the back beside that of the other.
		sum := scale(side, .35)
		for _, t := range []float64{.06, .2, .34} {
			q := add(add(at.Shoulder, scale(at.Back, t*at.Length)), vec{0, -.05 * at.Length, 0})
			n := slope(at.Body, q, 1e-3*at.Length)
			if dot(n, side) > 0 {
				sum = add(sum, n)
			}
		}
		at.Face = off(add(scenesculpt.Unit3(sum), scale(off(vec{0, 1, 0}, at.Back, side), .3)), at.Back, side)
	}
	if p.Rot != (vec{}) {
		r := scenesculpt.SculptRotation(p.Rot)
		for _, v := range []*vec{&at.Out, &at.Rear, &at.Up, &at.Back, &at.Face} {
			*v = scenesculpt.RotateAbout(r, vec{}, *v)
		}
	}
	return sceneplume.Wing(l.s, at, l.seed())
}

// slope is the way out of the body at p, h being how far it is sampled.
func slope(d func(vec) float64, p vec, h float64) vec {
	var g vec
	for k := range g {
		a, b := p, p
		a[k] += h
		b[k] -= h
		g[k] = d(a) - d(b)
	}
	return scenesculpt.Unit3(g)
}

func (l *placer) fan(bodies []Body) (*sceneplume.Plumage, error) {
	at := sceneplume.FanPlace{Root: l.point(l.p.Pos), Up: vec{0, 1, 0}}
	var err error
	if at.Length, err = l.length("how long the tail's feathers are,"); err != nil {
		return nil, err
	}
	d, err := l.dir()
	if err != nil {
		return nil, err
	}
	switch {
	case d != nil:
		at.Along = *d
	case len(bodies) > 0 && len(bodies[0].Line) > 1:
		at.Along = rearward(&bodies[0], at.Root, .5*at.Length)
	default:
		at.Along = l.turn(vec{0, 0, -1})
	}
	at.Up = off(l.turn(at.Up), at.Along, vec{0, 0, 1})
	if l.p.Rot != (vec{}) {
		r := scenesculpt.SculptRotation(l.p.Rot)
		at.Along, at.Up = scenesculpt.RotateAbout(r, vec{}, at.Along), scenesculpt.RotateAbout(r, vec{}, at.Up)
	}
	return sceneplume.Fan(l.s, at, l.seed())
}

func (l *placer) plume(bodies []Body) (*sceneplume.Plumage, error) {
	pts := l.points()
	if len(pts) < 2 {
		return nil, scenesculpt.SculptFieldErrFix(l.field("points"), "give points from its root to its tip, such as points: [[0, .9, .1], [0, .95, 0], [0, .9, -.1]]", "a plume needs two points or more")
	}
	up := vec{0, 1, 0}
	switch {
	case l.p.Up != nil:
		up = l.turn(*l.p.Up)
	case len(bodies) > 0:
		up = slope(bodies[0].Dist, pts[0], 1e-3*scenesculpt.Dist3(pts[0], pts[1]))
	}
	return sceneplume.Plume(l.s, pts, up, l.seed())
}

func (l *placer) coat(bodies []Body) (*sceneplume.Plumage, error) {
	pts := l.points()
	if len(pts) == 1 {
		return nil, scenesculpt.SculptFieldErrFix(l.field("points"), "give two points or more, or none for a body that is one tube", "a plumage's points are the line through the body from the head to the tail")
	}
	d, err := l.dir()
	if err != nil {
		return nil, err
	}
	out := make([]sceneplume.CoatBody, 0, len(bodies))
	for k := range bodies {
		b := &bodies[k]
		line, capped := b.Line, false
		switch {
		case len(pts) > 1:
			line = pts
		case len(line) > 1:
			line, capped = Towards(line), true
		default:
			along := vec{0, 0, -1}
			if d != nil {
				along = *d
			}
			capped = true
			if line = middle(b, along); line == nil {
				return nil, scenesculpt.SculptFieldErrFix(l.field("on"), "give points, the line through the body from the head to the tail", "nothing says which way the body runs")
			}
		}
		reach := scenesculpt.Dist3(b.Lo, b.Hi)
		out = append(out, sceneplume.CoatBody{Solid: b.Dist, Skin: b.Skin, Line: line, Capped: capped, Reach: reach, Blocked: b.Blocked, Bare: b.Bare, Hidden: b.Hidden, Over: b.Over, Coated: b.Coated})
	}
	return sceneplume.Coat(l.s, out, l.seed())
}

// middle is the line through the middles of the slices of the body across along.
func middle(b *Body, along vec) []vec {
	u := off(vec{1, 0, 0}, along, vec{0, 1, 0})
	v := scenecore3.Cross3(along, u)
	var lo, hi vec
	for k, axis := range []vec{along, u, v} {
		lo[k], hi[k] = math.Inf(1), math.Inf(-1)
		for c := range 8 {
			q := b.Lo
			for a := range 3 {
				if c>>a&1 == 1 {
					q[a] = b.Hi[a]
				}
			}
			d := dot(q, axis)
			lo[k], hi[k] = min(lo[k], d), max(hi[k], d)
		}
	}
	const cuts, side = 24, 24
	var line []vec
	for s := range cuts {
		t := lo[0] + (hi[0]-lo[0])*(float64(s)+.5)/cuts
		var sum vec
		n := 0.0
		for i := range side {
			for j := range side {
				x, y := lo[1]+(hi[1]-lo[1])*(float64(i)+.5)/side, lo[2]+(hi[2]-lo[2])*(float64(j)+.5)/side
				q := add(add(scale(along, t), scale(u, x)), scale(v, y))
				if b.Dist(q) < 0 {
					sum, n = add(sum, q), n+1
				}
			}
		}
		if n > 0 {
			line = append(line, scale(sum, 1/n))
		}
	}
	if len(line) < 3 {
		return nil
	}
	return line
}
