package scenelighting

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultPortalCellSize is the default voxel size in metres used for occluder voxelization and room flood-fill.
	DefaultPortalCellSize = 0.5
	// DefaultPortalShrink is the default conservative inward erosion in metres applied to the occluder proxy mesh.
	DefaultPortalShrink = 0.05
	// DefaultPortalMinWidth is the default minimum doorway/portal opening width in metres.
	DefaultPortalMinWidth = 0.6
	// DefaultPortalMaxWidth is the default maximum doorway/portal opening width in metres.
	DefaultPortalMaxWidth = 4.0

	maxPortalGridVoxels = 8_000_000
)

// PortalOptions configures conservative occluder proxy generation, room zone segmentation,
// doorway portal fitting and Potentially Visible Set (PVS) computation.
type PortalOptions struct {
	CellSize       float64
	Shrink         float64
	MinPortalWidth float64
	MaxPortalWidth float64
}

// DefaultPortalOptions returns the default settings for BuildPortalGraph.
func DefaultPortalOptions() PortalOptions {
	return PortalOptions{
		CellSize:       DefaultPortalCellSize,
		Shrink:         DefaultPortalShrink,
		MinPortalWidth: DefaultPortalMinWidth,
		MaxPortalWidth: DefaultPortalMaxWidth,
	}
}

// PortalRoom describes one connected walkable interior visibility cell/zone.
type PortalRoom struct {
	ID           int            `json:"id"`
	Name         string         `json:"name"`
	Center       [3]float64     `json:"center"`
	Bounds       scenecore4.Box `json:"bounds"`
	VoxelCount   int            `json:"voxelCount"`
	Volume       float64        `json:"volume"`
	Portals      []int          `json:"portals"`
	Neighbors    []int          `json:"neighbors"`
	VisibleRooms []int          `json:"visibleRooms"`
}

// PortalQuad describes an oriented doorway portal quad connecting two adjacent visibility cells.
type PortalQuad struct {
	ID     int        `json:"id"`
	Name   string     `json:"name"`
	Center [3]float64 `json:"center"`
	Normal [3]float64 `json:"normal"`
	Right  [3]float64 `json:"right"`
	Up     [3]float64 `json:"up"`
	Width  float64    `json:"width"`
	Height float64    `json:"height"`
	RoomA  int        `json:"roomA"`
	RoomB  int        `json:"roomB"`
}

// OccluderStats summarizes voxelization and greedy-meshed conservative occluder reduction metrics.
type OccluderStats struct {
	InputTriangles    int     `json:"inputTriangles"`
	OccluderTriangles int     `json:"occluderTriangles"`
	OccluderQuads     int     `json:"occluderQuads"`
	OccluderVertices  int     `json:"occluderVertices"`
	SolidVoxels       int     `json:"solidVoxels"`
	TriangleReduction float64 `json:"triangleReduction"`
	CellSize          float64 `json:"cellSize"`
	Shrink            float64 `json:"shrink"`
	GridDims          [3]int  `json:"gridDims"`
}

// PortalGraph is the complete occlusion proxy, room cell, doorway portal and PVS output.
type PortalGraph struct {
	CellSize       float64                   `json:"cellSize"`
	Shrink         float64                   `json:"shrink"`
	MinPortalWidth float64                   `json:"minPortalWidth"`
	MaxPortalWidth float64                   `json:"maxPortalWidth"`
	Bounds         scenecore4.Box            `json:"bounds"`
	Rooms          []PortalRoom              `json:"rooms"`
	Portals        []PortalQuad              `json:"portals"`
	PVS            [][]bool                  `json:"pvs"`
	OccluderStats  OccluderStats             `json:"occluderStats"`
	Occluder       *sceneobject.OccluderMesh `json:"-"`

	// roomCell is the room of each voxel of the grid at Bounds.Min with OccluderStats.GridDims cells, -1 outside every room; bvh holds the triangles the graph was built from; enclosed is false when no air was closed off and the rooms are the open-top fallback's. portal_rooms.go reads them.
	roomCell []int32
	bvh      *scenecore7.SurfaceBVH
	enclosed bool
}

func normalizePortalOptions(opts PortalOptions) (PortalOptions, error) {
	if opts == (PortalOptions{}) {
		return DefaultPortalOptions(), nil
	}
	if opts.CellSize == 0 {
		opts.CellSize = DefaultPortalCellSize
	}
	if opts.MinPortalWidth == 0 {
		opts.MinPortalWidth = DefaultPortalMinWidth
	}
	if opts.MaxPortalWidth == 0 {
		opts.MaxPortalWidth = DefaultPortalMaxWidth
	}
	if math.IsNaN(opts.CellSize) || math.IsInf(opts.CellSize, 0) || opts.CellSize <= 0 {
		return opts, fmt.Errorf("portal: cell-size must be positive and finite, got %v", opts.CellSize)
	}
	if math.IsNaN(opts.Shrink) || math.IsInf(opts.Shrink, 0) || opts.Shrink < 0 {
		return opts, fmt.Errorf("portal: shrink must be >= 0 and finite, got %v", opts.Shrink)
	}
	if math.IsNaN(opts.MinPortalWidth) || math.IsInf(opts.MinPortalWidth, 0) || opts.MinPortalWidth <= 0 {
		return opts, fmt.Errorf("portal: min-portal-width must be positive and finite, got %v", opts.MinPortalWidth)
	}
	if math.IsNaN(opts.MaxPortalWidth) || math.IsInf(opts.MaxPortalWidth, 0) || opts.MaxPortalWidth < opts.MinPortalWidth {
		return opts, fmt.Errorf("portal: max-portal-width (%v) must be >= min-portal-width (%v)", opts.MaxPortalWidth, opts.MinPortalWidth)
	}
	return opts, nil
}

// BuildPortalGraph extracts a conservative occluder proxy mesh, room visibility cells,
// doorway portals and a symmetric Potentially Visible Set (PVS) matrix from all visible
// world-space geometry in sc.
func BuildPortalGraph(sc *sceneclothedit1.Scene, opts PortalOptions) (*PortalGraph, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("scene: nil built scene")
	}
	meshes := sceneclothedit3.WorldMeshes(sc)
	totalTris := 0
	for _, m := range meshes {
		totalTris += len(m.Tris)
	}
	tris := make([][3][3]float64, 0, totalTris)
	for _, m := range meshes {
		for _, t := range m.Tris {
			if int(t[0]) >= len(m.Verts) || int(t[1]) >= len(m.Verts) || int(t[2]) >= len(m.Verts) {
				continue
			}
			tris = append(tris, [3][3]float64{
				m.Verts[t[0]],
				m.Verts[t[1]],
				m.Verts[t[2]],
			})
		}
	}
	return BuildPortalGraphTriangles(tris, opts)
}

