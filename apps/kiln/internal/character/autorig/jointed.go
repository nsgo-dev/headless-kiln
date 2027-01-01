package autorig

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

// The rules Options.Rigid takes for a figure built of separate solid pieces.
const (
	// RigidAuto binds the pieces rigidly where most of the shoulders, elbows, hips and knees are cut, one piece ending and another beginning there.
	RigidAuto = "auto"
	// RigidOn takes the figure for a jointed one whatever its joints look like.
	RigidOn = "on"
	// RigidOff gives every piece blended weights.
	RigidOff = "off"
)

// RigidModes lists the rules Options.Rigid takes.
var RigidModes = []string{RigidAuto, RigidOn, RigidOff}

const (
	// containShare is the share of a bone's length that must lie in a piece for the piece to be the bone's.
	containShare = 0.4
	// spanReach is how far a piece must follow the skeleton on both sides of a joint to run across it, in widths of the piece there: a ball or the rounded end of a thigh reaches less than its own width past the knee.
	spanReach = 1.25
	// spanShare is the share of both bones at a joint that lets a piece run across it on six tenths of that, as on a stubby leg hardly longer than it is thick.
	spanShare = 0.6
	// contactReach is how close a vertex lies to a piece it touches, as a share of the figure's height.
	contactReach = 0.004
	// snapReach is how far a joint moves to the centre of a ball, as a share of the figure's height.
	snapReach = 0.07
	// plateReach is the same for a shoulder or an ankle whose ball or link the limb's line misses.
	plateReach = 0.16
)

// Sides a bone may be on.
const (
	sideNone = iota
	sideLeft
	sideRight
)

// nameWords splits a bone name into lower-case words at its separators and capitals.
func nameWords(name string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = nil
		}
	}
	prevLower := false
	for _, r := range name {
		switch {
		case !unicode.IsLetter(r):
			flush()
			prevLower = false
			continue
		case unicode.IsUpper(r) && prevLower:
			flush()
		}
		cur = append(cur, r)
		prevLower = unicode.IsLower(r)
	}
	flush()
	return out
}

// boneSide tells a bone's side from its name.
func boneSide(name string) int {
	for _, w := range nameWords(name) {
		switch w {
		case "left", "l":
			return sideLeft
		case "right", "r":
			return sideRight
		}
	}
	return sideNone
}

// girdleBone reports a shoulder blade or collar bone by its name: it lies inside the torso, which it does not bend.
func girdleBone(name string) bool {
	for _, w := range nameWords(name) {
		switch w {
		case "shoulder", "clavicle", "collar", "scapula":
			return true
		}
	}
	return false
}

// SoftBone reports a bone of the face, the hair or a skirt by its name: it moves a part of the piece it lies in, such as an eyebrow of a solid head, and is no limb's.
func SoftBone(name string) bool {
	for _, w := range nameWords(name) {
		switch w {
		case "eye", "eyelid", "lid", "eyebrow", "brow", "cheek", "lip", "jaw", "mouth", "tongue", "nose", "ear", "hair", "skirt":
			return true
		}
	}
	return false
}

// LimbBone reports a bone of a limb, going by its name: one on a side that is no collar bone or shoulder blade and none of the face.
func LimbBone(name string) bool {
	return boneSide(name) != sideNone && !girdleBone(name) && !SoftBone(name)
}

// jointed is a figure's pieces matched to its bones.
type jointed struct {
	*pieceMesh
	bones    []Bone
	children [][]int
	side     []int
	girdle   []bool
	height   float64
	// share[p][b] is the share of bone b's length inside piece p.
	share [][]float64
	// spans[p] marks the bones at whose head p runs from the parent bone into the bone.
	spans [][]bool
	// cut reports that solid pieces part at most of the limbs' joints.
	cut bool
	// linked marks the shoulders snap put where the arm meets the link it hangs from.
	linked map[int]bool
	// reach is how close two pieces of a limb come where they meet.
	reach float64
}

// parted reports whether the mesh has enough pieces of some size for its limbs to be cut from its body.
func (pm *pieceMesh) parted() bool {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range pm.pieces {
		lo, hi = math.Min(lo, p.Min[1]), math.Max(hi, p.Max[1])
	}
	n := 0
	for i := range pm.pieces {
		if p := &pm.pieces[i]; length(sub(p.Max, p.Min)) > 0.08*(hi-lo) {
			n++
		}
	}
	return n >= 4
}

