package authormeshshrinkwrap

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	msctDefaultCount       = 32
	msctDefaultSeed        = int64(1)
	msctDefaultMinDistance = 0.0
	msctDefaultMaxSlope    = 90.0
	msctDefaultAlignNormal = 0.0
	msctDefaultRandomYaw   = true
	msctDefaultScaleMin    = 0.8
	msctDefaultScaleMax    = 1.2
	msctDefaultSink        = 0.0
	msctDefaultIncludeSurf = false
	msctAttemptsMultiplier = 32
	msctEps                = 1e-12
)

// MeshScatterOptions configures ScatterMeshBuilt and ScatterMeshGLB.
type MeshScatterOptions struct {
	// Count is the target number of prop instances to place (>= 1, default 32).
	Count int
	// Seed is the deterministic PRNG seed (default 1).
	Seed int64
	// MinDistance is the Poisson-disk minimum Euclidean spacing between placed centers (>= 0, default 0).
	MinDistance float64
	// MaxSlope is the maximum allowed angle in degrees between the surface triangle normal and +Y ([0, 180], default 90).
	MaxSlope float64
	// MinY is the optional minimum world-Y elevation filter (active when HasMinY is true).
	MinY float64
	// HasMinY enables the MinY elevation filter.
	HasMinY bool
	// MaxY is the optional maximum world-Y elevation filter (active when HasMaxY is true).
	MaxY float64
	// HasMaxY enables the MaxY elevation filter.
	HasMaxY bool
	// AlignNormal blends the prop +Y axis from world +Y (0) to the surface triangle normal (1) in [0, 1] (default 0).
	AlignNormal float64
	// RandomYaw applies a uniform random rotation in [0, 360) degrees around the instance's local up axis (default true).
	RandomYaw bool
	// ScaleMin is the lower bound of uniform random scale jitter (> 0, <= ScaleMax, default 0.8).
	ScaleMin float64
	// ScaleMax is the upper bound of uniform random scale jitter (>= ScaleMin, default 1.2).
	ScaleMax float64
	// Sink offsets each instance along the surface triangle normal (negative sinks into terrain, default 0).
	Sink float64
	// IncludeSurface includes the original surface geometry in the output alongside scattered props (default false).
	IncludeSurface bool
}

// DefaultMeshScatterOptions returns the default surface-triangle prop scatter options.
func DefaultMeshScatterOptions() MeshScatterOptions {
	return MeshScatterOptions{
		Count:          msctDefaultCount,
		Seed:           msctDefaultSeed,
		MinDistance:    msctDefaultMinDistance,
		MaxSlope:       msctDefaultMaxSlope,
		AlignNormal:    msctDefaultAlignNormal,
		RandomYaw:      msctDefaultRandomYaw,
		ScaleMin:       msctDefaultScaleMin,
		ScaleMax:       msctDefaultScaleMax,
		Sink:           msctDefaultSink,
		IncludeSurface: msctDefaultIncludeSurf,
	}
}

// MeshScatterReport summarizes a ScatterMeshBuilt or ScatterMeshGLB run.
type MeshScatterReport struct {
	SurfacePath          string     `json:"surfacePath,omitempty"`
	PropPath             string     `json:"propPath,omitempty"`
	Output               string     `json:"output,omitempty"`
	SurfaceTriangles     int        `json:"surfaceTriangles"`
	PropTriangles        int        `json:"propTriangles"`
	RequestedCount       int        `json:"requestedCount"`
	PlacedCount          int        `json:"placedCount"`
	RejectedSlope        int        `json:"rejectedSlope"`
	RejectedHeight       int        `json:"rejectedHeight"`
	RejectedDistance     int        `json:"rejectedDistance"`
	TotalOutputTriangles int        `json:"totalOutputTriangles"`
	IncludeSurface       bool       `json:"includeSurface"`
	Seed                 int64      `json:"seed"`
	BoundsMin            [3]float64 `json:"boundsMin"`
	BoundsMax            [3]float64 `json:"boundsMax"`
}

