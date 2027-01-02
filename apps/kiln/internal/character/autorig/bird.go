package autorig

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// BirdLandmarkNames are the landmarks the bird template reports, in report order: the spine from the pelvis to the beak, the tail fan, then each wing from the shoulder out and each leg from the hip down, .L and .R the bird's own left and right.
var BirdLandmarkNames = []string{
	"pelvis", "spine", "chest", "neck", "neck1", "neck2", "head", "beak",
	"tailBase", "tailMid", "tailTip", "tailTip.L", "tailTip.R",
	"shoulder.L", "elbow.L", "wrist.L", "handTip.L", "wingTip.L", "featherTip.L",
	"shoulder.R", "elbow.R", "wrist.R", "handTip.R", "wingTip.R", "featherTip.R",
	"hip.L", "knee.L", "hock.L", "ball.L", "toe.L",
	"hip.R", "knee.R", "hock.R", "ball.R", "toe.R",
}

// BirdBones names the bones the bird template fits: a spine of hips, spine and chest, a neck of three bones and the head, a tail of a pygostyle with a fan of three feathers (middle, left and right), wings of upper arm, forearm and hand with two primary feathers, the leading one to the wing's tip and the trailing one to its rear corner, and digitigrade legs of thigh (inside the body), shank, tarsus and toe. A spread wing of feathers gets more, one for each flight feather (quills).
var BirdBones = birdBones()

func birdBones() []BoneSpec {
	out := []BoneSpec{
		{"Hips", "", "pelvis", "spine", regionTorso},
		{"Spine", "Hips", "spine", "chest", regionTorso},
		{"Chest", "Spine", "chest", "neck", regionTorso},
		{"Neck1", "Chest", "neck", "neck1", regionTorso},
		{"Neck2", "Neck1", "neck1", "neck2", regionTorso},
		{"Neck3", "Neck2", "neck2", "head", regionTorso},
		{"Head", "Neck3", "head", "beak", regionTorso},
		{"Tail", "Hips", "tailBase", "tailMid", regionTorso},
		{"TailFeather", "Tail", "tailMid", "tailTip", regionTorso},
		{"TailFeatherLeft", "Tail", "tailMid", "tailTip.L", regionTorso},
		{"TailFeatherRight", "Tail", "tailMid", "tailTip.R", regionTorso},
	}
	for s := range 2 {
		side, x := [2]string{"Left", "Right"}[s], sideName(s)
		out = append(out,
			BoneSpec{side + "WingUpper", "Chest", "shoulder" + x, "elbow" + x, regionTorso},
			BoneSpec{side + "WingLower", side + "WingUpper", "elbow" + x, "wrist" + x, regionTorso},
			BoneSpec{side + "WingHand", side + "WingLower", "wrist" + x, "handTip" + x, regionTorso},
			BoneSpec{side + "WingPrimary1", side + "WingHand", "handTip" + x, "wingTip" + x, regionTorso},
			BoneSpec{side + "WingPrimary2", side + "WingHand", "handTip" + x, "featherTip" + x, regionTorso},
		)
	}
	for s := range 2 {
		side, x := [2]string{"Left", "Right"}[s], sideName(s)
		out = append(out,
			BoneSpec{side + "UpperLeg", "Hips", "hip" + x, "knee" + x, regionTorso},
			BoneSpec{side + "LowerLeg", side + "UpperLeg", "knee" + x, "hock" + x, regionTorso},
			BoneSpec{side + "Foot", side + "LowerLeg", "hock" + x, "ball" + x, regionTorso},
			BoneSpec{side + "Toe", side + "Foot", "ball" + x, "toe" + x, regionTorso},
		)
	}
	return out
}

// boneNames returns the names of the bones of specs whose names start with prefix.
func boneNames(specs []BoneSpec, prefix string) []string {
	var out []string
	for _, b := range specs {
		if strings.HasPrefix(b.Name, prefix) {
			out = append(out, b.Name)
		}
	}
	return out
}