// BuildPortalGraphTriangles runs conservative occluder generation, room segmentation,
// portal extraction and PVS visibility analysis on raw world-space triangles.
func BuildPortalGraphTriangles(inputTris [][3][3]float64, opts PortalOptions) (*PortalGraph, error) {
	cfg, err := normalizePortalOptions(opts)
	if err != nil {
		return nil, err
	}

	out := &PortalGraph{
		CellSize:       cfg.CellSize,
		Shrink:         cfg.Shrink,
		MinPortalWidth: cfg.MinPortalWidth,
		MaxPortalWidth: cfg.MaxPortalWidth,
		Rooms:          make([]PortalRoom, 0),
		Portals:        make([]PortalQuad, 0),
		PVS:            make([][]bool, 0),
		OccluderStats: OccluderStats{
			InputTriangles: len(inputTris),
			CellSize:       cfg.CellSize,
			Shrink:         cfg.Shrink,
		},
		Occluder: &sceneobject.OccluderMesh{},
	}
	if len(inputTris) == 0 {
		return out, nil
	}

	validTris, triNormals, bMin, bMax := solidTriangles(inputTris)
	if len(validTris) == 0 {
		return out, nil
	}
	out.Bounds = scenecore4.Box{Min: scenecore2.Vec(bMin), Max: scenecore2.Vec(bMax)}

	cs := cfg.CellSize
	nx := max(1, int(math.Ceil((bMax[0]-bMin[0])/cs)))
	ny := max(1, int(math.Ceil((bMax[1]-bMin[1])/cs)))
	nz := max(1, int(math.Ceil((bMax[2]-bMin[2])/cs)))
	totalVoxels := int64(nx) * int64(ny) * int64(nz)
	if totalVoxels > maxPortalGridVoxels {
		return nil, fmt.Errorf("portal: voxel grid %dx%dx%d (%d voxels) exceeds limit %d; increase -cell-size", nx, ny, nz, totalVoxels, maxPortalGridVoxels)
	}
	out.OccluderStats.GridDims = [3]int{nx, ny, nz}

	bvh := scenecore8.NewSurfaceBVH(validTris)

	// 1. Voxelize solid interior (for conservative occluder) and surface-blocked cells (for room/air flood-fill).
	vox := classifySolidVoxels(validTris, triNormals, bvh, bMin, [3]int{nx, ny, nz}, cs, cfg.Shrink)
	wallBlocked := vox.surface
	for id, in := range vox.inside {
		if in {
			wallBlocked[id] = true
		}
	}
	occluderSolid := vox.solid
	solidCount := vox.solidCount

	// 2. Build greedy-meshed conservative occluder proxy mesh eroded inward by cfg.Shrink.
	occMesh, occQuads := greedyMeshOccluder(occluderSolid, nx, ny, nz, bMin, cs, cfg.Shrink)
	out.Occluder = occMesh
	out.OccluderStats.SolidVoxels = solidCount
	out.OccluderStats.OccluderQuads = occQuads
	out.OccluderStats.OccluderVertices = len(occMesh.Positions)
	out.OccluderStats.OccluderTriangles = len(occMesh.Indices) / 3
	if len(inputTris) > 0 {
		out.OccluderStats.TriangleReduction = float64(len(inputTris)-out.OccluderStats.OccluderTriangles) / float64(len(inputTris))
	}

	// 3. Classify walkable interior air-space voxels.
	interiorAir, enclosed := classifyInteriorAir(wallBlocked, nx, ny, nz, bMin, cs, bvh)

	// 4. Detect doorway choke-points, flood-fill rooms and fit oriented portal quads.
	rooms, portals, roomCell := segmentRoomsAndPortals(interiorAir, wallBlocked, nx, ny, nz, bMin, cs, cfg, bvh)
	out.roomCell, out.bvh, out.enclosed = roomCell, bvh, enclosed

	// 5. Compute symmetric Potentially Visible Set (PVS) via portal sightline ray/frustum checks.
	pvs := computePortalPVS(rooms, portals, bvh)
	for i := range rooms {
		vis := make([]int, 0, len(rooms))
		for j := range rooms {
			if pvs[i][j] {
				vis = append(vis, j)
			}
		}
		rooms[i].VisibleRooms = vis
	}

	out.Rooms = rooms
	out.Portals = portals
	out.PVS = pvs
	return out, nil
}

// solidTriangles drops degenerate triangles from tris and returns the rest with their unit normals and bounds.
func solidTriangles(tris [][3][3]float64) (valid [][3][3]float64, normals [][3]float64, lo, hi [3]float64) {
	valid = make([][3][3]float64, 0, len(tris))
	normals = make([][3]float64, 0, len(tris))
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range tris {
		cr := scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
		nLen := math.Sqrt(scenecore3.Dot3(cr, cr))
		if nLen <= 1e-10 {
			continue
		}
		valid = append(valid, t)
		normals = append(normals, [3]float64{cr[0] / nLen, cr[1] / nLen, cr[2] / nLen})
		for _, v := range t {
			for a := range 3 {
				lo[a] = math.Min(lo[a], v[a])
				hi[a] = math.Max(hi[a], v[a])
			}
		}
	}
	return valid, normals, lo, hi
}

// solidVoxels classifies the cells of a grid indexed (y*nz+z)*nx+x: surface cells meet a triangle, inside cells have their center inside the solid, and solid cells also have every corner, inset by the shrink margin, inside it.
type solidVoxels struct {
	surface, inside, solid []bool
	solidCount             int
}

// classifySolidVoxels voxelizes the closed surface tris over a grid of dims cells of edge cs from origin.
func classifySolidVoxels(tris [][3][3]float64, triNormals [][3]float64, bvh *scenecore7.SurfaceBVH, origin [3]float64, dims [3]int, cs, shrink float64) solidVoxels {
	nx, ny, nz := dims[0], dims[1], dims[2]
	nTotal := nx * ny * nz
	idx3 := func(x, y, z int) int {
		return (y*nz+z)*nx + x
	}
	v := solidVoxels{surface: make([]bool, nTotal), inside: make([]bool, nTotal), solid: make([]bool, nTotal)}

	// Mark voxels whose slightly inset interior intersects any triangle.
	halfInset := cs*0.5 - cs*1e-3
	if halfInset <= 0 {
		halfInset = cs * 0.49
	}
	halfVec := [3]float64{halfInset, halfInset, halfInset}
	for _, t := range tris {
		tMin := [3]float64{
			min(t[0][0], min(t[1][0], t[2][0])),
			min(t[0][1], min(t[1][1], t[2][1])),
			min(t[0][2], min(t[1][2], t[2][2])),
		}
		tMax := [3]float64{
			max(t[0][0], max(t[1][0], t[2][0])),
			max(t[0][1], max(t[1][1], t[2][1])),
			max(t[0][2], max(t[1][2], t[2][2])),
		}
		x0 := sceneproctex.ClampInt(int(math.Floor((tMin[0]-origin[0])/cs)), 0, nx-1)
		x1 := sceneproctex.ClampInt(int(math.Floor((tMax[0]-origin[0])/cs)), 0, nx-1)
		y0 := sceneproctex.ClampInt(int(math.Floor((tMin[1]-origin[1])/cs)), 0, ny-1)
		y1 := sceneproctex.ClampInt(int(math.Floor((tMax[1]-origin[1])/cs)), 0, ny-1)
		z0 := sceneproctex.ClampInt(int(math.Floor((tMin[2]-origin[2])/cs)), 0, nz-1)
		z1 := sceneproctex.ClampInt(int(math.Floor((tMax[2]-origin[2])/cs)), 0, nz-1)
		for iy := y0; iy <= y1; iy++ {
			cy := origin[1] + (float64(iy)+0.5)*cs
			for iz := z0; iz <= z1; iz++ {
				cz := origin[2] + (float64(iz)+0.5)*cs
				for ix := x0; ix <= x1; ix++ {
					id := idx3(ix, iy, iz)
					if v.surface[id] {
						continue
					}
					cx := origin[0] + (float64(ix)+0.5)*cs
					if triIntersectsAABB(t, [3]float64{cx, cy, cz}, halfVec) {
						v.surface[id] = true
					}
				}
			}
		}
	}

	// Classify interior solid voxels via signed ray-crossing majority vote.
	// A voxel is conservatively marked solid only if its center and all 8
	// shrink-inset corners lie strictly inside the solid volume, guaranteeing zero
	// protrusion outside visual walls.
	cornerMargin := shrink
	if cornerMargin < cs*0.02 {
		cornerMargin = cs * 0.02
	}
	if cornerMargin > cs*0.45 {
		cornerMargin = cs * 0.45
	}
	for iy := range ny {
		y0 := origin[1] + float64(iy)*cs
		y1 := y0 + cs
		cy := 0.5 * (y0 + y1)
		for iz := range nz {
			z0 := origin[2] + float64(iz)*cs
			z1 := z0 + cs
			cz := 0.5 * (z0 + z1)
			for ix := range nx {
				x0 := origin[0] + float64(ix)*cs
				x1 := x0 + cs
				cx := 0.5 * (x0 + x1)
				if !isPointInsideSolid(bvh, triNormals, [3]float64{cx, cy, cz}) {
					continue
				}
				id := idx3(ix, iy, iz)
				v.inside[id] = true
				if allCornersInsideSolid(bvh, triNormals, x0+cornerMargin, x1-cornerMargin, y0+cornerMargin, y1-cornerMargin, z0+cornerMargin, z1-cornerMargin) {
					v.solid[id] = true
					v.solidCount++
				}
			}
		}
	}
	return v
}

