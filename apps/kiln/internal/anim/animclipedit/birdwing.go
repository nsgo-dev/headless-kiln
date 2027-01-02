package animclipedit

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// quill is a flight feather with a joint of its own: its root and tip at rest, and whether the hand carries it.
type quill struct {
	joint     int
	root, tip math3d.Vec3
	primary   bool
}

// patch is a joint that carries the coverts of the upper side across the wing from its front to the longest of them: where it is at rest, the way those point, and the tip of them.
type patch struct {
	joint        int
	at, dir, tip math3d.Vec3
}

// quillWing is a wing kiln rig -template bird gave a joint for each flight feather. Folded is where its joints are against the chest when the wing lies closed on the body, those of the arm first.
type quillWing struct {
	quills []quill
	joints []int
	folded []math3d.Transform
}

// skinned is a vertex at rest and the joint that moves it most.
type skinned struct {
	at    math3d.Vec3
	joint int
}

func skinnedVertices(doc *gltf.Document, rp *RigPose) []skinned {
	var out []skinned
	for ni := range doc.Nodes {
		node := &doc.Nodes[ni]
		if node.Skin < 0 || node.Skin >= len(doc.Skins) || node.Mesh < 0 || node.Mesh >= len(doc.Meshes) {
			continue
		}
		skin := &doc.Skins[node.Skin]
		for _, prim := range doc.Meshes[node.Mesh].Primitives {
			if len(prim.Joints0) != len(prim.Positions) || len(prim.Weights0) != len(prim.Positions) {
				continue
			}
			for v, p := range prim.Positions {
				js, ws := prim.Joints0[v], prim.Weights0[v]
				best, most := 0, ws.X
				for k, w := range []float32{ws.Y, ws.Z, ws.W} {
					if w > most {
						best, most = k+1, w
					}
				}
				k := int(js[best])
				if k >= len(skin.Joints) {
					continue
				}
				if k < len(skin.InverseBindMatrices) {
					p = rp.RestG[skin.Joints[k]].TransformPoint(skin.InverseBindMatrices[k].TransformPoint(p))
				}
				out = append(out, skinned{p, skin.Joints[k]})
			}
		}
	}
	return out
}

// findQuills measures the wings of a bird whose flight feathers have joints, and lays out how they fold. It leaves the wings of any other bird nil.
func (c *creaturePose) findQuills(doc *gltf.Document, rig *anim3d.Rig) {
	if c.body != CreatureBird {
		return
	}
	var found [2][]quill
	var patches [2][]patch
	tips := map[int]*quill{}
	for s, side := range birdSides {
		for k := 1; ; k++ {
			j, ok := rig.BoneIndex(fmt.Sprintf("%sQuill%02d", side.p, k))
			if !ok {
				break
			}
			at := c.rp.RestG[j].Pos
			found[s] = append(found[s], quill{joint: j, root: at, tip: at})
		}
		if len(found[s]) == 0 || c.j(side.p+"WingUpper") < 0 || c.j(side.p+"WingLower") < 0 || c.j(side.p+"WingHand") < 0 || c.j("Chest") < 0 || c.j("Tail") < 0 {
			return
		}
		for k := 1; ; k++ {
			j, ok := rig.BoneIndex(fmt.Sprintf("%sCovert%02d", side.p, k))
			if !ok {
				break
			}
			at := c.rp.RestG[j].Pos
			patches[s] = append(patches[s], patch{joint: j, at: at, tip: at})
		}
		for k := range found[s] {
			tips[found[s][k].joint] = &found[s][k]
		}
	}
	trunk := map[int]bool{}
	for _, r := range []string{"Hips", "Spine", "Chest", "Neck1", "LeftUpperLeg", "RightUpperLeg"} {
		if j := c.j(r); j >= 0 {
			trunk[j] = true
		}
	}
	var body []math3d.Vec3
	skin := skinnedVertices(doc, c.rp)
	for _, v := range skin {
		if q := tips[v.joint]; q != nil {
			if v.at.Sub(q.root).LenSq() > q.tip.Sub(q.root).LenSq() {
				q.tip = v.at
			}
		} else if trunk[v.joint] {
			body = append(body, v.at)
		}
	}
	for s := range patches {
		on := map[int]*patch{}
		for k := range patches[s] {
			p, near := &patches[s][k], math.Inf(1)
			for _, q := range found[s] {
				if d := math.Abs(float64(p.at.Sub(q.root).Dot(c.left))); d < near {
					near, p.dir = d, q.tip.Sub(q.root).Norm()
				}
			}
			on[p.joint] = p
		}
		for _, v := range skin {
			if p := on[v.joint]; p != nil && v.at.Sub(p.tip).Dot(p.dir) > 0 {
				p.tip = v.at
			}
		}
	}
	for s, side := range birdSides {
		c.wings[s] = c.closeWing(side.p, side.s, found[s], patches[s], body)
	}
}

