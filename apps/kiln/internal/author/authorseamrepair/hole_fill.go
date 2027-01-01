package authorseamrepair

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair/holepaint"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// HoleFillModeEarClip projects each boundary loop onto its Newell best-fit plane and triangulates via ear-clipping.
	HoleFillModeEarClip = "earclip"
	// HoleFillModeFan inserts a loop centroid vertex and emits a radial triangle fan.
	HoleFillModeFan = "fan"

	hfillPosWeldEps   = 1e-5
	hfillPosWeldEpsSq = hfillPosWeldEps * hfillPosWeldEps
	hfillCrossEps     = 1e-12
)

// HoleFillOptions configures HoleFillMesh and HoleFillBuilt (Blender Fill Holes / Cap Open Loops).
type HoleFillOptions struct {
	// Mode selects the cap triangulation strategy: "earclip" (default) or "fan".
	Mode string
	// MaxEdges limits filled loops to those with <= MaxEdges boundary edges (0 = unlimited).
	MaxEdges int
	// RecalcTangents regenerates glTF tangents on modified parts (or all parts when explicitly requested).
	RecalcTangents bool
	// Flip winds the caps the other way, facing into the mesh, with their normals reversed. A flipped cap runs each rim edge the same way as the face beside it, which kiln check counts as an inconsistent edge rather than an open one.
	Flip bool
	// skipSheets leaves out the outline of a flat sheet, such as a leaf card, which a cap would only double.
	skipSheets bool
	// paint gives the caps their place in the textures of the model; nil lays each over the whole of them.
	paint *holepaint.Painter
}

// DefaultHoleFillOptions returns the default hole-filling settings.
func DefaultHoleFillOptions() HoleFillOptions {
	return HoleFillOptions{
		Mode:           HoleFillModeEarClip,
		MaxEdges:       0,
		RecalcTangents: false,
	}
}

func (o *HoleFillOptions) Normalize() error {
	mode := strings.ToLower(strings.TrimSpace(o.Mode))
	if mode == "" {
		mode = HoleFillModeEarClip
	}
	switch mode {
	case HoleFillModeEarClip, HoleFillModeFan:
		o.Mode = mode
	default:
		return fmt.Errorf("holefill: unsupported mode %q (want %q or %q)", o.Mode, HoleFillModeEarClip, HoleFillModeFan)
	}
	if o.MaxEdges < 0 {
		return fmt.Errorf("holefill: max-edges must be >= 0, got %d", o.MaxEdges)
	}
	return nil
}

// HoleFillReport summarizes boundary loop detection and capping counts. An edge is open when one triangle has it and no other part has an open edge there too, with vertices at one place in the world taken as one, so neither a UV or normal seam nor the border between two materials is a hole.
type HoleFillReport struct {
	Mode         string `json:"mode"`
	MaxEdges     int    `json:"maxEdges"`
	Flip         bool   `json:"flip,omitempty"`
	HolesFound   int    `json:"holesFound"`
	HolesFilled  int    `json:"holesFilled"`
	HolesSkipped int    `json:"holesSkipped"`
	// LargestSkipped is the number of edges of the largest hole over MaxEdges, and Sheets how many open sheets kept their outline, a loose triangle included.
	LargestSkipped      int `json:"largestSkipped,omitempty"`
	Sheets              int `json:"sheets,omitempty"`
	TrianglesAdded      int `json:"trianglesAdded"`
	VerticesAdded       int `json:"verticesAdded"`
	BoundaryEdgesBefore int `json:"boundaryEdgesBefore"`
	BoundaryEdgesAfter  int `json:"boundaryEdgesAfter"`
}

// HoleFillMesh detects open boundary edge loops on a single render3d.Mesh and caps them into watertight geometry.
func HoleFillMesh(m render3d.Mesh, opts HoleFillOptions) (render3d.Mesh, HoleFillReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, HoleFillReport{}, err
	}
	sm := NewSeamMesh(m, nil, nil)
	rep := hfillParts([]*hfillPart{{sm: &sm}}, opts)
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// HoleFillBuilt detects and caps the open boundary loops of the visible drawable parts of b together, in place: a loop that runs along several parts is capped once, in the part that has most of its edges.
func HoleFillBuilt(b *scenemodel.Built, opts HoleFillOptions) (HoleFillReport, error) {
	if b == nil {
		return HoleFillReport{}, errors.New("holefill: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return HoleFillReport{}, err
	}

	var parts []*hfillPart
	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !authoruv.UvNodeChainVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			parts = append(parts, newHFillPart(&sm, d, pi))
		}
	}
	opts.paint = holepaint.New(b)
	rep := hfillParts(parts, opts)
	opts.paint.Finish()
	for _, hp := range parts {
		p := &hp.d.Parts[hp.pi]
		added := 3*len(hp.sm.Tris) > hfillCorners(&p.Mesh)
		if added || opts.RecalcTangents {
			p.Mesh, p.VertexColors, p.Skin = hp.sm.ToMesh()
		}
		if added {
			hfillPadMorphTargets(hp.d, hp.pi, len(p.Mesh.Positions))
		}
	}
	return rep, nil
}

// hfillCorners counts the corners of m's triangles.
func hfillCorners(m *render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3 * 3
	}
	return len(m.Positions) / 3 * 3
}