// solid reports whether at least half of the mesh's pieces of some size are solids: closed, or open only where another piece hides the opening, as a tube's end inside a joint ball. A body whose skin was cut away under its clothes is parted too, but into patches of one surface, which must bend.
func (pm *pieceMesh) solid() bool {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range pm.pieces {
		lo, hi = math.Min(lo, p.Min[1]), math.Max(hi, p.Max[1])
	}
	h := hi - lo
	j := &jointed{pieceMesh: pm, height: h}
	hidden := func(i int) bool {
		p := &pm.pieces[i]
		const most = 24
		step := max(1, len(p.rim)/most)
		n, in := 0, 0
		for k := 0; k < len(p.rim); k += step {
			n++
			v := pm.pos[p.rim[k]]
			for o := range pm.pieces {
				if q := &pm.pieces[o]; o != i && len(q.rim) == 0 && (pm.inside(q, v) || j.onSurface(q, v, contactReach*h)) {
					in++
					break
				}
			}
		}
		return 5*in >= 4*n
	}
	large, solid := 0, 0
	for i := range pm.pieces {
		if p := &pm.pieces[i]; length(sub(p.Max, p.Min)) > 0.08*h {
			large++
			if len(p.rim) == 0 || hidden(i) {
				solid++
			}
		}
	}
	return 2*solid >= large
}

// matchPieces finds which bones each piece of pm holds, which joints it runs across, and whether the figure is a jointed one; bind then gives each piece its bones.
func matchPieces(pm *pieceMesh, bones []Bone) *jointed {
	j := &jointed{pieceMesh: pm, bones: bones, children: make([][]int, len(bones)), side: make([]int, len(bones)), girdle: make([]bool, len(bones))}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range pm.pos {
		lo, hi = math.Min(lo, p[1]), math.Max(hi, p[1])
	}
	j.height = hi - lo
	for b, bn := range bones {
		if bn.Parent >= 0 {
			j.children[bn.Parent] = append(j.children[bn.Parent], b)
		}
		j.side[b], j.girdle[b] = boneSide(bn.Name), girdleBone(bn.Name)
	}
	j.share = make([][]float64, len(pm.pieces))
	j.spans = make([][]bool, len(pm.pieces))
	const samples = 16
	for i := range pm.pieces {
		p := &pm.pieces[i]
		j.share[i] = make([]float64, len(bones))
		j.spans[i] = make([]bool, len(bones))
		for b, bn := range bones {
			in := 0
			for k := range samples {
				if pm.inside(p, lerp(bn.Head, bn.Tail, (float64(k)+0.5)/samples)) {
					in++
				}
			}
			j.share[i][b] = float64(in) / samples
		}
		if p.Ball && slices.Max(j.share[i]) < containShare {
			// A ball at a joint reaches as far into both segments as it is thick.
			continue
		}
		for b, bn := range bones {
			if bn.Parent < 0 {
				continue
			}
			if j.share[i][b] == 0 || !pm.inside(p, bn.Head) {
				continue
			}
			need := spanReach * j.width(p, bn.Head, sub(bn.Tail, bn.Head))
			if j.share[i][b] >= spanShare && j.share[i][bn.Parent] >= spanShare {
				need *= 0.6
			}
			j.spans[i][b] = j.runDown(p, b, need) >= need && j.runUp(p, bn.Head, bn.Parent, need) >= need
		}
		for b := range bones {
			if j.spans[i][b] && j.side[b] != sideNone && !j.girdle[b] && !j.bends(p, b) {
				j.spans[i][b] = false
			}
			// An upper arm that reaches in past the shoulder is not the shoulder blade, unless it runs on into the chest.
			if up := bones[b].Parent; j.spans[i][b] && j.girdle[up] && !j.girdle[b] && !j.spans[i][up] && (bones[up].Parent < 0 || j.share[i][bones[up].Parent] == 0) {
				j.spans[i][b] = false
			}
		}
	}
	// A shin that ends inside a shoe, or a forearm inside a glove, does not bend at the ankle or the wrist.
	for b := range bones {
		if j.side[b] == sideNone || j.girdle[b] || len(j.children[b]) > 0 {
			continue
		}
		if own := j.owner(b); own >= 0 {
			for i := range pm.pieces {
				if i != own && j.share[i][b] < containShare {
					j.spans[i][b] = false
				}
			}
		}
	}
	j.cut = j.isCut() && pm.solid() && (!j.animal() || j.balled())
	return j
}

// width is how wide p is about the point q across the direction d: the median distance to its surface.
func (j *jointed) width(p *Piece, q, d [3]float64) float64 {
	l := length(d)
	if l == 0 {
		return 0
	}
	d = scale(d, 1/l)
	u := cross(d, [3]float64{1, 0, 0})
	if math.Abs(d[0]) > 0.8 {
		u = cross(d, [3]float64{0, 1, 0})
	}
	u = scale(u, 1/length(u))
	v := cross(d, u)
	var ds []float64
	const rays = 12
	for k := range rays {
		// The angle's offset keeps the rays off a box's edges.
		s, c := math.Sincos(2 * math.Pi * (float64(k) + 0.37) / rays)
		ds = append(ds, j.hits(p, q, add(scale(u, c), scale(v, s))))
	}
	slices.Sort(ds)
	return ds[rays/2-1]
}

// run is how far p holds the line from a to b from a on, up to its whole length, and whether it holds all of it.
func (j *jointed) run(p *Piece, a, b [3]float64) (float64, bool) {
	l := length(sub(b, a))
	const steps = 12
	for k := range steps {
		if !j.inside(p, lerp(a, b, (float64(k)+0.5)/steps)) {
			return l * float64(k) / steps, false
		}
	}
	return l, true
}

