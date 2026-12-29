package authormeshchest

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// PhysicsProxyVersion is the schema version of the physics proxy manifest JSON.
	PhysicsProxyVersion = 1

	// DefaultProxyMaxHulls is the default maximum number of compound colliders.
	DefaultProxyMaxHulls = 8
	// MaxProxyHulls is the upper bound for -max-hulls.
	MaxProxyHulls = 64

	// DefaultProxyMaxHullVerts is the default per-hull vertex limit (PhysX/Jolt/Bullet friendly).
	DefaultProxyMaxHullVerts = 64
	// MinProxyHullVerts is the minimum number of vertices for a valid 3D convex hull.
	MinProxyHullVerts = 4
	// MaxProxyHullVerts is the upper bound for -max-hull-verts.
	MaxProxyHullVerts = 256

	// DefaultProxyConcavity is the default concavity ratio threshold below which splitting stops.
	DefaultProxyConcavity = 0.05

	// DefaultProxyResolution is the default voxel grid resolution along the longest bounding axis.
	DefaultProxyResolution = 32
	// MinProxyResolution is the minimum voxel grid resolution.
	MinProxyResolution = 8
	// MaxProxyResolution is the maximum voxel grid resolution.
	MaxProxyResolution = 128

	// DefaultProxyPrefix is the default node naming prefix (Unreal/Godot/Unity convention).
	DefaultProxyPrefix = "UCX"
)

// ProxyMode selects the compound physics collider generation algorithm.
type ProxyMode string

const (
	ProxyModeVHACD    ProxyMode = "vhacd"
	ProxyModeBoxes    ProxyMode = "boxes"
	ProxyModeCapsules ProxyMode = "capsules"
)

// ParseProxyMode validates and normalizes a -mode flag value.
func ParseProxyMode(s string) (ProxyMode, error) {
	switch ProxyMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", ProxyModeVHACD:
		return ProxyModeVHACD, nil
	case ProxyModeBoxes:
		return ProxyModeBoxes, nil
	case ProxyModeCapsules:
		return ProxyModeCapsules, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want vhacd, boxes or capsules)", s)
	}
}

// ProxyOptions configures BakePhysicsProxy and BakePhysicsProxyTriangles.
type ProxyOptions struct {
	Mode         ProxyMode
	MaxHulls     int
	MaxHullVerts int
	Concavity    float64
	Resolution   int
	Prefix       string
	BaseName     string
	// Margin grows each collider outward by this many metres.
	Margin float64
}

// ProxyAABB is a world-space axis-aligned bounding box.
type ProxyAABB struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// ProxyBoxParams describes an oriented bounding box collider.
type ProxyBoxParams struct {
	Center      [3]float64    `json:"center"`
	HalfExtents [3]float64    `json:"halfExtents"`
	Axes        [3][3]float64 `json:"axes"`
	Rotation    [4]float64    `json:"rotation"`
}

// ProxyCapsuleParams describes a capsule collider.
type ProxyCapsuleParams struct {
	Center     [3]float64 `json:"center"`
	Axis       [3]float64 `json:"axis"`
	Radius     float64    `json:"radius"`
	HalfHeight float64    `json:"halfHeight"`
	Rotation   [4]float64 `json:"rotation"`
}

// ProxySphereParams describes a sphere collider.
type ProxySphereParams struct {
	Center [3]float64 `json:"center"`
	Radius float64    `json:"radius"`
}

// ProxyHull describes one baked convex hull or compound primitive collider.
type ProxyHull struct {
	Name          string              `json:"name"`
	Kind          string              `json:"kind"`
	Volume        float64             `json:"volume"`
	VoxelVolume   float64             `json:"voxelVolume"`
	Concavity     float64             `json:"concavity"`
	VertexCount   int                 `json:"vertexCount"`
	TriangleCount int                 `json:"triangleCount"`
	AABB          ProxyAABB           `json:"aabb"`
	OBB           *ProxyBoxParams     `json:"obb,omitempty"`
	Capsule       *ProxyCapsuleParams `json:"capsule,omitempty"`
	Sphere        *ProxySphereParams  `json:"sphere,omitempty"`

	verts []cadcore.Vec3
	tris  [][3]int
}

// PhysicsProxyManifest is the deterministic manifest returned by BakePhysicsProxyTriangles.
type PhysicsProxyManifest struct {
	Version                   int         `json:"version"`
	Mode                      ProxyMode   `json:"mode"`
	Prefix                    string      `json:"prefix"`
	BaseName                  string      `json:"baseName"`
	Resolution                int         `json:"resolution"`
	MaxHulls                  int         `json:"maxHulls"`
	MaxHullVerts              int         `json:"maxHullVerts"`
	ConcavityThreshold        float64     `json:"concavityThreshold"`
	MeshVolume                float64     `json:"meshVolume"`
	SingleHullVolume          float64     `json:"singleHullVolume"`
	TotalColliderVolume       float64     `json:"totalColliderVolume"`
	ConcavityImprovementRatio float64     `json:"concavityImprovementRatio"`
	HullCount                 int         `json:"hullCount"`
	TotalVertices             int         `json:"totalVertices"`
	TotalTriangles            int         `json:"totalTriangles"`
	WorldAABB                 ProxyAABB   `json:"worldAABB"`
	Hulls                     []ProxyHull `json:"hulls"`
}

func normalizeProxyOptions(opts ProxyOptions) (ProxyOptions, error) {
	mode, err := ParseProxyMode(string(opts.Mode))
	if err != nil {
		return ProxyOptions{}, err
	}
	opts.Mode = mode
	if opts.MaxHulls == 0 {
		opts.MaxHulls = DefaultProxyMaxHulls
	}
	if opts.MaxHulls < 1 || opts.MaxHulls > MaxProxyHulls {
		return ProxyOptions{}, fmt.Errorf("max-hulls must be between 1 and %d, got %d", MaxProxyHulls, opts.MaxHulls)
	}
	if opts.MaxHullVerts == 0 {
		opts.MaxHullVerts = DefaultProxyMaxHullVerts
	}
	if opts.MaxHullVerts < MinProxyHullVerts || opts.MaxHullVerts > MaxProxyHullVerts {
		return ProxyOptions{}, fmt.Errorf("max-hull-verts must be between %d and %d, got %d", MinProxyHullVerts, MaxProxyHullVerts, opts.MaxHullVerts)
	}
	if math.IsNaN(opts.Concavity) || math.IsInf(opts.Concavity, 0) || opts.Concavity < 0 || opts.Concavity > 1 {
		return ProxyOptions{}, fmt.Errorf("concavity must be between 0 and 1, got %v", opts.Concavity)
	}
	if opts.Resolution == 0 {
		opts.Resolution = DefaultProxyResolution
	}
	if opts.Resolution < MinProxyResolution || opts.Resolution > MaxProxyResolution {
		return ProxyOptions{}, fmt.Errorf("resolution must be between %d and %d, got %d", MinProxyResolution, MaxProxyResolution, opts.Resolution)
	}
	opts.Prefix = strings.TrimRight(strings.TrimSpace(opts.Prefix), "_")
	if opts.Prefix == "" {
		opts.Prefix = DefaultProxyPrefix
	}
	opts.BaseName = sanitizeProxyBaseName(opts.BaseName)
	return opts, nil
}

