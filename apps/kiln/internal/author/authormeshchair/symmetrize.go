package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultSymmetrizeWeldTol is the default seam snapping and welding tolerance in metres.
	DefaultSymmetrizeWeldTol = 1e-4

	symmPlaneSnapEps   = 1e-7
	symmMinTriArea     = 1e-13
	symmUVMatchEps     = 1e-5
	symmNormalMatchDot = 0.999
)

// SymmetrizeDir selects the symmetry axis and which source half is mirrored onto the opposite half.
type SymmetrizeDir string

const (
	SymmetrizeXToNegX SymmetrizeDir = "x-to-neg-x"
	SymmetrizeNegXToX SymmetrizeDir = "neg-x-to-x"
	SymmetrizeYToNegY SymmetrizeDir = "y-to-neg-y"
	SymmetrizeNegYToY SymmetrizeDir = "neg-y-to-y"
	SymmetrizeZToNegZ SymmetrizeDir = "z-to-neg-z"
	SymmetrizeNegZToZ SymmetrizeDir = "neg-z-to-z"
)

// ListSymmetrizeDirs returns the supported canonical symmetrize directions in deterministic order.
func ListSymmetrizeDirs() []SymmetrizeDir {
	return []SymmetrizeDir{
		SymmetrizeXToNegX,
		SymmetrizeNegXToX,
		SymmetrizeYToNegY,
		SymmetrizeNegYToY,
		SymmetrizeZToNegZ,
		SymmetrizeNegZToZ,
	}
}

// ParseSymmetrizeDir validates a symmetrize direction string.
func ParseSymmetrizeDir(s string) (SymmetrizeDir, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(SymmetrizeXToNegX):
		return SymmetrizeXToNegX, nil
	case string(SymmetrizeNegXToX), "-x-to-x":
		return SymmetrizeNegXToX, nil
	case string(SymmetrizeYToNegY):
		return SymmetrizeYToNegY, nil
	case string(SymmetrizeNegYToY), "-y-to-y":
		return SymmetrizeNegYToY, nil
	case string(SymmetrizeZToNegZ):
		return SymmetrizeZToNegZ, nil
	case string(SymmetrizeNegZToZ), "-z-to-z":
		return SymmetrizeNegZToZ, nil
	default:
		return "", fmt.Errorf("unknown symmetrize direction %q (want x-to-neg-x, neg-x-to-x, y-to-neg-y, neg-y-to-y, z-to-neg-z or neg-z-to-z)", s)
	}
}

func symmDirectionAxis(dir SymmetrizeDir) (axisIdx int, sideSign float64) {
	switch dir {
	case SymmetrizeNegXToX:
		return 0, -1
	case SymmetrizeYToNegY:
		return 1, 1
	case SymmetrizeNegYToY:
		return 1, -1
	case SymmetrizeZToNegZ:
		return 2, 1
	case SymmetrizeNegZToZ:
		return 2, -1
	default:
		return 0, 1
	}
}

// SymmetrizeOptions configures SymmetrizeBuilt and SymmetrizeGLB.
type SymmetrizeOptions struct {
	Direction      SymmetrizeDir
	Offset         float64
	WeldTol        float64
	MirrorUV       bool
	RecalcTangents bool
	// Bones selects whether the mirrored half of a skinned part binds to the opposite-side joints; the zero value rebinds a half mirrored across X.
	Bones MirrorBones
}

// DefaultSymmetrizeOptions returns SymmetrizeOptions matching kiln symmetrize defaults.
func DefaultSymmetrizeOptions() SymmetrizeOptions {
	return SymmetrizeOptions{
		Direction:      SymmetrizeXToNegX,
		Offset:         0,
		WeldTol:        DefaultSymmetrizeWeldTol,
		MirrorUV:       false,
		RecalcTangents: true,
	}
}

func symmNormalizeOptions(o *SymmetrizeOptions) error {
	dir, err := ParseSymmetrizeDir(string(o.Direction))
	if err != nil {
		return fmt.Errorf("symmetrize: %w", err)
	}
	o.Direction = dir

	if math.IsNaN(o.Offset) || math.IsInf(o.Offset, 0) {
		return fmt.Errorf("symmetrize: offset must be finite, got %v", o.Offset)
	}
	if math.IsNaN(o.WeldTol) || math.IsInf(o.WeldTol, 0) || o.WeldTol < 0 {
		return fmt.Errorf("symmetrize: weld-tol must be finite and >= 0, got %v", o.WeldTol)
	}
	return nil
}

// SymmetrizeReport summarizes before/after geometry counts, welded seam vertices, and output bounds.
type SymmetrizeReport struct {
	Input              string        `json:"input,omitempty"`
	Output             string        `json:"output,omitempty"`
	Direction          SymmetrizeDir `json:"direction"`
	Offset             float64       `json:"offset"`
	VerticesBefore     int           `json:"verticesBefore"`
	VerticesAfter      int           `json:"verticesAfter"`
	TrianglesBefore    int           `json:"trianglesBefore"`
	TrianglesAfter     int           `json:"trianglesAfter"`
	SeamVerticesWelded int           `json:"seamVerticesWelded"`
	BoundsMin          [3]float64    `json:"boundsMin"`
	BoundsMax          [3]float64    `json:"boundsMax"`
	MirrorBonesReport
}

