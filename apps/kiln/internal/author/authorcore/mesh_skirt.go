package authorcore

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mskrDefaultDepth     = 0.5
	mskrDefaultTaper     = 0.0
	mskrDefaultMaxHeight = 0.0
	mskrMinTaper         = -0.5
	mskrMaxTaper         = 0.5
	mskrWeldScale        = 1e5
	mskrHeightTol        = 1e-6
	mskrEps              = 1e-12
)

// MeshSkirtOptions configures SkirtMeshBuilt and SkirtMeshGLB for generating
// vertical grounding skirts along open mesh boundary edges.
type MeshSkirtOptions struct {
	// Depth is the downward skirt drop distance in metres (must be > 0, default 0.5).
	// When FlatBottom is true, all skirted boundary vertices drop to the flat plane
	// y = minY - Depth; when false, each vertex drops by -Depth from its own Y.
	Depth float64
	// FlatBottom aligns the skirt bottom edge to a single horizontal elevation
	// minY - Depth (default true). When false, the skirt bottom follows the
	// perimeter elevation contour at constant -Depth below each boundary vertex.
	FlatBottom bool
	// Taper horizontally flares (> 0) or tucks (< 0) the skirt bottom away from
	// the mesh XZ center in [-0.5, 0.5] (default 0.0).
	Taper float64
	// MaxHeight optionally restricts skirting to open boundary edges whose
	// endpoints lie within MaxHeight metres of minY (0 disables filtering, default 0.0).
	MaxHeight float64
	// CapBottom closes the underside of a FlatBottom skirt with a flat downward
	// polygon fan (default false). Ignored when FlatBottom is false.
	CapBottom bool
}

// DefaultMeshSkirtOptions returns the default options for SkirtMeshBuilt and SkirtMeshGLB.
func DefaultMeshSkirtOptions() MeshSkirtOptions {
	return MeshSkirtOptions{
		Depth:      mskrDefaultDepth,
		FlatBottom: true,
		Taper:      mskrDefaultTaper,
		MaxHeight:  mskrDefaultMaxHeight,
		CapBottom:  false,
	}
}

// MeshSkirtReport summarizes a SkirtMeshBuilt or SkirtMeshGLB run.
type MeshSkirtReport struct {
	// Warnings name the clips that lost their shape keys.
	Warnings            []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
	Input               string            `json:"input,omitempty"`
	Output              string            `json:"output,omitempty"`
	PrimitivesProcessed int               `json:"primitivesProcessed"`
	BoundaryEdgesFound  int               `json:"boundaryEdgesFound"`
	EdgesSkirted        int               `json:"edgesSkirted"`
	SkirtTrianglesAdded int               `json:"skirtTrianglesAdded"`
	BottomElevation     float64           `json:"bottomElevation"`
	TrianglesBefore     int               `json:"trianglesBefore"`
	TrianglesAfter      int               `json:"trianglesAfter"`
	BoundsMin           [3]float64        `json:"boundsMin"`
	BoundsMax           [3]float64        `json:"boundsMax"`
}

func mskrNormalizeOptions(o *MeshSkirtOptions) error {
	if !mskrIsFiniteFloat(o.Depth) || o.Depth <= 0 {
		return fmt.Errorf("meshskirt: depth must be finite and > 0, got %v", o.Depth)
	}
	if !mskrIsFiniteFloat(o.Taper) || o.Taper < mskrMinTaper || o.Taper > mskrMaxTaper {
		return fmt.Errorf("meshskirt: taper must be finite and in [%v, %v], got %v", mskrMinTaper, mskrMaxTaper, o.Taper)
	}
	if !mskrIsFiniteFloat(o.MaxHeight) || o.MaxHeight < 0 {
		return fmt.Errorf("meshskirt: max-height must be finite and >= 0, got %v", o.MaxHeight)
	}
	return nil
}

type mskrPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mskrEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mskrBoundaryEdge struct {
	a, b   int // original vertex indices of directed open edge a -> b
	sa, sb int // welded spatial IDs of a and b
}