func sanitizeProxyBaseName(s string) string {
	var b strings.Builder
	prevUnder := false
	for _, r := range strings.TrimSpace(s) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevUnder = false
		case !prevUnder && b.Len() > 0:
			b.WriteByte('_')
			prevUnder = true
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "mesh"
	}
	return out
}

// BakePhysicsProxy decomposes the visible geometry of sc into compound physics colliders.
func BakePhysicsProxy(sc *sceneclothedit1.Scene, opts ProxyOptions) (*PhysicsProxyManifest, error) {
	if sc == nil || sc.Built == nil {
		return nil, errors.New("physics proxy: scene has no built geometry")
	}
	tris := VisualTriangles(sc)
	return BakePhysicsProxyTriangles(tris, opts)
}

// BakePhysicsProxyTriangles decomposes raw world-space triangles into compound physics colliders.
func BakePhysicsProxyTriangles(tris [][3]cadcore.Vec3, opts ProxyOptions) (*PhysicsProxyManifest, error) {
	opts, err := normalizeProxyOptions(opts)
	if err != nil {
		return nil, err
	}
	if len(tris) == 0 {
		return nil, errors.New("physics proxy: mesh has no triangles")
	}

	bb := cadcore.EmptyBBox()
	allPts := make([]cadcore.Vec3, 0, len(tris)*3)
	for _, t := range tris {
		for _, v := range t {
			bb.Expand(v)
			allPts = append(allPts, v)
		}
	}
	singleVerts, singleTris, singleVol, err := buildConvexHull(allPts)
	if err != nil || !(singleVol > 0) {
		return nil, errors.New("physics proxy: mesh encloses no volume")
	}
	_ = singleVerts
	_ = singleTris

	grid := voxelizeProxyMesh(tris, bb, opts.Resolution)
	if len(grid.voxels) == 0 {
		return nil, errors.New("physics proxy: voxelization produced no occupied voxels")
	}
	meshVoxelVol := float64(len(grid.voxels)) * grid.voxelVolume()

	// Seed initial clusters from 26-connected voxel components so disconnected parts separate immediately.
	clusters := buildInitialProxyClusters(grid, tris, opts.Mode, opts.MaxHulls)
	if len(clusters) == 0 {
		return nil, errors.New("physics proxy: could not construct initial collider cluster")
	}

	// Greedily split the cluster with the largest wasted volume while concavity exceeds threshold.
	for len(clusters) < opts.MaxHulls {
		worst := -1
		for i, c := range clusters {
			if c.done || c.concavity < opts.Concavity {
				continue
			}
			if worst < 0 || c.waste > clusters[worst].waste*(1+1e-9) {
				worst = i
			}
		}
		if worst < 0 {
			break
		}
		left, right, ok := splitProxyCluster(clusters[worst], grid, opts.Mode)
		if !ok {
			clusters[worst].done = true
			continue
		}
		clusters = slices.Insert(slices.Delete(clusters, worst, worst+1), worst, left, right)
	}

	// Sort clusters deterministically: largest volume first, then AABB min X, Y, Z.
	slices.SortFunc(clusters, func(a, b *proxyCluster) int {
		if math.Abs(a.primVol-b.primVol) > 1e-9 {
			if a.primVol > b.primVol {
				return -1
			}
			return 1
		}
		for axis := range 3 {
			da, db := a.aabb.Min.Axis(axis), b.aabb.Min.Axis(axis)
			if math.Abs(da-db) > 1e-9 {
				if da < db {
					return -1
				}
				return 1
			}
		}
		return 0
	})

	hulls := make([]ProxyHull, 0, len(clusters))
	totalColliderVol := 0.0
	totalVerts := 0
	totalTris := 0
	worldBB := cadcore.EmptyBBox()

	for i, c := range clusters {
		name := fmt.Sprintf("%s_%s_%02d", opts.Prefix, opts.BaseName, i)
		if opts.Margin > 0 {
			if err := growProxyCluster(c, opts.Margin); err != nil {
				return nil, err
			}
		}
		ph, err := finalizeProxyCluster(c, name, opts)
		if err != nil {
			return nil, err
		}
		for _, v := range ph.verts {
			worldBB.Expand(v)
		}
		totalColliderVol += ph.Volume
		totalVerts += ph.VertexCount
		totalTris += ph.TriangleCount
		hulls = append(hulls, ph)
	}

	improvement := 0.0
	if singleVol > 0 {
		improvement = (singleVol - totalColliderVol) / singleVol
	}

	return &PhysicsProxyManifest{
		Version:                   PhysicsProxyVersion,
		Mode:                      opts.Mode,
		Prefix:                    opts.Prefix,
		BaseName:                  opts.BaseName,
		Resolution:                opts.Resolution,
		MaxHulls:                  opts.MaxHulls,
		MaxHullVerts:              opts.MaxHullVerts,
		ConcavityThreshold:        R6(opts.Concavity),
		MeshVolume:                Sig6(meshVoxelVol),
		SingleHullVolume:          Sig6(singleVol),
		TotalColliderVolume:       Sig6(totalColliderVol),
		ConcavityImprovementRatio: R6(improvement),
		HullCount:                 len(hulls),
		TotalVertices:             totalVerts,
		TotalTriangles:            totalTris,
		WorldAABB:                 bboxToProxyAABB(worldBB),
		Hulls:                     hulls,
	}, nil
}

// EncodePhysicsProxyGLB encodes all colliders in manifest as named mesh nodes in a multi-node GLB with clean outward normals.
func EncodePhysicsProxyGLB(manifest *PhysicsProxyManifest) ([]byte, error) {
	if manifest == nil || len(manifest.Hulls) == 0 {
		return nil, errors.New("physics proxy glb: manifest has no hulls")
	}

	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(manifest.Hulls))
	drawables := make([]*scenemodel.Drawable, 0, len(manifest.Hulls))

	for i, h := range manifest.Hulls {
		if len(h.verts) == 0 || len(h.tris) == 0 {
			continue
		}
		positions, normals, indices := buildOutwardProxyMesh(h.verts, h.tris)
		node := scene3d.NewNode(h.Name)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		objects[h.Name] = node

		matID := uint32(i + 1)
		col := proxyHullColor(i)
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: h.Name,
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					Indices:   indices,
				},
				MeshID:     matID,
				MaterialID: matID,
				Material: scenemodel.Material{
					Name:      "mat_" + h.Name,
					BaseColor: col,
					Roughness: 0.55,
					AlphaMode: render3d.AlphaBlend,
				},
			}},
		})
	}
	if len(drawables) == 0 {
		return nil, errors.New("physics proxy glb: no collider geometry generated")
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    len(drawables),
		Materials: len(drawables),
	}
	return sceneexportglb.EncodeGLBFull(built, nil)
}