// runDown is how far p follows the skeleton from bone b's head toward the tips, up to need.
func (j *jointed) runDown(p *Piece, b int, need float64) float64 {
	l, all := j.run(p, j.bones[b].Head, j.bones[b].Tail)
	if !all || l >= need {
		return l
	}
	best := 0.0
	for _, c := range j.children[b] {
		if gap := length(sub(j.bones[c].Head, j.bones[b].Tail)); gap < 0.02*j.height {
			best = math.Max(best, j.runDown(p, c, need-l))
		}
	}
	return l + best
}

// runUp is how far p follows the skeleton from the point q on bone b toward the root, up to need.
func (j *jointed) runUp(p *Piece, q [3]float64, b int, need float64) float64 {
	total := 0.0
	for b >= 0 && total < need {
		bn := j.bones[b]
		on := nearestOnSegment(q, bn.Head, bn.Tail)
		// A thigh hangs beside the hips' bone: the way over to it only counts once the piece holds the bone too.
		if _, all := j.run(p, q, on); !all {
			break
		}
		l, all := j.run(p, on, bn.Head)
		if on != bn.Tail {
			down, _ := j.run(p, on, bn.Tail)
			l = math.Max(l, down)
		}
		total += l
		if !all {
			break
		}
		if bn.Parent < 0 {
			// The root's head lies inside the hips, not at their end.
			l, _ = j.run(p, bn.Head, lerp(bn.Head, bn.Tail, -1))
			total += l
		}
		q, b = bn.Head, bn.Parent
	}
	return total
}

// nearestOnSegment is the point of the segment ab nearest q.
func nearestOnSegment(q, a, b [3]float64) [3]float64 {
	d := sub(b, a)
	l := dot(d, d)
	if l == 0 {
		return a
	}
	return lerp(a, b, math.Min(math.Max(dot(sub(q, a), d)/l, 0), 1))
}

// axisAt is the direction the limb takes through bone b's head, halfway between its parent's and its own.
func (j *jointed) axisAt(b int) [3]float64 {
	unit := func(bn Bone) [3]float64 {
		d := sub(bn.Tail, bn.Head)
		return scale(d, 1/math.Max(length(d), 1e-12))
	}
	d := add(unit(j.bones[b]), unit(j.bones[j.bones[b].Parent]))
	if l := length(d); l > 1e-3 {
		return scale(d, 1/l)
	}
	return unit(j.bones[b])
}

// bends reports whether p has vertices about bone b's head to bend at: a limb made of one plain box has none there, and shears when its two ends follow two bones.
func (j *jointed) bends(p *Piece, b int) bool {
	bn, pn := j.bones[b], j.bones[j.bones[b].Parent]
	d := j.axisAt(b)
	band := 0.35 * math.Min(length(sub(bn.Tail, bn.Head)), length(sub(pn.Tail, pn.Head)))
	n := 0
	for _, w := range p.verts {
		q := sub(j.pos[w], bn.Head)
		if math.Abs(dot(q, d)) <= band && length(q) <= 3*band {
			n++
		}
	}
	return n >= 3
}

