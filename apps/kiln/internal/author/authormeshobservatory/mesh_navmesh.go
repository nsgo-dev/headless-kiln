package authormeshobservatory

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mnvmDefaultMaxSlope     = 45.0
	mnvmMaxAllowedSlope     = 89.9
	mnvmDefaultYOffset      = 0.02
	mnvmDefaultColor        = "#22ccff"
	mnvmDefaultMaterialName = "navmesh"

	mnvmWeldEps      = 1e-4
	mnvmRayOriginEps = 1e-3
	mnvmAreaEps      = 1e-12
	mnvmSlopeEps     = 1e-9
	mnvmBaryEps      = 1e-9
)

// MeshNavMeshOptions configures BuildMeshNavMeshBuilt and BuildMeshNavMeshGLB.
type MeshNavMeshOptions struct {
	// MaxSlope is the maximum walkable surface normal angle from world +Y in degrees ([0, 89.9], default 45).
	MaxSlope float64
	// AgentHeight is the minimum vertical +Y overhead clearance in metres (>= 0, default 0 disables ceiling checks).
	AgentHeight float64
	// MinArea is the minimum connected walkable region surface area in square metres (>= 0, default 0 keeps all regions).
	MinArea float64
	// MinY is the optional minimum world-Y elevation filter (active when HasMinY is true).
	MinY float64
	// HasMinY enables the MinY elevation filter.
	HasMinY bool
	// MaxY is the optional maximum world-Y elevation filter (active when HasMaxY is true).
	MaxY float64
	// HasMaxY enables the MaxY elevation filter.
	HasMaxY bool
	// YOffset lifts exported navmesh vertices along +Y in metres (>= 0, default 0.02) to avoid Z-fighting.
	YOffset float64
	// Color is the sRGB #RRGGBB material color for the exported navmesh (default "#22ccff").
	Color string
	// MaterialName is the material name inside the exported navmesh GLB (default "navmesh").
	MaterialName string
}

// DefaultMeshNavMeshOptions returns the default walkable navmesh extraction options.
func DefaultMeshNavMeshOptions() MeshNavMeshOptions {
	return MeshNavMeshOptions{
		MaxSlope:     mnvmDefaultMaxSlope,
		AgentHeight:  0,
		MinArea:      0,
		YOffset:      mnvmDefaultYOffset,
		Color:        mnvmDefaultColor,
		MaterialName: mnvmDefaultMaterialName,
	}
}

// MeshNavMeshReport summarizes a BuildMeshNavMeshBuilt or BuildMeshNavMeshGLB run.
type MeshNavMeshReport struct {
	Input               string  `json:"input,omitempty"`
	Output              string  `json:"output,omitempty"`
	InputTriangles      int     `json:"inputTriangles"`
	WalkableTriangles   int     `json:"walkableTriangles"`
	RejectedSlope       int     `json:"rejectedSlope"`
	RejectedCeiling     int     `json:"rejectedCeiling"`
	RejectedHeightBand  int     `json:"rejectedHeightBand"`
	RejectedSmallRegion int     `json:"rejectedSmallRegion"`
	RegionCount         int     `json:"regionCount"`
	WalkableArea        float64 `json:"walkableArea"`
	LargestRegionArea   float64 `json:"largestRegionArea"`
	MaxSlope            float64 `json:"maxSlope"`
	AgentHeight         float64 `json:"agentHeight"`
}