// hfillPart is a mesh part whose holes are filled together with the parts around it.
type hfillPart struct {
	sm *authormeshchair.SeamMesh
	d  *scenemodel.Drawable
	pi int
	// world places the part, nil where it stands as it is; toLocal is its inverse and mirrored says that it turns the winding round.
	world, toLocal *math3d.Mat4
	// pinched are the triangles that hfillPinch took out, by their number before it.
	pinched  []int
	mirrored bool
}

func newHFillPart(sm *authormeshchair.SeamMesh, d *scenemodel.Drawable, pi int) *hfillPart {
	p := &hfillPart{sm: sm, d: d, pi: pi}
	if d.Node == nil {
		return p
	}
	wm := d.Node.WorldMatrix()
	if inv, ok := wm.Inverse(); ok && wm != math3d.Mat4Identity() {
		p.world, p.toLocal, p.mirrored = &wm, &inv, wm.Det() < 0
	}
	return p
}

func (p *hfillPart) level() int {
	if p.d == nil {
		return 0
	}
	return p.d.LODLevel()
}

func (p *hfillPart) worldPos(v uint32) math3d.Vec3 {
	if p.world == nil {
		return p.sm.Positions[v]
	}
	return p.world.TransformPoint(p.sm.Positions[v])
}

type hfillCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type hfillCapEdge struct {
	from     uint32
	to       uint32
	part     int
	origFrom uint32
	tri      int
}

// hfillLoopVert is a corner of a loop, the vertex origIdx of part, with the triangle beside the edge that leaves it.
type hfillLoopVert struct {
	part    int
	origIdx uint32
	tri     int
}

// hfillGroupPositions numbers the places of positions, giving vertices within hfillPosWeldEps of each other one number.
func hfillGroupPositions(positions []math3d.Vec3) []uint32 {
	n := len(positions)
	parent := make([]int, n)
	for i := range n {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	unite := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}

	grid := make(map[hfillCellKey][]int, n)
	invEps := 1.0 / hfillPosWeldEps
	for i, p := range positions {
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		cx := int64(math.Floor(px * invEps))
		cy := int64(math.Floor(py * invEps))
		cz := int64(math.Floor(pz * invEps))
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					bucket := grid[hfillCellKey{cx + dx, cy + dy, cz + dz}]
					for _, j := range bucket {
						q := positions[j]
						ddx := px - float64(q.X)
						ddy := py - float64(q.Y)
						ddz := pz - float64(q.Z)
						if ddx*ddx+ddy*ddy+ddz*ddz <= hfillPosWeldEpsSq {
							unite(i, j)
						}
					}
				}
			}
		}
		key := hfillCellKey{cx, cy, cz}
		grid[key] = append(grid[key], i)
	}

	rootToCID := make(map[int]uint32, n)
	vertToGroup := make([]uint32, n)
	for i := range positions {
		r := find(i)
		cid, ok := rootToCID[r]
		if !ok {
			cid = uint32(len(rootToCID))
			rootToCID[r] = cid
		}
		vertToGroup[i] = cid
	}
	return vertToGroup
}

// hfillOpenEdges returns the edges only one triangle of its part has, where no other part has such an edge, turned round so a cap along them faces outward.
func hfillOpenEdges(parts []*hfillPart) []hfillCapEdge {
	var positions []math3d.Vec3
	for _, p := range parts {
		for v := range p.sm.Positions {
			positions = append(positions, p.worldPos(uint32(v)))
		}
	}
	groups := hfillGroupPositions(positions)

	var open []hfillCapEdge
	holders := map[[2]uint32]int{}
	base := 0
	for pi, p := range parts {
		at := groups[base : base+len(p.sm.Positions)]
		base += len(p.sm.Positions)
		type use struct {
			count int
			edge  hfillCapEdge
		}
		uses := make(map[[2]uint32]use, len(p.sm.Tris)*3/2)
		for ti, t := range p.sm.Tris {
			if p.mirrored {
				t[1], t[2] = t[2], t[1]
			}
			if at[t[0]] == at[t[1]] || at[t[1]] == at[t[2]] || at[t[2]] == at[t[0]] {
				continue
			}
			for k := range 3 {
				a, b := t[k], t[(k+1)%3]
				key := authormeshchair.U32EdgeKey(at[a], at[b])
				u := uses[key]
				u.count++
				u.edge = hfillCapEdge{from: at[b], to: at[a], part: pi, origFrom: b, tri: ti}
				uses[key] = u
			}
		}
		for key, u := range uses {
			if u.count == 1 {
				open = append(open, u.edge)
				holders[key]++
			}
		}
	}
	open = slices.DeleteFunc(open, func(e hfillCapEdge) bool { return holders[authormeshchair.U32EdgeKey(e.from, e.to)] > 1 })
	slices.SortFunc(open, func(a, b hfillCapEdge) int {
		return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})
	return open
}

