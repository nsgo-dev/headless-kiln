package scenelay

import "math"

// soundStep is how many nodes apart a body is measured first, and manyParts how many parts a trunk has before its distance is worth saving.
const (
	soundStep = 4
	manyParts = 40
)

// sound is the distance to solid, which fills about the box from lo to hi, at every node: measured at the nodes within a few cells of its surface, and carried between ones soundStep apart where those show that it is further off.
func (l *lattice) sound(solid Solid, lo, hi Vec) []float32 {
	out := make([]float32, l.size())
	var c [3]int
	for k := range 3 {
		c[k] = (l.n[k]-2)/soundStep + 2
	}
	coarse := lattice{org: l.org, cell: soundStep * l.cell, n: c}
	far := coarse.fill(func(_ int, p Vec) float64 { return solid(p) })
	// Over a coarse cell the distance strays from what its corners say by less than its diagonal.
	reach := math.Sqrt(3)*coarse.cell + 2*l.cell
	l.each(func(i, x, y, z int) {
		at := [3]int{x, y, z}
		var n [3]int
		var w [3]float64
		for k := range 3 {
			n[k] = at[k] / soundStep
			w[k] = float64(at[k]%soundStep) / soundStep
		}
		d := 0.0
		for m := range 8 {
			b := [3]int{m & 1, m >> 1 & 1, m >> 2}
			v := 1.0
			for k := range 3 {
				if b[k] == 1 {
					v *= w[k]
				} else {
					v *= 1 - w[k]
				}
			}
			if v > 0 {
				d += v * float64(far[coarse.at(n[0]+b[0], n[1]+b[1], n[2]+b[2])])
			}
		}
		if p := l.node(x, y, z); math.Abs(d) < reach && boxDist(p, lo, hi) < 2*reach {
			d = solid(p)
		}
		out[i] = float32(d)
	})
	return out
}

// heights is how far every node lies over a solid whose distance at each is d, as skin.height measures it, but by the slope and the foot that d itself gives: for a body of many parts, whose distance is dear.
func (l *lattice) heights(d []float32, reach float64) []float32 {
	out := make([]float32, len(d))
	l.each(func(i, x, y, z int) {
		v := float64(d[i])
		far := 4 * reach
		if math.Abs(v) >= far {
			out[i] = d[i]
			return
		}
		g := l.slope(d, x, y, z)
		n := max(norm(g), .5)
		h := v / n
		h += l.linear(d, sub(l.node(x, y, z), mul(g, h/n))) / n
		out[i] = float32(v + (h-v)*clamp01((far-math.Abs(v))/reach))
	})
	return out
}

// linear is the field a at p, straight between the nodes about it and clamped to them.
func (l *lattice) linear(a []float32, p Vec) float64 {
	var at [3]int
	var w [3]float64
	for k := range 3 {
		t := min(max((p[k]-l.org[k])/l.cell, 0), float64(l.n[k])-1.0001)
		at[k] = int(t)
		w[k] = t - float64(at[k])
	}
	i, dy, dz := l.at(at[0], at[1], at[2]), l.n[0], l.n[0]*l.n[1]
	row := func(i int) float64 { return float64(a[i]) + (float64(a[i+1])-float64(a[i]))*w[0] }
	face := func(i int) float64 { return row(i) + (row(i+dy)-row(i))*w[1] }
	return face(i) + (face(i+dz)-face(i))*w[2]
}