type mskrPartStats struct {
	trisBefore     int
	trisAfter      int
	boundaryFound  int
	edgesSkirted   int
	skirtTrisAdded int
	hasBottomY     bool
	minBottomY     float64
}

// SkirtMeshBuilt detects open boundary edges across all visible drawable parts
// in b and extrudes downward grounding skirts (and optional flat bottom caps)
// in place while preserving original geometry, materials, and vertex attributes.
func SkirtMeshBuilt(b *scenemodel.Built, opts MeshSkirtOptions) (MeshSkirtReport, error) {
	if b == nil {
		return MeshSkirtReport{}, errors.New("meshskirt: nil built scene")
	}
	if err := mskrNormalizeOptions(&opts); err != nil {
		return MeshSkirtReport{}, err
	}

	ident := math3d.Mat4Identity()

	// Pass 1: compute global world-space bounds across all visible drawable parts
	// so multi-primitive meshes share a consistent minY and XZ center.
	var globalMin, globalMax [3]float64
	hasGlobalBounds := false
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mskrNodeVisible(d.Node) {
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
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if mskrIsFiniteVec3(wp) {
					mskrIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &globalMin, &globalMax, &hasGlobalBounds)
				}
			}
		}
	}

	globalMinY := 0.0
	centerX, centerZ := 0.0, 0.0
	if hasGlobalBounds {
		globalMinY = globalMin[1]
		centerX = 0.5 * (globalMin[0] + globalMax[0])
		centerZ = 0.5 * (globalMin[2] + globalMax[2])
	}

	var rep MeshSkirtReport
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	hasBottomY := false
	minBottomY := 0.0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mskrNodeVisible(d.Node) {
			continue
		}

		wm := ident
		invWM := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
			if !isIdent {
				if inv, ok := wm.Inverse(); ok {
					invWM = inv
				}
			}
		}
		m3 := wm.Mat3()

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}

			stats := mskrSkirtMeshInPlace(
				&p.Mesh, &p.VertexColors, p.Skin,
				wm, invWM, m3, isIdent,
				globalMinY, centerX, centerZ, globalMin[0], globalMin[2],
				opts,
			)
			rep.PrimitivesProcessed++
			rep.TrianglesBefore += stats.trisBefore
			rep.TrianglesAfter += stats.trisAfter
			rep.BoundaryEdgesFound += stats.boundaryFound
			rep.EdgesSkirted += stats.edgesSkirted
			rep.SkirtTrianglesAdded += stats.skirtTrisAdded
			if stats.hasBottomY {
				if !hasBottomY || stats.minBottomY < minBottomY {
					minBottomY = stats.minBottomY
					hasBottomY = true
				}
			}

			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if mskrIsFiniteVec3(wp) {
					mskrIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &finalMin, &finalMax, &hasFinalBounds)
				}
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				mskrSkirtMeshInPlace(
					&lod.Mesh, nil, lod.Skin,
					wm, invWM, m3, isIdent,
					globalMinY, centerX, centerZ, globalMin[0], globalMin[2],
					opts,
				)
			}
		}
	}

	if hasBottomY {
		rep.BottomElevation = mskrCleanZero64(minBottomY)
	} else if hasGlobalBounds {
		rep.BottomElevation = mskrCleanZero64(globalMinY)
	}
	if hasFinalBounds {
		rep.BoundsMin = mskrCleanVec3_64(finalMin)
		rep.BoundsMax = mskrCleanVec3_64(finalMax)
	}
	return rep, nil
}

