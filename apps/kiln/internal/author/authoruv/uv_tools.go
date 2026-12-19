package authoruv

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultUVToolTexSize is the default reference texture size in pixels per side for UV overlap fixing and margin audits.
	DefaultUVToolTexSize = 1024
	// DefaultUVToolMarginPx is the default pixel padding between UV islands and from the [0,1]^2 border.
	DefaultUVToolMarginPx = 4
	// DefaultUVMinGutterPx is the default minimum mipmap bleed margin in pixels for UV margin audits.
	DefaultUVMinGutterPx = 4.0
)

// UVOverlapPair describes two distinct UV islands whose triangles overlap in UV space.
type UVOverlapPair struct {
	IslandA              int    `json:"islandA"`
	IslandB              int    `json:"islandB"`
	ObjectA              string `json:"objectA,omitempty"`
	ObjectB              string `json:"objectB,omitempty"`
	OverlappingTriangles int    `json:"overlappingTriangles"`
}

// UVOverlapReport summarizes cross-island UV triangle overlaps.
type UVOverlapReport struct {
	Islands              int             `json:"islands"`
	OverlappingTriangles int             `json:"overlappingTriangles"`
	OverlappingPairs     []UVOverlapPair `json:"overlappingPairs,omitempty"`
}

// UVOverlapFixOptions configures FixBuiltUVOverlaps.
type UVOverlapFixOptions struct {
	// Size is the reference texture size in pixels per side (defaults to DefaultUVToolTexSize when <= 0).
	Size int
	// Margin is the pixel padding between packed islands and around the [0,1]^2 border (clamped to >= 0).
	Margin int
	// NoRotate preserves each island's current UV orientation instead of rotating to its minimum-area OBB or quarter-turning during packing.
	NoRotate bool
	// Channel selects the UV attribute to inspect and fix: 0 (TEXCOORD_0 / UVs, default) or 1 (TEXCOORD_1 / UV2s).
	Channel int
}

// UVOverlapFixReport summarizes what FixBuiltUVOverlaps detected and resolved.
type UVOverlapFixReport struct {
	Islands         int             `json:"islands"`
	Fixed           bool            `json:"fixed"`
	OverlapsBefore  int             `json:"overlapsBefore"`
	OverlapsAfter   int             `json:"overlapsAfter"`
	PairsBefore     []UVOverlapPair `json:"pairsBefore,omitempty"`
	PairsAfter      []UVOverlapPair `json:"pairsAfter,omitempty"`
	RepackedIslands int             `json:"repackedIslands,omitempty"`
	Size            int             `json:"size"`
	Margin          int             `json:"margin"`
}

// UVAlignOptions configures AlignBuiltUVIslands.
type UVAlignOptions struct {
	// Channel selects the UV attribute to align: 0 (TEXCOORD_0 / UVs, default) or 1 (TEXCOORD_1 / UV2s).
	Channel int
}

// UVAlignIslandDetail records the rotation applied to one UV island during axis alignment.
type UVAlignIslandDetail struct {
	Island         int     `json:"island"`
	Object         string  `json:"object,omitempty"`
	AngleDeg       float64 `json:"angleDeg"`
	BBoxAreaBefore float64 `json:"bboxAreaBefore"`
	BBoxAreaAfter  float64 `json:"bboxAreaAfter"`
}

// UVAlignReport summarizes what AlignBuiltUVIslands rotated.
type UVAlignReport struct {
	Islands        int                   `json:"islands"`
	AlignedIslands int                   `json:"alignedIslands"`
	Details        []UVAlignIslandDetail `json:"details,omitempty"`
}

// UVMarginAuditOptions configures AuditBuiltUVMargins.
type UVMarginAuditOptions struct {
	// TexSize is the target texture size in pixels per side (defaults to DefaultUVToolTexSize when <= 0).
	TexSize int
	// MinGutterPx is the minimum required mipmap bleed margin in pixels (must be >= 0).
	MinGutterPx float64
	// Channel selects the UV attribute to audit: 0 (TEXCOORD_0 / UVs, default) or 1 (TEXCOORD_1 / UV2s).
	Channel int
}

// UVMarginViolation describes a pair of distinct UV islands whose pixel gutter is below MinGutterPx.
type UVMarginViolation struct {
	IslandA    int     `json:"islandA"`
	IslandB    int     `json:"islandB"`
	ObjectA    string  `json:"objectA,omitempty"`
	ObjectB    string  `json:"objectB,omitempty"`
	DistancePx float64 `json:"distancePx"`
	RequiredPx float64 `json:"requiredPx"`
}

// UVBorderViolation describes a UV island whose distance to the [0,1]^2 atlas border is below MinGutterPx.
type UVBorderViolation struct {
	Island     int     `json:"island"`
	Object     string  `json:"object,omitempty"`
	DistancePx float64 `json:"distancePx"`
	RequiredPx float64 `json:"requiredPx"`
}