func mnvmValidateOptions(o *MeshNavMeshOptions) ([3]float32, error) {
	if !mnvmIsFinite(o.MaxSlope) || o.MaxSlope < 0 || o.MaxSlope > mnvmMaxAllowedSlope {
		return [3]float32{}, fmt.Errorf("meshnavmesh: max-slope must be finite and in [0, %.1f], got %v", mnvmMaxAllowedSlope, o.MaxSlope)
	}
	if !mnvmIsFinite(o.AgentHeight) || o.AgentHeight < 0 {
		return [3]float32{}, fmt.Errorf("meshnavmesh: agent-height must be finite and >= 0, got %v", o.AgentHeight)
	}
	if !mnvmIsFinite(o.MinArea) || o.MinArea < 0 {
		return [3]float32{}, fmt.Errorf("meshnavmesh: min-area must be finite and >= 0, got %v", o.MinArea)
	}
	if o.HasMinY && !mnvmIsFinite(o.MinY) {
		return [3]float32{}, fmt.Errorf("meshnavmesh: min-y must be finite, got %v", o.MinY)
	}
	if o.HasMaxY && !mnvmIsFinite(o.MaxY) {
		return [3]float32{}, fmt.Errorf("meshnavmesh: max-y must be finite, got %v", o.MaxY)
	}
	if o.HasMinY && o.HasMaxY && o.MinY > o.MaxY {
		return [3]float32{}, fmt.Errorf("meshnavmesh: min-y (%v) must be <= max-y (%v)", o.MinY, o.MaxY)
	}
	if !mnvmIsFinite(o.YOffset) || o.YOffset < 0 {
		return [3]float32{}, fmt.Errorf("meshnavmesh: y-offset must be finite and >= 0, got %v", o.YOffset)
	}
	o.Color = strings.TrimSpace(o.Color)
	if o.Color == "" {
		o.Color = mnvmDefaultColor
	}
	rgb, err := mnvmParseHexColor(o.Color)
	if err != nil {
		return [3]float32{}, err
	}
	o.MaterialName = strings.TrimSpace(o.MaterialName)
	if o.MaterialName == "" {
		o.MaterialName = mnvmDefaultMaterialName
	}
	return rgb, nil
}

type mnvmTriangle struct {
	v          [3][3]float64
	normal     [3]float64
	centroid   [3]float64
	area       float64
	degenerate bool
	minX, maxX float64
	minY, maxY float64
	minZ, maxZ float64
}

type mnvmVertKey struct {
	qx, qy, qz int64
}

type mnvmEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mnvmDSU struct {
	parent []int
	rank   []int
}

func mnvmNewDSU(n int) *mnvmDSU {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	return &mnvmDSU{parent: p, rank: make([]int, n)}
}

func (d *mnvmDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *mnvmDSU) Union(a, b int) {
	ra, rb := d.Find(a), d.Find(b)
	if ra == rb {
		return
	}
	if d.rank[ra] < d.rank[rb] {
		ra, rb = rb, ra
	}
	d.parent[rb] = ra
	if d.rank[ra] == d.rank[rb] {
		d.rank[ra]++
	}
}

