package authorbuild

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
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
	mexpModDefaultGroup    = "loose"
	mexpModDefaultMode     = "radial"
	mexpModDefaultAxis     = "y"
	mexpModDefaultDistance = 0.5
	// DefaultMeshExplodeWeldTol is the default grid spacing in metres to which -group loose rounds vertex positions before joining islands.
	DefaultMeshExplodeWeldTol = 1e-5
	mexpModMinDirLen          = 1e-6
	mexpModGoldenAngle        = math.Pi * (4.0 - 2.0*math.Phi)
)

// MeshExplodeOptions configures MeshExplodeBuilt and MeshExplodeGLB.
type MeshExplodeOptions struct {
	// Group selects how triangles are grouped: "loose" (connected components
	// with vertices joined on a WeldTol grid), "submesh" (per primitive), or "face" (per triangle).
	Group string
	// Mode selects the displacement layout: "radial" (outward from assembly
	// center, or along face normals for Group="face") or "axis" (monotonically
	// spaced along Axis).
	Mode string
	// Axis selects the world axis for Mode="axis": "x", "y", or "z" (default "y").
	Axis string
	// Distance is the explosion separation distance (>= 0, default 0.5).
	Distance float64
	// Proportional scales radial push proportionally to initial distance from
	// the assembly center and, in Mode="axis", spaces loose parts and submeshes
	// by Distance times their centre's offset along Axis instead of by rank.
	Proportional bool
	// KeepCenter keeps the part closest to the assembly center stationary while
	// all other parts explode outward.
	KeepCenter bool
	// WeldTol is the grid spacing in metres to which Group="loose" rounds vertex positions, joining the triangles of vertices that land on one grid point into one island (0 means DefaultMeshExplodeWeldTol).
	WeldTol float64
}

// DefaultMeshExplodeOptions returns the default options for MeshExplodeBuilt
// and MeshExplodeGLB.
func DefaultMeshExplodeOptions() MeshExplodeOptions {
	return MeshExplodeOptions{
		Group:        mexpModDefaultGroup,
		Mode:         mexpModDefaultMode,
		Axis:         mexpModDefaultAxis,
		Distance:     mexpModDefaultDistance,
		Proportional: false,
		KeepCenter:   false,
		WeldTol:      DefaultMeshExplodeWeldTol,
	}
}

// ParseMeshExplodeGroup validates and canonicalizes a meshexplode group name.
func ParseMeshExplodeGroup(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "loose":
		return "loose", nil
	case "submesh":
		return "submesh", nil
	case "face":
		return "face", nil
	default:
		return "", fmt.Errorf("unknown group %q (want loose, submesh, or face)", s)
	}
}

// ParseMeshExplodeMode validates and canonicalizes a meshexplode mode name.
func ParseMeshExplodeMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "radial":
		return "radial", nil
	case "axis":
		return "axis", nil
	default:
		return "", fmt.Errorf("unknown mode %q (want radial or axis)", s)
	}
}

// ParseMeshExplodeAxis validates and canonicalizes a meshexplode axis name.
func ParseMeshExplodeAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "y":
		return "y", nil
	case "x":
		return "x", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("unknown axis %q (want x, y, or z)", s)
	}
}

// MeshExplodePart summarizes one exploded loose part or submesh.
type MeshExplodePart struct {
	Index     int        `json:"index"`
	Triangles int        `json:"triangles"`
	Offset    [3]float64 `json:"offset"`
}

// MeshExplodeReport summarizes a MeshExplodeBuilt or MeshExplodeGLB run.
type MeshExplodeReport struct {
	Input            string            `json:"input,omitempty"`
	Output           string            `json:"output,omitempty"`
	Group            string            `json:"group"`
	Mode             string            `json:"mode"`
	Axis             string            `json:"axis,omitempty"`
	Distance         float64           `json:"distance"`
	Proportional     bool              `json:"proportional"`
	KeepCenter       bool              `json:"keepCenter"`
	PartCount        int               `json:"partCount"`
	MovedParts       int               `json:"movedParts"`
	Triangles        int               `json:"triangles"`
	BoundsBeforeSize [3]float64        `json:"boundsBeforeSize"`
	BoundsAfterSize  [3]float64        `json:"boundsAfterSize"`
	Parts            []MeshExplodePart `json:"parts,omitempty"`
}