// SymmetrizeGLB loads a GLB from inPath, clips and mirrors it across the symmetry plane with seam welding,
// and writes the resulting watertight symmetrical GLB atomically to outPath.
func SymmetrizeGLB(inPath, outPath string, opts SymmetrizeOptions) (SymmetrizeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return SymmetrizeReport{}, errors.New("symmetrize: empty input path")
	}
	if strings.TrimSpace(outPath) == "" {
		return SymmetrizeReport{}, errors.New("symmetrize: empty output path")
	}
	if err := symmNormalizeOptions(&opts); err != nil {
		return SymmetrizeReport{}, err
	}

	absModel, err := filepath.Abs(inPath)
	if err != nil {
		return SymmetrizeReport{}, fmt.Errorf("symmetrize: resolve input path: %w", err)
	}
	if _, err := os.Stat(absModel); err != nil {
		return SymmetrizeReport{}, fmt.Errorf("symmetrize: stat input %s: %w", inPath, err)
	}

	mDir := filepath.Dir(absModel)
	mStem := symmSanitizeSlug(strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel)))
	if mStem == "" {
		mStem = "model"
	}
	wrapper := filepath.Join(mDir, "_kiln_symmetrize_wrapper.scene.yaml")
	sc, _, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absModel)), scenecore2.LoadOptions{FS: os.DirFS(mDir)})
	if err != nil || sc == nil || sc.Built == nil {
		if err != nil {
			return SymmetrizeReport{}, fmt.Errorf("symmetrize: load %s: %w", inPath, err)
		}
		return SymmetrizeReport{}, fmt.Errorf("symmetrize: failed to load %s", inPath)
	}

	rep, err := SymmetrizeBuilt(sc.Built, opts)
	if err != nil {
		return SymmetrizeReport{}, err
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return SymmetrizeReport{}, fmt.Errorf("symmetrize: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return SymmetrizeReport{}, fmt.Errorf("symmetrize: create output dir: %w", err)
	}
	if err := symmWriteFileAtomic(outPath, glbBytes); err != nil {
		return SymmetrizeReport{}, fmt.Errorf("symmetrize: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// SymmetrizeBuilt clips and mirrors every visible drawable part of b in place across the symmetry plane.
func SymmetrizeBuilt(b *scenemodel.Built, opts SymmetrizeOptions) (SymmetrizeReport, error) {
	if b == nil {
		return SymmetrizeReport{}, errors.New("symmetrize: nil built scene")
	}
	if err := symmNormalizeOptions(&opts); err != nil {
		return SymmetrizeReport{}, err
	}

	axisIdx, sideSign := symmDirectionAxis(opts.Direction)
	rep := SymmetrizeReport{
		Direction: opts.Direction,
		Offset:    opts.Offset,
	}
	bones := NewMirrorBoneMaps(opts.Bones, &rep.MirrorBonesReport)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !symmNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		var invWM math3d.Mat4
		useTransform := wm != math3d.Mat4Identity()
		if useTransform {
			var ok bool
			invWM, ok = wm.Inverse()
			if !ok {
				useTransform = false
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := symmNewMesh(p.Mesh, p.VertexColors, p.Skin)
			sm.jointMap = bones.Part(d, p, axisIdx)
			rep.VerticesBefore += len(sm.positions)
			rep.TrianglesBefore += len(sm.tris)

			welded := symmApplyMesh(&sm, axisIdx, sideSign, opts, useTransform, wm, invWM)

			p.Mesh, p.VertexColors, p.Skin = sm.symmToMesh()
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			// Each detail level is symmetrized like the base part, so coarser levels do not keep the discarded half.
			for li := range p.LODs {
				lod := &p.LODs[li]
				lsm := symmNewMesh(lod.Mesh, lod.VertexColors, lod.Skin)
				lsm.jointMap = sm.jointMap
				symmApplyMesh(&lsm, axisIdx, sideSign, opts, useTransform, wm, invWM)
				m, colors, skin := lsm.symmToMesh()
				if len(colors) == len(m.Positions) && len(m.LinearColors) == len(m.Positions) {
					m.LinearColors = colors
				}
				SetLODLevel(lod, m, colors, skin)
			}

			rep.VerticesAfter += len(p.Mesh.Positions)
			rep.TrianglesAfter += len(sm.tris)
			rep.SeamVerticesWelded += welded
			rep.RemappedVertices += sm.remappedVertices
		}
	}

	if bMin, bMax, ok := symmMeasureBuiltBounds(b); ok {
		rep.BoundsMin = bMin
		rep.BoundsMax = bMax
	}
	return rep, nil
}

type symmMesh struct {
	positions    []math3d.Vec3
	normals      []math3d.Vec3
	uvs          []math3d.Vec2
	uv2s         []math3d.Vec2
	colors       []core.Color
	linearColors []math3d.Vec4
	tangents     []math3d.Vec4
	vertexColors []math3d.Vec4
	skin         *scenemodel.PartSkin
	tris         [][3]uint32
	// jointMap, when set, maps each joint to its opposite-side joint for the mirrored half's influences; remappedVertices counts the mirrored vertices it moved.
	jointMap         []uint16
	remappedVertices int
}

func symmNewMesh(m render3d.Mesh, vertexColors []math3d.Vec4, skin *scenemodel.PartSkin) symmMesh {
	n := len(m.Positions)
	sm := symmMesh{
		positions: slices.Clone(m.Positions),
	}
	if len(m.Normals) == n {
		sm.normals = slices.Clone(m.Normals)
	}
	if len(m.UVs) == n {
		sm.uvs = slices.Clone(m.UVs)
	}
	if len(m.UV2s) == n {
		sm.uv2s = slices.Clone(m.UV2s)
	}
	if len(m.Colors) == n {
		sm.colors = slices.Clone(m.Colors)
	}
	if len(m.LinearColors) == n {
		sm.linearColors = slices.Clone(m.LinearColors)
	}
	if len(m.Tangents) == n {
		sm.tangents = slices.Clone(m.Tangents)
	}
	if len(vertexColors) == n {
		sm.vertexColors = slices.Clone(vertexColors)
	}
	if skin != nil && len(skin.Joints) == n && len(skin.Weights) == n {
		sm.skin = &scenemodel.PartSkin{
			Joints:  slices.Clone(skin.Joints),
			Weights: slices.Clone(skin.Weights),
		}
	}

	if len(m.Indices) >= 3 {
		nt := len(m.Indices) / 3
		sm.tris = make([][3]uint32, nt)
		for i := range nt {
			sm.tris[i] = [3]uint32{m.Indices[3*i], m.Indices[3*i+1], m.Indices[3*i+2]}
		}
	} else if n >= 3 {
		nt := n / 3
		sm.tris = make([][3]uint32, nt)
		for i := range nt {
			sm.tris[i] = [3]uint32{uint32(3 * i), uint32(3*i + 1), uint32(3*i + 2)}
		}
	}
	return sm
}

func (sm *symmMesh) symmToMesh() (render3d.Mesh, []math3d.Vec4, *scenemodel.PartSkin) {
	indices := make([]uint32, len(sm.tris)*3)
	for i, t := range sm.tris {
		indices[3*i] = t[0]
		indices[3*i+1] = t[1]
		indices[3*i+2] = t[2]
	}
	m := render3d.Mesh{
		Positions:    sm.positions,
		Normals:      sm.normals,
		UVs:          sm.uvs,
		UV2s:         sm.uv2s,
		Colors:       sm.colors,
		LinearColors: sm.linearColors,
		Tangents:     sm.tangents,
		Indices:      indices,
	}
	return m, sm.vertexColors, sm.skin
}

func symmApplyMesh(sm *symmMesh, axisIdx int, sideSign float64, opts SymmetrizeOptions, useTransform bool, wm, invWM math3d.Mat4) int {
	if len(sm.positions) == 0 || len(sm.tris) == 0 {
		return 0
	}

	snapEps := math.Max(opts.WeldTol, symmPlaneSnapEps)
	symmClipHalf(sm, axisIdx, opts.Offset, sideSign, snapEps, useTransform, wm, invWM)
	if len(sm.positions) == 0 || len(sm.tris) == 0 {
		return 0
	}

	welded := symmMirrorAndWeld(sm, axisIdx, opts, snapEps, useTransform, wm, invWM)
	if opts.RecalcTangents {
		symmRefreshTangents(sm)
	}
	return welded
}

// symmClipHalf clips all triangles in sm to the kept half-space sideSign*(worldCoord - offset) >= 0.
// Crossing triangles are split cleanly (1-in/2-out -> 1 tri, 2-in/1-out -> 2 tris, 1-in/1-on/1-out -> 1 tri)
// with interpolated attributes, and coplanar triangles on the symmetry plane are discarded to avoid internal walls.
func symmClipHalf(sm *symmMesh, axisIdx int, offset, sideSign, snapEps float64, useTransform bool, wm, invWM math3d.Mat4) {
	origN := len(sm.positions)
	if origN == 0 || len(sm.tris) == 0 {
		return
	}

	signed := make([]float64, origN)
	cls := make([]int8, origN)
	for i, p := range sm.positions {
		wp := symmLocalToWorldPos(p, useTransform, wm)
		s := sideSign * (symmVec3Axis64(wp, axisIdx) - offset)
		signed[i] = s
		switch {
		case s > snapEps:
			cls[i] = 1
		case s < -snapEps:
			cls[i] = -1
		default:
			cls[i] = 0
			sm.positions[i] = symmProjectLocalToPlane(p, axisIdx, offset, useTransform, wm, invWM)
		}
	}

	edgeCut := make(map[[2]uint32]uint32)
	cutEdge := func(a, b uint32) uint32 {
		key := symmEdgeKey(a, b)
		if idx, ok := edgeCut[key]; ok {
			return idx
		}
		lo, hi := key[0], key[1]
		sLo, sHi := signed[lo], signed[hi]
		t := 0.5
		if denom := sLo - sHi; math.Abs(denom) > 1e-18 {
			t = sLo / denom
		}
		idx := sm.symmAppendInterpolatedVertex(lo, hi, t, axisIdx, offset, useTransform, wm, invWM)
		edgeCut[key] = idx
		return idx
	}

	kept := make([][3]uint32, 0, len(sm.tris))
	appendTri := func(a, b, c uint32) {
		if a == b || b == c || c == a {
			return
		}
		if symmTriArea3D(sm.positions[a], sm.positions[b], sm.positions[c]) < symmMinTriArea {
			return
		}
		kept = append(kept, [3]uint32{a, b, c})
	}

	for _, tri := range sm.tris {
		v0, v1, v2 := tri[0], tri[1], tri[2]
		if int(v0) >= origN || int(v1) >= origN || int(v2) >= origN {
			continue
		}
		c0, c1, c2 := cls[v0], cls[v1], cls[v2]
		nIn, nOut := 0, 0
		for _, c := range [3]int8{c0, c1, c2} {
			if c > 0 {
				nIn++
			} else if c < 0 {
				nOut++
			}
		}

		if nIn == 0 {
			// Entirely on the discarded side or flat on the symmetry plane.
			continue
		}
		if nOut == 0 {
			// Entirely on the kept side (possibly touching the symmetry plane).
			appendTri(v0, v1, v2)
			continue
		}

		switch {
		case nIn == 1 && nOut == 1:
			// 1 IN, 1 ON, 1 OUT: rotate cyclically so v0 is IN.
			if c1 > 0 {
				v0, v1, v2 = v1, v2, v0
				c0, c1, c2 = c1, c2, c0
			} else if c2 > 0 {
				v0, v1, v2 = v2, v0, v1
				c0, c1, c2 = c2, c0, c1
			}
			if c1 == 0 {
				p20 := cutEdge(v2, v0)
				appendTri(v0, v1, p20)
			} else {
				p01 := cutEdge(v0, v1)
				appendTri(v0, p01, v2)
			}

		case nIn == 1 && nOut == 2:
			// 1 IN, 2 OUT: rotate cyclically so v0 is IN.
			if c1 > 0 {
				v0, v1, v2 = v1, v2, v0
			} else if c2 > 0 {
				v0, v1, v2 = v2, v0, v1
			}
			p01 := cutEdge(v0, v1)
			p02 := cutEdge(v0, v2)
			appendTri(v0, p01, p02)

		case nIn == 2 && nOut == 1:
			// 2 IN, 1 OUT: rotate cyclically so v0 is OUT.
			if c1 < 0 {
				v0, v1, v2 = v1, v2, v0
			} else if c2 < 0 {
				v0, v1, v2 = v2, v0, v1
			}
			p01 := cutEdge(v0, v1)
			p02 := cutEdge(v0, v2)
			appendTri(p01, v1, v2)
			appendTri(p01, v2, p02)
		}
	}

	sm.tris = kept
	symmCompactLooseVertices(sm)
}

func symmMirrorAndWeld(sm *symmMesh, axisIdx int, opts SymmetrizeOptions, snapEps float64, useTransform bool, wm, invWM math3d.Mat4) int {
	origVCount := len(sm.positions)
	origTCount := len(sm.tris)
	if origVCount == 0 || origTCount == 0 {
		return 0
	}

	uvEpsSq := symmUVMatchEps * symmUVMatchEps
	hasUV := len(sm.uvs) == origVCount
	hasNormal := len(sm.normals) == origVCount
	mirrorMap := make([]uint32, origVCount)
	welded := 0

	for i := range origVCount {
		p := sm.positions[i]
		wp := symmLocalToWorldPos(p, useTransform, wm)
		distToPlane := math.Abs(symmVec3Axis64(wp, axisIdx) - opts.Offset)

		var muv math3d.Vec2
		if hasUV {
			u := float64(sm.uvs[i].X)
			if opts.MirrorUV {
				u = 1.0 - u
			}
			muv = math3d.Vec2{X: float32(u), Y: sm.uvs[i].Y}
		}

		onSeam := distToPlane <= snapEps
		if onSeam {
			sm.positions[i] = symmProjectLocalToPlane(p, axisIdx, opts.Offset, useTransform, wm, invWM)
			if !hasUV || symmVec2DistSq64(sm.uvs[i], muv) <= uvEpsSq {
				mirrorMap[i] = uint32(i)
				welded++
				if hasNormal {
					sm.normals[i] = symmAlignSeamNormal(sm.normals[i], axisIdx, useTransform, wm, invWM)
				}
				continue
			}
		}

		mp := symmReflectLocalPos(p, axisIdx, opts.Offset, useTransform, wm, invWM)
		mi := sm.symmAppendMirroredVertex(uint32(i), mp, axisIdx, hasUV, muv, opts.MirrorUV, useTransform, wm, invWM)
		mirrorMap[i] = mi
		// A seam vertex's copy keeps the original's joints, so the seam it shares with it does not tear.
		if sm.jointMap != nil && sm.skin != nil && !onSeam && MirrorRemapJoints(&sm.skin.Joints[mi], sm.skin.Weights[mi], sm.jointMap) {
			sm.remappedVertices++
		}
	}

	for ti := range origTCount {
		t := sm.tris[ti]
		ma, mb, mc := mirrorMap[t[0]], mirrorMap[t[1]], mirrorMap[t[2]]
		if ma == mb || mb == mc || mc == ma {
			continue
		}
		// Reverse winding (i0, i1, i2) -> (i0, i2, i1) so outward orientation is preserved under reflection.
		sm.tris = append(sm.tris, [3]uint32{ma, mc, mb})
	}

	welded += symmWeldSeamVertices(sm, axisIdx, opts.Offset, opts.WeldTol, snapEps, useTransform, wm)
	return welded
}

// symmWeldSeamVertices merges coincident vertices lying on the symmetry plane within weldTol
// when their UVs and normals are compatible.
func symmWeldSeamVertices(sm *symmMesh, axisIdx int, offset, weldTol, snapEps float64, useTransform bool, wm math3d.Mat4) int {
	n := len(sm.positions)
	if n == 0 {
		return 0
	}
	eps := math.Max(weldTol, symmPlaneSnapEps)
	epsSq := eps * eps
	uvEpsSq := symmUVMatchEps * symmUVMatchEps
	hasUV := len(sm.uvs) == n
	hasUV2 := len(sm.uv2s) == n
	hasNormal := len(sm.normals) == n

	cellOf := func(p math3d.Vec3) [3]int64 {
		return [3]int64{
			int64(math.Floor(float64(p.X) / eps)),
			int64(math.Floor(float64(p.Y) / eps)),
			int64(math.Floor(float64(p.Z) / eps)),
		}
	}

	grid := make(map[[3]int64][]uint32)
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)
	welded := 0

	for i := range n {
		p := sm.positions[i]
		wp := symmLocalToWorldPos(p, useTransform, wm)
		if math.Abs(symmVec3Axis64(wp, axisIdx)-offset) > snapEps {
			outIdx := uint32(len(keepOrder))
			remap[i] = outIdx
			keepOrder = append(keepOrder, uint32(i))
			continue
		}

		c := cellOf(wp)
		best := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, outIdx := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if best >= 0 && int(outIdx) >= best {
							continue
						}
						srcIdx := keepOrder[outIdx]
						srcWP := symmLocalToWorldPos(sm.positions[srcIdx], useTransform, wm)
						if symmVec3DistSq64(srcWP, wp) > epsSq {
							continue
						}
						if hasNormal && symmVec3Dot64(sm.normals[srcIdx], sm.normals[i]) < symmNormalMatchDot {
							continue
						}
						if hasUV && symmVec2DistSq64(sm.uvs[srcIdx], sm.uvs[i]) > uvEpsSq {
							continue
						}
						if hasUV2 && symmVec2DistSq64(sm.uv2s[srcIdx], sm.uv2s[i]) > uvEpsSq {
							continue
						}
						best = int(outIdx)
					}
				}
			}
		}

		if best >= 0 {
			remap[i] = uint32(best)
			welded++
			continue
		}
		outIdx := uint32(len(keepOrder))
		remap[i] = outIdx
		keepOrder = append(keepOrder, uint32(i))
		grid[c] = append(grid[c], outIdx)
	}

	if welded == 0 {
		return 0
	}

	sm.symmRemapVertices(keepOrder)
	keptTris := make([][3]uint32, 0, len(sm.tris))
	for _, t := range sm.tris {
		a, b, c := remap[t[0]], remap[t[1]], remap[t[2]]
		if a == b || b == c || c == a {
			continue
		}
		keptTris = append(keptTris, [3]uint32{a, b, c})
	}
	sm.tris = keptTris
	return welded
}

