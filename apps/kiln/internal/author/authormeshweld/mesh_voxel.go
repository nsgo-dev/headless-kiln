package authormeshweld

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxwrite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mvxlDefaultResolution = 16
	mvxlMinResolution     = 2
	mvxlMaxResolution     = 256
	mvxlMaxGridAxis       = 256

	mvxlMinBevel = 0.0
	mvxlMaxBevel = 0.2

	mvxlEps        = 1e-12
	mvxlSatEpsRel  = 1e-6
	mvxlRayJitterX = 1.31e-6
	mvxlRayJitterY = 2.73e-6
)

// MeshVoxelOptions configures VoxelMeshBuilt and VoxelMeshFile.
type MeshVoxelOptions struct {
	// Resolution is the voxel grid division count along the mesh's longest
	// bounding-box axis (2..256, default 16). Ignored when VoxelSize > 0.
	Resolution int
	// VoxelSize is an optional explicit cubic voxel edge length in meters
	// (>= 0, default 0). When > 0 it overrides Resolution; each grid axis is
	// capped at 256 cells.
	VoxelSize float64
	// Solid fills the enclosed interior volume via Z-column scanline parity so
	// the output is a solid block hull with no interior cavities (default true).
	Solid bool
	// Bevel is an optional micro-gap inset factor per voxel face in [0.0, 0.2]
	// for stylized block seams (default 0.0 = seamless touching cubes).
	Bevel float64
	// KeepMaterials assigns each voxel the material of the nearest intersecting
	// source triangle so multi-material GLB props retain their materials
	// (default true).
	KeepMaterials bool
}

// DefaultMeshVoxelOptions returns the default block voxelization options.
func DefaultMeshVoxelOptions() MeshVoxelOptions {
	return MeshVoxelOptions{
		Resolution:    mvxlDefaultResolution,
		VoxelSize:     0.0,
		Solid:         true,
		Bevel:         0.0,
		KeepMaterials: true,
	}
}