// UVMarginAuditReport summarizes mipmap bleed margin compliance across all UV islands.
type UVMarginAuditReport struct {
	Passed            bool                `json:"passed"`
	TexSize           int                 `json:"texSize"`
	MinGutterPx       float64             `json:"minGutterPx"`
	Islands           int                 `json:"islands"`
	MinObservedPx     float64             `json:"minObservedPx"`
	MinIslandGutterPx *float64            `json:"minIslandGutterPx,omitempty"`
	MinBorderGutterPx *float64            `json:"minBorderGutterPx,omitempty"`
	IslandViolations  []UVMarginViolation `json:"islandViolations,omitempty"`
	BorderViolations  []UVBorderViolation `json:"borderViolations,omitempty"`
}

type uvIsland struct {
	id        int
	object    string
	partIdx   int
	mesh      *render3d.Mesh
	channel   int
	verts     []int
	tris      [][3]int
	uvTris    [][3][2]float64
	triBoxes  [][4]float64
	bbox      [4]float64
	uvArea    float64
	worldArea float64
}

// DetectBuiltUVOverlaps detects overlapping 2D UV triangles across distinct UV islands in b (or objectID and its descendants when non-empty).
func DetectBuiltUVOverlaps(b *scenemodel.Built, objectID string, channel int) (UVOverlapReport, error) {
	islands, err := extractBuiltUVIslands(b, objectID, channel)
	if err != nil {
		return UVOverlapReport{}, err
	}
	return detectIslandsOverlaps(islands), nil
}

// FixBuiltUVOverlaps detects cross-island UV triangle overlaps in b (or objectID and its descendants when non-empty) and, when any exist, repacks all islands into non-overlapping [0,1]^2 space with opts.Margin padding while preserving relative texel density.
func FixBuiltUVOverlaps(b *scenemodel.Built, objectID string, opts UVOverlapFixOptions) (UVOverlapFixReport, error) {
	if opts.Channel != 0 && opts.Channel != 1 {
		return UVOverlapFixReport{}, fmt.Errorf("uv fix-overlaps: unknown UV channel %d (want 0 or 1)", opts.Channel)
	}
	size := opts.Size
	if size <= 0 {
		size = DefaultUVToolTexSize
	}
	margin := max(opts.Margin, 0)
	if margin*2 >= size {
		return UVOverlapFixReport{}, fmt.Errorf("uv fix-overlaps: margin %d is too large for %dpx atlas", margin, size)
	}

	islands, err := extractBuiltUVIslands(b, objectID, opts.Channel)
	if err != nil {
		return UVOverlapFixReport{}, err
	}
	before := detectIslandsOverlaps(islands)
	rep := UVOverlapFixReport{
		Islands:        len(islands),
		OverlapsBefore: before.OverlappingTriangles,
		PairsBefore:    before.OverlappingPairs,
		Size:           size,
		Margin:         margin,
	}
	if before.OverlappingTriangles == 0 {
		return rep, nil
	}

	if err := repackIslandsNonOverlapping(islands, size, margin, !opts.NoRotate); err != nil {
		return UVOverlapFixReport{}, err
	}
	refreshIslandGeometry(islands)
	after := detectIslandsOverlaps(islands)

	rep.Fixed = true
	rep.RepackedIslands = len(islands)
	rep.OverlapsAfter = after.OverlappingTriangles
	rep.PairsAfter = after.OverlappingPairs
	return rep, nil
}

// AlignBuiltUVIslands rotates each UV island in b (or objectID and its descendants when non-empty) around its centroid so its minimum-area oriented bounding box aligns to the U/V axes.
func AlignBuiltUVIslands(b *scenemodel.Built, objectID string, opts UVAlignOptions) (UVAlignReport, error) {
	if opts.Channel != 0 && opts.Channel != 1 {
		return UVAlignReport{}, fmt.Errorf("uv align-islands: unknown UV channel %d (want 0 or 1)", opts.Channel)
	}
	islands, err := extractBuiltUVIslands(b, objectID, opts.Channel)
	if err != nil {
		return UVAlignReport{}, err
	}
	rep := UVAlignReport{
		Islands: len(islands),
		Details: make([]UVAlignIslandDetail, 0, len(islands)),
	}
	for i := range islands {
		isl := &islands[i]
		uvSlice := islandUVSlice(isl.mesh, isl.channel)
		if len(isl.verts) == 0 || len(uvSlice) == 0 {
			continue
		}
		pts := make([][2]float64, len(isl.verts))
		var cu, cv float64
		for k, vi := range isl.verts {
			u, v := float64(uvSlice[vi].X), float64(uvSlice[vi].Y)
			pts[k] = [2]float64{u, v}
			cu += u
			cv += v
		}
		cu /= float64(len(isl.verts))
		cv /= float64(len(isl.verts))

		areaBefore := (isl.bbox[2] - isl.bbox[0]) * (isl.bbox[3] - isl.bbox[1])
		delta := minOBBAlignDelta(pts)
		areaAfter := areaBefore
		if math.Abs(delta) >= 1e-6 {
			cosD, sinD := math.Cos(delta), math.Sin(delta)
			minU, maxU := math.Inf(1), math.Inf(-1)
			minV, maxV := math.Inf(1), math.Inf(-1)
			for k, vi := range isl.verts {
				du := pts[k][0] - cu
				dv := pts[k][1] - cv
				nu := cu + cosD*du - sinD*dv
				nv := cv + sinD*du + cosD*dv
				uvSlice[vi] = math3d.Vec2{X: float32(nu), Y: float32(nv)}
				minU, maxU = min(minU, nu), max(maxU, nu)
				minV, maxV = min(minV, nv), max(maxV, nv)
			}
			areaAfter = max(0, maxU-minU) * max(0, maxV-minV)
			rep.AlignedIslands++
		} else {
			delta = 0
		}
		rep.Details = append(rep.Details, UVAlignIslandDetail{
			Island:         isl.id,
			Object:         isl.object,
			AngleDeg:       round4UV(delta * 180.0 / math.Pi),
			BBoxAreaBefore: round4UV(areaBefore),
			BBoxAreaAfter:  round4UV(areaAfter),
		})
	}
	return rep, nil
}

