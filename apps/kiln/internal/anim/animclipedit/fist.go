package animclipedit

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// fistBend is how far in radians the three joints of a finger bend in a fist, from a straight finger in line with the hand, so that its tip comes round to the palm.
var fistBend = [3]float64{1.5, 2.02, 1.45}

// Closing is how far toward a fist a hand of curl c above 0 has come: less at first, so a hand at rest stays loose, and all the way at 1.
func Closing(c float64) float64 { return c * (.6 + .4*c) }

type v3 = [3]float64

func vec(v math3d.Vec3) v3 { return v3{float64(v.X), float64(v.Y), float64(v.Z)} }

func to32(v v3) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func plus(a, b v3, s float64) v3 {
	for k := range a {
		a[k] += float64(s * b[k])
	}
	return a
}

func dot(a, b v3) float64 { return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2]) }

func cross(a, b v3) v3 {
	return v3{float64(a[1]*b[2]) - float64(a[2]*b[1]), float64(a[2]*b[0]) - float64(a[0]*b[2]), float64(a[0]*b[1]) - float64(a[1]*b[0])}
}

func length(a v3) float64 { return math.Sqrt(dot(a, a)) }

func unit(a v3) v3 { return plus(v3{}, a, 1/max(length(a), 1e-12)) }

// turn is a rotation, its rows.
type turn [3]v3

func about(axis v3, angle float64) turn {
	s, c := math.Sincos(angle)
	t := 1 - c
	x, y, z := axis[0], axis[1], axis[2]
	return turn{
		{float64(t*x*x) + c, float64(t*x*y) - float64(s*z), float64(t*x*z) + float64(s*y)},
		{float64(t*x*y) + float64(s*z), float64(t*y*y) + c, float64(t*y*z) - float64(s*x)},
		{float64(t*x*z) - float64(s*y), float64(t*y*z) + float64(s*x), float64(t*z*z) + c},
	}
}

func (t turn) of(v v3) v3 { return v3{dot(t[0], v), dot(t[1], v), dot(t[2], v)} }

func (t turn) back() turn {
	return turn{{t[0][0], t[1][0], t[2][0]}, {t[0][1], t[1][1], t[2][1]}, {t[0][2], t[1][2], t[2][2]}}
}

// then is the turn b followed by t.
func (t turn) then(b turn) turn {
	c := b.back()
	return turn{{dot(t[0], c[0]), dot(t[0], c[1]), dot(t[0], c[2])}, {dot(t[1], c[0]), dot(t[1], c[1]), dot(t[1], c[2])}, {dot(t[2], c[0]), dot(t[2], c[1]), dot(t[2], c[2])}}
}

// axis is the unit axis and the angle of t, from 0 to π.
func (t turn) axis() (v3, float64) {
	v := v3{t[2][1] - t[1][2], t[0][2] - t[2][0], t[1][0] - t[0][1]}
	n := length(v)
	angle := math.Atan2(n, t[0][0]+t[1][1]+t[2][2]-1)
	if n < 1e-9 {
		return v3{1, 0, 0}, 0
	}
	return plus(v3{}, v, 1/n), angle
}

// stand is the turn whose columns are dir, up made square to it, and their cross.
func stand(dir, up v3) turn {
	d := unit(dir)
	u := unit(plus(up, d, -dot(up, d)))
	return turn{d, u, cross(d, u)}.back()
}

// bar is a bone of a closed finger with the radius of its flesh.
type bar struct {
	a, b v3
	r    float64
}

func (c *bar) dist(p v3) float64 {
	ab, ap := plus(c.b, c.a, -1), plus(p, c.a, -1)
	t := 0.0
	if l := dot(ab, ab); l > 1e-18 {
		t = min(1, max(0, dot(ap, ab)/l))
	}
	return length(plus(ap, ab, -t))
}

// digit is a finger at rest: its joints and its tip, and how thick the flesh about each bone is.
type digit struct {
	at [4]v3
	r  [3]float64
	// skin are the points of the last bone's.
	skin []v3
}