func msctValidateOptions(o *MeshScatterOptions) error {
	if o.Count < 1 {
		return fmt.Errorf("meshscatter: count must be >= 1, got %d", o.Count)
	}
	if !msctIsFiniteFloat(o.MinDistance) || o.MinDistance < 0 {
		return fmt.Errorf("meshscatter: min-dist must be finite and >= 0, got %v", o.MinDistance)
	}
	if !msctIsFiniteFloat(o.MaxSlope) || o.MaxSlope < 0 || o.MaxSlope > 180 {
		return fmt.Errorf("meshscatter: max-slope must be finite and in [0, 180], got %v", o.MaxSlope)
	}
	if o.HasMinY && !msctIsFiniteFloat(o.MinY) {
		return fmt.Errorf("meshscatter: min-y must be finite, got %v", o.MinY)
	}
	if o.HasMaxY && !msctIsFiniteFloat(o.MaxY) {
		return fmt.Errorf("meshscatter: max-y must be finite, got %v", o.MaxY)
	}
	if o.HasMinY && o.HasMaxY && o.MinY > o.MaxY {
		return fmt.Errorf("meshscatter: min-y (%v) must be <= max-y (%v)", o.MinY, o.MaxY)
	}
	if !msctIsFiniteFloat(o.AlignNormal) || o.AlignNormal < 0 || o.AlignNormal > 1 {
		return fmt.Errorf("meshscatter: align-normal must be finite and in [0, 1], got %v", o.AlignNormal)
	}
	if !msctIsFiniteFloat(o.ScaleMin) || o.ScaleMin <= 0 {
		return fmt.Errorf("meshscatter: scale-min must be finite and > 0, got %v", o.ScaleMin)
	}
	if !msctIsFiniteFloat(o.ScaleMax) || o.ScaleMax < o.ScaleMin {
		return fmt.Errorf("meshscatter: scale-max (%v) must be finite and >= scale-min (%v)", o.ScaleMax, o.ScaleMin)
	}
	if !msctIsFiniteFloat(o.Sink) {
		return fmt.Errorf("meshscatter: sink must be finite, got %v", o.Sink)
	}
	return nil
}

type msctTri struct {
	v0, v1, v2 [3]float64
	normal     [3]float64
	area       float64
}

type msctPlacement struct {
	pos    [3]float64
	normal [3]float64
	yaw    float64
	scale  float64
}

type msctPartSource struct {
	part scenemodel.Part
	wm64 msctMat4
}

// msctMat4 is a row-major 4x4 float64 transformation matrix.
type msctMat4 [16]float64

type msctCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type msctSpatialGrid struct {
	invCell float64
	cells   map[msctCellKey][][3]float64
}

func msctNewSpatialGrid(cellSize float64) *msctSpatialGrid {
	return &msctSpatialGrid{
		invCell: 1.0 / cellSize,
		cells:   make(map[msctCellKey][][3]float64),
	}
}

func (g *msctSpatialGrid) cellOf(p [3]float64) msctCellKey {
	return msctCellKey{
		X: int64(math.Floor(p[0] * g.invCell)),
		Y: int64(math.Floor(p[1] * g.invCell)),
		Z: int64(math.Floor(p[2] * g.invCell)),
	}
}

func (g *msctSpatialGrid) tooClose(p [3]float64, minDistSq float64) bool {
	c := g.cellOf(p)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				pts := g.cells[msctCellKey{X: c.X + dx, Y: c.Y + dy, Z: c.Z + dz}]
				for _, q := range pts {
					ddx := p[0] - q[0]
					ddy := p[1] - q[1]
					ddz := p[2] - q[2]
					if ddx*ddx+ddy*ddy+ddz*ddz < minDistSq {
						return true
					}
				}
			}
		}
	}
	return false
}

func (g *msctSpatialGrid) insert(p [3]float64) {
	c := g.cellOf(p)
	g.cells[c] = append(g.cells[c], p)
}