func mexpModNormalizeOptions(opts *MeshExplodeOptions) error {
	group, err := ParseMeshExplodeGroup(opts.Group)
	if err != nil {
		return fmt.Errorf("meshexplode: %w", err)
	}
	mode, err := ParseMeshExplodeMode(opts.Mode)
	if err != nil {
		return fmt.Errorf("meshexplode: %w", err)
	}
	axis, err := ParseMeshExplodeAxis(opts.Axis)
	if err != nil {
		return fmt.Errorf("meshexplode: %w", err)
	}
	if math.IsNaN(opts.Distance) || math.IsInf(opts.Distance, 0) || opts.Distance < 0 {
		return fmt.Errorf("meshexplode: distance must be finite and >= 0, got %v", opts.Distance)
	}
	if math.IsNaN(opts.WeldTol) || math.IsInf(opts.WeldTol, 0) || opts.WeldTol < 0 {
		return fmt.Errorf("meshexplode: weld-tol must be finite and > 0, got %v", opts.WeldTol)
	}
	if opts.WeldTol == 0 {
		opts.WeldTol = DefaultMeshExplodeWeldTol
	}
	opts.Group = group
	opts.Mode = mode
	opts.Axis = axis
	return nil
}

type mexpModPartInfo struct {
	triangles int
	firstTri  int
	bMin      [3]float64
	bMax      [3]float64
	hasBounds bool
	center    [3]float64
	offset    [3]float64
}

type mexpModWeldKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func mexpModMakeWeldKey(p [3]float64, tol float64) mexpModWeldKey {
	return mexpModWeldKey{
		X: int64(math.Round(p[0] / tol)),
		Y: int64(math.Round(p[1] / tol)),
		Z: int64(math.Round(p[2] / tol)),
	}
}

type mexpModDSU struct {
	parent []int
	rank   []int
}

func mexpModNewDSU(n int) *mexpModDSU {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	return &mexpModDSU{parent: p, rank: make([]int, n)}
}

func (d *mexpModDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *mexpModDSU) Union(a, b int) {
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

// MeshExplodeBuilt separates loose parts, submeshes, or individual faces of b
// in place according to opts, preserving normals, UVs, tangents, vertex colors,
// and materials.
func MeshExplodeBuilt(b *scenemodel.Built, opts MeshExplodeOptions) (MeshExplodeReport, error) {
	if b == nil {
		return MeshExplodeReport{}, errors.New("meshexplode: nil built scene")
	}
	if err := mexpModNormalizeOptions(&opts); err != nil {
		return MeshExplodeReport{}, err
	}

	ident := math3d.Mat4Identity()
	prims := make([]authorcore.MexpModPrimRef, 0)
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
		detNeg := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
				if inv, ok := m.Inverse(); ok {
					invWM = inv
					hasInvWM = true
				}
				detNeg = mexpModMat3Det(m) < 0
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos == 0 {
				continue
			}
			tris := mexpModExtractTriangles(&p.Mesh)
			if len(tris) == 0 {
				continue
			}
			wpos := make([][3]float64, nPos)
			for i, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wpos[i] = v
				if authorcore.MexpModIsFinite(v) {
					mexpModIncludeBounds(v, &gMin, &gMax, &hasGlobal)
				}
			}
			prims = append(prims, authorcore.MexpModPrimRef{
				Part:     p,
				HasWM:    hasWM,
				Wm:       wm,
				InvWM:    invWM,
				HasInvWM: hasInvWM,
				DetNeg:   detNeg,
				WorldPos: wpos,
				Tris:     tris,
			})
			totalTris += len(tris)
		}
	}

	if !hasGlobal || len(prims) == 0 || totalTris == 0 {
		return MeshExplodeReport{}, errors.New("meshexplode: model has no visible geometry to explode")
	}

	assemblyCenter := [3]float64{
		(gMin[0] + gMax[0]) * 0.5,
		(gMin[1] + gMax[1]) * 0.5,
		(gMin[2] + gMax[2]) * 0.5,
	}
	beforeSize := [3]float64{
		mexpModCleanFloat(gMax[0] - gMin[0]),
		mexpModCleanFloat(gMax[1] - gMin[1]),
		mexpModCleanFloat(gMax[2] - gMin[2]),
	}

	rep := MeshExplodeReport{
		Group:            opts.Group,
		Mode:             opts.Mode,
		Axis:             opts.Axis,
		Distance:         opts.Distance,
		Proportional:     opts.Proportional,
		KeepCenter:       opts.KeepCenter,
		Triangles:        totalTris,
		BoundsBeforeSize: beforeSize,
	}

	if opts.Group == "face" {
		moved, afterSize := mexpModApplyFaceExplode(prims, totalTris, assemblyCenter, opts)
		rep.PartCount = totalTris
		rep.MovedParts = moved
		rep.BoundsAfterSize = afterSize
		return rep, nil
	}

	var parts []mexpModPartInfo
	var vertPartID [][]int

	if opts.Group == "submesh" {
		parts, vertPartID = mexpModGroupSubmesh(prims)
	} else {
		parts, vertPartID = mexpModGroupLoose(prims, totalTris, opts.WeldTol)
	}

	mexpModComputePartOffsets(parts, assemblyCenter, opts)

	moved := 0
	repParts := make([]MeshExplodePart, len(parts))
	for i, pa := range parts {
		if pa.offset[0] != 0 || pa.offset[1] != 0 || pa.offset[2] != 0 {
			moved++
		}
		repParts[i] = MeshExplodePart{
			Index:     i,
			Triangles: pa.triangles,
			Offset: [3]float64{
				mexpModCleanFloat(pa.offset[0]),
				mexpModCleanFloat(pa.offset[1]),
				mexpModCleanFloat(pa.offset[2]),
			},
		}
	}

	afterSize := mexpModTranslatePrims(prims, vertPartID, parts)

	rep.PartCount = len(parts)
	rep.MovedParts = moved
	rep.BoundsAfterSize = afterSize
	rep.Parts = repParts
	return rep, nil
}

