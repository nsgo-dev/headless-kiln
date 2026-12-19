package scenesculpt

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// SculptLocks turns a tube into Count locks of hair laid over a scalp, the ellipsoid of half-axes Radii about Pos: each lock starts near Crown (the top of the scalp when nil), runs over the scalp Lift metres above it towards its azimuth, spread evenly across Around (radians about +Y, 0 at +Z, π/2 at +X), and hangs from the scalp's widest point, leaning out by Flare radians, until it is as long as its draw from Length. Sway [amplitude, waves] swings it sideways in an S growing towards the tip, and Flick turns the last 40% of it outwards (inwards when negative) by up to that many metres. Seed, with the document's seed, varies each lock's azimuth, length, sway and flick, so a few rows of locks layer like drawn hair rather than a comb.
type SculptLocks struct {
	Pos    [3]float64  `yaml:"pos"`
	Radii  [3]float64  `yaml:"radii"`
	Crown  *[3]float64 `yaml:"crown"`
	Around [2]float64  `yaml:"around"`
	Count  int         `yaml:"count"`
	Length [2]float64  `yaml:"length"`
	Lift   float64     `yaml:"lift"`
	Flare  float64     `yaml:"flare"`
	Flick  float64     `yaml:"flick"`
	Sway   [2]float64  `yaml:"sway"`
	Seed   int64       `yaml:"seed"`
}

// sculptLocksDefSegments is how many control points each lock takes when its tube does not set segments: enough for an S and a flick.
const sculptLocksDefSegments = 14

// expandLocks validates primitive i's locks and returns its locks, each a tube of its own as expandStrands makes them; frame is the primitive's frame transform.
func expandLocks(x *expandContext, i int, p *SculptPrimitive, frame *RepeatXform) ([]expandedPrim, error) {
	lk := p.Locks
	path := loaderr.Path("primitives", i)
	field := func(parts ...any) string { return SubPath(path, parts...) }
	lf := func(parts ...any) string { return SubPath(field("locks"), parts...) }
	if strings.ToLower(strings.TrimSpace(p.Shape)) != "tube" {
		return nil, SculptFieldErr(field("locks"), "only a tube makes locks, not a %s", p.Shape)
	}
	for _, k := range []struct {
		key string
		set bool
	}{
		{"points", p.Sets("points", len(p.Points) > 0)}, {"from", p.From != nil}, {"to", p.To != nil}, {"dir", p.Dir != nil}, {"length", p.Sets("length", p.Length != 0)},
		{"bend", p.Sets("bend", p.Bend != [3]float64{})}, {"repeat", p.Repeat != nil}, {"snap", p.Snap != nil}, {"rot", p.Rot != [3]float64{}}, {"closed", p.Closed}, {"strands", p.Strands != nil},
	} {
		if k.set {
			return nil, SculptFieldErrFix(field(k.key), "drop "+k.key+": the scalp places the locks", "a tube that makes locks takes its centre lines from the scalp, so it has no %s", k.key)
		}
	}
	for _, v := range []struct {
		Key string    `json:"-" yaml:"-" xml:"-"`
		Vs  []float64 `json:"-" yaml:"-" xml:"-"`
	}{{"pos", lk.Pos[:]}, {"radii", lk.Radii[:]}, {"around", lk.Around[:]}, {"length", lk.Length[:]}, {"lift", []float64{lk.Lift}}, {"flare", []float64{lk.Flare}}, {"flick", []float64{lk.Flick}}, {"sway", lk.Sway[:]}} {
		if err := CheckFinite(lf(v.Key), v.Vs...); err != nil {
			return nil, err
		}
	}
	switch {
	case lk.Count < 1 || lk.Count > SculptStrandsMaxCount:
		return nil, SculptFieldErr(lf("count"), "must be between 1 and %d, got %d", SculptStrandsMaxCount, lk.Count)
	case !(lk.Radii[0] > 0 && lk.Radii[1] > 0 && lk.Radii[2] > 0):
		return nil, SculptFieldErrFix(lf("radii"), "give the scalp ellipsoid's three half-axes in metres", "must all be positive, got %v", lk.Radii)
	case !(lk.Length[0] > 0) || lk.Length[0] > lk.Length[1]:
		return nil, SculptFieldErrFix(lf("length"), "give [min, max] metres, 0 < min <= max", "got [%v, %v]", lk.Length[0], lk.Length[1])
	case lk.Lift < 0:
		return nil, SculptFieldErr(lf("lift"), "must be non-negative, got %v", lk.Lift)
	case lk.Sway[0] < 0 || lk.Sway[1] < 0:
		return nil, SculptFieldErrFix(lf("sway"), "give [amplitude in metres, waves], both non-negative", "got [%v, %v]", lk.Sway[0], lk.Sway[1])
	}
	gen, err := newTubeGen(x, p, field, "locks", sculptLocksDefSegments)
	if err != nil {
		return nil, err
	}
	crown := [3]float64{lk.Pos[0], lk.Pos[1] + lk.Radii[1], lk.Pos[2]}
	if lk.Crown != nil {
		if err := CheckFinite(lf("crown"), lk.Crown[:]...); err != nil {
			return nil, err
		}
		crown = *lk.Crown
	}
	// c is the crown's direction from the centre in the scalp's unit-sphere space, where the locks run along great circles.
	var c [3]float64
	for k := range 3 {
		c[k] = (crown[k] - lk.Pos[k]) / lk.Radii[k]
	}
	if Norm3(c) < 1e-9 {
		return nil, SculptFieldErrFix(lf("crown"), "move the crown onto the top of the scalp", "is at the scalp's centre, so it gives the locks no direction")
	}
	c = Unit3(c)
	key := [3]uint64{uint64(x.doc.Seed), uint64(lk.Seed), uint64(i)}
	out := make([]expandedPrim, 0, lk.Count)
	for j := range lk.Count {
		pts, up, err := lockPath(lk, c, key, j)
		if err != nil {
			return nil, SculptFieldErrFix(lf("crown"), "keep the crown off the scalp's equator", "lock %d %v", j, err)
		}
		curve := NewAlongCurve(pts, false)
		cp := gen.tube(p, curve, 1)
		if p.Up == nil {
			cp.Up = &up
		}
		e := expandedPrim{P: cp, Path: path + "#" + strconv.Itoa(j), Src: i, J: j, Xf: frame, frame: frame}
		e.scalePoints()
		out = append(out, e)
	}
	return out, nil
}