// limbJoints are the bones at whose heads a figure's limbs hang and first bend, the shoulders, elbows, hips and knees; every bone with a parent for a body without limbs.
func (j *jointed) limbJoints() []int {
	var out, all []int
	root := make([]bool, len(j.bones))
	for b, bn := range j.bones {
		if bn.Parent < 0 {
			continue
		}
		all = append(all, b)
		if j.side[b] == sideNone || j.girdle[b] {
			continue
		}
		if up := bn.Parent; j.side[up] == sideNone || j.girdle[up] {
			// An eye or an ear with no bone after it is no limb.
			root[b] = slices.ContainsFunc(j.children[b], func(c int) bool { return j.side[c] != sideNone })
			if root[b] {
				out = append(out, b)
			}
		} else if root[up] {
			out = append(out, b)
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

// owner is the piece that holds most of bone b, the slimmer of two that hold as much, or -1.
func (j *jointed) owner(b int) int {
	return j.ownerBut(b, -1)
}

// ownerBut is owner among the pieces other than piece but.
func (j *jointed) ownerBut(b, but int) int {
	best, bs := -1, containShare-1e-9
	for i := range j.pieces {
		if i == but {
			continue
		}
		s := j.share[i][b]
		if s > bs || s == bs && best >= 0 && length(sub(j.pieces[i].Max, j.pieces[i].Min)) < length(sub(j.pieces[best].Max, j.pieces[best].Min)) {
			best, bs = i, s
		}
	}
	return best
}

// isCut reports whether at least half of the limbs' joints are cut, and more than half of the elbows and knees among them: no piece runs across them, and one piece holds the bone above and another the bone below. Where only shoulders and hips are, as on a clothed body whose sleeves and trousers are shells of their own, the figure bends.
func (j *jointed) isCut() bool {
	// The first of each is over all the joints, the second over those inside a limb.
	var cut, known [2]int
	count := func(b int, is bool) {
		inner := j.side[j.bones[b].Parent] != sideNone && !j.girdle[j.bones[b].Parent]
		for k := range 2 {
			if k == 0 || inner {
				known[k]++
				if is {
					cut[k]++
				}
			}
		}
	}
	joints := j.limbJoints()
	for _, b := range joints {
		spanned := false
		for i := range j.pieces {
			spanned = spanned || j.spans[i][b]
		}
		own := j.owner(b)
		switch {
		case spanned:
			count(b, false)
		case own >= 0 || j.covered(b):
			// Where one piece holds both bones it has nothing to bend at the joint with; a ball also joins limbs that hold no bone, such as pairs of rods.
			count(b, true)
		}
	}
	if slices.ContainsFunc(joints, func(b int) bool { return j.side[b] != sideNone }) && 2*cut[1] <= known[1] {
		return false
	}
	return cut[0] >= 2 && 2*cut[0] >= known[0]
}

// animal reports whether the bones are an animal's: it has front and hind legs, wings or more limbs than a person. Built of solids that run into each other, it is one body, whose joints open up when the solids turn rigidly unless balls fill them.
func (j *jointed) animal() bool {
	joints := slices.DeleteFunc(j.limbJoints(), func(b int) bool { return SoftBone(j.bones[b].Name) })
	return len(joints) > 8 || slices.ContainsFunc(joints, func(b int) bool {
		return j.side[b] != sideNone && slices.ContainsFunc(nameWords(j.bones[b].Name), func(w string) bool {
			return w == "front" || w == "hind" || w == "rear" || w == "wing"
		})
	})
}

// balled reports whether balls cover at least half of the limbs' joints that a piece holds a bone of.
func (j *jointed) balled() bool {
	covered, known := 0, 0
	for _, b := range j.limbJoints() {
		if ball := j.covered(b); ball || j.owner(b) >= 0 {
			known++
			if ball {
				covered++
			}
		}
	}
	return known > 0 && 2*covered >= known
}

// covered reports whether a ball covers bone b's head.
func (j *jointed) covered(b int) bool {
	return slices.ContainsFunc(j.pieces, func(p Piece) bool {
		return p.Ball && length(sub(j.bones[b].Head, p.Center)) < 0.7*p.Radius
	})
}

// bind gives every piece of a jointed figure its bones: those of the joints it runs across, else the one it holds most of, else that of the joint it covers, whose lower bone turns about the very middle of a joint ball, and else, for a belt, a bolt or an ear, that of the piece it sits on.
func (j *jointed) bind() {
	core := make([]bool, len(j.pieces))
	trunk, hangs := j.trunk()
	for i := range j.pieces {
		p := &j.pieces[i]
		p.Bones = nil
		set := map[int]bool{}
		for b := range j.bones {
			if j.spans[i][b] {
				set[b], set[j.bones[b].Parent] = true, true
			}
		}
		// A collar bone inside the chest bends it only when the piece goes on into the arm.
		for b := range j.bones {
			if set[b] && j.girdle[b] && !slices.ContainsFunc(j.children[b], func(c int) bool { return set[c] }) {
				delete(set, b)
			}
		}
		if top := j.common(set); top >= 0 && !set[top] {
			// A stand under both feet joins two limbs and not what they hang from: it does not bend between them.
			p.Bones, core[i] = []int{top}, true
			continue
		}
		if b := j.trunkBlock(i, set, trunk, hangs); b >= 0 {
			p.Bones, core[i] = []int{b}, true
			continue
		}
		if len(set) > 0 {
			for b := range j.bones {
				if set[b] {
					p.Bones = append(p.Bones, b)
				}
			}
			core[i] = true
			continue
		}
		best, held := -1, 0.0
		for b, bn := range j.bones {
			if s := j.share[i][b]; s >= containShare && !j.girdle[b] {
				if l := s * length(sub(bn.Tail, bn.Head)); l > held {
					best, held = b, l
				}
			}
		}
		if best >= 0 {
			p.Bones, core[i] = []int{best}, true
			continue
		}
		if b := j.jointIn(p); b >= 0 {
			if d := sub(j.bones[b].Tail, j.bones[b].Head); j.linked[b] && dot(sub(p.Center, j.bones[b].Head), d) < -0.25*length(d)*length(sub(p.Max, p.Min))/math.Sqrt(3) {
				// The link an arm hangs from, and the plate above it, stay with the trunk.
				for b = j.bones[b].Parent; j.girdle[b]; {
					b = j.bones[b].Parent
				}
				p.Bones = []int{b}
				continue
			}
			// A rod that reaches past the joint at its end lies along the bone above it.
			if up := j.bones[b].Parent; up >= 0 && !p.Ball && len(j.children[b]) > 0 && j.side[up] != sideNone && !j.girdle[up] {
				b, _ = j.nearestBone(p, []int{b, up})
			}
			p.Bones = []int{b}
		}
	}
	j.attach(core)
	j.sole()
}

// sole gives the foot what the shin was given below the ankle, such as a heel or the block toes are set in.
func (j *jointed) sole() {
	for b, bn := range j.bones {
		if !slices.Contains(nameWords(bn.Name), "foot") || bn.Parent < 0 {
			continue
		}
		for i := range j.pieces {
			if p := &j.pieces[i]; len(p.Bones) == 1 && p.Bones[0] == bn.Parent && p.Max[1] < bn.Head[1]+0.01*j.height {
				p.Bones = []int{b}
			}
		}
	}
}

// trunk marks the bones between the root and the limbs, and those of them limbs hang from, directly or by a collar bone.
func (j *jointed) trunk() (trunk, hangs []bool) {
	trunk, hangs = make([]bool, len(j.bones)), make([]bool, len(j.bones))
	for _, b := range j.limbJoints() {
		up := j.bones[b].Parent
		if j.side[b] == sideNone || j.side[up] != sideNone && !j.girdle[up] {
			continue
		}
		for up >= 0 && j.girdle[up] {
			up = j.bones[up].Parent
		}
		if up < 0 {
			continue
		}
		for hangs[up] = true; up >= 0; up = j.bones[up].Parent {
			trunk[up] = true
		}
	}
	return trunk, hangs
}

// trunkBlock is the one bone piece i follows where it runs over the bones in set alone and those are part of a trunk built of several solids: the figure bends between a rib cage and a pelvis, not inside either, wherever the spine's joints were placed. It is the bone the limbs hang from there, or else the one the piece holds most of; -1 where one solid is the whole trunk, which bends, and for a piece that runs into a limb.
func (j *jointed) trunkBlock(i int, set map[int]bool, trunk, hangs []bool) int {
	if len(set) == 0 {
		return -1
	}
	split := false
	for b := range j.bones {
		if set[b] && !trunk[b] {
			return -1
		}
		if trunk[b] && !set[b] {
			o := j.owner(b)
			split = split || o >= 0 && o != i
		}
	}
	if !split {
		return -1
	}
	best, held, limbs := -1, 0.0, false
	for b, bn := range j.bones {
		if !set[b] || limbs && !hangs[b] {
			continue
		}
		if l := j.share[i][b] * length(sub(bn.Tail, bn.Head)); best < 0 || l > held || hangs[b] && !limbs {
			best, held, limbs = b, l, hangs[b]
		}
	}
	return best
}

// common is the bone nearest the tips that every bone in set is or hangs from; -1 for an empty set.
func (j *jointed) common(set map[int]bool) int {
	holds := make([]int, len(j.bones))
	top := -1
	for b := len(j.bones) - 1; b >= 0; b-- {
		if set[b] {
			holds[b]++
		}
		if holds[b] == len(set) && len(set) > 0 {
			top = max(top, b)
		}
		if up := j.bones[b].Parent; up >= 0 {
			holds[up] += holds[b]
		}
	}
	return top
}

// jointIn is the bone whose head p covers, the one nearest its middle, or the bone two limbs hang from when it covers both their heads, as a pelvis does the hips'; -1 for none.
func (j *jointed) jointIn(p *Piece) int {
	best, bd := -1, math.Inf(1)
	for b, bn := range j.bones {
		if bn.Parent < 0 || j.girdle[b] {
			continue
		}
		d := length(sub(bn.Head, p.Center))
		if p.Ball && d < 0.7*p.Radius || j.inside(p, bn.Head) {
			if best >= 0 && bn.Parent == j.bones[best].Parent && j.side[b] != j.side[best] {
				return bn.Parent
			}
			if d < bd {
				best, bd = b, d
			}
		}
	}
	return best
}

// attach binds the pieces that hold no bone and cover no joint to the bone of the piece they touch most, those on a bone's own piece first, then those on them, and one that touches a left limb and a right one about as much, such as the ground under both feet or a skirt, to the bone the two hang from, unless hands hold it; a piece that touches none, or lies along a limb's bone nothing else holds, such as the rods of a robot's forearm, follows the nearest bone.
func (j *jointed) attach(core []bool) {
	limb, _ := limbOf(j.bones)
	near := j.contacts(func(i int) bool { return j.pieces[i].Bones == nil })
	for {
		type link struct{ piece, bone int }
		var links []link
		for i := range j.pieces {
			p := &j.pieces[i]
			if p.Bones != nil {
				continue
			}
			on, most, toCore := -1, 0.0, false
			// sided is the most the piece touches a bone's own piece in a left and in a right limb, and that bone.
			var sided [3]struct {
				most float64
				bone int
			}
			for _, c := range near[i] {
				k, t := c.piece, c.share
				q := &j.pieces[k]
				if q.Bones == nil || toCore && !core[k] {
					continue
				}
				if t > most || core[k] && !toCore {
					on, most, toCore = k, t, core[k]
				}
				if b := q.Bones[0]; core[k] && limb[b] > 0 && t > sided[j.side[b]].most && !slices.Contains(nameWords(j.bones[b].Name), "hand") {
					sided[j.side[b]].most, sided[j.side[b]].bone = t, b
				}
			}
			if on < 0 {
				continue
			}
			nearest, along := j.nearestBone(p, nil)
			b := j.pieces[on].Bones[0]
			l, r := sided[sideLeft], sided[sideRight]
			both := -1
			if 2*min(l.most, r.most) > most {
				both = j.common(map[int]bool{l.bone: true, r.bone: true})
			}
			switch {
			case both >= 0:
				b = both
			case len(j.pieces[on].Bones) > 1:
				b, _ = j.nearestBone(p, j.pieces[on].Bones)
			case !toCore && along && limb[nearest] > 0:
				b = nearest
			}
			links = append(links, link{i, b})
		}
		if len(links) == 0 {
			break
		}
		for _, l := range links {
			j.pieces[l.piece].Bones = []int{l.bone}
		}
	}
	for i := range j.pieces {
		if p := &j.pieces[i]; p.Bones == nil {
			b, _ := j.nearestBone(p, nil)
			p.Bones = []int{b}
		}
	}
}

// contact is a piece another one touches, and the share of the two that does (see touch).
type contact struct {
	piece int
	share float64
}

// contacts lists what each piece that of reports true for touches, in the pieces' order. It compares only pieces that overlap along the axis the figure is longest on, and each pair once, which keeps a coat of thousands of rings or rivets quick.
func (j *jointed) contacts(of func(i int) bool) [][]contact {
	out := make([][]contact, len(j.pieces))
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	order := make([]int, len(j.pieces))
	wanted := make([]bool, len(j.pieces))
	for i := range j.pieces {
		p := &j.pieces[i]
		order[i], wanted[i] = i, of(i)
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], p.Min[a]), math.Max(hi[a], p.Max[a])
		}
	}
	axis := 0
	for a := range 3 {
		if hi[a]-lo[a] > hi[axis]-lo[axis] {
			axis = a
		}
	}
	slices.SortFunc(order, func(a, b int) int {
		return cmp.Or(cmp.Compare(j.pieces[a].Min[axis], j.pieces[b].Min[axis]), cmp.Compare(a, b))
	})
	tol := contactReach * j.height
	for x, a := range order {
		p := &j.pieces[a]
		for _, b := range order[x+1:] {
			q := &j.pieces[b]
			if q.Min[axis] > p.Max[axis]+tol {
				break
			}
			if !wanted[a] && !wanted[b] {
				continue
			}
			t := j.touch(p, q, tol)
			if t == 0 {
				continue
			}
			if wanted[a] {
				out[a] = append(out[a], contact{b, t})
			}
			if wanted[b] {
				out[b] = append(out[b], contact{a, t})
			}
		}
	}
	for i := range out {
		slices.SortFunc(out[i], func(a, b contact) int { return cmp.Compare(a.piece, b.piece) })
	}
	return out
}