// Three deterministic non-axis-aligned unit ray directions to avoid edge/vertex grazing artifacts.
var portalParityRays = [3][3]float64{
	{0.9136723189, 0.2718941271, 0.3053214568},
	{-0.2930871422, 0.8973124511, 0.3317208914},
	{0.2412987612, -0.3591248731, 0.9018892341},
}

func isPointInsideSolid(bvh *scenecore7.SurfaceBVH, triNormals [][3]float64, p [3]float64) bool {
	votes := 0
	for _, d := range portalParityRays {
		signed := 0
		bvh.Walk(p, d, 1e-7, math.Inf(1), func(ti int32) bool {
			if t, ok := scenecore6.RayTri(p, d, &bvh.Tris[ti]); ok && t > 1e-7 {
				dn := scenecore3.Dot3(d, triNormals[ti])
				if dn > 1e-9 {
					signed++
				} else if dn < -1e-9 {
					signed--
				}
			}
			return true
		})
		if signed > 0 {
			votes++
			if votes >= 2 {
				return true
			}
		}
	}
	return false
}

func allCornersInsideSolid(bvh *scenecore7.SurfaceBVH, triNormals [][3]float64, x0, x1, y0, y1, z0, z1 float64) bool {
	xs := [2]float64{x0, x1}
	ys := [2]float64{y0, y1}
	zs := [2]float64{z0, z1}
	for _, x := range xs {
		for _, y := range ys {
			for _, z := range zs {
				if !isPointInsideSolid(bvh, triNormals, [3]float64{x, y, z}) {
					return false
				}
			}
		}
	}
	return true
}

// greedyMeshOccluder extracts axis-aligned exposed faces from solid voxels, merges coplanar
// rectangular runs via 2D greedy meshing, and erodes every quad inward by shrink metres so
// the resulting occluder stays strictly inside the visual geometry.
func greedyMeshOccluder(solid []bool, nx, ny, nz int, origin [3]float64, cs, shrink float64) (*sceneobject.OccluderMesh, int) {
	mesh := &sceneobject.OccluderMesh{}
	if len(solid) == 0 {
		return mesh, 0
	}
	at := func(x, y, z int) bool {
		if x < 0 || x >= nx || y < 0 || y >= ny || z < 0 || z >= nz {
			return false
		}
		return solid[(y*nz+z)*nx+x]
	}

	dims := [3]int{nx, ny, nz}
	quadCount := 0

	// Six faces: axis in {0=X, 1=Y, 2=Z}, sign in {-1, +1}.
	for axis := range 3 {
		uAxis := (axis + 1) % 3
		vAxis := (axis + 2) % 3
		nS := dims[axis]
		nU := dims[uAxis]
		nV := dims[vAxis]

		mask := make([]bool, nU*nV)

		for _, sign := range [2]int{-1, 1} {
			var normal [3]float64
			normal[axis] = float64(sign)

			for s := range nS {
				// Build exposed-face mask on slice s.
				hasAny := false
				for v := range nV {
					for u := range nU {
						var c, nb [3]int
						c[axis], c[uAxis], c[vAxis] = s, u, v
						nb = c
						nb[axis] += sign
						exposed := at(c[0], c[1], c[2]) && !at(nb[0], nb[1], nb[2])
						mask[v*nU+u] = exposed
						if exposed {
							hasAny = true
						}
					}
				}
				if !hasAny {
					continue
				}

				// 2D greedy rectangle merging over (u, v).
				for v := 0; v < nV; v++ {
					for u := 0; u < nU; {
						if !mask[v*nU+u] {
							u++
							continue
						}
						w := 1
						for u+w < nU && mask[v*nU+u+w] {
							w++
						}
						h := 1
						for v+h < nV {
							rowOK := true
							for du := range w {
								if !mask[(v+h)*nU+u+du] {
									rowOK = false
									break
								}
							}
							if !rowOK {
								break
							}
							h++
						}
						for dv := range h {
							for du := range w {
								mask[(v+dv)*nU+u+du] = false
							}
						}

						// Compute world-space coordinates and apply conservative inward erosion.
						var planeCoord float64
						if sign > 0 {
							planeCoord = origin[axis] + float64(s+1)*cs - shrink
						} else {
							planeCoord = origin[axis] + float64(s)*cs + shrink
						}
						u0 := origin[uAxis] + float64(u)*cs + shrink
						u1 := origin[uAxis] + float64(u+w)*cs - shrink
						v0 := origin[vAxis] + float64(v)*cs + shrink
						v1 := origin[vAxis] + float64(v+h)*cs - shrink
						if u1 <= u0+1e-6 || v1 <= v0+1e-6 {
							u += w
							continue
						}

						var p0, p1, p2, p3 [3]float64
						p0[axis], p0[uAxis], p0[vAxis] = planeCoord, u0, v0
						p1[axis], p1[uAxis], p1[vAxis] = planeCoord, u1, v0
						p2[axis], p2[uAxis], p2[vAxis] = planeCoord, u1, v1
						p3[axis], p3[uAxis], p3[vAxis] = planeCoord, u0, v1

						// Ensure CCW winding matches outward normal.
						cr := scenecore3.Cross3(scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0))
						base := uint32(len(mesh.Positions))
						mesh.Positions = append(mesh.Positions, p0, p1, p2, p3)
						mesh.Normals = append(mesh.Normals, normal, normal, normal, normal)
						if scenecore3.Dot3(cr, normal) >= 0 {
							mesh.Indices = append(mesh.Indices, base, base+1, base+2, base, base+2, base+3)
						} else {
							mesh.Indices = append(mesh.Indices, base, base+2, base+1, base, base+3, base+2)
						}
						quadCount++
						u += w
					}
				}
			}
		}
	}
	return mesh, quadCount
}