// BuildMeshNavMeshBuilt extracts walkable surface triangles from all visible
// drawables in b and replaces b's geometry with a single-submesh navmesh.
func BuildMeshNavMeshBuilt(b *scenemodel.Built, opts MeshNavMeshOptions) (MeshNavMeshReport, error) {
	if b == nil {
		return MeshNavMeshReport{}, errors.New("meshnavmesh: nil built scene")
	}
	rgb, err := mnvmValidateOptions(&opts)
	if err != nil {
		return MeshNavMeshReport{}, err
	}

	allTris := mnvmExtractWorldTriangles(b)
	if len(allTris) == 0 {
		return MeshNavMeshReport{}, errors.New("meshnavmesh: input mesh has no triangles")
	}

	minCosY := math.Cos(opts.MaxSlope * math.Pi / 180.0)
	var grid *mnvmXZGrid
	if opts.AgentHeight > 0 && len(allTris) > 64 {
		grid = mnvmBuildXZGrid(allTris)
	}

	rejectedSlope := 0
	rejectedHeightBand := 0
	rejectedCeiling := 0
	candidates := make([]int, 0, len(allTris))

	for ti := range allTris {
		t := &allTris[ti]
		if t.degenerate || t.normal[1] < minCosY-mnvmSlopeEps {
			rejectedSlope++
			continue
		}
		if (opts.HasMinY && t.centroid[1] < opts.MinY) || (opts.HasMaxY && t.centroid[1] > opts.MaxY) {
			rejectedHeightBand++
			continue
		}
		if opts.AgentHeight > 0 {
			if mnvmHasCeilingHit(allTris, grid, ti, t.centroid, opts.AgentHeight) {
				rejectedCeiling++
				continue
			}
		}
		candidates = append(candidates, ti)
	}

	// Weld walkable vertices at 1e-4 epsilon and build connected regions.
	weldedPos := make([][3]float64, 0, len(candidates)*3)
	weldMap := make(map[mnvmVertKey]int, len(candidates)*3)
	weldVert := func(p [3]float64) int {
		key := mnvmVertKey{
			qx: int64(math.Round(p[0] / mnvmWeldEps)),
			qy: int64(math.Round(p[1] / mnvmWeldEps)),
			qz: int64(math.Round(p[2] / mnvmWeldEps)),
		}
		if idx, ok := weldMap[key]; ok {
			return idx
		}
		idx := len(weldedPos)
		weldMap[key] = idx
		weldedPos = append(weldedPos, p)
		return idx
	}

	type mnvmWalkTri struct {
		triIdx int
		verts  [3]int
		area   float64
		normal [3]float64
	}

	walkTris := make([]mnvmWalkTri, 0, len(candidates))
	for _, ti := range candidates {
		t := &allTris[ti]
		i0 := weldVert(t.v[0])
		i1 := weldVert(t.v[1])
		i2 := weldVert(t.v[2])
		if i0 == i1 || i1 == i2 || i2 == i0 {
			rejectedSlope++
			continue
		}
		walkTris = append(walkTris, mnvmWalkTri{
			triIdx: ti,
			verts:  [3]int{i0, i1, i2},
			area:   t.area,
			normal: t.normal,
		})
	}

	// Connected components over shared welded edges.
	dsu := mnvmNewDSU(len(walkTris))
	edgeOwner := make(map[mnvmEdgeKey]int, len(walkTris)*3)
	for wi, wt := range walkTris {
		edges := [3]mnvmEdgeKey{
			mnvmMakeEdge(wt.verts[0], wt.verts[1]),
			mnvmMakeEdge(wt.verts[1], wt.verts[2]),
			mnvmMakeEdge(wt.verts[2], wt.verts[0]),
		}
		for _, ek := range edges {
			if prev, ok := edgeOwner[ek]; ok {
				dsu.Union(prev, wi)
			} else {
				edgeOwner[ek] = wi
			}
		}
	}

	regionAreas := make(map[int]float64)
	for wi, wt := range walkTris {
		r := dsu.Find(wi)
		regionAreas[r] += wt.area
	}

	rejectedSmallRegion := 0
	kept := make([]mnvmWalkTri, 0, len(walkTris))
	keptRegions := make(map[int]float64)
	walkableArea := 0.0
	for wi, wt := range walkTris {
		r := dsu.Find(wi)
		if opts.MinArea > 0 && regionAreas[r] < opts.MinArea {
			rejectedSmallRegion++
			continue
		}
		kept = append(kept, wt)
		keptRegions[r] = regionAreas[r]
		walkableArea += wt.area
	}

	largestRegionArea := 0.0
	for _, a := range keptRegions {
		if a > largestRegionArea {
			largestRegionArea = a
		}
	}

	root := scene3d.NewNode("main")
	if len(kept) == 0 {
		b.Layers = map[string]*scene3d.Node{"main": root}
		b.Objects = map[string]*scene3d.Node{}
		b.Drawables = nil
		b.Meshes = 0
		b.Materials = 0
	} else {
		// Compact surviving vertices in deterministic traversal order and lift by YOffset.
		remap := make([]int, len(weldedPos))
		for i := range remap {
			remap[i] = -1
		}
		positions := make([]math3d.Vec3, 0, len(weldedPos))
		uvs := make([]math3d.Vec2, 0, len(weldedPos))
		accumNormals := make([][3]float64, 0, len(weldedPos))
		indices := make([]uint32, 0, len(kept)*3)

		for _, wt := range kept {
			for k := 0; k < 3; k++ {
				oldIdx := wt.verts[k]
				newIdx := remap[oldIdx]
				if newIdx < 0 {
					newIdx = len(positions)
					remap[oldIdx] = newIdx
					p := weldedPos[oldIdx]
					positions = append(positions, math3d.Vec3{
						X: float32(p[0]),
						Y: float32(p[1] + opts.YOffset),
						Z: float32(p[2]),
					})
					uvs = append(uvs, math3d.Vec2{
						X: float32(p[0]),
						Y: float32(p[2]),
					})
					accumNormals = append(accumNormals, [3]float64{})
				}
				accumNormals[newIdx][0] += wt.normal[0] * wt.area
				accumNormals[newIdx][1] += wt.normal[1] * wt.area
				accumNormals[newIdx][2] += wt.normal[2] * wt.area
				indices = append(indices, uint32(newIdx))
			}
		}

		normals := make([]math3d.Vec3, len(positions))
		for i, n := range accumNormals {
			l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
			if l > mnvmAreaEps {
				normals[i] = math3d.Vec3{
					X: float32(n[0] / l),
					Y: float32(n[1] / l),
					Z: float32(n[2] / l),
				}
			} else {
				normals[i] = math3d.Vec3{X: 0, Y: 1, Z: 0}
			}
		}

		mat := scenemodel.Material{
			Name:        opts.MaterialName,
			BaseColor:   math3d.Vec4{X: rgb[0], Y: rgb[1], Z: rgb[2], W: 1.0},
			Roughness:   0.7,
			Metallic:    0.0,
			DoubleSided: true,
		}
		part := scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: positions,
				Normals:   normals,
				UVs:       uvs,
				Indices:   indices,
			},
			MeshID:     0,
			MaterialID: 0,
			Material:   mat,
		}

		node := scene3d.NewNode("navmesh")
		if err := root.AddChild(node); err != nil {
			return MeshNavMeshReport{}, fmt.Errorf("meshnavmesh: build scene graph: %w", err)
		}
		b.Layers = map[string]*scene3d.Node{"main": root}
		b.Objects = map[string]*scene3d.Node{"navmesh": node}
		b.Drawables = []*scenemodel.Drawable{{
			Node:   node,
			Object: "navmesh",
			Parts:  []scenemodel.Part{part},
		}}
		b.Meshes = 1
		b.Materials = 1
	}

	return MeshNavMeshReport{
		InputTriangles:      len(allTris),
		WalkableTriangles:   len(kept),
		RejectedSlope:       rejectedSlope,
		RejectedCeiling:     rejectedCeiling,
		RejectedHeightBand:  rejectedHeightBand,
		RejectedSmallRegion: rejectedSmallRegion,
		RegionCount:         len(keptRegions),
		WalkableArea:        mnvmCleanZero(walkableArea),
		LargestRegionArea:   mnvmCleanZero(largestRegionArea),
		MaxSlope:            mnvmCleanZero(opts.MaxSlope),
		AgentHeight:         mnvmCleanZero(opts.AgentHeight),
	}, nil
}

