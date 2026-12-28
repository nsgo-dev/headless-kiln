package sceneperf

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// DefaultPartitionChunkSize is the default world-space edge length of each
// spatial grid cell produced by PartitionBuilt.
const DefaultPartitionChunkSize = 16.0

// PartitionMode selects 2D (XZ) or 3D (XYZ) spatial grid partitioning.
type PartitionMode string

const (
	PartitionMode2D PartitionMode = "2d"
	PartitionMode3D PartitionMode = "3d"
)

// ParsePartitionMode parses a -mode flag value into a PartitionMode.
func ParsePartitionMode(s string) (PartitionMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(PartitionMode2D):
		return PartitionMode2D, nil
	case string(PartitionMode3D):
		return PartitionMode3D, nil
	default:
		return "", fmt.Errorf("want 2d or 3d, got %q", s)
	}
}

// PartitionOptions configures PartitionBuilt.
type PartitionOptions struct {
	// ChunkSize is the world-space edge length of each grid cell (default 16.0).
	ChunkSize float64
	// Mode selects 2D (XZ, default) or 3D (XYZ) spatial grid partitioning.
	Mode PartitionMode
}

// PartitionChunkInfo describes one non-empty spatial chunk in the streaming manifest.
type PartitionChunkInfo struct {
	ID        string          `json:"id"`
	File      string          `json:"file"`
	Cell      []int           `json:"cell"`
	Bounds    *scenecore4.Box `json:"bounds"`
	Triangles int             `json:"triangles"`
	Vertices  int             `json:"vertices"`
	DrawCalls int             `json:"drawCalls"`
	Neighbors []string        `json:"neighbors"`
	Bytes     int             `json:"bytes,omitempty"`
}

// PartitionChunk pairs a partitioned chunk scene with its manifest metadata.
type PartitionChunk struct {
	Info  PartitionChunkInfo
	Built *scenemodel.Built
}

// PartitionManifest is the streaming manifest written to chunks.json.
type PartitionManifest struct {
	ChunkSize      float64              `json:"chunkSize"`
	Mode           string               `json:"mode"`
	TotalBounds    *scenecore4.Box      `json:"totalBounds,omitempty"`
	TotalTriangles int                  `json:"totalTriangles"`
	TotalVertices  int                  `json:"totalVertices"`
	ChunkCount     int                  `json:"chunkCount"`
	Chunks         []PartitionChunkInfo `json:"chunks"`
}

type chunkCell struct {
	ix, iy, iz int
}

func (c chunkCell) Id(mode PartitionMode) string {
	if mode == PartitionMode3D {
		return fmt.Sprintf("chunk_%d_%d_%d", c.ix, c.iy, c.iz)
	}
	return fmt.Sprintf("chunk_%d_%d", c.ix, c.iz)
}

func (c chunkCell) Coords(mode PartitionMode) []int {
	if mode == PartitionMode3D {
		return []int{c.ix, c.iy, c.iz}
	}
	return []int{c.ix, c.iz}
}

type partitionMaterialSlot struct {
	name string
	mat  scenemodel.Material
}

type chunkMaterialBucket struct {
	slotIdx         int
	mesh            render3d.Mesh
	vertexColors    []math3d.Vec4
	hasNormals      bool
	hasTangents     bool
	hasUVs          bool
	hasUV2s         bool
	hasColors       bool
	hasLinearColors bool
	hasVertexColors bool
}