// AuditBuiltUVMargins measures minimum pixel distances between every pair of distinct UV islands and from the [0,1]^2 border against opts.MinGutterPx at opts.TexSize.
func AuditBuiltUVMargins(b *scenemodel.Built, objectID string, opts UVMarginAuditOptions) (UVMarginAuditReport, error) {
	if opts.Channel != 0 && opts.Channel != 1 {
		return UVMarginAuditReport{}, fmt.Errorf("uv margin-audit: unknown UV channel %d (want 0 or 1)", opts.Channel)
	}
	texSize := opts.TexSize
	if texSize <= 0 {
		texSize = DefaultUVToolTexSize
	}
	if math.IsNaN(opts.MinGutterPx) || math.IsInf(opts.MinGutterPx, 0) || opts.MinGutterPx < 0 {
		return UVMarginAuditReport{}, fmt.Errorf("uv margin-audit: min-gutter-px must be >= 0, got %v", opts.MinGutterPx)
	}
	minGutterPx := opts.MinGutterPx
	islands, err := extractBuiltUVIslands(b, objectID, opts.Channel)
	if err != nil {
		return UVMarginAuditReport{}, err
	}
	rep := UVMarginAuditReport{
		TexSize:     texSize,
		MinGutterPx: round4UV(minGutterPx),
		Islands:     len(islands),
	}
	if len(islands) == 0 {
		rep.Passed = false
		return rep, nil
	}

	texF := float64(texSize)
	const tolPx = 1e-4

	minBorderPx := math.Inf(1)
	for i := range islands {
		isl := &islands[i]
		borderDistUV := min(isl.bbox[0], min(isl.bbox[1], min(1.0-isl.bbox[2], 1.0-isl.bbox[3])))
		borderDistPx := borderDistUV * texF
		if borderDistPx < minBorderPx {
			minBorderPx = borderDistPx
		}
		if borderDistPx < minGutterPx-tolPx {
			rep.BorderViolations = append(rep.BorderViolations, UVBorderViolation{
				Island:     isl.id,
				Object:     isl.object,
				DistancePx: round4UV(borderDistPx),
				RequiredPx: round4UV(minGutterPx),
			})
		}
	}
	mb := round4UV(minBorderPx)
	rep.MinBorderGutterPx = &mb

	minObserved := minBorderPx
	if len(islands) >= 2 {
		minIslandUV := math.Inf(1)
		reqUV := minGutterPx / texF
		for i := 0; i < len(islands); i++ {
			for j := i + 1; j < len(islands); j++ {
				aabbD := uvAABBDist2D(islands[i].bbox, islands[j].bbox)
				limit := max(minIslandUV, reqUV+1e-6)
				if aabbD >= limit {
					continue
				}
				d := uvIslandDist2D(&islands[i], &islands[j], limit)
				if d < minIslandUV {
					minIslandUV = d
				}
				dPx := d * texF
				if dPx < minGutterPx-tolPx {
					rep.IslandViolations = append(rep.IslandViolations, UVMarginViolation{
						IslandA:    islands[i].id,
						IslandB:    islands[j].id,
						ObjectA:    islands[i].object,
						ObjectB:    islands[j].object,
						DistancePx: round4UV(dPx),
						RequiredPx: round4UV(minGutterPx),
					})
				}
			}
		}
		if math.IsInf(minIslandUV, 0) {
			minIslandUV = 0
		}
		minIslandPx := minIslandUV * texF
		mi := round4UV(minIslandPx)
		rep.MinIslandGutterPx = &mi
		if minIslandPx < minObserved {
			minObserved = minIslandPx
		}
	}

	rep.MinObservedPx = round4UV(minObserved)
	rep.Passed = len(rep.IslandViolations) == 0 && len(rep.BorderViolations) == 0
	return rep, nil
}

func UvNodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func uvIsDescendantOrSelf(node, ancestor *scene3d.Node) bool {
	for cur := node; cur != nil; cur = cur.Parent() {
		if cur == ancestor {
			return true
		}
	}
	return false
}

func islandUVSlice(m *render3d.Mesh, channel int) []math3d.Vec2 {
	if channel == 1 {
		return m.UV2s
	}
	return m.UVs
}

func extractBuiltUVIslands(b *scenemodel.Built, objectID string, channel int) ([]uvIsland, error) {
	if b == nil {
		return nil, errors.New("uv: nil built scene")
	}
	if channel != 0 && channel != 1 {
		return nil, fmt.Errorf("uv: unknown channel %d (want 0 or 1)", channel)
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return nil, fmt.Errorf("unknown object id %q", objectID)
		}
	}

	var islands []uvIsland
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !UvNodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !uvIsDescendantOrSelf(d.Node, root) {
			continue
		}
		objName := d.Object
		if objName == "" {
			objName = d.Node.Name
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			uvSlice := islandUVSlice(m, channel)
			n := len(m.Positions)
			if n < 3 || len(uvSlice) != n {
				continue
			}
			indexed := len(m.Indices) >= 3
			nt := n / 3
			if indexed {
				nt = len(m.Indices) / 3
			}
			if nt == 0 {
				continue
			}

			worldPos := make([][3]float64, n)
			for i, v := range m.Positions {
				w := wm.TransformPoint(v)
				worldPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}

			parent := make([]int32, n)
			for i := range parent {
				parent[i] = int32(i)
			}
			find := func(x int32) int32 {
				for parent[x] != x {
					parent[x] = parent[parent[x]]
					x = parent[x]
				}
				return x
			}
			union := func(a, b int32) {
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

			used := make([]bool, n)
			tris := make([][3]int, 0, nt)
			type posUVKey struct {
				px, py, pz int64
				u, v       int64
			}
			type edgeKey struct {
				a, b posUVKey
			}
			quantKey := func(vi int) posUVKey {
				p := worldPos[vi]
				uv := uvSlice[vi]
				return posUVKey{
					px: int64(math.Round(p[0] * 1e5)),
					py: int64(math.Round(p[1] * 1e5)),
					pz: int64(math.Round(p[2] * 1e5)),
					u:  int64(math.Round(float64(uv.X) * 1e5)),
					v:  int64(math.Round(float64(uv.Y) * 1e5)),
				}
			}
			lessKey := func(a, b posUVKey) bool {
				if a.px != b.px {
					return a.px < b.px
				}
				if a.py != b.py {
					return a.py < b.py
				}
				if a.pz != b.pz {
					return a.pz < b.pz
				}
				if a.u != b.u {
					return a.u < b.u
				}
				return a.v < b.v
			}
			var edgeOwners map[edgeKey]int32
			if !indexed {
				edgeOwners = make(map[edgeKey]int32, nt*3)
			}

			for t := range nt {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
				} else {
					i0, i1, i2 = 3*t, 3*t+1, 3*t+2
				}
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
					continue
				}
				used[i0], used[i1], used[i2] = true, true, true
				union(int32(i0), int32(i1))
				union(int32(i0), int32(i2))
				tris = append(tris, [3]int{i0, i1, i2})

				if !indexed {
					ks := [3]posUVKey{quantKey(i0), quantKey(i1), quantKey(i2)}
					vs := [3]int32{int32(i0), int32(i1), int32(i2)}
					for e := range 3 {
						ka, kb := ks[e], ks[(e+1)%3]
						if lessKey(kb, ka) {
							ka, kb = kb, ka
						}
						ek := edgeKey{a: ka, b: kb}
						if prev, ok := edgeOwners[ek]; ok {
							union(prev, vs[e])
						} else {
							edgeOwners[ek] = vs[e]
						}
					}
				}
			}

			compIdx := make(map[int32]int)
			base := len(islands)
			for v := range n {
				if !used[v] {
					continue
				}
				r := find(int32(v))
				idx, ok := compIdx[r]
				if !ok {
					idx = len(islands)
					compIdx[r] = idx
					islands = append(islands, uvIsland{
						id:      idx,
						object:  objName,
						partIdx: pi,
						mesh:    m,
						channel: channel,
					})
				}
				islands[idx].verts = append(islands[idx].verts, v)
			}
			for _, tr := range tris {
				idx := compIdx[find(int32(tr[0]))]
				islands[idx].tris = append(islands[idx].tris, tr)
				e1 := sub3UV(worldPos[tr[1]], worldPos[tr[0]])
				e2 := sub3UV(worldPos[tr[2]], worldPos[tr[0]])
				islands[idx].worldArea += 0.5 * norm3UV(cross3UV(e1, e2))
			}
			for idx := base; idx < len(islands); idx++ {
				refreshSingleIsland(&islands[idx])
			}
		}
	}
	return islands, nil
}