// MeshExplodeGLB loads a GLB from inPath, explodes its parts according to opts,
// and writes the resulting deterministic GLB atomically to outPath.
func MeshExplodeGLB(inPath, outPath string, opts MeshExplodeOptions) (MeshExplodeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshExplodeReport{}, errors.New("meshexplode: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshExplodeReport{}, errors.New("meshexplode: output path is required")
	}
	if err := mexpModNormalizeOptions(&opts); err != nil {
		return MeshExplodeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshExplodeReport{}, fmt.Errorf("meshexplode: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshExplodeReport{}, fmt.Errorf("meshexplode: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshExplodeReport{}, fmt.Errorf("meshexplode: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshExplodeReport{}, fmt.Errorf("meshexplode: load %s: %s", inPath, d.Message)
			}
		}
		return MeshExplodeReport{}, fmt.Errorf("meshexplode: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := MeshExplodeBuilt(sc.Built, opts)
	if err != nil {
		return MeshExplodeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshExplodeReport{}, fmt.Errorf("meshexplode: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshExplodeReport{}, fmt.Errorf("meshexplode: mkdir: %w", err)
	}
	if err := mexpModWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshExplodeReport{}, fmt.Errorf("meshexplode: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mexpModGroupSubmesh(prims []authorcore.MexpModPrimRef) ([]mexpModPartInfo, [][]int) {
	parts := make([]mexpModPartInfo, len(prims))
	vertPartID := make([][]int, len(prims))
	triBase := 0
	for pi, pr := range prims {
		pa := mexpModPartInfo{
			triangles: len(pr.Tris),
			firstTri:  triBase,
		}
		triBase += len(pr.Tris)
		vids := make([]int, len(pr.WorldPos))
		for vi, wp := range pr.WorldPos {
			vids[vi] = pi
			if authorcore.MexpModIsFinite(wp) {
				mexpModIncludeBounds(wp, &pa.bMin, &pa.bMax, &pa.hasBounds)
			}
		}
		if pa.hasBounds {
			pa.center = [3]float64{
				(pa.bMin[0] + pa.bMax[0]) * 0.5,
				(pa.bMin[1] + pa.bMax[1]) * 0.5,
				(pa.bMin[2] + pa.bMax[2]) * 0.5,
			}
		}
		parts[pi] = pa
		vertPartID[pi] = vids
	}
	return parts, vertPartID
}

func mexpModGroupLoose(prims []authorcore.MexpModPrimRef, totalTris int, weldTol float64) ([]mexpModPartInfo, [][]int) {
	dsu := mexpModNewDSU(totalTris)
	weldFirst := make(map[mexpModWeldKey]int, totalTris*2)

	triIdx := 0
	for _, pr := range prims {
		vertFirst := make([]int, len(pr.WorldPos))
		for i := range vertFirst {
			vertFirst[i] = -1
		}
		for _, tri := range pr.Tris {
			for _, vi := range tri {
				idx := int(vi)
				if prev := vertFirst[idx]; prev >= 0 {
					dsu.Union(prev, triIdx)
				} else {
					vertFirst[idx] = triIdx
				}
				wk := mexpModMakeWeldKey(pr.WorldPos[idx], weldTol)
				if prev, ok := weldFirst[wk]; ok {
					dsu.Union(prev, triIdx)
				} else {
					weldFirst[wk] = triIdx
				}
			}
			triIdx++
		}
	}

	rootToPart := make(map[int]int)
	rawParts := make([]mexpModPartInfo, 0)
	triPart := make([]int, totalTris)

	triIdx = 0
	for _, pr := range prims {
		for _, tri := range pr.Tris {
			root := dsu.Find(triIdx)
			pid, ok := rootToPart[root]
			if !ok {
				pid = len(rawParts)
				rootToPart[root] = pid
				rawParts = append(rawParts, mexpModPartInfo{firstTri: triIdx})
			}
			pa := &rawParts[pid]
			pa.triangles++
			for _, vi := range tri {
				wp := pr.WorldPos[vi]
				if authorcore.MexpModIsFinite(wp) {
					mexpModIncludeBounds(wp, &pa.bMin, &pa.bMax, &pa.hasBounds)
				}
			}
			triPart[triIdx] = pid
			triIdx++
		}
	}

	for i := range rawParts {
		pa := &rawParts[i]
		if pa.hasBounds {
			pa.center = [3]float64{
				(pa.bMin[0] + pa.bMax[0]) * 0.5,
				(pa.bMin[1] + pa.bMax[1]) * 0.5,
				(pa.bMin[2] + pa.bMax[2]) * 0.5,
			}
		}
	}

	// Deterministic ordering by center (X, Y, Z), then firstTri.
	order := make([]int, len(rawParts))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := rawParts[order[i]], rawParts[order[j]]
		for ax := range 3 {
			if math.Abs(a.center[ax]-b.center[ax]) > 1e-6 {
				return a.center[ax] < b.center[ax]
			}
		}
		return a.firstTri < b.firstTri
	})

	remap := make([]int, len(rawParts))
	parts := make([]mexpModPartInfo, len(rawParts))
	for newID, oldID := range order {
		remap[oldID] = newID
		parts[newID] = rawParts[oldID]
	}

	vertPartID := make([][]int, len(prims))
	triIdx = 0
	for pi, pr := range prims {
		vids := make([]int, len(pr.WorldPos))
		for i := range vids {
			vids[i] = -1
		}
		for _, tri := range pr.Tris {
			pid := remap[triPart[triIdx]]
			for _, vi := range tri {
				vids[vi] = pid
			}
			triIdx++
		}
		vertPartID[pi] = vids
	}
	return parts, vertPartID
}

func mexpModComputePartOffsets(parts []mexpModPartInfo, assemblyCenter [3]float64, opts MeshExplodeOptions) {
	n := len(parts)
	if n <= 1 || opts.Distance == 0 {
		return
	}

	centerPart := -1
	if opts.KeepCenter {
		bestDistSq := math.Inf(1)
		for i, pa := range parts {
			dSq := mexpModDistSq(pa.center, assemblyCenter)
			if dSq < bestDistSq-1e-12 {
				bestDistSq = dSq
				centerPart = i
			}
		}
	}

	if opts.Mode == "axis" {
		ax := mexpModAxisIndex(opts.Axis)
		order := make([]int, n)
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(i, j int) bool {
			a, b := parts[order[i]], parts[order[j]]
			if math.Abs(a.center[ax]-b.center[ax]) > 1e-6 {
				return a.center[ax] < b.center[ax]
			}
			for k := range 3 {
				if math.Abs(a.center[k]-b.center[k]) > 1e-6 {
					return a.center[k] < b.center[k]
				}
			}
			return order[i] < order[j]
		})
		mid := float64(n-1) * 0.5
		for rank, pid := range order {
			if pid == centerPart {
				continue
			}
			if opts.Proportional {
				parts[pid].offset[ax] = (parts[pid].center[ax] - assemblyCenter[ax]) * opts.Distance
			} else {
				parts[pid].offset[ax] = (float64(rank) - mid) * opts.Distance
			}
		}
		return
	}

	// Radial mode.
	coincident := 0
	for i := range parts {
		if i == centerPart {
			continue
		}
		dx := parts[i].center[0] - assemblyCenter[0]
		dy := parts[i].center[1] - assemblyCenter[1]
		dz := parts[i].center[2] - assemblyCenter[2]
		r := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if r > mexpModMinDirLen {
			mag := opts.Distance
			if opts.Proportional {
				mag = opts.Distance * r
			}
			scale := mag / r
			parts[i].offset = [3]float64{dx * scale, dy * scale, dz * scale}
		} else if !opts.Proportional {
			dir := mexpModFallbackDir(coincident)
			coincident++
			parts[i].offset = [3]float64{
				dir[0] * opts.Distance,
				dir[1] * opts.Distance,
				dir[2] * opts.Distance,
			}
		}
	}
}

func mexpModFallbackDir(k int) [3]float64 {
	if k == 0 {
		return [3]float64{0, 1, 0}
	}
	// Deterministic unit directions on the sphere for additional coincident parts.
	theta := float64(k) * mexpModGoldenAngle
	y := math.Cos(float64(k) * 0.7)
	r := math.Sqrt(math.Max(0, 1-y*y))
	return [3]float64{r * math.Cos(theta), y, r * math.Sin(theta)}
}

func mexpModTranslatePrims(prims []authorcore.MexpModPrimRef, vertPartID [][]int, parts []mexpModPartInfo) [3]float64 {
	var aMin, aMax [3]float64
	hasAfter := false

	for pi := range prims {
		pr := &prims[pi]
		m := &pr.Part.Mesh
		vids := vertPartID[pi]
		uniformPID := -1
		allSame := true

		for i := range m.Positions {
			pid := vids[i]
			if i == 0 {
				uniformPID = pid
			} else if pid != uniformPID {
				allSame = false
			}
			var off [3]float64
			if pid >= 0 && pid < len(parts) {
				off = parts[pid].offset
			}
			if off[0] != 0 || off[1] != 0 || off[2] != 0 {
				m.Positions[i] = mexpModShiftVertex(pr, m.Positions[i], pr.WorldPos[i], off)
			}
			wp := m.Positions[i]
			if pr.HasWM {
				wp = pr.Wm.TransformPoint(wp)
			}
			v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			if authorcore.MexpModIsFinite(v) {
				mexpModIncludeBounds(v, &aMin, &aMax, &hasAfter)
			}
		}

		// Keep LOD meshes synchronized when the entire primitive shares one part.
		if allSame && uniformPID >= 0 && uniformPID < len(parts) {
			off := parts[uniformPID].offset
			if off[0] != 0 || off[1] != 0 || off[2] != 0 {
				for li := range pr.Part.LODs {
					lod := &pr.Part.LODs[li]
					for i, pos := range lod.Mesh.Positions {
						wp := pos
						if pr.HasWM {
							wp = pr.Wm.TransformPoint(pos)
						}
						lod.Mesh.Positions[i] = mexpModShiftVertex(pr, pos, [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, off)
					}
				}
			}
		}
	}

	if !hasAfter {
		return [3]float64{}
	}
	return [3]float64{
		mexpModCleanFloat(aMax[0] - aMin[0]),
		mexpModCleanFloat(aMax[1] - aMin[1]),
		mexpModCleanFloat(aMax[2] - aMin[2]),
	}
}

type mexpModFaceInfo struct {
	center [3]float64
	normal [3]float64
	offset [3]float64
}

func mexpModApplyFaceExplode(prims []authorcore.MexpModPrimRef, totalTris int, assemblyCenter [3]float64, opts MeshExplodeOptions) (int, [3]float64) {
	faces := make([]mexpModFaceInfo, totalTris)
	ti := 0
	for _, pr := range prims {
		for _, tri := range pr.Tris {
			p0 := pr.WorldPos[tri[0]]
			p1 := pr.WorldPos[tri[1]]
			p2 := pr.WorldPos[tri[2]]
			c := [3]float64{
				(p0[0] + p1[0] + p2[0]) / 3.0,
				(p0[1] + p1[1] + p2[1]) / 3.0,
				(p0[2] + p1[2] + p2[2]) / 3.0,
			}
			e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
			e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
			nx := e1[1]*e2[2] - e1[2]*e2[1]
			ny := e1[2]*e2[0] - e1[0]*e2[2]
			nz := e1[0]*e2[1] - e1[1]*e2[0]
			if pr.DetNeg {
				nx, ny, nz = -nx, -ny, -nz
			}
			nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
			var norm [3]float64
			if nLen > 1e-12 {
				norm = [3]float64{nx / nLen, ny / nLen, nz / nLen}
			} else {
				dx, dy, dz := c[0]-assemblyCenter[0], c[1]-assemblyCenter[1], c[2]-assemblyCenter[2]
				r := math.Sqrt(dx*dx + dy*dy + dz*dz)
				if r > mexpModMinDirLen {
					norm = [3]float64{dx / r, dy / r, dz / r}
				} else {
					norm = [3]float64{0, 1, 0}
				}
			}
			faces[ti] = mexpModFaceInfo{center: c, normal: norm}
			ti++
		}
	}

	centerTri := -1
	if opts.KeepCenter {
		bestDistSq := math.Inf(1)
		for i, f := range faces {
			dSq := mexpModDistSq(f.center, assemblyCenter)
			if dSq < bestDistSq-1e-12 {
				bestDistSq = dSq
				centerTri = i
			}
		}
	}

	if opts.Distance > 0 {
		if opts.Mode == "axis" && totalTris > 1 {
			ax := mexpModAxisIndex(opts.Axis)
			order := make([]int, totalTris)
			for i := range order {
				order[i] = i
			}
			sort.Slice(order, func(i, j int) bool {
				a, b := faces[order[i]], faces[order[j]]
				if math.Abs(a.center[ax]-b.center[ax]) > 1e-6 {
					return a.center[ax] < b.center[ax]
				}
				for k := range 3 {
					if math.Abs(a.center[k]-b.center[k]) > 1e-6 {
						return a.center[k] < b.center[k]
					}
				}
				return order[i] < order[j]
			})
			mid := float64(totalTris-1) * 0.5
			for rank, idx := range order {
				if idx == centerTri {
					continue
				}
				faces[idx].offset[ax] = (float64(rank) - mid) * opts.Distance
			}
		} else if opts.Mode == "radial" {
			for i := range faces {
				if i == centerTri {
					continue
				}
				mag := opts.Distance
				if opts.Proportional {
					mag = opts.Distance * math.Sqrt(mexpModDistSq(faces[i].center, assemblyCenter))
				}
				faces[i].offset = [3]float64{
					faces[i].normal[0] * mag,
					faces[i].normal[1] * mag,
					faces[i].normal[2] * mag,
				}
			}
		}
	}

	moved := 0
	for _, f := range faces {
		if f.offset[0] != 0 || f.offset[1] != 0 || f.offset[2] != 0 {
			moved++
		}
	}

	var aMin, aMax [3]float64
	hasAfter := false
	ti = 0
	for pi := range prims {
		pr := &prims[pi]
		src := &pr.Part.Mesh
		nPos := len(src.Positions)
		nTris := len(pr.Tris)
		newVerts := nTris * 3

		dst := render3d.Mesh{
			Positions: make([]math3d.Vec3, newVerts),
			Indices:   make([]uint32, newVerts),
		}
		hasN := len(src.Normals) == nPos
		if hasN {
			dst.Normals = make([]math3d.Vec3, newVerts)
		}
		hasT := len(src.Tangents) == nPos
		if hasT {
			dst.Tangents = make([]math3d.Vec4, newVerts)
		}
		hasUV := len(src.UVs) == nPos
		if hasUV {
			dst.UVs = make([]math3d.Vec2, newVerts)
		}
		hasUV2 := len(src.UV2s) == nPos
		if hasUV2 {
			dst.UV2s = make([]math3d.Vec2, newVerts)
		}
		hasC := len(src.Colors) == nPos
		if hasC {
			dst.Colors = make([]core.Color, newVerts)
		}
		hasLC := len(src.LinearColors) == nPos
		if hasLC {
			dst.LinearColors = make([]math3d.Vec4, newVerts)
		}
		hasVC := len(pr.Part.VertexColors) == nPos
		var dstVC []math3d.Vec4
		if hasVC {
			dstVC = make([]math3d.Vec4, newVerts)
		}

		for localT, tri := range pr.Tris {
			off := faces[ti].offset
			ti++
			base := localT * 3
			for k := range 3 {
				srcIdx := int(tri[k])
				dstIdx := base + k
				pos := src.Positions[srcIdx]
				if off[0] != 0 || off[1] != 0 || off[2] != 0 {
					pos = mexpModShiftVertex(pr, pos, pr.WorldPos[srcIdx], off)
				}
				dst.Positions[dstIdx] = pos
				dst.Indices[dstIdx] = uint32(dstIdx)
				if hasN {
					dst.Normals[dstIdx] = src.Normals[srcIdx]
				}
				if hasT {
					dst.Tangents[dstIdx] = src.Tangents[srcIdx]
				}
				if hasUV {
					dst.UVs[dstIdx] = src.UVs[srcIdx]
				}
				if hasUV2 {
					dst.UV2s[dstIdx] = src.UV2s[srcIdx]
				}
				if hasC {
					dst.Colors[dstIdx] = src.Colors[srcIdx]
				}
				if hasLC {
					dst.LinearColors[dstIdx] = src.LinearColors[srcIdx]
				}
				if hasVC {
					dstVC[dstIdx] = pr.Part.VertexColors[srcIdx]
				}

				wp := pos
				if pr.HasWM {
					wp = pr.Wm.TransformPoint(wp)
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				if authorcore.MexpModIsFinite(v) {
					mexpModIncludeBounds(v, &aMin, &aMax, &hasAfter)
				}
			}
		}

		pr.Part.Mesh = dst
		pr.Part.VertexColors = dstVC
		pr.Part.LODs = nil
	}

	var afterSize [3]float64
	if hasAfter {
		afterSize = [3]float64{
			mexpModCleanFloat(aMax[0] - aMin[0]),
			mexpModCleanFloat(aMax[1] - aMin[1]),
			mexpModCleanFloat(aMax[2] - aMin[2]),
		}
	}
	return moved, afterSize
}

func mexpModShiftVertex(pr *authorcore.MexpModPrimRef, localPos math3d.Vec3, worldPos [3]float64, off [3]float64) math3d.Vec3 {
	if pr.HasWM && pr.HasInvWM {
		newWorld := math3d.Vec3{
			X: float32(worldPos[0] + off[0]),
			Y: float32(worldPos[1] + off[1]),
			Z: float32(worldPos[2] + off[2]),
		}
		lp := pr.InvWM.TransformPoint(newWorld)
		return math3d.Vec3{
			X: mexpModCleanZero32(lp.X),
			Y: mexpModCleanZero32(lp.Y),
			Z: mexpModCleanZero32(lp.Z),
		}
	}
	return math3d.Vec3{
		X: mexpModCleanZero32(float32(float64(localPos.X) + off[0])),
		Y: mexpModCleanZero32(float32(float64(localPos.Y) + off[1])),
		Z: mexpModCleanZero32(float32(float64(localPos.Z) + off[2])),
	}
}

func mexpModExtractTriangles(m *render3d.Mesh) [][3]uint32 {
	nPos := uint32(len(m.Positions))
	if nPos < 3 {
		return nil
	}
	if len(m.Indices) >= 3 {
		n := len(m.Indices) / 3
		tris := make([][3]uint32, 0, n)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
			if a < nPos && b < nPos && c < nPos {
				tris = append(tris, [3]uint32{a, b, c})
			}
		}
		return tris
	}
	n := len(m.Positions) / 3
	tris := make([][3]uint32, 0, n)
	for i := 0; i+2 < len(m.Positions); i += 3 {
		tris = append(tris, [3]uint32{uint32(i), uint32(i + 1), uint32(i + 2)})
	}
	return tris
}

func mexpModAxisIndex(axis string) int {
	switch axis {
	case "x":
		return 0
	case "z":
		return 2
	default:
		return 1
	}
}

func mexpModDistSq(a, b [3]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	dz := a[2] - b[2]
	return dx*dx + dy*dy + dz*dz
}

func mexpModIncludeBounds(v [3]float64, bMin, bMax *[3]float64, has *bool) {
	if !*has {
		*bMin = v
		*bMax = v
		*has = true
		return
	}
	for i := range 3 {
		if v[i] < bMin[i] {
			bMin[i] = v[i]
		}
		if v[i] > bMax[i] {
			bMax[i] = v[i]
		}
	}
}

func mexpModMat3Det(m math3d.Mat4) float64 {
	a, b, c := float64(m[0]), float64(m[4]), float64(m[8])
	d, e, f := float64(m[1]), float64(m[5]), float64(m[9])
	g, h, i := float64(m[2]), float64(m[6]), float64(m[10])
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func mexpModCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mexpModCleanFloat(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mexpModWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshexplode-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
