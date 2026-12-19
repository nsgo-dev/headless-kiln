package authorbuild

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultExplodeFactor is the default explosion distance multiplier.
	DefaultExplodeFactor = 0.5
	// DefaultExplodeWeldTol is the default spatial weld tolerance in metres for island detection.
	DefaultExplodeWeldTol = 1e-5

	mexpMinDirLen   = 1e-6
	mexpGoldenAngle = math.Pi * (4.0 - 2.0*math.Phi) // pi * (3 - sqrt(5))
)

// ExplodeAxis selects the direction mode used to displace separated mesh parts.
type ExplodeAxis string

const (
	// ExplodeAxisRadial displaces each part outward from the global bounding-box center.
	ExplodeAxisRadial ExplodeAxis = "radial"
	// ExplodeAxisX displaces parts along the world X axis relative to the global center.
	ExplodeAxisX ExplodeAxis = "x"
	// ExplodeAxisY displaces parts along the world Y axis relative to the global center.
	ExplodeAxisY ExplodeAxis = "y"
	// ExplodeAxisZ displaces parts along the world Z axis relative to the global center.
	ExplodeAxisZ ExplodeAxis = "z"
)

// ParseExplodeAxis parses a radial|x|y|z explode axis string.
func ParseExplodeAxis(s string) (ExplodeAxis, error) {
	switch ExplodeAxis(strings.ToLower(strings.TrimSpace(s))) {
	case ExplodeAxisRadial:
		return ExplodeAxisRadial, nil
	case ExplodeAxisX:
		return ExplodeAxisX, nil
	case ExplodeAxisY:
		return ExplodeAxisY, nil
	case ExplodeAxisZ:
		return ExplodeAxisZ, nil
	default:
		return "", fmt.Errorf("explode: axis %q must be radial, x, y or z", s)
	}
}

// ExplodeBy selects how distinct mesh parts are partitioned before explosion.
type ExplodeBy string

const (
	// ExplodeByIslands partitions by connected triangle islands using position-welded vertex adjacency.
	ExplodeByIslands ExplodeBy = "islands"
	// ExplodeByPrimitives treats each mesh primitive / material slot as a separate part.
	ExplodeByPrimitives ExplodeBy = "primitives"
)

// ParseExplodeBy parses an islands|primitives partition mode string.
func ParseExplodeBy(s string) (ExplodeBy, error) {
	switch ExplodeBy(strings.ToLower(strings.TrimSpace(s))) {
	case ExplodeByIslands:
		return ExplodeByIslands, nil
	case ExplodeByPrimitives:
		return ExplodeByPrimitives, nil
	default:
		return "", fmt.Errorf("explode: by %q must be islands or primitives", s)
	}
}

// ExplodeOptions configures ExplodeMeshBuilt and ExplodeMeshGLB.
type ExplodeOptions struct {
	// Factor scales each part's displacement (>= 0, default 0.5).
	Factor float64
	// Axis selects radial, x, y, or z displacement (default radial).
	Axis ExplodeAxis
	// By selects islands or primitives partitioning (default islands).
	By ExplodeBy
	// WeldTol is the spatial weld tolerance in metres for island adjacency (> 0, default 1e-5).
	WeldTol float64
	// Uniform displaces every part by a uniform magnitude (factor * globalDiag * 0.5) instead of scaling by distance from center.
	Uniform bool
	// MinShift overrides the minimum radial/tie-break base distance in metres (0 defaults to 0.25 * globalDiag).
	MinShift float64
}

// DefaultExplodeOptions returns the default mesh part explosion options.
func DefaultExplodeOptions() ExplodeOptions {
	return ExplodeOptions{
		Factor:  DefaultExplodeFactor,
		Axis:    ExplodeAxisRadial,
		By:      ExplodeByIslands,
		WeldTol: DefaultExplodeWeldTol,
		Uniform: false,
	}
}