func refreshIslandGeometry(islands []uvIsland) {
	for i := range islands {
		refreshSingleIsland(&islands[i])
	}
}

func refreshSingleIsland(isl *uvIsland) {
	uvSlice := islandUVSlice(isl.mesh, isl.channel)
	isl.uvTris = isl.uvTris[:0]
	isl.triBoxes = isl.triBoxes[:0]
	isl.uvArea = 0
	minU, maxU := math.Inf(1), math.Inf(-1)
	minV, maxV := math.Inf(1), math.Inf(-1)
	for _, tr := range isl.tris {
		u0 := [2]float64{float64(uvSlice[tr[0]].X), float64(uvSlice[tr[0]].Y)}
		u1 := [2]float64{float64(uvSlice[tr[1]].X), float64(uvSlice[tr[1]].Y)}
		u2 := [2]float64{float64(uvSlice[tr[2]].X), float64(uvSlice[tr[2]].Y)}
		t2 := [3][2]float64{u0, u1, u2}
		isl.uvTris = append(isl.uvTris, t2)
		tb := uvTriBBox2D(t2)
		isl.triBoxes = append(isl.triBoxes, tb)
		minU, maxU = min(minU, tb[0]), max(maxU, tb[2])
		minV, maxV = min(minV, tb[1]), max(maxV, tb[3])
		isl.uvArea += 0.5 * math.Abs((u1[0]-u0[0])*(u2[1]-u0[1])-(u1[1]-u0[1])*(u2[0]-u0[0]))
	}
	if math.IsInf(minU, 0) {
		isl.bbox = [4]float64{}
	} else {
		isl.bbox = [4]float64{minU, minV, maxU, maxV}
	}
}

func detectIslandsOverlaps(islands []uvIsland) UVOverlapReport {
	rep := UVOverlapReport{
		Islands: len(islands),
	}
	for i := 0; i < len(islands); i++ {
		for j := i + 1; j < len(islands); j++ {
			if !uvAABBsStrictlyOverlap(islands[i].bbox, islands[j].bbox) {
				continue
			}
			cnt := countIslandPairOverlaps(&islands[i], &islands[j])
			if cnt > 0 {
				rep.OverlappingTriangles += cnt
				rep.OverlappingPairs = append(rep.OverlappingPairs, UVOverlapPair{
					IslandA:              islands[i].id,
					IslandB:              islands[j].id,
					ObjectA:              islands[i].object,
					ObjectB:              islands[j].object,
					OverlappingTriangles: cnt,
				})
			}
		}
	}
	return rep
}

func countIslandPairOverlaps(a, b *uvIsland) int {
	cnt := 0
	for i, ta := range a.uvTris {
		ba := a.triBoxes[i]
		for j, tb := range b.uvTris {
			if !uvAABBsStrictlyOverlap(ba, b.triBoxes[j]) {
				continue
			}
			if trianglesStrictlyOverlap2D(ta, tb) {
				cnt++
			}
		}
	}
	return cnt
}

func uvAABBsStrictlyOverlap(a, b [4]float64) bool {
	const eps = 1e-9
	return a[2] > b[0]+eps && b[2] > a[0]+eps && a[3] > b[1]+eps && b[3] > a[1]+eps
}

// trianglesStrictlyOverlap2D tests whether two 2D triangles have intersecting interiors using the Separating Axis Theorem (SAT). Touching only at shared vertices or collinear boundary edges returns false.
func trianglesStrictlyOverlap2D(a, b [3][2]float64) bool {
	areaA := orient2D(a[0], a[1], a[2])
	areaB := orient2D(b[0], b[1], b[2])
	if math.Abs(areaA) < 1e-12 || math.Abs(areaB) < 1e-12 {
		return false
	}
	if areaA < 0 {
		a[1], a[2] = a[2], a[1]
	}
	if areaB < 0 {
		b[1], b[2] = b[2], b[1]
	}
	if hasSeparatingEdge2D(a, b) || hasSeparatingEdge2D(b, a) {
		return false
	}
	return true
}

func hasSeparatingEdge2D(poly, other [3][2]float64) bool {
	for i := range 3 {
		p := poly[i]
		q := poly[(i+1)%3]
		// Outward normal for CCW edge p -> q.
		nx := q[1] - p[1]
		ny := -(q[0] - p[0])
		l := math.Hypot(nx, ny)
		if l < 1e-12 {
			continue
		}
		eps := 1e-9 * l
		allOutside := true
		for k := range 3 {
			d := (other[k][0]-p[0])*nx + (other[k][1]-p[1])*ny
			if d < -eps {
				allOutside = false
				break
			}
		}
		if allOutside {
			return true
		}
	}
	return false
}

