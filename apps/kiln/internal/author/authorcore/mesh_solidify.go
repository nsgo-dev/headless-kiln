package authorcore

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
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	msldDefaultThickness = 0.05
	msldDefaultOffset    = -1.0
	msldEvenMinDot       = 0.35
	msldEvenMaxScale     = 2.5
	msldWeldScale        = 1e5
	msldEps              = 1e-12
)

// MeshSolidifyOptions configures SolidifyMeshBuilt and SolidifyMeshGLB
// (Blender Solidify Modifier semantics).
type MeshSolidifyOptions struct {
	// Thickness is the shell wall thickness in metres (must be > 0, default 0.05).
	Thickness float64
	// Offset controls shell placement in [-1, 1] (default -1.0):
	// -1.0 grows inward, 0.0 centers symmetrically, +1.0 grows outward.
	Offset float64
	// FillRim stitches open boundary edges between outer and inner shells with
	// outward-facing rim quad strips (default true).
	FillRim bool
	// EvenThickness enables Blender's "Even Thickness" miter correction so sharp
	// corners preserve uniform wall thickness (default true).
	EvenThickness bool
	// FlipNormals inverts the resulting shell triangle winding and normals (default false).
	FlipNormals bool
}

// DefaultMeshSolidifyOptions returns the default Blender Solidify Modifier options.
func DefaultMeshSolidifyOptions() MeshSolidifyOptions {
	return MeshSolidifyOptions{
		Thickness:     msldDefaultThickness,
		Offset:        msldDefaultOffset,
		FillRim:       true,
		EvenThickness: true,
		FlipNormals:   false,
	}
}

// MeshSolidifyReport summarizes a SolidifyMeshBuilt or SolidifyMeshGLB run.
type MeshSolidifyReport struct {
	Input                 string     `json:"input,omitempty"`
	Output                string     `json:"output,omitempty"`
	PrimitivesProcessed   int        `json:"primitivesProcessed"`
	VerticesBefore        int        `json:"verticesBefore"`
	VerticesAfter         int        `json:"verticesAfter"`
	TrianglesBefore       int        `json:"trianglesBefore"`
	TrianglesAfter        int        `json:"trianglesAfter"`
	BoundaryEdgesStitched int        `json:"boundaryEdgesStitched"`
	RimTrianglesAdded     int        `json:"rimTrianglesAdded"`
	Thickness             float64    `json:"thickness"`
	Offset                float64    `json:"offset"`
	BoundsMin             [3]float64 `json:"boundsMin"`
	BoundsMax             [3]float64 `json:"boundsMax"`
}

func msldNormalizeOptions(o *MeshSolidifyOptions) error {
	if !msldIsFiniteFloat(o.Thickness) || o.Thickness <= 0 {
		return fmt.Errorf("meshsolidify: thickness must be finite and > 0, got %v", o.Thickness)
	}
	if !msldIsFiniteFloat(o.Offset) || o.Offset < -1.0 || o.Offset > 1.0 {
		return fmt.Errorf("meshsolidify: offset must be finite and in [-1, 1], got %v", o.Offset)
	}
	return nil
}

type msldPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type msldEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type msldPartStats struct {
	vertsBefore   int
	vertsAfter    int
	trisBefore    int
	trisAfter     int
	boundaryEdges int
	rimTris       int
}