// closeWing lays out the wing of side s folded against the body whose vertices are given. The secondaries lie along the body from the shoulder back, the inner ones above and over the outer ones, and the primaries under them with their tips one behind the other over the root of the tail.
func (c *creaturePose) closeWing(p string, s float64, quills []quill, patches []patch, body []math3d.Vec3) *quillWing {
	rp := c.rp
	upper, lower, hand := c.j(p+"WingUpper"), c.j(p+"WingLower"), c.j(p+"WingHand")
	shoulder, mid := rp.RestG[upper].Pos, rp.RestG[c.root].Pos
	l := 0.0
	var mean math3d.Vec3
	for _, q := range quills {
		l = max(l, float64(q.tip.Sub(shoulder).Len()))
		mean = mean.Add(q.tip.Sub(q.root).Norm())
	}
	if l < 1e-6 {
		return nil
	}
	out := c.left.Scale(float32(s))
	for k := range quills {
		d := quills[k].tip.Sub(quills[k].root)
		quills[k].primary = d.Dot(out) > .47*d.Len() && (k == 0 || quills[k-1].primary)
	}
	// The rest wing looks up along top; folded it looks outward, along the body from the chest to the tail.
	top := mean.Cross(out)
	if top.Dot(c.up) < 0 {
		top = top.Scale(-1)
	}
	top = top.Norm()
	back := rp.RestG[c.j("Tail")].Pos.Sub(rp.RestG[c.j("Chest")].Pos)
	back = back.Sub(out.Scale(back.Dot(out))).Norm()
	down := back.Cross(out)
	if down.Dot(c.up) > 0 {
		down = down.Scale(-1)
	}
	side := closedSide(body, shoulder, mid, out, back, down, l)
	// at is the point z off the side of the body, x down and y back from the shoulder.
	at := func(x, y, z float64) math3d.Vec3 {
		q := shoulder.Add(down.Scale(float32(x))).Add(back.Scale(float32(y)))
		return q.Add(out.Scale(float32(side.height(x, y) + z - float64(q.Sub(mid).Dot(out)))))
	}
	// turned is the turn from the rest frame of a joint, along with from and looking up, to one along to and looking out of the body at (x, y).
	turned := func(from, to math3d.Vec3, x, y, lean float64) math3d.Quat {
		look := out.Sub(down.Scale(float32(side.slope(x, y, 0) + lean))).Sub(back.Scale(float32(side.slope(x, y, 1))))
		return frameTurn(from, top, to, look)
	}
	w := &quillWing{quills: quills}
	chest := rp.RestG[c.j("Chest")].Inverse()
	set := func(j int, pos math3d.Vec3, turn math3d.Quat) {
		t := rp.RestG[j]
		t.Pos, t.Rot = pos, turn.Mul(t.Rot).Norm()
		w.joints, w.folded = append(w.joints, j), append(w.folded, chest.Mul(t))
	}
	// The arm folds in a Z inside the plumage.
	pos := at(.02*l, .08*l, -.12*l)
	for _, b := range []struct {
		joint, next int
		x, y        float64
	}{{upper, lower, .25, 1}, {lower, hand, .35, -1}, {hand, -1, 1.1, 1}} {
		dir := down.Scale(float32(b.x)).Add(back.Scale(float32(b.y))).Norm()
		rest := out
		if b.next >= 0 {
			rest = rp.RestG[b.next].Pos.Sub(rp.RestG[b.joint].Pos)
		}
		turn := turned(rest, dir, .05*l, .15*l, 0)
		set(b.joint, pos, turn)
		pos = pos.Add(turn.RotateVec3(rest))
	}

	// The feathers lie either side of where the body is broadest.
	ridge := side.ridge(.1 * l)
	primaries := 0
	for _, q := range quills {
		if q.primary {
			primaries++
		}
	}
	share := func(k, n int) float64 { return (float64(k) + .5) / float64(max(n, 1)) }
	for k, q := range quills {
		long := float64(q.tip.Sub(q.root).Len())
		var root, tip [2]float64
		// dip is how far the root goes in under the coverts before it, so that they do not stand off the narrowing shoulder.
		z, lean, dip := .009*l, 0.0, 0.0
		if q.primary {
			t := 1 - share(k, primaries)
			tip = [2]float64{mixed(-.08, -.02, t) * l, max(mixed(.33, .56, t)*l, .07*l+long)}
			root = [2]float64{mixed(-.02, .08, t) * l, tip[1] - long}
			lean = .1
		} else {
			t := 1 - share(k-primaries, len(quills)-primaries)
			root = [2]float64{mixed(-.125, .08, t) * l, .04 * l}
			// The short inner ones start further back, where the coverts still hide their roots.
			tip = [2]float64{mixed(-.08, .02, t) * l, min(mixed(.43, .37, t)*l, .13*l+long)}
			root[1] = tip[1] - long
			z += .011 * l
			lean, dip = .12, .012*l
		}
		root[0], tip[0] = root[0]+ridge, tip[0]+ridge
		a, b := at(root[0], root[1], z-dip), at(tip[0], tip[1], z)
		// A stiff feather stands off a round body where it would otherwise cut into it.
		sink := 0.0
		for i := 1; i < 8; i++ {
			u := float64(i) / 8
			x, y := mixed(root[0], tip[0], u), mixed(root[1], tip[1], u)
			sink = max(sink, side.height(x, y)+z-dip*(1-u)-float64(a.Lerp(b, float32(u)).Sub(mid).Dot(out)))
		}
		lift := out.Scale(float32(.4 * sink))
		a, b = a.Add(lift), b.Add(lift)
		// The end of it lies over the plumage of the rump, which the fitted side runs under.
		clear := 0.0
		for i := 5; i < 10; i++ {
			u := float64(i) / 9
			q := a.Lerp(b, float32(u))
			clear = max(clear, (side.top(mixed(root[0], tip[0], u), mixed(root[1], tip[1], u))-float64(q.Sub(mid).Dot(out)))/u)
		}
		b = b.Add(out.Scale(float32(clear)))
		dir := b.Sub(a).Norm()
		turn := turned(q.tip.Sub(q.root), dir, mixed(root[0], tip[0], .5), mixed(root[1], tip[1], .5), lean)
		set(q.joint, b.Sub(dir.Scale(float32(long))), turn)
	}
	if j, ok := rp.Rig.BoneIndex(p + "Tertials"); ok {
		// The feathers at the shoulder go in under the others.
		q := quills[len(quills)-1]
		set(j, at(ridge, .08*l, -.01*l), turned(q.tip.Sub(q.root), back, ridge, .15*l, 0))
	}
	// The coverts lie over the roots of the flight feathers in columns beside each other, with their longest tips in one line, and their front goes into the plumage of the breast. There are more of them than fit: every other one goes in under its neighbours.
	most := 0.0
	for _, p := range patches {
		most = max(most, float64(p.tip.Sub(p.at).Len()))
	}
	for k, p := range patches {
		t, z := 1-share(k, len(patches)), .026*l
		if len(patches) > 8 && k&1 == 1 {
			z -= .006 * l
		}
		x, y := ridge+mixed(-.11, .085, t)*l, mixed(.19, .215, t)*l
		long := float64(p.tip.Sub(p.at).Len())
		if long < .5*most {
			// The small ones at the wrist have no long ones to hide them, and go in under the next.
			x, y, z = x-.06*l, .13*l, z-.03*l
		}
		// The front of them is down among the outermost feathers of the breast.
		rise := min(max((side.height(x, y)+z-side.top(x, y-long)+.012*l)/max(long, 1e-6), .08), .22)
		along := back.Add(out.Scale(float32(side.slope(x, y-.1*l, 1) + rise)))
		turn := turned(p.dir, along, x, y-.1*l, .1)
		set(p.joint, at(x, y, z).Sub(turn.RotateVec3(p.tip.Sub(p.at))), turn)
	}
	return w
}

