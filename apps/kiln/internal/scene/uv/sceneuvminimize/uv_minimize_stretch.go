package sceneuvminimize

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvslim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstretch"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultUVStretchIterations is how many steps MinimizeBuiltUVStretch takes by default at most; an island settles after ten or twenty.
const DefaultUVStretchIterations = 100

// apartSteps bounds the steps, dearer ones, that keep an island from coming to lie over itself.
const apartSteps = 60

// UVMinimizeStretchOptions configures MinimizeBuiltUVStretch, after Blender's Minimize Stretch.
type UVMinimizeStretchOptions struct {
	// Iterations bounds the steps each island takes, every one of which moves all its free vertices (DefaultUVStretchIterations when 0).
	Iterations int
	// Blend mixes the original UVs back in: 0 keeps the relaxed UVs, 1 the original ones.
	Blend float64
	// PinBoundary keeps each island's boundary vertices in place; otherwise only the island's area and centre are kept.
	PinBoundary bool
}

// UVMinimizeStretchReport is what MinimizeBuiltUVStretch did and the islands' L2 stretch (1 is stretch-free) before and after.
type UVMinimizeStretchReport struct {
	Parts      int     `json:"parts"`
	Islands    int     `json:"islands"`
	Iterations int     `json:"iterations"`
	Blend      float64 `json:"blend"`
	Before     float64 `json:"l2StretchBefore"`
	After      float64 `json:"l2StretchAfter"`
}

// UVDistortion is the UV distortion of a set of meshes, each metric weighted by 3D area: Blender's angle distortion and area stretch (0 is distortion-free) and Sander's L2 texture stretch normalized per island (1 is stretch-free).
type UVDistortion struct {
	AngleDistortion float64 `json:"angleDistortion"`
	AreaStretch     float64 `json:"areaStretch"`
	L2Stretch       float64 `json:"l2Stretch"`
}

// uvStretchIsland is one UV island prepared for L2 stretch evaluation: its distinct UVs (nodes), the mesh vertices on each, and per triangle the nodes, world positions, 3D area and original UV winding.
type uvStretchIsland struct {
	uv      [][2]float64
	verts   [][]int
	tris    [][3]int
	q       [][3][3]float64
	area3   []float64
	sign    []float64
	nodeTri [][]int
	edge    map[[2]int]int
}

// uvStretchIslands splits m into UV islands (triangles linked through shared vertices or identical UVs), welding each island's vertices with the same UV into one node; pos holds world positions per vertex.
func uvStretchIslands(m *render3d.Mesh, pos [][3]float64) []uvStretchIsland {
	n := len(m.Positions)
	if n < 3 || len(m.UVs) != n || len(pos) != n {
		return nil
	}
	indexed := len(m.Indices) >= 3
	nt := n / 3
	if indexed {
		nt = len(m.Indices) / 3
	}
	vert := func(t, k int) int {
		if indexed {
			return int(m.Indices[3*t+k])
		}
		return 3*t + k
	}
	parent := make([]int32, n)
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(i int32) int32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int32) {
		ra, rb := find(a), find(b)
		if ra < rb {
			parent[rb] = ra
		} else if rb < ra {
			parent[ra] = rb
		}
	}
	byUV := make(map[math3d.Vec2]int32, n)
	for t := range nt {
		a, b, c := vert(t, 0), vert(t, 1), vert(t, 2)
		if a >= n || b >= n || c >= n {
			continue
		}
		union(int32(a), int32(b))
		union(int32(a), int32(c))
		for _, v := range [3]int{a, b, c} {
			if o, ok := byUV[m.UVs[v]]; ok {
				union(o, int32(v))
			} else {
				byUV[m.UVs[v]] = int32(v)
			}
		}
	}
	rootIsland := map[int32]int{}
	var islands []uvStretchIsland
	nodeOf := make([]map[math3d.Vec2]int, 0)
	for t := range nt {
		a, b, c := vert(t, 0), vert(t, 1), vert(t, 2)
		if a >= n || b >= n || c >= n {
			continue
		}
		r := find(int32(a))
		ii, ok := rootIsland[r]
		if !ok {
			ii = len(islands)
			rootIsland[r] = ii
			islands = append(islands, uvStretchIsland{edge: map[[2]int]int{}})
			nodeOf = append(nodeOf, map[math3d.Vec2]int{})
		}
		is := &islands[ii]
		var nt3 [3]int
		for k, v := range [3]int{a, b, c} {
			uv := m.UVs[v]
			id, ok := nodeOf[ii][uv]
			if !ok {
				id = len(is.uv)
				nodeOf[ii][uv] = id
				is.uv = append(is.uv, [2]float64{float64(uv.X), float64(uv.Y)})
				is.verts = append(is.verts, nil)
				is.nodeTri = append(is.nodeTri, nil)
			}
			is.verts[id] = append(is.verts[id], v)
			nt3[k] = id
		}
		lt := len(is.tris)
		is.tris = append(is.tris, nt3)
		q := [3][3]float64{pos[a], pos[b], pos[c]}
		is.q = append(is.q, q)
		is.area3 = append(is.area3, 0.5*scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(q[1], q[0]), scenecore3.Sub3(q[2], q[0]))))
		u0, u1, u2 := is.uv[nt3[0]], is.uv[nt3[1]], is.uv[nt3[2]]
		is.sign = append(is.sign, uvSignedArea(u0, u1, u2))
		for k := range 3 {
			if k == 0 || nt3[k] != nt3[k-1] {
				is.nodeTri[nt3[k]] = append(is.nodeTri[nt3[k]], lt)
			}
			x, y := nt3[k], nt3[(k+1)%3]
			is.edge[[2]int{min(x, y), max(x, y)}]++
		}
	}
	for ii := range islands {
		is := &islands[ii]
		for i, s := range is.sign {
			switch {
			case is.area3[i] <= 1e-18 || math.Abs(s) <= 1e-18:
				is.sign[i] = 0 // degenerate: left out of the metric and free to move
			case s > 0:
				is.sign[i] = 1
			default:
				is.sign[i] = -1
			}
		}
	}
	return islands
}

