package sceneclothproxy

import (
	"cmp"
	"container/heap"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// clothTetherSlack is how far past its rest distance a tether lets a free particle get from its pin, as a share of that distance: a hanging sheet stretches at most this much, and a sheet pinned at both ends can still sag a little between them. A tearing sheet may stretch as far as its tear threshold instead, so its springs can still break.
const clothTetherSlack = 0.02

// clothTether is a long-range attachment (Kim, Chentanez and Müller-Fischer, "Long Range Attachments - A Method to Simulate Inextensible Clothing in Computer Games", SCA 2012): free particle p may get no farther than length from pinned particle pin.
type clothTether struct {
	p, pin int
	length float64
}

// clothTetherGroups is how many groups of pins, each a set of pinned particles joined by edges, a free particle is tethered to at most: its nearest pin in each of the nearest ones. A tether to one pin alone would let a sheet pinned at two corners hang each half from its own corner and pull the two halves apart down the middle.
const clothTetherGroups = 4

// clothTetherDetour is the most a shortest path along a grid's edges and diagonals runs longer than the straight line between its ends, 1/cos(22.5°); on a flat sheet a path longer than that goes round a tear.
const clothTetherDetour = 1.0824

// buildClothTethers ties every free particle that a path of structural and shear edges joins to a pin to the nearest pin of each of its clothTetherGroups nearest pin groups, at their rest distance plus the share slack of it. Kiln's PBD stiffness removes a fixed share of each edge's error per substep, so without tethers the rows near a pin, which hold up every row beyond them, stretch more the more rows there are.
//
// The rest distance is the shortest path along the edges, which is never shorter than the cloth between the two, so a tether never pulls a curved mesh tighter than it was modelled. On a flat sheet, whose rest positions flat gives (nil for any other mesh), that path runs up to 8% longer than the straight line, which would let the sheet stretch that much more in some directions than in others, so there the distance is the straight line to the group's nearest pin, scaled by shrink as the edges are, unless the path detours round a tear.
func buildClothTethers(flat [][3]float64, shrink, slack float64, constraints []clothConstraint, pinned []bool) []clothTether {
	if !slices.Contains(pinned, true) {
		return nil
	}
	n := len(pinned)
	type edge struct {
		to int
		l  float64
	}
	adj := make([][]edge, n)
	for _, c := range constraints {
		if c.kind == clothConstraintStructural || c.kind == clothConstraintShear {
			adj[c.a] = append(adj[c.a], edge{c.b, c.restLength})
			adj[c.b] = append(adj[c.b], edge{c.a, c.restLength})
		}
	}
	// Pin groups in order of their lowest particle.
	var groups [][]int
	group := make([]int, n)
	for i := range group {
		group[i] = -1
	}
	for i := range n {
		if !pinned[i] || group[i] >= 0 {
			continue
		}
		g := len(groups)
		group[i] = g
		members := []int{i}
		for k := 0; k < len(members); k++ {
			for _, e := range adj[members[k]] {
				if pinned[e.to] && group[e.to] < 0 {
					group[e.to] = g
					members = append(members, e.to)
				}
			}
		}
		slices.Sort(members)
		groups = append(groups, members)
	}
	// near[i] holds particle i's nearest pins, one per group, closest first.
	near := make([][]clothTether, n)
	dist := make([]float64, n)
	src := make([]int, n)
	for _, members := range groups {
		// Dijkstra from the group's pins; ties go to the lower pin index so the tethers are the same on every run.
		for i := range n {
			dist[i], src[i] = math.Inf(1), -1
		}
		q := &clothPinQueue{}
		for _, p := range members {
			dist[p], src[p] = 0, p
			heap.Push(q, clothPinItem{p: p, d: 0, src: p})
		}
		for q.Len() > 0 {
			it := heap.Pop(q).(clothPinItem)
			if it.d != dist[it.p] || it.src != src[it.p] {
				continue
			}
			for _, e := range adj[it.p] {
				nd := it.d + e.l
				if nd < dist[e.to] || (nd == dist[e.to] && it.src < src[e.to]) {
					dist[e.to], src[e.to] = nd, it.src
					heap.Push(q, clothPinItem{p: e.to, d: nd, src: it.src})
				}
			}
		}
		for i := range n {
			if pinned[i] || src[i] < 0 {
				continue
			}
			t := clothTether{p: i, pin: src[i], length: dist[i]}
			if flat != nil {
				pin, line := -1, math.Inf(1)
				for _, p := range members {
					d := scenecore3.Sub3(flat[i], flat[p])
					if l := math.Sqrt(scenecore3.Dot3(d, d)) * shrink; l < line {
						pin, line = p, l
					}
				}
				if t.length <= line*clothTetherDetour {
					t.pin, t.length = pin, line
				}
			}
			k, _ := slices.BinarySearchFunc(near[i], t, func(a, b clothTether) int {
				if a.length != b.length {
					return cmp.Compare(a.length, b.length)
				}
				return a.pin - b.pin
			})
			if k < clothTetherGroups {
				near[i] = slices.Insert(near[i], k, t)
				if len(near[i]) > clothTetherGroups {
					near[i] = near[i][:clothTetherGroups]
				}
			}
		}
	}
	var out []clothTether
	for _, ts := range near {
		for _, t := range ts {
			t.length *= 1 + slack
			out = append(out, t)
		}
	}
	return out
}

// projectClothTethers pulls every free particle farther than its tether's length from its pin back onto that sphere; the pin does not move.
func projectClothTethers(pos [][3]float64, tethers []clothTether) {
	for _, t := range tethers {
		d := scenecore3.Sub3(pos[t.p], pos[t.pin])
		l := math.Sqrt(scenecore3.Dot3(d, d))
		if l <= t.length {
			continue
		}
		s := t.length / l
		pos[t.p] = [3]float64{pos[t.pin][0] + d[0]*s, pos[t.pin][1] + d[1]*s, pos[t.pin][2] + d[2]*s}
	}
}

type clothPinItem struct {
	p   int
	d   float64
	src int
}

// clothPinQueue is a min-heap on distance, then particle index, so equal paths pop in a fixed order.
type clothPinQueue []clothPinItem

func (q clothPinQueue) Len() int { return len(q) }
func (q clothPinQueue) Less(i, j int) bool {
	if q[i].d != q[j].d {
		return q[i].d < q[j].d
	}
	return q[i].p < q[j].p
}
func (q clothPinQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *clothPinQueue) Push(x any)   { *q = append(*q, x.(clothPinItem)) }
func (q *clothPinQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}