// BuildMeshNavMeshGLB loads inPath, extracts the walkable navmesh according to
// opts, and writes the resulting GLB atomically to outPath.
func BuildMeshNavMeshGLB(inPath, outPath string, opts MeshNavMeshOptions) (MeshNavMeshReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshNavMeshReport{}, errors.New("meshnavmesh: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshNavMeshReport{}, errors.New("meshnavmesh: output path is required")
	}
	if _, err := mnvmValidateOptions(&opts); err != nil {
		return MeshNavMeshReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshNavMeshReport{}, fmt.Errorf("meshnavmesh: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshNavMeshReport{}, fmt.Errorf("meshnavmesh: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshNavMeshReport{}, fmt.Errorf("meshnavmesh: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshNavMeshReport{}, fmt.Errorf("meshnavmesh: load %s: %s", inPath, d.Message)
			}
		}
		return MeshNavMeshReport{}, fmt.Errorf("meshnavmesh: load %s: empty scene", inPath)
	}

	rep, err := BuildMeshNavMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshNavMeshReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return MeshNavMeshReport{}, fmt.Errorf("meshnavmesh: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshNavMeshReport{}, fmt.Errorf("meshnavmesh: mkdir: %w", err)
	}
	if err := mnvmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshNavMeshReport{}, fmt.Errorf("meshnavmesh: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Geometry extraction ---

func mnvmExtractWorldTriangles(b *scenemodel.Built) []mnvmTriangle {
	ident := math3d.Mat4Identity()
	var tris []mnvmTriangle

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mnvmNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		flipped := false
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
			if !isIdent {
				flipped = mnvmMat4Det3(wm) < 0
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos < 3 {
				continue
			}
			addTri := func(i0, i1, i2 int) {
				if i0 < 0 || i0 >= nPos || i1 < 0 || i1 >= nPos || i2 < 0 || i2 >= nPos {
					return
				}
				p0 := p.Mesh.Positions[i0]
				p1 := p.Mesh.Positions[i1]
				p2 := p.Mesh.Positions[i2]
				if !isIdent {
					p0 = wm.TransformPoint(p0)
					p1 = wm.TransformPoint(p1)
					p2 = wm.TransformPoint(p2)
				}
				if flipped {
					p1, p2 = p2, p1
				}
				v0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
				v1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
				v2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
				if !mnvmIsFiniteVec3(v0) || !mnvmIsFiniteVec3(v1) || !mnvmIsFiniteVec3(v2) {
					return
				}
				tris = append(tris, mnvmMakeTriangle(v0, v1, v2))
			}

			if len(p.Mesh.Indices) >= 3 {
				for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
					addTri(int(p.Mesh.Indices[i]), int(p.Mesh.Indices[i+1]), int(p.Mesh.Indices[i+2]))
				}
			} else {
				for i := 0; i+2 < nPos; i += 3 {
					addTri(i, i+1, i+2)
				}
			}
		}
	}

	return tris
}

