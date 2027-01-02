package furcoat

import (
	"container/heap"
	"math"
)

// The short fur of an animal: its length for the longest side of the furry surface, its strands and tufts, how far they lean and its shells. Its strands differ in brightness, without which they would blur into felt from across a room.
const (
	shortLength = 0.026
	shortCell   = 0.16
	ShortClump  = 0.7
	shortLean   = 1.35
	shortShells = 10
	shortMottle = 0.12
	// shortTriangles is the most its shells have together, and shortLeast the fewest.
	shortTriangles = 36000
	shortLeast     = 4000
	// faceShort is how long it is at the eyes, the nose and the claws as a share of its length, and faceReach how many lengths away it has grown to all of it.
	faceShort = 0.5
	faceReach = 5
	// sag is how much the fur hangs beside the way it flows.
	sag = 0.2
)

// Short is the short fur of an animal whose furry surface is size metres long and whose whole mesh has triangles of them; the coat has no more than that.
func Short(size float64, triangles int) Options {
	l := shortLength * size
	cell := shortCell * l
	return Options{Length: l, Density: 1e-4 / (cell * cell), Clump: ShortClump, Variation: DefaultVariation, Shells: shortShells, Mottle: shortMottle, Triangles: min(max(triangles, shortLeast), shortTriangles)}
}

// flow is the way fur grows at each vertex of c, as an animal's does: away from its nose, which is near from, over the head and along the body to the tip of the tail and the ends of the legs. Pieces that do not touch go on from where they come nearest to the rest.
func (c *coarse) flow(from [3]float64) [][3]float64 {
	near := c.neighbours()
	n := len(c.pos)
	far := make([]float64, n)
	// gap is how far a vertex not reached yet is from those that are, and over the way to it from the nose.
	gap, over := make([]float64, n), make([]float64, n)
	for i, p := range c.pos {
		far[i], gap[i] = math.Inf(1), norm(sub(p, from))
		over[i] = gap[i]
	}
	for {
		start := -1
		for i := range far {
			if math.IsInf(far[i], 1) && (start < 0 || gap[i] < gap[start]) {
				start = i
			}
		}
		if start < 0 {
			break
		}
		far[start] = over[start]
		q := &nearest{{over[start], start}}
		var got []int
		for q.Len() > 0 {
			at := heap.Pop(q).(reached)
			if at.far > far[at.v] {
				continue
			}
			got = append(got, at.v)
			for _, j := range near[at.v] {
				if d := at.far + norm(sub(c.pos[j], c.pos[at.v])); d < far[j]-1e-12 {
					far[j] = d
					heap.Push(q, reached{d, int(j)})
				}
			}
		}
		for i, p := range c.pos {
			if !math.IsInf(far[i], 1) {
				continue
			}
			for _, j := range got {
				if d := norm(sub(p, c.pos[j])); d < gap[i] {
					gap[i], over[i] = d, far[j]+d
				}
			}
		}
	}
	way := make([][3]float64, n)
	for t := 0; t < len(c.idx); t += 3 {
		v := c.idx[t : t+3]
		a := cross(sub(c.pos[v[1]], c.pos[v[0]]), sub(c.pos[v[2]], c.pos[v[0]]))
		if norm(a) < 1e-20 {
			continue
		}
		// The gradient of the distance over the triangle, times its area.
		var g [3]float64
		for k := range 3 {
			g = add(g, scale(cross(unit(a), sub(c.pos[v[(k+2)%3]], c.pos[v[(k+1)%3]])), far[v[k]]))
		}
		for _, i := range v {
			way[i] = add(way[i], g)
		}
	}
	lay := func(i int, v [3]float64) [3]float64 {
		v = sub(v, scale(c.nrm[i], dot(v, c.nrm[i])))
		if norm(v) < 1e-12 {
			return [3]float64{}
		}
		return unit(v)
	}
	for i := range way {
		way[i] = lay(i, way[i])
	}
	// The ways round a leg meet behind it; the average of the neighbours makes them one.
	for range 12 {
		next := make([][3]float64, n)
		for i, v := range way {
			for _, j := range near[i] {
				v = add(v, way[j])
			}
			next[i] = lay(i, v)
		}
		way = next
	}
	return way
}

// reached is a vertex and how far from the nose it is, and nearest a heap of them.
type reached struct {
	far float64
	v   int
}

type nearest []reached

func (q nearest) Len() int { return len(q) }
func (q nearest) Less(i, j int) bool {
	return q[i].far < q[j].far || q[i].far == q[j].far && q[i].v < q[j].v
}
func (q nearest) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *nearest) Push(x any)   { *q = append(*q, x.(reached)) }
func (q *nearest) Pop() any {
	old := *q
	x := old[len(old)-1]
	*q = old[:len(old)-1]
	return x
}