func hfillExtractLoops(capEdges []hfillCapEdge) [][]hfillLoopVert {
	if len(capEdges) == 0 {
		return nil
	}

	outEdges := make(map[uint32][]int, len(capEdges))
	for i, e := range capEdges {
		outEdges[e.from] = append(outEdges[e.from], i)
	}

	used := make([]bool, len(capEdges))
	dead := make([]bool, len(capEdges))
	var loops [][]hfillLoopVert

	for startIdx := range capEdges {
		if used[startIdx] || dead[startIdx] {
			continue
		}

		var pathVerts []hfillLoopVert
		var pathEdges []int
		posInPath := make(map[uint32]int)

		eIdx := startIdx
		startVert := capEdges[startIdx].from

		for {
			e := capEdges[eIdx]
			posInPath[e.from] = len(pathVerts)
			pathVerts = append(pathVerts, hfillLoopVert{part: e.part, origIdx: e.origFrom, tri: e.tri})
			pathEdges = append(pathEdges, eIdx)
			used[eIdx] = true

			nextVert := e.to
			if idx, ok := posInPath[nextVert]; ok {
				loop := make([]hfillLoopVert, len(pathVerts)-idx)
				copy(loop, pathVerts[idx:])
				// Release prefix edges outside the closed cycle so they may participate in other loops.
				for _, pe := range pathEdges[:idx] {
					used[pe] = false
				}
				if len(loop) >= 3 {
					loops = append(loops, loop)
				}
				break
			}

			// Pick next unused outgoing edge deterministically; prefer closing directly back to startVert, then staying in the same part.
			nextEdge := -1
			for _, cand := range outEdges[nextVert] {
				if used[cand] || dead[cand] {
					continue
				}
				if capEdges[cand].to == startVert {
					nextEdge = cand
					break
				}
				if nextEdge < 0 || capEdges[nextEdge].part != e.part && capEdges[cand].part == e.part {
					nextEdge = cand
				}
			}
			if nextEdge < 0 {
				// Open chain (cannot close into a hole loop); release all but startIdx.
				for _, pe := range pathEdges {
					used[pe] = false
				}
				dead[startIdx] = true
				break
			}
			eIdx = nextEdge
		}
	}

	return loops
}

// hfillParts caps the holes of parts together, the parts of each LOD level apart from those of the others, which lie in the same place.
func hfillParts(parts []*hfillPart, opts HoleFillOptions) HoleFillReport {
	rep := HoleFillReport{Mode: opts.Mode, MaxEdges: opts.MaxEdges, Flip: opts.Flip}
	byLevel := map[int][]*hfillPart{}
	for _, p := range parts {
		byLevel[p.level()] = append(byLevel[p.level()], p)
	}
	for _, level := range slices.Sorted(maps.Keys(byLevel)) {
		ps := byLevel[level]
		open := hfillOpenEdges(ps)
		rep.BoundaryEdgesBefore += len(open)
		added := 0
		loops := hfillExtractLoops(open)
		if n := hfillPinch(ps, loops); n > 0 {
			rep.HolesFound += n
			rep.HolesFilled += n
			open = hfillOpenEdges(ps)
			loops = hfillExtractLoops(open)
		}
		for _, loop := range loops {
			if opts.skipSheets && hfillSheetOutline(ps, loop) {
				rep.Sheets++
				continue
			}
			rep.HolesFound++
			if opts.MaxEdges > 0 && len(loop) > opts.MaxEdges {
				rep.LargestSkipped = max(rep.LargestSkipped, len(loop))
				rep.HolesSkipped++
				continue
			}
			verts, tris := hfillCapLoop(ps, loop, opts)
			if tris == 0 {
				rep.HolesSkipped++
				continue
			}
			rep.HolesFilled++
			rep.VerticesAdded += verts
			added += tris
		}
		rep.TrianglesAdded += added
		if added > 0 {
			open = hfillOpenEdges(ps)
		}
		rep.BoundaryEdgesAfter += len(open)
	}
	if opts.RecalcTangents {
		for _, p := range parts {
			hfillRefreshTangents(p.sm)
		}
	}
	return rep
}

// hfillPinch closes the loops that have a length but no width, by drawing their corners together in one point, and returns how many it closed. Such a loop is a point that came apart, as the pole of a scanned or noisy ball whose triangles each have a tip of their own; a cap over it would have no area. A loop longer than the triangles around it is a crack rather than a point and stays.
func hfillPinch(parts []*hfillPart, loops [][]hfillLoopVert) int {
	first := make([]int, len(parts)+1)
	for i, p := range parts {
		first[i+1] = first[i] + len(p.sm.Positions)
	}
	var places []uint32
	var world []math3d.Vec3
	place := func(lv hfillLoopVert) uint32 { return places[first[lv.part]+int(lv.origIdx)] }

	// groups are the pinched loops by the smallest place in them, those that meet in a corner as one.
	var groups []map[uint32]bool
	closed := 0
	for _, loop := range loops {
		pts := make([][3]float64, len(loop))
		around := 0.0
		for i, lv := range loop {
			p := parts[lv.part]
			pts[i] = hfillVec64(p.worldPos(lv.origIdx))
			// The longest side of the triangle beside the edge leads away from the loop.
			t := p.sm.Tris[lv.tri]
			a, b, c := hfillVec64(p.worldPos(t[0])), hfillVec64(p.worldPos(t[1])), hfillVec64(p.worldPos(t[2]))
			around += math.Sqrt(max(distSq3(a, b), distSq3(b, c), distSq3(c, a)))
		}
		length := 0.0
		for _, p := range pts {
			length = max(length, 2*math.Sqrt(distSq3(p, pts[0])))
		}
		if !hfillFlatLoop(pts) || length > around/float64(len(loop)) {
			continue
		}
		if places == nil {
			for _, p := range parts {
				for v := range p.sm.Positions {
					world = append(world, p.worldPos(uint32(v)))
				}
			}
			places = hfillGroupPositions(world)
		}
		closed++
		in := map[uint32]bool{}
		for _, lv := range loop {
			in[place(lv)] = true
		}
		kept := groups[:0]
		for _, g := range groups {
			meets := false
			for c := range in {
				meets = meets || g[c]
			}
			if !meets {
				kept = append(kept, g)
				continue
			}
			for c := range g {
				in[c] = true
			}
		}
		groups = append(kept, in)
	}
	for _, g := range groups {
		var sum [3]float64
		seen := map[uint32]bool{}
		for i, at := range places {
			if g[at] && !seen[at] {
				seen[at] = true
				p := hfillVec64(world[i])
				sum = [3]float64{sum[0] + p[0], sum[1] + p[1], sum[2] + p[2]}
			}
		}
		k := 1 / float64(len(seen))
		middle := math3d.Vec3{X: float32(sum[0] * k), Y: float32(sum[1] * k), Z: float32(sum[2] * k)}
		for pi, p := range parts {
			hfillDrawTogether(p, places[first[pi]:first[pi+1]], g, middle)
		}
	}
	return closed
}

