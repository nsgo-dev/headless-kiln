package autorig

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// legLandmarks returns the landmarks the hexapod (legs 6) or spider (legs 8) template reports, in report order: the body from the head's tip back to the abdomen's, then each pair of legs from the front back, left before right, each from the hip out, the pairs numbered from 1 at the front.
func legLandmarks(legs int) []string {
	out := []string{"headTip", "neck", "waist", "abdomenTip"}
	for k := 1; k <= legs/2; k++ {
		for s := range 2 {
			x := sideName(s)
			out = append(out, fmt.Sprintf("hip%d%s", k, x), fmt.Sprintf("knee%d%s", k, x), fmt.Sprintf("ankle%d%s", k, x), fmt.Sprintf("tip%d%s", k, x))
		}
	}
	return out
}

// legBones returns the bones the hexapod (legs 6) or spider (legs 8) template fits: the Thorax, the root, from the waist to the neck, the Head on to the head's tip and the Abdomen from the waist back to its tip, and each leg's three segments, the upper leg (femur) from the hip to the knee, the lower leg (tibia) to the ankle and the foot (tarsus) to the tip, named Left1UpperLeg to Right4Foot by side and pair, the pairs from the front.
func legBones(legs int) []BoneSpec {
	out := []BoneSpec{
		{"Thorax", "", "waist", "neck", regionTorso},
		{"Head", "Thorax", "neck", "headTip", regionTorso},
		{"Abdomen", "Thorax", "waist", "abdomenTip", regionTorso},
	}
	for k := 1; k <= legs/2; k++ {
		for s := range 2 {
			x, side := sideName(s), fmt.Sprintf("%s%d", [2]string{"Left", "Right"}[s], k)
			out = append(out,
				BoneSpec{side + "UpperLeg", "Thorax", fmt.Sprintf("hip%d%s", k, x), fmt.Sprintf("knee%d%s", k, x), regionTorso},
				BoneSpec{side + "LowerLeg", side + "UpperLeg", fmt.Sprintf("knee%d%s", k, x), fmt.Sprintf("ankle%d%s", k, x), regionTorso},
				BoneSpec{side + "Foot", side + "LowerLeg", fmt.Sprintf("ankle%d%s", k, x), fmt.Sprintf("tip%d%s", k, x), regionTorso},
			)
		}
	}
	return out
}