func symmCompactLooseVertices(sm *symmMesh) {
	n := len(sm.positions)
	if n == 0 {
		return
	}
	used := make([]bool, n)
	for _, t := range sm.tris {
		used[t[0]] = true
		used[t[1]] = true
		used[t[2]] = true
	}
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)
	for i, u := range used {
		if u {
			remap[i] = uint32(len(keepOrder))
			keepOrder = append(keepOrder, uint32(i))
		}
	}
	if len(keepOrder) == n {
		return
	}
	sm.symmRemapVertices(keepOrder)
	for i, t := range sm.tris {
		sm.tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
	}
}

func (sm *symmMesh) symmRemapVertices(keepOrder []uint32) {
	m := len(keepOrder)
	pos := make([]math3d.Vec3, m)
	for i, src := range keepOrder {
		pos[i] = sm.positions[src]
	}
	sm.positions = pos

	if len(sm.normals) > 0 {
		out := make([]math3d.Vec3, m)
		for i, src := range keepOrder {
			out[i] = sm.normals[src]
		}
		sm.normals = out
	}
	if len(sm.uvs) > 0 {
		out := make([]math3d.Vec2, m)
		for i, src := range keepOrder {
			out[i] = sm.uvs[src]
		}
		sm.uvs = out
	}
	if len(sm.uv2s) > 0 {
		out := make([]math3d.Vec2, m)
		for i, src := range keepOrder {
			out[i] = sm.uv2s[src]
		}
		sm.uv2s = out
	}
	if len(sm.colors) > 0 {
		out := make([]core.Color, m)
		for i, src := range keepOrder {
			out[i] = sm.colors[src]
		}
		sm.colors = out
	}
	if len(sm.linearColors) > 0 {
		out := make([]math3d.Vec4, m)
		for i, src := range keepOrder {
			out[i] = sm.linearColors[src]
		}
		sm.linearColors = out
	}
	if len(sm.tangents) > 0 {
		out := make([]math3d.Vec4, m)
		for i, src := range keepOrder {
			out[i] = sm.tangents[src]
		}
		sm.tangents = out
	}
	if len(sm.vertexColors) > 0 {
		out := make([]math3d.Vec4, m)
		for i, src := range keepOrder {
			out[i] = sm.vertexColors[src]
		}
		sm.vertexColors = out
	}
	if sm.skin != nil {
		joints := make([][4]uint16, m)
		weights := make([]math3d.Vec4, m)
		for i, src := range keepOrder {
			joints[i] = sm.skin.Joints[src]
			weights[i] = sm.skin.Weights[src]
		}
		sm.skin.Joints = joints
		sm.skin.Weights = weights
	}
}