// nearestBone is the bone, of those in set when it is given, whose segment p's vertices lie nearest to on average, and whether p's middle lies beside the middle part of it.
func (j *jointed) nearestBone(p *Piece, set []int) (int, bool) {
	best, bd := 0, math.Inf(1)
	for b, bn := range j.bones {
		if set != nil && !slices.Contains(set, b) || set == nil && j.girdle[b] {
			continue
		}
		sum := 0.0
		for _, w := range p.verts {
			sum += segmentDist(j.pos[w], bn.Head, bn.Tail)
		}
		if sum < bd {
			best, bd = b, sum
		}
	}
	bn := j.bones[best]
	d := sub(bn.Tail, bn.Head)
	t := dot(sub(p.Center, bn.Head), d) / math.Max(dot(d, d), 1e-18)
	return best, t > 0.15 && t < 0.85
}

// touch is the share of p's vertices, or of q's when that is larger, that lie in the other piece or within tol of it, of at most a few dozen tried of each.
func (j *jointed) touch(p, q *Piece, tol float64) float64 {
	for a := range 3 {
		if p.Min[a] > q.Max[a]+tol || q.Min[a] > p.Max[a]+tol {
			return 0
		}
	}
	part := func(p, q *Piece) float64 {
		const most = 48
		step := max(1, len(p.verts)/most)
		n, on := 0, 0
		for i := 0; i < len(p.verts); i += step {
			n++
			v := j.pos[p.verts[i]]
			if j.inside(q, v) || j.onSurface(q, v, tol) {
				on++
			}
		}
		return float64(on) / float64(n)
	}
	return math.Max(part(p, q), part(q, p))
}