// hfillDrawTogether moves the vertices of p at the places of in to middle, in the world, joins those with the same texture coordinates and drops the triangles that lose their area.
func hfillDrawTogether(p *hfillPart, places []uint32, in map[uint32]bool, middle math3d.Vec3) {
	sm := p.sm
	if p.toLocal != nil {
		middle = p.toLocal.TransformPoint(middle)
	}
	into := map[[2]math3d.Vec2]uint32{}
	to := make([]uint32, len(sm.Positions))
	moved := false
	for v := range to {
		to[v] = uint32(v)
		if !in[places[v]] {
			continue
		}
		moved = true
		sm.Positions[v] = middle
		var uv [2]math3d.Vec2
		if len(sm.Uvs) == len(to) {
			uv[0] = sm.Uvs[v]
		}
		if len(sm.Uv2s) == len(to) {
			uv[1] = sm.Uv2s[v]
		}
		if first, ok := into[uv]; ok {
			to[v] = first
		} else {
			into[uv] = uint32(v)
		}
	}
	if !moved {
		return
	}
	tris := sm.Tris[:0]
	kept := make([]int, 0, len(sm.Tris))
	for i, t := range sm.Tris {
		inside := 0
		for k, v := range t {
			if in[places[v]] {
				inside++
			}
			t[k] = to[v]
		}
		if inside < 2 {
			tris = append(tris, t)
			kept = append(kept, i)
		} else {
			p.pinched = append(p.pinched, i)
		}
	}
	sm.Tris, sm.Faces = tris, meshfaces.Pick(sm.Faces, len(sm.Tris), kept)
}

func distSq3(a, b [3]float64) float64 {
	d := hfillSub3(a, b)
	return hfillDot3(d, d)
}

// hfillSheetOutline reports whether loop runs round a flat sheet: the triangles along it all lie in the plane a cap would, facing the other way. A hole in a flat wall has them facing the same way.
func hfillSheetOutline(parts []*hfillPart, loop []hfillLoopVert) bool {
	pts := make([][3]float64, len(loop))
	for i, lv := range loop {
		pts[i] = hfillVec64(parts[lv.part].worldPos(lv.origIdx))
	}
	n := hfillNewellNormal(pts)
	for _, lv := range loop {
		p := parts[lv.part]
		t := p.sm.Tris[lv.tri]
		tn, _ := authormeshchair.TriNormal64(p.worldPos(t[0]), p.worldPos(t[1]), p.worldPos(t[2]))
		facing := hfillDot3(n, tn)
		if p.mirrored {
			facing = -facing
		}
		if facing > -0.9999 {
			return false
		}
	}
	return true
}

func hfillVec64(p math3d.Vec3) [3]float64 {
	return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
}

