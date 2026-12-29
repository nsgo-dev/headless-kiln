package authormeshglobe

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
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
	// DefaultMeshFlipWeldTol is the default spatial weld tolerance in metres for shell adjacency.
	DefaultMeshFlipWeldTol = 1e-5
	// DefaultMeshFlipCreaseDeg is the default crease angle threshold in degrees for normal recomputation.
	DefaultMeshFlipCreaseDeg = 60.0

	mflpVolEps     = 1e-12
	mflpMinNormLen = 1e-12
	mflpNormEqTol  = 1e-5
	mflpCosEps     = 1e-6
)

// MeshFlipMode selects how triangle winding is oriented by FlipMeshBuilt and FlipMeshGLB.
type MeshFlipMode string

const (
	// MeshFlipModeOutward orients every closed connected shell to positive signed volume (outward-facing).
	MeshFlipModeOutward MeshFlipMode = "outward"
	// MeshFlipModeInward orients every closed connected shell to negative signed volume (inward-facing).
	MeshFlipModeInward MeshFlipMode = "inward"
	// MeshFlipModeFlip unconditionally reverses triangle winding on all primitives.
	MeshFlipModeFlip MeshFlipMode = "flip"
)

// ParseMeshFlipMode parses an outward|inward|flip orientation mode string.
func ParseMeshFlipMode(s string) (MeshFlipMode, error) {
	switch MeshFlipMode(strings.ToLower(strings.TrimSpace(s))) {
	case MeshFlipModeOutward:
		return MeshFlipModeOutward, nil
	case MeshFlipModeInward:
		return MeshFlipModeInward, nil
	case MeshFlipModeFlip:
		return MeshFlipModeFlip, nil
	default:
		return "", fmt.Errorf("meshflip: mode %q must be outward, inward or flip", s)
	}
}

// MeshFlipOptions configures FlipMeshBuilt and FlipMeshGLB.
type MeshFlipOptions struct {
	// Mode selects outward (default), inward, or unconditional flip.
	Mode MeshFlipMode
	// WeldTol is the spatial weld tolerance in metres for connected-shell adjacency (> 0, default 1e-5).
	WeldTol float64
	// RecomputeNormals recalculates angle-weighted smooth/creased vertex normals after winding orientation.
	RecomputeNormals bool
	// CreaseDeg is the crease angle threshold in degrees for normal recomputation ([0, 180], default 60).
	CreaseDeg float64
	// CreaseDegSet distinguishes an explicit CreaseDeg of 0 from an unset zero value.
	CreaseDegSet bool
}

// DefaultMeshFlipOptions returns the default mesh orientation options (auto-outward shells).
func DefaultMeshFlipOptions() MeshFlipOptions {
	return MeshFlipOptions{
		Mode:             MeshFlipModeOutward,
		WeldTol:          DefaultMeshFlipWeldTol,
		RecomputeNormals: false,
		CreaseDeg:        DefaultMeshFlipCreaseDeg,
		CreaseDegSet:     true,
	}
}

// MeshFlipReport summarizes shell orientation, winding flips and signed volume changes.
type MeshFlipReport struct {
	Input              string       `json:"input,omitempty"`
	Output             string       `json:"output,omitempty"`
	Mode               MeshFlipMode `json:"mode"`
	WeldTol            float64      `json:"weldTol"`
	RecomputeNormals   bool         `json:"recomputeNormals"`
	CreaseDeg          float64      `json:"creaseDeg"`
	InputVertices      int          `json:"inputVertices"`
	OutputVertices     int          `json:"outputVertices"`
	TotalShells        int          `json:"totalShells"`
	ShellsFlipped      int          `json:"shellsFlipped"`
	TotalTriangles     int          `json:"totalTriangles"`
	TrianglesFlipped   int          `json:"trianglesFlipped"`
	SignedVolumeBefore float64      `json:"signedVolumeBefore"`
	SignedVolumeAfter  float64      `json:"signedVolumeAfter"`
}

