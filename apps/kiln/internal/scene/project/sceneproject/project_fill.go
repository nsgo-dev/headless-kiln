package sceneproject

import (
	"context"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// projectFillSeed is the least weight of views a welded vertex needs for its projected colour to seed the fill.
const projectFillSeed = 0.05

// projectFillSmooth is how many Jacobi passes relax the filled vertices towards the mean of their neighbours after the breadth-first spread.
const projectFillSmooth = 64

// projectFill is the colour every vertex of every part takes in the fill: the parts' vertices are welded by position (to 1e-6 of the diagonal), so the fill crosses UV seams and part boundaries that share vertices; each welded vertex whose surrounding texels (acc) the views saw with a mean weight of at least projectFillSeed keeps their weighted colour, and one without texels its own projected colour when the views see it that well; the colour spreads breadth-first over the mesh's edges, each vertex taking the mean of its neighbours already reached, and is then relaxed by projectFillSmooth Jacobi passes towards a harmonic fill with the seeds held. Vertices of a piece no view sees take the mean seed colour. It returns one linear colour per vertex of each part. Every loop runs in a fixed order or writes only its own outputs, so the fill depends only on its inputs.
func InternalProjectFill(ctx context.Context, parts []ProjectPart, acc []ProjectVertexAcc, pr *Projector, diagLen float64) ([][][3]float64, error) {
	q := 1e-6 * diagLen
	type key [3]int64
	ids := map[key]int32{}
	vid := make([][]int32, len(parts))
	var pos, nrm [][3]float64
	for pi, pp := range parts {
		vid[pi] = make([]int32, len(pp.Pos))
		for v, p := range pp.Pos {
			k := key{int64(math.Round(p[0] / q)), int64(math.Round(p[1] / q)), int64(math.Round(p[2] / q))}
			id, ok := ids[k]
			if !ok {
				id = int32(len(pos))
				ids[k] = id
				pos = append(pos, p)
				nrm = append(nrm, [3]float64{})
			}
			vid[pi][v] = id
			nrm[id] = scenecore1.Add3(nrm[id], pp.Nrm[v])
		}
	}
	n := len(pos)
	// Edges, as sorted unique neighbour lists.
	adjSet := make([]map[int32]struct{}, n)
	for pi, pp := range parts {
		m := &pp.P.Mesh
		for t := range ProjectTriCount(m) {
			var c [3]int32
			for k := range 3 {
				i := 3*t + k
				if len(m.Indices) > 0 {
					i = int(m.Indices[i])
				}
				c[k] = vid[pi][i]
			}
			for k := range 3 {
				a, b := c[k], c[(k+1)%3]
				if a == b {
					continue
				}
				if adjSet[a] == nil {
					adjSet[a] = map[int32]struct{}{}
				}
				if adjSet[b] == nil {
					adjSet[b] = map[int32]struct{}{}
				}
				adjSet[a][b] = struct{}{}
				adjSet[b][a] = struct{}{}
			}
		}
	}
	adjStart := make([]int32, n+1)
	for i, s := range adjSet {
		adjStart[i+1] = adjStart[i] + int32(len(s))
	}
	adj := make([]int32, adjStart[n])
	for i, s := range adjSet {
		row := adj[adjStart[i]:adjStart[i+1]]
		k := 0
		for j := range s {
			row[k] = j
			k++
		}
		slices.Sort(row)
	}
	adjSet = nil

	col := make([][3]float64, n)
	seed := make([]bool, n)
	// The texels' views, gathered onto the welded vertices in part and vertex order.
	type gather struct {
		w, cnt float64
		c      [3]float64
	}
	gs := make([]gather, n)
	for pi := range parts {
		for v, id := range vid[pi] {
			a := &acc[pi]
			if a.Cnt == nil || a.Cnt[v] == 0 {
				continue
			}
			g := &gs[id]
			g.w += a.W[v]
			g.cnt += a.Cnt[v]
			g.c = scenecore1.Add3(g.c, a.C[v])
		}
	}
	if err := scenesculpt.ParallelCtx(ctx, (n+1023)/1024, func(c int) {
		for i := c * 1024; i < min(c*1024+1024, n); i++ {
			if g := gs[i]; g.cnt > 0 {
				if g.w/g.cnt >= projectFillSeed {
					col[i], seed[i] = scenesculpt.Scale3(g.c, 1/g.w), true
				}
				continue
			}
			cl, w, _ := pr.Sample(pos[i], scenesculpt.Unit3(nrm[i]), [3]float64{}, false, GroupAll)
			if w >= projectFillSeed {
				col[i], seed[i] = cl, true
			}
		}
	}); err != nil {
		return nil, err
	}
	var mean [3]float64
	seeds := 0
	reached := make([]bool, n)
	var frontier []int32
	for i := range n {
		if seed[i] {
			mean = scenecore1.Add3(mean, col[i])
			seeds++
			reached[i] = true
			frontier = append(frontier, int32(i))
		}
	}
	if seeds > 0 {
		mean = scenesculpt.Scale3(mean, 1/float64(seeds))
	} else {
		mean = [3]float64{0.5, 0.5, 0.5}
	}
	// Breadth-first spread: each layer reads only the layers before it.
	for len(frontier) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var next []int32
		mark := map[int32]bool{}
		for _, v := range frontier {
			for _, u := range adj[adjStart[v]:adjStart[v+1]] {
				if !reached[u] && !mark[u] {
					mark[u] = true
					next = append(next, u)
				}
			}
		}
		slices.Sort(next)
		vals := make([][3]float64, len(next))
		for k, u := range next {
			var s [3]float64
			cnt := 0
			for _, w := range adj[adjStart[u]:adjStart[u+1]] {
				if reached[w] {
					s = scenecore1.Add3(s, col[w])
					cnt++
				}
			}
			vals[k] = scenesculpt.Scale3(s, 1/float64(cnt))
		}
		for k, u := range next {
			col[u], reached[u] = vals[k], true
		}
		frontier = next
	}
	for i := range n {
		if !reached[i] {
			col[i] = mean
		}
	}
	// Jacobi relaxation of the filled vertices.
	nxt := make([][3]float64, n)
	for range projectFillSmooth {
		if err := scenesculpt.ParallelCtx(ctx, (n+1023)/1024, func(c int) {
			for i := c * 1024; i < min(c*1024+1024, n); i++ {
				row := adj[adjStart[i]:adjStart[i+1]]
				if seed[i] || !reached[i] || len(row) == 0 {
					nxt[i] = col[i]
					continue
				}
				var s [3]float64
				for _, w := range row {
					s = scenecore1.Add3(s, col[w])
				}
				nxt[i] = scenesculpt.Scale3(s, 1/float64(len(row)))
			}
		}); err != nil {
			return nil, err
		}
		col, nxt = nxt, col
	}
	out := make([][][3]float64, len(parts))
	for pi := range parts {
		out[pi] = make([][3]float64, len(vid[pi]))
		for v, id := range vid[pi] {
			out[pi][v] = col[id]
		}
	}
	return out, nil
}

// projectVertexAcc gathers, for each vertex of one part, the texels of its triangles: their barycentric weights on it (cnt), those times the views' weight (w), and that times the views' colour (c).
type ProjectVertexAcc struct {
	W, Cnt []float64    `json:"-" yaml:"-" xml:"-"`
	C      [][3]float64 `json:"-" yaml:"-" xml:"-"`
}