// fitBird places a bird's landmarks. It splits the body into its trunk and the appendages off it (see splitCore): the two reaching the ground are the legs, one reaching out to each side a wing, and of the rest the largest reaching forward is the neck with the head and the largest reaching back the tail. The spine runs along the medial path through the trunk from the tail to the neck: the pelvis, spine and chest at 25%, 50% and 75% of the way, or at 20%, 40% and 60% when no neck stands off the trunk and the path ends in the head. The neck's joints follow its medial path to the head, at the narrowest point before the skull, and on to the beak's tip; the tail's base, middle (40% of the way) and tip, the middle of its far end, follow its path, and the fan's left and right tips are its outermost voxels on either side past 60% of the way. A wing's elbow, wrist and hand tip sit at 30%, 55% and 78% of the way along its path to the tip, the voxel farthest out to the side, and its trailing primary ends at the rearmost voxel of its outer quarter, the outermost among equals. A leg's knee is where it leaves the body and its hip inside the body toward the pelvis, 40%, 60% and 50% of the way across, up and along; its path runs to the toe at the front of the foot, the ball is where it comes down to the ground and the hock at the leg's bend between the knee and the ball.
func (c *creatureFitter) fitBird() error {
	g := c.g
	groundJ := c.j0 + max(1, c.frac(0.04))
	core, parts := c.splitCore(birdCoreShare, 1, groundJ)
	var cc [3]float64
	n := 0
	deep := 0.0
	for v, on := range core {
		if on {
			cc = add(cc, g.center(v))
			n++
			deep = math.Max(deep, c.dt[v])
		}
	}
	if n == 0 {
		return errors.New("autorig: the bird has no trunk thicker than its limbs; raise the resolution")
	}
	cc = scale(cc, 1/float64(n))
	var legs, wings [2]*limbPart
	var neck, tail *limbPart
	bigger := func(a, b *limbPart) *limbPart {
		if a == nil || len(b.vox) > len(a.vox) {
			return b
		}
		return a
	}
	side := func(x float64) int {
		if x >= cc[0] {
			return 0
		}
		return 1
	}
	standing := 0
	for _, p := range parts {
		if p.minJ <= groundJ {
			standing++
		}
	}
	for _, p := range parts {
		if p.minJ <= groundJ && !(standing > 2 && c.trails(p, cc)) {
			s := side(p.contact[0])
			legs[s] = bigger(legs[s], p)
			continue
		}
		if p.far[p.tip] < c.coreRadius {
			continue
		}
		tip := g.center(p.tip)
		d := sub(tip, p.contact)
		switch {
		case math.Abs(d[0]) >= 0.8*math.Max(math.Abs(d[1]), math.Abs(d[2])):
			s := side(tip[0])
			wings[s] = bigger(wings[s], p)
		case tip[2] >= cc[2]:
			neck = bigger(neck, p)
		default:
			tail = bigger(tail, p)
		}
	}

	if neck != nil {
		// A thin spike right at the head is the bill of a bird that shows no neck.
		c.trace(neck, neck.tip)
		if last := len(neck.arc) - 1; neck.arc[last] < 1.6*deep*g.h && neck.depth[last/2] < 0.35*deep {
			neck = nil
		}
	}

	// The trunk's medial path, from the tail to the neck.
	torso := slices.Clone(c.body)
	for _, p := range parts {
		for _, v := range p.vox {
			torso[v] = false
		}
	}
	rear, front := c.extreme(core, 2, -1), c.extreme(core, 2, 1)
	if tail != nil {
		rear = c.nearestIn(torso, tail.contact)
	}
	if neck != nil {
		front = c.nearestIn(torso, neck.contact)
	}
	path, _ := c.medialPathIn(torso, rear, front, cubeCost(deep))
	if len(path) < 4 {
		return errors.New("autorig: found no trunk running from the tail to the neck; check the bird faces +Z, or set the pelvis, chest and neck landmarks")
	}
	arc := arcLengths(path)
	total := arc[len(arc)-1]
	shares := [3]float64{0.25, 0.5, 0.75}
	if neck == nil {
		// The path runs on into the head.
		shares = [3]float64{0.2, 0.4, 0.6}
	}
	pelvis, chest := pointAt(path, arc, shares[0]*total), pointAt(path, arc, shares[2]*total)
	c.set("pelvis", pelvis, Detected)
	c.set("spine", pointAt(path, arc, shares[1]*total), Detected)
	c.set("chest", chest, Detected)

	c.fitBirdNeck(neck, path)
	c.fitBirdTail(tail, path, total)
	for s := range 2 {
		c.fitWing(s, wings[s], chest, pelvis)
	}
	for s := range 2 {
		if err := c.fitBirdLeg(s, legs[s], pelvis); err != nil {
			return err
		}
	}
	return nil
}

