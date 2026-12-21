package authorseamrepair

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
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
	// Flip winds the caps the other way, facing into the mesh, with their normals reversed. A flipped cap runs each rim edge the same way as the face beside it, so BoundaryEdgesAfter still counts those edges as open.
	Flip bool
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

// HoleFillReport summarizes boundary loop detection and capping counts.
type HoleFillReport struct {
	Mode                string `json:"mode"`
	MaxEdges            int    `json:"maxEdges"`
	Flip                bool   `json:"flip,omitempty"`
	HolesFound          int    `json:"holesFound"`
	HolesFilled         int    `json:"holesFilled"`
	HolesSkipped        int    `json:"holesSkipped"`
	TrianglesAdded      int    `json:"trianglesAdded"`
	VerticesAdded       int    `json:"verticesAdded"`
	BoundaryEdgesBefore int    `json:"boundaryEdgesBefore"`
	BoundaryEdgesAfter  int    `json:"boundaryEdgesAfter"`
}

// HoleFillMesh detects open boundary edge loops on a single render3d.Mesh and caps them into watertight geometry.
func HoleFillMesh(m render3d.Mesh, opts HoleFillOptions) (render3d.Mesh, HoleFillReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, HoleFillReport{}, err
	}
	sm := NewSeamMesh(m, nil, nil)
	rep := hfillSeamMesh(&sm, opts)
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// HoleFillBuilt detects and caps open boundary loops on every visible drawable part of b in place.
func HoleFillBuilt(b *scenemodel.Built, opts HoleFillOptions) (HoleFillReport, error) {
	if b == nil {
		return HoleFillReport{}, errors.New("holefill: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return HoleFillReport{}, err
	}

	total := HoleFillReport{
		Mode:     opts.Mode,
		MaxEdges: opts.MaxEdges,
		Flip:     opts.Flip,
	}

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
			rep := hfillSeamMesh(&sm, opts)

			if rep.TrianglesAdded > 0 || opts.RecalcTangents {
				p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
				if rep.VerticesAdded > 0 {
					hfillPadMorphTargets(d, pi, len(p.Mesh.Positions))
				}
			}

			total.HolesFound += rep.HolesFound
			total.HolesFilled += rep.HolesFilled
			total.HolesSkipped += rep.HolesSkipped
			total.TrianglesAdded += rep.TrianglesAdded
			total.VerticesAdded += rep.VerticesAdded
			total.BoundaryEdgesBefore += rep.BoundaryEdgesBefore
			total.BoundaryEdgesAfter += rep.BoundaryEdgesAfter
		}
	}

	return total, nil
}

type hfillCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type hfillEdgeKey struct {
	A, B uint32 `json:"-" yaml:"-" xml:"-"`
}

type hfillCapEdge struct {
	from     uint32
	to       uint32
	origFrom uint32
}

type hfillLoopVert struct {
	cid     uint32
	origIdx uint32
}

type hfillSpatialGroups struct {
	vertToGroup []uint32
	groupPos    [][3]float64
	groupRep    []uint32
}