func uvSignedArea(u0, u1, u2 [2]float64) float64 {
	return 0.5 * ((u1[0]-u0[0])*(u2[1]-u0[1]) - (u1[1]-u0[1])*(u2[0]-u0[0]))
}

// triL2 returns triangle t's 3D area times its squared L2 stretch (Sander et al. 2001), the mean squared singular value of the map from UV to 3D, and its UV area; ok is false when the UVs flip the triangle's original winding or collapse it.
func (is *uvStretchIsland) triL2(t int, uv func(int) [2]float64) (s, auv float64, ok bool) {
	sign := is.sign[t]
	if sign == 0 {
		return 0, 0, true
	}
	n := is.tris[t]
	p1, p2, p3 := uv(n[0]), uv(n[1]), uv(n[2])
	a := uvSignedArea(p1, p2, p3) * sign
	if a <= 1e-18 {
		return 0, 0, false
	}
	q := is.q[t]
	var ss, st [3]float64
	for i := range 3 {
		ss[i] = (q[0][i]*(p2[1]-p3[1]) + q[1][i]*(p3[1]-p1[1]) + q[2][i]*(p1[1]-p2[1])) / (2 * a)
		st[i] = (q[0][i]*(p3[0]-p2[0]) + q[1][i]*(p1[0]-p3[0]) + q[2][i]*(p2[0]-p1[0])) / (2 * a)
	}
	return is.area3[t] * 0.5 * (sceneuvproject.UvDot3(ss, ss) + sceneuvproject.UvDot3(st, st)), a, true
}

// totals returns the island's summed area-weighted squared stretch, UV area and 3D area over its non-degenerate triangles.
func (is *uvStretchIsland) totals(uv func(int) [2]float64) (s, u, a3 float64) {
	for t := range is.tris {
		if is.sign[t] == 0 {
			continue
		}
		ts, tu, _ := is.triL2(t, uv)
		s += ts
		u += tu
		a3 += is.area3[t]
	}
	return s, u, a3
}

// islandL2 is the island's L2 stretch normalized for its scale, sqrt(S U) / A3, so an isometry up to scale gives 1.
func islandL2(s, u, a3 float64) float64 {
	if a3 <= 1e-18 {
		return 0
	}
	return math.Sqrt(s*u) / a3
}

