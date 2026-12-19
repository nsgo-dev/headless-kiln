package scenemesh

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshvisible"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// CleanupOptions choose the passes of cleanupMeshes, which drop what an image-to-3D generator tends to leave on a model.
type CleanupOptions struct {
	// Duplicates drops degenerate triangles and every repeat of a triangle over the same three corners, either way round.
	Duplicates bool
	// Islands drops each shell whose bounding box diagonal is under MinIsland times its object's, the largest shell excepted.
	Islands bool
	// Enclosed drops each shell lying wholly inside another, closed shell of its object.
	Enclosed bool
	// Hidden drops each triangle no ray from outside the model reaches at rest, which the model's own surfaces hide from every direction.
	Hidden bool
	// MinIsland is the Islands threshold; 0 means DefaultMinIsland.
	MinIsland float64
	// Visible, when set, drops each triangle none of its viewpoints sees, after the other passes (scenemeshvisible.Keep).
	Visible *scenemeshvisible.Options
}

// DefaultMinIsland is the share of its object's bounding box diagonal under which a shell is an island.
const DefaultMinIsland = 0.01

// Active reports whether o runs any pass.
func (o CleanupOptions) Active() bool {
	return o.Duplicates || o.Islands || o.Enclosed || o.Hidden || o.Visible != nil
}

// CleanupReport counts what cleanupMeshes dropped, and the shells and non-manifold edges before and after.
type CleanupReport struct {
	DegenerateTriangles    int `json:"degenerateTriangles,omitempty"`
	DuplicateTriangles     int `json:"duplicateTriangles,omitempty"`
	Islands                int `json:"islands,omitempty"`
	IslandTriangles        int `json:"islandTriangles,omitempty"`
	EnclosedShells         int `json:"enclosedShells,omitempty"`
	EnclosedTriangles      int `json:"enclosedTriangles,omitempty"`
	HiddenTriangles        int `json:"hiddenTriangles,omitempty"`
	ShellsBefore           int `json:"shellsBefore"`
	ShellsAfter            int `json:"shellsAfter"`
	NonManifoldEdgesBefore int `json:"nonManifoldEdgesBefore"`
	NonManifoldEdgesAfter  int `json:"nonManifoldEdgesAfter"`

	// Visible reports the Visible pass.
	Visible *scenemeshvisible.Report `json:"visible,omitempty"`
}

// cleanTri is one triangle of an object being cleaned: where it comes from, its welded corners and its rest world corners.
type cleanTri struct {
	d    *scenemodel.Drawable
	pi   int
	tri  int // index among the part's triangles
	v    [3]int32
	pos  [3][3]float64
	drop bool
}

// cleanupMeshes runs the passes opts chooses over every object's visible parts in rest world space, so a shell split across parts is judged as one, and rebuilds each part that lost triangles from the ones left, keeping its vertices' attributes, joint influences and colours. A part left with no triangles is removed, unless its drawable has morph targets, whose parts must keep their places; it then keeps all its triangles.
func CleanupMeshes(ctx context.Context, b *scenemodel.Built, mm *MeshMutator, opts CleanupOptions) (CleanupReport, error) {
	var rep CleanupReport
	if opts.MinIsland <= 0 {
		opts.MinIsland = DefaultMinIsland
	}
	var order []string
	groups := map[string][]*scenemodel.Drawable{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		id := d.Object
		if id == "" {
			id = d.Node.Name
		}
		if _, ok := groups[id]; !ok {
			order = append(order, id)
		}
		groups[id] = append(groups[id], d)
	}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	var all []*cleanTri
	objects := make([][]*cleanTri, 0, len(order))
	for _, id := range order {
		tris := gatherCleanTris(groups[id], jms)
		objects = append(objects, tris)
		all = append(all, tris...)
	}
	for _, tris := range objects {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		shells, nonManifold := cleanTopology(tris)
		rep.ShellsBefore += len(shells)
		rep.NonManifoldEdgesBefore += nonManifold
		if opts.Duplicates {
			dropDuplicates(tris, &rep)
		}
		shells, _ = cleanTopology(tris)
		if opts.Islands {
			dropIslands(tris, shells, opts.MinIsland, &rep)
		}
		if opts.Enclosed {
			dropEnclosed(tris, shells, &rep)
		}
	}
	if opts.Hidden {
		n, err := dropHidden(ctx, all)
		if err != nil {
			return rep, err
		}
		rep.HiddenTriangles = n
	}
	if opts.Visible != nil {
		r, err := dropUnseen(ctx, objects, *opts.Visible)
		if err != nil {
			return rep, err
		}
		rep.Visible = &r
	}
	// Parts of drawables with morph targets keep their places: one that would be emptied keeps its triangles.
	type partKey struct {
		D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
		Pi int                  `json:"-" yaml:"-" xml:"-"`
	}
	kept := map[partKey]int{}
	for _, t := range all {
		if !t.drop {
			kept[partKey{t.d, t.pi}]++
		}
	}
	for _, t := range all {
		if t.drop && kept[partKey{t.d, t.pi}] == 0 && len(t.d.MorphTargetNames()) > 0 {
			t.drop = false
		}
	}
	for _, tris := range objects {
		shells, nonManifold := cleanTopology(tris)
		rep.ShellsAfter += len(shells)
		rep.NonManifoldEdgesAfter += nonManifold
	}
	return rep, applyCleanup(b, mm, all)
}

