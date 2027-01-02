package autorig

import (
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// A bone's weight falls with how much farther it is than the nearest bone: it weighs (1 + (d - nearest)/s)^-4, with s the nearest distance but at most falloffShare of the body's height, or quadFalloffShare of a quadruped's, whose flank and shoulder lie so deep over the bones that the narrower band folds them along an edge. Near a limb's bones, where s is the nearest distance, a bone weighs half as much as the nearest at 1.19 times its distance and under 5% at twice it, so two bones share a joint over about the limb's thickness; far out on a part such as an ear or a tail, a bone a few centimetres farther than the nearest weighs next to nothing, rather than every bone weighing alike because all are far.
const (
	falloffShare     = 0.03
	quadFalloffShare = 0.08
)

// minWeight is the share below which an influence is dropped and the rest renormalised.
const minWeight = 0.02

// regionCost is how much more a step of a bone's geodesic distance costs in a body region other than the bone's own: a creature's limb's bones reach the body and other limbs, and the body's bones a limb, only a quarter as far, as an arm's do; an arm's bones reach the torso, and the torso's bones the arms, only a quarter as far, so the shoulder joint inside the torso does not pull on the torso's side below it, and the same holds between the head and the neck, so the whole face turns with the head; a shoulder bone, between the chest and an arm, reaches into both as their own bones do (and, through bindWeights' armpit, not down the torso's side); legs and torso reach into each other half as far, which leaves the outer hip, above the crotch, to both the hips and the thigh.
func regionCost(own, at int8) float64 {
	switch {
	case at == own || at == regionNone:
		return 1
	case own == regionShoulder && at != regionHead:
		return 1
	case own == regionArmL || own == regionArmR || at == regionArmL || at == regionArmR, own == regionHead || at == regionHead, own >= regionLimb || at >= regionLimb:
		return 4
	default:
		return 2
	}
}

// bindWeights weights every vertex of m to bones by geodesic voxel binding: Dijkstra through the solid from the voxels each bone passes through, each step costing more in a body region other than the bone's own (regionCost, with region the region of every voxel and owners every bone's), gives every voxel its distance to the bone, a vertex extends that by its straight-line distance to the nearest centres of the eight voxels around it, and the four nearest bones share the vertex by how much farther each is than the nearest, falloff being the most s may be of the height (see falloffShare). Vertices on parts no bone passes through use straight-line distances to the bones' segments instead; fallback counts them. Below armpit, the shoulder bones reach only a quarter as far, so they take the top of the shoulder and not the side of the torso below it. Vertices pinned to a bone (pinned at or above 0; nil pins none) are left for pin.
func bindWeights(g *grid, m Mesh, bones []Bone, region []int8, owners []int8, height, armpit, falloff float64, pinned []int) (out []Influence, fallback int) {
	nb := len(bones)
	dist := make([][]float64, nb)
	solid := g.ways(g.solid)
	costs := map[int8][]float64{}
	for _, own := range owners {
		if costs[own] != nil {
			continue
		}
		c := make([]float64, len(solid.at))
		for i, v := range solid.at {
			c[i] = regionCost(own, region[v])
			if own == regionShoulder && g.center(int(v))[1] < armpit {
				c[i] = 4
			}
		}
		costs[own] = c
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	for b := range bones {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			d := solid.search(boneSeeds(g, bones[b]), costs[owners[b]], -1)
			dv := make([]float64, len(m.Positions))
			for v, p := range m.Positions {
				if pinned != nil && pinned[v] >= 0 {
					continue
				}
				dv[v] = vertexDist(solid, d, p)
			}
			dist[b] = dv
		})
	}
	wg.Wait()
	out = make([]Influence, len(m.Positions))
	ds := make([]float64, nb)
	floor := g.h / 4
	for v, p := range m.Positions {
		if pinned != nil && pinned[v] >= 0 {
			continue
		}
		reached := false
		for b := range nb {
			ds[b] = dist[b][v]
			reached = reached || !math.IsInf(ds[b], 1)
		}
		if !reached {
			fallback++
			for b, bn := range bones {
				ds[b] = segmentDist(p, bn.Head, bn.Tail)
			}
		}
		nearest := math.Inf(1)
		for b := range nb {
			ds[b] = math.Max(ds[b], floor)
			nearest = math.Min(nearest, ds[b])
		}
		scale := math.Min(nearest, float64(falloff*height))
		var idx [4]uint16
		var top [4]float64
		for b := range nb {
			r := 1 / (1 + (ds[b]-nearest)/scale)
			w := float64(float64(r*r) * float64(r*r))
			insertTop4(&idx, &top, uint16(b), w)
		}
		sum := top[0] + top[1] + top[2] + top[3]
		kept := 0.0
		for k := range 4 {
			if top[k] < minWeight*sum {
				top[k] = 0
			}
			kept += top[k]
		}
		var in Influence
		for k := range 4 {
			if top[k] > 0 {
				in.Joints[k] = idx[k]
				in.Weights[k] = float32(top[k] / kept)
			}
		}
		// The largest weight absorbs float32 rounding so the four sum to 1 as closely as float32 allows.
		var s float32
		for k := 1; k < 4; k++ {
			s += in.Weights[k]
		}
		in.Weights[0] = 1 - s
		out[v] = in
	}
	return out, fallback
}