func (d *Detail) digit(fr *animcore.FingerRig, skin map[int][][3]float64) digit {
	var g digit
	for k := range 3 {
		g.at[k] = vec(d.rp.RestG[fr.Joints[k]].Pos)
	}
	last := plus(g.at[2], g.at[1], -1)
	g.at[3] = plus(g.at[2], last, .75)
	g.skin = skin[fr.Joints[2]]
	if len(g.skin) > 0 {
		dir := unit(last)
		reach, tip, n := 0.0, v3{}, 0.0
		for _, p := range g.skin {
			reach = max(reach, dot(plus(p, g.at[2], -1), dir))
		}
		for _, p := range g.skin {
			if q := plus(p, g.at[2], -1); dot(q, dir) > .7*reach {
				tip, n = plus(tip, q, 1), n+1
			}
		}
		if n > 0 && reach > .2*length(last) {
			g.at[3] = plus(g.at[2], unit(plus(v3{}, tip, 1/n)), reach)
		}
	}
	for k := range 3 {
		b := bar{a: g.at[k], b: g.at[k+1]}
		g.r[k] = .2 * length(plus(b.b, b.a, -1))
		var off []float64
		for _, p := range skin[fr.Joints[k]] {
			off = append(off, b.dist(p))
		}
		if len(off) > 0 {
			slices.Sort(off)
			g.r[k] = off[len(off)/2]
		}
	}
	return g
}