func mflpNormalizeOptions(o *MeshFlipOptions) error {
	if strings.TrimSpace(string(o.Mode)) == "" {
		o.Mode = MeshFlipModeOutward
	} else {
		m, err := ParseMeshFlipMode(string(o.Mode))
		if err != nil {
			return err
		}
		o.Mode = m
	}
	if math.IsNaN(o.WeldTol) || math.IsInf(o.WeldTol, 0) || o.WeldTol < 0 {
		return fmt.Errorf("meshflip: weld-tol must be > 0, got %v", o.WeldTol)
	}
	if o.WeldTol == 0 {
		o.WeldTol = DefaultMeshFlipWeldTol
	}
	if !o.CreaseDegSet && o.CreaseDeg == 0 {
		o.CreaseDeg = DefaultMeshFlipCreaseDeg
	}
	if math.IsNaN(o.CreaseDeg) || math.IsInf(o.CreaseDeg, 0) || o.CreaseDeg < 0 || o.CreaseDeg > 180 {
		return fmt.Errorf("meshflip: crease-deg must be in [0, 180], got %v", o.CreaseDeg)
	}
	return nil
}

type mflpPrimRef struct {
	part *scenemodel.Part
	// drawable and partIndex locate part, for its morph targets.
	drawable   *scenemodel.Drawable
	partIndex  int
	hasWM      bool
	wm         math3d.Mat4
	vertOffset int
	worldPos   [][3]float64
	triCount   int
}

type mflpCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mflpDSU struct {
	parent []int
	rank   []uint8
}

func mflpNewDSU(n int) *mflpDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &mflpDSU{parent: p, rank: make([]uint8, n)}
}

