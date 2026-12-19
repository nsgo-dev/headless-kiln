package autorig

import (
	"errors"
	"fmt"
	"math"
)

// serpentLandmarks returns the landmarks the serpent template reports with segments spine bones, in report order: the nose, the jaw's hinge and chin, the neck, the spine joints from the neck back, the tail's base and its tip. It returns nil for a segment count outside MinSegments to MaxSegments.
func serpentLandmarks(segments int) []string {
	if segments < MinSegments || segments > MaxSegments {
		return nil
	}
	out := []string{"nose", "jaw", "chin", "neck"}
	for k := 1; k < segments; k++ {
		out = append(out, fmt.Sprintf("spine%d", k))
	}
	return append(out, "tailBase", "tailTip")
}

// serpentBones returns the bones the serpent template fits with segments spine bones: Spine1, the root, from the neck back, to SpineN at the tail's base, the Tail on to the tip, and the Head from the neck to the nose with the Jaw under it. It returns nil for a segment count outside MinSegments to MaxSegments.
func serpentBones(segments int) []BoneSpec {
	if segments < MinSegments || segments > MaxSegments {
		return nil
	}
	joint := func(k int) string {
		switch k {
		case 0:
			return "neck"
		case segments:
			return "tailBase"
		}
		return fmt.Sprintf("spine%d", k)
	}
	var out []BoneSpec
	for k := 1; k <= segments; k++ {
		parent := ""
		if k > 1 {
			parent = fmt.Sprintf("Spine%d", k-1)
		}
		out = append(out, BoneSpec{fmt.Sprintf("Spine%d", k), parent, joint(k - 1), joint(k), regionTorso})
	}
	return append(out,
		BoneSpec{"Tail", fmt.Sprintf("Spine%d", segments), "tailBase", "tailTip", regionTorso},
		BoneSpec{"Head", "Spine1", "neck", "nose", regionTorso},
		BoneSpec{"Jaw", "Head", "jaw", "chin", regionTorso},
	)
}

// fitSerpent places a serpent's landmarks along the medial path between the two ends of its body, the two voxels farthest apart through it. The head is the end whose last tenth is the thicker by more than 15%, or else the one farther toward +Z. The neck is the narrowest point between the head's deepest point, in the last quarter of the way, and 35% of the way back from the nose, where it is at most 85% as deep; the tail's base is where the body, from the tail's tip forward, first reaches half its greatest depth, at least one and a half radii from the tip and within 40% of the way. Segments spine joints share the path between the neck and the tail's base evenly. The jaw's hinge and chin sit 30% and 90% of the way from the neck to the nose, lowered by 45% of the head's depth there.
func (c *creatureFitter) fitSerpent(segments int) error {
	g := c.g
	core := -1
	for v, on := range c.body {
		if on && (core < 0 || c.dt[v] > c.dt[core]) {
			core = v
		}
	}
	farthest := func(from int) int {
		d := g.geodesic(c.body, []seed{{from, 0}}, nil, nil)
		best := from
		for v, on := range c.body {
			if on && !math.IsInf(d[v], 1) && d[v] > d[best] {
				best = v
			}
		}
		return best
	}
	a := farthest(core)
	b := farthest(a)
	path, depth := c.medialPath(a, b, cubeCost(c.dt[core]))
	if len(path) < 8 {
		return errors.New("autorig: found no body long enough to run a spine along; raise the resolution")
	}
	arc := arcLengths(path)
	total := arc[len(arc)-1]
	// ends returns the mean depth along the first and the last tenth of the path.
	ends := func() (float64, float64) {
		var s0, s1 float64
		var n0, n1 int
		for i, s := range arc {
			if s <= 0.1*total {
				s0 += depth[i]
				n0++
			}
			if s >= 0.9*total {
				s1 += depth[i]
				n1++
			}
		}
		return s0 / float64(n0), s1 / float64(n1)
	}
	d0, d1 := ends()
	headFirst := d0 > 1.15*d1 || (d1 <= 1.15*d0 && path[0][2] > path[len(path)-1][2])
	if headFirst {
		for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
			path[i], path[j] = path[j], path[i]
			depth[i], depth[j] = depth[j], depth[i]
		}
		arc = arcLengths(path)
	}
	last := len(path) - 1
	// From here on path runs from the tail's tip (0) to the nose (last).
	deepest := 0.0
	for i, s := range arc {
		if s >= 0.1*total && s <= 0.9*total {
			deepest = math.Max(deepest, depth[i])
		}
	}
	skull := -1
	for i := last - 1; i > 0 && arc[i] >= 0.75*total; i-- {
		if skull < 0 || depth[i] > depth[skull] {
			skull = i
		}
	}
	neck := -1
	for i := skull - 1; skull > 0 && i > 0 && arc[i] >= 0.65*total; i-- {
		if neck < 0 || depth[i] < depth[neck] {
			neck = i
		}
	}
	sNeck := 0.0
	if neck > 0 && depth[neck] <= 0.85*depth[skull] {
		sNeck = arc[neck]
		c.set("neck", path[neck], Detected)
	} else {
		head := math.Min(math.Max(2.5*deepest*g.h, 0.04*total), 0.2*total)
		sNeck = total - head
		c.set("neck", pointAt(path, arc, sNeck), Estimated)
		c.warn(Estimated, "the head is not set off from the body by a neck, so the neck was placed two and a half body radii behind the nose; set the neck landmark to place it", "neck")
	}
	sTail := -1.0
	for i, s := range arc {
		if depth[i] >= 0.5*deepest {
			if s >= 1.5*deepest*g.h && s <= 0.4*total {
				sTail = s
			}
			break
		}
	}
	tailSource := Detected
	if sTail < 0 {
		sTail, tailSource = 0.1*total, Estimated
		c.warn(Estimated, "the body does not taper into a tail, so the tail's base was placed a tenth of the way from its tip; set the tailBase landmark to place it", "tailBase")
	}
	if sNeck-sTail < float64(segments)*g.h {
		return fmt.Errorf("autorig: the body between the neck and the tail is too short for %d spine segments at this resolution; lower -segments or raise the resolution", segments)
	}
	c.set("nose", path[last], Detected)
	c.set("tailTip", path[0], Detected)
	c.set("tailBase", pointAt(path, arc, sTail), tailSource)
	for k := 1; k < segments; k++ {
		c.set(fmt.Sprintf("spine%d", k), pointAt(path, arc, sNeck-(sNeck-sTail)*float64(k)/float64(segments)), Detected)
	}
	below := func(s float64) [3]float64 {
		p := pointAt(path, arc, s)
		p[1] -= 0.45 * depth[indexAt(arc, s)] * g.h
		return p
	}
	c.set("jaw", below(sNeck+0.3*(total-sNeck)), Detected)
	c.set("chin", below(sNeck+0.9*(total-sNeck)), Detected)
	return nil
}