// ScatterMeshBuilt scatters transformed copies of prop across the triangles of surface
// using area-weighted barycentric sampling, optional slope/elevation/Poisson-disk filtering,
// normal alignment, random yaw, scale jitter, and sink offset.
func ScatterMeshBuilt(surface, prop *scenemodel.Built, opts MeshScatterOptions) (*scenemodel.Built, MeshScatterReport, error) {
	if surface == nil {
		return nil, MeshScatterReport{}, errors.New("meshscatter: nil surface scene")
	}
	if prop == nil {
		return nil, MeshScatterReport{}, errors.New("meshscatter: nil prop scene")
	}
	if err := msctValidateOptions(&opts); err != nil {
		return nil, MeshScatterReport{}, err
	}

	surfTris, surfTriCount := msctCollectSurfaceTriangles(surface)
	if len(surfTris) == 0 {
		return nil, MeshScatterReport{}, errors.New("meshscatter: surface scene has no triangles with positive area")
	}

	propParts, propTriCount := msctCollectParts(prop)
	if len(propParts) == 0 || propTriCount == 0 {
		return nil, MeshScatterReport{}, errors.New("meshscatter: prop scene has no triangles")
	}

	// Build cumulative area table for O(log N) area-weighted triangle sampling.
	cdf := make([]float64, len(surfTris))
	totalArea := 0.0
	for i, t := range surfTris {
		totalArea += t.area
		cdf[i] = totalArea
	}

	s1 := uint64(opts.Seed)
	s2 := s1 ^ 0x9e3779b97f4a7c15
	if s2 == 0 {
		s2 = 0x517cc1b727220a95
	}
	rng := rand.New(rand.NewPCG(s1, s2))

	rep := MeshScatterReport{
		SurfaceTriangles: surfTriCount,
		PropTriangles:    propTriCount,
		RequestedCount:   opts.Count,
		IncludeSurface:   opts.IncludeSurface,
		Seed:             opts.Seed,
	}

	var grid *msctSpatialGrid
	minDistSq := opts.MinDistance * opts.MinDistance
	if opts.MinDistance > 0 {
		grid = msctNewSpatialGrid(opts.MinDistance)
	}

	placed := make([]msctPlacement, 0, opts.Count)
	maxAttempts := opts.Count * msctAttemptsMultiplier
	const slopeEps = 1e-9

	for attempt := 0; attempt < maxAttempts && len(placed) < opts.Count; attempt++ {
		rArea := rng.Float64() * totalArea
		triIdx := sort.SearchFloat64s(cdf, rArea)
		if triIdx >= len(surfTris) {
			triIdx = len(surfTris) - 1
		}
		tri := surfTris[triIdx]

		// Exact uniform barycentric sampling on the selected triangle.
		u := rng.Float64()
		v := rng.Float64()
		if u+v > 1.0 {
			u = 1.0 - u
			v = 1.0 - v
		}
		w := 1.0 - u - v
		pos := [3]float64{
			w*tri.v0[0] + u*tri.v1[0] + v*tri.v2[0],
			w*tri.v0[1] + u*tri.v1[1] + v*tri.v2[1],
			w*tri.v0[2] + u*tri.v1[2] + v*tri.v2[2],
		}

		// Filter 1: slope angle between triangle normal and +Y.
		cosTheta := msctClamp(tri.normal[1], -1.0, 1.0)
		slopeDeg := math.Acos(cosTheta) * (180.0 / math.Pi)
		if slopeDeg > opts.MaxSlope+slopeEps {
			rep.RejectedSlope++
			continue
		}

		// Filter 2: world-Y elevation band.
		if (opts.HasMinY && pos[1] < opts.MinY) || (opts.HasMaxY && pos[1] > opts.MaxY) {
			rep.RejectedHeight++
			continue
		}

		// Filter 3: Poisson-disk minimum Euclidean spacing.
		if grid != nil && grid.tooClose(pos, minDistSq) {
			rep.RejectedDistance++
			continue
		}

		if grid != nil {
			grid.insert(pos)
		}

		yaw := 0.0
		if opts.RandomYaw {
			yaw = rng.Float64() * 2.0 * math.Pi
		}
		scale := opts.ScaleMin
		if opts.ScaleMax > opts.ScaleMin {
			scale = opts.ScaleMin + rng.Float64()*(opts.ScaleMax-opts.ScaleMin)
		}
		placed = append(placed, msctPlacement{
			pos:    pos,
			normal: tri.normal,
			yaw:    yaw,
			scale:  scale,
		})
	}

	rep.PlacedCount = len(placed)

	// Precompute instance world transform matrices.
	instMats := make([]msctMat4, len(placed))
	for i, pl := range placed {
		instMats[i] = msctPlacementMatrix(pl, opts.AlignNormal, opts.Sink)
	}

	// Build output Built scene.
	root := scene3d.NewNode("root")
	outBuilt := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node),
	}

	var outMin, outMax [3]float64
	hasOutBounds := false
	nextMeshID := uint32(0)
	nextMatID := uint32(0)

	if opts.IncludeSurface {
		surfParts, _ := msctCollectParts(surface)
		if len(surfParts) > 0 {
			surfNode := scene3d.NewNode("surface")
			root.AddChild(surfNode)
			outBuilt.Objects["surface"] = surfNode

			bakedParts := make([]scenemodel.Part, 0, len(surfParts))
			lb := math3d.AABBEmpty()
			identList := []msctMat4{msctMat4Identity()}
			for _, sp := range surfParts {
				bakedMesh, bakedVC := msctBakePartInstances(sp, identList)
				for _, p := range bakedMesh.Positions {
					lb = lb.ExpandPoint(p)
					if msctIsFiniteVec3(p) {
						msctIncludeBounds([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, &outMin, &outMax, &hasOutBounds)
					}
				}
				rep.TotalOutputTriangles += msctMeshTriangles(&bakedMesh)
				bakedParts = append(bakedParts, scenemodel.Part{
					Mesh:         bakedMesh,
					MeshID:       nextMeshID,
					MaterialID:   nextMatID,
					Material:     sp.part.Material,
					VertexColors: bakedVC,
				})
				nextMeshID++
				nextMatID++
			}
			surfNode.SetLocalBounds(lb)
			outBuilt.Drawables = append(outBuilt.Drawables, &scenemodel.Drawable{
				Node:   surfNode,
				Object: "surface",
				Parts:  bakedParts,
			})
		}
	}

	if len(instMats) > 0 {
		propNode := scene3d.NewNode("scattered_props")
		root.AddChild(propNode)
		outBuilt.Objects["scattered_props"] = propNode

		bakedParts := make([]scenemodel.Part, 0, len(propParts))
		lb := math3d.AABBEmpty()
		for _, pp := range propParts {
			bakedMesh, bakedVC := msctBakePartInstances(pp, instMats)
			for _, p := range bakedMesh.Positions {
				lb = lb.ExpandPoint(p)
				if msctIsFiniteVec3(p) {
					msctIncludeBounds([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, &outMin, &outMax, &hasOutBounds)
				}
			}
			rep.TotalOutputTriangles += msctMeshTriangles(&bakedMesh)
			bakedParts = append(bakedParts, scenemodel.Part{
				Mesh:         bakedMesh,
				MeshID:       nextMeshID,
				MaterialID:   nextMatID,
				Material:     pp.part.Material,
				VertexColors: bakedVC,
			})
			nextMeshID++
			nextMatID++
		}
		propNode.SetLocalBounds(lb)
		outBuilt.Drawables = append(outBuilt.Drawables, &scenemodel.Drawable{
			Node:   propNode,
			Object: "scattered_props",
			Parts:  bakedParts,
		})
	}

	outBuilt.Meshes = int(nextMeshID)
	outBuilt.Materials = int(nextMatID)

	if hasOutBounds {
		rep.BoundsMin = msctCleanVec3_64(outMin)
		rep.BoundsMax = msctCleanVec3_64(outMax)
	}

	return outBuilt, rep, nil
}

// ScatterMeshGLB loads surfacePath and propPath, scatters prop instances across
// surface triangles according to opts, and writes the resulting GLB atomically to outPath.
func ScatterMeshGLB(surfacePath, propPath, outPath string, opts MeshScatterOptions) (MeshScatterReport, error) {
	if strings.TrimSpace(surfacePath) == "" {
		return MeshScatterReport{}, errors.New("meshscatter: surface path is required")
	}
	if strings.TrimSpace(propPath) == "" {
		return MeshScatterReport{}, errors.New("meshscatter: prop path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshScatterReport{}, errors.New("meshscatter: output path is required")
	}
	if err := msctValidateOptions(&opts); err != nil {
		return MeshScatterReport{}, err
	}

	surfSc, err := msctLoadGLB(surfacePath)
	if err != nil {
		return MeshScatterReport{}, err
	}
	propSc, err := msctLoadGLB(propPath)
	if err != nil {
		return MeshScatterReport{}, err
	}

	outBuilt, rep, err := ScatterMeshBuilt(surfSc.Built, propSc.Built, opts)
	if err != nil {
		return MeshScatterReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(outBuilt, nil)
	if err != nil {
		return MeshScatterReport{}, fmt.Errorf("meshscatter: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshScatterReport{}, fmt.Errorf("meshscatter: mkdir: %w", err)
	}
	if err := msctWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshScatterReport{}, fmt.Errorf("meshscatter: write %s: %w", outPath, err)
	}

	rep.SurfacePath = surfacePath
	rep.PropPath = propPath
	rep.Output = outPath
	return rep, nil
}

// --- Geometry extraction and baking ---

func msctCollectSurfaceTriangles(b *scenemodel.Built) ([]msctTri, int) {
	ident := math3d.Mat4Identity()
	tris := make([]msctTri, 0)
	totalTris := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !msctNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			idxTris := msctExtractTriangles(m)
			totalTris += len(idxTris)
			for _, it := range idxTris {
				p0 := m.Positions[it[0]]
				p1 := m.Positions[it[1]]
				p2 := m.Positions[it[2]]
				if !isIdent {
					p0 = wm.TransformPoint(p0)
					p1 = wm.TransformPoint(p1)
					p2 = wm.TransformPoint(p2)
				}
				v0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
				v1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
				v2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
				nrm, area := msctTriangleNormalArea(v0, v1, v2)
				if area <= msctEps {
					continue
				}
				tris = append(tris, msctTri{
					v0:     v0,
					v1:     v1,
					v2:     v2,
					normal: nrm,
					area:   area,
				})
			}
		}
	}
	return tris, totalTris
}

func msctCollectParts(b *scenemodel.Built) ([]msctPartSource, int) {
	ident := math3d.Mat4Identity()
	parts := make([]msctPartSource, 0)
	totalTris := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !msctNodeVisible(d.Node) {
			continue
		}
		wm64 := msctMat4Identity()
		if d.Node != nil {
			wm := d.Node.WorldMatrix()
			if wm != ident {
				wm64 = msctMat4FromMath3d(wm)
			}
		}
		for pi := range d.Parts {
			p := d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			tris := msctMeshTriangles(&p.Mesh)
			if tris == 0 {
				continue
			}
			totalTris += tris
			parts = append(parts, msctPartSource{
				part: p,
				wm64: wm64,
			})
		}
	}
	return parts, totalTris
}