// trails says whether p, which reaches the ground, is a tail that hangs to it and no leg: it leaves the body near the middle and reaches farther back than down.
func (c *creatureFitter) trails(p *limbPart, trunk [3]float64) bool {
	d := sub(c.g.center(p.tip), p.contact)
	return math.Abs(p.contact[0]-trunk[0]) < 0.3*c.coreRadius && d[2] < 0 && -d[2] > math.Abs(d[1])
}

// fitBirdNeck places the neck, its two joints, the head and the beak along the neck's medial path, or, when no neck stands off the trunk, as on a small songbird, along the last quarter of the trunk's path, which ends in the head, and at the body's foremost voxel.
func (c *creatureFitter) fitBirdNeck(neck *limbPart, path [][3]float64) {
	names := []string{"neck", "neck1", "neck2", "head", "beak"}
	if neck == nil {
		arc := arcLengths(path)
		for i, n := range names[:4] {
			c.set(n, pointAt(path, arc, [4]float64{0.76, 0.79, 0.82, 0.85}[i]*arc[len(arc)-1]), Estimated)
		}
		c.set("beak", c.g.center(c.extreme(c.body, 2, 1)), Estimated)
		c.warn(Estimated, "no neck stands off the front of the trunk, so the neck and head were placed in its last quarter; set the neck, head and beak landmarks to place them", names...)
		return
	}
	c.trace(neck, neck.tip)
	p, d, a := neck.path, neck.depth, neck.arc
	last := len(p) - 1
	t := a[last]
	// The skull: the deepest point past 55% of the way; the head joint: the last point before it as narrow as the neck gets.
	skull := -1
	for i := last - 1; i > 0 && a[i] >= 0.55*t; i-- {
		if skull < 0 || d[i] > d[skull] {
			skull = i
		}
	}
	head := -1
	narrow := math.Inf(1)
	if skull > 0 {
		for i := indexAt(a, 0.15*t); i < skull; i++ {
			narrow = math.Min(narrow, d[i])
		}
		for i := skull - 1; i > 0 && a[i] >= 0.15*t; i-- {
			if d[i] <= 1.1*narrow {
				head = i
				break
			}
		}
	}
	sHead, src := 0.65*t, Estimated
	if head > 0 && d[skull] >= 1.2*narrow {
		sHead, src = a[head], Detected
	} else {
		c.warn(Estimated, "the head is not set off from the neck, so it was placed 65% of the way from the neck to the beak; set the head landmark to place it", "head")
	}
	c.set("neck", neck.contact, Detected)
	c.set("neck1", pointAt(p, a, sHead/3), src)
	c.set("neck2", pointAt(p, a, 2*sHead/3), src)
	c.set("head", pointAt(p, a, sHead), src)
	c.set("beak", p[last], Detected)
}

// fitBirdTail places the tail fan along the tail's medial path, or, when no tail stands off the trunk, behind the back of the trunk (the start of path).
func (c *creatureFitter) fitBirdTail(tail *limbPart, path [][3]float64, trunk float64) {
	names := []string{"tailBase", "tailMid", "tailTip", "tailTip.L", "tailTip.R"}
	if tail == nil {
		base := path[0]
		l := 0.3 * trunk
		pos := [][3]float64{base, add(base, [3]float64{0, 0, -0.4 * l}), add(base, [3]float64{0, 0, -l}), add(base, [3]float64{0.3 * l, 0, -l}), add(base, [3]float64{-0.3 * l, 0, -l})}
		for i, n := range names {
			c.set(n, pos[i], Estimated)
		}
		c.warn(Estimated, "no tail stands off the back of the trunk, so the tail was placed behind it; set the tail landmarks to place it", names...)
		return
	}
	// The middle feather's tip: of the voxels within two of the farthest out along the tail, the one nearest the middle.
	g := c.g
	dir := sub(g.center(tail.tip), tail.contact)
	dir[0] = 0
	dir = scale(dir, 1/math.Max(length(dir), 1e-9))
	out := func(v int) float64 { return dot(sub(g.center(v), tail.contact), dir) }
	reach := math.Inf(-1)
	for _, v := range tail.vox {
		reach = math.Max(reach, out(v))
	}
	tip := -1
	for _, v := range tail.vox {
		if out(v) < reach-2*g.h {
			continue
		}
		if tip < 0 || math.Abs(g.center(v)[0]-tail.contact[0]) < math.Abs(g.center(tip)[0]-tail.contact[0]) {
			tip = v
		}
	}
	c.trace(tail, tip)
	last := len(tail.path) - 1
	c.set("tailBase", tail.contact, Detected)
	c.set("tailMid", pointAt(tail.path, tail.arc, 0.4*tail.arc[last]), Detected)
	c.set("tailTip", tail.path[last], Detected)
	far := tail.far[tail.tip]
	l, r := -1, -1
	for _, v := range tail.vox {
		if tail.far[v] < 0.6*far {
			continue
		}
		x := g.center(v)[0]
		if l < 0 || x > g.center(l)[0] {
			l = v
		}
		if r < 0 || x < g.center(r)[0] {
			r = v
		}
	}
	c.set("tailTip.L", g.center(l), Detected)
	c.set("tailTip.R", g.center(r), Detected)
}