func proxyHullColor(index int) math3d.Vec4 {
	palette := [][3]float32{
		{0.18, 0.78, 0.42},
		{0.20, 0.62, 0.90},
		{0.92, 0.64, 0.16},
		{0.78, 0.36, 0.86},
		{0.22, 0.82, 0.80},
		{0.90, 0.34, 0.38},
	}
	c := palette[index%len(palette)]
	return math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: 0.45}
}

// buildOutwardProxyMesh verifies outward CCW triangle winding and computes unit outward vertex normals
// while preserving the exact vertex count (<= max-hull-verts).
func buildOutwardProxyMesh(verts []cadcore.Vec3, tris [][3]int) ([]math3d.Vec3, []math3d.Vec3, []uint32) {
	var centroid cadcore.Vec3
	for _, v := range verts {
		centroid = centroid.Add(v)
	}
	centroid = centroid.Scale(1 / float64(len(verts)))

	positions := make([]math3d.Vec3, len(verts))
	for i, v := range verts {
		positions[i] = math3d.Vec3{X: float32(v.X), Y: float32(v.Y), Z: float32(v.Z)}
	}
	accum := make([]cadcore.Vec3, len(verts))
	indices := make([]uint32, 0, len(tris)*3)

	for _, t := range tris {
		i0, i1, i2 := t[0], t[1], t[2]
		a, b, c := verts[i0], verts[i1], verts[i2]
		n := b.Sub(a).Cross(c.Sub(a))
		fc := a.Add(b).Add(c).Scale(1.0 / 3.0)
		if n.Dot(fc.Sub(centroid)) < 0 {
			i1, i2 = i2, i1
			n = n.Neg()
		}
		accum[i0] = accum[i0].Add(n)
		accum[i1] = accum[i1].Add(n)
		accum[i2] = accum[i2].Add(n)
		indices = append(indices, uint32(i0), uint32(i1), uint32(i2))
	}

	normals := make([]math3d.Vec3, len(verts))
	for i, n := range accum {
		if n.LenSq() == 0 {
			n = verts[i].Sub(centroid)
		}
		n = n.Norm()
		if n.LenSq() == 0 {
			n = cadcore.Vec3{Y: 1}
		}
		normals[i] = math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)}
	}
	return positions, normals, indices
}

// --- Voxelization ---

const (
	proxyJitterY = 1.2345678e-4
	proxyJitterZ = 2.3456789e-4
)

type proxyVoxel struct {
	pos cadcore.Vec3
	ijk [3]int
}

type proxyVoxelGrid struct {
	min    cadcore.Vec3
	cell   float64
	n      [3]int
	occ    []bool
	voxels []proxyVoxel
}

func (g *proxyVoxelGrid) Idx(i, j, k int) int {
	return i + g.n[0]*(j+g.n[1]*k)
}

func (g *proxyVoxelGrid) voxelVolume() float64 {
	return g.cell * g.cell * g.cell
}

func (g *proxyVoxelGrid) plane(axis, k int) float64 {
	return g.min.Axis(axis) + float64(k)*g.cell
}

func voxelizeProxyMesh(tris [][3]cadcore.Vec3, bb cadcore.BBox, res int) *proxyVoxelGrid {
	ext := bb.Max.Sub(bb.Min)
	longest := max(ext.X, ext.Y, ext.Z)
	g := &proxyVoxelGrid{cell: longest / float64(res)}
	if !(g.cell > 0) {
		g.cell = 1
	}
	centre := bb.Min.Add(bb.Max).Scale(0.5)
	for a := range 3 {
		g.n[a] = max(1, int(math.Ceil(ext.Axis(a)/g.cell-1e-9)))
		g.min.SetAxis(a, centre.Axis(a)-float64(g.n[a])*g.cell/2)
	}
	nx, ny, nz := g.n[0], g.n[1], g.n[2]
	g.occ = make([]bool, nx*ny*nz)

	type crossing struct {
		x    float64
		sign int
	}
	cols := make([][]crossing, ny*nz)
	for _, t := range tris {
		a, b, c := t[0], t[1], t[2]
		d := (b.Y-a.Y)*(c.Z-a.Z) - (b.Z-a.Z)*(c.Y-a.Y)
		if d == 0 {
			continue
		}
		sign := 1
		if d < 0 {
			sign = -1
		}
		lo := func(v, axisMin, jit float64) int {
			return max(0, int(math.Ceil((v-axisMin)/g.cell-0.5-jit)))
		}
		hi := func(v, axisMin, jit float64, n int) int {
			return min(n-1, int(math.Floor((v-axisMin)/g.cell-0.5-jit)))
		}
		j0, j1 := lo(min(a.Y, b.Y, c.Y), g.min.Y, proxyJitterY), hi(max(a.Y, b.Y, c.Y), g.min.Y, proxyJitterY, ny)
		k0, k1 := lo(min(a.Z, b.Z, c.Z), g.min.Z, proxyJitterZ), hi(max(a.Z, b.Z, c.Z), g.min.Z, proxyJitterZ, nz)
		for k := k0; k <= k1; k++ {
			z := g.min.Z + (float64(k)+0.5+proxyJitterZ)*g.cell
			for j := j0; j <= j1; j++ {
				y := g.min.Y + (float64(j)+0.5+proxyJitterY)*g.cell
				w0 := ((b.Y-y)*(c.Z-z) - (b.Z-z)*(c.Y-y)) / d
				w1 := ((c.Y-y)*(a.Z-z) - (c.Z-z)*(a.Y-y)) / d
				w2 := 1 - w0 - w1
				if w0 < 0 || w1 < 0 || w2 < 0 {
					continue
				}
				x := w0*a.X + w1*b.X + w2*c.X
				cols[j+ny*k] = append(cols[j+ny*k], crossing{x: x, sign: sign})
			}
		}
	}

	filled := 0
	for ci, cs := range cols {
		if len(cs) == 0 {
			continue
		}
		slices.SortFunc(cs, func(p, q crossing) int {
			if p.x != q.x {
				if p.x < q.x {
					return -1
				}
				return 1
			}
			return p.sign - q.sign
		})
		total := 0
		for _, c := range cs {
			total += c.sign
		}
		j, k := ci%ny, ci/ny
		left, ci2 := 0, 0
		for i := range nx {
			x := g.min.X + (float64(i)+0.5)*g.cell
			for ci2 < len(cs) && cs[ci2].x < x {
				left += cs[ci2].sign
				ci2++
			}
			if left != 0 && total-left != 0 {
				g.occ[g.Idx(i, j, k)] = true
				filled++
			}
		}
	}

	// Fallback for thin/open shells where scanline interior count is zero: mark voxels containing triangle vertices/centroids.
	if filled == 0 {
		mark := func(p cadcore.Vec3) {
			i := ClampInt(int(math.Floor((p.X-g.min.X)/g.cell)), 0, nx-1)
			j := ClampInt(int(math.Floor((p.Y-g.min.Y)/g.cell)), 0, ny-1)
			k := ClampInt(int(math.Floor((p.Z-g.min.Z)/g.cell)), 0, nz-1)
			id := g.Idx(i, j, k)
			if !g.occ[id] {
				g.occ[id] = true
				filled++
			}
		}
		for _, t := range tris {
			mark(t[0])
			mark(t[1])
			mark(t[2])
			mark(t[0].Add(t[1]).Add(t[2]).Scale(1.0 / 3.0))
		}
	}

	g.voxels = make([]proxyVoxel, 0, filled)
	for k := range nz {
		for j := range ny {
			for i := range nx {
				if !g.occ[g.Idx(i, j, k)] {
					continue
				}
				g.voxels = append(g.voxels, proxyVoxel{
					pos: cadcore.Vec3{
						X: g.min.X + (float64(i)+0.5)*g.cell,
						Y: g.min.Y + (float64(j)+0.5)*g.cell,
						Z: g.min.Z + (float64(k)+0.5)*g.cell,
					},
					ijk: [3]int{i, j, k},
				})
			}
		}
	}
	return g
}

func ClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// --- Clusters & Decomposition ---

type proxyCluster struct {
	voxels    []proxyVoxel
	polys     [][]cadcore.Vec3
	voxelVol  float64
	primVol   float64
	waste     float64
	concavity float64
	aabb      cadcore.BBox
	hullVerts []cadcore.Vec3
	hullTris  [][3]int
	shape     collision.Shape
	done      bool
}

func buildInitialProxyClusters(g *proxyVoxelGrid, tris [][3]cadcore.Vec3, mode ProxyMode, maxHulls int) []*proxyCluster {
	nx, ny, nz := g.n[0], g.n[1], g.n[2]
	comp := make([]int, nx*ny*nz)
	for i := range comp {
		comp[i] = -1
	}

	var compVoxels [][]proxyVoxel
	queue := make([]int, 0, 256)
	for k := range nz {
		for j := range ny {
			for i := range nx {
				start := g.Idx(i, j, k)
				if !g.occ[start] || comp[start] >= 0 {
					continue
				}
				cid := len(compVoxels)
				comp[start] = cid
				queue = append(queue[:0], start)
				var vs []proxyVoxel
				for head := 0; head < len(queue); head++ {
					cur := queue[head]
					ci := cur % nx
					cj := (cur / nx) % ny
					ck := cur / (nx * ny)
					vs = append(vs, proxyVoxel{
						pos: cadcore.Vec3{
							X: g.min.X + (float64(ci)+0.5)*g.cell,
							Y: g.min.Y + (float64(cj)+0.5)*g.cell,
							Z: g.min.Z + (float64(ck)+0.5)*g.cell,
						},
						ijk: [3]int{ci, cj, ck},
					})
					for dk := -1; dk <= 1; dk++ {
						nk := ck + dk
						if nk < 0 || nk >= nz {
							continue
						}
						for dj := -1; dj <= 1; dj++ {
							nj := cj + dj
							if nj < 0 || nj >= ny {
								continue
							}
							for di := -1; di <= 1; di++ {
								if di == 0 && dj == 0 && dk == 0 {
									continue
								}
								ni := ci + di
								if ni < 0 || ni >= nx {
									continue
								}
								nid := g.Idx(ni, nj, nk)
								if g.occ[nid] && comp[nid] < 0 {
									comp[nid] = cid
									queue = append(queue, nid)
								}
							}
						}
					}
				}
				compVoxels = append(compVoxels, vs)
			}
		}
	}

	// If there is only 1 component or more components than maxHulls, merge excess smallest components into nearest.
	if len(compVoxels) <= 1 {
		polys := make([][]cadcore.Vec3, len(tris))
		for i, t := range tris {
			polys[i] = []cadcore.Vec3{t[0], t[1], t[2]}
		}
		c, ok := evalProxyCluster(g.voxels, polys, g.cell, mode)
		if !ok {
			return nil
		}
		return []*proxyCluster{c}
	}

	// Assign each triangle to the component containing its centroid (or nearest component centroid).
	compPolys := make([][][]cadcore.Vec3, len(compVoxels))
	compCenters := make([]cadcore.Vec3, len(compVoxels))
	for cid, vs := range compVoxels {
		var c cadcore.Vec3
		for _, v := range vs {
			c = c.Add(v.pos)
		}
		compCenters[cid] = c.Scale(1 / float64(len(vs)))
	}
	for _, t := range tris {
		cent := t[0].Add(t[1]).Add(t[2]).Scale(1.0 / 3.0)
		i := ClampInt(int(math.Floor((cent.X-g.min.X)/g.cell)), 0, nx-1)
		j := ClampInt(int(math.Floor((cent.Y-g.min.Y)/g.cell)), 0, ny-1)
		k := ClampInt(int(math.Floor((cent.Z-g.min.Z)/g.cell)), 0, nz-1)
		cid := comp[g.Idx(i, j, k)]
		if cid < 0 {
			bestD := math.Inf(1)
			for k2, cc := range compCenters {
				if d := cent.Sub(cc).LenSq(); d < bestD {
					bestD, cid = d, k2
				}
			}
		}
		compPolys[cid] = append(compPolys[cid], []cadcore.Vec3{t[0], t[1], t[2]})
	}

	// Merge excess components into their closest neighbor if there are more components than maxHulls.
	for len(compVoxels) > maxHulls {
		// Find smallest component.
		small := 0
		for i := 1; i < len(compVoxels); i++ {
			if len(compVoxels[i]) < len(compVoxels[small]) {
				small = i
			}
		}
		target := -1
		bestD := math.Inf(1)
		for i := range compVoxels {
			if i == small {
				continue
			}
			if d := compCenters[i].Sub(compCenters[small]).LenSq(); d < bestD {
				bestD, target = d, i
			}
		}
		compVoxels[target] = append(compVoxels[target], compVoxels[small]...)
		compPolys[target] = append(compPolys[target], compPolys[small]...)
		var c cadcore.Vec3
		for _, v := range compVoxels[target] {
			c = c.Add(v.pos)
		}
		compCenters[target] = c.Scale(1 / float64(len(compVoxels[target])))
		compVoxels = slices.Delete(compVoxels, small, small+1)
		compPolys = slices.Delete(compPolys, small, small+1)
		compCenters = slices.Delete(compCenters, small, small+1)
	}

	clusters := make([]*proxyCluster, 0, len(compVoxels))
	for i := range compVoxels {
		if c, ok := evalProxyCluster(compVoxels[i], compPolys[i], g.cell, mode); ok {
			clusters = append(clusters, c)
		}
	}
	return clusters
}

