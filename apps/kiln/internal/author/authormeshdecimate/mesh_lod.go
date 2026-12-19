package authormeshdecimate

import (
	"bytes"
	"container/heap"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	mlodDefaultMinTris    = 4
	mlodWeldTol           = 1e-6
	mlodBoundaryWallWt    = 100.0
	mlodMinAreaEps        = 1e-12
	mlodDetEps            = 1e-12
	mlodFoldoverMinDot    = 0.2
	mlodCostTieEps        = 1e-15
	mlodAttrQuantScale    = 1e5
	mlodUVSeamMatchTolSq  = 1e-4
	mlodMinScreenHeight   = 0.02
	mlodMaxScreenHeight   = 1.0
	mlodScreenHeightPower = 0.75
)

// MeshLODOptions configures BuildMeshLODs.
type MeshLODOptions struct {
	// Ratios is a non-empty, strictly non-increasing list of target triangle ratios in (0, 1].
	// Level 0 with ratio 1.0 copies/normalizes the original mesh; subsequent levels decimate via QEM.
	Ratios []float64
	// Prefix is the output filename stem (e.g. "rock" -> "rock_LOD0.glb").
	// When empty, it is derived from the input filename stem.
	Prefix string
	// PreserveBorders locks open boundary vertices so modular/terrain tiles never crack at lower LODs.
	PreserveBorders bool
	// RecomputeNormals recomputes smooth area-and-angle-weighted vertex normals on decimated LODs.
	RecomputeNormals bool
	// MinTris is the minimum triangle count floor per LOD level (>= 1, default 4).
	MinTris int
	// ManifestPath optionally writes the MeshLODReport JSON manifest to this file path.
	ManifestPath string
}

// DefaultMeshLODOptions returns the default multi-LOD generation settings.
func DefaultMeshLODOptions() MeshLODOptions {
	return MeshLODOptions{
		Ratios:           []float64{1.0, 0.5, 0.25, 0.12},
		PreserveBorders:  true,
		RecomputeNormals: true,
		MinTris:          mlodDefaultMinTris,
	}
}

// MeshLODLevel describes one generated LOD level in a multi-LOD chain.
type MeshLODLevel struct {
	Level        int     `json:"level"`
	Name         string  `json:"name"`
	Filename     string  `json:"filename"`
	TargetRatio  float64 `json:"targetRatio"`
	ActualRatio  float64 `json:"actualRatio"`
	Triangles    int     `json:"triangles"`
	Vertices     int     `json:"vertices"`
	FileBytes    int     `json:"fileBytes"`
	MaxError     float64 `json:"maxError"`
	ScreenHeight float64 `json:"screenHeight"`
}

// MeshLODReport summarizes a BuildMeshLODs run and serves as the game-engine LOD manifest.
type MeshLODReport struct {
	InputPath       string         `json:"inputPath"`
	InputTriangles  int            `json:"inputTriangles"`
	InputVertices   int            `json:"inputVertices"`
	LevelCount      int            `json:"levelCount"`
	PreserveBorders bool           `json:"preserveBorders"`
	Levels          []MeshLODLevel `json:"levels"`
}