func (sm *symmMesh) symmAppendMirroredVertex(src uint32, mirroredPos math3d.Vec3, axisIdx int, hasUV bool, mirroredUV math3d.Vec2, mirrorUV, useTransform bool, wm, invWM math3d.Mat4) uint32 {
	out := uint32(len(sm.positions))
	sm.positions = append(sm.positions, mirroredPos)
	if len(sm.normals) > 0 {
		sm.normals = append(sm.normals, symmReflectLocalNormal(sm.normals[src], axisIdx, useTransform, wm, invWM))
	}
	if len(sm.uvs) > 0 {
		if hasUV {
			sm.uvs = append(sm.uvs, mirroredUV)
		} else {
			sm.uvs = append(sm.uvs, sm.uvs[src])
		}
	}
	if len(sm.uv2s) > 0 {
		sm.uv2s = append(sm.uv2s, sm.uv2s[src])
	}
	if len(sm.colors) > 0 {
		sm.colors = append(sm.colors, sm.colors[src])
	}
	if len(sm.linearColors) > 0 {
		sm.linearColors = append(sm.linearColors, sm.linearColors[src])
	}
	if len(sm.tangents) > 0 {
		t := sm.tangents[src]
		rt := symmReflectLocalNormal(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}, axisIdx, useTransform, wm, invWM)
		w := t.W
		if w == 0 {
			w = 1
		}
		// 3D reflection flips tangent-space handedness unless UV U flip cancels it.
		if !mirrorUV {
			w = -w
		}
		sm.tangents = append(sm.tangents, math3d.Vec4{X: rt.X, Y: rt.Y, Z: rt.Z, W: w})
	}
	if len(sm.vertexColors) > 0 {
		sm.vertexColors = append(sm.vertexColors, sm.vertexColors[src])
	}
	if sm.skin != nil {
		sm.skin.Joints = append(sm.skin.Joints, sm.skin.Joints[src])
		sm.skin.Weights = append(sm.skin.Weights, sm.skin.Weights[src])
	}
	return out
}