// gatherCleanTris lists the triangles of ds at their rest world positions, with corners welded within meshrepair.Tolerance of the object's size, so the copies of a vertex split along a UV or normal seam count as one.
func gatherCleanTris(ds []*scenemodel.Drawable, jms map[*scenemodel.Skin][]math3d.Mat4) []*cleanTri {
	type partPos struct {
		d   *scenemodel.Drawable
		pi  int
		pos [][3]float64
	}
	var parts []partPos
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, d := range ds {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			at := scenecore5.RestVertexMatrices(d, p, jms)
			pos := make([][3]float64, len(p.Mesh.Positions))
			for v, lp := range p.Mesh.Positions {
				w := at(v).TransformPoint(lp)
				pos[v] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				for a := range 3 {
					lo[a], hi[a] = math.Min(lo[a], pos[v][a]), math.Max(hi[a], pos[v][a])
				}
			}
			parts = append(parts, partPos{d, pi, pos})
		}
	}
	tol := meshrepair.Tolerance(scenecore4.Vec3Len(scenecore3.Sub3(hi, lo)))
	ids := map[[3]int64]int32{}
	weld := func(p [3]float64) int32 {
		k := [3]int64{int64(math.Round(p[0] / tol)), int64(math.Round(p[1] / tol)), int64(math.Round(p[2] / tol))}
		id, ok := ids[k]
		if !ok {
			id = int32(len(ids))
			ids[k] = id
		}
		return id
	}
	var out []*cleanTri
	for _, pp := range parts {
		n := 0
		scenecore2.ForEachTriangle(pp.d.Parts[pp.pi].Mesh, func(i0, i1, i2 int) {
			t := &cleanTri{d: pp.d, pi: pp.pi, tri: n, pos: [3][3]float64{pp.pos[i0], pp.pos[i1], pp.pos[i2]}}
			for k := range 3 {
				t.v[k] = weld(t.pos[k])
			}
			out = append(out, t)
			n++
		})
	}
	return out
}

// cleanTopology returns the shells of the triangles not dropped, each the indices into tris of a set joined through shared welded corners, largest first, and the count of welded edges more than two of them share.
func cleanTopology(tris []*cleanTri) ([][]int, int) {
	parent := map[int32]int32{}
	find := func(x int32) int32 {
		root := x
		for {
			p, ok := parent[root]
			if !ok || p == root {
				break
			}
			root = p
		}
		for x != root {
			next := parent[x]
			parent[x] = root
			x = next
		}
		return root
	}
	edges := map[[2]int32]int{}
	for _, t := range tris {
		if t.drop {
			continue
		}
		for k := range 3 {
			a, b := t.v[k], t.v[(k+1)%3]
			if a > b {
				a, b = b, a
			}
			edges[[2]int32{a, b}]++
			ra, rb := find(a), find(b)
			if ra != rb {
				parent[max(ra, rb)] = min(ra, rb)
			}
		}
	}
	nonManifold := 0
	for _, n := range edges {
		if n > 2 {
			nonManifold++
		}
	}
	byRoot := map[int32]int{}
	var shells [][]int
	for i, t := range tris {
		if t.drop {
			continue
		}
		r := find(t.v[0])
		si, ok := byRoot[r]
		if !ok {
			si = len(shells)
			byRoot[r] = si
			shells = append(shells, nil)
		}
		shells[si] = append(shells[si], i)
	}
	slices.SortStableFunc(shells, func(a, b []int) int { return len(b) - len(a) })
	return shells, nonManifold
}