// flankFade is how far below the armpit, as a share of the height, what the arm holds of the trunk's side has faded out.
const flankFade = 0.03

// freeFlanks ends the arms' pull a little below the armpits, where they stand apart from the trunk: a vertex down there that is the trunk's by flanks[s], or no farther out than armpits[s], keeps none of what arm s has of it, which goes to the trunk's bones it is on. The binding gives the flank beside a stout arm a share of it, and settle would spread that down to keep the edges short, so a raised arm pinched the armpit and dragged up the waist. The higher the shoulder is above the armpit, the more of the flank an arm moves: a lean figure's, just above it, moves hardly any, and its weights stay as they are. It returns the vertices that are to take nothing of an arm again. A forearm or a hand keeps what it has all but alone, as it does before the belly; of an upper arm, which hangs beside the trunk, the binding may take the widest of a stout waist for a part.
func freeFlanks(m Mesh, bones []Bone, infl []Influence, armpits [2][3]float64, flanks [2]func(p [3]float64) bool, height float64) []bool {
	trunk := make([]bool, len(bones))
	var arms, lower [2][]bool
	for s := range 2 {
		arms[s], lower[s] = make([]bool, len(bones)), make([]bool, len(bones))
		for b, bn := range bones {
			rest, ok := strings.CutPrefix(bn.Name, sidePrefix(s))
			arms[s][b] = ok && slices.Contains([]string{"Shoulder", "UpperArm", "LowerArm", "Hand"}, rest)
			lower[s][b] = arms[s][b] && (rest == "LowerArm" || rest == "Hand")
			trunk[b] = trunk[b] || slices.Contains([]string{"Hips", "Spine", "Chest"}, bn.Name)
		}
	}
	// spine is the trunk's bones at height y, those whose middles it lies between.
	spine := func(y float64) weights {
		last, at := -1, 0.0
		for b := range bones {
			if !trunk[b] {
				continue
			}
			mid := (bones[b].Head[1] + bones[b].Tail[1]) / 2
			if y <= mid && last >= 0 {
				t := min(max((y-at)/max(mid-at, 1e-9), 0), 1)
				return weights{uint16(last): 1 - t, uint16(b): t}
			}
			if last, at = b, mid; y <= mid {
				break
			}
		}
		return weights{uint16(last): 1}
	}
	below := make([]bool, len(m.Positions))
	mid := (armpits[0][0] + armpits[1][0]) / 2
	for s, pit := range armpits {
		out := (pit[0] - mid) * sign(s)
		if out <= 0 {
			continue
		}
		free := 1.0
		for _, b := range bones {
			if b.Name == sidePrefix(s)+"UpperArm" {
				free = smoothstep(0.03, 0.06, (b.Head[1]-pit[1])/height)
			}
		}
		if free == 0 {
			continue
		}
		for v, p := range m.Positions {
			x := (p[0] - mid) * sign(s) / out
			keep := smoothstep(pit[1]-float64(flankFade*height), pit[1]+float64(0.04*height), p[1])
			own := keep < 1 && p[1] <= pit[1] && flanks[s] != nil && flanks[s](p)
			if keep < 1 && !own {
				keep = math.Max(keep, smoothstep(1.02, 1.2, x))
			}
			if keep = 1 - float64(free*(1-keep)); x <= 0 || keep == 1 {
				continue
			}
			arm, fore, rest := 0.0, 0.0, 0.0
			for k, j := range infl[v].Joints {
				if arms[s][j] {
					arm += float64(infl[v].Weights[k])
					if lower[s][j] {
						fore += float64(infl[v].Weights[k])
					}
				} else if trunk[j] {
					rest += float64(infl[v].Weights[k])
				}
			}
			if arm > 0.8 && (!own || fore > 0.5*arm) || arm == 0 && rest == 0 {
				continue
			}
			below[v] = keep == 0
			if arm == 0 {
				continue
			}
			w := weights{}
			for k, j := range infl[v].Joints {
				switch y := float64(infl[v].Weights[k]); {
				case y <= 0:
				case arms[s][j]:
					w[j] += y * keep
				case trunk[j] && rest > 0.1:
					w[j] += y * (1 + arm*(1-keep)/rest)
				default:
					w[j] += y
				}
			}
			if rest <= 0.1 {
				for b, y := range spine(p[1]) {
					w[b] += y * arm * (1 - keep)
				}
			}
			infl[v] = w.influence()
		}
	}
	return below
}