// fitWing places side s's wing joints along wing's medial path to the voxel farthest out to the side, or, when no wing spreads off the trunk, lays it folded along the trunk's side from beside the chest back to beside the pelvis.
func (c *creatureFitter) fitWing(s int, w *limbPart, chest, pelvis [3]float64) {
	g := c.g
	x := sideName(s)
	names := []string{"shoulder" + x, "elbow" + x, "wrist" + x, "handTip" + x, "wingTip" + x, "featherTip" + x}
	if w == nil {
		// Half the trunk's width at the chest.
		ci, cj, ck := g.cell(chest)
		hw := 0.0
		for i := ci; i >= 0 && i < g.nx && c.body[g.idx(i, cj, ck)]; i += int(sign(s)) {
			hw = math.Abs(g.center(g.idx(i, cj, ck))[0] - chest[0])
		}
		off := [3]float64{sign(s) * 0.6 * hw, 0, 0}
		a, b := add(chest, off), add(pelvis, off)
		pos := [][3]float64{a, lerp(a, b, 0.3), lerp(a, b, 0.55), lerp(a, b, 0.78), b, add(b, [3]float64{0, -0.25 * hw, 0})}
		for i, n := range names {
			c.set(n, pos[i], Estimated)
		}
		c.warn(Estimated, fmt.Sprintf("no %s wing spreads off the trunk, so it was laid folded along the trunk's side; set the wing landmarks to place it", [2]string{"left", "right"}[s]), names...)
		return
	}
	// The tip: the voxel farthest out to the side, the foremost among equals; the trailing feather's tip: the rearmost voxel of the wing's outer quarter.
	tip := -1
	for _, v := range w.vox {
		p := g.center(v)
		if tip < 0 {
			tip = v
			continue
		}
		t := g.center(tip)
		if d, dt := math.Abs(p[0]-w.contact[0]), math.Abs(t[0]-w.contact[0]); d > dt || (d == dt && p[2] > t[2]) {
			tip = v
		}
	}
	span := math.Abs(g.center(tip)[0] - w.contact[0])
	feather := -1
	for _, v := range w.vox {
		p := g.center(v)
		if math.Abs(p[0]-w.contact[0]) < 0.75*span {
			continue
		}
		if feather < 0 {
			feather = v
			continue
		}
		f := g.center(feather)
		if p[2] < f[2] || (p[2] == f[2] && math.Abs(p[0]-w.contact[0]) > math.Abs(f[0]-w.contact[0])) {
			feather = v
		}
	}
	c.trace(w, tip)
	c.placeChain(w, names[:5], []float64{0.3, 0.55, 0.78})
	c.set(names[5], g.center(feather), Detected)
	side := [2]string{"Left", "Right"}[s]
	c.claim(w, regionLimb+int8(s), boneNames(BirdBones, side+"Wing")...)
}