// SkirtMeshGLB loads inPath, extrudes grounding skirts along open boundary edges,
// and writes the resulting GLB atomically to outPath.
func SkirtMeshGLB(inPath, outPath string, opts MeshSkirtOptions) (MeshSkirtReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSkirtReport{}, errors.New("meshskirt: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshSkirtReport{}, errors.New("meshskirt: output path is required")
	}
	if err := mskrNormalizeOptions(&opts); err != nil {
		return MeshSkirtReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshSkirtReport{}, fmt.Errorf("meshskirt: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshSkirtReport{}, fmt.Errorf("meshskirt: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshSkirtReport{}, fmt.Errorf("meshskirt: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshSkirtReport{}, fmt.Errorf("meshskirt: load %s: %s", inPath, d.Message)
			}
		}
		return MeshSkirtReport{}, fmt.Errorf("meshskirt: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := SkirtMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshSkirtReport{}, err
	}

	rep.Warnings = scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "meshskirt")
	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshSkirtReport{}, fmt.Errorf("meshskirt: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSkirtReport{}, fmt.Errorf("meshskirt: mkdir: %w", err)
	}
	if err := mskrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSkirtReport{}, fmt.Errorf("meshskirt: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Core skirt geometry ---

func mskrSkirtMeshInPlace(
	m *render3d.Mesh,
	partVColors *[]math3d.Vec4,
	skin *scenemodel.PartSkin,
	wm, invWM math3d.Mat4,
	m3 math3d.Mat3,
	isIdent bool,
	globalMinY, centerX, centerZ, uvOriginX, uvOriginZ float64,
	opts MeshSkirtOptions,
) mskrPartStats {
	origN := len(m.Positions)
	tris := mskrExtractTriangles(m)
	stats := mskrPartStats{
		trisBefore: len(tris),
		trisAfter:  len(tris),
	}
	if origN == 0 || len(tris) == 0 {
		return stats
	}

	// Step 1: Weld coincident vertices in world space (1e-5 quantization) so UV
	// seams and hard-normal splits are not mistaken for open boundaries.
	worldPos := make([][3]float64, origN)
	spatialIDs := make([]int, origN)
	keyToSpatial := make(map[mskrPosKey]int, origN)
	numSpatial := 0

	for i, pos := range m.Positions {
		wp := pos
		if !isIdent {
			wp = wm.TransformPoint(pos)
		}
		wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
		worldPos[i] = [3]float64{wx, wy, wz}
		key := mskrQuantizePos(wx, wy, wz)
		sid, ok := keyToSpatial[key]
		if !ok {
			sid = numSpatial
			keyToSpatial[key] = sid
			numSpatial++
		}
		spatialIDs[i] = sid
	}

	// Step 2: Build directed half-edge counts on welded vertices and extract open
	// boundary edges (half-edges with no opposite twin).
	directedCounts := make(map[mskrEdgeKey]int, len(tris)*3)
	for _, tri := range tris {
		s0, s1, s2 := spatialIDs[tri[0]], spatialIDs[tri[1]], spatialIDs[tri[2]]
		if s0 == s1 || s1 == s2 || s2 == s0 {
			continue
		}
		directedCounts[mskrEdgeKey{s0, s1}]++
		directedCounts[mskrEdgeKey{s1, s2}]++
		directedCounts[mskrEdgeKey{s2, s0}]++
	}

	seenBoundary := make(map[mskrEdgeKey]struct{})
	var allBoundary []mskrBoundaryEdge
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
			if directedCounts[mskrEdgeKey{sb, sa}] == 0 {
				ek := mskrEdgeKey{sa, sb}
				if _, dup := seenBoundary[ek]; !dup {
					seenBoundary[ek] = struct{}{}
					allBoundary = append(allBoundary, mskrBoundaryEdge{
						a:  e[0],
						b:  e[1],
						sa: sa,
						sb: sb,
					})
				}
			}
		}
	}

	stats.boundaryFound = len(allBoundary)
	if len(allBoundary) == 0 {
		return stats
	}

	// Step 3: Apply optional MaxHeight filter (keep only open edges near minY).
	var skirtEdges []mskrBoundaryEdge
	if opts.MaxHeight > 0 {
		limitY := globalMinY + opts.MaxHeight + mskrHeightTol
		for _, be := range allBoundary {
			if worldPos[be.a][1] <= limitY && worldPos[be.b][1] <= limitY {
				skirtEdges = append(skirtEdges, be)
			}
		}
	} else {
		skirtEdges = allBoundary
	}

	stats.edgesSkirted = len(skirtEdges)
	if len(skirtEdges) == 0 {
		return stats
	}

	// Step 4: Chain skirted boundary edges into ordered contours for continuous
	// arc-length UVs and per-loop bottom capping.
	chains := mskrChainBoundaryEdges(skirtEdges)

	// Materialize existing attributes and indices before appending skirt geometry.
	hasUVs := len(m.UVs) == origN
	hasUV2s := len(m.UV2s) == origN
	hasColors := len(m.Colors) == origN
	hasLinearColors := len(m.LinearColors) == origN
	hasTangents := len(m.Tangents) == origN
	hasPartVColors := partVColors != nil && len(*partVColors) == origN
	hasSkin := skin != nil && len(skin.Joints) == origN && len(skin.Weights) == origN

	// Ensure original vertices have normals so appended skirt normals match vertex count.
	if len(m.Normals) != origN {
		m.Normals = mskrComputeFallbackNormals(m.Positions, tris)
	}

	outIndices := make([]uint32, 0, len(tris)*3+len(skirtEdges)*6)
	var added []uint32 // the corners of each face of the skirt
	for _, tri := range tris {
		outIndices = append(outIndices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}

	targetY := globalMinY - opts.Depth
	downLocalNorm := mskrWorldNormalToLocal([3]float64{0, -1, 0}, m3, isIdent)

	// Step 5: Emit outward-facing vertical skirt quads along each contour chain.
	for _, chain := range chains {
		uCursor := 0.0

		// Track bottom positions in world space for optional bottom cap fan.
		type mskrCapEdge struct {
			aIdx, bIdx int
			botAW      [3]float64
			botBW      [3]float64
		}
		var capEdges []mskrCapEdge

		for _, be := range chain {
			topAW := worldPos[be.a]
			topBW := worldPos[be.b]

			botAW := mskrComputeBottomWorld(topAW, targetY, centerX, centerZ, opts)
			botBW := mskrComputeBottomWorld(topBW, targetY, centerX, centerZ, opts)

			if !stats.hasBottomY || botAW[1] < stats.minBottomY {
				stats.minBottomY = botAW[1]
				stats.hasBottomY = true
			}
			if botBW[1] < stats.minBottomY {
				stats.minBottomY = botBW[1]
			}

			topAL := m.Positions[be.a]
			topBL := m.Positions[be.b]
			botAL := mskrWorldPointToLocal(botAW, invWM, isIdent)
			botBL := mskrWorldPointToLocal(botBW, invWM, isIdent)

			// Compute outward world normal for quad (topA, botA, botB, topB).
			nw := mskrSkirtQuadWorldNormal(topAW, botAW, botBW, topBW)
			nl := mskrWorldNormalToLocal(nw, m3, isIdent)

			dx := topBW[0] - topAW[0]
			dz := topBW[2] - topAW[2]
			edgeLenXZ := math.Hypot(dx, dz)
			u0 := uCursor
			u1 := uCursor + edgeLenXZ
			uCursor = u1

			vA := math.Max(0, topAW[1]-botAW[1])
			vB := math.Max(0, topBW[1]-botBW[1])

			base := uint32(len(m.Positions))
			m.Positions = append(m.Positions, topAL, botAL, botBL, topBL)
			m.Normals = append(m.Normals, nl, nl, nl, nl)

			if hasUVs {
				m.UVs = append(m.UVs,
					math3d.Vec2{X: mskrCleanZero32(float32(u0)), Y: 0},
					math3d.Vec2{X: mskrCleanZero32(float32(u0)), Y: mskrCleanZero32(float32(vA))},
					math3d.Vec2{X: mskrCleanZero32(float32(u1)), Y: mskrCleanZero32(float32(vB))},
					math3d.Vec2{X: mskrCleanZero32(float32(u1)), Y: 0},
				)
			}
			if hasUV2s {
				m.UV2s = append(m.UV2s,
					math3d.Vec2{X: mskrCleanZero32(float32(u0)), Y: 0},
					math3d.Vec2{X: mskrCleanZero32(float32(u0)), Y: mskrCleanZero32(float32(vA))},
					math3d.Vec2{X: mskrCleanZero32(float32(u1)), Y: mskrCleanZero32(float32(vB))},
					math3d.Vec2{X: mskrCleanZero32(float32(u1)), Y: 0},
				)
			}
			if hasColors {
				cA, cB := m.Colors[be.a], m.Colors[be.b]
				m.Colors = append(m.Colors, cA, cA, cB, cB)
			}
			if hasLinearColors {
				cA, cB := m.LinearColors[be.a], m.LinearColors[be.b]
				m.LinearColors = append(m.LinearColors, cA, cA, cB, cB)
			}
			if hasTangents {
				tA, tB := m.Tangents[be.a], m.Tangents[be.b]
				m.Tangents = append(m.Tangents, tA, tA, tB, tB)
			}
			if hasPartVColors {
				cA, cB := (*partVColors)[be.a], (*partVColors)[be.b]
				*partVColors = append(*partVColors, cA, cA, cB, cB)
			}
			if hasSkin {
				jA, jB := skin.Joints[be.a], skin.Joints[be.b]
				wA, wB := skin.Weights[be.a], skin.Weights[be.b]
				skin.Joints = append(skin.Joints, jA, jA, jB, jB)
				skin.Weights = append(skin.Weights, wA, wA, wB, wB)
			}

			outIndices = append(outIndices,
				base, base+1, base+2,
				base, base+2, base+3,
			)
			added = append(added, 4)
			stats.skirtTrisAdded += 2

			if opts.CapBottom && opts.FlatBottom {
				capEdges = append(capEdges, mskrCapEdge{
					aIdx:  be.a,
					bIdx:  be.b,
					botAW: botAW,
					botBW: botBW,
				})
			}
		}

		// Step 6: Optional flat bottom cap polygon fan when FlatBottom && CapBottom.
		if opts.CapBottom && opts.FlatBottom && len(capEdges) >= 3 {
			var sumX, sumZ float64
			for _, ce := range capEdges {
				sumX += ce.botAW[0]
				sumZ += ce.botAW[2]
			}
			invCount := 1.0 / float64(len(capEdges))
			centW := [3]float64{sumX * invCount, targetY, sumZ * invCount}
			centL := mskrWorldPointToLocal(centW, invWM, isIdent)

			centIdx := uint32(len(m.Positions))
			m.Positions = append(m.Positions, centL)
			m.Normals = append(m.Normals, downLocalNorm)

			if hasUVs {
				m.UVs = append(m.UVs, math3d.Vec2{
					X: mskrCleanZero32(float32(centW[0] - uvOriginX)),
					Y: mskrCleanZero32(float32(centW[2] - uvOriginZ)),
				})
			}
			if hasUV2s {
				m.UV2s = append(m.UV2s, math3d.Vec2{
					X: mskrCleanZero32(float32(centW[0] - uvOriginX)),
					Y: mskrCleanZero32(float32(centW[2] - uvOriginZ)),
				})
			}
			if hasColors {
				m.Colors = append(m.Colors, m.Colors[capEdges[0].aIdx])
			}
			if hasLinearColors {
				var sumC math3d.Vec4
				for _, ce := range capEdges {
					c := m.LinearColors[ce.aIdx]
					sumC.X += c.X
					sumC.Y += c.Y
					sumC.Z += c.Z
					sumC.W += c.W
				}
				f := float32(invCount)
				m.LinearColors = append(m.LinearColors, math3d.Vec4{X: sumC.X * f, Y: sumC.Y * f, Z: sumC.Z * f, W: sumC.W * f})
			}
			if hasTangents {
				m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1})
			}
			if hasPartVColors {
				var sumC math3d.Vec4
				for _, ce := range capEdges {
					c := (*partVColors)[ce.aIdx]
					sumC.X += c.X
					sumC.Y += c.Y
					sumC.Z += c.Z
					sumC.W += c.W
				}
				f := float32(invCount)
				*partVColors = append(*partVColors, math3d.Vec4{X: sumC.X * f, Y: sumC.Y * f, Z: sumC.Z * f, W: sumC.W * f})
			}
			if hasSkin {
				skin.Joints = append(skin.Joints, skin.Joints[capEdges[0].aIdx])
				skin.Weights = append(skin.Weights, skin.Weights[capEdges[0].aIdx])
			}

			for _, ce := range capEdges {
				botAL := mskrWorldPointToLocal(ce.botAW, invWM, isIdent)
				botBL := mskrWorldPointToLocal(ce.botBW, invWM, isIdent)

				idxA := uint32(len(m.Positions))
				idxB := idxA + 1
				m.Positions = append(m.Positions, botAL, botBL)
				m.Normals = append(m.Normals, downLocalNorm, downLocalNorm)

				if hasUVs {
					m.UVs = append(m.UVs,
						math3d.Vec2{X: mskrCleanZero32(float32(ce.botAW[0] - uvOriginX)), Y: mskrCleanZero32(float32(ce.botAW[2] - uvOriginZ))},
						math3d.Vec2{X: mskrCleanZero32(float32(ce.botBW[0] - uvOriginX)), Y: mskrCleanZero32(float32(ce.botBW[2] - uvOriginZ))},
					)
				}
				if hasUV2s {
					m.UV2s = append(m.UV2s,
						math3d.Vec2{X: mskrCleanZero32(float32(ce.botAW[0] - uvOriginX)), Y: mskrCleanZero32(float32(ce.botAW[2] - uvOriginZ))},
						math3d.Vec2{X: mskrCleanZero32(float32(ce.botBW[0] - uvOriginX)), Y: mskrCleanZero32(float32(ce.botBW[2] - uvOriginZ))},
					)
				}
				if hasColors {
					m.Colors = append(m.Colors, m.Colors[ce.aIdx], m.Colors[ce.bIdx])
				}
				if hasLinearColors {
					m.LinearColors = append(m.LinearColors, m.LinearColors[ce.aIdx], m.LinearColors[ce.bIdx])
				}
				if hasTangents {
					m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1})
				}
				if hasPartVColors {
					*partVColors = append(*partVColors, (*partVColors)[ce.aIdx], (*partVColors)[ce.bIdx])
				}
				if hasSkin {
					skin.Joints = append(skin.Joints, skin.Joints[ce.aIdx], skin.Joints[ce.bIdx])
					skin.Weights = append(skin.Weights, skin.Weights[ce.aIdx], skin.Weights[ce.bIdx])
				}

				// Downward-facing (-Y) triangle whose boundary edge botB -> botA
				// matches the skirt bottom edge botA -> botB with opposite orientation.
				outIndices = append(outIndices, centIdx, idxB, idxA)
				added = append(added, 3)
				stats.skirtTrisAdded++
			}
		}
	}

	m.Indices = outIndices
	m.Faces = meshfaces.Extend(m.Faces, len(tris), added...)
	if hasTangents && hasUVs {
		_ = GenerateGLTFAwareTangents(m)
	}

	stats.trisAfter = len(outIndices) / 3
	return stats
}