// classifyInteriorAir separates walkable interior air-space from exterior air.
// For enclosed buildings (with ceilings), 3D boundary flood-fill isolates the interior.
// For open-top levels (no ceiling) or buildings with open exterior doors, it falls back
// to floor-supported air columns bounded horizontally by level geometry.
func classifyInteriorAir(wallBlocked []bool, nx, ny, nz int, origin [3]float64, cs float64, bvh *scenecore7.SurfaceBVH) ([]bool, bool) {
	px, py, pz := nx+2, ny+2, nz+2
	pIdx := func(x, y, z int) int {
		return (y*pz+z)*px + x
	}
	gIdx := func(x, y, z int) int {
		return (y*nz+z)*nx + x
	}

	exterior := make([]bool, px*py*pz)
	queue := make([]int, 0, px*py*2+px*pz*2+py*pz*2)
	enqueue := func(x, y, z int) {
		id := pIdx(x, y, z)
		if exterior[id] {
			return
		}
		exterior[id] = true
		queue = append(queue, id)
	}

	// Seed the 6 padded outer faces.
	for y := range py {
		for z := range pz {
			enqueue(0, y, z)
			enqueue(px-1, y, z)
		}
	}
	for y := range py {
		for x := range px {
			enqueue(x, y, 0)
			enqueue(x, y, pz-1)
		}
	}
	for z := range pz {
		for x := range px {
			enqueue(x, 0, z)
			enqueue(x, py-1, z)
		}
	}

	dirs := [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		cx := cur % px
		rem := cur / px
		cz := rem % pz
		cy := rem / pz
		for _, d := range dirs {
			nxp, nyp, nzp := cx+d[0], cy+d[1], cz+d[2]
			if nxp < 0 || nxp >= px || nyp < 0 || nyp >= py || nzp < 0 || nzp >= pz {
				continue
			}
			nid := pIdx(nxp, nyp, nzp)
			if exterior[nid] {
				continue
			}
			// Check if the target cell is inside the inner grid and blocked.
			gx, gy, gz := nxp-1, nyp-1, nzp-1
			if gx >= 0 && gx < nx && gy >= 0 && gy < ny && gz >= 0 && gz < nz {
				if wallBlocked[gIdx(gx, gy, gz)] {
					continue
				}
				// Check a zero-thickness wall on the face between current and neighbor, also when current is a padding cell: a thin wall on the level's bounds lies on the face between the padding and the grid, inside no cell's inset box.
				if stepBlockedByFace(bvh, origin, cs, cx-1, cy-1, cz-1, d) {
					continue
				}
			}
			exterior[nid] = true
			queue = append(queue, nid)
		}
	}

	interior := make([]bool, nx*ny*nz)
	interiorCount := 0
	for y := range ny {
		for z := range nz {
			for x := range nx {
				gid := gIdx(x, y, z)
				if !wallBlocked[gid] && !exterior[pIdx(x+1, y+1, z+1)] {
					interior[gid] = true
					interiorCount++
				}
			}
		}
	}
	if interiorCount > 0 {
		return interior, true
	}

	// Open-top / open-exterior fallback: mark non-blocked voxels that sit above a floor
	// cell in the same column and below the top of the level bounding volume.
	for z := range nz {
		for x := range nx {
			seenFloor := false
			for y := range ny {
				gid := gIdx(x, y, z)
				if wallBlocked[gid] {
					seenFloor = true
					continue
				}
				if seenFloor {
					interior[gid] = true
				}
			}
		}
	}
	return interior, false
}

// stepBlockedByFace checks whether a zero-thickness triangle lies directly between two
// adjacent voxel centers along direction d.
func stepBlockedByFace(bvh *scenecore7.SurfaceBVH, origin [3]float64, cs float64, x, y, z int, d [3]int) bool {
	o := [3]float64{
		origin[0] + (float64(x)+0.5)*cs,
		origin[1] + (float64(y)+0.5)*cs,
		origin[2] + (float64(z)+0.5)*cs,
	}
	dir := [3]float64{float64(d[0]), float64(d[1]), float64(d[2])}
	return bvh.AnyHit(o, dir, 1e-5, cs-1e-5, -1)
}

const (
	chokeNone  uint8 = 0
	chokeAxisX uint8 = 1 // passage along X (normal ±X), wall jambs along Z
	chokeAxisZ uint8 = 2 // passage along Z (normal ±Z), wall jambs along X
)