// settle lays the island out with the least stretch the free nodes allow in at most iterations steps of sceneuvslim, keeping the least stretched UVs it passes. An island some of whose triangles are turned over against the rest, or have no UV area, is laid out afresh, all the way of its larger part; where that cannot be done, as with pinned nodes, its nodes are moved one by one instead. An island that would come to lie over itself is kept from it, and one that does already is laid out afresh where that leaves it less stretched as well.
func (is *uvStretchIsland) settle(iterations int, pinned []bool) {
	up, down, uvArea := 0.0, 0.0, 0.0
	broken := false
	for t, n := range is.tris {
		a := uvSignedArea(is.uv[n[0]], is.uv[n[1]], is.uv[n[2]])
		uvArea += math.Abs(a)
		switch {
		case a > 0:
			up += is.area3[t]
		case a < 0:
			down += is.area3[t]
		default:
			broken = true
		}
	}
	way := 1.0
	if down > up {
		way = -1
	}
	broken = broken || min(up, down) > 0
	// The solver wants every triangle counter-clockwise.
	uv := make([][2]float64, len(is.uv))
	for i, p := range is.uv {
		uv[i] = [2]float64{way * p[0], p[1]}
	}
	tris := make([][3]int32, len(is.tris))
	rests := make([]sceneuvslim.Rest, len(is.tris))
	pos := make([][3]float64, len(is.uv))
	area := 0.0
	for t, n := range is.tris {
		q := is.q[t]
		tris[t] = [3]int32{int32(n[0]), int32(n[1]), int32(n[2])}
		if n[0] != n[1] && n[1] != n[2] && n[2] != n[0] {
			rests[t] = sceneuvslim.RestOf(q[0], q[1], q[2])
		}
		area += rests[t].L * rests[t].Y / 2
		for k := range 3 {
			pos[n[k]] = q[k]
		}
	}
	held := slices.Contains(pinned, true)
	loops := sceneuvslim.Loops(len(uv), tris)
	rim := 0
	for _, l := range loops {
		rim += len(l)
	}
	sides := 0
	for _, n := range is.edge {
		if n == 1 {
			sides++
		}
	}
	// Where the boundary meets itself at a node its loops cannot be told apart.
	plain := rim == sides
	disk := plain && len(loops) == 1 && len(uv)-len(is.edge)+len(tris) == 1
	if broken {
		ok := !held && plain && uvArea > 0
		if ok {
			round := loops
			if !disk {
				round = nil // there is no laying it out in a circle
			}
			uv, ok = sceneuvslim.Start(pos, tris, rests, round)
		}
		if !ok {
			is.Relax(iterations, pinned)
			return
		}
		for t := range is.sign {
			if is.area3[t] > 1e-18 {
				is.sign[t] = way
			}
		}
	}
	if !(area > 0) || !(uvArea > 0) {
		return
	}
	f := math.Sqrt(uvArea / area)
	if broken {
		for i := range uv {
			uv[i] = [2]float64{uv[i][0] * f, uv[i][1] * f}
		}
	}
	for t := range rests {
		rests[t].L, rests[t].X, rests[t].Y = rests[t].L*f, rests[t].X*f, rests[t].Y*f
	}
	problem := sceneuvslim.New(len(uv), tris, rests, pinned)
	start := slices.Clone(uv)
	stretch := problem.Stretch(start)
	apart := plain && !sceneuvslim.Overlaps(start, loops)
	// keepApart takes at, which lies nowhere over itself, towards the least stretch without its coming to, and reports whether it is less than what the island came with.
	keepApart := func(at [][2]float64) bool {
		return sceneuvslim.MinimizeApart(at, tris, rests, loops, pinned, min(iterations, apartSteps), -1, func(_ int, last, now float64) bool { return last-now > 1e-3*(now-1) }) < stretch
	}
	best := slices.Clone(uv)
	least := stretch
	problem.Minimize(uv, iterations, func(_ int, now [][2]float64) bool {
		if s := problem.Stretch(now); s < least {
			least = s
			copy(best, now)
		}
		return true
	})
	if plain && sceneuvslim.Overlaps(best, loops) {
		switch {
		case apart:
			if copy(uv, start); keepApart(uv) {
				best = uv
			} else {
				best = start
			}
		case disk && !held:
			// It lay over itself before as well. From a circle it need not.
			if uv = sceneuvslim.InCircle(pos, tris, loops[0], uvArea); sceneuvslim.Whole(tris, uv) && keepApart(uv) {
				best = uv
			}
		}
	}
	for i, p := range best {
		is.uv[i] = [2]float64{way * p[0], p[1]}
	}
}