func (d *mflpDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *mflpDSU) Union(a, b int) {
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

type mflpShellInfo struct {
	centroidSum [3]float64
	vertCount   int
	centroid    [3]float64
	signedVol   float64
	triCount    int
	flip        bool
}

// FlipMeshBuilt orients triangle winding and vertex normals in b in place according to opts,
// preserving positions, UVs, vertex colors, materials, and skinning weights/joints.
func FlipMeshBuilt(b *scenemodel.Built, opts MeshFlipOptions) (MeshFlipReport, error) {
	if b == nil {
		return MeshFlipReport{}, errors.New("meshflip: nil built scene")
	}
	if err := mflpNormalizeOptions(&opts); err != nil {
		return MeshFlipReport{}, err
	}

	rep := MeshFlipReport{
		Mode:             opts.Mode,
		WeldTol:          opts.WeldTol,
		RecomputeNormals: opts.RecomputeNormals,
		CreaseDeg:        opts.CreaseDeg,
	}

	ident := math3d.Mat4Identity()
	prims := make([]mflpPrimRef, 0)
	totalVerts := 0
	totalTris := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm math3d.Mat4
		hasWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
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
				wpos[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			}
			tc := mflpTriCount(&p.Mesh)
			prims = append(prims, mflpPrimRef{
				part:       p,
				drawable:   d,
				partIndex:  pi,
				hasWM:      hasWM,
				wm:         wm,
				vertOffset: totalVerts,
				worldPos:   wpos,
				triCount:   tc,
			})
			totalVerts += n
			totalTris += tc
		}
	}

	rep.InputVertices = totalVerts
	rep.OutputVertices = totalVerts
	rep.TotalTriangles = totalTris
	if len(prims) == 0 || totalTris == 0 {
		return rep, nil
	}

	// Partition triangles into connected shells via position-welded vertex adjacency.
	dsu := mflpBuildWeldedDSU(prims, totalVerts, opts.WeldTol)

	rootToShell := make(map[int]int)
	shells := make([]mflpShellInfo, 0)

	// Assign sequential shell IDs in first-encounter triangle order.
	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh
		n := len(m.Positions)
		for t := range pr.triCount {
			i0, i1, i2 := mflpTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				continue
			}
			r := dsu.Find(pr.vertOffset + int(i0))
			sid, ok := rootToShell[r]
			if !ok {
				sid = len(shells)
				rootToShell[r] = sid
				shells = append(shells, mflpShellInfo{})
			}
			shells[sid].triCount++
		}
	}

	// Compute per-shell vertex centroids for translation-invariant signed volume precision.
	vertShell := make([]int, totalVerts)
	for i := range vertShell {
		vertShell[i] = -1
	}
	for pi := range prims {
		pr := &prims[pi]
		for i, wp := range pr.worldPos {
			gv := pr.vertOffset + i
			sid, ok := rootToShell[dsu.Find(gv)]
			if !ok {
				continue
			}
			vertShell[gv] = sid
			if mflpIsFinite3(wp) {
				sh := &shells[sid]
				sh.centroidSum[0] += wp[0]
				sh.centroidSum[1] += wp[1]
				sh.centroidSum[2] += wp[2]
				sh.vertCount++
			}
		}
	}
	for sid := range shells {
		sh := &shells[sid]
		if sh.vertCount > 0 {
			inv := 1.0 / float64(sh.vertCount)
			sh.centroid = [3]float64{
				sh.centroidSum[0] * inv,
				sh.centroidSum[1] * inv,
				sh.centroidSum[2] * inv,
			}
		}
	}

	// Accumulate exact signed volume sum(dot(v0 - c, cross(v1 - c, v2 - c)) / 6) per shell.
	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh
		n := len(m.Positions)
		for t := range pr.triCount {
			i0, i1, i2 := mflpTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				continue
			}
			sid := vertShell[pr.vertOffset+int(i0)]
			if sid < 0 {
				continue
			}
			v0 := pr.worldPos[i0]
			v1 := pr.worldPos[i1]
			v2 := pr.worldPos[i2]
			if !mflpIsFinite3(v0) || !mflpIsFinite3(v1) || !mflpIsFinite3(v2) {
				continue
			}
			c := shells[sid].centroid
			shells[sid].signedVol += mflpTriSignedVolumeRel(v0, v1, v2, c)
		}
	}

	// Decide which shells to flip based on mode.
	volBefore := 0.0
	volAfter := 0.0
	shellsFlipped := 0
	for sid := range shells {
		sh := &shells[sid]
		volBefore += sh.signedVol
		switch opts.Mode {
		case MeshFlipModeFlip:
			sh.flip = true
		case MeshFlipModeOutward:
			sh.flip = sh.signedVol < -mflpVolEps
		case MeshFlipModeInward:
			sh.flip = sh.signedVol > mflpVolEps
		}
		if sh.flip {
			shellsFlipped++
			volAfter -= sh.signedVol
		} else {
			volAfter += sh.signedVol
		}
	}

	// Apply triangle winding flips, normal/tangent flips, and optional normal recomputation.
	trisFlipped := 0
	outputVerts := 0
	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh
		n := len(m.Positions)
		primTrisFlipped := 0

		// Check if any triangle in this primitive will be flipped.
		primHasFlip := false
		for t := range pr.triCount {
			i0, i1, i2 := mflpTriIndices(m, t)
			if int(i0) >= n || int(i1) >= n || int(i2) >= n {
				continue
			}
			sid := vertShell[pr.vertOffset+int(i0)]
			if sid >= 0 && shells[sid].flip {
				primHasFlip = true
				break
			}
		}

		if primHasFlip {
			mflpEnsureIndices(m, pr.triCount)
			for t := range pr.triCount {
				base := t * 3
				i0, i1, i2 := m.Indices[base], m.Indices[base+1], m.Indices[base+2]
				if int(i0) >= n || int(i1) >= n || int(i2) >= n {
					continue
				}
				sid := vertShell[pr.vertOffset+int(i0)]
				if sid >= 0 && shells[sid].flip {
					m.Indices[base+1], m.Indices[base+2] = i2, i1
					primTrisFlipped++
				}
			}
		}
		trisFlipped += primTrisFlipped

		// Flip vertex normals (when not recomputing) and tangent handedness w -> -w.
		hasNormals := len(m.Normals) == n
		hasTangents := len(m.Tangents) == n
		var morphs []scenemodel.MorphTarget
		if hasNormals && !opts.RecomputeNormals {
			morphs = pr.drawable.MorphTargets(pr.partIndex)
		}
		morphFlipped := false
		if primHasFlip || opts.Mode == MeshFlipModeFlip {
			for i := range n {
				flipVert := opts.Mode == MeshFlipModeFlip
				if !flipVert {
					sid := vertShell[pr.vertOffset+i]
					flipVert = sid >= 0 && shells[sid].flip
				}
				if !flipVert {
					continue
				}
				if hasNormals && !opts.RecomputeNormals {
					m.Normals[i] = math3d.Vec3{
						X: mflpCleanZero(-m.Normals[i].X),
						Y: mflpCleanZero(-m.Normals[i].Y),
						Z: mflpCleanZero(-m.Normals[i].Z),
					}
					// A morph target's normal delta flips with the normal it adds to.
					for _, mt := range morphs {
						if len(mt.Normals) == n {
							mt.Normals[i] = math3d.Vec3{X: mflpCleanZero(-mt.Normals[i].X), Y: mflpCleanZero(-mt.Normals[i].Y), Z: mflpCleanZero(-mt.Normals[i].Z)}
							morphFlipped = true
						}
					}
				}
				if hasTangents {
					m.Tangents[i].W = mflpCleanZero(-m.Tangents[i].W)
				}
			}
		}
		if morphFlipped {
			if err := pr.drawable.SetMorphTargets(pr.partIndex, morphs); err != nil {
				return MeshFlipReport{}, fmt.Errorf("meshflip: %w", err)
			}
		}

		if opts.RecomputeNormals {
			mflpRecomputePartNormals(pr.part, opts.WeldTol, opts.CreaseDeg)
		}

		// Keep LOD meshes synchronized when the entire primitive was flipped.
		if primTrisFlipped == pr.triCount && pr.triCount > 0 {
			for li := range pr.part.LODs {
				mflpFlipLODMesh(&pr.part.LODs[li].Mesh, opts)
			}
		}

		outputVerts += len(m.Positions)
	}

	rep.OutputVertices = outputVerts
	rep.TotalShells = len(shells)
	rep.ShellsFlipped = shellsFlipped
	rep.TrianglesFlipped = trisFlipped
	rep.SignedVolumeBefore = mflpCleanZero64(volBefore)
	rep.SignedVolumeAfter = mflpCleanZero64(volAfter)
	return rep, nil
}