func mixed(a, b, t float64) float64 { return a + (b-a)*t }

// frameTurn turns the direction from to the direction to and, about it, up as near to look as it gets.
func frameTurn(from, up, to, look math3d.Vec3) math3d.Quat {
	basis := func(d, u math3d.Vec3) math3d.Mat3 {
		d = d.Norm()
		u = u.Sub(d.Scale(u.Dot(d))).Norm()
		return math3d.Mat3FromCols(d, u, d.Cross(u))
	}
	return math3d.QuatFromMat3(basis(to, look)).Mul(math3d.QuatFromMat3(basis(from, up)).Inverse()).Norm()
}

// bodySide is how far the side of a body stands off its middle, as a surface of the second degree over the distance down and back from the shoulder, in units of the wing's length l.
type bodySide struct {
	l, least float64
	k        [6]float64
	far      [sideX * sideY]float64
}

// The cells in which closedSide gathers the outermost vertices of the side.
const sideCell, sideLow, sideX, sideY = .025, -.1, 14, 28

// top is how far the outermost plumage round a place stands off the middle of the body.
func (b *bodySide) top(x, y float64) float64 {
	h := 0.0
	i, j := int(math.Round((x/b.l-sideLow)/sideCell)), int(math.Round((y/b.l-sideLow)/sideCell))
	for _, c := range [4][2]int{{i - 1, j - 1}, {i, j - 1}, {i - 1, j}, {i, j}} {
		if c[0] >= 0 && c[0] < sideX && c[1] >= 0 && c[1] < sideY {
			h = max(h, b.far[c[1]*sideX+c[0]])
		}
	}
	return b.l * h
}