// toes moves what lies below a bird's hocks off the shank and the thigh, near which a toe that points back or curls round a perch may come, onto the foot.
func toes(m Mesh, bones []Bone, infl []Influence) {
	for _, side := range []string{"Left", "Right"} {
		var upper, lower, foot, toe uint16
		for i, b := range bones {
			switch b.Name {
			case side + "UpperLeg":
				upper = uint16(i)
			case side + "LowerLeg":
				lower = uint16(i)
			case side + "Foot":
				foot = uint16(i)
			case side + "Toe":
				toe = uint16(i)
			}
		}
		if toe == 0 {
			continue
		}
		hock, ball := bones[foot].Head, bones[toe].Head
		// The ankle bends over a stretch to both sides of the joint.
		soft := math.Max(0.35*(hock[1]-ball[1]), 1e-9)
		for v := range infl {
			down := math.Min(math.Max((hock[1]-m.Positions[v][1])/soft, 0), 1)
			if down == 0 {
				continue
			}
			in, moved, at := &infl[v], float32(0), -1
			for k, j := range in.Joints {
				if in.Weights[k] > 0 && (j == upper || j == lower) {
					part := in.Weights[k] * float32(down)
					in.Weights[k] -= part
					moved += part
				}
			}
			if moved == 0 {
				continue
			}
			for k, j := range in.Joints {
				if in.Weights[k] > 0 && j == foot {
					at = k
				}
			}
			for k := range in.Joints {
				if at < 0 && in.Weights[k] == 0 {
					at = k
				}
			}
			if at < 0 {
				// All four are taken: the least of them gives way.
				at = 0
				for k := range in.Joints {
					if in.Weights[k] < in.Weights[at] {
						at = k
					}
				}
				moved += in.Weights[at]
				in.Weights[at] = 0
			}
			in.Joints[at] = foot
			in.Weights[at] += moved
		}
	}
}

// fitBirdLeg places side s's leg joints along leg's medial path from where it leaves the body to the front of its foot.
func (c *creatureFitter) fitBirdLeg(s int, l *limbPart, pelvis [3]float64) error {
	g := c.g
	x := sideName(s)
	names := []string{"hip" + x, "knee" + x, "hock" + x, "ball" + x, "toe" + x}
	if l == nil {
		if c.missingLimb(names) {
			return nil
		}
		return fmt.Errorf("autorig: found no %s leg standing on the ground; set the landmarks %s", [2]string{"left", "right"}[s], strings.Join(names, ", "))
	}
	ground := c.y(float64(l.minJ)) - g.h/2
	legH := l.contact[1] - ground
	// The toe: the centroid of the foot's foremost voxels near the ground.
	low := l.minJ + max(1, int(math.Round(0.15*legH/g.h)))
	bk, si, sj, n := -1, 0, 0, 0
	for _, v := range l.vox {
		i, j, k := g.coords(v)
		if j > low || k < bk {
			continue
		}
		if k > bk {
			bk, si, sj, n = k, 0, 0, 0
		}
		si += i
		sj += j
		n++
	}
	toe := [3]float64{c.x(float64(si) / float64(n)), c.y(float64(sj) / float64(n)), c.z(float64(bk))}
	c.trace(l, c.nearestIn(l.mask, toe))
	knee := l.contact
	hip := [3]float64{knee[0] + 0.4*(pelvis[0]-knee[0]), knee[1] + 0.6*(pelvis[1]-knee[1]), knee[2] + 0.5*(pelvis[2]-knee[2])}
	total := l.arc[len(l.arc)-1]
	sBall := 0.85 * total
	for i, p := range l.path {
		if i > 0 && p[1] <= ground+math.Max(3*g.h, 0.15*legH) {
			sBall = l.arc[i]
			break
		}
	}
	if sBall > 0.95*total {
		// Feet of a voxel or two, as of a small bird with wide wings, come to the ground only at their tips.
		sBall = 0.85 * total
	}
	ball := pointAt(l.path, l.arc, sBall)
	hock := pointAt(l.path, l.arc, 0.5*sBall)
	if i, d := bendAt(l.path, l.arc, 0.15*sBall, 0.85*sBall); i >= 0 && d >= 0.05*length(sub(ball, knee)) {
		hock = l.path[i]
	}
	for i, p := range [][3]float64{hip, knee, hock, ball, l.path[len(l.path)-1]} {
		c.set(names[i], p, Detected)
	}
	side := [2]string{"Left", "Right"}[s]
	// The thigh lies inside the body, so it keeps the torso's region and shares the belly round the knee with the hips.
	c.claim(l, regionLimb+2+int8(s), side+"LowerLeg", side+"Foot", side+"Toe")
	return nil
}