// dropDuplicates drops each triangle with two welded corners the same, and each triangle over the same three welded corners in the same winding as one before it. A twin wound the other way is the back of a two-sided sheet, such as a hair card or a cape without a double-sided material, and stays.
func dropDuplicates(tris []*cleanTri, rep *CleanupReport) {
	seen := map[[3]int32]bool{}
	for _, t := range tris {
		if t.drop {
			continue
		}
		if t.v[0] == t.v[1] || t.v[1] == t.v[2] || t.v[0] == t.v[2] {
			t.drop = true
			rep.DegenerateTriangles++
			continue
		}
		// Rotate the smallest corner first, keeping the cyclic order and so the winding.
		k := t.v
		for k[0] > k[1] || k[0] > k[2] {
			k = [3]int32{k[1], k[2], k[0]}
		}
		if seen[k] {
			t.drop = true
			rep.DuplicateTriangles++
			continue
		}
		seen[k] = true
	}
}

func cleanShellBounds(tris []*cleanTri, shell []int) (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, i := range shell {
		for _, p := range tris[i].pos {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
			}
		}
	}
	return lo, hi
}

// dropIslands drops every shell but the largest whose bounding box diagonal is under minIsland times the object's.
func dropIslands(tris []*cleanTri, shells [][]int, minIsland float64, rep *CleanupReport) {
	if len(shells) < 2 {
		return
	}
	var all []int
	for _, s := range shells {
		all = append(all, s...)
	}
	lo, hi := cleanShellBounds(tris, all)
	limit := minIsland * scenecore4.Vec3Len(scenecore3.Sub3(hi, lo))
	for _, s := range shells[1:] {
		slo, shi := cleanShellBounds(tris, s)
		if scenecore4.Vec3Len(scenecore3.Sub3(shi, slo)) >= limit {
			continue
		}
		for _, i := range s {
			tris[i].drop = true
		}
		rep.Islands++
		rep.IslandTriangles += len(s)
	}
}

// closedShell reports whether every welded edge of shell joins exactly two of its triangles, so the shell has an inside.
func closedShell(tris []*cleanTri, shell []int) bool {
	edges := map[[2]int32]int{}
	for _, i := range shell {
		t := tris[i]
		for k := range 3 {
			a, b := t.v[k], t.v[(k+1)%3]
			if a > b {
				a, b = b, a
			}
			edges[[2]int32{a, b}]++
		}
	}
	for _, n := range edges {
		if n != 2 {
			return false
		}
	}
	return true
}

// insideDirs are the rays an inside test casts, off the axes so they rarely graze an edge of an axis-aligned mesh.
var InsideDirs = [3][3]float64{{0.5773, 0.5774, 0.5774}, {-0.6247, 0.2341, 0.7451}, {0.1132, -0.8467, 0.5199}}

// dropEnclosed drops each shell that lies, every sampled corner of it, inside a closed shell of the same object that is not dropped, by the parity of the crossings of three rays.
func dropEnclosed(tris []*cleanTri, shells [][]int, rep *CleanupReport) {
	type container struct {
		lo, hi [3]float64
		bvh    *scenecore7.SurfaceBVH
	}
	var live [][]int
	for _, s := range shells {
		if !tris[s[0]].drop {
			live = append(live, s)
		}
	}
	if len(live) < 2 {
		return
	}
	cache := map[int]*container{}
	get := func(ci int) *container {
		if c, ok := cache[ci]; ok {
			return c
		}
		var c *container
		if closedShell(tris, live[ci]) {
			c = &container{}
			c.lo, c.hi = cleanShellBounds(tris, live[ci])
			ts := make([][3][3]float64, len(live[ci]))
			for j, i := range live[ci] {
				ts[j] = tris[i].pos
			}
			c.bvh = scenecore8.NewSurfaceBVH(ts)
		}
		cache[ci] = c
		return c
	}
	inside := func(c *container, p [3]float64) bool {
		odd := 0
		for _, d := range InsideDirs {
			if c.bvh.Crossings(p, d)%2 == 1 {
				odd++
			}
		}
		return odd >= 2
	}
	for si, s := range live {
		slo, shi := cleanShellBounds(tris, s)
		for ci := range live {
			if ci == si || tris[live[ci][0]].drop {
				continue
			}
			c := get(ci)
			if c == nil || !boxWithin(slo, shi, c.lo, c.hi) {
				continue
			}
			enclosed := true
			step := max(1, len(s)/12)
			for j := 0; j < len(s) && enclosed; j += step {
				t := tris[s[j]]
				var cen [3]float64
				for a := range 3 {
					cen[a] = (t.pos[0][a] + t.pos[1][a] + t.pos[2][a]) / 3
				}
				enclosed = inside(c, cen)
			}
			if !enclosed {
				continue
			}
			for _, i := range s {
				tris[i].drop = true
			}
			rep.EnclosedShells++
			rep.EnclosedTriangles += len(s)
			break
		}
	}
}