// segmentRoomsAndPortals identifies doorway choke-points in interiorAir, flood-fills
// disconnected room zones, absorbs non-separating choke candidates back into their rooms,
// and fits oriented portal quads for every inter-room opening.
func segmentRoomsAndPortals(
	interiorAir []bool,
	wallBlocked []bool,
	nx, ny, nz int,
	origin [3]float64,
	cs float64,
	cfg PortalOptions,
	bvh *scenecore7.SurfaceBVH,
) ([]PortalRoom, []PortalQuad, []int32) {
	nTotal := nx * ny * nz
	gIdx := func(x, y, z int) int {
		return (y*nz+z)*nx + x
	}
	isAir := func(x, y, z int) bool {
		if x < 0 || x >= nx || y < 0 || y >= ny || z < 0 || z >= nz {
			return false
		}
		return interiorAir[gIdx(x, y, z)]
	}
	isBlocked := func(x, y, z int) bool {
		if x < 0 || x >= nx || y < 0 || y >= ny || z < 0 || z >= nz {
			return true
		}
		return wallBlocked[gIdx(x, y, z)] || !interiorAir[gIdx(x, y, z)]
	}

	// Measure contiguous air span along Z at (x, y, z). Returns span length in cells and whether both ends hit blocked walls.
	spanAlongZ := func(x, y, z int) (int, bool) {
		if !isAir(x, y, z) {
			return 0, false
		}
		lo := z
		for lo > 0 && isAir(x, y, lo-1) && !stepBlockedByFace(bvh, origin, cs, x, y, lo, [3]int{0, 0, -1}) {
			lo--
		}
		hi := z
		for hi+1 < nz && isAir(x, y, hi+1) && !stepBlockedByFace(bvh, origin, cs, x, y, hi, [3]int{0, 0, 1}) {
			hi++
		}
		bounded := isBlocked(x, y, lo-1) && isBlocked(x, y, hi+1)
		return hi - lo + 1, bounded
	}

	// Measure contiguous air span along X at (x, y, z).
	spanAlongX := func(x, y, z int) (int, bool) {
		if !isAir(x, y, z) {
			return 0, false
		}
		lo := x
		for lo > 0 && isAir(lo-1, y, z) && !stepBlockedByFace(bvh, origin, cs, lo, y, z, [3]int{-1, 0, 0}) {
			lo--
		}
		hi := x
		for hi+1 < nx && isAir(hi+1, y, z) && !stepBlockedByFace(bvh, origin, cs, hi, y, z, [3]int{1, 0, 0}) {
			hi++
		}
		bounded := isBlocked(lo-1, y, z) && isBlocked(hi+1, y, z)
		return hi - lo + 1, bounded
	}

	maxDepthCells := max(2, int(math.Ceil(cfg.MaxPortalWidth/cs)))
	choke := make([]uint8, nTotal)

	for y := range ny {
		for z := range nz {
			for x := range nx {
				if !isAir(x, y, z) {
					continue
				}
				gid := gIdx(x, y, z)

				// Check X-passage choke (narrow along Z, widens on both -X and +X).
				sz, boundedZ := spanAlongZ(x, y, z)
				wz := float64(sz) * cs
				isChokeX := false
				if boundedZ && wz >= cfg.MinPortalWidth-1e-6 && wz <= cfg.MaxPortalWidth+1e-6 {
					widerNeg := false
					for step := 1; step <= maxDepthCells; step++ {
						px := x - step
						if !isAir(px, y, z) || stepBlockedByFace(bvh, origin, cs, px+1, y, z, [3]int{-1, 0, 0}) {
							break
						}
						nsz, _ := spanAlongZ(px, y, z)
						if nsz > sz {
							widerNeg = true
							break
						}
					}
					widerPos := false
					if widerNeg {
						for step := 1; step <= maxDepthCells; step++ {
							px := x + step
							if !isAir(px, y, z) || stepBlockedByFace(bvh, origin, cs, px-1, y, z, [3]int{1, 0, 0}) {
								break
							}
							nsz, _ := spanAlongZ(px, y, z)
							if nsz > sz {
								widerPos = true
								break
							}
						}
					}
					if widerNeg && widerPos {
						isChokeX = true
					}
				}

				// Check Z-passage choke (narrow along X, widens on both -Z and +Z).
				sx, boundedX := spanAlongX(x, y, z)
				wx := float64(sx) * cs
				isChokeZ := false
				if boundedX && wx >= cfg.MinPortalWidth-1e-6 && wx <= cfg.MaxPortalWidth+1e-6 {
					widerNeg := false
					for step := 1; step <= maxDepthCells; step++ {
						pz := z - step
						if !isAir(x, y, pz) || stepBlockedByFace(bvh, origin, cs, x, y, pz+1, [3]int{0, 0, -1}) {
							break
						}
						nsx, _ := spanAlongX(x, y, pz)
						if nsx > sx {
							widerNeg = true
							break
						}
					}
					widerPos := false
					if widerNeg {
						for step := 1; step <= maxDepthCells; step++ {
							pz := z + step
							if !isAir(x, y, pz) || stepBlockedByFace(bvh, origin, cs, x, y, pz-1, [3]int{0, 0, 1}) {
								break
							}
							nsx, _ := spanAlongX(x, y, pz)
							if nsx > sx {
								widerPos = true
								break
							}
						}
					}
					if widerNeg && widerPos {
						isChokeZ = true
					}
				}

				switch {
				case isChokeX && !isChokeZ:
					choke[gid] = chokeAxisX
				case isChokeZ && !isChokeX:
					choke[gid] = chokeAxisZ
				case isChokeX && isChokeZ:
					if sz <= sx {
						choke[gid] = chokeAxisX
					} else {
						choke[gid] = chokeAxisZ
					}
				}
			}
		}
	}

	// Flood-fill non-choke interior air voxels into initial room components.
	roomID := make([]int, nTotal)
	for i := range roomID {
		roomID[i] = -1
	}
	dirs := [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}

	type rawRoom struct {
		minI, maxI [3]int
		count      int
		sum        [3]float64
	}
	var rawRooms []rawRoom

	queue := make([]int, 0, 256)
	for y := range ny {
		for z := range nz {
			for x := range nx {
				start := gIdx(x, y, z)
				if !interiorAir[start] || choke[start] != chokeNone || roomID[start] >= 0 {
					continue
				}
				rid := len(rawRooms)
				rr := rawRoom{
					minI: [3]int{x, y, z},
					maxI: [3]int{x, y, z},
				}
				roomID[start] = rid
				queue = append(queue[:0], start)
				for head := 0; head < len(queue); head++ {
					cur := queue[head]
					cx := cur % nx
					rem := cur / nx
					cz := rem % nz
					cy := rem / nz
					rr.count++
					rr.sum[0] += origin[0] + (float64(cx)+0.5)*cs
					rr.sum[1] += origin[1] + (float64(cy)+0.5)*cs
					rr.sum[2] += origin[2] + (float64(cz)+0.5)*cs
					if cx < rr.minI[0] {
						rr.minI[0] = cx
					}
					if cy < rr.minI[1] {
						rr.minI[1] = cy
					}
					if cz < rr.minI[2] {
						rr.minI[2] = cz
					}
					if cx > rr.maxI[0] {
						rr.maxI[0] = cx
					}
					if cy > rr.maxI[1] {
						rr.maxI[1] = cy
					}
					if cz > rr.maxI[2] {
						rr.maxI[2] = cz
					}

					for _, d := range dirs {
						nx2, ny2, nz2 := cx+d[0], cy+d[1], cz+d[2]
						if nx2 < 0 || nx2 >= nx || ny2 < 0 || ny2 >= ny || nz2 < 0 || nz2 >= nz {
							continue
						}
						nid := gIdx(nx2, ny2, nz2)
						if !interiorAir[nid] || choke[nid] != chokeNone || roomID[nid] >= 0 {
							continue
						}
						if stepBlockedByFace(bvh, origin, cs, cx, cy, cz, d) {
							continue
						}
						roomID[nid] = rid
						queue = append(queue, nid)
					}
				}
				rawRooms = append(rawRooms, rr)
			}
		}
	}

	// Group connected choke voxels of the same axis into candidate portals.
	visitedChoke := make([]bool, nTotal)
	type rawPortal struct {
		axis       uint8
		minI, maxI [3]int
		roomNeg    int
		roomPos    int
	}
	var rawPortals []rawPortal

	for y := range ny {
		for z := range nz {
			for x := range nx {
				start := gIdx(x, y, z)
				axis := choke[start]
				if axis == chokeNone || visitedChoke[start] {
					continue
				}
				visitedChoke[start] = true
				queue = append(queue[:0], start)
				voxels := make([]int, 0, 32)
				minI := [3]int{x, y, z}
				maxI := [3]int{x, y, z}
				negCounts := make(map[int]int)
				posCounts := make(map[int]int)

				for head := 0; head < len(queue); head++ {
					cur := queue[head]
					voxels = append(voxels, cur)
					cx := cur % nx
					rem := cur / nx
					cz := rem % nz
					cy := rem / nz
					if cx < minI[0] {
						minI[0] = cx
					}
					if cy < minI[1] {
						minI[1] = cy
					}
					if cz < minI[2] {
						minI[2] = cz
					}
					if cx > maxI[0] {
						maxI[0] = cx
					}
					if cy > maxI[1] {
						maxI[1] = cy
					}
					if cz > maxI[2] {
						maxI[2] = cz
					}

					// Inspect adjacent non-choke rooms along the passage axis.
					if axis == chokeAxisX {
						if cx > 0 && !stepBlockedByFace(bvh, origin, cs, cx, cy, cz, [3]int{-1, 0, 0}) {
							if rid := roomID[gIdx(cx-1, cy, cz)]; rid >= 0 {
								negCounts[rid]++
							}
						}
						if cx+1 < nx && !stepBlockedByFace(bvh, origin, cs, cx, cy, cz, [3]int{1, 0, 0}) {
							if rid := roomID[gIdx(cx+1, cy, cz)]; rid >= 0 {
								posCounts[rid]++
							}
						}
					} else {
						if cz > 0 && !stepBlockedByFace(bvh, origin, cs, cx, cy, cz, [3]int{0, 0, -1}) {
							if rid := roomID[gIdx(cx, cy, cz-1)]; rid >= 0 {
								negCounts[rid]++
							}
						}
						if cz+1 < nz && !stepBlockedByFace(bvh, origin, cs, cx, cy, cz, [3]int{0, 0, 1}) {
							if rid := roomID[gIdx(cx, cy, cz+1)]; rid >= 0 {
								posCounts[rid]++
							}
						}
					}

					for _, d := range dirs {
						nx2, ny2, nz2 := cx+d[0], cy+d[1], cz+d[2]
						if nx2 < 0 || nx2 >= nx || ny2 < 0 || ny2 >= ny || nz2 < 0 || nz2 >= nz {
							continue
						}
						nid := gIdx(nx2, ny2, nz2)
						if visitedChoke[nid] || choke[nid] != axis {
							continue
						}
						if stepBlockedByFace(bvh, origin, cs, cx, cy, cz, d) {
							continue
						}
						visitedChoke[nid] = true
						queue = append(queue, nid)
					}
				}

				rNeg := dominantKey(negCounts)
				rPos := dominantKey(posCounts)
				if rNeg >= 0 && rPos >= 0 && rNeg != rPos {
					rawPortals = append(rawPortals, rawPortal{
						axis:    axis,
						minI:    minI,
						maxI:    maxI,
						roomNeg: rNeg,
						roomPos: rPos,
					})
				} else {
					// Not a true separator between two distinct rooms (e.g. alcove or pillar gap):
					// absorb its voxels back into the bordering room so room bounds stay accurate.
					target := rNeg
					if target < 0 {
						target = rPos
					}
					if target >= 0 {
						rr := &rawRooms[target]
						for _, cur := range voxels {
							cx := cur % nx
							rem := cur / nx
							cz := rem % nz
							cy := rem / nz
							roomID[cur] = target
							rr.count++
							rr.sum[0] += origin[0] + (float64(cx)+0.5)*cs
							rr.sum[1] += origin[1] + (float64(cy)+0.5)*cs
							rr.sum[2] += origin[2] + (float64(cz)+0.5)*cs
							if cx < rr.minI[0] {
								rr.minI[0] = cx
							}
							if cy < rr.minI[1] {
								rr.minI[1] = cy
							}
							if cz < rr.minI[2] {
								rr.minI[2] = cz
							}
							if cx > rr.maxI[0] {
								rr.maxI[0] = cx
							}
							if cy > rr.maxI[1] {
								rr.maxI[1] = cy
							}
							if cz > rr.maxI[2] {
								rr.maxI[2] = cz
							}
						}
					}
				}
			}
		}
	}

	if len(rawRooms) == 0 {
		return []PortalRoom{}, []PortalQuad{}, nil
	}

	// Build PortalRoom structs and sort deterministically by spatial bounds.
	type indexedRoom struct {
		oldID int
		room  PortalRoom
	}
	indexed := make([]indexedRoom, 0, len(rawRooms))
	voxelVol := cs * cs * cs
	for oldID, rr := range rawRooms {
		if rr.count == 0 {
			continue
		}
		b := scenecore4.Box{
			Min: scenecore2.Vec{
				origin[0] + float64(rr.minI[0])*cs,
				origin[1] + float64(rr.minI[1])*cs,
				origin[2] + float64(rr.minI[2])*cs,
			},
			Max: scenecore2.Vec{
				origin[0] + float64(rr.maxI[0]+1)*cs,
				origin[1] + float64(rr.maxI[1]+1)*cs,
				origin[2] + float64(rr.maxI[2]+1)*cs,
			},
		}
		indexed = append(indexed, indexedRoom{
			oldID: oldID,
			room: PortalRoom{
				Center: [3]float64{
					rr.sum[0] / float64(rr.count),
					rr.sum[1] / float64(rr.count),
					rr.sum[2] / float64(rr.count),
				},
				Bounds:       b,
				VoxelCount:   rr.count,
				Volume:       float64(rr.count) * voxelVol,
				Portals:      make([]int, 0),
				Neighbors:    make([]int, 0),
				VisibleRooms: make([]int, 0),
			},
		})
	}
	slices.SortFunc(indexed, func(a, b indexedRoom) int {
		for k := range 3 {
			if c := cmp.Compare(a.room.Bounds.Min[k], b.room.Bounds.Min[k]); c != 0 {
				return c
			}
		}
		for k := range 3 {
			if c := cmp.Compare(a.room.Bounds.Max[k], b.room.Bounds.Max[k]); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.oldID, b.oldID)
	})

	remap := make([]int, len(rawRooms))
	for i := range remap {
		remap[i] = -1
	}
	rooms := make([]PortalRoom, len(indexed))
	for newID, ir := range indexed {
		remap[ir.oldID] = newID
		ir.room.ID = newID
		ir.room.Name = fmt.Sprintf("room_%d", newID)
		rooms[newID] = ir.room
	}

	// Build oriented PortalQuad structs.
	portals := make([]PortalQuad, 0, len(rawPortals))
	for _, rp := range rawPortals {
		rNeg := remap[rp.roomNeg]
		rPos := remap[rp.roomPos]
		if rNeg < 0 || rPos < 0 || rNeg == rPos {
			continue
		}
		x0 := origin[0] + float64(rp.minI[0])*cs
		x1 := origin[0] + float64(rp.maxI[0]+1)*cs
		y0 := origin[1] + float64(rp.minI[1])*cs
		y1 := origin[1] + float64(rp.maxI[1]+1)*cs
		z0 := origin[2] + float64(rp.minI[2])*cs
		z1 := origin[2] + float64(rp.maxI[2]+1)*cs

		center := [3]float64{0.5 * (x0 + x1), 0.5 * (y0 + y1), 0.5 * (z0 + z1)}
		up := [3]float64{0, 1, 0}
		var normal [3]float64
		var width float64
		height := y1 - y0

		roomA, roomB := rNeg, rPos
		sign := 1.0
		if roomA > roomB {
			roomA, roomB = roomB, roomA
			sign = -1.0
		}
		if rp.axis == chokeAxisX {
			normal = [3]float64{sign, 0, 0}
			width = z1 - z0
		} else {
			normal = [3]float64{0, 0, sign}
			width = x1 - x0
		}
		right := scenecore3.Cross3(up, normal)

		portals = append(portals, PortalQuad{
			Center: center,
			Normal: normal,
			Right:  right,
			Up:     up,
			Width:  width,
			Height: height,
			RoomA:  roomA,
			RoomB:  roomB,
		})
	}

	slices.SortFunc(portals, func(a, b PortalQuad) int {
		if c := cmp.Compare(a.RoomA, b.RoomA); c != 0 {
			return c
		}
		if c := cmp.Compare(a.RoomB, b.RoomB); c != 0 {
			return c
		}
		for k := range 3 {
			if c := cmp.Compare(a.Center[k], b.Center[k]); c != 0 {
				return c
			}
		}
		return 0
	})
	for i := range portals {
		portals[i].ID = i
		portals[i].Name = fmt.Sprintf("portal_%d", i)
		a, b := portals[i].RoomA, portals[i].RoomB
		rooms[a].Portals = append(rooms[a].Portals, i)
		rooms[b].Portals = append(rooms[b].Portals, i)
		if !slices.Contains(rooms[a].Neighbors, b) {
			rooms[a].Neighbors = append(rooms[a].Neighbors, b)
		}
		if !slices.Contains(rooms[b].Neighbors, a) {
			rooms[b].Neighbors = append(rooms[b].Neighbors, a)
		}
	}
	for i := range rooms {
		slices.Sort(rooms[i].Portals)
		slices.Sort(rooms[i].Neighbors)
	}

	cells := make([]int32, nTotal)
	for i, rid := range roomID {
		cells[i] = -1
		if rid >= 0 {
			cells[i] = int32(remap[rid])
		}
	}
	return rooms, portals, cells
}