// BuildMeshLODs loads inPath, generates LOD0..LODn GLB files in outDir using deterministic
// Garland-Heckbert QEM edge-collapse decimation, and optionally writes a JSON manifest.
func BuildMeshLODs(inPath, outDir string, opts MeshLODOptions) (MeshLODReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshLODReport{}, errors.New("meshlod: input path is required")
	}
	if strings.TrimSpace(outDir) == "" {
		return MeshLODReport{}, errors.New("meshlod: output directory is required")
	}
	if err := mlodValidateOptions(&opts, inPath); err != nil {
		return MeshLODReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshLODReport{}, fmt.Errorf("meshlod: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshLODReport{}, fmt.Errorf("meshlod: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshLODReport{}, fmt.Errorf("meshlod: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshLODReport{}, fmt.Errorf("meshlod: load %s: %s", inPath, d.Message)
			}
		}
		return MeshLODReport{}, fmt.Errorf("meshlod: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	snapshots := mlodSnapshotParts(sc.Built)
	inputTris, inputVerts := mlodCountScene(sc.Built)
	if inputTris == 0 {
		return MeshLODReport{}, fmt.Errorf("meshlod: %s contains no triangles", inPath)
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return MeshLODReport{}, fmt.Errorf("meshlod: mkdir %s: %w", outDir, err)
	}

	rep := MeshLODReport{
		InputPath:       inPath,
		InputTriangles:  inputTris,
		InputVertices:   inputVerts,
		LevelCount:      len(opts.Ratios),
		PreserveBorders: opts.PreserveBorders,
		Levels:          make([]MeshLODLevel, 0, len(opts.Ratios)),
	}

	for levelIdx, ratio := range opts.Ratios {
		maxErr := mlodApplyLevel(sc.Built, snapshots, ratio, inputTris, opts)
		levelTris, levelVerts := mlodCountScene(sc.Built)

		glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return MeshLODReport{}, fmt.Errorf("meshlod: export LOD%d glb: %w", levelIdx, err)
		}

		lodName := fmt.Sprintf("LOD%d", levelIdx)
		filename := fmt.Sprintf("%s_%s.glb", opts.Prefix, lodName)
		outPath := filepath.Join(outDir, filename)
		if err := mlodWriteFileAtomic(outPath, glbBytes); err != nil {
			return MeshLODReport{}, fmt.Errorf("meshlod: write %s: %w", outPath, err)
		}

		actualRatio := 0.0
		if inputTris > 0 {
			actualRatio = float64(levelTris) / float64(inputTris)
		}
		screenHeight := mlodComputeScreenHeight(levelIdx, ratio)

		rep.Levels = append(rep.Levels, MeshLODLevel{
			Level:        levelIdx,
			Name:         lodName,
			Filename:     filename,
			TargetRatio:  ratio,
			ActualRatio:  actualRatio,
			Triangles:    levelTris,
			Vertices:     levelVerts,
			FileBytes:    len(glbBytes),
			MaxError:     maxErr,
			ScreenHeight: screenHeight,
		})
	}

	// Restore original parts on sc.Built for cleanliness.
	mlodRestoreSnapshots(sc.Built, snapshots)

	if strings.TrimSpace(opts.ManifestPath) != "" {
		manifestBytes, err := mlodMarshalJSON(rep)
		if err != nil {
			return MeshLODReport{}, fmt.Errorf("meshlod: marshal manifest: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(opts.ManifestPath), 0o755); err != nil {
			return MeshLODReport{}, fmt.Errorf("meshlod: mkdir manifest dir: %w", err)
		}
		if err := mlodWriteFileAtomic(opts.ManifestPath, manifestBytes); err != nil {
			return MeshLODReport{}, fmt.Errorf("meshlod: write manifest %s: %w", opts.ManifestPath, err)
		}
	}

	return rep, nil
}

func mlodValidateOptions(opts *MeshLODOptions, inPath string) error {
	if len(opts.Ratios) == 0 {
		return errors.New("meshlod: ratios must not be empty")
	}
	for i, r := range opts.Ratios {
		if math.IsNaN(r) || math.IsInf(r, 0) || r <= 0 || r > 1 {
			return fmt.Errorf("meshlod: ratio[%d] must be in (0, 1], got %v", i, r)
		}
		if i > 0 && r > opts.Ratios[i-1] {
			return fmt.Errorf("meshlod: ratios must be non-increasing (ratio[%d]=%v > ratio[%d]=%v)", i, r, i-1, opts.Ratios[i-1])
		}
	}
	if opts.MinTris < 1 {
		return fmt.Errorf("meshlod: min-tris must be >= 1, got %d", opts.MinTris)
	}
	opts.Prefix = strings.TrimSpace(opts.Prefix)
	if opts.Prefix == "" {
		base := filepath.Base(inPath)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if stem == "" {
			stem = "mesh"
		}
		opts.Prefix = stem
	}
	return nil
}

func mlodComputeScreenHeight(levelIdx int, ratio float64) float64 {
	if levelIdx == 0 {
		return mlodMaxScreenHeight
	}
	h := math.Pow(ratio, mlodScreenHeightPower)
	if h < mlodMinScreenHeight {
		h = mlodMinScreenHeight
	}
	if h > mlodMaxScreenHeight {
		h = mlodMaxScreenHeight
	}
	return h
}

type mlodPartSnapshot struct {
	drawableIdx  int
	partIdx      int
	mesh         render3d.Mesh
	vertexColors []math3d.Vec4
	skin         *scenemodel.PartSkin
	lods         []scenemodel.PartLOD
	tris         int
}

func mlodSnapshotParts(b *scenemodel.Built) []mlodPartSnapshot {
	var snaps []mlodPartSnapshot
	for di, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			snaps = append(snaps, mlodPartSnapshot{
				drawableIdx:  di,
				partIdx:      pi,
				mesh:         mlodCloneMesh(p.Mesh),
				vertexColors: mlodCloneVec4s(p.VertexColors),
				skin:         p.Skin,
				lods:         p.LODs,
				tris:         mlodTriCount(&p.Mesh),
			})
		}
	}
	return snaps
}

func mlodRestoreSnapshots(b *scenemodel.Built, snaps []mlodPartSnapshot) {
	for _, s := range snaps {
		d := b.Drawables[s.drawableIdx]
		p := &d.Parts[s.partIdx]
		p.Mesh = mlodCloneMesh(s.mesh)
		p.VertexColors = mlodCloneVec4s(s.vertexColors)
		p.Skin = s.skin
		p.LODs = s.lods
	}
	mlodUpdateBounds(b)
}

func mlodApplyLevel(b *scenemodel.Built, snaps []mlodPartSnapshot, ratio float64, totalOrigTris int, opts MeshLODOptions) float64 {
	nonEmptyParts := 0
	for _, s := range snaps {
		if s.tris > 0 {
			nonEmptyParts++
		}
	}
	maxErr := 0.0
	for _, s := range snaps {
		d := b.Drawables[s.drawableIdx]
		p := &d.Parts[s.partIdx]
		p.LODs = nil

		if s.tris == 0 {
			p.Mesh = mlodCloneMesh(s.mesh)
			p.VertexColors = mlodCloneVec4s(s.vertexColors)
			p.Skin = s.skin
			continue
		}

		if ratio >= 1.0 {
			m := mlodCloneMesh(s.mesh)
			if len(m.Normals) != len(m.Positions) && opts.RecomputeNormals {
				mlodRecomputeNormalsOnMesh(&m)
			}
			p.Mesh = m
			p.VertexColors = mlodCloneVec4s(s.vertexColors)
			p.Skin = s.skin
			continue
		}

		partTarget := int(math.Round(float64(s.tris) * ratio))
		partFloor := 1
		if nonEmptyParts == 1 {
			partFloor = opts.MinTris
		} else if totalOrigTris > 0 {
			scaled := int(math.Ceil(float64(opts.MinTris) * float64(s.tris) / float64(totalOrigTris)))
			if scaled > partFloor {
				partFloor = scaled
			}
		}
		if partTarget < partFloor {
			partTarget = partFloor
		}
		if partTarget > s.tris {
			partTarget = s.tris
		}

		decimated, partErr := mlodDecimateMesh(s.mesh, partTarget, opts.PreserveBorders, opts.RecomputeNormals)
		if partErr > maxErr {
			maxErr = partErr
		}
		p.Mesh = decimated
		if len(decimated.LinearColors) == len(decimated.Positions) {
			p.VertexColors = mlodCloneVec4s(decimated.LinearColors)
		} else {
			p.VertexColors = nil
		}
		// Decimation alters vertex count and topology, so skinning weights tied to original indices are cleared.
		p.Skin = nil
	}
	mlodUpdateBounds(b)
	return maxErr
}