func (sm *symmMesh) symmAppendInterpolatedVertex(a, b uint32, t float64, axisIdx int, offset float64, useTransform bool, wm, invWM math3d.Mat4) uint32 {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	u := 1.0 - t

	pa, pb := sm.positions[a], sm.positions[b]
	pos := math3d.Vec3{
		X: float32(u*float64(pa.X) + t*float64(pb.X)),
		Y: float32(u*float64(pa.Y) + t*float64(pb.Y)),
		Z: float32(u*float64(pa.Z) + t*float64(pb.Z)),
	}
	pos = symmProjectLocalToPlane(pos, axisIdx, offset, useTransform, wm, invWM)

	out := uint32(len(sm.positions))
	sm.positions = append(sm.positions, pos)

	if len(sm.normals) > 0 {
		na, nb := sm.normals[a], sm.normals[b]
		nx := u*float64(na.X) + t*float64(nb.X)
		ny := u*float64(na.Y) + t*float64(nb.Y)
		nz := u*float64(na.Z) + t*float64(nb.Z)
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > 1e-12 {
			sm.normals = append(sm.normals, math3d.Vec3{
				X: symmCleanZero32(float32(nx / l)),
				Y: symmCleanZero32(float32(ny / l)),
				Z: symmCleanZero32(float32(nz / l)),
			})
		} else {
			sm.normals = append(sm.normals, na)
		}
	}
	if len(sm.uvs) > 0 {
		ua, ub := sm.uvs[a], sm.uvs[b]
		sm.uvs = append(sm.uvs, math3d.Vec2{
			X: float32(u*float64(ua.X) + t*float64(ub.X)),
			Y: float32(u*float64(ua.Y) + t*float64(ub.Y)),
		})
	}
	if len(sm.uv2s) > 0 {
		ua, ub := sm.uv2s[a], sm.uv2s[b]
		sm.uv2s = append(sm.uv2s, math3d.Vec2{
			X: float32(u*float64(ua.X) + t*float64(ub.X)),
			Y: float32(u*float64(ua.Y) + t*float64(ub.Y)),
		})
	}
	if len(sm.colors) > 0 {
		ca, cb := uint32(sm.colors[a]), uint32(sm.colors[b])
		r := math.Round(u*float64((ca>>24)&0xff) + t*float64((cb>>24)&0xff))
		g := math.Round(u*float64((ca>>16)&0xff) + t*float64((cb>>16)&0xff))
		bl := math.Round(u*float64((ca>>8)&0xff) + t*float64((cb>>8)&0xff))
		al := math.Round(u*float64(ca&0xff) + t*float64(cb&0xff))
		packed := (uint32(r) << 24) | (uint32(g) << 16) | (uint32(bl) << 8) | uint32(al)
		sm.colors = append(sm.colors, core.Color(packed))
	}
	if len(sm.linearColors) > 0 {
		ca, cb := sm.linearColors[a], sm.linearColors[b]
		sm.linearColors = append(sm.linearColors, math3d.Vec4{
			X: float32(u*float64(ca.X) + t*float64(cb.X)),
			Y: float32(u*float64(ca.Y) + t*float64(cb.Y)),
			Z: float32(u*float64(ca.Z) + t*float64(cb.Z)),
			W: float32(u*float64(ca.W) + t*float64(cb.W)),
		})
	}
	if len(sm.tangents) > 0 {
		ta, tb := sm.tangents[a], sm.tangents[b]
		tx := u*float64(ta.X) + t*float64(tb.X)
		ty := u*float64(ta.Y) + t*float64(tb.Y)
		tz := u*float64(ta.Z) + t*float64(tb.Z)
		sign := ta.W
		if sign == 0 {
			sign = 1
		}
		if l := math.Sqrt(tx*tx + ty*ty + tz*tz); l > 1e-12 {
			sm.tangents = append(sm.tangents, math3d.Vec4{X: float32(tx / l), Y: float32(ty / l), Z: float32(tz / l), W: sign})
		} else {
			sm.tangents = append(sm.tangents, ta)
		}
	}
	if len(sm.vertexColors) > 0 {
		ca, cb := sm.vertexColors[a], sm.vertexColors[b]
		sm.vertexColors = append(sm.vertexColors, math3d.Vec4{
			X: float32(u*float64(ca.X) + t*float64(cb.X)),
			Y: float32(u*float64(ca.Y) + t*float64(cb.Y)),
			Z: float32(u*float64(ca.Z) + t*float64(cb.Z)),
			W: float32(u*float64(ca.W) + t*float64(cb.W)),
		})
	}
	if sm.skin != nil {
		j, w := symmInterpolateSkin(sm.skin.Joints[a], sm.skin.Weights[a], sm.skin.Joints[b], sm.skin.Weights[b], t)
		sm.skin.Joints = append(sm.skin.Joints, j)
		sm.skin.Weights = append(sm.skin.Weights, w)
	}
	return out
}