func (b *bodySide) height(x, y float64) float64 {
	x, y = x/b.l, y/b.l
	h := b.k[0] + b.k[1]*x + b.k[2]*y + b.k[3]*x*x + b.k[4]*x*y + b.k[5]*y*y
	return b.l * max(h, b.least)
}

// ridge is how far down from the shoulder the body is broadest, y back from there.
func (b *bodySide) ridge(y float64) float64 {
	best, most := 0.0, -1.0
	for i := range 41 {
		x := b.l * float64(i) / 40 * .25
		if h := b.height(x, y); h > most {
			best, most = x, h
		}
	}
	return best
}

func (b *bodySide) slope(x, y float64, axis int) float64 {
	e := .01 * b.l
	if axis == 0 {
		return (b.height(x+e, y) - b.height(x-e, y)) / (2 * e)
	}
	return (b.height(x, y+e) - b.height(x, y-e)) / (2 * e)
}

// closedSide fits the side of the body the folded wing lies on, over the outermost of its vertices.
func closedSide(body []math3d.Vec3, shoulder, mid, out, back, down math3d.Vec3, l float64) *bodySide {
	var far [sideX * sideY]float64
	most := 0.0
	for _, v := range body {
		q := v.Sub(shoulder)
		x, y, z := float64(q.Dot(down))/l, float64(q.Dot(back))/l, float64(v.Sub(mid).Dot(out))/l
		i, j := int(math.Floor((x-sideLow)/sideCell)), int(math.Floor((y-sideLow)/sideCell))
		if i < 0 || i >= sideX || j < 0 || j >= sideY {
			continue
		}
		far[j*sideX+i] = max(far[j*sideX+i], z)
		most = max(most, z)
	}
	side := &bodySide{l: l, least: .3 * most, far: far}
	type sample struct {
		row  [6]float64
		z, w float64
	}
	var samples []sample
	for j := range sideY {
		for i := range sideX {
			if z := far[j*sideX+i]; z > .4*most {
				x, y := sideLow+(float64(i)+.5)*sideCell, sideLow+(float64(j)+.5)*sideCell
				samples = append(samples, sample{[6]float64{1, x, y, x * x, x * y, y * y}, z, 1})
			}
		}
	}
	if len(samples) < 12 {
		side.k[0] = max(most, .1)
		return side
	}
	// Weighting the places the surface runs under draws it out to the outermost feathers.
	for range 4 {
		var m [6][7]float64
		for _, s := range samples {
			for r := range 6 {
				for q := range 6 {
					m[r][q] += s.w * s.row[r] * s.row[q]
				}
				m[r][6] += s.w * s.row[r] * s.z
			}
		}
		for r := range 6 {
			m[r][r] += 1e-6 * float64(len(samples))
		}
		side.k = solve6(m)
		for n := range samples {
			s, h := &samples[n], 0.0
			for q := range 6 {
				h += side.k[q] * s.row[q]
			}
			if s.w = .15; s.z > h {
				s.w = 1
			}
		}
	}
	return side
}

// solve6 solves the system m, symmetric and positive, by elimination.
func solve6(m [6][7]float64) (x [6]float64) {
	for r := range 6 {
		for q := r + 1; q < 6; q++ {
			f := m[q][r] / m[r][r]
			for k := r; k < 7; k++ {
				m[q][k] -= f * m[r][k]
			}
		}
	}
	for r := 5; r >= 0; r-- {
		x[r] = m[r][6]
		for k := r + 1; k < 6; k++ {
			x[r] -= m[r][k] * x[k]
		}
		x[r] /= m[r][r]
	}
	return x
}

// foldWings folds the wings of local by the share closed of the way from the pose they have to the folded one. Each feather takes its own way there against the chest, which neighbours share, so the wing closes without gaps.
func (c *creaturePose) foldWings(local []math3d.Transform, closed float64) {
	if closed <= 0 || c.wings[0] == nil {
		return
	}
	t := float32(closed)
	g := c.rp.Globals(local)
	chest := g[c.j("Chest")]
	for _, w := range c.wings {
		for k, j := range w.joints {
			to := chest.Mul(w.folded[k])
			at := math3d.Transform{Pos: g[j].Pos.Lerp(to.Pos, t), Rot: g[j].Rot.Slerp(to.Rot, t).Norm(), Scale: g[j].Scale}
			g[j], local[j] = at, c.rp.ParentG(g, j).Inverse().Mul(at)
		}
	}
}
