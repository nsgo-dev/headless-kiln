package autorig

import "math"

// QuadrupedWingBones are the bones Quadruped adds under Chest for a pair of wings: upper arm, forearm and hand, named as the bird template names a wing's, so kiln clip creature flaps them.
var QuadrupedWingBones = []BoneSpec{
	{"LeftWingUpper", "Chest", "wingRoot.L", "wingElbow.L", regionLimb},
	{"LeftWingLower", "LeftWingUpper", "wingElbow.L", "wingWrist.L", regionLimb},
	{"LeftWingHand", "LeftWingLower", "wingWrist.L", "wingTip.L", regionLimb},
	{"RightWingUpper", "Chest", "wingRoot.R", "wingElbow.R", regionLimb + 1},
	{"RightWingLower", "RightWingUpper", "wingElbow.R", "wingWrist.R", regionLimb + 1},
	{"RightWingHand", "RightWingLower", "wingWrist.R", "wingTip.R", regionLimb + 1},
}

// QuadrupedWingLandmarkNames are the landmarks of a winged quadruped's wings, reported after the others.
var QuadrupedWingLandmarkNames = []string{"wingRoot.L", "wingElbow.L", "wingWrist.L", "wingTip.L", "wingRoot.R", "wingElbow.R", "wingWrist.R", "wingTip.R"}

const (
	// wingCoreShare is the share of the trunk's depth a ball must have to carve out the trunk the wings leave (see splitCore).
	wingCoreShare = 0.35
	// wingReach is the least length of a wing as a share of the way from the hind to the front legs: ears, horns, a crest and saddlebags reach less.
	wingReach = 0.5
	// wingMatch is the least length of the shorter of a pair of wings as a share of the longer's.
	wingMatch = 0.6
)

// findWings finds a pair of wings: of the appendages that leave the trunk above the legs' tops between the hips and the front of the shoulders, the longest on each side, when both are long enough and alike. It takes them off the solid the spine and the legs are looked for in, since a wing swept back reaches past the tail and one held high stands over the shoulders as the back would, and leaves their voxels in q.wing.
func (q *quadFitter) findWings() {
	f := q.fitter
	g := f.g
	mean := func(a, b int) ([3]float64, bool) {
		pa, oka := q.legTopCentre(a)
		pb, okb := q.legTopCentre(b)
		return scale(add(pa, pb), 0.5), oka && okb
	}
	fore, ok1 := mean(legFrontLeft, legFrontRight)
	hind, ok2 := mean(legHindLeft, legHindRight)
	if !ok1 || !ok2 || fore[2]-hind[2] < 6*g.h {
		return
	}
	trunk := fore[2] - hind[2]
	// The trunk with what grows off it but the legs.
	sub := *f
	sub.body = make([]bool, len(f.body))
	for v, on := range f.body {
		sub.body[v] = on && f.legSide[v] == 0
	}
	sub.dt = g.distanceTransform(sub.body)
	c := &creatureFitter{fitter: &sub}
	_, parts := c.splitCore(wingCoreShare, 0.2, -1)
	midX := (fore[0] + hind[0]) / 2
	var wings [2]*limbPart
	for _, p := range parts {
		if p.contact[2] < hind[2]-0.1*trunk || p.contact[2] > fore[2]+0.6*trunk || p.contact[1] < math.Min(fore[1], hind[1]) {
			continue
		}
		s := 0
		if g.center(p.tip)[0] < midX {
			s = 1
		}
		// A crest or a rider on the back reaches over both sides; a wing keeps to its own.
		if sign(s)*(p.contact[0]-midX) < -g.h || p.far[p.tip] < wingReach*trunk {
			continue
		}
		if wings[s] == nil || p.far[p.tip] > wings[s].far[wings[s].tip] {
			wings[s] = p
		}
	}
	l, r := wings[0], wings[1]
	if l == nil || r == nil {
		return
	}
	if a, b := l.far[l.tip], r.far[r.tip]; math.Min(a, b) < wingMatch*math.Max(a, b) {
		return
	}
	q.wings = true
	q.wing = make([]int8, len(f.body))
	for s, p := range wings {
		c.trace(p, p.tip)
		x := sideName(s)
		names := []string{"wingRoot" + x, "wingElbow" + x, "wingWrist" + x, "wingTip" + x}
		total := p.arc[len(p.arc)-1]
		for i, at := range [][3]float64{p.contact, pointAt(p.path, p.arc, 0.36*total), pointAt(p.path, p.arc, 0.68*total), p.path[len(p.path)-1]} {
			f.set(names[i], at, Detected)
		}
		for _, v := range p.vox {
			q.wing[v] = int8(s + 1)
			f.body[v] = false
		}
	}
	f.dt = g.distanceTransform(f.body)
}

// placeWings gives the animal its wing bones when the caller placed both wings by hand and findWings saw none; they then bind as the body does.
func (q *quadFitter) placeWings() {
	if q.wings {
		return
	}
	for _, n := range QuadrupedWingLandmarkNames {
		if _, ok := q.over[n]; !ok {
			return
		}
	}
	for _, n := range QuadrupedWingLandmarkNames {
		q.set(n, [3]float64{}, Override)
	}
	q.wings = true
}