func msctBakePartInstances(srcPart msctPartSource, instances []msctMat4) (render3d.Mesh, []math3d.Vec4) {
	src := srcPart.part.Mesh
	srcVC := srcPart.part.VertexColors
	origV := len(src.Positions)
	instCount := len(instances)

	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, origV*instCount),
	}
	if len(src.Normals) == origV {
		out.Normals = make([]math3d.Vec3, 0, origV*instCount)
	}
	if len(src.UVs) == origV {
		out.UVs = make([]math3d.Vec2, 0, origV*instCount)
	}
	if len(src.UV2s) == origV {
		out.UV2s = make([]math3d.Vec2, 0, origV*instCount)
	}
	if len(src.Colors) == origV {
		out.Colors = make([]core.Color, 0, origV*instCount)
	}
	if len(src.LinearColors) == origV {
		out.LinearColors = make([]math3d.Vec4, 0, origV*instCount)
	}
	if len(src.Tangents) == origV {
		out.Tangents = make([]math3d.Vec4, 0, origV*instCount)
	}
	if len(src.Indices) > 0 {
		out.Indices = make([]uint32, 0, len(src.Indices)*instCount)
	}
	var outVC []math3d.Vec4
	if len(srcVC) == origV {
		outVC = make([]math3d.Vec4, 0, origV*instCount)
	}

	for ci, instMat := range instances {
		mat := msctMat4Mul(instMat, srcPart.wm64)

		// Extract upper 3x3 for cofactor (inverse-transpose) normal transform and tangent rotation.
		a00, a01, a02 := mat[0], mat[1], mat[2]
		a10, a11, a12 := mat[4], mat[5], mat[6]
		a20, a21, a22 := mat[8], mat[9], mat[10]

		c00 := a11*a22 - a12*a21
		c01 := -(a10*a22 - a12*a20)
		c02 := a10*a21 - a11*a20
		c10 := -(a01*a22 - a02*a21)
		c11 := a00*a22 - a02*a20
		c12 := -(a00*a21 - a01*a20)
		c20 := a01*a12 - a02*a11
		c21 := -(a00*a12 - a02*a10)
		c22 := a00*a11 - a01*a10

		det := a00*c00 + a01*c01 + a02*c02
		nSign := 1.0
		if det < 0 {
			nSign = -1.0
		}
		useCofactor := math.Abs(det) > 1e-18

		for _, pos := range src.Positions {
			out.Positions = append(out.Positions, msctTransformPoint(mat, pos))
		}

		if len(src.Normals) == origV {
			for _, n := range src.Normals {
				nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
				var rx, ry, rz float64
				if useCofactor {
					rx = nSign * (c00*nx + c01*ny + c02*nz)
					ry = nSign * (c10*nx + c11*ny + c12*nz)
					rz = nSign * (c20*nx + c21*ny + c22*nz)
				} else {
					rx = a00*nx + a01*ny + a02*nz
					ry = a10*nx + a11*ny + a12*nz
					rz = a20*nx + a21*ny + a22*nz
				}
				l := math.Sqrt(rx*rx + ry*ry + rz*rz)
				if l > msctEps {
					inv := 1.0 / l
					out.Normals = append(out.Normals, math3d.Vec3{
						X: msctCleanZero32(float32(rx * inv)),
						Y: msctCleanZero32(float32(ry * inv)),
						Z: msctCleanZero32(float32(rz * inv)),
					})
				} else {
					out.Normals = append(out.Normals, n)
				}
			}
		}

		if len(src.Tangents) == origV {
			for _, tg := range src.Tangents {
				tx, ty, tz := float64(tg.X), float64(tg.Y), float64(tg.Z)
				rx := a00*tx + a01*ty + a02*tz
				ry := a10*tx + a11*ty + a12*tz
				rz := a20*tx + a21*ty + a22*tz
				w := tg.W
				if det < 0 {
					w = -w
				}
				l := math.Sqrt(rx*rx + ry*ry + rz*rz)
				if l > msctEps {
					inv := 1.0 / l
					out.Tangents = append(out.Tangents, math3d.Vec4{
						X: msctCleanZero32(float32(rx * inv)),
						Y: msctCleanZero32(float32(ry * inv)),
						Z: msctCleanZero32(float32(rz * inv)),
						W: w,
					})
				} else {
					out.Tangents = append(out.Tangents, math3d.Vec4{X: tg.X, Y: tg.Y, Z: tg.Z, W: w})
				}
			}
		}

		if len(src.UVs) == origV {
			out.UVs = append(out.UVs, src.UVs...)
		}
		if len(src.UV2s) == origV {
			out.UV2s = append(out.UV2s, src.UV2s...)
		}
		if len(src.Colors) == origV {
			out.Colors = append(out.Colors, src.Colors...)
		}
		if len(src.LinearColors) == origV {
			out.LinearColors = append(out.LinearColors, src.LinearColors...)
		}
		if len(srcVC) == origV {
			outVC = append(outVC, srcVC...)
		}

		if len(src.Indices) > 0 {
			base := uint32(ci * origV)
			if det < 0 {
				for ti := 0; ti+2 < len(src.Indices); ti += 3 {
					out.Indices = append(out.Indices,
						src.Indices[ti]+base,
						src.Indices[ti+2]+base,
						src.Indices[ti+1]+base,
					)
				}
			} else {
				for _, idx := range src.Indices {
					out.Indices = append(out.Indices, idx+base)
				}
			}
		}
	}

	return out, outVC
}