// FlipMeshGLB loads inPath, orients triangle winding and normals according to opts,
// and writes the resulting deterministic GLB atomically to outPath.
func FlipMeshGLB(inPath, outPath string, opts MeshFlipOptions) (MeshFlipReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshFlipReport{}, errors.New("meshflip: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshFlipReport{}, errors.New("meshflip: output path is required")
	}
	if err := mflpNormalizeOptions(&opts); err != nil {
		return MeshFlipReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshFlipReport{}, fmt.Errorf("meshflip: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshFlipReport{}, fmt.Errorf("meshflip: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshFlipReport{}, fmt.Errorf("meshflip: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshFlipReport{}, fmt.Errorf("meshflip: load %s: %s", inPath, d.Message)
			}
		}
		return MeshFlipReport{}, fmt.Errorf("meshflip: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := FlipMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshFlipReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshFlipReport{}, fmt.Errorf("meshflip: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFlipReport{}, fmt.Errorf("meshflip: mkdir: %w", err)
	}
	if err := mflpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFlipReport{}, fmt.Errorf("meshflip: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mflpBuildWeldedDSU(prims []mflpPrimRef, totalVerts int, weldTol float64) *mflpDSU {
	dsu := mflpNewDSU(totalVerts)
	allPos := make([][3]float64, totalVerts)

	invCell := 1.0 / weldTol
	tolSq := weldTol * weldTol
	grid := make(map[mflpCellKey][]int, totalVerts)

	for pi := range prims {
		pr := &prims[pi]
		for i, wp := range pr.worldPos {
			gv := pr.vertOffset + i
			allPos[gv] = wp
			if !mflpIsFinite3(wp) {
				continue
			}
			cell := mflpCellOf(wp, invCell)
			matched := false
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						nb := mflpCellKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
						for _, repGV := range grid[nb] {
							if mflpDistSq3(wp, allPos[repGV]) <= tolSq {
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

	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh
		n := len(m.Positions)
		for t := range pr.triCount {
			i0, i1, i2 := mflpTriIndices(m, t)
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
	return dsu
}

type mflpCornerRef struct {
	tri      int
	corner   int
	origVert uint32
	angle    float64
}

type mflpNormSlot struct {
	normal  [3]float64
	vertIdx uint32
}

// mflpRecomputePartNormals recalculates angle-weighted smooth/creased vertex normals in local space.
// When a shared vertex straddles a sharp crease (> creaseDeg), it is split cleanly while preserving
// all vertex attributes (positions, UVs, UV2s, tangents, vertex colors, and skinning joints/weights).
func mflpRecomputePartNormals(p *scenemodel.Part, weldTol, creaseDeg float64) {
	m := &p.Mesh
	n := len(m.Positions)
	tc := mflpTriCount(m)
	if n == 0 || tc == 0 {
		return
	}
	mflpEnsureIndices(m, tc)

	// Weld local vertex positions within this primitive so already-split vertices can still
	// smooth across faces whose dihedral angle is <= creaseDeg.
	dsu := mflpNewDSU(n)
	invCell := 1.0 / weldTol
	tolSq := weldTol * weldTol
	grid := make(map[mflpCellKey][]int, n)
	lpos := make([][3]float64, n)
	for i, pos := range m.Positions {
		lp := [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
		lpos[i] = lp
		if !mflpIsFinite3(lp) {
			continue
		}
		cell := mflpCellOf(lp, invCell)
		matched := false
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					nb := mflpCellKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
					for _, repV := range grid[nb] {
						if mflpDistSq3(lp, lpos[repV]) <= tolSq {
							dsu.Union(i, repV)
							matched = true
						}
					}
				}
			}
		}
		if !matched {
			grid[cell] = append(grid[cell], i)
		}
	}

	faceNorms := make([][3]float64, tc)
	faceValid := make([]bool, tc)
	weldCorners := make(map[int][]mflpCornerRef, n)

	for t := range tc {
		base := t * 3
		i0, i1, i2 := m.Indices[base], m.Indices[base+1], m.Indices[base+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := lpos[i0], lpos[i1], lpos[i2]
		e01 := mflpSub3(p1, p0)
		e02 := mflpSub3(p2, p0)
		fn, ok := mflpNormalize3(mflpCross3(e01, e02))
		faceNorms[t] = fn
		faceValid[t] = ok

		a0 := mflpCornerAngle(p0, p1, p2)
		a1 := mflpCornerAngle(p1, p2, p0)
		a2 := mflpCornerAngle(p2, p0, p1)
		verts := [3]uint32{i0, i1, i2}
		angles := [3]float64{a0, a1, a2}
		for c := range 3 {
			root := dsu.Find(int(verts[c]))
			weldCorners[root] = append(weldCorners[root], mflpCornerRef{
				tri:      t,
				corner:   c,
				origVert: verts[c],
				angle:    angles[c],
			})
		}
	}

	cosThresh := math.Cos(creaseDeg * math.Pi / 180.0)
	if len(m.Normals) != n {
		newNorms := make([]math3d.Vec3, n)
		for i := range newNorms {
			newNorms[i] = math3d.Vec3{Y: 1}
		}
		m.Normals = newNorms
	}

	hasUVs := len(m.UVs) == n
	hasUV2s := len(m.UV2s) == n
	hasTangents := len(m.Tangents) == n
	hasColors := len(m.Colors) == n
	hasLinColors := len(m.LinearColors) == n
	hasVtxColors := len(p.VertexColors) == n
	hasSkin := p.Skin != nil && len(p.Skin.Joints) == n && len(p.Skin.Weights) == n

	// Track normal slots assigned to each original vertex index so we only split when needed.
	vertSlots := make([][]mflpNormSlot, n)

	for t := range tc {
		base := t * 3
		for c := range 3 {
			origV := m.Indices[base+c]
			if int(origV) >= n {
				continue
			}
			root := dsu.Find(int(origV))
			group := weldCorners[root]

			var sum [3]float64
			if faceValid[t] {
				fn := faceNorms[t]
				for _, other := range group {
					if !faceValid[other.tri] {
						continue
					}
					if other.tri == t || mflpDot3(fn, faceNorms[other.tri]) >= cosThresh-mflpCosEps {
						w := other.angle
						if w <= 0 {
							w = 1e-6
						}
						on := faceNorms[other.tri]
						sum[0] += on[0] * w
						sum[1] += on[1] * w
						sum[2] += on[2] * w
					}
				}
			}

			norm, ok := mflpNormalize3(sum)
			if !ok {
				if faceValid[t] {
					norm = faceNorms[t]
				} else {
					on := m.Normals[origV]
					if unit, ok2 := mflpNormalize3([3]float64{float64(on.X), float64(on.Y), float64(on.Z)}); ok2 {
						norm = unit
					} else {
						norm = [3]float64{0, 1, 0}
					}
				}
			}

			slots := vertSlots[origV]
			matchedIdx := -1
			for si := range slots {
				if mflpDistSq3(slots[si].normal, norm) <= mflpNormEqTol*mflpNormEqTol {
					matchedIdx = si
					break
				}
			}

			var targetVert uint32
			if matchedIdx >= 0 {
				targetVert = slots[matchedIdx].vertIdx
			} else if len(slots) == 0 {
				targetVert = origV
				m.Normals[origV] = mflpVec3(norm)
				vertSlots[origV] = append(slots, mflpNormSlot{normal: norm, vertIdx: origV})
			} else {
				targetVert = uint32(len(m.Positions))
				m.Positions = append(m.Positions, m.Positions[origV])
				m.Normals = append(m.Normals, mflpVec3(norm))
				if hasUVs {
					m.UVs = append(m.UVs, m.UVs[origV])
				}
				if hasUV2s {
					m.UV2s = append(m.UV2s, m.UV2s[origV])
				}
				if hasTangents {
					m.Tangents = append(m.Tangents, m.Tangents[origV])
				}
				if hasColors {
					m.Colors = append(m.Colors, m.Colors[origV])
				}
				if hasLinColors {
					m.LinearColors = append(m.LinearColors, m.LinearColors[origV])
				}
				if hasVtxColors {
					p.VertexColors = append(p.VertexColors, p.VertexColors[origV])
				}
				if hasSkin {
					p.Skin.Joints = append(p.Skin.Joints, p.Skin.Joints[origV])
					p.Skin.Weights = append(p.Skin.Weights, p.Skin.Weights[origV])
				}
				vertSlots[origV] = append(slots, mflpNormSlot{normal: norm, vertIdx: targetVert})
			}
			m.Indices[base+c] = targetVert
		}
	}
}

func mflpFlipLODMesh(m *render3d.Mesh, opts MeshFlipOptions) {
	n := len(m.Positions)
	tc := mflpTriCount(m)
	if n == 0 || tc == 0 {
		return
	}
	mflpEnsureIndices(m, tc)
	for t := range tc {
		base := t * 3
		m.Indices[base+1], m.Indices[base+2] = m.Indices[base+2], m.Indices[base+1]
	}
	if len(m.Normals) == n && !opts.RecomputeNormals {
		for i := range n {
			m.Normals[i] = math3d.Vec3{
				X: mflpCleanZero(-m.Normals[i].X),
				Y: mflpCleanZero(-m.Normals[i].Y),
				Z: mflpCleanZero(-m.Normals[i].Z),
			}
		}
	}
	if len(m.Tangents) == n {
		for i := range n {
			m.Tangents[i].W = mflpCleanZero(-m.Tangents[i].W)
		}
	}
	if opts.RecomputeNormals {
		tmpPart := scenemodel.Part{Mesh: *m}
		mflpRecomputePartNormals(&tmpPart, opts.WeldTol, opts.CreaseDeg)
		*m = tmpPart.Mesh
	}
}

func mflpTriCount(m *render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mflpTriIndices(m *render3d.Mesh, tri int) (uint32, uint32, uint32) {
	base := tri * 3
	if len(m.Indices) >= base+3 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func mflpEnsureIndices(m *render3d.Mesh, tc int) {
	if len(m.Indices) >= tc*3 {
		return
	}
	idx := make([]uint32, tc*3)
	for i := range idx {
		idx[i] = uint32(i)
	}
	m.Indices = idx
}

func mflpTriSignedVolumeRel(v0, v1, v2, origin [3]float64) float64 {
	a := mflpSub3(v0, origin)
	b := mflpSub3(v1, origin)
	c := mflpSub3(v2, origin)
	return mflpDot3(a, mflpCross3(b, c)) / 6.0
}

func mflpCornerAngle(p, a, b [3]float64) float64 {
	u, okU := mflpNormalize3(mflpSub3(a, p))
	v, okV := mflpNormalize3(mflpSub3(b, p))
	if !okU || !okV {
		return 0
	}
	d := mflpDot3(u, v)
	if d > 1 {
		d = 1
	} else if d < -1 {
		d = -1
	}
	return math.Acos(d)
}

func mflpCellOf(p [3]float64, invCell float64) mflpCellKey {
	return mflpCellKey{
		X: int64(math.Floor(p[0] * invCell)),
		Y: int64(math.Floor(p[1] * invCell)),
		Z: int64(math.Floor(p[2] * invCell)),
	}
}

func mflpSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mflpDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mflpCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mflpDistSq3(a, b [3]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	dz := a[2] - b[2]
	return dx*dx + dy*dy + dz*dz
}

func mflpNormalize3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= mflpMinNormLen || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mflpIsFinite3(v [3]float64) bool {
	return !math.IsNaN(v[0]) && !math.IsInf(v[0], 0) &&
		!math.IsNaN(v[1]) && !math.IsInf(v[1], 0) &&
		!math.IsNaN(v[2]) && !math.IsInf(v[2], 0)
}

func mflpVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{
		X: mflpCleanZero(float32(v[0])),
		Y: mflpCleanZero(float32(v[1])),
		Z: mflpCleanZero(float32(v[2])),
	}
}

func mflpCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mflpCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mflpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshflip-*.tmp")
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