// posed are the bones of g with its joints turned by q, each relative to the one before it, and the turn of the last.
func (g *digit) posed(q [3]turn) ([3]bar, turn) {
	var out [3]bar
	at, t := g.at[0], turn{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for k := range 3 {
		t = t.then(q[k])
		to := plus(at, t.of(plus(g.at[k+1], g.at[k], -1)), 1)
		out[k] = bar{a: at, b: to, r: g.r[k]}
		at = to
	}
	return out, t
}

// shut works out how the fingers of h close into a fist. Each bends about one axis, turned in line with the hand so that they lie side by side, as far as its tip presses into the palm, and the thumb swings round in front of the first two until it lies on them.
func (d *Detail) shut(h *animcore.HandRig, skin map[int][][3]float64) {
	along, across, palm := vec(h.Along), vec(h.Across), vec(h.Palm)
	curl := unit(cross(along, palm))
	pitch := func(v v3) float64 { return math.Atan2(dot(v, palm), math.Hypot(dot(v, along), dot(v, across))) }
	set := func(fr *animcore.FingerRig, q [3]turn) {
		fr.ShutAx, fr.Shut = make([]math3d.Vec3, 3), make([]float64, 3)
		for k := range q {
			ax, angle := q[k].axis()
			fr.ShutAx[k], fr.Shut[k] = to32(ax), angle
		}
	}
	// flesh is how far the palm stands off the knuckles' plane about p.
	wrist := vec(d.rp.RestG[h.Hand].Pos)
	flesh := func(p v3, near float64) (float64, bool) {
		var up []float64
		for _, q := range skin[h.Hand] {
			off := plus(q, p, -1)
			if float64(dot(off, along)*dot(off, along))+float64(dot(off, across)*dot(off, across)) < near*near && dot(plus(q, wrist, -1), palm) > 0 {
				up = append(up, dot(q, palm))
			}
		}
		if len(up) == 0 {
			return 0, false
		}
		slices.Sort(up)
		return up[len(up)*3/5], true
	}
	// first are the bones of the two fingers the thumb lies on.
	var first [][3]bar
	var row []closing
	for i := range h.Fingers {
		fr := &h.Fingers[i]
		if fr.Name == "Thumb" {
			continue
		}
		g := d.digit(fr, skin)
		bone := plus(g.at[1], g.at[0], -1)
		// Across the palm the finger leans by this.
		lean := math.Atan2(dot(bone, across), dot(bone, along))
		ease := about(palm, lean*sign(dot(cross(across, along), palm)))
		axis := ease.back().of(curl)
		var bend [3]float64
		was := 0.0
		for k := range bend {
			now := pitch(plus(g.at[k+1], g.at[k], -1))
			bend[k] = max(0, fistBend[k]-(now-was))
			was = now
		}
		at := func(t float64) [3]turn {
			return [3]turn{ease.then(about(axis, t*bend[0])), about(axis, t*bend[1]), about(axis, t*bend[2])}
		}
		// A finger bends on up to about a person's reach, until its tip is sunk in the flesh of the palm, its nail out of sight.
		t := .97
		for ; t > .5; t -= .02 {
			pose, last := g.posed(at(t))
			tip := pose[2].b
			low := dot(tip, palm) - pose[2].r
			for _, p := range g.skin {
				low = min(low, dot(plus(pose[2].a, last.of(plus(p, g.at[2], -1)), 1), palm))
			}
			if up, ok := flesh(tip, .5*length(bone)); !ok || low > up-2.2*pose[2].r {
				break
			}
		}
		row = append(row, closing{fr: fr, g: g, q: at(t)})
	}
	together(row, along, across)
	for _, c := range row {
		set(c.fr, c.q)
		if c.fr.Name == "Index" || c.fr.Name == "Middle" {
			pose, _ := c.g.posed(c.q)
			first = append(first, pose)
		}
	}
	for i := range h.Fingers {
		fr := &h.Fingers[i]
		if fr.Name != "Thumb" {
			continue
		}
		best := [3]turn{}
		for k := range best {
			best[k] = turn{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		}
		if len(first) == 2 {
			best = d.NewThumb(h, fr, skin).over(first[0], first[1])
		}
		set(fr, best)
	}
}

// closing is a finger on its way into a fist, its joints turned by q.
type closing struct {
	fr *animcore.FingerRig
	g  digit
	q  [3]turn
}

// together draws the fingers of a fist to the middle one until their flesh meets: their knuckles stand farther apart than they are thick. Each first bone leans along the line across the hand, and the two after it stay as they pointed.
func together(fist []closing, along, across v3) {
	row := make([]*closing, len(fist))
	for i := range fist {
		row[i] = &fist[i]
	}
	slices.SortStableFunc(row, func(a, b *closing) int { return cmp.Compare(dot(a.g.at[0], across), dot(b.g.at[0], across)) })
	mid := slices.IndexFunc(row, func(c *closing) bool { return c.fr.Name == "Middle" })
	if mid < 0 {
		return
	}
	const most = .3
	where := func(c *closing) float64 {
		pose, _ := c.g.posed(c.q)
		return .5 * (dot(pose[1].a, across) + dot(pose[1].b, across))
	}
	for _, step := range [2]int{-1, 1} {
		for i := mid + step; i >= 0 && i < len(row); i += step {
			c, last := row[i], row[i-step]
			// gap is how far apart the two are, and the turn brings the far end of the first bone in by it.
			gap := float64(step)*(where(c)-where(last)) - c.g.r[1] - last.g.r[1]
			pose, _ := c.g.posed(c.q)
			bone := plus(pose[0].b, pose[0].a, -1)
			arm := length(plus(bone, along, -dot(bone, along)))
			if gap <= 0 || arm < 1e-9 {
				continue
			}
			lean := about(along, math.Asin(min(gap/arm, math.Sin(most))))
			if float64(step)*dot(plus(lean.of(bone), bone, -1), across) > 0 {
				lean = lean.back()
			}
			was := c.q[0]
			c.q[0] = lean.then(was)
			c.q[1] = c.q[0].back().then(was).then(c.q[1])
		}
	}
}

// Thumb is a thumb at rest, which To lays where it should go.
type Thumb struct {
	g                   digit
	along, across, palm v3
	rest                [3]turn
}

// NewThumb is the thumb fr of h, whose skin are the points of SkinPoints.
func (d *Detail) NewThumb(h *animcore.HandRig, fr *animcore.FingerRig, skin map[int][][3]float64) *Thumb {
	t := &Thumb{g: d.digit(fr, skin), along: vec(h.Along), across: vec(h.Across), palm: vec(h.Palm)}
	// Its nail looks to the side and the back at rest.
	for k := range t.rest {
		t.rest[k] = stand(plus(t.g.at[k+1], t.g.at[k], -1), t.in(0, .78, -.62))
	}
	return t
}

// Radius is how thick the flesh of its last bone is.
func (t *Thumb) Radius() float64 { return t.g.r[2] }

func (t *Thumb) in(a, c, p float64) v3 {
	return plus(plus(plus(v3{}, t.along, a), t.across, c), t.palm, p)
}

// To are the turns of its joints, each relative to the one before it, that bring its last joint to joint, or as near as it reaches, and point its last bone to tip, bent to the thumb's side and its nail away from the palm.
func (t *Thumb) To(joint, tip [3]float64) [3][3][3]float64 {
	var out [3][3][3]float64
	for k, q := range t.to(joint, tip) {
		for i := range q {
			out[k][i] = q[i]
		}
	}
	return out
}

func (t *Thumb) to(joint, tip v3) [3]turn {
	g := &t.g
	a, b := length(plus(g.at[1], g.at[0], -1)), length(plus(g.at[2], g.at[1], -1))
	to := plus(joint, g.at[0], -1)
	dir, far := unit(to), min(max(length(to), 1.001*math.Abs(a-b)), .999*(a+b))
	cos := (a*a + far*far - b*b) / (2 * a * far)
	side := t.in(.7, .8, .1)
	side = unit(plus(side, dir, -dot(side, dir)))
	knee := plus(plus(g.at[0], dir, a*cos), side, a*math.Sqrt(max(0, 1-cos*cos)))
	joint = plus(g.at[0], dir, far)
	want := [3]turn{stand(plus(knee, g.at[0], -1), t.in(0, 1, 0)), stand(plus(joint, knee, -1), t.in(0, .6, .8)), stand(plus(tip, joint, -1), t.in(.2, 0, 1))}
	// A bone turned no more than it takes to point its way would end with its nail beside where it should look. What is missing is a roll that the three joints share, as one alone would wring the flesh about it.
	roll := 0.0
	var q [3]turn
	for pass := range 2 {
		was := turn{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		for k, share := range [3]float64{.4, .35, .25} {
			dir := want[k].back()[0]
			now := about(dir, share*roll).then(swing(was.of(t.rest[k].back()[0]), dir)).then(was)
			q[k] = was.back().then(now)
			was = now
		}
		if pass == 0 {
			dir, nail, to := want[2].back()[0], was.of(t.rest[2].back()[1]), want[2].back()[1]
			roll = math.Atan2(dot(cross(nail, to), dir), dot(nail, to))
		}
	}
	return q
}

// swing is the least turn that brings the unit vector from to the unit vector to.
func swing(from, to v3) turn {
	axis := cross(from, to)
	n := length(axis)
	if n < 1e-9 {
		return turn{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	}
	return about(plus(v3{}, axis, 1/n), math.Atan2(n, dot(from, to)))
}

// over are the turns that lay it across the fists of the first two fingers: its last joint comes before the index finger's, and its tip before the middle finger's, as near as they let it.
func (t *Thumb) over(index, middle [3]bar) [3]turn {
	r := t.g.r[2]
	var best [3]turn
	most := math.Inf(-1)
	for s := .4; s < 2; s += .05 {
		joint := plus(index[1].b, t.in(-.6*r, -.2*r, .7*s*(index[1].r+r)), 1)
		tip := plus(middle[1].b, t.palm, .72*s*(middle[1].r+r))
		tip = plus(tip, t.along, .4*dot(index[1].b, t.along)+.6*dot(index[0].b, t.along)-1.1*r-dot(tip, t.along))
		q := t.to(joint, tip)
		pose, _ := t.g.posed(q)
		free := math.Inf(1)
		for k := 1; k < 3; k++ {
			for n := range 9 {
				p := plus(pose[k].a, plus(pose[k].b, pose[k].a, -1), float64(n)/8)
				for _, f := range [2][3]bar{index, middle} {
					for b := range f {
						free = min(free, f[b].dist(p)-f[b].r-pose[k].r)
					}
				}
			}
		}
		if free > most {
			best, most = q, free
		}
		if free > -.7*r {
			break
		}
	}
	return best
}

func sign(x float64) float64 {
	if x < 0 {
		return -1
	}
	return 1
}

// SkinPoints returns the rest model-space position of every skinned vertex whose heaviest weight, at least half, is on one joint, by that joint's node. A joint with many is thinned to at most maxPoints, evenly through its vertices.
func SkinPoints(doc *gltf.Document) map[int][][3]float64 {
	const maxPoints = 400
	out := map[int][][3]float64{}
	for ni := range doc.Nodes {
		n := &doc.Nodes[ni]
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) || n.Skin < 0 || n.Skin >= len(doc.Skins) {
			continue
		}
		sk := &doc.Skins[n.Skin]
		mats := make([]math3d.Mat4, len(sk.Joints))
		for i, j := range sk.Joints {
			ibm := math3d.Mat4Identity()
			if i < len(sk.InverseBindMatrices) {
				ibm = sk.InverseBindMatrices[i]
			}
			mats[i] = doc.Nodes[j].WorldMatrix.Mul(ibm)
		}
		for _, pr := range doc.Meshes[n.Mesh].Primitives {
			if len(pr.Joints0) != len(pr.Positions) || len(pr.Weights0) != len(pr.Positions) {
				continue
			}
			for v, p := range pr.Positions {
				js, ws := pr.Joints0[v], pr.Weights0[v]
				w := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
				best, sum := 0, float32(0)
				for k := range 4 {
					sum += w[k]
					if w[k] > w[best] {
						best = k
					}
				}
				if sum <= 0 || w[best] < 0.5*sum || int(js[best]) >= len(mats) {
					continue
				}
				var at v3
				for k := range 4 {
					if w[k] > 0 && int(js[k]) < len(mats) {
						q, s := vec(mats[js[k]].TransformPoint(p)), float64(w[k]/sum)
						for c := range at {
							at[c] += q[c] * s
						}
					}
				}
				j := sk.Joints[js[best]]
				out[j] = append(out[j], at)
			}
		}
	}
	for j, ps := range out {
		if len(ps) > maxPoints {
			thin := make([][3]float64, maxPoints)
			for i := range thin {
				thin[i] = ps[i*len(ps)/maxPoints]
			}
			out[j] = thin
		}
	}
	return out
}