// ExplodePartReport summarizes one displaced mesh part.
type ExplodePartReport struct {
	Index        int        `json:"index"`
	Name         string     `json:"name,omitempty"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Centroid     [3]float64 `json:"centroid"`
	Displacement [3]float64 `json:"displacement"`
	Distance     float64    `json:"distance"`
}

// ExplodeReport summarizes an ExplodeMeshBuilt or ExplodeMeshGLB run.
type ExplodeReport struct {
	Input           string              `json:"input,omitempty"`
	Output          string              `json:"output,omitempty"`
	Axis            ExplodeAxis         `json:"axis"`
	By              ExplodeBy           `json:"by"`
	Factor          float64             `json:"factor"`
	Uniform         bool                `json:"uniform"`
	WeldTol         float64             `json:"weldTol"`
	PartCount       int                 `json:"partCount"`
	TotalVertices   int                 `json:"totalVertices"`
	TotalTriangles  int                 `json:"totalTriangles"`
	GlobalCenter    [3]float64          `json:"globalCenter"`
	GlobalDiagonal  float64             `json:"globalDiagonal"`
	BoundsBefore    [2][3]float64       `json:"boundsBefore"`
	BoundsAfter     [2][3]float64       `json:"boundsAfter"`
	MaxDisplacement float64             `json:"maxDisplacement"`
	Parts           []ExplodePartReport `json:"parts"`
}

func mexpNormalizeOptions(o *ExplodeOptions) error {
	if math.IsNaN(o.Factor) || math.IsInf(o.Factor, 0) || o.Factor < 0 {
		return fmt.Errorf("explode: factor must be >= 0, got %v", o.Factor)
	}
	if strings.TrimSpace(string(o.Axis)) == "" {
		o.Axis = ExplodeAxisRadial
	} else {
		ax, err := ParseExplodeAxis(string(o.Axis))
		if err != nil {
			return err
		}
		o.Axis = ax
	}
	if strings.TrimSpace(string(o.By)) == "" {
		o.By = ExplodeByIslands
	} else {
		by, err := ParseExplodeBy(string(o.By))
		if err != nil {
			return err
		}
		o.By = by
	}
	if math.IsNaN(o.WeldTol) || math.IsInf(o.WeldTol, 0) || o.WeldTol < 0 {
		return fmt.Errorf("explode: weld-tol must be > 0, got %v", o.WeldTol)
	}
	if o.WeldTol == 0 {
		o.WeldTol = DefaultExplodeWeldTol
	}
	if math.IsNaN(o.MinShift) || math.IsInf(o.MinShift, 0) || o.MinShift < 0 {
		return fmt.Errorf("explode: min-shift must be >= 0, got %v", o.MinShift)
	}
	return nil
}

type mexpPrimRef struct {
	drawable   *scenemodel.Drawable
	part       *scenemodel.Part
	name       string
	hasWM      bool
	wm         math3d.Mat4
	invWM      math3d.Mat4
	hasInvWM   bool
	vertOffset int
	worldPos   [][3]float64
	triCount   int
}

type mexpCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mexpDSU struct {
	parent []int
	rank   []uint8
}

func mexpNewDSU(n int) *mexpDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &mexpDSU{parent: p, rank: make([]uint8, n)}
}

func (d *mexpDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *mexpDSU) Union(a, b int) {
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

type mexpPartAccum struct {
	name      string
	vertices  int
	triangles int
	hasBounds bool
	bMin      [3]float64
	bMax      [3]float64
	centroid  [3]float64
	disp      [3]float64
	dist      float64
}

// ExplodeMeshBuilt separates mesh parts in b in place for exploded-view AO/normal baking
// and mechanical assembly inspection while preserving all vertex attributes, materials,
// skinning weights/joints, and triangle winding.
func ExplodeMeshBuilt(b *scenemodel.Built, opts ExplodeOptions) (ExplodeReport, error) {
	if b == nil {
		return ExplodeReport{}, errors.New("explode: nil built scene")
	}
	if err := mexpNormalizeOptions(&opts); err != nil {
		return ExplodeReport{}, err
	}

	rep := ExplodeReport{
		Axis:    opts.Axis,
		By:      opts.By,
		Factor:  opts.Factor,
		Uniform: opts.Uniform,
		WeldTol: opts.WeldTol,
		Parts:   []ExplodePartReport{},
	}

	ident := math3d.Mat4Identity()
	prims := make([]mexpPrimRef, 0)
	totalVerts := 0
	totalTris := 0
	var gMin, gMax [3]float64
	hasGlobal := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm, invWM math3d.Mat4
		hasWM := false
		hasInvWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
				if inv, ok := m.Inverse(); ok {
					invWM = inv
					hasInvWM = true
				}
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			wpos := make([][3]float64, n)
			for i, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wpos[i] = v
				if mexpIsFiniteVec3(wp) {
					mexpIncludeBounds(v, &gMin, &gMax, &hasGlobal)
				}
			}
			tc := mexpTriCount(&p.Mesh)
			name := p.Material.Name
			if name == "" {
				name = d.Object
			}
			prims = append(prims, mexpPrimRef{
				drawable:   d,
				part:       p,
				name:       name,
				hasWM:      hasWM,
				wm:         wm,
				invWM:      invWM,
				hasInvWM:   hasInvWM,
				vertOffset: totalVerts,
				worldPos:   wpos,
				triCount:   tc,
			})
			totalVerts += n
			totalTris += tc
		}
	}

	rep.TotalVertices = totalVerts
	rep.TotalTriangles = totalTris
	if !hasGlobal || len(prims) == 0 {
		return rep, nil
	}

	gCenter, gDiag := mexpBoundsCenterDiag(gMin, gMax)
	rep.GlobalCenter = gCenter
	rep.GlobalDiagonal = gDiag
	rep.BoundsBefore = [2][3]float64{gMin, gMax}

	var vertPartID []int
	var parts []mexpPartAccum
	if opts.By == ExplodeByPrimitives {
		vertPartID, parts = mexpBuildPrimitives(prims, totalVerts)
	} else {
		vertPartID, parts = mexpBuildIslands(prims, totalVerts, opts.WeldTol)
	}

	minShift := opts.MinShift
	if minShift == 0 {
		minShift = 0.25 * gDiag
	}

	partCount := len(parts)
	rep.PartCount = partCount
	rep.Parts = make([]ExplodePartReport, partCount)
	maxDisp := 0.0

	for i := range parts {
		pa := &parts[i]
		if pa.hasBounds {
			pa.centroid, _ = mexpBoundsCenterDiag(pa.bMin, pa.bMax)
		} else {
			pa.centroid = gCenter
		}
		if partCount > 1 && opts.Factor > 0 {
			pa.disp = mexpComputeDisplacement(i, partCount, pa.centroid, gCenter, gDiag, minShift, opts)
			pa.dist = math.Sqrt(pa.disp[0]*pa.disp[0] + pa.disp[1]*pa.disp[1] + pa.disp[2]*pa.disp[2])
		}
		if pa.dist > maxDisp {
			maxDisp = pa.dist
		}
		rep.Parts[i] = ExplodePartReport{
			Index:        i,
			Name:         pa.name,
			Vertices:     pa.vertices,
			Triangles:    pa.triangles,
			Centroid:     pa.centroid,
			Displacement: pa.disp,
			Distance:     pa.dist,
		}
	}
	rep.MaxDisplacement = maxDisp

	// Translate vertices in place and compute global bounds after explosion.
	var afterMin, afterMax [3]float64
	hasAfter := false
	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh
		uniformPrimPart := -1
		allSamePart := true

		for i := range m.Positions {
			gv := pr.vertOffset + i
			pid := vertPartID[gv]
			if i == 0 {
				uniformPrimPart = pid
			} else if pid != uniformPrimPart {
				allSamePart = false
			}
			var disp [3]float64
			if pid >= 0 && pid < partCount {
				disp = parts[pid].disp
			}
			if disp[0] != 0 || disp[1] != 0 || disp[2] != 0 {
				if pr.hasWM && pr.hasInvWM {
					newWorld := math3d.Vec3{
						X: float32(pr.worldPos[i][0] + disp[0]),
						Y: float32(pr.worldPos[i][1] + disp[1]),
						Z: float32(pr.worldPos[i][2] + disp[2]),
					}
					lp := pr.invWM.TransformPoint(newWorld)
					m.Positions[i] = math3d.Vec3{
						X: mexpCleanZero(lp.X),
						Y: mexpCleanZero(lp.Y),
						Z: mexpCleanZero(lp.Z),
					}
				} else {
					m.Positions[i] = math3d.Vec3{
						X: mexpCleanZero(float32(float64(m.Positions[i].X) + disp[0])),
						Y: mexpCleanZero(float32(float64(m.Positions[i].Y) + disp[1])),
						Z: mexpCleanZero(float32(float64(m.Positions[i].Z) + disp[2])),
					}
				}
			}
			wp := m.Positions[i]
			if pr.hasWM {
				wp = pr.wm.TransformPoint(wp)
			}
			if mexpIsFiniteVec3(wp) {
				mexpIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfter)
			}
		}

		// Keep LOD meshes synchronized when the whole primitive shares one part displacement.
		if allSamePart && uniformPrimPart >= 0 && uniformPrimPart < partCount {
			disp := parts[uniformPrimPart].disp
			if disp[0] != 0 || disp[1] != 0 || disp[2] != 0 {
				for li := range pr.part.LODs {
					lod := &pr.part.LODs[li]
					for i, pos := range lod.Mesh.Positions {
						if pr.hasWM && pr.hasInvWM {
							wp := pr.wm.TransformPoint(pos)
							newWorld := math3d.Vec3{
								X: float32(float64(wp.X) + disp[0]),
								Y: float32(float64(wp.Y) + disp[1]),
								Z: float32(float64(wp.Z) + disp[2]),
							}
							lp := pr.invWM.TransformPoint(newWorld)
							lod.Mesh.Positions[i] = math3d.Vec3{
								X: mexpCleanZero(lp.X),
								Y: mexpCleanZero(lp.Y),
								Z: mexpCleanZero(lp.Z),
							}
						} else {
							lod.Mesh.Positions[i] = math3d.Vec3{
								X: mexpCleanZero(float32(float64(pos.X) + disp[0])),
								Y: mexpCleanZero(float32(float64(pos.Y) + disp[1])),
								Z: mexpCleanZero(float32(float64(pos.Z) + disp[2])),
							}
						}
					}
				}
			}
		}
	}

	if hasAfter {
		rep.BoundsAfter = [2][3]float64{afterMin, afterMax}
	} else {
		rep.BoundsAfter = rep.BoundsBefore
	}
	return rep, nil
}

// ExplodeMeshGLB loads inPath, separates mesh parts according to opts, and writes
// the resulting deterministic GLB atomically to outPath.
func ExplodeMeshGLB(inPath, outPath string, opts ExplodeOptions) (ExplodeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return ExplodeReport{}, errors.New("explode: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return ExplodeReport{}, errors.New("explode: output path is required")
	}
	if err := mexpNormalizeOptions(&opts); err != nil {
		return ExplodeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return ExplodeReport{}, fmt.Errorf("explode: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return ExplodeReport{}, fmt.Errorf("explode: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return ExplodeReport{}, fmt.Errorf("explode: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return ExplodeReport{}, fmt.Errorf("explode: load %s: %s", inPath, d.Message)
			}
		}
		return ExplodeReport{}, fmt.Errorf("explode: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := ExplodeMeshBuilt(sc.Built, opts)
	if err != nil {
		return ExplodeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return ExplodeReport{}, fmt.Errorf("explode: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return ExplodeReport{}, fmt.Errorf("explode: mkdir: %w", err)
	}
	if err := mexpWriteFileAtomic(outPath, glbBytes); err != nil {
		return ExplodeReport{}, fmt.Errorf("explode: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mexpBuildPrimitives(prims []mexpPrimRef, totalVerts int) ([]int, []mexpPartAccum) {
	vertPartID := make([]int, totalVerts)
	parts := make([]mexpPartAccum, len(prims))
	for pi := range prims {
		pr := &prims[pi]
		pa := &parts[pi]
		pa.name = pr.name
		pa.vertices = len(pr.worldPos)
		pa.triangles = pr.triCount
		for i, wp := range pr.worldPos {
			vertPartID[pr.vertOffset+i] = pi
			if mexpIsFiniteVec3(math3d.Vec3{X: float32(wp[0]), Y: float32(wp[1]), Z: float32(wp[2])}) {
				mexpIncludeBounds(wp, &pa.bMin, &pa.bMax, &pa.hasBounds)
			}
		}
	}
	return vertPartID, parts
}

func mexpBuildIslands(prims []mexpPrimRef, totalVerts int, weldTol float64) ([]int, []mexpPartAccum) {
	dsu := mexpNewDSU(totalVerts)
	allPos := make([][3]float64, totalVerts)

	// Spatial hash grid to weld coincident vertices across seams and primitives within weldTol.
	invCell := 1.0 / weldTol
	tolSq := weldTol * weldTol
	grid := make(map[mexpCellKey][]int, totalVerts)

	for pi := range prims {
		pr := &prims[pi]
		for i, wp := range pr.worldPos {
			gv := pr.vertOffset + i
			allPos[gv] = wp
			if math.IsNaN(wp[0]) || math.IsInf(wp[0], 0) ||
				math.IsNaN(wp[1]) || math.IsInf(wp[1], 0) ||
				math.IsNaN(wp[2]) || math.IsInf(wp[2], 0) {
				continue
			}
			cell := mexpCellOf(wp, invCell)
			matched := false
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						nb := mexpCellKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
						for _, repGV := range grid[nb] {
							if mexpDistSq3(wp, allPos[repGV]) <= tolSq {
								dsu.Union(gv, repGV)
								matched = true
							}
						}
					}
				}
			}
			if !matched {
				grid[cell] = append(grid[cell], gv)
			}
		}
	}

	// Union triangle vertices into connected islands.
	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh
		n := len(m.Positions)
		for t := range pr.triCount {
			i0, i1, i2 := mexpTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				continue
			}
			g0 := pr.vertOffset + int(i0)
			g1 := pr.vertOffset + int(i1)
			g2 := pr.vertOffset + int(i2)
			dsu.Union(g0, g1)
			dsu.Union(g1, g2)
		}
	}

	// Assign deterministic sequential island IDs in first-encounter triangle order.
	rootToID := make(map[int]int)
	parts := make([]mexpPartAccum, 0)
	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh
		n := len(m.Positions)
		for t := range pr.triCount {
			i0, i1, i2 := mexpTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				continue
			}
			r := dsu.Find(pr.vertOffset + int(i0))
			id, ok := rootToID[r]
			if !ok {
				id = len(parts)
				rootToID[r] = id
				parts = append(parts, mexpPartAccum{
					name: fmt.Sprintf("island_%d", id),
				})
			}
			parts[id].triangles++
		}
	}

	// Map vertices to their island and accumulate bounds/counts.
	vertPartID := make([]int, totalVerts)
	for i := range vertPartID {
		vertPartID[i] = -1
	}
	for pi := range prims {
		pr := &prims[pi]
		for i, wp := range pr.worldPos {
			gv := pr.vertOffset + i
			r := dsu.Find(gv)
			id, ok := rootToID[r]
			if !ok {
				continue
			}
			vertPartID[gv] = id
			pa := &parts[id]
			pa.vertices++
			if !math.IsNaN(wp[0]) && !math.IsInf(wp[0], 0) &&
				!math.IsNaN(wp[1]) && !math.IsInf(wp[1], 0) &&
				!math.IsNaN(wp[2]) && !math.IsInf(wp[2], 0) {
				mexpIncludeBounds(wp, &pa.bMin, &pa.bMax, &pa.hasBounds)
			}
		}
	}
	return vertPartID, parts
}

func mexpComputeDisplacement(
	partIdx, partCount int,
	centroid, globalCenter [3]float64,
	globalDiag, minShift float64,
	opts ExplodeOptions,
) [3]float64 {
	dx := centroid[0] - globalCenter[0]
	dy := centroid[1] - globalCenter[1]
	dz := centroid[2] - globalCenter[2]

	if opts.Axis == ExplodeAxisRadial {
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		var dir [3]float64
		if dist >= mexpMinDirLen {
			dir = [3]float64{dx / dist, dy / dist, dz / dist}
		} else {
			dir = mexpFibonacciDir(partIdx, partCount)
		}
		var mag float64
		if opts.Uniform {
			mag = opts.Factor * globalDiag * 0.5
		} else {
			mag = opts.Factor * math.Max(dist, minShift)
		}
		return [3]float64{dir[0] * mag, dir[1] * mag, dir[2] * mag}
	}

	axisIdx := 0
	switch opts.Axis {
	case ExplodeAxisX:
		axisIdx = 0
	case ExplodeAxisY:
		axisIdx = 1
	case ExplodeAxisZ:
		axisIdx = 2
	}

	delta := centroid[axisIdx] - globalCenter[axisIdx]
	sign := 1.0
	if delta < -mexpMinDirLen {
		sign = -1.0
	} else if delta <= mexpMinDirLen {
		if partIdx%2 == 1 {
			sign = -1.0
		}
	}

	var signedMag float64
	if opts.Uniform {
		signedMag = sign * opts.Factor * globalDiag * 0.5
	} else if math.Abs(delta) >= mexpMinDirLen {
		signedMag = opts.Factor * delta
	} else {
		signedMag = sign * opts.Factor * minShift
	}

	var out [3]float64
	out[axisIdx] = signedMag
	return out
}

func mexpFibonacciDir(idx, total int) [3]float64 {
	if total <= 1 {
		return [3]float64{0, 1, 0}
	}
	y := 1.0 - (2.0*float64(idx)+1.0)/float64(total)
	if y > 1 {
		y = 1
	} else if y < -1 {
		y = -1
	}
	r := math.Sqrt(math.Max(0, 1.0-y*y))
	theta := mexpGoldenAngle * float64(idx)
	return [3]float64{math.Cos(theta) * r, y, math.Sin(theta) * r}
}

func mexpTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	if len(m.Positions) >= 3 {
		return len(m.Positions) / 3
	}
	return 0
}

func mexpTriIndices(m *render3d.Mesh, t int) (uint32, uint32, uint32) {
	if len(m.Indices) > 0 {
		return m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
	}
	base := uint32(3 * t)
	return base, base + 1, base + 2
}

func mexpIsFiniteVec3(v math3d.Vec3) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsInf(float64(v.X), 0) &&
		!math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.Y), 0) &&
		!math.IsNaN(float64(v.Z)) && !math.IsInf(float64(v.Z), 0)
}

func mexpCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mexpDistSq3(a, b [3]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	dz := a[2] - b[2]
	return dx*dx + dy*dy + dz*dz
}

func mexpCellOf(p [3]float64, invCell float64) mexpCellKey {
	return mexpCellKey{
		X: int64(math.Floor(p[0] * invCell)),
		Y: int64(math.Floor(p[1] * invCell)),
		Z: int64(math.Floor(p[2] * invCell)),
	}
}

func mexpIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMin[2] = min(bMin[2], p[2])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
	bMax[2] = max(bMax[2], p[2])
}

func mexpBoundsCenterDiag(bMin, bMax [3]float64) ([3]float64, float64) {
	c := [3]float64{
		0.5 * (bMin[0] + bMax[0]),
		0.5 * (bMin[1] + bMax[1]),
		0.5 * (bMin[2] + bMax[2]),
	}
	dx := bMax[0] - bMin[0]
	dy := bMax[1] - bMin[1]
	dz := bMax[2] - bMin[2]
	return c, math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func mexpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".explode-*.tmp")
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
