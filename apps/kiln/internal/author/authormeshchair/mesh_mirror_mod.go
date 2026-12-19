package authormeshchair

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
	// DefaultMeshMirrorAxes is the default symmetry axis selection for MirrorMeshBuilt and MirrorMeshGLB.
	DefaultMeshMirrorAxes = "x"
	// DefaultMeshMirrorMergeThreshold is the default center-plane snap/clip threshold in metres.
	DefaultMeshMirrorMergeThreshold = 0.001

	mmirModMinWeldTol = 1e-5
	mmirModMinNormLen = 1e-12
)

// MeshMirrorOptions configures MirrorMeshBuilt and MirrorMeshGLB.
type MeshMirrorOptions struct {
	// Axes is a non-empty combination of x, y and z (default "x", e.g. "x", "xz", "xyz").
	Axes string
	// Plane is the mirror plane offset coordinate along the mirrored axis (default 0.0).
	Plane float64
	// Clip snaps vertices within MergeThreshold of the mirror plane onto the exact mirror plane.
	Clip bool
	// MergeThreshold is the snap/clip distance to the mirror plane in metres (>= 0, default 0.001).
	MergeThreshold float64
	// MergeThresholdSet distinguishes an explicit MergeThreshold of 0 from an unset zero value.
	MergeThresholdSet bool
	// FlipU mirrors TEXCOORD_0.u -> 1.0 - u on mirrored copies.
	FlipU bool
	// FlipV mirrors TEXCOORD_0.v -> 1.0 - v on mirrored copies.
	FlipV bool
	// RecomputeNormals recomputes smooth angle-weighted normals across the seam after mirroring.
	RecomputeNormals bool
	// Bones selects whether mirrored copies of a skinned part bind to the opposite-side joints; the zero value rebinds copies mirrored across X, so with several axes only the copies reflected across X once are rebound.
	Bones MirrorBones
}

// DefaultMeshMirrorOptions returns the default Mirror Modifier options.
func DefaultMeshMirrorOptions() MeshMirrorOptions {
	return MeshMirrorOptions{
		Axes:              DefaultMeshMirrorAxes,
		Plane:             0.0,
		Clip:              false,
		MergeThreshold:    DefaultMeshMirrorMergeThreshold,
		MergeThresholdSet: true,
		FlipU:             false,
		FlipV:             false,
		RecomputeNormals:  false,
	}
}

// ParseMeshMirrorAxes validates and normalizes a combination of x, y, z mirror axes.
func ParseMeshMirrorAxes(s string) (string, error) {
	raw := strings.ToLower(strings.TrimSpace(s))
	if raw == "" {
		return "", errors.New("meshmirror: axes must be a non-empty combination of x, y, z")
	}
	var seen [3]bool
	var out strings.Builder
	out.Grow(len(raw))
	for i := range len(raw) {
		c := raw[i]
		var idx int
		switch c {
		case 'x':
			idx = 0
		case 'y':
			idx = 1
		case 'z':
			idx = 2
		default:
			return "", fmt.Errorf("meshmirror: invalid axis %q in %q (want combination of x, y, z)", string(c), s)
		}
		if seen[idx] {
			return "", fmt.Errorf("meshmirror: duplicate axis %q in %q", string(c), s)
		}
		seen[idx] = true
		out.WriteByte(c)
	}
	return out.String(), nil
}