type symmJointWeight struct {
	joint  uint16
	weight float64
}

func symmInterpolateSkin(ja [4]uint16, wa math3d.Vec4, jb [4]uint16, wb math3d.Vec4, t float64) ([4]uint16, math3d.Vec4) {
	u := 1.0 - t
	var acc [8]symmJointWeight
	n := 0
	add := func(j uint16, w float64) {
		if w <= 0 {
			return
		}
		for i := range n {
			if acc[i].joint == j {
				acc[i].weight += w
				return
			}
		}
		acc[n] = symmJointWeight{joint: j, weight: w}
		n++
	}
	waArr := [4]float32{wa.X, wa.Y, wa.Z, wa.W}
	wbArr := [4]float32{wb.X, wb.Y, wb.Z, wb.W}
	for i := range 4 {
		add(ja[i], u*float64(waArr[i]))
	}
	for i := range 4 {
		add(jb[i], t*float64(wbArr[i]))
	}
	if n == 0 {
		return ja, wa
	}
	sort.Slice(acc[:n], func(i, j int) bool {
		if math.Abs(acc[i].weight-acc[j].weight) > 1e-12 {
			return acc[i].weight > acc[j].weight
		}
		return acc[i].joint < acc[j].joint
	})
	limit := min(n, 4)
	var sum float64
	for i := range limit {
		sum += acc[i].weight
	}
	var outJ [4]uint16
	var outW [4]float32
	if sum > 1e-12 {
		for i := range limit {
			outJ[i] = acc[i].joint
			outW[i] = float32(acc[i].weight / sum)
		}
	}
	return outJ, math3d.Vec4{X: outW[0], Y: outW[1], Z: outW[2], W: outW[3]}
}