func orient2D(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

// repackIslandsNonOverlapping packs all islands into [0,1]^2 with at least margin pixels between distinct islands and from the border, preserving relative texel density.
func repackIslandsNonOverlapping(islands []uvIsland, size, margin int, allowRotate bool) error {
	if len(islands) == 0 {
		return nil
	}
	type packItem struct {
		isl  *uvIsland
		pts  [][2]float64
		w, h float64
		area float64
	}
	items := make([]packItem, len(islands))
	totalArea := 0.0
	for i := range islands {
		isl := &islands[i]
		uvSlice := islandUVSlice(isl.mesh, isl.channel)
		scale := 1.0
		if isl.uvArea > 1e-18 && isl.worldArea > 1e-18 {
			scale = math.Sqrt(isl.worldArea / isl.uvArea)
		}
		pts := make([][2]float64, len(isl.verts))
		for k, vi := range isl.verts {
			pts[k] = [2]float64{float64(uvSlice[vi].X) * scale, float64(uvSlice[vi].Y) * scale}
		}
		var (
			oriented [][2]float64
			w, h     float64
		)
		if allowRotate {
			oriented, w, h = orientMinRect2D(pts)
		} else {
			oriented, w, h = translateOrigin2D(pts)
		}
		area := isl.uvArea * scale * scale
		if area <= 1e-18 {
			area = max(w*h, 1e-12)
		}
		items[i] = packItem{
			isl:  isl,
			pts:  oriented,
			w:    w,
			h:    h,
			area: area,
		}
		totalArea += area
	}
	if !(totalArea > 0) {
		return errors.New("uv fix-overlaps: UV islands have no area")
	}

	type placement struct {
		x, y   float64
		turned bool
	}
	packAt := func(density float64) ([]placement, bool) {
		for order := range 3 {
			if pl, ok := skylinePackItems(items, density, size, margin, allowRotate, order, func(it packItem) (float64, float64) { return it.w, it.h }); ok {
				out := make([]placement, len(pl))
				for i, p := range pl {
					out[i] = placement{x: p.x, y: p.y, turned: p.turned}
				}
				return out, true
			}
		}
		return nil, false
	}

	hi := float64(size) / math.Sqrt(totalArea)
	lo := hi / 64
	var best []placement
	for range 64 {
		if pl, ok := packAt(lo); ok {
			best = pl
			break
		}
		lo /= 2
	}
	if best == nil {
		return errors.New("uv fix-overlaps: could not fit islands with requested margin")
	}
	for range 24 {
		mid := (lo + hi) / 2
		if pl, ok := packAt(mid); ok {
			lo, best = mid, pl
		} else {
			hi = mid
		}
	}

	density := lo
	invSize := 1.0 / float64(size)
	for i, it := range items {
		pl := best[i]
		uvSlice := islandUVSlice(it.isl.mesh, it.isl.channel)
		for k, vi := range it.isl.verts {
			px, py := it.pts[k][0]*density, it.pts[k][1]*density
			if pl.turned {
				px, py = py, px
			}
			u := (pl.x + px) * invSize
			v := (pl.y + py) * invSize
			uvSlice[vi] = math3d.Vec2{X: float32(u), Y: float32(v)}
		}
	}
	return nil
}

type uvSkyPlacement struct {
	x, y   float64
	turned bool
}

func skylinePackItems[T any](items []T, density float64, size, padding int, allowRotate bool, order int, dims func(T) (float64, float64)) ([]uvSkyPlacement, bool) {
	type cell struct {
		i, w, h int
	}
	cells := make([]cell, len(items))
	for i, it := range items {
		w, h := dims(it)
		cells[i] = cell{
			i: i,
			w: max(int(math.Ceil(w*density)), 1) + padding,
			h: max(int(math.Ceil(h*density)), 1) + padding,
		}
	}
	slices.SortStableFunc(cells, func(a, b cell) int {
		ka := [3]int{max(a.w, a.h), min(a.w, a.h), a.w * a.h}
		kb := [3]int{max(b.w, b.h), min(b.w, b.h), b.w * b.h}
		for k := range 3 {
			if c := cmp.Compare(kb[(order+k)%3], ka[(order+k)%3]); c != 0 {
				return c
			}
		}
		return 0
	})
	inner := size - padding
	if inner <= 0 {
		return nil, false
	}
	type seg struct{ x, y, w int }
	sky := []seg{{0, 0, inner}}
	fit := func(i, w int) int {
		if sky[i].x+w > inner {
			return -1
		}
		y, left := 0, w
		for j := i; left > 0; j++ {
			y = max(y, sky[j].y)
			left -= sky[j].w
		}
		return y
	}
	orientCount := 1
	if allowRotate {
		orientCount = 2
	}
	out := make([]uvSkyPlacement, len(items))
	for _, c := range cells {
		bestI, bestY, bestTop, turned := -1, 0, math.MaxInt, false
		for o := range orientCount {
			w, h := c.w, c.h
			if o == 1 {
				if w == h {
					break
				}
				w, h = h, w
			}
			for i := range sky {
				y := fit(i, w)
				if y < 0 {
					break
				}
				if top := y + h; top <= inner && top < bestTop {
					bestI, bestY, bestTop, turned = i, y, top, o == 1
				}
			}
		}
		if bestI < 0 {
			return nil, false
		}
		w, h := c.w, c.h
		if turned {
			w, h = h, w
		}
		x := sky[bestI].x
		out[c.i] = uvSkyPlacement{x: float64(x + padding), y: float64(bestY + padding), turned: turned}
		var next []seg
		next = append(next, sky[:bestI]...)
		next = append(next, seg{x, bestY + h, w})
		for j := bestI; j < len(sky); j++ {
			s := sky[j]
			end := s.x + s.w
			if end <= x+w {
				continue
			}
			if s.x < x+w {
				s.w = end - (x + w)
				s.x = x + w
			}
			next = append(next, s)
		}
		sky = sky[:0]
		for _, s := range next {
			if n := len(sky); n > 0 && sky[n-1].y == s.y {
				sky[n-1].w += s.w
				continue
			}
			sky = append(sky, s)
		}
	}
	return out, true
}

// minOBBAlignDelta returns the minimal rotation angle in radians in [-pi/4, pi/4) that aligns the minimum-area oriented bounding box of pts to the U/V axes.
func minOBBAlignDelta(pts [][2]float64) float64 {
	hull := convexHull2D(pts)
	if len(hull) < 2 {
		return 0
	}
	bestArea := math.Inf(1)
	bestDelta := 0.0
	for i := range hull {
		j := (i + 1) % len(hull)
		dx, dy := hull[j][0]-hull[i][0], hull[j][1]-hull[i][1]
		l := math.Hypot(dx, dy)
		if l < 1e-12 {
			continue
		}
		c, s := dx/l, dy/l
		x0, x1 := math.Inf(1), math.Inf(-1)
		y0, y1 := math.Inf(1), math.Inf(-1)
		for _, p := range hull {
			x := c*p[0] + s*p[1]
			y := -s*p[0] + c*p[1]
			x0, x1 = min(x0, x), max(x1, x)
			y0, y1 = min(y0, y), max(y1, y)
		}
		area := (x1 - x0) * (y1 - y0)
		delta := normalizeQuarterTurn(-math.Atan2(s, c))
		if area < bestArea-1e-12 || (math.Abs(area-bestArea) <= 1e-12 && math.Abs(delta) < math.Abs(bestDelta)-1e-12) {
			bestArea = area
			bestDelta = delta
		}
	}
	return bestDelta
}

func normalizeQuarterTurn(rad float64) float64 {
	const halfPi = math.Pi / 2
	const quarterPi = math.Pi / 4
	for rad >= quarterPi {
		rad -= halfPi
	}
	for rad < -quarterPi {
		rad += halfPi
	}
	return rad
}

func translateOrigin2D(pts [][2]float64) ([][2]float64, float64, float64) {
	if len(pts) == 0 {
		return nil, 0, 0
	}
	x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		x0, x1 = min(x0, p[0]), max(x1, p[0])
		y0, y1 = min(y0, p[1]), max(y1, p[1])
	}
	out := make([][2]float64, len(pts))
	for k, p := range pts {
		out[k] = [2]float64{p[0] - x0, p[1] - y0}
	}
	return out, max(x1-x0, 0), max(y1-y0, 0)
}