// MeshVoxelReport summarizes a VoxelMeshBuilt or VoxelMeshFile run.
type MeshVoxelReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	GridX               int        `json:"gridX"`
	GridY               int        `json:"gridY"`
	GridZ               int        `json:"gridZ"`
	VoxelSize           float64    `json:"voxelSize"`
	VoxelsOccupied      int        `json:"voxelsOccupied"`
	FacesEmitted        int        `json:"facesEmitted"`
	InternalFacesCulled int        `json:"internalFacesCulled"`
	TrianglesBefore     int        `json:"trianglesBefore"`
	TrianglesAfter      int        `json:"trianglesAfter"`
	Solid               bool       `json:"solid"`
	Bevel               float64    `json:"bevel"`
	KeepMaterials       bool       `json:"keepMaterials"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
	// Vox describes a MagicaVoxel .vox output.
	Vox *voxwrite.Report `json:"vox,omitempty"`
}

func mvxlValidateOptions(o *MeshVoxelOptions) error {
	if !mvxlIsFinite(o.VoxelSize) || o.VoxelSize < 0 {
		return fmt.Errorf("voxelize: voxel-size must be finite and >= 0, got %v", o.VoxelSize)
	}
	if o.VoxelSize == 0 {
		if o.Resolution < mvxlMinResolution || o.Resolution > mvxlMaxResolution {
			return fmt.Errorf("voxelize: resolution must be in [%d, %d], got %d",
				mvxlMinResolution, mvxlMaxResolution, o.Resolution)
		}
	}
	if !mvxlIsFinite(o.Bevel) || o.Bevel < mvxlMinBevel || o.Bevel > mvxlMaxBevel {
		return fmt.Errorf("voxelize: bevel must be finite and in [%.1f, %.1f], got %v",
			mvxlMinBevel, mvxlMaxBevel, o.Bevel)
	}
	return nil
}

type mvxlTri struct {
	v0, v1, v2 [3]float64
	matIdx     int32
}

type mvxlColHit struct {
	z      float64
	matIdx int32
}

type mvxlFaceBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (fb *mvxlFaceBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	base := uint32(len(fb.positions))
	fb.positions = append(fb.positions,
		math3d.Vec3{X: mvxlCleanZero32(float32(p0[0])), Y: mvxlCleanZero32(float32(p0[1])), Z: mvxlCleanZero32(float32(p0[2]))},
		math3d.Vec3{X: mvxlCleanZero32(float32(p1[0])), Y: mvxlCleanZero32(float32(p1[1])), Z: mvxlCleanZero32(float32(p1[2]))},
		math3d.Vec3{X: mvxlCleanZero32(float32(p2[0])), Y: mvxlCleanZero32(float32(p2[1])), Z: mvxlCleanZero32(float32(p2[2]))},
		math3d.Vec3{X: mvxlCleanZero32(float32(p3[0])), Y: mvxlCleanZero32(float32(p3[1])), Z: mvxlCleanZero32(float32(p3[2]))},
	)
	nv := math3d.Vec3{X: mvxlCleanZero32(float32(n[0])), Y: mvxlCleanZero32(float32(n[1])), Z: mvxlCleanZero32(float32(n[2]))}
	fb.normals = append(fb.normals, nv, nv, nv, nv)
	fb.uvs = append(fb.uvs,
		math3d.Vec2{X: 0, Y: 1}, // V points down in the image
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0, Y: 0},
	)
	fb.indices = append(fb.indices,
		base, base+1, base+2,
		base, base+2, base+3,
	)
}

// VoxelMeshBuilt voxelizes all visible drawables in b onto a uniform cubic
// grid, optionally fills interior volume via Z-column parity, culls all
// internal faces between occupied neighbors, and replaces b's geometry with
// the resulting block mesh grouped by material.
func VoxelMeshBuilt(b *scenemodel.Built, opts MeshVoxelOptions) (MeshVoxelReport, error) {
	rep, _, err := voxelMeshBuilt(b, opts, false)
	return rep, err
}

// VoxelMeshBuiltGrid is VoxelMeshBuilt, also returning the voxels, one swatch per material, for a MagicaVoxel .vox file or an NSGo Game voxel world.
func VoxelMeshBuiltGrid(b *scenemodel.Built, opts MeshVoxelOptions) (MeshVoxelReport, *voxwrite.Grid, error) {
	return voxelMeshBuilt(b, opts, true)
}

// voxelMeshBuilt is VoxelMeshBuilt, also returning the voxels for a .vox file when vox is set.
func voxelMeshBuilt(b *scenemodel.Built, opts MeshVoxelOptions, vox bool) (MeshVoxelReport, *voxwrite.Grid, error) {
	if b == nil {
		return MeshVoxelReport{}, nil, errors.New("voxelize: nil built scene")
	}
	if err := mvxlValidateOptions(&opts); err != nil {
		return MeshVoxelReport{}, nil, err
	}

	tris, materials, primCount, bbMin, bbMax, hasBounds := mvxlExtractWorldTriangles(b, opts.KeepMaterials)
	if primCount == 0 || len(tris) == 0 || !hasBounds {
		return MeshVoxelReport{}, nil, errors.New("voxelize: input mesh has no triangles")
	}

	ext := [3]float64{
		bbMax[0] - bbMin[0],
		bbMax[1] - bbMin[1],
		bbMax[2] - bbMin[2],
	}
	maxExtent := max(ext[0], ext[1], ext[2])
	if !(maxExtent > mvxlEps) {
		return MeshVoxelReport{}, nil, errors.New("voxelize: input mesh has degenerate bounding box")
	}

	var voxelSize float64
	if opts.VoxelSize > 0 {
		voxelSize = opts.VoxelSize
	} else {
		voxelSize = maxExtent / float64(opts.Resolution)
	}

	var dims [3]int
	for a := range 3 {
		dims[a] = max(1, int(math.Ceil(ext[a]/voxelSize-1e-9)))
		if dims[a] > mvxlMaxGridAxis {
			return MeshVoxelReport{}, nil, fmt.Errorf(
				"voxelize: grid axis %d requires %d voxels at voxel-size %.6g (max %d per axis)",
				a, dims[a], voxelSize, mvxlMaxGridAxis)
		}
	}

	var origin [3]float64
	for a := range 3 {
		center := 0.5 * (bbMin[a] + bbMax[a])
		origin[a] = center - 0.5*float64(dims[a])*voxelSize
	}

	nx, ny, nz := dims[0], dims[1], dims[2]
	totalCells := nx * ny * nz
	gridMat := make([]int32, totalCells)
	bestDist2 := make([]float64, totalCells)
	for i := range totalCells {
		gridMat[i] = -1
		bestDist2[i] = math.Inf(1)
	}

	half := [3]float64{
		0.5*voxelSize + mvxlSatEpsRel*voxelSize,
		0.5*voxelSize + mvxlSatEpsRel*voxelSize,
		0.5*voxelSize + mvxlSatEpsRel*voxelSize,
	}

	// Pass 1: rasterize surface triangles into the 3D occupancy grid using
	// Akenine-Möller separating-axis triangle-AABB intersection.
	for _, tri := range tris {
		tMinX := min(tri.v0[0], tri.v1[0], tri.v2[0])
		tMaxX := max(tri.v0[0], tri.v1[0], tri.v2[0])
		tMinY := min(tri.v0[1], tri.v1[1], tri.v2[1])
		tMaxY := max(tri.v0[1], tri.v1[1], tri.v2[1])
		tMinZ := min(tri.v0[2], tri.v1[2], tri.v2[2])
		tMaxZ := max(tri.v0[2], tri.v1[2], tri.v2[2])

		ix0 := mvxlClampInt(int(math.Floor((tMinX-origin[0])/voxelSize-mvxlSatEpsRel)), 0, nx-1)
		ix1 := mvxlClampInt(int(math.Floor((tMaxX-origin[0])/voxelSize+mvxlSatEpsRel)), 0, nx-1)
		iy0 := mvxlClampInt(int(math.Floor((tMinY-origin[1])/voxelSize-mvxlSatEpsRel)), 0, ny-1)
		iy1 := mvxlClampInt(int(math.Floor((tMaxY-origin[1])/voxelSize+mvxlSatEpsRel)), 0, ny-1)
		iz0 := mvxlClampInt(int(math.Floor((tMinZ-origin[2])/voxelSize-mvxlSatEpsRel)), 0, nz-1)
		iz1 := mvxlClampInt(int(math.Floor((tMaxZ-origin[2])/voxelSize+mvxlSatEpsRel)), 0, nz-1)

		for iz := iz0; iz <= iz1; iz++ {
			cz := origin[2] + (float64(iz)+0.5)*voxelSize
			zOff := iz * ny * nx
			for iy := iy0; iy <= iy1; iy++ {
				cy := origin[1] + (float64(iy)+0.5)*voxelSize
				yzOff := zOff + iy*nx
				for ix := ix0; ix <= ix1; ix++ {
					cx := origin[0] + (float64(ix)+0.5)*voxelSize
					center := [3]float64{cx, cy, cz}
					if !mvxlTriIntersectsAABB(tri.v0, tri.v1, tri.v2, center, half) {
						continue
					}
					idx := yzOff + ix
					d2 := mvxlPointTriDist2(center, tri.v0, tri.v1, tri.v2)
					if gridMat[idx] < 0 || d2 < bestDist2[idx]-mvxlEps {
						gridMat[idx] = tri.matIdx
						bestDist2[idx] = d2
					}
				}
			}
		}
	}

	// Pass 2: optional interior solid fill via Z-column scanline parity.
	if opts.Solid {
		mvxlFillSolidZParity(tris, gridMat, nx, ny, nz, origin, voxelSize)
	}

	// Pass 3: emit only exposed exterior faces (culling all 6-connected
	// internal neighbor faces) grouped by material index.
	builders := make([]mvxlFaceBuilder, len(materials))
	inset := 0.5 * opts.Bevel * voxelSize

	voxelsOccupied := 0
	facesEmitted := 0
	internalFacesCulled := 0

	var outMin, outMax [3]float64
	hasOutBounds := false

	for iz := range nz {
		z0 := origin[2] + float64(iz)*voxelSize
		z1 := z0 + voxelSize
		bz0, bz1 := z0+inset, z1-inset
		zOff := iz * ny * nx
		for iy := range ny {
			y0 := origin[1] + float64(iy)*voxelSize
			y1 := y0 + voxelSize
			by0, by1 := y0+inset, y1-inset
			yzOff := zOff + iy*nx
			for ix := range nx {
				matIdx := gridMat[yzOff+ix]
				if matIdx < 0 {
					continue
				}
				voxelsOccupied++
				x0 := origin[0] + float64(ix)*voxelSize
				x1 := x0 + voxelSize
				bx0, bx1 := x0+inset, x1-inset

				fb := &builders[matIdx]

				// +X
				if ix+1 < nx && gridMat[yzOff+(ix+1)] >= 0 {
					internalFacesCulled++
				} else {
					fb.AddQuad(
						[3]float64{x1, by0, bz1},
						[3]float64{x1, by0, bz0},
						[3]float64{x1, by1, bz0},
						[3]float64{x1, by1, bz1},
						[3]float64{1, 0, 0},
					)
					facesEmitted++
				}
				// -X
				if ix-1 >= 0 && gridMat[yzOff+(ix-1)] >= 0 {
					internalFacesCulled++
				} else {
					fb.AddQuad(
						[3]float64{x0, by0, bz0},
						[3]float64{x0, by0, bz1},
						[3]float64{x0, by1, bz1},
						[3]float64{x0, by1, bz0},
						[3]float64{-1, 0, 0},
					)
					facesEmitted++
				}
				// +Y
				if iy+1 < ny && gridMat[zOff+(iy+1)*nx+ix] >= 0 {
					internalFacesCulled++
				} else {
					fb.AddQuad(
						[3]float64{bx0, y1, bz1},
						[3]float64{bx1, y1, bz1},
						[3]float64{bx1, y1, bz0},
						[3]float64{bx0, y1, bz0},
						[3]float64{0, 1, 0},
					)
					facesEmitted++
				}
				// -Y
				if iy-1 >= 0 && gridMat[zOff+(iy-1)*nx+ix] >= 0 {
					internalFacesCulled++
				} else {
					fb.AddQuad(
						[3]float64{bx0, y0, bz0},
						[3]float64{bx1, y0, bz0},
						[3]float64{bx1, y0, bz1},
						[3]float64{bx0, y0, bz1},
						[3]float64{0, -1, 0},
					)
					facesEmitted++
				}
				// +Z
				if iz+1 < nz && gridMat[(iz+1)*ny*nx+iy*nx+ix] >= 0 {
					internalFacesCulled++
				} else {
					fb.AddQuad(
						[3]float64{bx0, by0, z1},
						[3]float64{bx1, by0, z1},
						[3]float64{bx1, by1, z1},
						[3]float64{bx0, by1, z1},
						[3]float64{0, 0, 1},
					)
					facesEmitted++
				}
				// -Z
				if iz-1 >= 0 && gridMat[(iz-1)*ny*nx+iy*nx+ix] >= 0 {
					internalFacesCulled++
				} else {
					fb.AddQuad(
						[3]float64{bx1, by0, z0},
						[3]float64{bx0, by0, z0},
						[3]float64{bx0, by1, z0},
						[3]float64{bx1, by1, z0},
						[3]float64{0, 0, -1},
					)
					facesEmitted++
				}

				mvxlIncludeBounds([3]float64{x0, y0, z0}, &outMin, &outMax, &hasOutBounds)
				mvxlIncludeBounds([3]float64{x1, y1, z1}, &outMin, &outMax, &hasOutBounds)
			}
		}
	}

	if voxelsOccupied == 0 || facesEmitted == 0 {
		return MeshVoxelReport{}, nil, errors.New("voxelize: voxelization produced no occupied voxels")
	}

	// Build replacement parts in deterministic material order.
	parts := make([]scenemodel.Part, 0, len(materials))
	for mi, fb := range builders {
		if len(fb.indices) == 0 {
			continue
		}
		partIdx := len(parts)
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: fb.positions,
				Normals:   fb.normals,
				UVs:       fb.uvs,
				Indices:   fb.indices,
			},
			MeshID:     uint32(partIdx),
			MaterialID: uint32(partIdx),
			Material:   materials[mi],
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("voxels")
	if err := root.AddChild(node); err != nil {
		return MeshVoxelReport{}, nil, fmt.Errorf("voxelize: build scene graph: %w", err)
	}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{"voxels": node}
	b.Drawables = []*scenemodel.Drawable{{
		Node:   node,
		Object: "voxels",
		Parts:  parts,
	}}
	b.Meshes = len(parts)
	b.Materials = len(parts)

	rep := MeshVoxelReport{
		PrimitivesProcessed: primCount,
		GridX:               nx,
		GridY:               ny,
		GridZ:               nz,
		VoxelSize:           mvxlCleanZero64(voxelSize),
		VoxelsOccupied:      voxelsOccupied,
		FacesEmitted:        facesEmitted,
		InternalFacesCulled: internalFacesCulled,
		TrianglesBefore:     len(tris),
		TrianglesAfter:      facesEmitted * 2,
		Solid:               opts.Solid,
		Bevel:               mvxlCleanZero64(opts.Bevel),
		KeepMaterials:       opts.KeepMaterials,
	}
	if hasOutBounds {
		rep.BoundsMin = mvxlCleanVec3_64(outMin)
		rep.BoundsMax = mvxlCleanVec3_64(outMax)
	}
	var grid *voxwrite.Grid
	if vox {
		grid = mvxlVoxGrid(dims, gridMat, materials)
	}
	return rep, grid, nil
}

// VoxelMeshFile loads inPath, voxelizes the mesh onto a cubic grid and writes it atomically to outPath: a MagicaVoxel .vox of the voxels when outPath ends in .vox (see mvxlVoxGrid), else a GLB of their exposed faces.
func VoxelMeshFile(inPath, outPath string, opts MeshVoxelOptions) (MeshVoxelReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshVoxelReport{}, errors.New("voxelize: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshVoxelReport{}, errors.New("voxelize: output path is required")
	}
	if err := mvxlValidateOptions(&opts); err != nil {
		return MeshVoxelReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshVoxelReport{}, fmt.Errorf("voxelize: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshVoxelReport{}, fmt.Errorf("voxelize: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshVoxelReport{}, fmt.Errorf("voxelize: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshVoxelReport{}, fmt.Errorf("voxelize: load %s: %s", inPath, d.Message)
			}
		}
		return MeshVoxelReport{}, fmt.Errorf("voxelize: load %s: empty scene", inPath)
	}

	isVox := strings.EqualFold(filepath.Ext(outPath), ".vox")
	rep, grid, err := voxelMeshBuilt(sc.Built, opts, isVox)
	if err != nil {
		return MeshVoxelReport{}, err
	}

	var data []byte
	if isVox {
		var vrep voxwrite.Report
		if data, vrep, err = voxwrite.Encode(grid); err != nil {
			return MeshVoxelReport{}, fmt.Errorf("voxelize: %w", err)
		}
		rep.Vox = &vrep
	} else if data, _, err = sceneexportglb.ExportGLB(sc.Built, nil); err != nil {
		return MeshVoxelReport{}, fmt.Errorf("voxelize: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshVoxelReport{}, fmt.Errorf("voxelize: mkdir: %w", err)
	}
	if err := mvxlWriteFileAtomic(outPath, data); err != nil {
		return MeshVoxelReport{}, fmt.Errorf("voxelize: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// mvxlVoxGrid turns the material grid into .vox voxels, one swatch per material: its base colour factor in sRGB (textures are not sampled), and MagicaVoxel's emissive, glass or metal material, in that order of precedence, where the source material emits, transmits or is metallic, so multi-material props keep their lights, windows and metal. An emissive colour brighter than the base colour becomes the voxel's colour, as MagicaVoxel emits in the voxel's colour.
func mvxlVoxGrid(dims [3]int, gridMat []int32, materials []scenemodel.Material) *voxwrite.Grid {
	g := &voxwrite.Grid{Size: dims, Cells: make([]int32, len(gridMat)), Swatches: make([]voxwrite.Swatch, len(materials))}
	for i, m := range gridMat {
		g.Cells[i] = m + 1
	}
	for i, m := range materials {
		c := [3]float64{float64(m.BaseColor.X), float64(m.BaseColor.Y), float64(m.BaseColor.Z)}
		e := [3]float64{float64(m.Emissive.X), float64(m.Emissive.Y), float64(m.Emissive.Z)}
		var vm voxwrite.Material
		switch me, mc := max(e[0], e[1], e[2]), max(c[0], c[1], c[2]); {
		case me > 0:
			vm = voxwrite.Material{Kind: voxwrite.Emit}
			if me > mc {
				c = [3]float64{e[0] / me, e[1] / me, e[2] / me}
				vm.Emit = me
			} else {
				vm.Emit = me / mc
			}
		case m.Transmission > 0:
			vm = voxwrite.Material{Kind: voxwrite.Glass, Trans: float64(m.Transmission), Rough: float64(m.Roughness), IOR: float64(m.IOR)}
		case m.Metallic > 0:
			vm = voxwrite.Material{Kind: voxwrite.Metal, Metal: float64(m.Metallic), Rough: float64(m.Roughness)}
		}
		g.Swatches[i] = voxwrite.Swatch{R: scenesculpt.LinearToSRGBByte(c[0]), G: scenesculpt.LinearToSRGBByte(c[1]), B: scenesculpt.LinearToSRGBByte(c[2]), Material: vm}
	}
	return g
}

// --- Extraction, SAT intersection, Z-parity solid fill, and helpers ---

func mvxlExtractWorldTriangles(b *scenemodel.Built, keepMaterials bool) ([]mvxlTri, []scenemodel.Material, int, [3]float64, [3]float64, bool) {
	ident := math3d.Mat4Identity()
	var tris []mvxlTri
	var materials []scenemodel.Material
	primCount := 0
	var bbMin, bbMax [3]float64
	hasBounds := false

	if !keepMaterials {
		materials = append(materials, scenemodel.Material{
			Name:      "voxel_material",
			BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
			Roughness: 0.8,
			Metallic:  0.0,
		})
	}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mvxlNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			partTris := mvxlExtractIndices(&p.Mesh)
			if len(partTris) == 0 {
				continue
			}
			primCount++

			var matIdx int32
			if keepMaterials {
				matIdx = int32(len(materials))
				mat := p.Material
				if strings.TrimSpace(mat.Name) == "" {
					mat.Name = fmt.Sprintf("voxel_mat_%d", matIdx)
				}
				sceneuvsets.OnFirst(&mat)
				materials = append(materials, mat)
			}

			for _, tri := range partTris {
				p0 := p.Mesh.Positions[tri[0]]
				p1 := p.Mesh.Positions[tri[1]]
				p2 := p.Mesh.Positions[tri[2]]
				if !isIdent {
					p0 = wm.TransformPoint(p0)
					p1 = wm.TransformPoint(p1)
					p2 = wm.TransformPoint(p2)
				}
				v0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
				v1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
				v2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
				if !mvxlIsFiniteVec3(v0) || !mvxlIsFiniteVec3(v1) || !mvxlIsFiniteVec3(v2) {
					continue
				}
				mvxlIncludeBounds(v0, &bbMin, &bbMax, &hasBounds)
				mvxlIncludeBounds(v1, &bbMin, &bbMax, &hasBounds)
				mvxlIncludeBounds(v2, &bbMin, &bbMax, &hasBounds)
				tris = append(tris, mvxlTri{v0: v0, v1: v1, v2: v2, matIdx: matIdx})
			}
		}
	}

	return tris, materials, primCount, bbMin, bbMax, hasBounds
}

func mvxlExtractIndices(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		out := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				out = append(out, [3]int{i0, i1, i2})
			}
		}
		return out
	}
	out := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		out = append(out, [3]int{i, i + 1, i + 2})
	}
	return out
}

func mvxlFillSolidZParity(tris []mvxlTri, gridMat []int32, nx, ny, nz int, origin [3]float64, voxelSize float64) {
	colHits := make([][]mvxlColHit, nx*ny)
	jx := mvxlRayJitterX * voxelSize
	jy := mvxlRayJitterY * voxelSize

	for _, tri := range tris {
		tMinX := min(tri.v0[0], tri.v1[0], tri.v2[0])
		tMaxX := max(tri.v0[0], tri.v1[0], tri.v2[0])
		tMinY := min(tri.v0[1], tri.v1[1], tri.v2[1])
		tMaxY := max(tri.v0[1], tri.v1[1], tri.v2[1])

		ix0 := mvxlClampInt(int(math.Floor((tMinX-origin[0])/voxelSize-1e-4)), 0, nx-1)
		ix1 := mvxlClampInt(int(math.Floor((tMaxX-origin[0])/voxelSize+1e-4)), 0, nx-1)
		iy0 := mvxlClampInt(int(math.Floor((tMinY-origin[1])/voxelSize-1e-4)), 0, ny-1)
		iy1 := mvxlClampInt(int(math.Floor((tMaxY-origin[1])/voxelSize+1e-4)), 0, ny-1)

		// Orient triangle CCW in XY for deterministic top-left edge tie-breaking.
		a, b, c := tri.v0, tri.v1, tri.v2
		area2 := (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
		if math.Abs(area2) <= mvxlEps {
			continue
		}
		if area2 < 0 {
			b, c = c, b
			area2 = -area2
		}
		invArea2 := 1.0 / area2

		for iy := iy0; iy <= iy1; iy++ {
			ry := origin[1] + (float64(iy)+0.5)*voxelSize + jy
			rowOff := iy * nx
			for ix := ix0; ix <= ix1; ix++ {
				rx := origin[0] + (float64(ix)+0.5)*voxelSize + jx
				e0 := (b[0]-a[0])*(ry-a[1]) - (b[1]-a[1])*(rx-a[0])
				if e0 < 0 || (e0 == 0 && !mvxlIsTopLeft(a[0], a[1], b[0], b[1])) {
					continue
				}
				e1 := (c[0]-b[0])*(ry-b[1]) - (c[1]-b[1])*(rx-b[0])
				if e1 < 0 || (e1 == 0 && !mvxlIsTopLeft(b[0], b[1], c[0], c[1])) {
					continue
				}
				e2 := (a[0]-c[0])*(ry-c[1]) - (a[1]-c[1])*(rx-c[0])
				if e2 < 0 || (e2 == 0 && !mvxlIsTopLeft(c[0], c[1], a[0], a[1])) {
					continue
				}
				wA := e1 * invArea2
				wB := e2 * invArea2
				wC := e0 * invArea2
				zHit := wA*a[2] + wB*b[2] + wC*c[2]
				colIdx := rowOff + ix
				colHits[colIdx] = append(colHits[colIdx], mvxlColHit{z: zHit, matIdx: tri.matIdx})
			}
		}
	}

	planeSize := nx * ny
	for iy := range ny {
		rowOff := iy * nx
		for ix := range nx {
			hits := colHits[rowOff+ix]
			if len(hits) < 2 {
				continue
			}
			slices.SortFunc(hits, func(a, b mvxlColHit) int {
				if a.z < b.z {
					return -1
				}
				if a.z > b.z {
					return 1
				}
				if a.matIdx < b.matIdx {
					return -1
				}
				if a.matIdx > b.matIdx {
					return 1
				}
				return 0
			})
			k := 0
			for iz := range nz {
				cz := origin[2] + (float64(iz)+0.5)*voxelSize
				for k < len(hits) && hits[k].z < cz {
					k++
				}
				if k%2 == 1 {
					idx := iz*planeSize + rowOff + ix
					if gridMat[idx] < 0 {
						gridMat[idx] = hits[k-1].matIdx
					}
				}
			}
		}
	}
}

func mvxlIsTopLeft(ax, ay, bx, by float64) bool {
	return (ay == by && bx < ax) || (by < ay)
}

// mvxlTriIntersectsAABB implements the Akenine-Möller 13-axis separating-axis
// test between triangle (v0, v1, v2) and an AABB centered at center with
// half-extents half.
func mvxlTriIntersectsAABB(v0, v1, v2, center, half [3]float64) bool {
	u0 := [3]float64{v0[0] - center[0], v0[1] - center[1], v0[2] - center[2]}
	u1 := [3]float64{v1[0] - center[0], v1[1] - center[1], v1[2] - center[2]}
	u2 := [3]float64{v2[0] - center[0], v2[1] - center[1], v2[2] - center[2]}

	// 3 AABB face normals.
	for a := range 3 {
		if min(u0[a], u1[a], u2[a]) > half[a] || max(u0[a], u1[a], u2[a]) < -half[a] {
			return false
		}
	}

	e0 := [3]float64{u1[0] - u0[0], u1[1] - u0[1], u1[2] - u0[2]}
	e1 := [3]float64{u2[0] - u1[0], u2[1] - u1[1], u2[2] - u1[2]}
	e2 := [3]float64{u0[0] - u2[0], u0[1] - u2[1], u0[2] - u2[2]}

	// 9 edge x coordinate-axis cross products.
	edges := [3][3]float64{e0, e1, e2}
	for _, e := range edges {
		ax, ay, az := math.Abs(e[0]), math.Abs(e[1]), math.Abs(e[2])

		// e x (1,0,0) = (0, -e.z, e.y)
		p0 := -e[2]*u0[1] + e[1]*u0[2]
		p1 := -e[2]*u1[1] + e[1]*u1[2]
		p2 := -e[2]*u2[1] + e[1]*u2[2]
		r := half[1]*az + half[2]*ay
		if min(p0, p1, p2) > r || max(p0, p1, p2) < -r {
			return false
		}

		// e x (0,1,0) = (e.z, 0, -e.x)
		p0 = e[2]*u0[0] - e[0]*u0[2]
		p1 = e[2]*u1[0] - e[0]*u1[2]
		p2 = e[2]*u2[0] - e[0]*u2[2]
		r = half[0]*az + half[2]*ax
		if min(p0, p1, p2) > r || max(p0, p1, p2) < -r {
			return false
		}

		// e x (0,0,1) = (-e.y, e.x, 0)
		p0 = -e[1]*u0[0] + e[0]*u0[1]
		p1 = -e[1]*u1[0] + e[0]*u1[1]
		p2 = -e[1]*u2[0] + e[0]*u2[1]
		r = half[0]*ay + half[1]*ax
		if min(p0, p1, p2) > r || max(p0, p1, p2) < -r {
			return false
		}
	}

	// 1 triangle face normal.
	nx := e0[1]*e1[2] - e0[2]*e1[1]
	ny := e0[2]*e1[0] - e0[0]*e1[2]
	nz := e0[0]*e1[1] - e0[1]*e1[0]
	r := half[0]*math.Abs(nx) + half[1]*math.Abs(ny) + half[2]*math.Abs(nz)
	d := nx*u0[0] + ny*u0[1] + nz*u0[2]
	return math.Abs(d) <= r
}

// mvxlPointTriDist2 computes the squared Euclidean distance from point p to
// triangle (a, b, c) using Ericson's Voronoi-region algorithm.
func mvxlPointTriDist2(p, a, b, c [3]float64) float64 {
	ab := mvxlSub(b, a)
	ac := mvxlSub(c, a)
	ap := mvxlSub(p, a)

	d1 := mvxlDot(ab, ap)
	d2 := mvxlDot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return mvxlDist2(p, a)
	}

	bp := mvxlSub(p, b)
	d3 := mvxlDot(ab, bp)
	d4 := mvxlDot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return mvxlDist2(p, b)
	}

	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		q := [3]float64{a[0] + v*ab[0], a[1] + v*ab[1], a[2] + v*ab[2]}
		return mvxlDist2(p, q)
	}

	cp := mvxlSub(p, c)
	d5 := mvxlDot(ab, cp)
	d6 := mvxlDot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return mvxlDist2(p, c)
	}

	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		q := [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}
		return mvxlDist2(p, q)
	}

	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		q := [3]float64{b[0] + w*(c[0]-b[0]), b[1] + w*(c[1]-b[1]), b[2] + w*(c[2]-b[2])}
		return mvxlDist2(p, q)
	}

	denom := 1.0 / (va + vb + vc)
	v := vb * denom
	w := vc * denom
	q := [3]float64{
		a[0] + ab[0]*v + ac[0]*w,
		a[1] + ab[1]*v + ac[1]*w,
		a[2] + ab[2]*v + ac[2]*w,
	}
	return mvxlDist2(p, q)
}

func mvxlSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mvxlDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mvxlDist2(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func mvxlNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mvxlClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mvxlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mvxlIsFiniteVec3(v [3]float64) bool {
	return mvxlIsFinite(v[0]) && mvxlIsFinite(v[1]) && mvxlIsFinite(v[2])
}

func mvxlIncludeBounds(p [3]float64, bmin, bmax *[3]float64, has *bool) {
	if !*has {
		*bmin = p
		*bmax = p
		*has = true
		return
	}
	for a := range 3 {
		if p[a] < bmin[a] {
			bmin[a] = p[a]
		}
		if p[a] > bmax[a] {
			bmax[a] = p[a]
		}
	}
}

func mvxlCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mvxlCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mvxlCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{mvxlCleanZero64(v[0]), mvxlCleanZero64(v[1]), mvxlCleanZero64(v[2])}
}

func mvxlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".voxelize-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