// --- Contour chaining & geometry helpers ---

func mskrChainBoundaryEdges(edges []mskrBoundaryEdge) [][]mskrBoundaryEdge {
	outgoing := make(map[int][]int, len(edges))
	for i, e := range edges {
		outgoing[e.sa] = append(outgoing[e.sa], i)
	}
	used := make([]bool, len(edges))
	var chains [][]mskrBoundaryEdge

	for start := range edges {
		if used[start] {
			continue
		}
		used[start] = true
		chain := []mskrBoundaryEdge{edges[start]}
		cur := edges[start].sb
		for {
			nextIdx := -1
			for _, cand := range outgoing[cur] {
				if !used[cand] {
					nextIdx = cand
					break
				}
			}
			if nextIdx < 0 {
				break
			}
			used[nextIdx] = true
			chain = append(chain, edges[nextIdx])
			cur = edges[nextIdx].sb
		}
		chains = append(chains, chain)
	}
	return chains
}

func mskrComputeBottomWorld(top [3]float64, targetY, centerX, centerZ float64, opts MeshSkirtOptions) [3]float64 {
	botY := top[1] - opts.Depth
	if opts.FlatBottom {
		botY = targetY
	}
	scale := 1.0 + opts.Taper
	botX := centerX + (top[0]-centerX)*scale
	botZ := centerZ + (top[2]-centerZ)*scale
	return [3]float64{botX, botY, botZ}
}