func orientMinRect2D(pts [][2]float64) ([][2]float64, float64, float64) {
	hull := convexHull2D(pts)
	bestA, bestCos, bestSin := math.Inf(1), 1.0, 0.0
	for i := range hull {
		j := (i + 1) % len(hull)
		dx, dy := hull[j][0]-hull[i][0], hull[j][1]-hull[i][1]
		l := math.Hypot(dx, dy)
		if l < 1e-15 {
			continue
		}
		c, s := dx/l, dy/l
		x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, p := range hull {
			x, y := c*p[0]+s*p[1], -s*p[0]+c*p[1]
			x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
		}
		if a := (x1 - x0) * (y1 - y0); a < bestA-1e-15 {
			bestA, bestCos, bestSin = a, c, s
		}
	}
	out := make([][2]float64, len(pts))
	x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for k, p := range pts {
		x, y := bestCos*p[0]+bestSin*p[1], -bestSin*p[0]+bestCos*p[1]
		out[k] = [2]float64{x, y}
		x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
	}
	for k := range out {
		out[k][0] -= x0
		out[k][1] -= y0
	}
	return out, max(x1-x0, 0), max(y1-y0, 0)
}

func convexHull2D(pts [][2]float64) [][2]float64 {
	ps := slices.Clone(pts)
	slices.SortFunc(ps, func(a, b [2]float64) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
	ps = slices.Compact(ps)
	if len(ps) < 3 {
		return ps
	}
	hull := make([][2]float64, 0, 2*len(ps))
	for _, p := range ps {
		for len(hull) >= 2 && orient2D(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	lower := len(hull) + 1
	for i := len(ps) - 2; i >= 0; i-- {
		p := ps[i]
		for len(hull) >= lower && orient2D(hull[len(hull)-2], hull[len(hull)-1], p) <= 0 {
			hull = hull[:len(hull)-1]
		}
		hull = append(hull, p)
	}
	return hull[:len(hull)-1]
}

func uvTriBBox2D(t [3][2]float64) [4]float64 {
	return [4]float64{
		min(t[0][0], min(t[1][0], t[2][0])),
		min(t[0][1], min(t[1][1], t[2][1])),
		max(t[0][0], max(t[1][0], t[2][0])),
		max(t[0][1], max(t[1][1], t[2][1])),
	}
}

func uvAABBDist2D(a, b [4]float64) float64 {
	dx := max(0.0, max(a[0]-b[2], b[0]-a[2]))
	dy := max(0.0, max(a[1]-b[3], b[1]-a[3]))
	return math.Hypot(dx, dy)
}

func uvIslandDist2D(a, b *uvIsland, limit float64) float64 {
	best := limit
	for i, ta := range a.uvTris {
		ba := a.triBoxes[i]
		for j, tb := range b.uvTris {
			if uvAABBDist2D(ba, b.triBoxes[j]) >= best {
				continue
			}
			d := uvTriTriDist2D(ta, tb)
			if d < best {
				best = d
				if best == 0 {
					return 0
				}
			}
		}
	}
	return best
}

func uvTriTriDist2D(a, b [3][2]float64) float64 {
	for k := range 3 {
		if uvPointInTri2D(a[k], b) || uvPointInTri2D(b[k], a) {
			return 0
		}
	}
	best := math.Inf(1)
	for i := range 3 {
		a0, a1 := a[i], a[(i+1)%3]
		for j := range 3 {
			b0, b1 := b[j], b[(j+1)%3]
			d := uvSegSegDist2D(a0, a1, b0, b1)
			if d < best {
				best = d
				if best == 0 {
					return 0
				}
			}
		}
	}
	return best
}

func uvPointInTri2D(p [2]float64, t [3][2]float64) bool {
	c0 := orient2D(t[0], t[1], p)
	c1 := orient2D(t[1], t[2], p)
	c2 := orient2D(t[2], t[0], p)
	hasNeg := c0 < -1e-12 || c1 < -1e-12 || c2 < -1e-12
	hasPos := c0 > 1e-12 || c1 > 1e-12 || c2 > 1e-12
	return !(hasNeg && hasPos)
}

func uvSegSegDist2D(p0, p1, q0, q1 [2]float64) float64 {
	if uvSegmentsIntersect2D(p0, p1, q0, q1) {
		return 0
	}
	d := uvPointSegDist2D(p0, q0, q1)
	d = min(d, uvPointSegDist2D(p1, q0, q1))
	d = min(d, uvPointSegDist2D(q0, p0, p1))
	d = min(d, uvPointSegDist2D(q1, p0, p1))
	return d
}

func uvSegmentsIntersect2D(a, b, c, d [2]float64) bool {
	onSeg := func(p, q, r [2]float64) bool {
		return q[0] >= min(p[0], r[0])-1e-12 && q[0] <= max(p[0], r[0])+1e-12 &&
			q[1] >= min(p[1], r[1])-1e-12 && q[1] <= max(p[1], r[1])+1e-12
	}
	o1 := orient2D(a, b, c)
	o2 := orient2D(a, b, d)
	o3 := orient2D(c, d, a)
	o4 := orient2D(c, d, b)
	if (o1 > 1e-12 && o2 < -1e-12 || o1 < -1e-12 && o2 > 1e-12) &&
		(o3 > 1e-12 && o4 < -1e-12 || o3 < -1e-12 && o4 > 1e-12) {
		return true
	}
	if math.Abs(o1) <= 1e-12 && onSeg(a, c, b) {
		return true
	}
	if math.Abs(o2) <= 1e-12 && onSeg(a, d, b) {
		return true
	}
	if math.Abs(o3) <= 1e-12 && onSeg(c, a, d) {
		return true
	}
	if math.Abs(o4) <= 1e-12 && onSeg(c, b, d) {
		return true
	}
	return false
}

func uvPointSegDist2D(p, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dy*dy
	if l2 <= 1e-18 {
		return math.Hypot(p[0]-a[0], p[1]-a[1])
	}
	t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / l2
	t = max(0.0, min(1.0, t))
	return math.Hypot(p[0]-(a[0]+t*dx), p[1]-(a[1]+t*dy))
}

func sub3UV(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func cross3UV(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func norm3UV(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func round4UV(v float64) float64 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}