func mnvmMakeTriangle(v0, v1, v2 [3]float64) mnvmTriangle {
	e1 := [3]float64{v1[0] - v0[0], v1[1] - v0[1], v1[2] - v0[2]}
	e2 := [3]float64{v2[0] - v0[0], v2[1] - v0[1], v2[2] - v0[2]}
	cx := e1[1]*e2[2] - e1[2]*e2[1]
	cy := e1[2]*e2[0] - e1[0]*e2[2]
	cz := e1[0]*e2[1] - e1[1]*e2[0]
	lenC := math.Sqrt(cx*cx + cy*cy + cz*cz)

	t := mnvmTriangle{
		v: [3][3]float64{v0, v1, v2},
		centroid: [3]float64{
			(v0[0] + v1[0] + v2[0]) / 3.0,
			(v0[1] + v1[1] + v2[1]) / 3.0,
			(v0[2] + v1[2] + v2[2]) / 3.0,
		},
		minX: math.Min(v0[0], math.Min(v1[0], v2[0])),
		maxX: math.Max(v0[0], math.Max(v1[0], v2[0])),
		minY: math.Min(v0[1], math.Min(v1[1], v2[1])),
		maxY: math.Max(v0[1], math.Max(v1[1], v2[1])),
		minZ: math.Min(v0[2], math.Min(v1[2], v2[2])),
		maxZ: math.Max(v0[2], math.Max(v1[2], v2[2])),
	}
	if lenC <= mnvmAreaEps {
		t.degenerate = true
		return t
	}
	t.area = 0.5 * lenC
	t.normal = [3]float64{cx / lenC, cy / lenC, cz / lenC}
	return t
}

// --- Vertical +Y ceiling clearance raycast ---

type mnvmXZGrid struct {
	minX, minZ float64
	invCellX   float64
	invCellZ   float64
	nx, nz     int
	cells      [][]int
}

func mnvmBuildXZGrid(tris []mnvmTriangle) *mnvmXZGrid {
	minX, maxX := tris[0].minX, tris[0].maxX
	minZ, maxZ := tris[0].minZ, tris[0].maxZ
	for i := 1; i < len(tris); i++ {
		if tris[i].minX < minX {
			minX = tris[i].minX
		}
		if tris[i].maxX > maxX {
			maxX = tris[i].maxX
		}
		if tris[i].minZ < minZ {
			minZ = tris[i].minZ
		}
		if tris[i].maxZ > maxZ {
			maxZ = tris[i].maxZ
		}
	}
	side := int(math.Sqrt(float64(len(tris))))
	if side < 4 {
		side = 4
	}
	if side > 64 {
		side = 64
	}
	spanX := maxX - minX
	spanZ := maxZ - minZ
	if spanX < 1e-6 {
		spanX = 1.0
	}
	if spanZ < 1e-6 {
		spanZ = 1.0
	}
	g := &mnvmXZGrid{
		minX:     minX,
		minZ:     minZ,
		invCellX: float64(side) / spanX,
		invCellZ: float64(side) / spanZ,
		nx:       side,
		nz:       side,
		cells:    make([][]int, side*side),
	}
	for ti := range tris {
		t := &tris[ti]
		if t.degenerate {
			continue
		}
		ix0 := mnvmClampInt(int((t.minX-g.minX)*g.invCellX), 0, g.nx-1)
		ix1 := mnvmClampInt(int((t.maxX-g.minX)*g.invCellX), 0, g.nx-1)
		iz0 := mnvmClampInt(int((t.minZ-g.minZ)*g.invCellZ), 0, g.nz-1)
		iz1 := mnvmClampInt(int((t.maxZ-g.minZ)*g.invCellZ), 0, g.nz-1)
		for iz := iz0; iz <= iz1; iz++ {
			row := iz * g.nx
			for ix := ix0; ix <= ix1; ix++ {
				g.cells[row+ix] = append(g.cells[row+ix], ti)
			}
		}
	}
	return g
}