func clusterPoints(polys [][]cadcore.Vec3, voxels []proxyVoxel, cell float64) []cadcore.Vec3 {
	pts := make([]cadcore.Vec3, 0, len(polys)*3)
	for _, p := range polys {
		pts = append(pts, p...)
	}
	if len(pts) >= 4 {
		return pts
	}
	return voxelCornerPoints(voxels, cell)
}

func voxelCornerPoints(voxels []proxyVoxel, cell float64) []cadcore.Vec3 {
	h := cell * 0.5
	pts := make([]cadcore.Vec3, 0, len(voxels)*8)
	for _, v := range voxels {
		for m := range 8 {
			dx, dy, dz := -h, -h, -h
			if m&1 != 0 {
				dx = h
			}
			if m&2 != 0 {
				dy = h
			}
			if m&4 != 0 {
				dz = h
			}
			pts = append(pts, cadcore.Vec3{X: v.pos.X + dx, Y: v.pos.Y + dy, Z: v.pos.Z + dz})
		}
	}
	return pts
}

func evalProxyCluster(voxels []proxyVoxel, polys [][]cadcore.Vec3, cell float64, mode ProxyMode) (*proxyCluster, bool) {
	if len(voxels) == 0 {
		return nil, false
	}
	c := &proxyCluster{
		voxels:   voxels,
		polys:    polys,
		voxelVol: float64(len(voxels)) * cell * cell * cell,
	}
	if !c.fit(clusterPoints(polys, voxels, cell), mode) && !c.fit(voxelCornerPoints(voxels, cell), mode) {
		return nil, false
	}
	return c, true
}

// fit wraps mode's collider around pts and measures what it wastes; it reports false when pts span no volume.
func (c *proxyCluster) fit(pts []cadcore.Vec3, mode ProxyMode) bool {
	switch mode {
	case ProxyModeVHACD:
		verts, tris, vol, err := buildConvexHull(pts)
		if err != nil || !(vol > 0) {
			return false
		}
		c.hullVerts = verts
		c.hullTris = tris
		c.primVol = vol
		c.aabb = pointsBBox(verts)

	case ProxyModeBoxes, ProxyModeCapsules:
		var shape collision.Shape
		var err error
		if mode == ProxyModeBoxes {
			shape, err = collision.FitPoints(pts, collision.Box)
		} else {
			shape, err = fitCapsuleOrSphere(pts)
		}
		if err != nil || !(shape.Volume() > 0) {
			return false
		}
		c.shape = shape
		c.primVol = shape.Volume()
		c.aabb = shape.Bounds()
	}

	c.waste = max(0, c.primVol-c.voxelVol)
	if c.primVol > 0 {
		c.concavity = max(0, min(1, (c.primVol-c.voxelVol)/c.primVol))
	}
	return true
}

func fitCapsuleOrSphere(pts []cadcore.Vec3) (collision.Shape, error) {
	shapes, err := collision.FitPointsEach(pts, collision.Capsule, collision.Sphere)
	if err != nil {
		return collision.Shape{}, err
	}
	capShape, sphShape := shapes[0], shapes[1]
	// Prefer a sphere when the fitted capsule is nearly spherical or sphere has tighter volume.
	if capShape.HalfHeight <= 0.1*capShape.Radius || sphShape.Volume() <= capShape.Volume()*(1+1e-6) {
		return sphShape, nil
	}
	return capShape, nil
}

// splitProxyCluster searches axis-aligned and voxel-PCA split planes for the cut that minimizes total wasted volume.
func splitProxyCluster(p *proxyCluster, g *proxyVoxelGrid, mode ProxyMode) (*proxyCluster, *proxyCluster, bool) {
	if len(p.voxels) < 2 {
		return nil, nil, false
	}

	type splitAxis struct {
		normal      cadcore.Vec3
		axisAligned int // 0, 1, 2 for X/Y/Z; -1 for oblique PCA
	}

	axes := []splitAxis{
		{normal: cadcore.Vec3{X: 1}, axisAligned: 0},
		{normal: cadcore.Vec3{Y: 1}, axisAligned: 1},
		{normal: cadcore.Vec3{Z: 1}, axisAligned: 2},
	}
	for _, pa := range voxelPrincipalAxes(p.voxels) {
		dup := false
		for _, ex := range axes {
			if math.Abs(pa.Dot(ex.normal)) > 0.995 {
				dup = true
				break
			}
		}
		if !dup {
			axes = append(axes, splitAxis{normal: pa, axisAligned: -1})
		}
	}

	type splitCandidate struct {
		cost    float64
		span    float64
		aligned bool
		axisIdx int
		offset  float64
	}

	const coarseSamples = 8
	bestFound := false
	var best splitCandidate
	weigh := p.cutWeigher(g, mode)

	consider := func(cand splitCandidate) {
		if !bestFound {
			best, bestFound = cand, true
			return
		}
		// Prefer strictly lower waste; on near-ties (within 2% of parent waste), prefer cutting across the longest span, then axis-aligned.
		tie := 0.02 * p.waste
		if cand.cost < best.cost-tie {
			best = cand
			return
		}
		if math.Abs(cand.cost-best.cost) <= tie {
			if cand.span > best.span*(1+1e-6) {
				best = cand
				return
			}
			if math.Abs(cand.span-best.span) <= 1e-6*max(1, best.span) {
				if cand.aligned && !best.aligned {
					best = cand
					return
				}
				if cand.aligned == best.aligned && cand.cost < best.cost {
					best = cand
				}
			}
		}
	}

	// tryPlanes weighs the cuts at ds, increasing, along one axis.
	tryPlanes := func(sa splitAxis, axisIdx int, ds []float64, span float64) {
		for i, cost := range weigh(sa.normal, ds) {
			if !math.IsInf(cost, 1) {
				consider(splitCandidate{cost: cost, span: span, aligned: sa.axisAligned >= 0, axisIdx: axisIdx, offset: ds[i]})
			}
		}
	}

	for ai, sa := range axes {
		if sa.axisAligned >= 0 {
			a := sa.axisAligned
			loIdx, hiIdx := p.voxels[0].ijk[a], p.voxels[0].ijk[a]
			for _, v := range p.voxels[1:] {
				loIdx = min(loIdx, v.ijk[a])
				hiIdx = max(hiIdx, v.ijk[a])
			}
			if hiIdx <= loIdx {
				continue
			}
			span := float64(hiIdx-loIdx+1) * g.cell
			stride := max(1, (hiIdx-loIdx+1)/coarseSamples)
			var ds []float64
			for k := loIdx + stride; k <= hiIdx; k += stride {
				ds = append(ds, g.plane(a, k))
			}
			tryPlanes(sa, ai, ds, span)
		} else {
			tMin, tMax := math.Inf(1), math.Inf(-1)
			for _, v := range p.voxels {
				t := v.pos.Dot(sa.normal)
				tMin = min(tMin, t)
				tMax = max(tMax, t)
			}
			span := tMax - tMin
			if span <= g.cell*0.5 {
				continue
			}
			var ds []float64
			for s := 1; s < coarseSamples; s++ {
				ds = append(ds, tMin+span*float64(s)/float64(coarseSamples))
			}
			tryPlanes(sa, ai, ds, span)
		}
	}

	if !bestFound {
		return nil, nil, false
	}

	// Refine locally around the best split plane on its winning axis.
	winAxis := axes[best.axisIdx]
	if winAxis.axisAligned >= 0 {
		a := winAxis.axisAligned
		loIdx, hiIdx := p.voxels[0].ijk[a], p.voxels[0].ijk[a]
		for _, v := range p.voxels[1:] {
			loIdx = min(loIdx, v.ijk[a])
			hiIdx = max(hiIdx, v.ijk[a])
		}
		stride := max(1, (hiIdx-loIdx+1)/coarseSamples)
		if stride > 1 {
			bestK := int(math.Round((best.offset - g.min.Axis(a)) / g.cell))
			var ds []float64
			for k := max(loIdx+1, bestK-stride+1); k <= min(hiIdx, bestK+stride-1); k++ {
				if k == bestK {
					continue
				}
				ds = append(ds, g.plane(a, k))
			}
			tryPlanes(winAxis, best.axisIdx, ds, best.span)
		}
	} else {
		step := best.span / float64(coarseSamples)
		// Each step starts from the best plane so far, so they are weighed one after another.
		for _, f := range []float64{-0.5, -0.25, 0.25, 0.5} {
			tryPlanes(winAxis, best.axisIdx, []float64{best.offset + f*step}, best.span)
		}
	}

	// Require the split to meaningfully reduce wasted volume.
	left, right, ok := p.cut(axes[best.axisIdx].normal, best.offset, g.cell, mode)
	if !ok || left.waste+right.waste >= p.waste*(1-1e-4) {
		return nil, nil, false
	}
	return left, right, true
}