func dominantKey(counts map[int]int) int {
	bestKey := -1
	bestVal := 0
	for k, v := range counts {
		if v > bestVal || (v == bestVal && (bestKey < 0 || k < bestKey)) {
			bestKey = k
			bestVal = v
		}
	}
	return bestKey
}

// computePortalPVS computes a symmetric Potentially Visible Set matrix across all rooms
// using portal-to-portal sightline frustum/ray checks against the level BVH.
func computePortalPVS(rooms []PortalRoom, portals []PortalQuad, bvh *scenecore7.SurfaceBVH) [][]bool {
	n := len(rooms)
	pvs := make([][]bool, n)
	for i := range n {
		pvs[i] = make([]bool, n)
		pvs[i][i] = true
	}
	// Directly connected rooms are always mutually visible.
	for _, p := range portals {
		if p.RoomA >= 0 && p.RoomA < n && p.RoomB >= 0 && p.RoomB < n {
			pvs[p.RoomA][p.RoomB] = true
			pvs[p.RoomB][p.RoomA] = true
		}
	}
	if n <= 2 || len(portals) < 2 {
		return pvs
	}

	// Precompute deterministic 3x3 sample points on each portal quad.
	samples := make([][][3]float64, len(portals))
	offsets := [3]float64{-0.35, 0.0, 0.35}
	for i, p := range portals {
		pts := make([][3]float64, 0, 9)
		for _, ou := range offsets {
			for _, ov := range offsets {
				pts = append(pts, [3]float64{
					p.Center[0] + p.Right[0]*(ou*p.Width) + p.Up[0]*(ov*p.Height),
					p.Center[1] + p.Right[1]*(ou*p.Width) + p.Up[1]*(ov*p.Height),
					p.Center[2] + p.Right[2]*(ou*p.Width) + p.Up[2]*(ov*p.Height),
				})
			}
		}
		samples[i] = pts
	}

	// DFS through portal sequences from each source room to test multi-portal sightlines.
	const maxPortalDepth = 6
	visited := make([]bool, n)
	chain := make([]int, 0, maxPortalDepth)

	var dfs func(src, cur int)
	dfs = func(src, cur int) {
		if len(chain) >= maxPortalDepth {
			return
		}
		for _, pid := range rooms[cur].Portals {
			p := &portals[pid]
			next := p.RoomA
			if next == cur {
				next = p.RoomB
			}
			if visited[next] {
				continue
			}
			chain = append(chain, pid)
			visible := true
			if len(chain) >= 2 && !pvs[src][next] {
				visible = portalChainHasSightline(chain, portals, samples, bvh)
			}
			if visible {
				pvs[src][next] = true
				pvs[next][src] = true
				visited[next] = true
				dfs(src, next)
				visited[next] = false
			}
			chain = chain[:len(chain)-1]
		}
	}

	for src := range n {
		visited[src] = true
		dfs(src, src)
		visited[src] = false
	}

	// Enforce strict symmetry.
	for i := range n {
		for j := i + 1; j < n; j++ {
			if pvs[i][j] || pvs[j][i] {
				pvs[i][j] = true
				pvs[j][i] = true
			}
		}
	}
	return pvs
}