func mlodUpdateBounds(b *scenemodel.Built) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		var bounds math3d.AABB
		hasBounds := false
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			pb := p.Mesh.Bounds()
			if !hasBounds {
				bounds = pb
				hasBounds = true
			} else {
				bounds = mlodUnionAABB(bounds, pb)
			}
		}
		if hasBounds {
			d.Node.LocalBounds = bounds
		}
	}
}

func mlodCountScene(b *scenemodel.Built) (tris, verts int) {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			tris += mlodTriCount(m)
			verts += len(m.Positions)
		}
	}
	return tris, verts
}

func mlodTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mlodTriIndices(m *render3d.Mesh, tri int) (uint32, uint32, uint32) {
	base := tri * 3
	if len(m.Indices) >= base+3 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func mlodCloneMesh(m render3d.Mesh) render3d.Mesh {
	out := render3d.Mesh{
		Positions: append([]math3d.Vec3(nil), m.Positions...),
	}
	if len(m.Normals) > 0 {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if len(m.UVs) > 0 {
		out.UVs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if len(m.Indices) > 0 {
		out.Indices = append([]uint32(nil), m.Indices...)
	}
	if len(m.Colors) > 0 {
		out.Colors = append([]core.Color(nil), m.Colors...)
	}
	if len(m.LinearColors) > 0 {
		out.LinearColors = append([]math3d.Vec4(nil), m.LinearColors...)
	}
	if len(m.Tangents) > 0 {
		out.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
	}
	if len(m.UV2s) > 0 {
		out.UV2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	return out
}

func mlodCloneVec4s(src []math3d.Vec4) []math3d.Vec4 {
	if len(src) == 0 {
		return nil
	}
	return append([]math3d.Vec4(nil), src...)
}

// mlodQuadric is a symmetric 4x4 Garland-Heckbert error quadric matrix.
// Layout: [q00, q01, q02, q03, q11, q12, q13, q22, q23, q33].
type mlodQuadric [10]float64

func mlodPlaneQuadric(n [3]float64, d float64) mlodQuadric {
	a, b, c := n[0], n[1], n[2]
	return mlodQuadric{
		a * a, a * b, a * c, a * d,
		b * b, b * c, b * d,
		c * c, c * d,
		d * d,
	}
}

func (q *mlodQuadric) Add(o mlodQuadric) {
	for i := range 10 {
		q[i] += o[i]
	}
}

func (q *mlodQuadric) addScaled(o mlodQuadric, s float64) {
	for i := range 10 {
		q[i] += o[i] * s
	}
}

func (q mlodQuadric) Eval(p [3]float64) float64 {
	x, y, z := p[0], p[1], p[2]
	e := q[0]*x*x + 2*q[1]*x*y + 2*q[2]*x*z + 2*q[3]*x +
		q[4]*y*y + 2*q[5]*y*z + 2*q[6]*y +
		q[7]*z*z + 2*q[8]*z +
		q[9]
	if e < 0 {
		return 0
	}
	return e
}

func mlodCombineQuadric(a, b mlodQuadric) mlodQuadric {
	var out mlodQuadric
	for i := range 10 {
		out[i] = a[i] + b[i]
	}
	return out
}

// mlodSolveQuadric finds the optimal collapse position minimizing v^T Q v.
// If the 3x3 upper-left matrix is ill-conditioned, it falls back to the best of pU, pV, or midpoint.
func mlodSolveQuadric(q mlodQuadric, pU, pV [3]float64) ([3]float64, float64) {
	a00, a01, a02 := q[0], q[1], q[2]
	a11, a12 := q[4], q[5]
	a22 := q[7]

	// Symmetric 3x3 determinant.
	det := a00*(a11*a22-a12*a12) -
		a01*(a01*a22-a12*a02) +
		a02*(a01*a12-a11*a02)

	bestPos := pU
	bestErr := q.Eval(pU)

	errV := q.Eval(pV)
	if errV < bestErr {
		bestErr = errV
		bestPos = pV
	}

	mid := [3]float64{
		0.5 * (pU[0] + pV[0]),
		0.5 * (pU[1] + pV[1]),
		0.5 * (pU[2] + pV[2]),
	}
	errMid := q.Eval(mid)
	if errMid < bestErr {
		bestErr = errMid
		bestPos = mid
	}

	if math.Abs(det) > mlodDetEps {
		b0, b1, b2 := -q[3], -q[6], -q[8]
		c00 := a11*a22 - a12*a12
		c01 := -(a01*a22 - a12*a02)
		c02 := a01*a12 - a11*a02
		c11 := a00*a22 - a02*a02
		c12 := -(a00*a12 - a01*a02)
		c22 := a00*a11 - a01*a01

		invDet := 1.0 / det
		cand := [3]float64{
			(c00*b0 + c01*b1 + c02*b2) * invDet,
			(c01*b0 + c11*b1 + c12*b2) * invDet,
			(c02*b0 + c12*b1 + c22*b2) * invDet,
		}
		if mlodIsFiniteVec3(cand) {
			// Guard against far-off solutions on near-planar regions.
			edgeLen := mlodLen3(mlodSub3(pV, pU))
			distMid := mlodLen3(mlodSub3(cand, mid))
			if distMid <= math.Max(edgeLen*2.0, 1e-4) {
				errCand := q.Eval(cand)
				if errCand < bestErr {
					bestErr = errCand
					bestPos = cand
				}
			}
		}
	}

	return bestPos, bestErr
}

type mlodCornerAttr struct {
	uv     [2]float64
	uv2    [2]float64
	normal [3]float64
	linCol [4]float64
	col    core.Color
}

type mlodTri struct {
	v       [3]int
	attr    [3]mlodCornerAttr
	deleted bool
}

type mlodEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

func mlodMakeEdgeKey(u, v int) mlodEdgeKey {
	if u < v {
		return mlodEdgeKey{A: u, B: v}
	}
	return mlodEdgeKey{A: v, B: u}
}

type mlodHeapItem struct {
	cost   float64
	u      int
	v      int
	verU   int
	verV   int
	optPos [3]float64
}

type mlodMinHeap []mlodHeapItem

func (h mlodMinHeap) Len() int { return len(h) }

func (h mlodMinHeap) Less(i, j int) bool {
	diff := h[i].cost - h[j].cost
	if math.Abs(diff) > mlodCostTieEps {
		return h[i].cost < h[j].cost
	}
	if h[i].u != h[j].u {
		return h[i].u < h[j].u
	}
	return h[i].v < h[j].v
}

func (h mlodMinHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *mlodMinHeap) Push(x any) { *h = append(*h, x.(mlodHeapItem)) }

func (h *mlodMinHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

type mlodCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func mlodDecimateMesh(src render3d.Mesh, targetTris int, preserveBorders, recomputeNormals bool) (render3d.Mesh, float64) {
	origTriCount := mlodTriCount(&src)
	if origTriCount == 0 || targetTris >= origTriCount {
		out := mlodCloneMesh(src)
		if recomputeNormals && len(out.Normals) != len(out.Positions) {
			mlodRecomputeNormalsOnMesh(&out)
		}
		return out, 0
	}

	hasUV := len(src.UVs) == len(src.Positions)
	hasUV2 := len(src.UV2s) == len(src.Positions)
	hasNormals := len(src.Normals) == len(src.Positions)
	hasLinCol := len(src.LinearColors) == len(src.Positions)
	hasCol := len(src.Colors) == len(src.Positions)
	hadTangents := len(src.Tangents) == len(src.Positions)

	// 1. Spatially weld coincident vertices so topology and boundary detection ignore UV/normal seams.
	weldMap := make(map[mlodCellKey]int, len(src.Positions))
	vertToWeld := make([]int, len(src.Positions))
	var positions [][3]float64

	invTol := 1.0 / mlodWeldTol
	for i, p := range src.Positions {
		p64 := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		key := mlodCellKey{
			X: int64(math.Round(p64[0] * invTol)),
			Y: int64(math.Round(p64[1] * invTol)),
			Z: int64(math.Round(p64[2] * invTol)),
		}
		if id, ok := weldMap[key]; ok {
			vertToWeld[i] = id
		} else {
			id = len(positions)
			weldMap[key] = id
			vertToWeld[i] = id
			positions = append(positions, p64)
		}
	}

	numVerts := len(positions)
	tris := make([]mlodTri, 0, origTriCount)
	vertTris := make([][]int, numVerts)

	for t := range origTriCount {
		i0, i1, i2 := mlodTriIndices(&src, t)
		if int(i0) >= len(src.Positions) || int(i1) >= len(src.Positions) || int(i2) >= len(src.Positions) {
			continue
		}
		w0, w1, w2 := vertToWeld[i0], vertToWeld[i1], vertToWeld[i2]
		if w0 == w1 || w1 == w2 || w2 == w0 {
			continue
		}
		tri := mlodTri{
			v: [3]int{w0, w1, w2},
		}
		origIdx := [3]uint32{i0, i1, i2}
		for c := range 3 {
			oi := int(origIdx[c])
			if hasUV {
				tri.attr[c].uv = [2]float64{float64(src.UVs[oi].X), float64(src.UVs[oi].Y)}
			}
			if hasUV2 {
				tri.attr[c].uv2 = [2]float64{float64(src.UV2s[oi].X), float64(src.UV2s[oi].Y)}
			}
			if hasNormals {
				tri.attr[c].normal = [3]float64{float64(src.Normals[oi].X), float64(src.Normals[oi].Y), float64(src.Normals[oi].Z)}
			}
			if hasLinCol {
				tri.attr[c].linCol = [4]float64{
					float64(src.LinearColors[oi].X),
					float64(src.LinearColors[oi].Y),
					float64(src.LinearColors[oi].Z),
					float64(src.LinearColors[oi].W),
				}
			}
			if hasCol {
				tri.attr[c].col = src.Colors[oi]
			}
		}
		triID := len(tris)
		tris = append(tris, tri)
		vertTris[w0] = append(vertTris[w0], triID)
		vertTris[w1] = append(vertTris[w1], triID)
		vertTris[w2] = append(vertTris[w2], triID)
	}

	activeTris := len(tris)
	if activeTris <= targetTris {
		out := mlodCloneMesh(src)
		if recomputeNormals && len(out.Normals) != len(out.Positions) {
			mlodRecomputeNormalsOnMesh(&out)
		}
		return out, 0
	}

	// 2. Compute per-vertex face quadrics and detect open boundary edges.
	quadrics := make([]mlodQuadric, numVerts)
	edgeTriCount := make(map[mlodEdgeKey]int, activeTris*2)
	edgeFirstTri := make(map[mlodEdgeKey]int, activeTris*2)

	for ti := range tris {
		t := &tris[ti]
		p0, p1, p2 := positions[t.v[0]], positions[t.v[1]], positions[t.v[2]]
		n, ok := mlodTriNormal(p0, p1, p2)
		if ok {
			d := -mlodDot3(n, p0)
			q := mlodPlaneQuadric(n, d)
			quadrics[t.v[0]].Add(q)
			quadrics[t.v[1]].Add(q)
			quadrics[t.v[2]].Add(q)
		}
		for e := range 3 {
			ek := mlodMakeEdgeKey(t.v[e], t.v[(e+1)%3])
			edgeTriCount[ek]++
			if edgeTriCount[ek] == 1 {
				edgeFirstTri[ek] = ti
			}
		}
	}

	// Add perpendicular boundary-wall quadrics and record border vertices.
	border := make([]bool, numVerts)
	allEdges := make([]mlodEdgeKey, 0, len(edgeTriCount))
	for ek := range edgeTriCount {
		allEdges = append(allEdges, ek)
	}
	sort.Slice(allEdges, func(i, j int) bool {
		if allEdges[i].A != allEdges[j].A {
			return allEdges[i].A < allEdges[j].A
		}
		return allEdges[i].B < allEdges[j].B
	})

	for _, ek := range allEdges {
		if edgeTriCount[ek] == 1 {
			border[ek.A] = true
			border[ek.B] = true
			ti := edgeFirstTri[ek]
			t := &tris[ti]
			fn, ok := mlodTriNormal(positions[t.v[0]], positions[t.v[1]], positions[t.v[2]])
			if !ok {
				continue
			}
			edgeVec := mlodSub3(positions[ek.B], positions[ek.A])
			edgeDir, ok := mlodNormalize3(edgeVec)
			if !ok {
				continue
			}
			wallN, ok := mlodNormalize3(mlodCross3(edgeDir, fn))
			if !ok {
				continue
			}
			d := -mlodDot3(wallN, positions[ek.A])
			wq := mlodPlaneQuadric(wallN, d)
			quadrics[ek.A].addScaled(wq, mlodBoundaryWallWt)
			quadrics[ek.B].addScaled(wq, mlodBoundaryWallWt)
		}
	}

	// 3. Build deterministic min-heap of candidate edge collapses.
	removed := make([]bool, numVerts)
	version := make([]int, numVerts)

	evalEdge := func(u, v int) (mlodHeapItem, bool) {
		if u == v || removed[u] || removed[v] {
			return mlodHeapItem{}, false
		}
		if u > v {
			u, v = v, u
		}
		if preserveBorders {
			if border[u] && border[v] {
				return mlodHeapItem{}, false
			}
			qSum := mlodCombineQuadric(quadrics[u], quadrics[v])
			if border[u] {
				pos := positions[u]
				return mlodHeapItem{
					cost:   qSum.Eval(pos),
					u:      u,
					v:      v,
					verU:   version[u],
					verV:   version[v],
					optPos: pos,
				}, true
			}
			if border[v] {
				pos := positions[v]
				return mlodHeapItem{
					cost:   qSum.Eval(pos),
					u:      u,
					v:      v,
					verU:   version[u],
					verV:   version[v],
					optPos: pos,
				}, true
			}
		}
		qSum := mlodCombineQuadric(quadrics[u], quadrics[v])
		pos, cost := mlodSolveQuadric(qSum, positions[u], positions[v])
		return mlodHeapItem{
			cost:   cost,
			u:      u,
			v:      v,
			verU:   version[u],
			verV:   version[v],
			optPos: pos,
		}, true
	}

	pq := make(mlodMinHeap, 0, len(allEdges))
	for _, ek := range allEdges {
		if item, ok := evalEdge(ek.A, ek.B); ok {
			pq = append(pq, item)
		}
	}
	heap.Init(&pq)

	// 4. Iteratively collapse lowest-cost valid edges until activeTris <= targetTris.
	maxCost := 0.0
	for activeTris > targetTris && pq.Len() > 0 {
		item := heap.Pop(&pq).(mlodHeapItem)
		u, v := item.u, item.v
		if removed[u] || removed[v] || item.verU != version[u] || item.verV != version[v] {
			continue
		}

		// Choose survivor: if one is border and PreserveBorders is on, keep the border vertex.
		keep, drop := u, v
		if preserveBorders && border[v] && !border[u] {
			keep, drop = v, u
		}

		if !mlodCanCollapse(keep, drop, item.optPos, positions, tris, vertTris, border, preserveBorders) {
			continue
		}

		if item.cost > maxCost {
			maxCost = item.cost
		}

		// Projection parameter t along (pKeep -> pDrop) for corner attribute interpolation.
		pKeep := positions[keep]
		pDrop := positions[drop]
		edgeVec := mlodSub3(pDrop, pKeep)
		edgeLenSq := mlodDot3(edgeVec, edgeVec)
		tParam := 0.0
		if edgeLenSq > mlodMinAreaEps {
			tParam = mlodDot3(mlodSub3(item.optPos, pKeep), edgeVec) / edgeLenSq
			if tParam < 0 {
				tParam = 0
			} else if tParam > 1 {
				tParam = 1
			}
		}

		// Collect reference corner attributes from triangles being collapsed (containing both keep & drop).
		type mlodPairAttr struct {
			keepAttr mlodCornerAttr
			dropAttr mlodCornerAttr
		}
		var collapsedPairs []mlodPairAttr
		for _, ti := range vertTris[keep] {
			tr := &tris[ti]
			if tr.deleted {
				continue
			}
			kIdx, dIdx := -1, -1
			for c := range 3 {
				if tr.v[c] == keep {
					kIdx = c
				} else if tr.v[c] == drop {
					dIdx = c
				}
			}
			if kIdx >= 0 && dIdx >= 0 {
				collapsedPairs = append(collapsedPairs, mlodPairAttr{
					keepAttr: tr.attr[kIdx],
					dropAttr: tr.attr[dIdx],
				})
			}
		}

		// Move surviving vertex and merge quadrics.
		positions[keep] = item.optPos
		quadrics[keep].Add(quadrics[drop])
		if border[drop] {
			border[keep] = true
		}
		removed[drop] = true
		version[keep]++

		// Interpolate attributes on surviving triangles incident to keep.
		for _, ti := range vertTris[keep] {
			tr := &tris[ti]
			if tr.deleted {
				continue
			}
			hasDrop := false
			kIdx := -1
			for c := range 3 {
				if tr.v[c] == keep {
					kIdx = c
				} else if tr.v[c] == drop {
					hasDrop = true
				}
			}
			if hasDrop {
				tr.deleted = true
				activeTris--
				continue
			}
			if kIdx >= 0 && tParam > 0 && len(collapsedPairs) > 0 {
				for _, cp := range collapsedPairs {
					if !hasUV || mlodUVDistSq(tr.attr[kIdx].uv, cp.keepAttr.uv) <= mlodUVSeamMatchTolSq {
						tr.attr[kIdx] = mlodLerpAttr(tr.attr[kIdx], cp.dropAttr, tParam, hasUV, hasUV2, hasNormals, hasLinCol, hasCol)
						break
					}
				}
			}
		}

		// Reassign triangles incident to drop -> keep and interpolate their corner attributes.
		for _, ti := range vertTris[drop] {
			tr := &tris[ti]
			if tr.deleted {
				continue
			}
			dIdx := -1
			hasKeep := false
			for c := range 3 {
				if tr.v[c] == drop {
					dIdx = c
				} else if tr.v[c] == keep {
					hasKeep = true
				}
			}
			if hasKeep {
				tr.deleted = true
				activeTris--
				continue
			}
			if dIdx >= 0 {
				tr.v[dIdx] = keep
				if tParam < 1 && len(collapsedPairs) > 0 {
					for _, cp := range collapsedPairs {
						if !hasUV || mlodUVDistSq(tr.attr[dIdx].uv, cp.dropAttr.uv) <= mlodUVSeamMatchTolSq {
							tr.attr[dIdx] = mlodLerpAttr(cp.keepAttr, tr.attr[dIdx], tParam, hasUV, hasUV2, hasNormals, hasLinCol, hasCol)
							break
						}
					}
				}
				vertTris[keep] = append(vertTris[keep], ti)
			}
		}
		vertTris[drop] = nil

		// Compact vertTris[keep] and gather unique neighbors in sorted order for deterministic heap push.
		compacted := vertTris[keep][:0]
		nbrSet := make(map[int]struct{})
		for _, ti := range vertTris[keep] {
			tr := &tris[ti]
			if tr.deleted {
				continue
			}
			compacted = append(compacted, ti)
			for c := range 3 {
				nv := tr.v[c]
				if nv != keep && !removed[nv] {
					nbrSet[nv] = struct{}{}
				}
			}
		}
		vertTris[keep] = compacted

		nbrs := make([]int, 0, len(nbrSet))
		for nv := range nbrSet {
			nbrs = append(nbrs, nv)
		}
		sort.Ints(nbrs)
		for _, nv := range nbrs {
			if newItem, ok := evalEdge(keep, nv); ok {
				heap.Push(&pq, newItem)
			}
		}
	}

	// 5. Rebuild clean indexed render3d.Mesh from surviving triangles.
	out := mlodBuildMesh(positions, tris, hasUV, hasUV2, hasNormals, hasLinCol, hasCol, hadTangents, recomputeNormals)
	return out, math.Sqrt(maxCost)
}

func mlodCanCollapse(
	keep, drop int,
	newPos [3]float64,
	positions [][3]float64,
	tris []mlodTri,
	vertTris [][]int,
	border []bool,
	preserveBorders bool,
) bool {
	if preserveBorders && border[keep] && border[drop] {
		return false
	}

	// Gather neighbors of keep and drop, plus triangles shared by (keep, drop).
	nbrKeep := make(map[int]struct{})
	sharedThird := make(map[int]struct{})
	sharedCount := 0

	for _, ti := range vertTris[keep] {
		tr := &tris[ti]
		if tr.deleted {
			continue
		}
		hasDrop := false
		for c := range 3 {
			if tr.v[c] == drop {
				hasDrop = true
			}
			if tr.v[c] != keep {
				nbrKeep[tr.v[c]] = struct{}{}
			}
		}
		if hasDrop {
			sharedCount++
			for c := range 3 {
				if tr.v[c] != keep && tr.v[c] != drop {
					sharedThird[tr.v[c]] = struct{}{}
				}
			}
		}
	}

	if sharedCount == 0 || sharedCount > 2 {
		return false
	}

	// Do not collapse an interior edge connecting two boundary vertices (would pinch the border).
	if border[keep] && border[drop] && sharedCount > 1 {
		return false
	}

	// Link condition: every common neighbor of keep and drop must be the 3rd vertex of a shared triangle.
	nbrDrop := make(map[int]struct{})
	for _, ti := range vertTris[drop] {
		tr := &tris[ti]
		if tr.deleted {
			continue
		}
		for c := range 3 {
			if tr.v[c] != drop {
				nbrDrop[tr.v[c]] = struct{}{}
			}
		}
	}
	commonCount := 0
	for w := range nbrKeep {
		if w == drop {
			continue
		}
		if _, ok := nbrDrop[w]; ok {
			commonCount++
			if _, isShared := sharedThird[w]; !isShared {
				return false
			}
		}
	}
	if commonCount != len(sharedThird) {
		return false
	}

	// Foldover & degeneracy check on all surviving triangles incident to keep or drop.
	checkSide := func(vid int) bool {
		for _, ti := range vertTris[vid] {
			tr := &tris[ti]
			if tr.deleted {
				continue
			}
			// Skip triangles that will be deleted by this collapse.
			if (tr.v[0] == keep || tr.v[1] == keep || tr.v[2] == keep) &&
				(tr.v[0] == drop || tr.v[1] == drop || tr.v[2] == drop) {
				continue
			}
			oldP := [3][3]float64{positions[tr.v[0]], positions[tr.v[1]], positions[tr.v[2]]}
			oldN, oldOK := mlodTriNormal(oldP[0], oldP[1], oldP[2])

			newP := oldP
			for c := range 3 {
				if tr.v[c] == keep || tr.v[c] == drop {
					newP[c] = newPos
				}
			}
			newCross := mlodCross3(mlodSub3(newP[1], newP[0]), mlodSub3(newP[2], newP[0]))
			if mlodLen3(newCross) < mlodMinAreaEps {
				return false
			}
			newN, newOK := mlodNormalize3(newCross)
			if !newOK {
				return false
			}
			if oldOK && mlodDot3(oldN, newN) < mlodFoldoverMinDot {
				return false
			}
		}
		return true
	}

	return checkSide(keep) && checkSide(drop)
}

func mlodBuildMesh(
	positions [][3]float64,
	tris []mlodTri,
	hasUV, hasUV2, hasNormals, hasLinCol, hasCol, hadTangents, recomputeNormals bool,
) render3d.Mesh {
	// If recomputeNormals is true, accumulate area-and-angle-weighted smooth normals per welded vertex.
	var smoothNormals [][3]float64
	if recomputeNormals {
		smoothNormals = make([][3]float64, len(positions))
		for ti := range tris {
			tr := &tris[ti]
			if tr.deleted {
				continue
			}
			p0, p1, p2 := positions[tr.v[0]], positions[tr.v[1]], positions[tr.v[2]]
			cross := mlodCross3(mlodSub3(p1, p0), mlodSub3(p2, p0))
			area2 := mlodLen3(cross)
			if area2 <= mlodMinAreaEps {
				continue
			}
			fn := [3]float64{cross[0] / area2, cross[1] / area2, cross[2] / area2}
			area := 0.5 * area2
			pts := [3][3]float64{p0, p1, p2}
			for c := range 3 {
				e1 := mlodSub3(pts[(c+1)%3], pts[c])
				e2 := mlodSub3(pts[(c+2)%3], pts[c])
				ang := mlodAngleBetween(e1, e2)
				w := area * ang
				if w <= 0 {
					w = area
				}
				vid := tr.v[c]
				smoothNormals[vid][0] += fn[0] * w
				smoothNormals[vid][1] += fn[1] * w
				smoothNormals[vid][2] += fn[2] * w
			}
		}
		for i := range smoothNormals {
			if n, ok := mlodNormalize3(smoothNormals[i]); ok {
				smoothNormals[i] = n
			} else {
				smoothNormals[i] = [3]float64{0, 1, 0}
			}
		}
	}

	type mlodVertKey struct {
		posID int
		uQ    int64
		vQ    int64
		u2Q   int64
		v2Q   int64
		nxQ   int64
		nyQ   int64
		nzQ   int64
		linQ  [4]int64
		col   core.Color
	}

	vertMap := make(map[mlodVertKey]uint32)
	var out render3d.Mesh
	emitNormals := recomputeNormals || hasNormals

	for ti := range tris {
		tr := &tris[ti]
		if tr.deleted {
			continue
		}
		var idx [3]uint32
		for c := range 3 {
			vid := tr.v[c]
			attr := tr.attr[c]
			var norm [3]float64
			if recomputeNormals {
				norm = smoothNormals[vid]
			} else if hasNormals {
				if n, ok := mlodNormalize3(attr.normal); ok {
					norm = n
				} else {
					norm = [3]float64{0, 1, 0}
				}
			}

			key := mlodVertKey{posID: vid}
			if hasUV {
				key.uQ = mlodQuantize(attr.uv[0])
				key.vQ = mlodQuantize(attr.uv[1])
			}
			if hasUV2 {
				key.u2Q = mlodQuantize(attr.uv2[0])
				key.v2Q = mlodQuantize(attr.uv2[1])
			}
			if emitNormals && !recomputeNormals {
				key.nxQ = mlodQuantize(norm[0])
				key.nyQ = mlodQuantize(norm[1])
				key.nzQ = mlodQuantize(norm[2])
			}
			if hasLinCol {
				key.linQ = [4]int64{
					mlodQuantize(attr.linCol[0]),
					mlodQuantize(attr.linCol[1]),
					mlodQuantize(attr.linCol[2]),
					mlodQuantize(attr.linCol[3]),
				}
			}
			if hasCol {
				key.col = attr.col
			}

			if existing, ok := vertMap[key]; ok {
				idx[c] = existing
				continue
			}

			newIdx := uint32(len(out.Positions))
			vertMap[key] = newIdx
			idx[c] = newIdx

			p := positions[vid]
			out.Positions = append(out.Positions, math3d.Vec3{
				X: mlodCleanZero(float32(p[0])),
				Y: mlodCleanZero(float32(p[1])),
				Z: mlodCleanZero(float32(p[2])),
			})
			if emitNormals {
				out.Normals = append(out.Normals, math3d.Vec3{
					X: mlodCleanZero(float32(norm[0])),
					Y: mlodCleanZero(float32(norm[1])),
					Z: mlodCleanZero(float32(norm[2])),
				})
			}
			if hasUV {
				out.UVs = append(out.UVs, math3d.Vec2{
					X: mlodCleanZero(float32(attr.uv[0])),
					Y: mlodCleanZero(float32(attr.uv[1])),
				})
			}
			if hasUV2 {
				out.UV2s = append(out.UV2s, math3d.Vec2{
					X: mlodCleanZero(float32(attr.uv2[0])),
					Y: mlodCleanZero(float32(attr.uv2[1])),
				})
			}
			if hasLinCol {
				out.LinearColors = append(out.LinearColors, math3d.Vec4{
					X: mlodCleanZero(float32(attr.linCol[0])),
					Y: mlodCleanZero(float32(attr.linCol[1])),
					Z: mlodCleanZero(float32(attr.linCol[2])),
					W: mlodCleanZero(float32(attr.linCol[3])),
				})
			}
			if hasCol {
				out.Colors = append(out.Colors, attr.col)
			}
		}
		if idx[0] == idx[1] || idx[1] == idx[2] || idx[2] == idx[0] {
			continue
		}
		out.Indices = append(out.Indices, idx[0], idx[1], idx[2])
	}

	if hadTangents && hasUV && len(out.Positions) > 0 && len(out.Normals) == len(out.Positions) {
		_ = authorcore.GenerateGLTFAwareTangents(&out)
	}

	return out
}

func mlodRecomputeNormalsOnMesh(m *render3d.Mesh) {
	if len(m.Positions) == 0 {
		return
	}
	acc := make([][3]float64, len(m.Positions))
	tc := mlodTriCount(m)
	for t := range tc {
		i0, i1, i2 := mlodTriIndices(m, t)
		if int(i0) >= len(m.Positions) || int(i1) >= len(m.Positions) || int(i2) >= len(m.Positions) {
			continue
		}
		p0 := mlodVec3To64(m.Positions[i0])
		p1 := mlodVec3To64(m.Positions[i1])
		p2 := mlodVec3To64(m.Positions[i2])
		cross := mlodCross3(mlodSub3(p1, p0), mlodSub3(p2, p0))
		area2 := mlodLen3(cross)
		if area2 <= mlodMinAreaEps {
			continue
		}
		fn := [3]float64{cross[0] / area2, cross[1] / area2, cross[2] / area2}
		area := 0.5 * area2
		ids := [3]uint32{i0, i1, i2}
		pts := [3][3]float64{p0, p1, p2}
		for c := range 3 {
			ang := mlodAngleBetween(mlodSub3(pts[(c+1)%3], pts[c]), mlodSub3(pts[(c+2)%3], pts[c]))
			w := area * ang
			if w <= 0 {
				w = area
			}
			acc[ids[c]][0] += fn[0] * w
			acc[ids[c]][1] += fn[1] * w
			acc[ids[c]][2] += fn[2] * w
		}
	}
	m.Normals = make([]math3d.Vec3, len(m.Positions))
	for i := range acc {
		if n, ok := mlodNormalize3(acc[i]); ok {
			m.Normals[i] = math3d.Vec3{
				X: mlodCleanZero(float32(n[0])),
				Y: mlodCleanZero(float32(n[1])),
				Z: mlodCleanZero(float32(n[2])),
			}
		} else {
			m.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
}

func mlodLerpAttr(a, b mlodCornerAttr, t float64, hasUV, hasUV2, hasNormals, hasLinCol, hasCol bool) mlodCornerAttr {
	out := a
	u := 1.0 - t
	if hasUV {
		out.uv = [2]float64{u*a.uv[0] + t*b.uv[0], u*a.uv[1] + t*b.uv[1]}
	}
	if hasUV2 {
		out.uv2 = [2]float64{u*a.uv2[0] + t*b.uv2[0], u*a.uv2[1] + t*b.uv2[1]}
	}
	if hasNormals {
		raw := [3]float64{
			u*a.normal[0] + t*b.normal[0],
			u*a.normal[1] + t*b.normal[1],
			u*a.normal[2] + t*b.normal[2],
		}
		if n, ok := mlodNormalize3(raw); ok {
			out.normal = n
		}
	}
	if hasLinCol {
		out.linCol = [4]float64{
			u*a.linCol[0] + t*b.linCol[0],
			u*a.linCol[1] + t*b.linCol[1],
			u*a.linCol[2] + t*b.linCol[2],
			u*a.linCol[3] + t*b.linCol[3],
		}
	}
	if hasCol {
		a32, b32 := uint32(a.col), uint32(b.col)
		r := uint32(math.Round(u*float64((a32>>24)&0xff) + t*float64((b32>>24)&0xff)))
		g := uint32(math.Round(u*float64((a32>>16)&0xff) + t*float64((b32>>16)&0xff)))
		bl := uint32(math.Round(u*float64((a32>>8)&0xff) + t*float64((b32>>8)&0xff)))
		al := uint32(math.Round(u*float64(a32&0xff) + t*float64(b32&0xff)))
		out.col = core.Color((r << 24) | (g << 16) | (bl << 8) | al)
	}
	return out
}

func mlodUVDistSq(a, b [2]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	return dx*dx + dy*dy
}

func mlodTriNormal(p0, p1, p2 [3]float64) ([3]float64, bool) {
	return mlodNormalize3(mlodCross3(mlodSub3(p1, p0), mlodSub3(p2, p0)))
}

func mlodAngleBetween(a, b [3]float64) float64 {
	na, okA := mlodNormalize3(a)
	nb, okB := mlodNormalize3(b)
	if !okA || !okB {
		return 0
	}
	d := mlodDot3(na, nb)
	if d > 1 {
		d = 1
	} else if d < -1 {
		d = -1
	}
	return math.Acos(d)
}

func mlodVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mlodSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlodCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlodDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mlodLen3(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mlodNormalize3(v [3]float64) ([3]float64, bool) {
	l := mlodLen3(v)
	if l <= mlodMinAreaEps || !mlodIsFiniteFloat(l) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mlodIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mlodIsFiniteVec3(v [3]float64) bool {
	return mlodIsFiniteFloat(v[0]) && mlodIsFiniteFloat(v[1]) && mlodIsFiniteFloat(v[2])
}

func mlodQuantize(v float64) int64 {
	if !mlodIsFiniteFloat(v) {
		return 0
	}
	return int64(math.Round(v * mlodAttrQuantScale))
}

func mlodCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mlodUnionAABB(a, b math3d.AABB) math3d.AABB {
	return math3d.AABB{
		Min: math3d.Vec3{
			X: min(a.Min.X, b.Min.X),
			Y: min(a.Min.Y, b.Min.Y),
			Z: min(a.Min.Z, b.Min.Z),
		},
		Max: math3d.Vec3{
			X: max(a.Max.X, b.Max.X),
			Y: max(a.Max.Y, b.Max.Y),
			Z: max(a.Max.Z, b.Max.Z),
		},
	}
}

func mlodMarshalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func mlodWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshlod-*.tmp")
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