// fitLegged places the landmarks of a creature on legs legs, six or eight, splayed from its body. The appendages off the body's core (see splitCore) that reach the ground are the legs, the longest legs of them when the rest are under half as long; half must leave the body on each side, and they pair up from the front by where they leave it. The body's medial path runs, off the legs, from its rearmost to its foremost voxel at least a quarter as deep as its deepest, so spikes, fangs and antennae do not end it: the waist is the narrowest point between the abdomen's deepest point, in the first 60% of the way to the point over the legs' mean, and that point, and the neck the narrowest between there and the head's deepest point, in the last 40% of the way on to the head's tip, each where the body is at most 80% as deep as on both sides; else the waist is over the rearmost hip and the neck halfway from over the legs to the head's tip. Each leg's hip is inside the body 30% of the way from where the leg leaves it to the nearest point of the body's path, its knee at its sharpest bend, the point of its path farthest from the line from the hip to the tip between 15% and 75% of the way, its ankle the same between the knee and the tip, and its tip the leg's voxel farthest through it from the body.
func (c *creatureFitter) fitLegged(legs int) error {
	g := c.g
	groundJ := c.j0 + max(1, c.frac(0.05))
	_, parts := c.splitCore(legsCoreShare, 0.1, groundJ)
	var found []*limbPart
	for _, p := range parts {
		if p.minJ <= groundJ {
			c.trace(p, p.tip)
			found = append(found, p)
		}
	}
	name := map[int]string{6: "hexapod", 8: "spider"}[legs]
	if len(found) < legs {
		return fmt.Errorf("autorig: found %d legs reaching the ground, but a %s stands on %d; check the mesh stands along +Y with its legs apart, or pick the template for its number of legs", len(found), name, legs)
	}
	if len(found) > legs {
		slices.SortStableFunc(found, func(a, b *limbPart) int {
			la, lb := a.arc[len(a.arc)-1], b.arc[len(b.arc)-1]
			switch {
			case la > lb:
				return -1
			case la < lb:
				return 1
			}
			return 0
		})
		reach := func(p *limbPart) float64 { return p.arc[len(p.arc)-1] }
		if reach(found[legs]) >= 0.5*reach(found[legs-1]) {
			return fmt.Errorf("autorig: found %d legs reaching the ground, but a %s stands on %d; pick the template for its number of legs", len(found), name, legs)
		}
		c.warn(Estimated, fmt.Sprintf("found %d parts reaching the ground, so the %d longest were taken as the legs and the shorter rest left to the body", len(found), legs))
		found = found[:legs]
	}

	// The body's medial path, off the legs, from its rear to its front.
	off := slices.Clone(c.body)
	for _, p := range found {
		for _, v := range p.vox {
			off[v] = false
		}
	}
	core := -1
	for v, on := range off {
		if on && (core < 0 || c.dt[v] > c.dt[core]) {
			core = v
		}
	}
	if core < 0 {
		return errors.New("autorig: the body is all legs")
	}
	// The ends: the foremost and the rearmost voxels reached from the core at least a quarter as deep as it, so a spike, a fang or an antenna is not taken for one, the one nearest the core's middle among equals.
	coreI, _, _ := g.coords(core)
	geo := g.geodesic(off, []seed{{core, 0}}, nil, nil)
	front, rear := -1, -1
	better := func(v, than int, dir int) bool {
		if than < 0 {
			return true
		}
		i, _, k := g.coords(v)
		ti, _, tk := g.coords(than)
		return dir*k > dir*tk || (k == tk && abs(i-coreI) < abs(ti-coreI))
	}
	for v, on := range off {
		if !on || math.IsInf(geo[v], 1) || c.dt[v] < math.Max(2, 0.25*c.dt[core]) {
			continue
		}
		if better(v, front, 1) {
			front = v
		}
		if better(v, rear, -1) {
			rear = v
		}
	}
	var path [][3]float64
	var depth []float64
	if front >= 0 && rear >= 0 {
		path, depth = c.medialPathIn(off, rear, front, cubeCost(c.dt[core]))
	}
	if len(path) < 6 {
		return errors.New("autorig: found no body running front to back between the legs; check the mesh faces +Z with its legs along -Y, or set the waist, neck, headTip and abdomenTip landmarks")
	}
	arc := arcLengths(path)
	last := len(path) - 1
	total := arc[last]
	midX := 0.0
	for _, p := range path {
		midX += p[0]
	}
	midX /= float64(len(path))

	// Pair the legs up: each side's from the front back.
	var sides [2][]*limbPart
	meanZ, minZ := 0.0, math.Inf(1)
	for _, p := range found {
		s := 0
		if p.contact[0] < midX {
			s = 1
		}
		sides[s] = append(sides[s], p)
		meanZ += p.contact[2] / float64(legs)
		minZ = math.Min(minZ, p.contact[2])
	}
	if len(sides[0]) != legs/2 || len(sides[1]) != legs/2 {
		return fmt.Errorf("autorig: found %d legs on the left and %d on the right, but a %s has %d on each side; check the mesh faces +Z", len(sides[0]), len(sides[1]), name, legs/2)
	}
	for s := range 2 {
		slices.SortStableFunc(sides[s], func(a, b *limbPart) int {
			switch {
			case a.contact[2] > b.contact[2]:
				return -1
			case a.contact[2] < b.contact[2]:
				return 1
			}
			return 0
		})
	}

	// over is the last point of the path, from the head back, no farther forward than z.
	over := func(z float64) int {
		for i := last; i >= 0; i-- {
			if path[i][2] <= z {
				return i
			}
		}
		return 0
	}
	// narrowest returns the narrowest point strictly between path points i and j, -1 when it is not at most 80% as deep as both.
	narrowest := func(i, j int) int {
		best := -1
		for k := min(i, j) + 1; k < max(i, j); k++ {
			if best < 0 || depth[k] < depth[best] {
				best = k
			}
		}
		if best < 0 || depth[best] > 0.8*math.Min(depth[i], depth[j]) {
			return -1
		}
		return best
	}
	deepestIn := func(i, j int) int {
		best := -1
		for k := i; k <= j; k++ {
			if best < 0 || depth[k] > depth[best] {
				best = k
			}
		}
		return best
	}
	mid := over(meanZ)
	waist, neck := -1, -1
	if mid > 1 {
		waist = narrowest(deepestIn(0, indexAt(arc, 0.6*arc[mid])), mid)
	}
	if mid < last-1 {
		neck = narrowest(mid, deepestIn(indexAt(arc, arc[mid]+0.6*(total-arc[mid])), last))
	}
	waistSrc, neckSrc := Detected, Detected
	if waist < 0 {
		waist, waistSrc = over(minZ), Estimated
		c.warn(Estimated, "the body does not narrow between the thorax and the abdomen, so the waist was placed over the rearmost hip; set the waist landmark to place it", "waist")
	}
	if neck < 0 {
		neck, neckSrc = (mid+last)/2, Estimated
		c.warn(Estimated, "the body does not narrow between the thorax and the head, so the neck was placed halfway from over the legs to the head's tip; set the neck landmark to place it", "neck")
	}
	if waist <= 0 || neck >= last || neck <= waist {
		waist, neck = indexAt(arc, 0.4*total), indexAt(arc, 0.8*total)
		waistSrc, neckSrc = Estimated, Estimated
		c.warn(Estimated, "the waist and the neck could not be told apart, so they were placed 40% and 80% of the way from the abdomen's tip to the head's", "waist", "neck")
	}
	c.set("headTip", path[last], Detected)
	c.set("neck", path[neck], neckSrc)
	c.set("waist", path[waist], waistSrc)
	c.set("abdomenTip", path[0], Detected)

	for s := range 2 {
		for k, p := range sides[s] {
			c.placeLeg(s, k+1, p, path)
		}
	}
	return nil
}