// meeting is the middle of where p and q touch: of the vertices of each that lie in the other or within tol of it.
func (j *jointed) meeting(p, q *Piece, tol float64) ([3]float64, bool) {
	var mean [3]float64
	for a := range 3 {
		if p.Min[a] > q.Max[a]+tol || q.Min[a] > p.Max[a]+tol {
			return mean, false
		}
	}
	n := 0
	for _, pq := range [2][2]*Piece{{p, q}, {q, p}} {
		for _, w := range pq[0].verts {
			if v := j.pos[w]; j.inside(pq[1], v) || j.onSurface(pq[1], v, tol) {
				mean = add(mean, v)
				n++
			}
		}
	}
	return scale(mean, 1/float64(max(n, 1))), n > 0
}

// onSurface reports whether v lies within tol of a triangle of q.
func (j *jointed) onSurface(q *Piece, v [3]float64, tol float64) bool {
	for a := range 3 {
		if v[a] < q.Min[a]-tol || v[a] > q.Max[a]+tol {
			return false
		}
	}
	// The box round a triangle is no farther than the triangle, but for rounding.
	most := tol * tol * (1 + 1e-9)
	for _, t := range q.tris {
		if boxGap(v, &j.pos[t[0]], &j.pos[t[1]], &j.pos[t[2]]) > most {
			continue
		}
		if triangleDist(v, j.pos[t[0]], j.pos[t[1]], j.pos[t[2]]) <= tol {
			return true
		}
	}
	return false
}