// --- Transform math ---

func msctPlacementMatrix(pl msctPlacement, alignNormal, sink float64) msctMat4 {
	// Blend prop +Y axis from world +Y toward surface normal via spherical interpolation.
	localUp := msctSlerpUpToNormal(pl.normal, alignNormal)
	rotAlign := msctRotFromUpToDir(localUp)
	rotYaw := msctMat4RotY(pl.yaw)
	rot := msctMat4Mul(rotAlign, rotYaw)
	sc := msctMat4Scale(pl.scale)

	tx := pl.pos[0] + pl.normal[0]*sink
	ty := pl.pos[1] + pl.normal[1]*sink
	tz := pl.pos[2] + pl.normal[2]*sink
	tr := msctMat4Translate(tx, ty, tz)

	return msctMat4Mul(tr, msctMat4Mul(rot, sc))
}

func msctSlerpUpToNormal(normal [3]float64, t float64) [3]float64 {
	if t <= 0 {
		return [3]float64{0, 1, 0}
	}
	if t >= 1 {
		return normal
	}
	dot := msctClamp(normal[1], -1.0, 1.0)
	if dot > 1.0-1e-9 {
		return [3]float64{0, 1, 0}
	}
	if dot < -1.0+1e-9 {
		angle := t * math.Pi
		return [3]float64{0, math.Cos(angle), math.Sin(angle)}
	}
	omega := math.Acos(dot)
	sinO := math.Sin(omega)
	w0 := math.Sin((1.0-t)*omega) / sinO
	w1 := math.Sin(t*omega) / sinO
	rx := w1 * normal[0]
	ry := w0 + w1*normal[1]
	rz := w1 * normal[2]
	l := math.Sqrt(rx*rx + ry*ry + rz*rz)
	if l <= msctEps {
		return [3]float64{0, 1, 0}
	}
	inv := 1.0 / l
	return [3]float64{rx * inv, ry * inv, rz * inv}
}