// SolidifyMeshBuilt applies Blender's Solidify Modifier to all visible drawable
// parts in b in place: builds the outer shell, reversed inner shell, and optional
// stitched perimeter rim quads while preserving materials and vertex attributes.
func SolidifyMeshBuilt(b *scenemodel.Built, opts MeshSolidifyOptions) (MeshSolidifyReport, error) {
	if b == nil {
		return MeshSolidifyReport{}, errors.New("meshsolidify: nil built scene")
	}
	if err := msldNormalizeOptions(&opts); err != nil {
		return MeshSolidifyReport{}, err
	}

	rep := MeshSolidifyReport{
		Thickness: msldCleanZero64(opts.Thickness),
		Offset:    msldCleanZero64(opts.Offset),
	}

	ident := math3d.Mat4Identity()
	var finalMin, finalMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !msldNodeVisible(d.Node) {
			continue
		}

		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		m3 := wm.Mat3()
		invM3 := math3d.Mat3Identity()
		normalM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := m3.Inverse(); ok {
				invM3 = inv
				normalM3 = inv.Transpose()
			} else {
				normalM3 = m3
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}

			stats := msldSolidifyMeshInPlace(&p.Mesh, &p.VertexColors, p.Skin, wm, invM3, normalM3, isIdent, opts)
			rep.PrimitivesProcessed++
			rep.VerticesBefore += stats.vertsBefore
			rep.VerticesAfter += stats.vertsAfter
			rep.TrianglesBefore += stats.trisBefore
			rep.TrianglesAfter += stats.trisAfter
			rep.BoundaryEdgesStitched += stats.boundaryEdges
			rep.RimTrianglesAdded += stats.rimTris

			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if msldIsFiniteVec3(wp) {
					msldIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &finalMin, &finalMax, &hasBounds)
				}
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				msldSolidifyMeshInPlace(&lod.Mesh, nil, lod.Skin, wm, invM3, normalM3, isIdent, opts)
			}
		}
	}

	if hasBounds {
		rep.BoundsMin = msldCleanVec3_64(finalMin)
		rep.BoundsMax = msldCleanVec3_64(finalMax)
	}
	return rep, nil
}