// boneSeeds are the solid voxels the bone's segment passes through, each at its centre's distance from the segment, or the solid voxel nearest the segment's midpoint when it passes through none.
func boneSeeds(g *grid, b Bone) []seed {
	l := length(sub(b.Tail, b.Head))
	steps := max(1, int(math.Ceil(l/(g.h/3))))
	seen := map[int]bool{}
	var out []seed
	for s := 0; s <= steps; s++ {
		p := lerp(b.Head, b.Tail, float64(s)/float64(steps))
		i, j, k := g.cell(p)
		v := g.idx(i, j, k)
		if !g.solid[v] || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, seed{v, segmentDist(g.center(v), b.Head, b.Tail)})
	}
	if len(out) > 0 {
		return out
	}
	mid := lerp(b.Head, b.Tail, 0.5)
	best, bd := -1, math.Inf(1)
	for v, on := range g.solid {
		if !on {
			continue
		}
		if d := length(sub(g.center(v), mid)); d < bd {
			best, bd = v, d
		}
	}
	if best < 0 {
		return nil
	}
	return []seed{{best, segmentDist(g.center(best), b.Head, b.Tail)}}
}

// vertexDist extends d, the distances of w's voxels, to the point p: the least, over the centres of the eight voxels around p that d reached, of the centre's distance plus its straight-line distance to p. Taking the least keeps a vertex beside a narrow gap from taking the distance of the voxels across it.
func vertexDist(w *ways, d []float64, p [3]float64) float64 {
	g := w.g
	fi := (p[0]-g.org[0])/g.h - 0.5
	fj := (p[1]-g.org[1])/g.h - 0.5
	fk := (p[2]-g.org[2])/g.h - 0.5
	i0, j0, k0 := int(math.Floor(fi)), int(math.Floor(fj)), int(math.Floor(fk))
	best := math.Inf(1)
	for dj := range 2 {
		for dk := range 2 {
			for di := range 2 {
				i, j, k := i0+di, j0+dj, k0+dk
				if i < 0 || j < 0 || k < 0 || i >= g.nx || j >= g.ny || k >= g.nz {
					continue
				}
				v := g.idx(i, j, k)
				n := w.num[v]
				if n == 0 || math.IsInf(d[n-1], 1) {
					continue
				}
				best = math.Min(best, d[n-1]+length(sub(g.center(v), p)))
			}
		}
	}
	if math.IsInf(best, 1) {
		// p lies off the solid by more than a voxel only through rounding at a cell edge: the voxel holding it decides.
		i, j, k := g.cell(p)
		v := g.idx(i, j, k)
		if n := w.num[v]; n > 0 && !math.IsInf(d[n-1], 1) {
			best = d[n-1] + length(sub(g.center(v), p))
		}
	}
	return best
}

// insertTop4 keeps the four largest weights above zero in descending order; an equal weight does not displace an earlier one, so ties keep the lower index.
func insertTop4(idx *[4]uint16, w *[4]float64, joint uint16, weight float64) {
	if !(weight > w[3]) {
		return
	}
	pos := 3
	for pos > 0 && weight > w[pos-1] {
		idx[pos] = idx[pos-1]
		w[pos] = w[pos-1]
		pos--
	}
	idx[pos] = joint
	w[pos] = weight
}