func hfillGroupPositions(positions []math3d.Vec3) hfillSpatialGroups {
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
	var groupPos [][3]float64
	var groupRep []uint32

	for i, p := range positions {
		r := find(i)
		cid, ok := rootToCID[r]
		if !ok {
			cid = uint32(len(groupPos))
			rootToCID[r] = cid
			groupPos = append(groupPos, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
			groupRep = append(groupRep, uint32(i))
		}
		vertToGroup[i] = cid
	}

	return hfillSpatialGroups{
		vertToGroup: vertToGroup,
		groupPos:    groupPos,
		groupRep:    groupRep,
	}
}

func hfillCollectBoundaryCapEdges(tris [][3]uint32, sg hfillSpatialGroups) ([]hfillCapEdge, int) {
	heCount := make(map[hfillEdgeKey]int, len(tris)*3)
	heOrigDest := make(map[hfillEdgeKey]uint32, len(tris)*3)

	for _, t := range tris {
		c0 := sg.vertToGroup[t[0]]
		c1 := sg.vertToGroup[t[1]]
		c2 := sg.vertToGroup[t[2]]
		if c0 == c1 || c1 == c2 || c2 == c0 {
			continue
		}
		edges := [3][2]uint32{{c0, c1}, {c1, c2}, {c2, c0}}
		destOrig := [3]uint32{t[1], t[2], t[0]}
		for i, e := range edges {
			k := hfillEdgeKey{A: e[0], B: e[1]}
			heCount[k]++
			if _, exists := heOrigDest[k]; !exists {
				heOrigDest[k] = destOrig[i]
			}
		}
	}

	var capEdges []hfillCapEdge
	for k, cnt := range heCount {
		if cnt <= 0 {
			continue
		}
		opp := hfillEdgeKey{A: k.B, B: k.A}
		if heCount[opp] == 0 {
			// Reverse directed boundary half-edge (a -> b) to (b -> a) so cap winding is outward.
			capEdges = append(capEdges, hfillCapEdge{
				from:     k.B,
				to:       k.A,
				origFrom: heOrigDest[k],
			})
		}
	}

	sort.Slice(capEdges, func(i, j int) bool {
		if capEdges[i].from != capEdges[j].from {
			return capEdges[i].from < capEdges[j].from
		}
		return capEdges[i].to < capEdges[j].to
	})

	return capEdges, len(capEdges)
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
			pathVerts = append(pathVerts, hfillLoopVert{cid: e.from, origIdx: e.origFrom})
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

			// Pick next unused outgoing edge deterministically; prefer closing directly back to startVert.
			nextEdge := -1
			for _, cand := range outEdges[nextVert] {
				if used[cand] || dead[cand] {
					continue
				}
				if capEdges[cand].to == startVert {
					nextEdge = cand
					break
				}
				if nextEdge < 0 {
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

func hfillSeamMesh(sm *authormeshchair.SeamMesh, opts HoleFillOptions) HoleFillReport {
	rep := HoleFillReport{
		Mode:     opts.Mode,
		MaxEdges: opts.MaxEdges,
		Flip:     opts.Flip,
	}
	if len(sm.Positions) == 0 || len(sm.Tris) == 0 {
		return rep
	}

	sg := hfillGroupPositions(sm.Positions)
	capEdges, beforeCount := hfillCollectBoundaryCapEdges(sm.Tris, sg)
	rep.BoundaryEdgesBefore = beforeCount

	loops := hfillExtractLoops(capEdges)
	rep.HolesFound = len(loops)

	vertsBefore := len(sm.Positions)
	trisBefore := len(sm.Tris)

	for _, loop := range loops {
		if opts.MaxEdges > 0 && len(loop) > opts.MaxEdges {
			rep.HolesSkipped++
			continue
		}
		added := hfillCapLoop(sm, loop, sg, opts.Mode, opts.Flip)
		if added > 0 {
			rep.HolesFilled++
		}
	}

	rep.VerticesAdded = len(sm.Positions) - vertsBefore
	rep.TrianglesAdded = len(sm.Tris) - trisBefore

	if rep.TrianglesAdded > 0 {
		sgAfter := hfillGroupPositions(sm.Positions)
		_, afterCount := hfillCollectBoundaryCapEdges(sm.Tris, sgAfter)
		rep.BoundaryEdgesAfter = afterCount
	} else {
		rep.BoundaryEdgesAfter = rep.BoundaryEdgesBefore
	}

	if opts.RecalcTangents {
		hfillRefreshTangents(sm)
	}

	return rep
}

func hfillCapLoop(sm *authormeshchair.SeamMesh, loop []hfillLoopVert, sg hfillSpatialGroups, mode string, flip bool) int {
	k := len(loop)
	if k < 3 {
		return 0
	}

	pts := make([][3]float64, k)
	var center [3]float64
	for i, lv := range loop {
		p := sg.groupPos[lv.cid]
		pts[i] = p
		center[0] += p[0]
		center[1] += p[1]
		center[2] += p[2]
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
		if u < minU {
			minU = u
		}
		if u > maxU {
			maxU = u
		}
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	span := math.Max(maxU-minU, maxV-minV)
	if span < 1e-9 {
		span = 1.0
	}

	n32 := math3d.Vec3{X: float32(normal[0]), Y: float32(normal[1]), Z: float32(normal[2])}
	t32 := math3d.Vec4{X: float32(tangentU[0]), Y: float32(tangentU[1]), Z: float32(tangentU[2]), W: 1}
	if flip {
		// The cap faces into the mesh: its normal turns round, and the tangent's handedness with it so the UVs still map the same way.
		n32 = n32.Neg()
		t32.W = -1
	}
	trisBefore := len(sm.Tris)

	// Emit dedicated cap perimeter vertices so existing mesh normals, UVs and tangents stay untouched.
	capVerts := make([]uint32, k)
	origVerts := make([]uint32, k)
	for i, lv := range loop {
		origVerts[i] = lv.origIdx
		uv := math3d.Vec2{
			X: float32((uv2d[i][0] - minU) / span),
			Y: float32((uv2d[i][1] - minV) / span),
		}
		capVerts[i] = hfillAppendCapVertex(sm, lv.origIdx, pts[i], n32, uv, t32)
	}

	added := 0
	switch mode {
	case HoleFillModeFan:
		centerUV := math3d.Vec2{
			X: float32((0 - minU) / span),
			Y: float32((0 - minV) / span),
		}
		centerIdx := hfillAppendCentroidVertex(sm, origVerts, center, n32, centerUV, t32)
		for i := range k {
			a := capVerts[i]
			b := capVerts[(i+1)%k]
			sm.Tris = append(sm.Tris, [3]uint32{centerIdx, a, b})
			added++
		}
	default: // earclip
		tris := hfillEarClip2D(uv2d)
		for _, t := range tris {
			sm.Tris = append(sm.Tris, [3]uint32{capVerts[t[0]], capVerts[t[1]], capVerts[t[2]]})
			added++
		}
	}
	if flip {
		for i := trisBefore; i < len(sm.Tris); i++ {
			sm.Tris[i][1], sm.Tris[i][2] = sm.Tris[i][2], sm.Tris[i][1]
		}
	}

	return added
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