// lockPath is the centre line of lock j, dense points from root to tip, and the scalp's outward normal at its root, which a crescent lock cups towards.
func lockPath(lk *SculptLocks, c [3]float64, key [3]uint64, j int) ([][3]float64, [3]float64, error) {
	rnd := func(k int) float64 { return strandRand(key, j, k) }
	n := float64(lk.Count)
	phi := lk.Around[0] + (lk.Around[1]-lk.Around[0])*(float64(j)+0.5+0.7*(rnd(0)-0.5))/n
	length := lk.Length[0] + (lk.Length[1]-lk.Length[0])*rnd(1)
	flare := lk.Flare * (0.75 + 0.5*rnd(2))
	flick := lk.Flick * (0.75 + 0.5*rnd(3))
	sway := lk.Sway[0] * (0.7 + 0.6*rnd(4))
	phase := 0.0
	if rnd(5) < 0.5 {
		phase = math.Pi
	}
	outw := [3]float64{math.Sin(phi), 0, math.Cos(phi)}
	side := [3]float64{math.Cos(phi), 0, -math.Sin(phi)}
	h := scenecore3.Sub3(outw, Scale3(c, scenecore3.Dot3(outw, c)))
	if Norm3(h) < 1e-6 {
		return nil, [3]float64{}, errUnitDir
	}
	h = Unit3(h)
	// on is the scalp's point at angle th from the crown towards the lock's azimuth, lifted along its normal, and that normal.
	on := func(th float64) ([3]float64, [3]float64) {
		var q, nrm [3]float64
		for k := range 3 {
			d := math.Cos(th)*c[k] + math.Sin(th)*h[k]
			q[k] = lk.Pos[k] + lk.Radii[k]*d
			nrm[k] = d / lk.Radii[k]
		}
		nrm = Unit3(nrm)
		return scenecore1.Add3(q, Scale3(nrm, lk.Lift)), nrm
	}
	const steps = 24
	th0 := 0.04 + 0.08*rnd(6)
	root, up := on(th0)
	pts := [][3]float64{root}
	run := 0.0
	for k := 1; k <= steps && run < length; k++ {
		q, _ := on(th0 + (math.Pi/2-th0)*float64(k)/steps)
		d := Dist3(q, pts[len(pts)-1])
		if run+d > length {
			q = scenecore1.Add3(pts[len(pts)-1], Scale3(scenecore3.Sub3(q, pts[len(pts)-1]), (length-run)/d))
			d = length - run
		}
		pts = append(pts, q)
		run += d
	}
	if rest := length - run; rest > 1e-6 {
		g := Unit3(scenecore1.Add3([3]float64{0, -1, 0}, Scale3(outw, math.Tan(flare))))
		end := pts[len(pts)-1]
		for k := 1; k <= steps; k++ {
			pts = append(pts, scenecore1.Add3(end, Scale3(g, rest*float64(k)/steps)))
		}
		run = length
	}
	// The sway and flick, by the fraction of the length at each point.
	at := 0.0
	prev := pts[0]
	for k := range pts {
		at += Dist3(pts[k], prev)
		prev = pts[k]
		t := at / run
		off := Scale3(side, sway*math.Sin(2*math.Pi*lk.Sway[1]*t+phase)*t)
		if s := (t - 0.6) / 0.4; s > 0 {
			off = scenecore1.Add3(off, scenecore1.Add3(Scale3(outw, flick*s*s), [3]float64{0, 0.4 * math.Abs(flick) * s * s * s, 0}))
		}
		pts[k] = scenecore1.Add3(pts[k], off)
	}
	// Drop points closer than the tube allows, which a lock ending right after its scalp run can leave.
	kept := pts[:1]
	for _, q := range pts[1:] {
		if Dist3(q, kept[len(kept)-1]) >= 1e-4 {
			kept = append(kept, q)
		}
	}
	if len(kept) < 2 {
		return nil, [3]float64{}, errUnitDir
	}
	return kept, up, nil
}

// errUnitDir is a lock with no direction to run in: its azimuth points along the crown.
var errUnitDir = errors.New("has no direction to run in: its azimuth points along the crown")