// cut splits p at the plane normal·x = d and wraps mode's collider around both sides; it reports false when a side holds no voxel or spans no volume.
func (p *proxyCluster) cut(normal cadcore.Vec3, d, cell float64, mode ProxyMode) (*proxyCluster, *proxyCluster, bool) {
	leftV, rightV := partitionVoxels(p.voxels, normal, d)
	if len(leftV) == 0 || len(rightV) == 0 {
		return nil, nil, false
	}
	leftP, rightP := clipPolysByPlane(p.polys, normal, d, 1e-9*cell)
	var sides [2]*proxyCluster
	collision.Parallel(2, func(i int) {
		if i == 0 {
			sides[i], _ = evalProxyCluster(leftV, leftP, cell, mode)
		} else {
			sides[i], _ = evalProxyCluster(rightV, rightP, cell, mode)
		}
	})
	return sides[0], sides[1], sides[0] != nil && sides[1] != nil
}

// cutWeigher returns a function that gives the volume the two sides of p would waste at each plane normal·x = ds[i], ds increasing, or +Inf where p cannot be cut. The colliders of a dense piece's sides are fitted to the few outermost points a Cutter finds for all planes at once, so they cost the same however many triangles the piece has.
func (p *proxyCluster) cutWeigher(g *proxyVoxelGrid, mode ProxyMode) func(normal cadcore.Vec3, ds []float64) []float64 {
	corners := 0
	for _, poly := range p.polys {
		corners += len(poly)
	}
	var cutter *collision.Cutter
	if corners >= collision.CutterMinCorners {
		cutter = collision.NewCutter(p.polys)
	}
	return func(normal cadcore.Vec3, ds []float64) []float64 {
		var sides []collision.CutSides
		if cutter != nil {
			sides = cutter.Cut(normal, ds, 1e-9*g.cell)
		}
		costs := make([]float64, len(ds))
		collision.Parallel(len(ds), func(i int) {
			if cutter != nil {
				below := 0
				for _, v := range p.voxels {
					if v.pos.Dot(normal) < ds[i] {
						below++
					}
				}
				if below == 0 || below == len(p.voxels) {
					costs[i] = math.Inf(1)
					return
				}
				l := &proxyCluster{voxelVol: float64(below) * g.voxelVolume()}
				r := &proxyCluster{voxelVol: float64(len(p.voxels)-below) * g.voxelVolume()}
				if l.fit(sides[i].Below, mode) && r.fit(sides[i].Above, mode) {
					costs[i] = l.waste + r.waste
					return
				}
			}
			costs[i] = math.Inf(1)
			if l, r, ok := p.cut(normal, ds[i], g.cell, mode); ok {
				costs[i] = l.waste + r.waste
			}
		})
		return costs
	}
}

func partitionVoxels(voxels []proxyVoxel, normal cadcore.Vec3, d float64) ([]proxyVoxel, []proxyVoxel) {
	left := make([]proxyVoxel, 0, len(voxels)/2)
	right := make([]proxyVoxel, 0, len(voxels)/2)
	for _, v := range voxels {
		if v.pos.Dot(normal) < d {
			left = append(left, v)
		} else {
			right = append(right, v)
		}
	}
	return left, right
}

func clipPolysByPlane(polys [][]cadcore.Vec3, normal cadcore.Vec3, d, eps float64) ([][]cadcore.Vec3, [][]cadcore.Vec3) {
	var left, right [][]cadcore.Vec3
	for _, poly := range polys {
		if polyInPlane(poly, normal, d, eps) {
			if polyNewellNormal(poly).Dot(normal) > 0 {
				left = append(left, poly)
			} else {
				right = append(right, poly)
			}
			continue
		}
		if lp := clipPolyGeneral(poly, normal, d, true); lp != nil {
			left = append(left, lp)
		}
		if rp := clipPolyGeneral(poly, normal, d, false); rp != nil {
			right = append(right, rp)
		}
	}
	return left, right
}

func polyInPlane(poly []cadcore.Vec3, normal cadcore.Vec3, d, eps float64) bool {
	for _, p := range poly {
		if math.Abs(p.Dot(normal)-d) > eps {
			return false
		}
	}
	return true
}