// placeLeg places the joints of leg p, pair k on side s, and gives it its region.
func (c *creatureFitter) placeLeg(s, k int, p *limbPart, body [][3]float64) {
	x := sideName(s)
	nearest := body[0]
	for _, b := range body {
		if length(sub(b, p.contact)) < length(sub(nearest, p.contact)) {
			nearest = b
		}
	}
	hip := lerp(p.contact, nearest, 0.3)
	last := len(p.path) - 1
	total := p.arc[last]
	tip := p.path[last]
	sKnee := 0.4 * total
	if i, d := bendAt(p.path, p.arc, 0.15*total, 0.75*total); i >= 0 && d >= 0.05*length(sub(tip, hip)) {
		sKnee = p.arc[i]
	}
	knee := pointAt(p.path, p.arc, sKnee)
	sAnkle := sKnee + 0.6*(total-sKnee)
	if i, d := bendAt(p.path, p.arc, sKnee+0.15*(total-sKnee), sKnee+0.9*(total-sKnee)); i >= 0 && d >= 0.05*length(sub(tip, knee)) {
		sAnkle = p.arc[i]
	}
	c.set(fmt.Sprintf("hip%d%s", k, x), hip, Detected)
	c.set(fmt.Sprintf("knee%d%s", k, x), knee, Detected)
	c.set(fmt.Sprintf("ankle%d%s", k, x), pointAt(p.path, p.arc, sAnkle), Detected)
	c.set(fmt.Sprintf("tip%d%s", k, x), tip, Detected)
	side := fmt.Sprintf("%s%d", [2]string{"Left", "Right"}[s], k)
	c.claim(p, regionLimb+int8(2*(k-1)+s), side+"UpperLeg", side+"LowerLeg", side+"Foot")
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