func msctRotFromUpToDir(dir [3]float64) msctMat4 {
	dot := msctClamp(dir[1], -1.0, 1.0)
	if dot > 1.0-1e-9 {
		return msctMat4Identity()
	}
	if dot < -1.0+1e-9 {
		// 180-degree rotation around +X.
		return msctMat4{
			1, 0, 0, 0,
			0, -1, 0, 0,
			0, 0, -1, 0,
			0, 0, 0, 1,
		}
	}
	// Axis k = normalize((0,1,0) x dir) = normalize((dir.z, 0, -dir.x)).
	kx, kz := dir[2], -dir[0]
	kl := math.Sqrt(kx*kx + kz*kz)
	if kl <= msctEps {
		return msctMat4Identity()
	}
	kx /= kl
	kz /= kl

	c := dot
	s := math.Sqrt(max(0.0, 1.0-c*c))
	omc := 1.0 - c

	return msctMat4{
		c + kx*kx*omc, -kz * s, kx * kz * omc, 0,
		kz * s, c, -kx * s, 0,
		kz * kx * omc, kx * s, c + kz*kz*omc, 0,
		0, 0, 0, 1,
	}
}

func msctMat4Identity() msctMat4 {
	return msctMat4{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func msctMat4FromMath3d(m math3d.Mat4) msctMat4 {
	var out msctMat4
	for r := range 4 {
		for c := range 4 {
			out[r*4+c] = float64(m.At(r, c))
		}
	}
	return out
}

func msctMat4Mul(a, b msctMat4) msctMat4 {
	var out msctMat4
	for r := range 4 {
		for c := range 4 {
			out[r*4+c] = a[r*4+0]*b[0*4+c] +
				a[r*4+1]*b[1*4+c] +
				a[r*4+2]*b[2*4+c] +
				a[r*4+3]*b[3*4+c]
		}
	}
	return out
}

func msctMat4Translate(tx, ty, tz float64) msctMat4 {
	return msctMat4{
		1, 0, 0, tx,
		0, 1, 0, ty,
		0, 0, 1, tz,
		0, 0, 0, 1,
	}
}

func msctMat4Scale(s float64) msctMat4 {
	return msctMat4{
		s, 0, 0, 0,
		0, s, 0, 0,
		0, 0, s, 0,
		0, 0, 0, 1,
	}
}

func msctMat4RotY(rad float64) msctMat4 {
	c := math.Cos(rad)
	s := math.Sin(rad)
	return msctMat4{
		c, 0, s, 0,
		0, 1, 0, 0,
		-s, 0, c, 0,
		0, 0, 0, 1,
	}
}

func msctTransformPoint(m msctMat4, p math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
	return math3d.Vec3{
		X: msctCleanZero32(float32(m[0]*x + m[1]*y + m[2]*z + m[3])),
		Y: msctCleanZero32(float32(m[4]*x + m[5]*y + m[6]*z + m[7])),
		Z: msctCleanZero32(float32(m[8]*x + m[9]*y + m[10]*z + m[11])),
	}
}

func msctTriangleNormalArea(v0, v1, v2 [3]float64) ([3]float64, float64) {
	e1 := [3]float64{v1[0] - v0[0], v1[1] - v0[1], v1[2] - v0[2]}
	e2 := [3]float64{v2[0] - v0[0], v2[1] - v0[1], v2[2] - v0[2]}
	cx := e1[1]*e2[2] - e1[2]*e2[1]
	cy := e1[2]*e2[0] - e1[0]*e2[2]
	cz := e1[0]*e2[1] - e1[1]*e2[0]
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= msctEps {
		return [3]float64{0, 1, 0}, 0
	}
	inv := 1.0 / l
	return [3]float64{cx * inv, cy * inv, cz * inv}, 0.5 * l
}

func msctExtractTriangles(m *render3d.Mesh) [][3]int {
	nv := len(m.Positions)
	if len(m.Indices) >= 3 {
		out := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= nv || i1 >= nv || i2 >= nv {
				continue
			}
			out = append(out, [3]int{i0, i1, i2})
		}
		return out
	}
	out := make([][3]int, 0, nv/3)
	for i := 0; i+2 < nv; i += 3 {
		out = append(out, [3]int{i, i + 1, i + 2})
	}
	return out
}

func msctMeshTriangles(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func msctNodeVisible(n *scene3d.Node) bool {
	return n.EffectiveVisible() && n.EffectiveEnabled()
}

func msctLoadGLB(path string) (*sceneclothedit1.Scene, error) {
	absIn, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("meshscatter: resolve %s: %w", path, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return nil, fmt.Errorf("meshscatter: %w", err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return nil, fmt.Errorf("meshscatter: load %s: %w", path, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, fmt.Errorf("meshscatter: load %s: %s", path, d.Message)
			}
		}
		return nil, fmt.Errorf("meshscatter: load %s: empty scene", path)
	}
	return sc, nil
}

func msctWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshscatter-*.tmp")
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

func msctClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msctIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msctIsFiniteVec3(v math3d.Vec3) bool {
	return msctIsFiniteFloat(float64(v.X)) &&
		msctIsFiniteFloat(float64(v.Y)) &&
		msctIsFiniteFloat(float64(v.Z))
}

func msctIncludeBounds(p [3]float64, minB, maxB *[3]float64, has *bool) {
	if !*has {
		*minB = p
		*maxB = p
		*has = true
		return
	}
	for k := range 3 {
		if p[k] < minB[k] {
			minB[k] = p[k]
		}
		if p[k] > maxB[k] {
			maxB[k] = p[k]
		}
	}
}

func msctCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func msctCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func msctCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{msctCleanZero64(v[0]), msctCleanZero64(v[1]), msctCleanZero64(v[2])}
}