func polyNewellNormal(poly []cadcore.Vec3) cadcore.Vec3 {
	var n cadcore.Vec3
	for i, c := range poly {
		nx := poly[(i+1)%len(poly)]
		n.X += (c.Y - nx.Y) * (c.Z + nx.Z)
		n.Y += (c.Z - nx.Z) * (c.X + nx.X)
		n.Z += (c.X - nx.X) * (c.Y + nx.Y)
	}
	return n
}

func clipPolyGeneral(poly []cadcore.Vec3, normal cadcore.Vec3, d float64, below bool) []cadcore.Vec3 {
	side := func(p cadcore.Vec3) float64 {
		if below {
			return d - p.Dot(normal)
		}
		return p.Dot(normal) - d
	}
	var out []cadcore.Vec3
	for i, cur := range poly {
		prev := poly[(i+len(poly)-1)%len(poly)]
		sc, sp := side(cur), side(prev)
		if (sc > 0 && sp < 0) || (sc < 0 && sp > 0) {
			t := sp / (sp - sc)
			out = append(out, prev.Lerp(cur, t))
		}
		if sc >= 0 {
			out = append(out, cur)
		}
	}
	if len(out) < 3 {
		return nil
	}
	return out
}

// voxelPrincipalAxes computes the 3 principal axes of a voxel cluster via symmetric Jacobi eigen-decomposition.
func voxelPrincipalAxes(voxels []proxyVoxel) [3]cadcore.Vec3 {
	if len(voxels) < 3 {
		return identityAxes()
	}
	var mean cadcore.Vec3
	for _, v := range voxels {
		mean = mean.Add(v.pos)
	}
	mean = mean.Scale(1 / float64(len(voxels)))

	var m [3][3]float64
	for _, v := range voxels {
		d := v.pos.Sub(mean)
		m[0][0] += d.X * d.X
		m[0][1] += d.X * d.Y
		m[0][2] += d.X * d.Z
		m[1][1] += d.Y * d.Y
		m[1][2] += d.Y * d.Z
		m[2][2] += d.Z * d.Z
	}
	m[1][0], m[2][0], m[2][1] = m[0][1], m[0][2], m[1][2]

	vecs := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for range 32 {
		off := m[0][1]*m[0][1] + m[0][2]*m[0][2] + m[1][2]*m[1][2]
		if off < 1e-30*(m[0][0]*m[0][0]+m[1][1]*m[1][1]+m[2][2]*m[2][2]+1e-300) {
			break
		}
		for _, pq := range [3][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := pq[0], pq[1]
			if m[p][q] == 0 {
				continue
			}
			theta := (m[q][q] - m[p][p]) / (2 * m[p][q])
			t := 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
			if theta < 0 {
				t = -t
			}
			c := 1 / math.Sqrt(t*t+1)
			s := t * c
			for k := range 3 {
				mkp, mkq := m[k][p], m[k][q]
				m[k][p], m[k][q] = c*mkp-s*mkq, s*mkp+c*mkq
			}
			for k := range 3 {
				mpk, mqk := m[p][k], m[q][k]
				m[p][k], m[q][k] = c*mpk-s*mqk, s*mpk+c*mqk
			}
			for k := range 3 {
				vkp, vkq := vecs[k][p], vecs[k][q]
				vecs[k][p], vecs[k][q] = c*vkp-s*vkq, s*vkp+c*vkq
			}
		}
	}

	// Sort axes by descending eigenvalue for deterministic ordering.
	order := [3]int{0, 1, 2}
	for i := range 2 {
		for j := i + 1; j < 3; j++ {
			if m[order[j]][order[j]] > m[order[i]][order[i]] {
				order[i], order[j] = order[j], order[i]
			}
		}
	}
	var out [3]cadcore.Vec3
	for i, idx := range order {
		v := cadcore.Vec3{X: vecs[0][idx], Y: vecs[1][idx], Z: vecs[2][idx]}.Norm()
		if v.LenSq() == 0 {
			return identityAxes()
		}
		// Canonicalize sign so eigenvector direction is deterministic.
		if v.X < -1e-9 || (math.Abs(v.X) <= 1e-9 && (v.Y < -1e-9 || (math.Abs(v.Y) <= 1e-9 && v.Z < 0))) {
			v = v.Neg()
		}
		out[i] = v
	}
	if out[0].Cross(out[1]).Dot(out[2]) < 0 {
		out[2] = out[2].Neg()
	}
	return out
}

// --- Convex Hull Construction & Decimation ---

func buildConvexHull(pts []cadcore.Vec3) ([]cadcore.Vec3, [][3]int, float64, error) {
	tris, err := cadcore.ConvexHullTriangles(pts)
	if err != nil {
		return nil, nil, 0, err
	}
	remap := make(map[int]int)
	var verts []cadcore.Vec3
	outTris := make([][3]int, 0, len(tris))
	for _, t := range tris {
		var nt [3]int
		for e, i := range t {
			id, ok := remap[i]
			if !ok {
				id = len(verts)
				remap[i] = id
				verts = append(verts, pts[i])
			}
			nt[e] = id
		}
		outTris = append(outTris, nt)
	}
	vol := closedMeshVolume(verts, outTris)
	return verts, outTris, vol, nil
}

func closedMeshVolume(verts []cadcore.Vec3, tris [][3]int) float64 {
	if len(verts) == 0 {
		return 0
	}
	o := verts[0]
	var v float64
	for _, t := range tris {
		a, b, c := verts[t[0]].Sub(o), verts[t[1]].Sub(o), verts[t[2]].Sub(o)
		v += a.Dot(b.Cross(c))
	}
	return math.Abs(v) / 6
}

func hullPlanes(verts []cadcore.Vec3, tris [][3]int) ([]cadcore.Vec3, []float64) {
	ns := make([]cadcore.Vec3, 0, len(tris))
	ds := make([]float64, 0, len(tris))
	for _, t := range tris {
		a, b, c := verts[t[0]], verts[t[1]], verts[t[2]]
		n := b.Sub(a).Cross(c.Sub(a)).Norm()
		if n.LenSq() == 0 {
			continue
		}
		ns = append(ns, n)
		ds = append(ds, n.Dot(a))
	}
	return ns, ds
}