// hfillFlatLoop reports whether pts all lie within hfillPosWeldEps of one line, as the rim of a crack does where one side has a vertex the other lacks, so there is no hole to see and a cap would have no area.
func hfillFlatLoop(pts [][3]float64) bool {
	sub := func(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	var axis [3]float64
	for _, p := range pts {
		if d := sub(p, pts[0]); hfillDot3(d, d) > hfillDot3(axis, axis) {
			axis = d
		}
	}
	for _, p := range pts {
		if c := authormeshchair.Cross64(axis, sub(p, pts[0])); math.Sqrt(hfillDot3(c, c)) > hfillPosWeldEps*math.Sqrt(hfillDot3(axis, axis)) {
			return false
		}
	}
	return true
}

// hfillCapLoop caps loop in the part that has most of its edges and returns the vertices and triangles added.
func hfillCapLoop(parts []*hfillPart, loop []hfillLoopVert, opts HoleFillOptions) (vertsAdded, trisAdded int) {
	k := len(loop)
	if k < 3 {
		return 0, 0
	}
	mode, flip := opts.Mode, opts.Flip
	held := map[int]int{}
	owner := loop[0].part
	for _, lv := range loop {
		held[lv.part]++
	}
	for pi, n := range held {
		if n > held[owner] || n == held[owner] && pi < owner {
			owner = pi
		}
	}
	part := parts[owner]
	sm := part.sm
	rim := hfillRim(parts, loop, part.mirrored)
	if part.mirrored {
		loop = slices.Clone(loop)
		slices.Reverse(loop)
	}

	pts := make([][3]float64, k)
	var center [3]float64
	for i, lv := range loop {
		p := parts[lv.part].sm.Positions[lv.origIdx]
		if lv.part != owner {
			p = parts[lv.part].worldPos(lv.origIdx)
			if part.toLocal != nil {
				p = part.toLocal.TransformPoint(p)
			}
		}
		pts[i] = hfillVec64(p)
		center[0] += pts[i][0]
		center[1] += pts[i][1]
		center[2] += pts[i][2]
	}
	if hfillFlatLoop(pts) {
		return 0, 0
	}
	invK := 1.0 / float64(k)
	center[0] *= invK
	center[1] *= invK
	center[2] *= invK

	normal := hfillNewellNormal(pts)
	tangentU, tangentV := hfillPlaneBasis(normal)

	// Project loop vertices to 2D plane coordinates and compute uniform planar UV bounds.
	uv2d := make([][2]float64, k)
	minU, maxU := math.Inf(1), math.Inf(-1)
	minV, maxV := math.Inf(1), math.Inf(-1)
	for i, p := range pts {
		rel := [3]float64{p[0] - center[0], p[1] - center[1], p[2] - center[2]}
		u := hfillDot3(rel, tangentU)
		v := hfillDot3(rel, tangentV)
		uv2d[i] = [2]float64{u, v}
		minU, maxU = min(minU, u), max(maxU, u)
		minV, maxV = min(minV, v), max(maxV, v)
	}
	span := math.Max(maxU-minU, maxV-minV)
	if span < 1e-9 {
		span = 1.0
	}

	n32 := math3d.Vec3{X: float32(normal[0]), Y: float32(normal[1]), Z: float32(normal[2])}
	t32 := math3d.Vec4{X: float32(tangentU[0]), Y: float32(tangentU[1]), Z: float32(tangentU[2]), W: 1}
	if flip {
		// The cap faces into the mesh: its normal turns round, and U and the tangent with it so that it reads unmirrored from there.
		n32 = n32.Neg()
		t32.X, t32.Y, t32.Z = -t32.X, -t32.Y, -t32.Z
	}
	// V points down in the image.
	capUV := func(u, v float64) math3d.Vec2 {
		u -= minU
		if flip {
			u = maxU - minU - u
		}
		return math3d.Vec2{X: float32(u / span), Y: float32((maxV - v) / span)}
	}
	vertsBefore, trisBefore := len(sm.Positions), len(sm.Tris)

	// The corner k is the middle of the hole.
	var capTris [][3]int
	if mode == HoleFillModeFan {
		for i := range k {
			capTris = append(capTris, [3]int{k, i, (i + 1) % k})
		}
	} else {
		capTris = hfillSplitSlivers(uv2d, hfillEarClip2D(uv2d))
	}
	uvs := make([]math3d.Vec2, k+1)
	for i, p := range uv2d {
		uvs[i] = capUV(p[0], p[1])
	}
	uvs[k] = capUV(0, 0)
	smooth := opts.paint != nil && !flip && hfillSmoothRim(parts, loop, part, normal)
	inChart := false
	if opts.paint != nil && part.d != nil && len(sm.Uvs) == len(sm.Positions) {
		if at, chart, ok := opts.paint.Cap(&part.d.Parts[part.pi], rim, uv2d, capTris); ok {
			uvs, inChart = at, chart
		}
	}

	// Emit dedicated cap perimeter vertices so existing mesh normals, UVs and tangents stay untouched, but for a cap that goes on with all of them.
	capVerts := make([]uint32, k)
	origVerts := make([]uint32, k)
	for i, lv := range loop {
		origVerts[i] = lv.origIdx
		if lv.part != owner {
			origVerts[i] = hfillNearestOwn(loop, pts, owner, i)
		}
		if smooth && inChart && lv.part == owner {
			capVerts[i] = origVerts[i]
			continue
		}
		n := n32
		if smooth {
			n = hfillRimNormal(parts, lv, part)
		}
		capVerts[i] = hfillAppendCapVertex(sm, origVerts[i], pts[i], n, uvs[i], t32)
		// A vertex of another part of the same skinned object has joints and weights of its own to follow.
		if from := parts[lv.part]; lv.part != owner && from.d == part.d && sm.Skin != nil && from.sm.Skin != nil {
			sm.Skin.Joints[capVerts[i]] = from.sm.Skin.Joints[lv.origIdx]
			sm.Skin.Weights[capVerts[i]] = from.sm.Skin.Weights[lv.origIdx]
		}
	}

	if mode == HoleFillModeFan {
		capVerts = append(capVerts, hfillAppendCentroidVertex(sm, origVerts, center, n32, uvs[k], t32))
	}
	for _, t := range capTris {
		sm.Tris = append(sm.Tris, [3]uint32{capVerts[t[0]], capVerts[t[1]], capVerts[t[2]]})
	}
	added := []uint32{uint32(len(sm.Tris)-trisBefore) + 2}
	if mode == HoleFillModeFan {
		added = slices.Repeat([]uint32{3}, k)
	}
	sm.Faces = meshfaces.Extend(sm.Faces, trisBefore, added...)
	if flip {
		for i := trisBefore; i < len(sm.Tris); i++ {
			sm.Tris[i][1], sm.Tris[i][2] = sm.Tris[i][2], sm.Tris[i][1]
		}
	}

	return len(sm.Positions) - vertsBefore, len(sm.Tris) - trisBefore
}

// hfillRim lists the edges of loop with the faces beside them, for the corners of the loop as it runs, or with reversed as it runs backwards.
func hfillRim(parts []*hfillPart, loop []hfillLoopVert, reversed bool) []holepaint.Edge {
	k := len(loop)
	rim := make([]holepaint.Edge, 0, k)
	for i, lv := range loop {
		p := parts[lv.part]
		if p.d == nil || len(p.sm.Uvs) != len(p.sm.Positions) {
			continue
		}
		t := p.sm.Tris[lv.tri]
		at := slices.Index(t[:], lv.origIdx)
		if at < 0 {
			continue
		}
		// The rim runs against the winding of the face, so it goes on to the corner before this one, or after it where the part is mirrored.
		to, in := t[(at+2)%3], t[(at+1)%3]
		if p.mirrored {
			to, in = in, to
		}
		e := holepaint.Edge{Part: &p.d.Parts[p.pi], UVs: [3]math3d.Vec2{p.sm.Uvs[lv.origIdx], p.sm.Uvs[to], p.sm.Uvs[in]}, I: i, J: (i + 1) % k}
		if reversed {
			e.UVs[0], e.UVs[1] = e.UVs[1], e.UVs[0]
			e.I, e.J = k-1-e.J, k-1-e.I
		}
		rim = append(rim, e)
	}
	return rim
}

// hfillRimNormal is the normal of the surface at lv in the space of owner.
func hfillRimNormal(parts []*hfillPart, lv hfillLoopVert, owner *hfillPart) math3d.Vec3 {
	from := parts[lv.part]
	n := from.sm.Normals[lv.origIdx]
	if from == owner {
		return n
	}
	if from.toLocal != nil {
		n = from.toLocal.Mat3().Transpose().MulVec3(n)
	}
	if owner.world != nil {
		n = owner.world.Mat3().Transpose().MulVec3(n)
	}
	return n.Norm()
}

// hfillSmoothRim reports whether the surface around loop goes on over the hole, its normals near normal, that of the cap, all the way round. Such a cap is shaded with them; one across an open end is flat.
func hfillSmoothRim(parts []*hfillPart, loop []hfillLoopVert, owner *hfillPart, normal [3]float64) bool {
	sum := 0.0
	for _, lv := range loop {
		if sm := parts[lv.part].sm; len(sm.Normals) != len(sm.Positions) {
			return false
		}
		d := hfillDot3(hfillVec64(hfillRimNormal(parts, lv, owner)), normal)
		if d < 0.5 {
			return false
		}
		sum += d
	}
	return sum > 0.8*float64(len(loop))
}

// hfillNearestOwn returns the vertex of owner on loop nearest to its corner i, whose attributes a cap vertex there takes.
func hfillNearestOwn(loop []hfillLoopVert, pts [][3]float64, owner, i int) uint32 {
	best, bestSq := uint32(0), math.Inf(1)
	for j, lv := range loop {
		d := [3]float64{pts[j][0] - pts[i][0], pts[j][1] - pts[i][1], pts[j][2] - pts[i][2]}
		if dSq := hfillDot3(d, d); lv.part == owner && dSq < bestSq {
			best, bestSq = lv.origIdx, dSq
		}
	}
	return best
}

func hfillAppendCapVertex(sm *authormeshchair.SeamMesh, origIdx uint32, pos [3]float64, normal math3d.Vec3, uv math3d.Vec2, tangent math3d.Vec4) uint32 {
	out := uint32(len(sm.Positions))
	sm.Positions = append(sm.Positions, math3d.Vec3{
		X: float32(pos[0]),
		Y: float32(pos[1]),
		Z: float32(pos[2]),
	})
	if len(sm.Normals) > 0 {
		sm.Normals = append(sm.Normals, normal)
	}
	if len(sm.Uvs) > 0 {
		sm.Uvs = append(sm.Uvs, uv)
	}
	if len(sm.Uv2s) > 0 {
		sm.Uv2s = append(sm.Uv2s, uv)
	}
	if len(sm.Colors) > 0 {
		sm.Colors = append(sm.Colors, sm.Colors[origIdx])
	}
	if len(sm.LinearColors) > 0 {
		sm.LinearColors = append(sm.LinearColors, sm.LinearColors[origIdx])
	}
	if len(sm.Tangents) > 0 {
		sm.Tangents = append(sm.Tangents, tangent)
	}
	if len(sm.VertexColors) > 0 {
		sm.VertexColors = append(sm.VertexColors, sm.VertexColors[origIdx])
	}
	if sm.Skin != nil {
		sm.Skin.Joints = append(sm.Skin.Joints, sm.Skin.Joints[origIdx])
		sm.Skin.Weights = append(sm.Skin.Weights, sm.Skin.Weights[origIdx])
	}
	return out
}

func hfillAppendCentroidVertex(sm *authormeshchair.SeamMesh, origVerts []uint32, pos [3]float64, normal math3d.Vec3, uv math3d.Vec2, tangent math3d.Vec4) uint32 {
	out := uint32(len(sm.Positions))
	k := float64(len(origVerts))

	sm.Positions = append(sm.Positions, math3d.Vec3{
		X: float32(pos[0]),
		Y: float32(pos[1]),
		Z: float32(pos[2]),
	})
	if len(sm.Normals) > 0 {
		sm.Normals = append(sm.Normals, normal)
	}
	if len(sm.Uvs) > 0 {
		sm.Uvs = append(sm.Uvs, uv)
	}
	if len(sm.Uv2s) > 0 {
		sm.Uv2s = append(sm.Uv2s, uv)
	}
	if len(sm.Colors) > 0 {
		var r, g, b, a float64
		for _, idx := range origVerts {
			c := uint32(sm.Colors[idx])
			r += float64((c >> 24) & 0xff)
			g += float64((c >> 16) & 0xff)
			b += float64((c >> 8) & 0xff)
			a += float64(c & 0xff)
		}
		packed := (uint32(math.Round(r/k)) << 24) |
			(uint32(math.Round(g/k)) << 16) |
			(uint32(math.Round(b/k)) << 8) |
			uint32(math.Round(a/k))
		sm.Colors = append(sm.Colors, core.Color(packed))
	}
	if len(sm.LinearColors) > 0 {
		var x, y, z, w float64
		for _, idx := range origVerts {
			c := sm.LinearColors[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		sm.LinearColors = append(sm.LinearColors, math3d.Vec4{
			X: float32(x / k), Y: float32(y / k), Z: float32(z / k), W: float32(w / k),
		})
	}
	if len(sm.Tangents) > 0 {
		sm.Tangents = append(sm.Tangents, tangent)
	}
	if len(sm.VertexColors) > 0 {
		var x, y, z, w float64
		for _, idx := range origVerts {
			c := sm.VertexColors[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		sm.VertexColors = append(sm.VertexColors, math3d.Vec4{
			X: float32(x / k), Y: float32(y / k), Z: float32(z / k), W: float32(w / k),
		})
	}
	if sm.Skin != nil {
		j, w := hfillAverageSkin(sm.Skin, origVerts)
		sm.Skin.Joints = append(sm.Skin.Joints, j)
		sm.Skin.Weights = append(sm.Skin.Weights, w)
	}
	return out
}

func hfillAverageSkin(skin *scenemodel.PartSkin, verts []uint32) ([4]uint16, math3d.Vec4) {
	weights := make(map[uint16]float64, 8)
	for _, idx := range verts {
		j := skin.Joints[idx]
		w := skin.Weights[idx]
		ws := [4]float32{w.X, w.Y, w.Z, w.W}
		for slot := range 4 {
			if ws[slot] > 0 {
				weights[j[slot]] += float64(ws[slot])
			}
		}
	}
	type jw struct {
		joint  uint16
		weight float64
	}
	list := make([]jw, 0, len(weights))
	for j, w := range weights {
		list = append(list, jw{joint: j, weight: w})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].weight != list[j].weight {
			return list[i].weight > list[j].weight
		}
		return list[i].joint < list[j].joint
	})
	if len(list) > 4 {
		list = list[:4]
	}
	var sum float64
	for _, item := range list {
		sum += item.weight
	}
	var outJ [4]uint16
	var outW [4]float32
	if sum <= 0 {
		return outJ, math3d.Vec4{X: 1}
	}
	for i, item := range list {
		outJ[i] = item.joint
		outW[i] = float32(item.weight / sum)
	}
	return outJ, math3d.Vec4{X: outW[0], Y: outW[1], Z: outW[2], W: outW[3]}
}

func hfillNewellNormal(pts [][3]float64) [3]float64 {
	k := len(pts)
	var nx, ny, nz float64
	for i := range k {
		a := pts[i]
		b := pts[(i+1)%k]
		nx += (a[1] - b[1]) * (a[2] + b[2])
		ny += (a[2] - b[2]) * (a[0] + b[0])
		nz += (a[0] - b[0]) * (a[1] + b[1])
	}
	if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > hfillCrossEps {
		return [3]float64{nx / l, ny / l, nz / l}
	}
	// Fallback: first non-collinear triple.
	for i := 1; i+1 < k; i++ {
		e1 := hfillSub3(pts[i], pts[0])
		e2 := hfillSub3(pts[i+1], pts[0])
		c := hfillCross3(e1, e2)
		if l := math.Sqrt(hfillDot3(c, c)); l > hfillCrossEps {
			return [3]float64{c[0] / l, c[1] / l, c[2] / l}
		}
	}
	return [3]float64{0, 1, 0}
}

func hfillPlaneBasis(normal [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{1, 0, 0}
	if math.Abs(normal[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	u := hfillCross3(normal, ref)
	ul := math.Sqrt(hfillDot3(u, u))
	if ul > hfillCrossEps {
		u = [3]float64{u[0] / ul, u[1] / ul, u[2] / ul}
	} else {
		u = [3]float64{1, 0, 0}
	}
	v := hfillCross3(normal, u)
	vl := math.Sqrt(hfillDot3(v, v))
	if vl > hfillCrossEps {
		v = [3]float64{v[0] / vl, v[1] / vl, v[2] / vl}
	}
	return u, v
}

func hfillEarClip2D(pts [][2]float64) [][3]int {
	k := len(pts)
	if k < 3 {
		return nil
	}
	if k == 3 {
		return [][3]int{{0, 1, 2}}
	}

	var area2 float64
	for i := range k {
		a := pts[i]
		b := pts[(i+1)%k]
		area2 += a[0]*b[1] - b[0]*a[1]
	}
	orient := 1.0
	if area2 < 0 {
		orient = -1.0
	}

	ring := make([]int, k)
	for i := range k {
		ring[i] = i
	}

	tris := make([][3]int, 0, k-2)
	for len(ring) > 3 {
		n := len(ring)
		bestIdx := -1
		bestQuality := -1.0

		for i := range n {
			a := ring[(i-1+n)%n]
			b := ring[i]
			c := ring[(i+1)%n]
			cr := orient * hfillCross2D(pts[a], pts[b], pts[c])
			if cr <= hfillCrossEps {
				continue
			}
			if hfillEarContainsOther(pts, ring, a, b, c, orient) {
				continue
			}
			q := hfillTriQuality2D(pts[a], pts[b], pts[c], cr)
			if q > bestQuality {
				bestQuality = q
				bestIdx = i
			}
		}

		if bestIdx < 0 {
			// Fallback for degenerate/collinear or twisted projections: pick the best non-reflex ear.
			bestScore := math.Inf(-1)
			for i := range n {
				a := ring[(i-1+n)%n]
				b := ring[i]
				c := ring[(i+1)%n]
				cr := orient * hfillCross2D(pts[a], pts[b], pts[c])
				if cr > bestScore {
					bestScore = cr
					bestIdx = i
				}
			}
		}

		a := ring[(bestIdx-1+n)%n]
		b := ring[bestIdx]
		c := ring[(bestIdx+1)%n]
		tris = append(tris, [3]int{a, b, c})
		ring = slices.Delete(ring, bestIdx, bestIdx+1)
	}

	tris = append(tris, [3]int{ring[0], ring[1], ring[2]})
	return tris
}

// hfillSliver returns the corner of t, its place in t, that lies within hfillPosWeldEps of the line through the other two, or -1 when t is no such sliver.
func hfillSliver(pts [][2]float64, t [3]int) int {
	mid, long := 0, 0.0
	for k := range 3 {
		if d := hfillDistSq2D(pts[t[(k+1)%3]], pts[t[(k+2)%3]]); d > long {
			mid, long = k, d
		}
	}
	if math.Abs(hfillCross2D(pts[t[0]], pts[t[1]], pts[t[2]])) > hfillPosWeldEps*math.Sqrt(long) {
		return -1
	}
	return mid
}

// hfillSplitSlivers rids tris, a triangulation of the polygon pts, of the triangles without area that ear clipping leaves where three corners lie on one line, give or take the rounding of their coordinates: the corner between the other two moves to the triangle across the long side, which it splits.
func hfillSplitSlivers(pts [][2]float64, tris [][3]int) [][3]int {
	var slivers []int
	for i, t := range tris {
		if hfillSliver(pts, t) >= 0 {
			slivers = append(slivers, i)
		}
	}
	// A sliver beside another one waits until that one is gone, so every step leaves one less.
	for done := false; !done; {
		done = true
		slivers = slices.DeleteFunc(slivers, func(i int) bool {
			k := hfillSliver(pts, tris[i])
			mid, a, b := tris[i][k], tris[i][(k+1)%3], tris[i][(k+2)%3]
			for j, o := range tris {
				for q := range 3 {
					if o[q] != b || o[(q+1)%3] != a || hfillSliver(pts, o) >= 0 {
						continue
					}
					far := o[(q+2)%3]
					tris[i], tris[j] = [3]int{b, mid, far}, [3]int{mid, a, far}
					done = false
					return true
				}
			}
			return false
		})
	}
	return tris
}

func hfillEarContainsOther(pts [][2]float64, ring []int, a, b, c int, orient float64) bool {
	pa, pb, pc := pts[a], pts[b], pts[c]
	for _, d := range ring {
		if d == a || d == b || d == c {
			continue
		}
		pd := pts[d]
		if hfillDistSq2D(pd, pa) <= 1e-18 || hfillDistSq2D(pd, pb) <= 1e-18 || hfillDistSq2D(pd, pc) <= 1e-18 {
			continue
		}
		c1 := orient * hfillCross2D(pa, pb, pd)
		c2 := orient * hfillCross2D(pb, pc, pd)
		c3 := orient * hfillCross2D(pc, pa, pd)
		if c1 >= -hfillCrossEps && c2 >= -hfillCrossEps && c3 >= -hfillCrossEps {
			return true
		}
	}
	return false
}

func hfillTriQuality2D(a, b, c [2]float64, area2 float64) float64 {
	denom := hfillDistSq2D(a, b) + hfillDistSq2D(b, c) + hfillDistSq2D(c, a)
	if denom <= 1e-24 {
		return 0
	}
	return area2 / denom
}

func hfillCross2D(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func hfillDistSq2D(a, b [2]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	return dx*dx + dy*dy
}

func hfillSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func hfillDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func hfillCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func hfillRefreshTangents(sm *authormeshchair.SeamMesh) {
	if len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) {
		tmp, _, _ := sm.ToMesh()
		if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
			sm.Tangents = tmp.Tangents
			return
		}
	}
}

func hfillPadMorphTargets(d *scenemodel.Drawable, partIdx, targetLen int) {
	morphs := d.MorphTargets(partIdx)
	if len(morphs) == 0 {
		return
	}
	changed := false
	for i := range morphs {
		mt := &morphs[i]
		if len(mt.Positions) > 0 && len(mt.Positions) < targetLen {
			pad := make([]math3d.Vec3, targetLen-len(mt.Positions))
			mt.Positions = append(mt.Positions, pad...)
			changed = true
		}
		if len(mt.Normals) > 0 && len(mt.Normals) < targetLen {
			pad := make([]math3d.Vec3, targetLen-len(mt.Normals))
			mt.Normals = append(mt.Normals, pad...)
			changed = true
		}
	}
	if changed {
		_ = d.SetMorphTargets(partIdx, morphs)
	}
}