func symmRefreshTangents(sm *symmMesh) {
	if len(sm.positions) == 0 || len(sm.tris) == 0 {
		return
	}
	if len(sm.normals) != len(sm.positions) || len(sm.uvs) != len(sm.positions) {
		return
	}
	tmp, _, _ := sm.symmToMesh()
	if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.positions) {
		sm.tangents = tmp.Tangents
	}
}

func symmNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func symmMeasureBuiltBounds(b *scenemodel.Built) ([3]float64, [3]float64, bool) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	hasAny := false

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !symmNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		useTransform := wm != math3d.Mat4Identity()
		for pi := range d.Parts {
			for _, p := range d.Parts[pi].Mesh.Positions {
				wp := symmLocalToWorldPos(p, useTransform, wm)
				coords := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				for k := range 3 {
					if coords[k] < bMin[k] {
						bMin[k] = coords[k]
					}
					if coords[k] > bMax[k] {
						bMax[k] = coords[k]
					}
				}
				hasAny = true
			}
		}
	}
	if !hasAny {
		return [3]float64{}, [3]float64{}, false
	}
	return bMin, bMax, true
}

func symmLocalToWorldPos(p math3d.Vec3, useTransform bool, wm math3d.Mat4) math3d.Vec3 {
	if !useTransform {
		return p
	}
	return wm.TransformPoint(p)
}