// decimateConvexHull reduces a convex hull to at most maxVerts vertices by iteratively selecting
// an initial non-degenerate simplex and greedily adding the vertex farthest outside the current hull.
func decimateConvexHull(verts []cadcore.Vec3, tris [][3]int, maxVerts int) ([]cadcore.Vec3, [][3]int, float64, error) {
	if len(verts) <= maxVerts {
		return verts, tris, closedMeshVolume(verts, tris), nil
	}

	chosen := make([]bool, len(verts))
	var sel []int
	add := func(i int) {
		if i >= 0 && !chosen[i] {
			chosen[i] = true
			sel = append(sel, i)
		}
	}

	// Start with an extremal tetrahedron (4 vertices) so even maxVerts == 4 succeeds cleanly.
	loX, hiX := 0, 0
	for i, p := range verts {
		if p.X < verts[loX].X {
			loX = i
		}
		if p.X > verts[hiX].X {
			hiX = i
		}
	}
	add(loX)
	add(hiX)

	// Pick point farthest from the line (sel[0], sel[1]).
	if len(sel) < 2 {
		best, bestD := -1, -1.0
		for i, p := range verts {
			if !chosen[i] {
				if d := p.Sub(verts[sel[0]]).LenSq(); d > bestD {
					best, bestD = i, d
				}
			}
		}
		add(best)
	}
	p0, p1 := verts[sel[0]], verts[sel[1]]
	ab := p1.Sub(p0)
	best3, bestD3 := -1, -1.0
	for i, p := range verts {
		if chosen[i] {
			continue
		}
		if d := ab.Cross(p.Sub(p0)).LenSq(); d > bestD3 {
			best3, bestD3 = i, d
		}
	}
	add(best3)

	// Pick point farthest from the plane (sel[0], sel[1], sel[2]).
	if len(sel) == 3 {
		n := verts[sel[1]].Sub(verts[sel[0]]).Cross(verts[sel[2]].Sub(verts[sel[0]]))
		best4, bestD4 := -1, -1.0
		for i, p := range verts {
			if chosen[i] {
				continue
			}
			if d := math.Abs(p.Sub(verts[sel[0]]).Dot(n)); d > bestD4 {
				best4, bestD4 = i, d
			}
		}
		add(best4)
	}

	pick := func() []cadcore.Vec3 {
		pts := make([]cadcore.Vec3, len(sel))
		for k, idx := range sel {
			pts[k] = verts[idx]
		}
		return pts
	}

	curV, curT, curVol, err := buildConvexHull(pick())
	for err != nil && len(sel) < len(verts) && len(sel) < maxVerts {
		var c cadcore.Vec3
		for _, idx := range sel {
			c = c.Add(verts[idx])
		}
		c = c.Scale(1 / float64(len(sel)))
		best, bestD := -1, -1.0
		for i, p := range verts {
			if !chosen[i] {
				if d := p.Sub(c).LenSq(); d > bestD {
					best, bestD = i, d
				}
			}
		}
		if best < 0 {
			break
		}
		add(best)
		curV, curT, curVol, err = buildConvexHull(pick())
	}
	if err != nil {
		return nil, nil, 0, err
	}

	for len(sel) < maxVerts {
		ns, ds := hullPlanes(curV, curT)
		best, bestD := -1, 0.0
		for i, p := range verts {
			if chosen[i] {
				continue
			}
			d := math.Inf(-1)
			for f, n := range ns {
				d = max(d, n.Dot(p)-ds[f])
			}
			if d > bestD {
				best, bestD = i, d
			}
		}
		if best < 0 {
			break
		}
		add(best)
		nextV, nextT, nextVol, err := buildConvexHull(pick())
		if err != nil {
			break
		}
		curV, curT, curVol = nextV, nextT, nextVol
	}
	return curV, curT, curVol, nil
}

func finalizeProxyCluster(c *proxyCluster, name string, opts ProxyOptions) (ProxyHull, error) {
	switch opts.Mode {
	case ProxyModeVHACD:
		verts, tris, vol, err := decimateConvexHull(c.hullVerts, c.hullTris, opts.MaxHullVerts)
		if err != nil {
			return ProxyHull{}, err
		}
		conc := 0.0
		if vol > 0 {
			conc = max(0, min(1, (vol-c.voxelVol)/vol))
		}
		return ProxyHull{
			Name:          name,
			Kind:          "convex",
			Volume:        Sig6(vol),
			VoxelVolume:   Sig6(c.voxelVol),
			Concavity:     R6(conc),
			VertexCount:   len(verts),
			TriangleCount: len(tris),
			AABB:          bboxToProxyAABB(pointsBBox(verts)),
			verts:         verts,
			tris:          tris,
		}, nil

	case ProxyModeBoxes:
		verts, tris := c.shape.Mesh()
		vol := c.shape.Volume()
		conc := 0.0
		if vol > 0 {
			conc = max(0, min(1, (vol-c.voxelVol)/vol))
		}
		return ProxyHull{
			Name:          name,
			Kind:          "box",
			Volume:        Sig6(vol),
			VoxelVolume:   Sig6(c.voxelVol),
			Concavity:     R6(conc),
			VertexCount:   len(verts),
			TriangleCount: len(tris),
			AABB:          bboxToProxyAABB(pointsBBox(verts)),
			OBB: &ProxyBoxParams{
				Center:      vec3r6(c.shape.Center),
				HalfExtents: vec3r6(c.shape.Half),
				Axes: [3][3]float64{
					vec3r6(c.shape.Axes[0]),
					vec3r6(c.shape.Axes[1]),
					vec3r6(c.shape.Axes[2]),
				},
				Rotation: quat4r6(c.shape.Rotation()),
			},
			verts: verts,
			tris:  tris,
		}, nil

	case ProxyModeCapsules:
		verts, tris := c.shape.Mesh()
		vol := c.shape.Volume()
		conc := 0.0
		if vol > 0 {
			conc = max(0, min(1, (vol-c.voxelVol)/vol))
		}
		ph := ProxyHull{
			Name:          name,
			Kind:          string(c.shape.Kind),
			Volume:        Sig6(vol),
			VoxelVolume:   Sig6(c.voxelVol),
			Concavity:     R6(conc),
			VertexCount:   len(verts),
			TriangleCount: len(tris),
			AABB:          bboxToProxyAABB(pointsBBox(verts)),
			verts:         verts,
			tris:          tris,
		}
		if c.shape.Kind == collision.Sphere {
			ph.Sphere = &ProxySphereParams{
				Center: vec3r6(c.shape.Center),
				Radius: R6(c.shape.Radius),
			}
		} else {
			ph.Capsule = &ProxyCapsuleParams{
				Center:     vec3r6(c.shape.Center),
				Axis:       vec3r6(c.shape.Axes[1]),
				Radius:     R6(c.shape.Radius),
				HalfHeight: R6(c.shape.HalfHeight),
				Rotation:   quat4r6(c.shape.Rotation()),
			}
		}
		return ph, nil
	}
	return ProxyHull{}, fmt.Errorf("physics proxy: unsupported mode %q", opts.Mode)
}

func bboxToProxyAABB(bb cadcore.BBox) ProxyAABB {
	if bb.IsEmpty() {
		return ProxyAABB{}
	}
	return ProxyAABB{
		Min: vec3r6(bb.Min),
		Max: vec3r6(bb.Max),
	}
}