// triangleDist is the distance from p to the triangle abc.
func triangleDist(p, a, b, c [3]float64) float64 {
	n := cross(sub(b, a), sub(c, a))
	if l := length(n); l > 0 {
		n = scale(n, 1/l)
		if dot(cross(sub(b, a), sub(p, a)), n) >= 0 && dot(cross(sub(c, b), sub(p, b)), n) >= 0 && dot(cross(sub(a, c), sub(p, c)), n) >= 0 {
			return math.Abs(dot(sub(p, a), n))
		}
	}
	return min(segmentDist(p, a, b), segmentDist(p, b, c), segmentDist(p, c, a))
}

// snap returns where the joints at the bones' heads really are, by bone: the middle of the ball nearest each, when that ball is nearest to no other joint, holds no bone of its own and has the limb through it. A lamp on the chest or a bolt on the side of an elbow is a ball too, but the limb runs past it.
func (j *jointed) snap() map[int][3]float64 {
	type pair struct {
		b, p int
		d    float64
	}
	var pairs []pair
	for i := range j.pieces {
		p := &j.pieces[i]
		if !p.Ball {
			continue
		}
		holds := slices.ContainsFunc(j.share[i], func(s float64) bool { return s >= containShare })
		for b, bn := range j.bones {
			if bn.Parent < 0 || j.girdle[b] || j.side[b] == sideNone && len(j.children[b]) > 0 && j.side[j.children[b][0]] != sideNone {
				continue
			}
			if holds && !j.joins(i, b) {
				continue
			}
			up := j.bones[bn.Parent]
			if min(segmentDist(p.Center, bn.Head, bn.Tail), segmentDist(p.Center, up.Head, up.Tail)) > p.Radius {
				continue
			}
			if d := length(sub(bn.Head, p.Center)); d <= snapReach*j.height {
				pairs = append(pairs, pair{b, i, d})
			}
		}
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(a.d, b.d), cmp.Compare(a.b, b.b), cmp.Compare(a.p, b.p))
	})
	out := map[int][3]float64{}
	used := map[int]bool{}
	for _, pr := range pairs {
		if _, done := out[pr.b]; !done && !used[pr.p] {
			out[pr.b], used[pr.p] = j.pieces[pr.p].Center, true
		}
	}
	// A plate over the shoulder hides how high the arm hangs, and a heel where a pointed foot turns: the ball the limb's solid starts or ends on shows it, or the place where it meets a link about as wide every way.
	for b, bn := range j.bones {
		if _, done := out[b]; done || bn.Parent < 0 {
			continue
		}
		limb, far := b, bn.Tail
		if !j.girdle[bn.Parent] {
			if limb, far = bn.Parent, j.bones[bn.Parent].Head; !slices.Contains(nameWords(bn.Name), "foot") {
				continue
			}
		}
		// The limb's solid is the one round its far half: a shoulder plate may hold more of the whole.
		own, most := -1, 0
		for i := range j.pieces {
			if j.share[i][limb] == 0 {
				continue
			}
			in := 0
			for k := range 8 {
				if j.inside(&j.pieces[i], lerp(far, bn.Head, (float64(k)+0.5)/16)) {
					in++
				}
			}
			if in > most {
				own, most = i, in
			}
		}
		if own < 0 {
			continue
		}
		short := !j.inside(&j.pieces[own], bn.Head)
		// The joint is where the limb's solid ends, not at the elbow or the knee nor halfway.
		long := length(sub(j.pieces[own].Max, j.pieces[own].Min))
		best, near := -1, plateReach*j.height
		var at [3]float64
		for i := range j.pieces {
			p := &j.pieces[i]
			ext := sub(p.Max, p.Min)
			thin, wide := min(ext[0], ext[1], ext[2]), max(ext[0], ext[1], ext[2])
			if i == own || used[i] || slices.Max(j.share[i]) >= containShare || thin < 0.04*j.height || !p.Ball && (!short || thin < 0.8*wide) {
				continue
			}
			c, ok := j.meeting(p, &j.pieces[own], contactReach*j.height)
			if !ok {
				continue
			}
			if p.Ball {
				c = p.Center
			}
			if d := length(sub(bn.Head, c)); d < near && length(sub(far, c)) > 0.6*long {
				best, near, at = i, d, c
			}
		}
		if best >= 0 {
			out[b], used[best] = at, true
			if j.girdle[bn.Parent] && !j.pieces[best].Ball {
				if j.linked == nil {
					j.linked = map[int]bool{}
				}
				j.linked[b] = true
			}
		}
	}
	return out
}