// SolidifyMeshGLB loads inPath, applies Blender's Solidify Modifier to add clean
// wall thickness, reversed inner shell, and optional watertight rim faces, and
// writes the resulting GLB atomically to outPath.
func SolidifyMeshGLB(inPath, outPath string, opts MeshSolidifyOptions) (MeshSolidifyReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSolidifyReport{}, errors.New("meshsolidify: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshSolidifyReport{}, errors.New("meshsolidify: output path is required")
	}
	if err := msldNormalizeOptions(&opts); err != nil {
		return MeshSolidifyReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshSolidifyReport{}, fmt.Errorf("meshsolidify: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshSolidifyReport{}, fmt.Errorf("meshsolidify: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshSolidifyReport{}, fmt.Errorf("meshsolidify: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshSolidifyReport{}, fmt.Errorf("meshsolidify: load %s: %s", inPath, d.Message)
			}
		}
		return MeshSolidifyReport{}, fmt.Errorf("meshsolidify: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := SolidifyMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshSolidifyReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshSolidifyReport{}, fmt.Errorf("meshsolidify: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSolidifyReport{}, fmt.Errorf("meshsolidify: mkdir: %w", err)
	}
	if err := msldWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSolidifyReport{}, fmt.Errorf("meshsolidify: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Core solidify geometry ---

func msldSolidifyMeshInPlace(
	m *render3d.Mesh,
	partVColors *[]math3d.Vec4,
	skin *scenemodel.PartSkin,
	wm math3d.Mat4,
	invM3, normalM3 math3d.Mat3,
	isIdent bool,
	opts MeshSolidifyOptions,
) msldPartStats {
	origN := len(m.Positions)
	tris := msldExtractTriangles(m)
	stats := msldPartStats{
		vertsBefore: origN,
		trisBefore:  len(tris),
	}
	if origN == 0 || len(tris) == 0 {
		stats.vertsAfter = origN
		stats.trisAfter = len(tris)
		return stats
	}

	// Step 1: Weld coincident vertices by 1e-5 quantized world position so UV-split
	// sheets share smooth displacement normals and interior seams are not treated as boundaries.
	worldPos := make([][3]float64, origN)
	spatialIDs := make([]int, origN)
	keyToSpatial := make(map[msldPosKey]int, origN)
	numSpatial := 0

	for i, pos := range m.Positions {
		wp := pos
		if !isIdent {
			wp = wm.TransformPoint(pos)
		}
		wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
		worldPos[i] = [3]float64{wx, wy, wz}
		key := msldQuantizePos(wx, wy, wz)
		sid, ok := keyToSpatial[key]
		if !ok {
			sid = numSpatial
			keyToSpatial[key] = sid
			numSpatial++
		}
		spatialIDs[i] = sid
	}

	// Step 2: Compute welded world normals and Blender "Even Thickness" miter scales.
	weldedNormalsW, evenScales := msldComputeWeldedNormalsAndEvenScale(
		m, tris, worldPos, spatialIDs, numSpatial, normalM3, isIdent,
	)

	// Step 3: Compute outer and inner shell vertex positions and normals.
	outerFactor := 0.5 * (1.0 + opts.Offset) * opts.Thickness
	innerFactor := -0.5 * (1.0 - opts.Offset) * opts.Thickness

	outerPos := make([]math3d.Vec3, origN)
	innerPos := make([]math3d.Vec3, origN)
	outerNorm := make([]math3d.Vec3, origN)
	innerNorm := make([]math3d.Vec3, origN)

	hasOrigNorm := len(m.Normals) == origN
	for i := range origN {
		sid := spatialIDs[i]
		nw := weldedNormalsW[sid]
		scale := 1.0
		if opts.EvenThickness {
			scale = evenScales[sid]
		}

		// Local-space displacement vectors for outer and inner shells.
		outerDelta := msldWorldDeltaToLocal(nw, outerFactor*scale, invM3, isIdent)
		innerDelta := msldWorldDeltaToLocal(nw, innerFactor*scale, invM3, isIdent)

		orig := m.Positions[i]
		outerPos[i] = math3d.Vec3{
			X: msldCleanZero32(float32(float64(orig.X) + outerDelta[0])),
			Y: msldCleanZero32(float32(float64(orig.Y) + outerDelta[1])),
			Z: msldCleanZero32(float32(float64(orig.Z) + outerDelta[2])),
		}
		innerPos[i] = math3d.Vec3{
			X: msldCleanZero32(float32(float64(orig.X) + innerDelta[0])),
			Y: msldCleanZero32(float32(float64(orig.Y) + innerDelta[1])),
			Z: msldCleanZero32(float32(float64(orig.Z) + innerDelta[2])),
		}

		var on math3d.Vec3
		if hasOrigNorm && msldVec3LenSq(m.Normals[i]) > msldEps {
			on = msldNormalizeVec3(m.Normals[i])
		} else {
			nl := msldWorldNormalToLocal(nw, wm.Mat3(), isIdent)
			on = nl
		}
		if opts.FlipNormals {
			outerNorm[i] = msldNegVec3(on)
			innerNorm[i] = on
		} else {
			outerNorm[i] = on
			innerNorm[i] = msldNegVec3(on)
		}
	}

	// Step 4: Detect directed boundary edges in the welded half-edge map.
	type msldBoundaryEdge struct {
		A, B int `json:"-" yaml:"-" xml:"-"` // original vertex indices of directed outer edge a -> b
	}
	var boundaryEdges []msldBoundaryEdge
	if opts.FillRim {
		directedCounts := make(map[msldEdgeKey]int, len(tris)*3)
		for _, tri := range tris {
			s0, s1, s2 := spatialIDs[tri[0]], spatialIDs[tri[1]], spatialIDs[tri[2]]
			if s0 == s1 || s1 == s2 || s2 == s0 {
				continue
			}
			directedCounts[msldEdgeKey{s0, s1}]++
			directedCounts[msldEdgeKey{s1, s2}]++
			directedCounts[msldEdgeKey{s2, s0}]++
		}

		seenBoundary := make(map[msldEdgeKey]struct{})
		for _, tri := range tris {
			edges := [3][2]int{
				{tri[0], tri[1]},
				{tri[1], tri[2]},
				{tri[2], tri[0]},
			}
			for _, e := range edges {
				sa, sb := spatialIDs[e[0]], spatialIDs[e[1]]
				if sa == sb {
					continue
				}
				if directedCounts[msldEdgeKey{sb, sa}] == 0 {
					ek := msldEdgeKey{sa, sb}
					if _, dup := seenBoundary[ek]; !dup {
						seenBoundary[ek] = struct{}{}
						boundaryEdges = append(boundaryEdges, msldBoundaryEdge{A: e[0], B: e[1]})
					}
				}
			}
		}
	}

	// Step 5: Assemble combined outer shell, reversed inner shell, and rim quads.
	rimVertCount := len(boundaryEdges) * 4
	rimTriCount := len(boundaryEdges) * 2
	totalVerts := origN*2 + rimVertCount
	totalTris := len(tris)*2 + rimTriCount

	hasUVs := len(m.UVs) == origN
	hasUV2s := len(m.UV2s) == origN
	hasColors := len(m.Colors) == origN
	hasLinearColors := len(m.LinearColors) == origN
	hasTangents := len(m.Tangents) == origN
	hasPartVColors := partVColors != nil && len(*partVColors) == origN
	hasSkin := skin != nil && len(skin.Joints) == origN && len(skin.Weights) == origN

	outPos := make([]math3d.Vec3, 0, totalVerts)
	outNorm := make([]math3d.Vec3, 0, totalVerts)
	outPos = append(outPos, outerPos...)
	outPos = append(outPos, innerPos...)
	outNorm = append(outNorm, outerNorm...)
	outNorm = append(outNorm, innerNorm...)

	var outUVs []math3d.Vec2
	if hasUVs {
		outUVs = make([]math3d.Vec2, 0, totalVerts)
		outUVs = append(outUVs, m.UVs...)
		outUVs = append(outUVs, m.UVs...)
	}
	var outUV2s []math3d.Vec2
	if hasUV2s {
		outUV2s = make([]math3d.Vec2, 0, totalVerts)
		outUV2s = append(outUV2s, m.UV2s...)
		outUV2s = append(outUV2s, m.UV2s...)
	}
	var outColors []core.Color
	if hasColors {
		outColors = make([]core.Color, 0, totalVerts)
		outColors = append(outColors, m.Colors...)
		outColors = append(outColors, m.Colors...)
	}
	var outLinearColors []math3d.Vec4
	if hasLinearColors {
		outLinearColors = make([]math3d.Vec4, 0, totalVerts)
		outLinearColors = append(outLinearColors, m.LinearColors...)
		outLinearColors = append(outLinearColors, m.LinearColors...)
	}
	var outTangents []math3d.Vec4
	if hasTangents {
		outTangents = make([]math3d.Vec4, 0, totalVerts)
		outTangents = append(outTangents, m.Tangents...)
		for _, t := range m.Tangents {
			outTangents = append(outTangents, math3d.Vec4{X: t.X, Y: t.Y, Z: t.Z, W: msldCleanZero32(-t.W)})
		}
	}
	var outPartVColors []math3d.Vec4
	if hasPartVColors {
		outPartVColors = make([]math3d.Vec4, 0, totalVerts)
		outPartVColors = append(outPartVColors, (*partVColors)...)
		outPartVColors = append(outPartVColors, (*partVColors)...)
	}
	var outJoints [][4]uint16
	var outWeights []math3d.Vec4
	if hasSkin {
		outJoints = make([][4]uint16, 0, totalVerts)
		outWeights = make([]math3d.Vec4, 0, totalVerts)
		outJoints = append(outJoints, skin.Joints...)
		outJoints = append(outJoints, skin.Joints...)
		outWeights = append(outWeights, skin.Weights...)
		outWeights = append(outWeights, skin.Weights...)
	}

	outIndices := make([]uint32, 0, totalTris*3)

	// Outer shell triangles.
	for _, tri := range tris {
		i0, i1, i2 := uint32(tri[0]), uint32(tri[1]), uint32(tri[2])
		if opts.FlipNormals {
			outIndices = append(outIndices, i0, i2, i1)
		} else {
			outIndices = append(outIndices, i0, i1, i2)
		}
	}

	// Inner shell triangles (reversed winding relative to outer).
	innerBase := uint32(origN)
	for _, tri := range tris {
		i0, i1, i2 := innerBase+uint32(tri[0]), innerBase+uint32(tri[1]), innerBase+uint32(tri[2])
		if opts.FlipNormals {
			outIndices = append(outIndices, i0, i1, i2)
		} else {
			outIndices = append(outIndices, i0, i2, i1)
		}
	}

	// Rim quad strips along open boundary edges.
	for _, be := range boundaryEdges {
		a, b := be.A, be.B
		oa, ob := outerPos[a], outerPos[b]
		ia, ib := innerPos[a], innerPos[b]

		rn := msldQuadNormal(oa, ia, ib, ob)
		if opts.FlipNormals {
			rn = msldNegVec3(rn)
		}

		base := uint32(len(outPos))
		outPos = append(outPos, oa, ia, ib, ob)
		outNorm = append(outNorm, rn, rn, rn, rn)

		if hasUVs {
			uvA, uvB := m.UVs[a], m.UVs[b]
			outUVs = append(outUVs, uvA, uvA, uvB, uvB)
		}
		if hasUV2s {
			uvA, uvB := m.UV2s[a], m.UV2s[b]
			outUV2s = append(outUV2s, uvA, uvA, uvB, uvB)
		}
		if hasColors {
			cA, cB := m.Colors[a], m.Colors[b]
			outColors = append(outColors, cA, cA, cB, cB)
		}
		if hasLinearColors {
			cA, cB := m.LinearColors[a], m.LinearColors[b]
			outLinearColors = append(outLinearColors, cA, cA, cB, cB)
		}
		if hasTangents {
			tA, tB := m.Tangents[a], m.Tangents[b]
			outTangents = append(outTangents, tA, tA, tB, tB)
		}
		if hasPartVColors {
			cA, cB := (*partVColors)[a], (*partVColors)[b]
			outPartVColors = append(outPartVColors, cA, cA, cB, cB)
		}
		if hasSkin {
			jA, jB := skin.Joints[a], skin.Joints[b]
			wA, wB := skin.Weights[a], skin.Weights[b]
			outJoints = append(outJoints, jA, jA, jB, jB)
			outWeights = append(outWeights, wA, wA, wB, wB)
		}

		if opts.FlipNormals {
			outIndices = append(outIndices, base, base+2, base+1, base, base+3, base+2)
		} else {
			outIndices = append(outIndices, base, base+1, base+2, base, base+2, base+3)
		}
	}

	m.Positions = outPos
	m.Normals = outNorm
	m.Indices = outIndices
	if hasUVs {
		m.UVs = outUVs
	}
	if hasUV2s {
		m.UV2s = outUV2s
	}
	if hasColors {
		m.Colors = outColors
	}
	if hasLinearColors {
		m.LinearColors = outLinearColors
	}
	if hasTangents {
		m.Tangents = outTangents
		if hasUVs {
			_ = GenerateGLTFAwareTangents(m)
		}
	}
	if hasPartVColors {
		*partVColors = outPartVColors
	}
	if hasSkin {
		skin.Joints = outJoints
		skin.Weights = outWeights
	}

	stats.vertsAfter = len(outPos)
	stats.trisAfter = len(outIndices) / 3
	stats.boundaryEdges = len(boundaryEdges)
	stats.rimTris = rimTriCount
	return stats
}

// --- Welded normals, even-thickness correction, and geometry helpers ---

func msldNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func msldQuantizePos(x, y, z float64) msldPosKey {
	return msldPosKey{
		X: int64(math.Round(x * msldWeldScale)),
		Y: int64(math.Round(y * msldWeldScale)),
		Z: int64(math.Round(z * msldWeldScale)),
	}
}

func msldExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				tris = append(tris, [3]int{i0, i1, i2})
			}
		}
		return tris
	}
	tris := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]int{i, i + 1, i + 2})
	}
	return tris
}

func msldTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= msldEps || !msldIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func msldCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= msldEps || lv <= msldEps {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (lu * lv)
	if dot < -1 {
		dot = -1
	} else if dot > 1 {
		dot = 1
	}
	return math.Acos(dot)
}

func msldComputeWeldedNormalsAndEvenScale(
	m *render3d.Mesh,
	tris [][3]int,
	worldPos [][3]float64,
	spatialIDs []int,
	numSpatial int,
	normalM3 math3d.Mat3,
	isIdent bool,
) ([][3]float64, []float64) {
	acc := make([][3]float64, numSpatial)
	weightSum := make([]float64, numSpatial)
	fallback := make([][3]float64, numSpatial)
	hasFallback := make([]bool, numSpatial)

	for _, tri := range tris {
		p0 := worldPos[tri[0]]
		p1 := worldPos[tri[1]]
		p2 := worldPos[tri[2]]
		fn, area := msldTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			msldCornerAngle(p0, p1, p2),
			msldCornerAngle(p1, p2, p0),
			msldCornerAngle(p2, p0, p1),
		}
		for c := range 3 {
			sid := spatialIDs[tri[c]]
			w := area * angles[c]
			if w <= 1e-18 {
				w = angles[c]
			}
			if w <= 1e-18 {
				w = area
			}
			acc[sid][0] += fn[0] * w
			acc[sid][1] += fn[1] * w
			acc[sid][2] += fn[2] * w
			weightSum[sid] += w
			if !hasFallback[sid] {
				fallback[sid] = fn
				hasFallback[sid] = true
			}
		}
	}

	if len(m.Normals) == len(m.Positions) {
		for i, nrm := range m.Normals {
			sid := spatialIDs[i]
			if hasFallback[sid] {
				continue
			}
			wn := nrm
			if !isIdent {
				wn = normalM3.MulVec3(nrm)
			}
			nx, ny, nz := float64(wn.X), float64(wn.Y), float64(wn.Z)
			if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > msldEps {
				fallback[sid] = [3]float64{nx / l, ny / l, nz / l}
				hasFallback[sid] = true
			}
		}
	}

	normals := make([][3]float64, numSpatial)
	scales := make([]float64, numSpatial)
	for sid := range numSpatial {
		a := acc[sid]
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > msldEps {
			normals[sid] = [3]float64{a[0] / l, a[1] / l, a[2] / l}
			if weightSum[sid] > msldEps {
				avgDot := l / weightSum[sid]
				if avgDot < msldEvenMinDot {
					avgDot = msldEvenMinDot
				}
				scale := 1.0 / avgDot
				if scale > msldEvenMaxScale {
					scale = msldEvenMaxScale
				}
				scales[sid] = scale
			} else {
				scales[sid] = 1.0
			}
		} else if hasFallback[sid] {
			normals[sid] = fallback[sid]
			scales[sid] = 1.0
		} else {
			normals[sid] = [3]float64{0, 1, 0}
			scales[sid] = 1.0
		}
	}
	return normals, scales
}