// Relax runs iterations Gauss-Seidel sweeps that move each free node to the best of eight compass steps when that lowers the island's S*U (scale-free L2 stretch), halving a node's step when none does, and never flipping a triangle. Every accepted move lowers the island's stretch, so it falls monotonically with iterations.
func (is *uvStretchIsland) Relax(iterations int, pinned []bool) {
	nn := len(is.uv)
	step := make([]float64, nn)
	for v := range nn {
		sum, cnt := 0.0, 0
		for _, t := range is.nodeTri[v] {
			for k := range 3 {
				a, b := is.tris[t][k], is.tris[t][(k+1)%3]
				if a == v || b == v {
					d := [2]float64{is.uv[a][0] - is.uv[b][0], is.uv[a][1] - is.uv[b][1]}
					sum += math.Hypot(d[0], d[1])
					cnt++
				}
			}
		}
		if cnt > 0 {
			step[v] = 0.1 * sum / float64(cnt)
		}
	}
	dirs := [8][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {math.Sqrt2 / 2, math.Sqrt2 / 2}, {-math.Sqrt2 / 2, math.Sqrt2 / 2}, {math.Sqrt2 / 2, -math.Sqrt2 / 2}, {-math.Sqrt2 / 2, -math.Sqrt2 / 2}}
	cur := func(i int) [2]float64 { return is.uv[i] }
	for range iterations {
		S, U, _ := is.totals(cur)
		for v := range nn {
			if pinned[v] || step[v] <= 0 {
				continue
			}
			s0, u0 := 0.0, 0.0
			for _, t := range is.nodeTri[v] {
				ts, tu, _ := is.triL2(t, cur)
				s0 += ts
				u0 += tu
			}
			best := S * U
			bestS, bestU := 0.0, 0.0
			var bestP [2]float64
			moved := false
			orig := is.uv[v]
			for _, d := range dirs {
				p := [2]float64{orig[0] + d[0]*step[v], orig[1] + d[1]*step[v]}
				at := func(i int) [2]float64 {
					if i == v {
						return p
					}
					return is.uv[i]
				}
				s1, u1, ok := 0.0, 0.0, true
				for _, t := range is.nodeTri[v] {
					ts, tu, tok := is.triL2(t, at)
					if !tok {
						ok = false
						break
					}
					s1 += ts
					u1 += tu
				}
				if !ok {
					continue
				}
				ns, nu := S-s0+s1, U-u0+u1
				if e := ns * nu; e < best {
					best, bestS, bestU, bestP, moved = e, ns, nu, p, true
				}
			}
			if moved {
				is.uv[v] = bestP
				S, U = bestS, bestU
			} else {
				step[v] *= 0.5
			}
		}
	}
}

// MinimizeBuiltUVStretch moves the vertices of the UV0 islands of visible drawables in b (or objectID and its descendants when non-empty) to where their L2 texture stretch is least, as Blender's Minimize Stretch is for, then restores each unpinned island's UV area and centre so texel density holds, blends the original UVs back in by opts.Blend, updates UV2 where it matched UV0 and regenerates tangents.
func MinimizeBuiltUVStretch(b *scenemodel.Built, objectID string, opts UVMinimizeStretchOptions) (UVMinimizeStretchReport, error) {
	if b == nil {
		return UVMinimizeStretchReport{}, errors.New("uv minimize stretch: nil built scene")
	}
	iters := opts.Iterations
	if iters == 0 {
		iters = DefaultUVStretchIterations
	}
	if iters < 0 {
		return UVMinimizeStretchReport{}, fmt.Errorf("uv minimize stretch: iterations must be >= 0, got %d", opts.Iterations)
	}
	if math.IsNaN(opts.Blend) || opts.Blend < 0 || opts.Blend > 1 {
		return UVMinimizeStretchReport{}, fmt.Errorf("uv minimize stretch: blend must be in [0, 1], got %v", opts.Blend)
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UVMinimizeStretchReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}
	rep := UVMinimizeStretchReport{Iterations: iters, Blend: opts.Blend}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	var wBefore, wAfter, wArea float64
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			if len(m.Positions) < 3 || len(m.UVs) != len(m.Positions) {
				continue
			}
			islands := uvStretchIslands(m, sceneuvpack.UvPartWorldPos(d, p, wm, jms))
			if len(islands) == 0 {
				continue
			}
			rep.Parts++
			syncUV2 := len(m.UV2s) == len(m.UVs)
			type stretch struct{ before, after, area float64 }
			done := make([]stretch, len(islands))
			sceneuvslim.Parallel(len(islands), func(ii int) {
				is := &islands[ii]
				orig := append([][2]float64(nil), is.uv...)
				cur := func(i int) [2]float64 { return is.uv[i] }
				s0, u0, a3 := is.totals(cur)
				pinned := make([]bool, len(is.uv))
				if opts.PinBoundary {
					for e, cnt := range is.edge {
						if cnt == 1 {
							pinned[e[0]], pinned[e[1]] = true, true
						}
					}
				}
				before := islandL2(s0, u0, a3)
				is.settle(iters, pinned)
				s1, u1, _ := is.totals(cur)
				after := islandL2(s1, u1, a3)
				if !opts.PinBoundary && u1 > 1e-18 && u0 > 1e-18 {
					c0, c1 := uvCentroid(orig), uvCentroid(is.uv)
					k := math.Sqrt(u0 / u1)
					for i, uv := range is.uv {
						is.uv[i] = [2]float64{c0[0] + (uv[0]-c1[0])*k, c0[1] + (uv[1]-c1[1])*k}
					}
				}
				if opts.Blend > 0 {
					for i := range is.uv {
						is.uv[i] = [2]float64{
							opts.Blend*orig[i][0] + (1-opts.Blend)*is.uv[i][0],
							opts.Blend*orig[i][1] + (1-opts.Blend)*is.uv[i][1],
						}
					}
					s2, u2, _ := is.totals(cur)
					after = islandL2(s2, u2, a3)
				}
				for i, vs := range is.verts {
					uv := math3d.Vec2{X: float32(is.uv[i][0]), Y: float32(is.uv[i][1])}
					for _, v := range vs {
						if syncUV2 && m.UV2s[v] == m.UVs[v] {
							m.UV2s[v] = uv
						}
						m.UVs[v] = uv
					}
				}
				done[ii] = stretch{before, after, a3}
			})
			for _, d := range done {
				rep.Islands++
				wBefore += d.before * d.area
				wAfter += d.after * d.area
				wArea += d.area
			}
			if err := sceneuvpack.RegeneratePartTangents(m); err != nil {
				return UVMinimizeStretchReport{}, fmt.Errorf("%s part %d tangents: %w", d.Object, pi, err)
			}
		}
	}
	if rep.Parts == 0 {
		return UVMinimizeStretchReport{}, errors.New("uv minimize stretch: no visible mesh parts with UVs")
	}
	if wArea > 0 {
		rep.Before = scenecore3.Round4Topo(wBefore / wArea)
		rep.After = scenecore3.Round4Topo(wAfter / wArea)
	}
	return rep, nil
}