// joins reports whether the ball i sits between the pieces that hold bone b and its parent, both of which end in it. A ball as thick as half a short foot holds that bone too, as a round hand does, but only the ball is a joint.
func (j *jointed) joins(i, b int) bool {
	p := &j.pieces[i]
	for _, o := range [2]int{j.ownerBut(b, i), j.ownerBut(j.bones[b].Parent, i)} {
		if o < 0 || !j.endsIn(&j.pieces[o], p) {
			return false
		}
	}
	return true
}

// endsIn reports whether the segment q reaches the middle of the ball p, with a closed end or with an open one that the ball hides.
func (j *jointed) endsIn(q, p *Piece) bool {
	near := 0.35 * p.Radius
	if j.inside(q, p.Center) || j.onSurface(q, p.Center, near) {
		return true
	}
	var mean [3]float64
	n := 0
	for _, v := range q.rim {
		if at := j.pos[v]; length(sub(at, p.Center)) <= 1.05*p.Radius {
			mean = add(mean, at)
			n++
		}
	}
	return n >= 3 && length(sub(scale(mean, 1/float64(n)), p.Center)) <= near
}

// weigh gives the pieces' vertices their weights: a piece of one bone follows it wholly, and one of several blends among them alone, about each joint over about its own width, or inside the ball that covers the joint, so the limb either side stays straight. skip marks vertices that keep the weights they have.
func (j *jointed) weigh(infl []Influence, skip func(v int32) bool) {
	for i := range j.pieces {
		p := &j.pieces[i]
		if len(p.Bones) == 1 {
			for _, v := range p.Vertices {
				if !skip(v) {
					infl[v] = Influence{Joints: [4]uint16{uint16(p.Bones[0])}, Weights: [4]float32{1}}
				}
			}
			continue
		}
		type bend struct {
			up, low int
			at, dir [3]float64
			half    float64
			// beside are the bones that hang from the same one in the piece, as the other thigh does.
			beside []int
		}
		var bends []bend
		for _, b := range p.Bones {
			up := j.bones[b].Parent
			if up < 0 || !slices.Contains(p.Bones, up) {
				continue
			}
			bn, pn := j.bones[b], j.bones[up]
			wide := j.width(p, bn.Head, j.axisAt(b))
			bd := bend{up: up, low: b, at: bn.Head, dir: j.axisAt(b), half: 0.5 * min(length(sub(bn.Tail, bn.Head)), length(sub(pn.Tail, pn.Head)), 1.5*wide)}
			for k := range j.pieces {
				if q := &j.pieces[k]; q.Ball && k != i && length(sub(q.Center, bn.Head)) < 0.3*q.Radius && wide <= 1.05*q.Radius {
					bd.half = 0.7 * q.Radius
				}
			}
			for _, c := range j.children[up] {
				if c != b && slices.Contains(p.Bones, c) {
					bd.beside = append(bd.beside, c)
				}
			}
			bends = append(bends, bd)
		}
		dist := func(q [3]float64, b int) float64 { return segmentDist(q, j.bones[b].Head, j.bones[b].Tail) }
		for _, v := range p.Vertices {
			if skip(v) {
				continue
			}
			at := j.pos[j.weld[v]]
			// The bones run from the root to the tips, so each takes its share of what its parent was left.
			w := weights{uint16(p.Bones[0]): 1}
			for _, bd := range bends {
				s := smoothstep(-bd.half, bd.half, dot(sub(at, bd.at), bd.dir))
				for _, c := range bd.beside {
					s *= smoothstep(-bd.half, bd.half, dist(at, c)-dist(at, bd.low))
				}
				whole := w[uint16(bd.up)]
				w[uint16(bd.up)], w[uint16(bd.low)] = whole*(1-s), whole*s
			}
			infl[v] = w.influence()
		}
	}
}

// Pieces splits m into its connected solids and, when they part it at most of its limbs' joints, gives each its Bones among bones, any skeleton whose names tell left from right; jointed reports that they do.
func Pieces(m Mesh, bones []Bone) (pieces []Piece, jointed bool) {
	pm := splitPieces(m)
	if len(bones) > 0 && pm.parted() {
		if j := matchPieces(pm, bones); j.cut {
			j.bind()
			return pm.pieces, true
		}
	}
	return pm.pieces, false
}