func (b *chunkMaterialBucket) appendVertex(
	pos math3d.Vec3,
	hasN bool, n math3d.Vec3,
	hasT bool, t math3d.Vec4,
	hasUV bool, uv math3d.Vec2,
	hasUV2 bool, uv2 math3d.Vec2,
	hasC bool, col core.Color,
	hasLC bool, lcol math3d.Vec4,
	hasVC bool, vcol math3d.Vec4,
) uint32 {
	prevCount := len(b.mesh.Positions)
	idx := uint32(prevCount)
	b.mesh.Positions = append(b.mesh.Positions, pos)

	if hasN && !b.hasNormals {
		b.hasNormals = true
		b.mesh.Normals = make([]math3d.Vec3, prevCount, prevCount+1)
		for i := range prevCount {
			b.mesh.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
	if b.hasNormals {
		if hasN {
			b.mesh.Normals = append(b.mesh.Normals, n)
		} else {
			b.mesh.Normals = append(b.mesh.Normals, math3d.Vec3{Y: 1})
		}
	}

	if hasT && !b.hasTangents {
		b.hasTangents = true
		b.mesh.Tangents = make([]math3d.Vec4, prevCount, prevCount+1)
		for i := range prevCount {
			b.mesh.Tangents[i] = math3d.Vec4{X: 1, W: 1}
		}
	}
	if b.hasTangents {
		if hasT {
			b.mesh.Tangents = append(b.mesh.Tangents, t)
		} else {
			b.mesh.Tangents = append(b.mesh.Tangents, math3d.Vec4{X: 1, W: 1})
		}
	}

	if hasUV && !b.hasUVs {
		b.hasUVs = true
		b.mesh.UVs = make([]math3d.Vec2, prevCount, prevCount+1)
	}
	if b.hasUVs {
		if hasUV {
			b.mesh.UVs = append(b.mesh.UVs, uv)
		} else {
			b.mesh.UVs = append(b.mesh.UVs, math3d.Vec2{})
		}
	}

	if hasUV2 && !b.hasUV2s {
		b.hasUV2s = true
		b.mesh.UV2s = make([]math3d.Vec2, prevCount, prevCount+1)
	}
	if b.hasUV2s {
		if hasUV2 {
			b.mesh.UV2s = append(b.mesh.UV2s, uv2)
		} else {
			b.mesh.UV2s = append(b.mesh.UV2s, math3d.Vec2{})
		}
	}

	if hasC && !b.hasColors {
		b.hasColors = true
		b.mesh.Colors = make([]core.Color, prevCount, prevCount+1)
		for i := range prevCount {
			b.mesh.Colors[i] = 0xFFFFFFFF
		}
	}
	if b.hasColors {
		if hasC {
			b.mesh.Colors = append(b.mesh.Colors, col)
		} else {
			b.mesh.Colors = append(b.mesh.Colors, 0xFFFFFFFF)
		}
	}

	if hasLC && !b.hasLinearColors {
		b.hasLinearColors = true
		b.mesh.LinearColors = make([]math3d.Vec4, prevCount, prevCount+1)
		for i := range prevCount {
			b.mesh.LinearColors[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		}
	}
	if b.hasLinearColors {
		if hasLC {
			b.mesh.LinearColors = append(b.mesh.LinearColors, lcol)
		} else {
			b.mesh.LinearColors = append(b.mesh.LinearColors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		}
	}

	if hasVC && !b.hasVertexColors {
		b.hasVertexColors = true
		b.vertexColors = make([]math3d.Vec4, prevCount, prevCount+1)
		for i := range prevCount {
			b.vertexColors[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		}
	}
	if b.hasVertexColors {
		if hasVC {
			b.vertexColors = append(b.vertexColors, vcol)
		} else {
			b.vertexColors = append(b.vertexColors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		}
	}

	return idx
}

type chunkAccumulator struct {
	buckets map[int]*chunkMaterialBucket
}

// partitionCell returns the grid cell of edge chunkSize holding the point (x, y, z): its X and Z indices, and in 3D mode its Y index.
func partitionCell(x, y, z, chunkSize float64, mode PartitionMode) chunkCell {
	cell := chunkCell{
		ix: int(math.Floor(x / chunkSize)),
		iz: int(math.Floor(z / chunkSize)),
	}
	if mode == PartitionMode3D {
		cell.iy = int(math.Floor(y / chunkSize))
	}
	return cell
}

// PartitionBuilt transforms all visible drawable parts in b into world space,
// assigns every triangle to its 2D (XZ) or 3D (XYZ) spatial grid cell by
// centroid, compacts per-material vertex buffers, runs Forsyth vertex-cache
// optimization on every chunk, and computes exact world bounds and neighbor
// adjacency. Input b is never mutated.
func PartitionBuilt(b *scenemodel.Built, opts PartitionOptions) ([]PartitionChunk, PartitionManifest, error) {
	if b == nil {
		return nil, PartitionManifest{}, errors.New("scene: nil built scene")
	}
	chunkSize := opts.ChunkSize
	if chunkSize == 0 {
		chunkSize = DefaultPartitionChunkSize
	}
	if chunkSize < 0 || math.IsNaN(chunkSize) || math.IsInf(chunkSize, 0) {
		return nil, PartitionManifest{}, fmt.Errorf("scene: chunk size must be positive and finite, got %v", opts.ChunkSize)
	}
	mode, err := ParsePartitionMode(string(opts.Mode))
	if err != nil {
		return nil, PartitionManifest{}, fmt.Errorf("scene: invalid partition mode: %w", err)
	}

	partNames, _ := scenelod.ResolveGLTFMaterials(b)
	texCache := map[*scenemodel.Texture][32]byte{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	var matSlots []partitionMaterialSlot

	findOrAddMaterial := func(p *scenemodel.Part) int {
		matName := scenescatter.ResolvedPartMaterialName(p, partNames)
		mat := p.Material
		if matName != "" {
			mat.Name = matName
		}
		for i := range matSlots {
			if matSlots[i].name == matName && scenelod.MaterialsApproxEqual(matSlots[i].mat, mat, 0, texCache) {
				return i
			}
		}
		idx := len(matSlots)
		matSlots = append(matSlots, partitionMaterialSlot{name: matName, mat: mat})
		return idx
	}

	cells := map[chunkCell]*chunkAccumulator{}
	getBucket := func(cell chunkCell, slotIdx int) *chunkMaterialBucket {
		acc, ok := cells[cell]
		if !ok {
			acc = &chunkAccumulator{buckets: map[int]*chunkMaterialBucket{}}
			cells[cell] = acc
		}
		bucket, ok := acc.buckets[slotIdx]
		if !ok {
			bucket = &chunkMaterialBucket{slotIdx: slotIdx}
			acc.buckets[slotIdx] = bucket
		}
		return bucket
	}

	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos == 0 {
				continue
			}
			triCount := scenecore2.TriangleCount(p.Mesh)
			if triCount == 0 {
				continue
			}

			slotIdx := findOrAddMaterial(p)
			wPos, wNorm, wTan, srcIndices, flipWinding := transformPartToWorld(d, p, jms)

			hasN := len(wNorm) == nPos
			hasT := len(wTan) == nPos
			hasUV := len(p.Mesh.UVs) == nPos
			hasUV2 := len(p.Mesh.UV2s) == nPos
			hasC := len(p.Mesh.Colors) == nPos
			hasLC := len(p.Mesh.LinearColors) == nPos
			hasVC := len(p.VertexColors) == nPos
			indexed := len(srcIndices) >= 3

			// Per-cell vertex remap for this part so shared vertices within a cell stay welded.
			cellRemap := map[chunkCell]map[int]uint32{}

			for t := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0 = int(srcIndices[t*3])
					i1 = int(srcIndices[t*3+1])
					i2 = int(srcIndices[t*3+2])
				} else {
					i0, i1, i2 = t*3, t*3+1, t*3+2
				}
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= nPos || i1 >= nPos || i2 >= nPos ||
					i0 == i1 || i1 == i2 || i2 == i0 {
					continue
				}
				if flipWinding {
					i1, i2 = i2, i1
				}

				p0, p1, p2 := wPos[i0], wPos[i1], wPos[i2]
				cx := (float64(p0.X) + float64(p1.X) + float64(p2.X)) / 3.0
				cy := (float64(p0.Y) + float64(p1.Y) + float64(p2.Y)) / 3.0
				cz := (float64(p0.Z) + float64(p1.Z) + float64(p2.Z)) / 3.0

				cell := partitionCell(cx, cy, cz, chunkSize, mode)

				bucket := getBucket(cell, slotIdx)
				remap, ok := cellRemap[cell]
				if !ok {
					remap = map[int]uint32{}
					cellRemap[cell] = remap
				}

				addVert := func(vi int) uint32 {
					if dst, exists := remap[vi]; exists {
						return dst
					}
					var n math3d.Vec3
					if hasN {
						n = wNorm[vi]
					}
					var tan math3d.Vec4
					if hasT {
						tan = wTan[vi]
					}
					var uv math3d.Vec2
					if hasUV {
						uv = p.Mesh.UVs[vi]
					}
					var uv2 math3d.Vec2
					if hasUV2 {
						uv2 = p.Mesh.UV2s[vi]
					}
					var col core.Color
					if hasC {
						col = p.Mesh.Colors[vi]
					}
					var lcol math3d.Vec4
					if hasLC {
						lcol = p.Mesh.LinearColors[vi]
					}
					var vcol math3d.Vec4
					if hasVC {
						vcol = p.VertexColors[vi]
					}
					dst := bucket.appendVertex(
						wPos[vi],
						hasN, n,
						hasT, tan,
						hasUV, uv,
						hasUV2, uv2,
						hasC, col,
						hasLC, lcol,
						hasVC, vcol,
					)
					remap[vi] = dst
					return dst
				}

				v0 := addVert(i0)
				v1 := addVert(i1)
				v2 := addVert(i2)
				bucket.mesh.Indices = append(bucket.mesh.Indices, v0, v1, v2)
			}
		}
	}

	if len(cells) == 0 {
		return nil, PartitionManifest{}, errors.New("scene: model has no visible geometry to partition")
	}

	sortedCells := make([]chunkCell, 0, len(cells))
	for cell := range cells {
		sortedCells = append(sortedCells, cell)
	}
	sort.Slice(sortedCells, func(i, j int) bool {
		a, b := sortedCells[i], sortedCells[j]
		if a.ix != b.ix {
			return a.ix < b.ix
		}
		if a.iy != b.iy {
			return a.iy < b.iy
		}
		return a.iz < b.iz
	})

	chunks := make([]PartitionChunk, 0, len(sortedCells))
	liveCells := make([]chunkCell, 0, len(sortedCells))
	cellToID := make(map[chunkCell]string, len(sortedCells))
	totalBounds := math3d.AABBEmpty()
	hasTotalBounds := false
	totalTris := 0
	totalVerts := 0

	for _, cell := range sortedCells {
		acc := cells[cell]
		slotIDs := make([]int, 0, len(acc.buckets))
		for sid := range acc.buckets {
			slotIDs = append(slotIDs, sid)
		}
		sort.Ints(slotIDs)

		chunkID := cell.Id(mode)
		root := scene3d.NewNode("main")
		chunkNode := scene3d.NewNode(chunkID)
		_ = root.AddChild(chunkNode)

		var parts []scenemodel.Part
		chunkAABB := math3d.AABBEmpty()
		hasChunkBounds := false
		chunkTris := 0
		chunkVerts := 0
		var nextID uint32 = 1

		for _, sid := range slotIDs {
			bucket := acc.buckets[sid]
			if len(bucket.mesh.Positions) == 0 || len(bucket.mesh.Indices) < 3 {
				continue
			}
			att := &scenemesh.VertexFetchAttachments{
				VertexColors: bucket.vertexColors,
			}
			scenemesh.OptimizeMesh(&bucket.mesh, att, scenemesh.OptimizeOptions{
				CacheSize: scenemesh.DefaultOptimizeCacheSize,
			})
			if len(bucket.mesh.Positions) == 0 || len(bucket.mesh.Indices) < 3 {
				continue
			}
			if len(att.VertexColors) == len(bucket.mesh.Positions) && len(bucket.mesh.LinearColors) == len(bucket.mesh.Positions) {
				bucket.mesh.LinearColors = att.VertexColors
			}

			for _, pos := range bucket.mesh.Positions {
				chunkAABB = chunkAABB.ExpandPoint(pos)
				hasChunkBounds = true
			}
			chunkVerts += len(bucket.mesh.Positions)
			chunkTris += len(bucket.mesh.Indices) / 3

			parts = append(parts, scenemodel.Part{
				MeshID:       nextID,
				MaterialID:   nextID,
				Mesh:         bucket.mesh,
				Material:     matSlots[sid].mat,
				VertexColors: att.VertexColors,
			})
			nextID++
		}

		if len(parts) == 0 {
			continue
		}
		if hasChunkBounds {
			chunkNode.SetLocalBounds(chunkAABB)
			totalBounds = totalBounds.Union(chunkAABB)
			hasTotalBounds = true
		}

		chunkBuilt := &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{chunkID: chunkNode},
			Drawables: []*scenemodel.Drawable{{
				Node:   chunkNode,
				Object: chunkID,
				Parts:  parts,
			}},
			Meshes:    len(parts),
			Materials: len(parts),
		}

		info := PartitionChunkInfo{
			ID:        chunkID,
			File:      chunkID + ".glb",
			Cell:      cell.Coords(mode),
			Bounds:    scenescatter.InternalBox(chunkAABB),
			Triangles: chunkTris,
			Vertices:  chunkVerts,
			DrawCalls: len(parts),
			Neighbors: []string{},
		}
		chunks = append(chunks, PartitionChunk{Info: info, Built: chunkBuilt})
		liveCells = append(liveCells, cell)
		cellToID[cell] = chunkID
		totalTris += chunkTris
		totalVerts += chunkVerts
	}

	if len(chunks) == 0 {
		return nil, PartitionManifest{}, errors.New("scene: model has no non-degenerate triangles to partition")
	}

	// Populate deterministic neighbor adjacency lists within +/- 1 cell.
	dyRange := []int{0}
	if mode == PartitionMode3D {
		dyRange = []int{-1, 0, 1}
	}
	manifestChunks := make([]PartitionChunkInfo, len(chunks))
	for i, cell := range liveCells {
		neighbors := make([]string, 0, 8)
		for dx := -1; dx <= 1; dx++ {
			for _, dy := range dyRange {
				for dz := -1; dz <= 1; dz++ {
					if dx == 0 && dy == 0 && dz == 0 {
						continue
					}
					nb := chunkCell{ix: cell.ix + dx, iy: cell.iy + dy, iz: cell.iz + dz}
					if nbID, ok := cellToID[nb]; ok {
						neighbors = append(neighbors, nbID)
					}
				}
			}
		}
		chunks[i].Info.Neighbors = neighbors
		manifestChunks[i] = chunks[i].Info
	}

	manifest := PartitionManifest{
		ChunkSize:      chunkSize,
		Mode:           string(mode),
		TotalTriangles: totalTris,
		TotalVertices:  totalVerts,
		ChunkCount:     len(chunks),
		Chunks:         manifestChunks,
	}
	if hasTotalBounds {
		manifest.TotalBounds = scenescatter.InternalBox(totalBounds)
	}
	return chunks, manifest, nil
}

// transformPartToWorld returns world-space positions, normals, tangents, indices
// and whether triangle winding must be flipped (negative determinant rigid transform).
func transformPartToWorld(
	d *scenemodel.Drawable,
	p *scenemodel.Part,
	jms map[*scenemodel.Skin][]math3d.Mat4,
) (positions []math3d.Vec3, normals []math3d.Vec3, tangents []math3d.Vec4, indices []uint32, flipWinding bool) {
	if skinnedMesh, ok := scenecore.SkinnedRestMesh(d, p, jms); ok {
		return skinnedMesh.Positions, skinnedMesh.Normals, p.Mesh.Tangents, skinnedMesh.Indices, false
	}

	nPos := len(p.Mesh.Positions)
	wm := math3d.Mat4Identity()
	if d.Node != nil {
		wm = d.Node.WorldMatrix()
	}

	if wm == math3d.Mat4Identity() {
		return p.Mesh.Positions, p.Mesh.Normals, p.Mesh.Tangents, p.Mesh.Indices, false
	}

	flipWinding = scenecore1.Mat3Det(wm) < 0
	nm := scenecore1.NormalMatrix3(wm)

	positions = make([]math3d.Vec3, nPos)
	for i, pos := range p.Mesh.Positions {
		positions[i] = wm.TransformPoint(pos)
	}

	if len(p.Mesh.Normals) == nPos {
		normals = make([]math3d.Vec3, nPos)
		for i, n := range p.Mesh.Normals {
			tn := scenecore1.MulMat3Vec3(nm, n)
			if tn.LenSq() > 1e-12 {
				normals[i] = tn.Norm()
			} else {
				normals[i] = math3d.Vec3{Y: 1}
			}
		}
	}

	if len(p.Mesh.Tangents) == nPos {
		tangents = make([]math3d.Vec4, nPos)
		wSign := float32(1)
		if flipWinding {
			wSign = -1
		}
		for i, t := range p.Mesh.Tangents {
			tv := MulMat4Upper3(wm, math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
			if tv.LenSq() > 1e-12 {
				tv = tv.Norm()
			} else {
				tv = math3d.Vec3{X: 1}
			}
			tangents[i] = math3d.Vec4{X: tv.X, Y: tv.Y, Z: tv.Z, W: t.W * wSign}
		}
	}

	return positions, normals, tangents, p.Mesh.Indices, flipWinding
}

// mulMat4Upper3 multiplies the upper-left 3x3 of column-major m by v.
func MulMat4Upper3(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[4]*v.Y + m[8]*v.Z,
		Y: m[1]*v.X + m[5]*v.Y + m[9]*v.Z,
		Z: m[2]*v.X + m[6]*v.Y + m[10]*v.Z,
	}
}