func mnvmHasCeilingHit(allTris []mnvmTriangle, grid *mnvmXZGrid, selfIdx int, centroid [3]float64, agentHeight float64) bool {
	rx := centroid[0]
	ry := centroid[1] + mnvmRayOriginEps
	rz := centroid[2]
	maxHitY := ry + agentHeight

	testTri := func(j int) bool {
		if j == selfIdx {
			return false
		}
		t := &allTris[j]
		if t.degenerate {
			return false
		}
		if rx < t.minX-mnvmBaryEps || rx > t.maxX+mnvmBaryEps ||
			rz < t.minZ-mnvmBaryEps || rz > t.maxZ+mnvmBaryEps {
			return false
		}
		if t.maxY < ry || t.minY > maxHitY {
			return false
		}
		hitY, ok := mnvmVerticalRayTriangle(rx, rz, t.v[0], t.v[1], t.v[2])
		if !ok {
			return false
		}
		dist := hitY - ry
		return dist > 0 && dist <= agentHeight
	}

	if grid != nil {
		ix := mnvmClampInt(int((rx-grid.minX)*grid.invCellX), 0, grid.nx-1)
		iz := mnvmClampInt(int((rz-grid.minZ)*grid.invCellZ), 0, grid.nz-1)
		for _, j := range grid.cells[iz*grid.nx+ix] {
			if testTri(j) {
				return true
			}
		}
		return false
	}

	for j := range allTris {
		if testTri(j) {
			return true
		}
	}
	return false
}

// mnvmVerticalRayTriangle intersects a vertical ray at (rx, rz) with triangle (a, b, c)
// regardless of face winding (double-sided), returning the intersection Y coordinate.
func mnvmVerticalRayTriangle(rx, rz float64, a, b, c [3]float64) (float64, bool) {
	d0x := b[0] - a[0]
	d0z := b[2] - a[2]
	d1x := c[0] - a[0]
	d1z := c[2] - a[2]
	det := d0x*d1z - d0z*d1x
	if math.Abs(det) <= mnvmAreaEps {
		return 0, false
	}
	dpx := rx - a[0]
	dpz := rz - a[2]
	invDet := 1.0 / det
	s := (dpx*d1z - dpz*d1x) * invDet
	t := (d0x*dpz - d0z*dpx) * invDet
	if s < -mnvmBaryEps || t < -mnvmBaryEps || (s+t) > 1.0+mnvmBaryEps {
		return 0, false
	}
	hitY := a[1] + s*(b[1]-a[1]) + t*(c[1]-a[1])
	return hitY, true
}

// --- Helpers ---

func mnvmMakeEdge(a, b int) mnvmEdgeKey {
	if a > b {
		a, b = b, a
	}
	return mnvmEdgeKey{A: a, B: b}
}

func mnvmParseHexColor(s string) ([3]float32, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return [3]float32{}, fmt.Errorf("meshnavmesh: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float32{}, fmt.Errorf("meshnavmesh: invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mnvmSRGBToLinear(r)),
		float32(mnvmSRGBToLinear(g)),
		float32(mnvmSRGBToLinear(b)),
	}, nil
}

func mnvmSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mnvmNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mnvmMat4Det3(m math3d.Mat4) float64 {
	a := float64(m[0])
	b := float64(m[4])
	c := float64(m[8])
	d := float64(m[1])
	e := float64(m[5])
	f := float64(m[9])
	g := float64(m[2])
	h := float64(m[6])
	i := float64(m[10])
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func mnvmClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mnvmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mnvmIsFiniteVec3(v [3]float64) bool {
	return mnvmIsFinite(v[0]) && mnvmIsFinite(v[1]) && mnvmIsFinite(v[2])
}

func mnvmCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mnvmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshnavmesh-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