func symmProjectLocalToPlane(p math3d.Vec3, axisIdx int, offset float64, useTransform bool, wm, invWM math3d.Mat4) math3d.Vec3 {
	if !useTransform {
		return symmSetVec3Axis(p, axisIdx, symmCleanZero32(float32(offset)))
	}
	wp := wm.TransformPoint(p)
	wp = symmSetVec3Axis(wp, axisIdx, symmCleanZero32(float32(offset)))
	return invWM.TransformPoint(wp)
}

func symmReflectLocalPos(p math3d.Vec3, axisIdx int, offset float64, useTransform bool, wm, invWM math3d.Mat4) math3d.Vec3 {
	if !useTransform {
		coord := symmVec3Axis64(p, axisIdx)
		return symmSetVec3Axis(p, axisIdx, symmCleanZero32(float32(2*offset-coord)))
	}
	wp := wm.TransformPoint(p)
	coord := symmVec3Axis64(wp, axisIdx)
	wp = symmSetVec3Axis(wp, axisIdx, symmCleanZero32(float32(2*offset-coord)))
	return invWM.TransformPoint(wp)
}

func symmReflectLocalNormal(n math3d.Vec3, axisIdx int, useTransform bool, wm, invWM math3d.Mat4) math3d.Vec3 {
	if !useTransform {
		return symmNegateVec3Axis(n, axisIdx)
	}
	wn := invWM.Mat3().Transpose().MulVec3(n)
	wn = symmNegateVec3Axis(wn, axisIdx)
	ln := wm.Mat3().Transpose().MulVec3(wn)
	return symmNormalizeVec3(ln, n)
}

func symmAlignSeamNormal(n math3d.Vec3, axisIdx int, useTransform bool, wm, invWM math3d.Mat4) math3d.Vec3 {
	if !useTransform {
		return symmZeroVec3AxisAndNormalize(n, axisIdx)
	}
	wn := invWM.Mat3().Transpose().MulVec3(n)
	wn = symmZeroVec3AxisAndNormalize(wn, axisIdx)
	ln := wm.Mat3().Transpose().MulVec3(wn)
	return symmNormalizeVec3(ln, n)
}

func symmVec3Axis64(v math3d.Vec3, axisIdx int) float64 {
	switch axisIdx {
	case 1:
		return float64(v.Y)
	case 2:
		return float64(v.Z)
	default:
		return float64(v.X)
	}
}

func symmSetVec3Axis(v math3d.Vec3, axisIdx int, val float32) math3d.Vec3 {
	switch axisIdx {
	case 1:
		v.Y = val
	case 2:
		v.Z = val
	default:
		v.X = val
	}
	return v
}

func symmNegateVec3Axis(v math3d.Vec3, axisIdx int) math3d.Vec3 {
	switch axisIdx {
	case 1:
		v.Y = symmCleanZero32(-v.Y)
	case 2:
		v.Z = symmCleanZero32(-v.Z)
	default:
		v.X = symmCleanZero32(-v.X)
	}
	return v
}

func symmZeroVec3AxisAndNormalize(v math3d.Vec3, axisIdx int) math3d.Vec3 {
	z := symmSetVec3Axis(v, axisIdx, 0)
	return symmNormalizeVec3(z, v)
}

func symmNormalizeVec3(v, fallback math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l <= 1e-12 {
		return fallback
	}
	return math3d.Vec3{
		X: symmCleanZero32(float32(float64(v.X) / l)),
		Y: symmCleanZero32(float32(float64(v.Y) / l)),
		Z: symmCleanZero32(float32(float64(v.Z) / l)),
	}
}

func symmVec2DistSq64(a, b math3d.Vec2) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	return dx*dx + dy*dy
}

func symmVec3DistSq64(a, b math3d.Vec3) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	dz := float64(a.Z) - float64(b.Z)
	return dx*dx + dy*dy + dz*dz
}

func symmVec3Dot64(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func symmTriArea3D(a, b, c math3d.Vec3) float64 {
	e1x, e1y, e1z := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	e2x, e2y, e2z := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func symmEdgeKey(a, b uint32) [2]uint32 {
	if a < b {
		return [2]uint32{a, b}
	}
	return [2]uint32{b, a}
}

func symmCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func symmSanitizeSlug(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_-")
}

func symmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-symmetrize-*.tmp")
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