// portalChainHasSightline tests whether any ray from a sample point on the first portal
// to a sample point on the last portal passes through all intermediate portal quads
// without hitting solid level geometry.
func portalChainHasSightline(chain []int, portals []PortalQuad, samples [][][3]float64, bvh *scenecore7.SurfaceBVH) bool {
	first := chain[0]
	last := chain[len(chain)-1]
	mid := chain[1 : len(chain)-1]

	for _, a := range samples[first] {
		for _, b := range samples[last] {
			diff := scenecore3.Sub3(b, a)
			dist := math.Sqrt(scenecore3.Dot3(diff, diff))
			if dist <= 1e-5 {
				continue
			}
			dir := [3]float64{diff[0] / dist, diff[1] / dist, diff[2] / dist}

			// Verify the segment passes through every intermediate portal quad.
			passesAll := true
			for _, mpid := range mid {
				if !segmentHitsPortalQuad(a, dir, dist, &portals[mpid]) {
					passesAll = false
					break
				}
			}
			if !passesAll {
				continue
			}

			// Verify unobstructed line of sight against the level geometry BVH.
			if !bvh.AnyHit(a, dir, 1e-3, dist-1e-3, -1) {
				return true
			}
		}
	}
	return false
}

func segmentHitsPortalQuad(o, d [3]float64, maxDist float64, p *PortalQuad) bool {
	denom := scenecore3.Dot3(d, p.Normal)
	if math.Abs(denom) < 1e-9 {
		return false
	}
	t := scenecore3.Dot3(scenecore3.Sub3(p.Center, o), p.Normal) / denom
	if t <= 1e-5 || t >= maxDist-1e-5 {
		return false
	}
	hit := [3]float64{o[0] + t*d[0], o[1] + t*d[1], o[2] + t*d[2]}
	rel := scenecore3.Sub3(hit, p.Center)
	u := scenecore3.Dot3(rel, p.Right)
	v := scenecore3.Dot3(rel, p.Up)
	return math.Abs(u) <= p.Width*0.5+1e-4 && math.Abs(v) <= p.Height*0.5+1e-4
}

// triIntersectsAABB implements Akenine-Möller's separating-axis test between a triangle
// and an axis-aligned box centered at c with half-extents h.
func triIntersectsAABB(tri [3][3]float64, c, h [3]float64) bool {
	v0 := scenecore3.Sub3(tri[0], c)
	v1 := scenecore3.Sub3(tri[1], c)
	v2 := scenecore3.Sub3(tri[2], c)

	// 1. Test the 3 AABB face normals (X, Y, Z).
	for a := range 3 {
		lo := min(v0[a], min(v1[a], v2[a]))
		hi := max(v0[a], max(v1[a], v2[a]))
		if lo > h[a] || hi < -h[a] {
			return false
		}
	}

	// 2. Test the triangle plane normal.
	e0 := scenecore3.Sub3(v1, v0)
	e1 := scenecore3.Sub3(v2, v1)
	e2 := scenecore3.Sub3(v0, v2)
	n := scenecore3.Cross3(e0, scenecore3.Sub3(v2, v0))
	r := h[0]*math.Abs(n[0]) + h[1]*math.Abs(n[1]) + h[2]*math.Abs(n[2])
	s := scenecore3.Dot3(n, v0)
	if math.Abs(s) > r {
		return false
	}

	// 3. Test the 9 cross-product axes between triangle edges and box axes.
	edges := [3][3]float64{e0, e1, e2}
	for _, e := range edges {
		// Axis = (1,0,0) x e = (0, -e[2], e[1])
		if !satTestAxis([3]float64{0, -e[2], e[1]}, v0, v1, v2, h) {
			return false
		}
		// Axis = (0,1,0) x e = (e[2], 0, -e[0])
		if !satTestAxis([3]float64{e[2], 0, -e[0]}, v0, v1, v2, h) {
			return false
		}
		// Axis = (0,0,1) x e = (-e[1], e[0], 0)
		if !satTestAxis([3]float64{-e[1], e[0], 0}, v0, v1, v2, h) {
			return false
		}
	}
	return true
}

func satTestAxis(axis, v0, v1, v2, h [3]float64) bool {
	p0 := scenecore3.Dot3(axis, v0)
	p1 := scenecore3.Dot3(axis, v1)
	p2 := scenecore3.Dot3(axis, v2)
	lo := min(p0, min(p1, p2))
	hi := max(p0, max(p1, p2))
	r := h[0]*math.Abs(axis[0]) + h[1]*math.Abs(axis[1]) + h[2]*math.Abs(axis[2])
	return !(lo > r || hi < -r)
}