func uvCentroid(pts [][2]float64) [2]float64 {
	var c [2]float64
	for _, p := range pts {
		c[0] += p[0]
		c[1] += p[1]
	}
	if len(pts) > 0 {
		c[0] /= float64(len(pts))
		c[1] /= float64(len(pts))
	}
	return c
}

// MeasureBuiltUVDistortion measures the UV0 distortion of visible drawables in b (or objectID and its descendants when non-empty); ok is false when none has UVs.
func MeasureBuiltUVDistortion(b *scenemodel.Built, objectID string) (UVDistortion, bool) {
	if b == nil {
		return UVDistortion{}, false
	}
	var root *scene3d.Node
	if objectID != "" {
		if root = b.Objects[objectID]; root == nil {
			return UVDistortion{}, false
		}
	}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	var out UVDistortion
	var wAngle, wL2 float64
	found := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			if len(m.Positions) < 3 || len(m.UVs) != len(m.Positions) {
				continue
			}
			found = true
			pos := sceneuvpack.UvPartWorldPos(d, p, wm, jms)
			var tris []sceneuvstretch.UvStretchTri
			nt := len(m.Positions) / 3
			if len(m.Indices) >= 3 {
				nt = len(m.Indices) / 3
			}
			for t := range nt {
				var i [3]int
				for k := range 3 {
					i[k] = 3*t + k
					if len(m.Indices) >= 3 {
						i[k] = int(m.Indices[3*t+k])
					}
				}
				if i[0] >= len(pos) || i[1] >= len(pos) || i[2] >= len(pos) {
					continue
				}
				uv := func(v int) [2]float64 { return [2]float64{float64(m.UVs[v].X), float64(m.UVs[v].Y)} }
				tris = append(tris, sceneuvstretch.UvStretchTri{P0: pos[i[0]], P1: pos[i[1]], P2: pos[i[2]], U0: uv(i[0]), U1: uv(i[1]), U2: uv(i[2]), HasUV: true})
			}
			st := sceneuvstretch.ComputeUVStretch(tris)
			out.AngleDistortion += st.AngleDistortion * st.TotalArea3D
			out.AreaStretch += st.AreaStretch * st.TotalArea3D
			wAngle += st.TotalArea3D
			for _, is := range uvStretchIslands(m, pos) {
				s, u, a3 := is.totals(func(i int) [2]float64 { return is.uv[i] })
				out.L2Stretch += islandL2(s, u, a3) * a3
				wL2 += a3
			}
		}
	}
	if !found {
		return UVDistortion{}, false
	}
	if wAngle > 0 {
		out.AngleDistortion = scenecore3.Round4Topo(out.AngleDistortion / wAngle)
		out.AreaStretch = scenecore3.Round4Topo(out.AreaStretch / wAngle)
	}
	if wL2 > 0 {
		out.L2Stretch = scenecore3.Round4Topo(out.L2Stretch / wL2)
	}
	return out, true
}