func mskrSkirtQuadWorldNormal(p0, p1, p2, p3 [3]float64) [3]float64 {
	n1, a1 := mskrTriangleNormalArea(p0, p1, p2)
	n2, a2 := mskrTriangleNormalArea(p0, p2, p3)
	sx := n1[0]*a1 + n2[0]*a2
	sy := n1[1]*a1 + n2[1]*a2
	sz := n1[2]*a1 + n2[2]*a2
	if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mskrEps && mskrIsFiniteFloat(l) {
		return [3]float64{sx / l, sy / l, sz / l}
	}
	// Fallback: horizontal outward perpendicular to top edge p0 -> p3.
	dx := p3[0] - p0[0]
	dz := p3[2] - p0[2]
	if l := math.Hypot(dx, dz); l > mskrEps {
		return [3]float64{-dz / l, 0, dx / l}
	}
	return [3]float64{0, 0, 1}
}

func mskrComputeFallbackNormals(positions []math3d.Vec3, tris [][3]int) []math3d.Vec3 {
	acc := make([][3]float64, len(positions))
	for _, tri := range tris {
		p0 := [3]float64{float64(positions[tri[0]].X), float64(positions[tri[0]].Y), float64(positions[tri[0]].Z)}
		p1 := [3]float64{float64(positions[tri[1]].X), float64(positions[tri[1]].Y), float64(positions[tri[1]].Z)}
		p2 := [3]float64{float64(positions[tri[2]].X), float64(positions[tri[2]].Y), float64(positions[tri[2]].Z)}
		n, area := mskrTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		for _, idx := range tri {
			acc[idx][0] += n[0] * area
			acc[idx][1] += n[1] * area
			acc[idx][2] += n[2] * area
		}
	}
	out := make([]math3d.Vec3, len(positions))
	for i, a := range acc {
		if l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]); l > mskrEps {
			out[i] = math3d.Vec3{
				X: mskrCleanZero32(float32(a[0] / l)),
				Y: mskrCleanZero32(float32(a[1] / l)),
				Z: mskrCleanZero32(float32(a[2] / l)),
			}
		} else {
			out[i] = math3d.Vec3{Y: 1}
		}
	}
	return out
}

func mskrNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mskrQuantizePos(x, y, z float64) mskrPosKey {
	return mskrPosKey{
		X: int64(math.Round(x * mskrWeldScale)),
		Y: int64(math.Round(y * mskrWeldScale)),
		Z: int64(math.Round(z * mskrWeldScale)),
	}
}

func mskrExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mskrTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mskrEps || !mskrIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mskrWorldPointToLocal(p [3]float64, invWM math3d.Mat4, isIdent bool) math3d.Vec3 {
	v := math3d.Vec3{
		X: mskrCleanZero32(float32(p[0])),
		Y: mskrCleanZero32(float32(p[1])),
		Z: mskrCleanZero32(float32(p[2])),
	}
	if isIdent {
		return v
	}
	lv := invWM.TransformPoint(v)
	return math3d.Vec3{
		X: mskrCleanZero32(lv.X),
		Y: mskrCleanZero32(lv.Y),
		Z: mskrCleanZero32(lv.Z),
	}
}

func mskrWorldNormalToLocal(n [3]float64, m3 math3d.Mat3, isIdent bool) math3d.Vec3 {
	v := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	if !isIdent {
		v = m3.Transpose().MulVec3(v)
	}
	return mskrNormalizeVec3(v)
}

func mskrNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= mskrEps || !mskrIsFiniteFloat(l) {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: mskrCleanZero32(float32(x / l)),
		Y: mskrCleanZero32(float32(y / l)),
		Z: mskrCleanZero32(float32(z / l)),
	}
}

func mskrIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mskrIsFiniteVec3(v math3d.Vec3) bool {
	return mskrIsFiniteFloat(float64(v.X)) &&
		mskrIsFiniteFloat(float64(v.Y)) &&
		mskrIsFiniteFloat(float64(v.Z))
}

func mskrCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mskrCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mskrCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mskrCleanZero64(v[0]),
		mskrCleanZero64(v[1]),
		mskrCleanZero64(v[2]),
	}
}

func mskrIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mskrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshskirt-*.tmp")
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