// BuildOccluderScene wraps the conservative occluder proxy mesh in a Scene ready for GLB export.
func BuildOccluderScene(pg *PortalGraph) (*sceneclothedit1.Scene, error) {
	if pg == nil || pg.Occluder == nil || len(pg.Occluder.Indices) == 0 {
		return nil, errors.New("portal: empty occluder mesh")
	}
	pos := make([]math3d.Vec3, len(pg.Occluder.Positions))
	nrm := make([]math3d.Vec3, len(pg.Occluder.Normals))
	for i, p := range pg.Occluder.Positions {
		pos[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	for i, n := range pg.Occluder.Normals {
		nrm[i] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	}
	indices := append([]uint32(nil), pg.Occluder.Indices...)

	part := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: pos,
			Normals:   nrm,
			Indices:   indices,
		},
		MeshID:     1,
		MaterialID: 1,
		Material: scenemodel.Material{
			Name:      "occluder_proxy",
			BaseColor: math3d.Vec4{X: 0.45, Y: 0.48, Z: 0.55, W: 1},
			Roughness: 0.9,
		},
	}

	root := scene3d.NewNode("main")
	occNode := scene3d.NewNode("occluder_proxy")
	if err := root.AddChild(occNode); err != nil {
		return nil, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"occluder_proxy": occNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   occNode,
			Object: "occluder_proxy",
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          "occluder.glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: "occluder_proxy"},
	}, nil
}

// EncodeOccluderGLB encodes the conservative occluder proxy mesh as a binary .glb.
func EncodeOccluderGLB(pg *PortalGraph) ([]byte, error) {
	sc, err := BuildOccluderScene(pg)
	if err != nil {
		return nil, err
	}
	return sceneexportglb.EncodeGLBFull(sc.Built, nil)
}

var portalRoomPalette = [][3]float64{
	{0.22, 0.72, 0.95}, // cyan
	{0.34, 0.85, 0.48}, // green
	{0.96, 0.68, 0.24}, // amber
	{0.82, 0.42, 0.95}, // violet
	{0.95, 0.42, 0.52}, // coral
	{0.35, 0.86, 0.78}, // teal
}

// BuildPortalDebugScene builds a translucent color-coded visualization Scene containing
// room AABB boxes and glowing emissive portal quads.
func BuildPortalDebugScene(pg *PortalGraph) (*sceneclothedit1.Scene, error) {
	if pg == nil {
		return nil, errors.New("portal: nil portal graph")
	}
	if len(pg.Rooms) == 0 && len(pg.Portals) == 0 {
		return nil, errors.New("portal: no rooms or portals to visualize")
	}

	parts := make([]scenemodel.Part, 0, len(pg.Rooms)+1)
	matNames := make(map[uint32]string, len(pg.Rooms)+1)

	for _, r := range pg.Rooms {
		const inset = 0.02
		lo := [3]float64{r.Bounds.Min[0] + inset, r.Bounds.Min[1] + inset, r.Bounds.Min[2] + inset}
		hi := [3]float64{r.Bounds.Max[0] - inset, r.Bounds.Max[1] - inset, r.Bounds.Max[2] - inset}
		for a := range 3 {
			if hi[a] <= lo[a] {
				lo[a], hi[a] = r.Bounds.Min[a], r.Bounds.Max[a]
			}
		}
		pos, nrm, idx := buildDebugBoxMesh(lo, hi)
		c := portalRoomPalette[r.ID%len(portalRoomPalette)]
		matID := uint32(len(parts) + 1)
		matName := fmt.Sprintf("portal_room_%d", r.ID)
		matNames[matID] = matName
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: pos,
				Normals:   nrm,
				Indices:   idx,
			},
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: matName,
				BaseColor: math3d.Vec4{
					X: float32(scenecore1.SrgbToLinear(c[0])),
					Y: float32(scenecore1.SrgbToLinear(c[1])),
					Z: float32(scenecore1.SrgbToLinear(c[2])),
					W: 0.25,
				},
				Roughness:   0.8,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		})
	}

	if len(pg.Portals) > 0 {
		var pos []math3d.Vec3
		var nrm []math3d.Vec3
		var idx []uint32
		for _, p := range pg.Portals {
			hw := p.Width * 0.5
			hh := p.Height * 0.5
			c0 := [3]float64{
				p.Center[0] - p.Right[0]*hw - p.Up[0]*hh,
				p.Center[1] - p.Right[1]*hw - p.Up[1]*hh,
				p.Center[2] - p.Right[2]*hw - p.Up[2]*hh,
			}
			c1 := [3]float64{
				p.Center[0] + p.Right[0]*hw - p.Up[0]*hh,
				p.Center[1] + p.Right[1]*hw - p.Up[1]*hh,
				p.Center[2] + p.Right[2]*hw - p.Up[2]*hh,
			}
			c2 := [3]float64{
				p.Center[0] + p.Right[0]*hw + p.Up[0]*hh,
				p.Center[1] + p.Right[1]*hw + p.Up[1]*hh,
				p.Center[2] + p.Right[2]*hw + p.Up[2]*hh,
			}
			c3 := [3]float64{
				p.Center[0] - p.Right[0]*hw + p.Up[0]*hh,
				p.Center[1] - p.Right[1]*hw + p.Up[1]*hh,
				p.Center[2] - p.Right[2]*hw + p.Up[2]*hh,
			}
			base := uint32(len(pos))
			nv := math3d.Vec3{X: float32(p.Normal[0]), Y: float32(p.Normal[1]), Z: float32(p.Normal[2])}
			for _, pt := range [4][3]float64{c0, c1, c2, c3} {
				pos = append(pos, math3d.Vec3{X: float32(pt[0]), Y: float32(pt[1]), Z: float32(pt[2])})
				nrm = append(nrm, nv)
			}
			idx = append(idx, base, base+1, base+2, base, base+2, base+3)
		}
		matID := uint32(len(parts) + 1)
		matName := "portal_quads"
		matNames[matID] = matName
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: pos,
				Normals:   nrm,
				Indices:   idx,
			},
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:        matName,
				BaseColor:   math3d.Vec4{X: 0.08, Y: 0.92, Z: 1.0, W: 0.72},
				Emissive:    math3d.Vec3{X: 0.15, Y: 0.95, Z: 1.0},
				Roughness:   0.3,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		})
	}

	root := scene3d.NewNode("main")
	dbgNode := scene3d.NewNode("portals_debug")
	if err := root.AddChild(dbgNode); err != nil {
		return nil, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"portals_debug": dbgNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   dbgNode,
			Object: "portals_debug",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	return &sceneclothedit1.Scene{
		Path:          "portals_debug.glb",
		Built:         built,
		MaterialNames: matNames,
	}, nil
}

// EncodePortalDebugGLB encodes room AABBs and glowing portal quads as a translucent .glb.
func EncodePortalDebugGLB(pg *PortalGraph) ([]byte, error) {
	sc, err := BuildPortalDebugScene(pg)
	if err != nil {
		return nil, err
	}
	return sceneexportglb.EncodeGLBFull(sc.Built, nil)
}

func buildDebugBoxMesh(lo, hi [3]float64) ([]math3d.Vec3, []math3d.Vec3, []uint32) {
	x0, y0, z0 := float32(lo[0]), float32(lo[1]), float32(lo[2])
	x1, y1, z1 := float32(hi[0]), float32(hi[1]), float32(hi[2])

	faces := []struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}{
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}}},
	}

	pos := make([]math3d.Vec3, 0, 24)
	nrm := make([]math3d.Vec3, 0, 24)
	idx := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(pos))
		for _, v := range f.verts {
			pos = append(pos, v)
			nrm = append(nrm, f.n)
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return pos, nrm, idx
}