// MeshMirrorReport summarizes a MirrorMeshBuilt or MirrorMeshGLB run.
type MeshMirrorReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesBefore      int        `json:"verticesBefore"`
	VerticesAfter       int        `json:"verticesAfter"`
	TrianglesBefore     int        `json:"trianglesBefore"`
	TrianglesAfter      int        `json:"trianglesAfter"`
	Axes                string     `json:"axes"`
	Plane               float64    `json:"plane"`
	VerticesClipped     int        `json:"verticesClipped"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
	MirrorBonesReport
}

func mmirModNormalizeOptions(o *MeshMirrorOptions) error {
	if strings.TrimSpace(o.Axes) == "" {
		o.Axes = DefaultMeshMirrorAxes
	} else {
		axes, err := ParseMeshMirrorAxes(o.Axes)
		if err != nil {
			return err
		}
		o.Axes = axes
	}
	if !mmirModIsFinite(o.Plane) {
		return fmt.Errorf("meshmirror: plane must be finite, got %v", o.Plane)
	}
	if !o.MergeThresholdSet && o.MergeThreshold == 0 {
		o.MergeThreshold = DefaultMeshMirrorMergeThreshold
	}
	if !mmirModIsFinite(o.MergeThreshold) || o.MergeThreshold < 0 {
		return fmt.Errorf("meshmirror: merge-threshold must be >= 0 and finite, got %v", o.MergeThreshold)
	}
	return nil
}

type mmirModPrimRef struct {
	part     *scenemodel.Part
	jointMap []uint16
	hasWM    bool
	wm       math3d.Mat4
	invWM    math3d.Mat4
	hasInvWM bool
}

// MirrorMeshBuilt applies Blender-style mirror symmetry across opts.Axes to all mesh primitives
// in b in place, preserving materials and vertex attributes, reversing mirrored triangle winding
// so normals remain outward, and optionally clipping seam vertices, flipping UVs, and recomputing
// smooth normals across the center seam.
func MirrorMeshBuilt(b *scenemodel.Built, opts MeshMirrorOptions) (MeshMirrorReport, error) {
	if b == nil {
		return MeshMirrorReport{}, errors.New("meshmirror: nil built scene")
	}
	if err := mmirModNormalizeOptions(&opts); err != nil {
		return MeshMirrorReport{}, err
	}

	rep := MeshMirrorReport{
		Axes:  opts.Axes,
		Plane: mmirModCleanZero64(opts.Plane),
	}

	axisIndices := make([]int, len(opts.Axes))
	for i := range len(opts.Axes) {
		switch opts.Axes[i] {
		case 'x':
			axisIndices[i] = 0
		case 'y':
			axisIndices[i] = 1
		case 'z':
			axisIndices[i] = 2
		}
	}

	bones := NewMirrorBoneMaps(opts.Bones, &rep.MirrorBonesReport)
	ident := math3d.Mat4Identity()
	prims := make([]mmirModPrimRef, 0)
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
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			prims = append(prims, mmirModPrimRef{
				part:     p,
				jointMap: bones.Part(d, p, axisIndices...),
				hasWM:    hasWM,
				wm:       wm,
				invWM:    invWM,
				hasInvWM: hasInvWM,
			})
		}
	}

	rep.PrimitivesProcessed = len(prims)
	if len(prims) == 0 {
		return rep, nil
	}

	var bMin, bMax [3]float64
	hasBounds := false

	for pi := range prims {
		pr := &prims[pi]
		p := pr.part
		rep.VerticesBefore += len(p.Mesh.Positions)
		rep.TrianglesBefore += mmirModTriCount(&p.Mesh)

		clipped, remapped := mmirModMirrorPart(p, axisIndices, opts, pr.jointMap, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
		rep.VerticesClipped += clipped
		rep.RemappedVertices += remapped

		for li := range p.LODs {
			lodPart := mirrorLODPart(p, &p.LODs[li])
			mmirModMirrorPart(&lodPart, axisIndices, opts, pr.jointMap, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			setMirroredLOD(&p.LODs[li], &lodPart)
		}

		rep.VerticesAfter += len(p.Mesh.Positions)
		rep.TrianglesAfter += mmirModTriCount(&p.Mesh)

		for _, pos := range p.Mesh.Positions {
			wp := pos
			if pr.hasWM {
				wp = pr.wm.TransformPoint(pos)
			}
			if mmirModIsFiniteVec3(wp) {
				mmirModIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &bMin, &bMax, &hasBounds)
			}
		}
	}

	if hasBounds {
		rep.BoundsMin = mmirModCleanVec3_64(bMin)
		rep.BoundsMax = mmirModCleanVec3_64(bMax)
	}
	return rep, nil
}

// MirrorMeshGLB loads inPath, mirrors all mesh primitives according to opts,
// and writes the resulting deterministic GLB atomically to outPath.
func MirrorMeshGLB(inPath, outPath string, opts MeshMirrorOptions) (MeshMirrorReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshMirrorReport{}, errors.New("meshmirror: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshMirrorReport{}, errors.New("meshmirror: output path is required")
	}
	if err := mmirModNormalizeOptions(&opts); err != nil {
		return MeshMirrorReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshMirrorReport{}, fmt.Errorf("meshmirror: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshMirrorReport{}, fmt.Errorf("meshmirror: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshMirrorReport{}, fmt.Errorf("meshmirror: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshMirrorReport{}, fmt.Errorf("meshmirror: load %s: %s", inPath, d.Message)
			}
		}
		return MeshMirrorReport{}, fmt.Errorf("meshmirror: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := MirrorMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshMirrorReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshMirrorReport{}, fmt.Errorf("meshmirror: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMirrorReport{}, fmt.Errorf("meshmirror: mkdir: %w", err)
	}
	if err := mmirModWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMirrorReport{}, fmt.Errorf("meshmirror: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// mmirModMirrorPart mirrors p across each of axisIndices in turn, every pass copying the copies of the passes before it, and returns the vertices clipped and the mirrored vertices rebound to opposite-side joints; jointMap is applied on the axes opts.Bones rebinds, so a copy reflected across X once ends on the opposite bones and one reflected only across Y or Z keeps the original's.
func mmirModMirrorPart(p *scenemodel.Part, axisIndices []int, opts MeshMirrorOptions, jointMap []uint16, hasWM, hasInvWM bool, wm, invWM math3d.Mat4) (int, int) {
	m := &p.Mesh
	if len(m.Positions) == 0 {
		return 0, 0
	}
	tc := mmirModTriCount(m)
	if tc > 0 {
		mmirModEnsureIndices(m, tc)
	}

	totalClipped, totalRemapped := 0, 0
	for _, axis := range axisIndices {
		var jm []uint16
		if opts.Bones.remaps(axis) {
			jm = jointMap
		}
		clipped, remapped := mmirModMirrorPartOnce(p, axis, opts, jm, hasWM, hasInvWM, wm, invWM)
		totalClipped += clipped
		totalRemapped += remapped
	}

	if opts.RecomputeNormals && len(m.Positions) > 0 && mmirModTriCount(m) > 0 {
		weldTol := opts.MergeThreshold
		if weldTol < mmirModMinWeldTol {
			weldTol = mmirModMinWeldTol
		}
		mmirModRecomputeSmoothNormals(m, weldTol)
	}
	return totalClipped, totalRemapped
}

func mmirModMirrorPartOnce(p *scenemodel.Part, axis int, opts MeshMirrorOptions, jointMap []uint16, hasWM, hasInvWM bool, wm, invWM math3d.Mat4) (int, int) {
	m := &p.Mesh
	origV := len(m.Positions)
	if origV == 0 {
		return 0, 0
	}
	origT := len(m.Indices) / 3

	clipped := 0
	if opts.Clip {
		for i := range origV {
			wp := m.Positions[i]
			if hasWM {
				wp = wm.TransformPoint(wp)
			}
			coord := mmirModGetAxis(wp, axis)
			if math.Abs(coord-opts.Plane) <= opts.MergeThreshold {
				snapped := mmirModSetAxis(wp, axis, float32(opts.Plane))
				if hasWM && hasInvWM {
					snapped = invWM.TransformPoint(snapped)
				}
				m.Positions[i] = mmirModCleanVec3(snapped)
				clipped++
			}
		}
	}

	hasNormals := len(m.Normals) == origV
	hasUVs := len(m.UVs) == origV
	hasUV2s := len(m.UV2s) == origV
	hasTangents := len(m.Tangents) == origV
	hasColors := len(m.Colors) == origV
	hasLinColors := len(m.LinearColors) == origV
	hasVtxColors := len(p.VertexColors) == origV
	hasSkin := p.Skin != nil && len(p.Skin.Joints) == origV && len(p.Skin.Weights) == origV

	newPositions := make([]math3d.Vec3, origV*2)
	copy(newPositions, m.Positions)
	seamDist := make([]float64, origV)
	for i := range origV {
		wp := m.Positions[i]
		if hasWM {
			wp = wm.TransformPoint(wp)
		}
		coord := mmirModGetAxis(wp, axis)
		seamDist[i] = math.Abs(coord - opts.Plane)
		mp := mmirModSetAxis(wp, axis, float32(2.0*opts.Plane-coord))
		if hasWM && hasInvWM {
			mp = invWM.TransformPoint(mp)
		}
		newPositions[origV+i] = mmirModCleanVec3(mp)
	}
	m.Positions = newPositions

	if hasNormals {
		newNormals := make([]math3d.Vec3, origV*2)
		copy(newNormals, m.Normals)
		for i := range origV {
			n := m.Normals[i]
			if hasWM && hasInvWM {
				wn := mmirModTransformDir(wm, n)
				wn = mmirModNegateAxis(wn, axis)
				n = mmirModNormalizeVec3(mmirModTransformDir(invWM, wn), n)
			} else {
				n = mmirModNegateAxis(n, axis)
			}
			newNormals[origV+i] = mmirModCleanVec3(n)
		}
		m.Normals = newNormals
	}

	if hasUVs {
		newUVs := make([]math3d.Vec2, origV*2)
		copy(newUVs, m.UVs)
		for i := range origV {
			uv := m.UVs[i]
			if opts.FlipU {
				uv.X = mmirModCleanZero(1.0 - uv.X)
			}
			if opts.FlipV {
				uv.Y = mmirModCleanZero(1.0 - uv.Y)
			}
			newUVs[origV+i] = uv
		}
		m.UVs = newUVs
	}

	if hasUV2s {
		newUV2s := make([]math3d.Vec2, origV*2)
		copy(newUV2s, m.UV2s)
		copy(newUV2s[origV:], m.UV2s)
		m.UV2s = newUV2s
	}

	if hasTangents {
		newTangents := make([]math3d.Vec4, origV*2)
		copy(newTangents, m.Tangents)
		for i := range origV {
			t := m.Tangents[i]
			dir := math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}
			if hasWM && hasInvWM {
				wdir := mmirModTransformDir(wm, dir)
				wdir = mmirModNegateAxis(wdir, axis)
				dir = mmirModNormalizeVec3(mmirModTransformDir(invWM, wdir), dir)
			} else {
				dir = mmirModNegateAxis(dir, axis)
			}
			dir = mmirModCleanVec3(dir)
			w := mmirModCleanZero(-t.W)
			newTangents[origV+i] = math3d.Vec4{X: dir.X, Y: dir.Y, Z: dir.Z, W: w}
		}
		m.Tangents = newTangents
	}

	if hasColors {
		m.Colors = append(m.Colors, m.Colors[:origV]...)
	}

	if hasLinColors {
		m.LinearColors = append(m.LinearColors, m.LinearColors[:origV]...)
	}

	if hasVtxColors {
		p.VertexColors = append(p.VertexColors, p.VertexColors[:origV]...)
	}

	remapped := 0
	if hasSkin {
		p.Skin.Joints = append(p.Skin.Joints, p.Skin.Joints[:origV]...)
		p.Skin.Weights = append(p.Skin.Weights, p.Skin.Weights[:origV]...)
		if jointMap != nil {
			for i := range origV {
				// A copy within the merge threshold of the plane coincides with its original, so it keeps the original's joints and the seam does not tear.
				if seamDist[i] <= opts.MergeThreshold {
					continue
				}
				if MirrorRemapJoints(&p.Skin.Joints[origV+i], p.Skin.Weights[origV+i], jointMap) {
					remapped++
				}
			}
		}
	}

	if origT > 0 {
		offset := uint32(origV)
		newIndices := make([]uint32, origT*6)
		copy(newIndices, m.Indices[:origT*3])
		for t := range origT {
			src := t * 3
			dst := (origT + t) * 3
			i0 := m.Indices[src]
			i1 := m.Indices[src+1]
			i2 := m.Indices[src+2]
			// Reverse triangle winding (i0, i1, i2) -> (i0, i2, i1) so mirrored face normals stay outward.
			newIndices[dst] = offset + i0
			newIndices[dst+1] = offset + i2
			newIndices[dst+2] = offset + i1
		}
		m.Indices = newIndices
	}

	return clipped, remapped
}

type mmirModCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mmirModDSU struct {
	parent []int
	rank   []uint8
}

func mmirModNewDSU(n int) *mmirModDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &mmirModDSU{parent: p, rank: make([]uint8, n)}
}

func (d *mmirModDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *mmirModDSU) Union(a, b int) {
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

// mmirModRecomputeSmoothNormals computes angle-weighted smooth vertex normals across spatially
// welded vertex positions (so coincident vertices on the mirror seam share smooth normals).
func mmirModRecomputeSmoothNormals(m *render3d.Mesh, weldTol float64) {
	n := len(m.Positions)
	tc := len(m.Indices) / 3
	if n == 0 || tc == 0 {
		return
	}

	dsu := mmirModNewDSU(n)
	invCell := 1.0 / weldTol
	tolSq := weldTol * weldTol
	grid := make(map[mmirModCellKey][]int, n)
	lpos := make([][3]float64, n)
	for i, pos := range m.Positions {
		lp := [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
		lpos[i] = lp
		if !mmirModIsFinite3(lp) {
			continue
		}
		cell := mmirModCellKey{
			X: int64(math.Floor(lp[0] * invCell)),
			Y: int64(math.Floor(lp[1] * invCell)),
			Z: int64(math.Floor(lp[2] * invCell)),
		}
		matched := false
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					nb := mmirModCellKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
					for _, repV := range grid[nb] {
						if mmirModDistSq3(lp, lpos[repV]) <= tolSq {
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

	accum := make([][3]float64, n)
	for t := range tc {
		base := t * 3
		i0, i1, i2 := m.Indices[base], m.Indices[base+1], m.Indices[base+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := lpos[i0], lpos[i1], lpos[i2]
		e01 := mmirModSub3(p1, p0)
		e02 := mmirModSub3(p2, p0)
		fn, ok := mmirModNormalize3(mmirModCross3(e01, e02))
		if !ok {
			continue
		}
		a0 := mmirModCornerAngle(p0, p1, p2)
		a1 := mmirModCornerAngle(p1, p2, p0)
		a2 := mmirModCornerAngle(p2, p0, p1)
		verts := [3]uint32{i0, i1, i2}
		angles := [3]float64{a0, a1, a2}
		for c := range 3 {
			w := angles[c]
			if w <= 0 {
				w = 1e-6
			}
			r := dsu.Find(int(verts[c]))
			accum[r][0] += fn[0] * w
			accum[r][1] += fn[1] * w
			accum[r][2] += fn[2] * w
		}
	}

	outNorms := make([]math3d.Vec3, n)
	for i := range n {
		r := dsu.Find(i)
		if unit, ok := mmirModNormalize3(accum[r]); ok {
			outNorms[i] = math3d.Vec3{
				X: mmirModCleanZero(float32(unit[0])),
				Y: mmirModCleanZero(float32(unit[1])),
				Z: mmirModCleanZero(float32(unit[2])),
			}
		} else if len(m.Normals) == n {
			outNorms[i] = mmirModCleanVec3(m.Normals[i])
		} else {
			outNorms[i] = math3d.Vec3{Y: 1}
		}
	}
	m.Normals = outNorms
}

func mmirModTriCount(m *render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mmirModEnsureIndices(m *render3d.Mesh, tc int) {
	if len(m.Indices) >= tc*3 {
		return
	}
	idx := make([]uint32, tc*3)
	for i := range idx {
		idx[i] = uint32(i)
	}
	m.Indices = idx
}

func mmirModGetAxis(v math3d.Vec3, axis int) float64 {
	switch axis {
	case 1:
		return float64(v.Y)
	case 2:
		return float64(v.Z)
	default:
		return float64(v.X)
	}
}

func mmirModSetAxis(v math3d.Vec3, axis int, val float32) math3d.Vec3 {
	switch axis {
	case 1:
		v.Y = val
	case 2:
		v.Z = val
	default:
		v.X = val
	}
	return v
}

func mmirModNegateAxis(v math3d.Vec3, axis int) math3d.Vec3 {
	switch axis {
	case 1:
		v.Y = -v.Y
	case 2:
		v.Z = -v.Z
	default:
		v.X = -v.X
	}
	return v
}

func mmirModTransformDir(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	p0 := m.TransformPoint(math3d.Vec3{})
	p1 := m.TransformPoint(v)
	return math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
}

func mmirModNormalizeVec3(v, fallback math3d.Vec3) math3d.Vec3 {
	if u, ok := mmirModNormalize3([3]float64{float64(v.X), float64(v.Y), float64(v.Z)}); ok {
		return math3d.Vec3{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2])}
	}
	return fallback
}

func mmirModSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mmirModCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mmirModDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mmirModDistSq3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func mmirModNormalize3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if !mmirModIsFinite(l) || l <= mmirModMinNormLen {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mmirModCornerAngle(p, a, b [3]float64) float64 {
	u, ok1 := mmirModNormalize3(mmirModSub3(a, p))
	v, ok2 := mmirModNormalize3(mmirModSub3(b, p))
	if !ok1 || !ok2 {
		return 0
	}
	d := mmirModDot3(u, v)
	if d > 1 {
		d = 1
	} else if d < -1 {
		d = -1
	}
	return math.Acos(d)
}

func mmirModIncludeBounds(v [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = v
		*bMax = v
		*hasBounds = true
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

func mmirModIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmirModIsFinite3(v [3]float64) bool {
	return mmirModIsFinite(v[0]) && mmirModIsFinite(v[1]) && mmirModIsFinite(v[2])
}

func mmirModIsFiniteVec3(v math3d.Vec3) bool {
	return mmirModIsFinite(float64(v.X)) && mmirModIsFinite(float64(v.Y)) && mmirModIsFinite(float64(v.Z))
}

func mmirModCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mmirModCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mmirModCleanVec3(v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: mmirModCleanZero(v.X),
		Y: mmirModCleanZero(v.Y),
		Z: mmirModCleanZero(v.Z),
	}
}

func mmirModCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mmirModCleanZero64(v[0]),
		mmirModCleanZero64(v[1]),
		mmirModCleanZero64(v[2]),
	}
}

func mmirModWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshmirror-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