func boxWithin(lo, hi, olo, ohi [3]float64) bool {
	for a := range 3 {
		if lo[a] < olo[a] || hi[a] > ohi[a] {
			return false
		}
	}
	return true
}

// hiddenDirs are the 64 directions the hidden pass tries from each triangle, spread evenly over the sphere (a Fibonacci lattice).
var hiddenDirs = func() [][3]float64 {
	const n = 64
	out := make([][3]float64, n)
	golden := math.Pi * (3 - math.Sqrt(5))
	for i := range n {
		y := 1 - (float64(i)+0.5)*2/n
		r := math.Sqrt(1 - y*y)
		out[i] = [3]float64{math.Cos(golden*float64(i)) * r, y, math.Sin(golden*float64(i)) * r}
	}
	return out
}()

// dropHidden drops each triangle not yet dropped from whose centre every one of hiddenDirs, and the two along its normal, meets another triangle of the model: one no camera outside the model sees at rest. Every triangle, dropped or not, still occludes, so a hidden layer under a dropped one stays judged by the model as it was.
func dropHidden(ctx context.Context, tris []*cleanTri) (int, error) {
	if len(tris) == 0 {
		return 0, nil
	}
	ts := make([][3][3]float64, len(tris))
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, t := range tris {
		ts[i] = t.pos
		for _, p := range t.pos {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
			}
		}
	}
	bvh := scenecore8.NewSurfaceBVH(ts)
	diag := scenecore4.Vec3Len(scenecore3.Sub3(hi, lo))
	eps := 1e-5 * diag
	far := 2 * diag
	hidden := make([]bool, len(tris))
	workers := runtime.GOMAXPROCS(0)
	var wg sync.WaitGroup
	chunk := (len(tris) + workers - 1) / workers
	for w := range workers {
		start, end := w*chunk, min((w+1)*chunk, len(tris))
		if start >= end {
			break
		}
		wg.Go(func() {
			for i := start; i < end; i++ {
				if (i-start)%4096 == 0 && ctx.Err() != nil {
					return
				}
				if tris[i].drop {
					continue
				}
				hidden[i] = triangleHidden(bvh, int32(i), &ts[i], eps, far)
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	n := 0
	for i, h := range hidden {
		if h {
			tris[i].drop = true
			n++
		}
	}
	return n, nil
}

// triangleHidden reports whether every ray from t's centre, along its normal both ways and along hiddenDirs, meets another triangle within far.
func triangleHidden(bvh *scenecore7.SurfaceBVH, self int32, t *[3][3]float64, eps, far float64) bool {
	var c [3]float64
	for a := range 3 {
		c[a] = (t[0][a] + t[1][a] + t[2][a]) / 3
	}
	n := scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
	if l := scenecore4.Vec3Len(n); l > 0 {
		n = scenesculpt.Scale3(n, 1/l)
		if !bvh.AnyHit(c, n, eps, far, self) || !bvh.AnyHit(c, scenesculpt.Scale3(n, -1), eps, far, self) {
			return false
		}
	}
	for _, d := range hiddenDirs {
		if !bvh.AnyHit(c, d, eps, far, self) {
			return false
		}
	}
	return true
}

// dropUnseen drops each triangle not yet dropped that none of o's viewpoints sees. Only the triangles left are drawn, so only they hide others; a side draws as its part's material says, and a material that is blended, cut out, transmissive or writes no depth hides nothing behind it.
func dropUnseen(ctx context.Context, objects [][]*cleanTri, o scenemeshvisible.Options) (scenemeshvisible.Report, error) {
	var live []*cleanTri
	var tris []scenemeshvisible.Tri
	var base int32
	for _, obj := range objects {
		next := base
		for _, t := range obj {
			for _, v := range t.v {
				next = max(next, base+v+1)
			}
			if t.drop {
				continue
			}
			m := &t.d.Parts[t.pi].Material
			live = append(live, t)
			tris = append(tris, scenemeshvisible.Tri{
				P:        t.pos,
				V:        [3]int32{base + t.v[0], base + t.v[1], base + t.v[2]},
				Front:    m.DoubleSided || !m.CullFront,
				Back:     m.DoubleSided || m.CullFront,
				Occludes: m.AlphaMode == render3d.AlphaOpaque && m.Transmission == 0 && m.DepthWrite != scenemodel.DepthWriteOff,
			})
		}
		base = next
	}
	keep, rep, err := scenemeshvisible.Keep(ctx, tris, o)
	if err != nil {
		return rep, fmt.Errorf("-visible-from: %w", err)
	}
	for i, k := range keep {
		if !k {
			live[i].drop = true
		}
	}
	return rep, nil
}

// applyCleanup rebuilds every part that lost triangles from those left, and removes the parts left with none.
func applyCleanup(b *scenemodel.Built, mm *MeshMutator, tris []*cleanTri) error {
	type partKey struct {
		D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
		Pi int                  `json:"-" yaml:"-" xml:"-"`
	}
	drops := map[partKey][]bool{}
	var keys []partKey
	for _, t := range tris {
		if !t.drop {
			continue
		}
		k := partKey{t.d, t.pi}
		mask, ok := drops[k]
		if !ok {
			mask = make([]bool, scenecore2.TriangleCount(t.d.Parts[t.pi].Mesh))
			drops[k] = mask
			keys = append(keys, k)
		}
		mask[t.tri] = true
	}
	emptied := map[*scenemodel.Drawable][]int{}
	for _, k := range keys {
		p := &k.D.Parts[k.Pi]
		m, vc, skin, ok := KeepTriangles(p.Mesh, p.VertexColors, p.Skin, drops[k])
		if !ok {
			emptied[k.D] = append(emptied[k.D], k.Pi)
			continue
		}
		if err := mm.Set(k.D, k.Pi, m, vc, skin, "-cleanup"); err != nil {
			return err
		}
	}
	for _, d := range b.Drawables {
		pis := emptied[d]
		slices.Sort(pis)
		for i := len(pis) - 1; i >= 0; i-- {
			d.Parts = slices.Delete(d.Parts, pis[i], pis[i]+1)
		}
	}
	return nil
}

// keepTriangles returns m without the triangles drop marks, indexed, with only the vertices the rest use and every per-vertex attribute, colour and joint influence of them; ok is false when no triangle is left.
func KeepTriangles(m render3d.Mesh, vc []math3d.Vec4, skin *scenemodel.PartSkin, drop []bool) (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin, bool) {
	n := len(m.Positions)
	remap := make([]int32, n)
	for i := range remap {
		remap[i] = -1
	}
	var src []int
	var idx []uint32
	t := 0
	scenecore2.ForEachTriangle(m, func(i0, i1, i2 int) {
		if t < len(drop) && drop[t] {
			t++
			return
		}
		t++
		for _, v := range [3]int{i0, i1, i2} {
			if remap[v] < 0 {
				remap[v] = int32(len(src))
				src = append(src, v)
			}
			idx = append(idx, uint32(remap[v]))
		}
	})
	if len(idx) == 0 {
		return render3d.Mesh{}, nil, nil, false
	}
	out := render3d.Mesh{Indices: idx}
	out.Positions = Pick(m.Positions, src, n)
	out.Normals = Pick(m.Normals, src, n)
	out.UVs = Pick(m.UVs, src, n)
	out.Colors = Pick(m.Colors, src, n)
	out.LinearColors = Pick(m.LinearColors, src, n)
	out.Tangents = Pick(m.Tangents, src, n)
	out.UV2s = Pick(m.UV2s, src, n)
	vc = Pick(vc, src, n)
	if skin != nil {
		skin = &scenemodel.PartSkin{Joints: Pick(skin.Joints, src, n), Weights: Pick(skin.Weights, src, n)}
	}
	return out, vc, skin, true
}

// pick returns the entries of vs at src, nil when vs is not one per vertex of the n vertices.
func Pick[T any](vs []T, src []int, n int) []T {
	if len(vs) != n {
		return nil
	}
	out := make([]T, len(src))
	for i, s := range src {
		out[i] = vs[s]
	}
	return out
}