func msldWorldDeltaToLocal(n [3]float64, dist float64, invM3 math3d.Mat3, isIdent bool) [3]float64 {
	if dist == 0 {
		return [3]float64{}
	}
	dx, dy, dz := n[0]*dist, n[1]*dist, n[2]*dist
	if isIdent {
		return [3]float64{dx, dy, dz}
	}
	dl := invM3.MulVec3(math3d.Vec3{X: float32(dx), Y: float32(dy), Z: float32(dz)})
	return [3]float64{float64(dl.X), float64(dl.Y), float64(dl.Z)}
}

func msldWorldNormalToLocal(n [3]float64, m3 math3d.Mat3, isIdent bool) math3d.Vec3 {
	v := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	if !isIdent {
		v = m3.Transpose().MulVec3(v)
	}
	return msldNormalizeVec3(v)
}

func msldQuadNormal(p0, p1, p2, p3 math3d.Vec3) math3d.Vec3 {
	q0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
	q1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
	q2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
	q3 := [3]float64{float64(p3.X), float64(p3.Y), float64(p3.Z)}

	n1, a1 := msldTriangleNormalArea(q0, q1, q2)
	n2, a2 := msldTriangleNormalArea(q0, q2, q3)
	sx := n1[0]*a1 + n2[0]*a2
	sy := n1[1]*a1 + n2[1]*a2
	sz := n1[2]*a1 + n2[2]*a2
	if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > msldEps {
		return math3d.Vec3{
			X: msldCleanZero32(float32(sx / l)),
			Y: msldCleanZero32(float32(sy / l)),
			Z: msldCleanZero32(float32(sz / l)),
		}
	}
	return math3d.Vec3{Y: 1}
}

func msldVec3LenSq(v math3d.Vec3) float64 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	return x*x + y*y + z*z
}

func msldNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= msldEps || !msldIsFiniteFloat(l) {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: msldCleanZero32(float32(x / l)),
		Y: msldCleanZero32(float32(y / l)),
		Z: msldCleanZero32(float32(z / l)),
	}
}

func msldNegVec3(v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: msldCleanZero32(-v.X),
		Y: msldCleanZero32(-v.Y),
		Z: msldCleanZero32(-v.Z),
	}
}

func msldIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msldIsFiniteVec3(v math3d.Vec3) bool {
	return msldIsFiniteFloat(float64(v.X)) &&
		msldIsFiniteFloat(float64(v.Y)) &&
		msldIsFiniteFloat(float64(v.Z))
}

func msldCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func msldCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func msldCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		msldCleanZero64(v[0]),
		msldCleanZero64(v[1]),
		msldCleanZero64(v[2]),
	}
}

func msldIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func msldWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshsolidify-*.tmp")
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
