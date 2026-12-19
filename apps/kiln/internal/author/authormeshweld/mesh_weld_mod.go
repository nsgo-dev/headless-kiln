package authormeshweld

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	mwldmDefaultDistance       = 0.001
	mwldmDefaultUVThreshold    = 1e-4
	mwldmDefaultNormalAngleDeg = 30.0
	mwldmMinNormalAngleDeg     = 0.0
	mwldmMaxNormalAngleDeg     = 180.0
	mwldmEps                   = 1e-12
	mwldmCosEps                = 1e-7
	mwldmCellCoordLimit        = 1e15
)

// MeshWeldOptions configures MeshWeldBuilt and MeshWeldGLB.
type MeshWeldOptions struct {
	// Distance is the spatial merge threshold in meters (> 0, default 0.001).
	Distance float64
	// RespectUVs requires TEXCOORD_0 coordinates to match within UVThreshold before welding (default true).
	RespectUVs bool
	// RespectNormals requires vertex normal dot product >= cos(NormalAngleDeg) before welding (default false).
	RespectNormals bool
	// UVThreshold is the 2D UV distance tolerance used when RespectUVs is true (>= 0, default 1e-4).
	UVThreshold float64
	// NormalAngleDeg is the normal angle tolerance in degrees [0, 180] used when RespectNormals is true (default 30.0).
	NormalAngleDeg float64
	// DropDegenerates removes triangles whose welded vertex indices collapse (default true).
	DropDegenerates bool
	// RecomputeNormals recomputes smooth area-and-angle-weighted vertex normals after welding (default false).
	RecomputeNormals bool
	// Mode is WeldModeAll (empty means all) or WeldModeConnected, which merges only along edges shorter than Distance.
	Mode string
}

// DefaultMeshWeldOptions returns the default merge-by-distance mesh weld options.
func DefaultMeshWeldOptions() MeshWeldOptions {
	return MeshWeldOptions{
		Distance:         mwldmDefaultDistance,
		RespectUVs:       true,
		RespectNormals:   false,
		UVThreshold:      mwldmDefaultUVThreshold,
		NormalAngleDeg:   mwldmDefaultNormalAngleDeg,
		DropDegenerates:  true,
		RecomputeNormals: false,
	}
}

// MeshWeldReport summarizes a MeshWeldBuilt or MeshWeldGLB run.
type MeshWeldReport struct {
	Input               string  `json:"input,omitempty"`
	Output              string  `json:"output,omitempty"`
	PrimitivesProcessed int     `json:"primitivesProcessed"`
	VerticesBefore      int     `json:"verticesBefore"`
	VerticesAfter       int     `json:"verticesAfter"`
	VerticesMerged      int     `json:"verticesMerged"`
	TrianglesBefore     int     `json:"trianglesBefore"`
	TrianglesAfter      int     `json:"trianglesAfter"`
	DegeneratesDropped  int     `json:"degeneratesDropped"`
	Distance            float64 `json:"distance"`
	Mode                string  `json:"mode,omitempty"`
}

func mwldmValidateOptions(opts MeshWeldOptions) error {
	if !mwldmIsFiniteFloat(opts.Distance) || opts.Distance <= 0 {
		return fmt.Errorf("meshweld: distance must be finite and > 0, got %v", opts.Distance)
	}
	if !mwldmIsFiniteFloat(opts.UVThreshold) || opts.UVThreshold < 0 {
		return fmt.Errorf("meshweld: uv-threshold must be finite and >= 0, got %v", opts.UVThreshold)
	}
	if !mwldmIsFiniteFloat(opts.NormalAngleDeg) || opts.NormalAngleDeg < mwldmMinNormalAngleDeg || opts.NormalAngleDeg > mwldmMaxNormalAngleDeg {
		return fmt.Errorf("meshweld: normal-angle must be finite and in [%.0f, %.0f], got %v",
			mwldmMinNormalAngleDeg, mwldmMaxNormalAngleDeg, opts.NormalAngleDeg)
	}
	return weldValidMode("meshweld", opts.Mode)
}

// MeshWeldBuilt merges duplicate and nearly-coincident vertices within opts.Distance
// across every primitive of b in place, optionally preserving UV and normal seam
// boundaries, dropping collapsed degenerate triangles, and compacting vertex buffers.
func MeshWeldBuilt(b *scenemodel.Built, opts MeshWeldOptions) (MeshWeldReport, error) {
	if b == nil {
		return MeshWeldReport{}, errors.New("meshweld: nil built scene")
	}
	if err := mwldmValidateOptions(opts); err != nil {
		return MeshWeldReport{}, err
	}

	rep := MeshWeldReport{
		Distance: mwldmCleanZero64(opts.Distance),
	}
	if opts.Mode == WeldModeConnected {
		rep.Mode = WeldModeConnected
	}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var bounds math3d.AABB
		hasBounds := false
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			rep.PrimitivesProcessed++
			mwldmWeldPart(p, opts, &rep)
			for li := range p.LODs {
				lm := &p.LODs[li].Mesh
				if len(lm.Positions) == 0 {
					continue
				}
				mwldmWeldMeshAndSkin(lm, nil, p.LODs[li].Skin, opts, nil)
			}
			if len(p.Mesh.Positions) > 0 {
				pb := p.Mesh.Bounds()
				if !hasBounds {
					bounds = pb
					hasBounds = true
				} else {
					bounds = mwldmUnionAABB(bounds, pb)
				}
			}
		}
		if d.Node != nil && hasBounds {
			d.Node.LocalBounds = bounds
		}
	}
	return rep, nil
}

// MeshWeldGLB loads inPath, welds coincident vertices according to opts, updates
// mesh bounds, and writes the resulting deterministic GLB atomically to outPath.
func MeshWeldGLB(inPath, outPath string, opts MeshWeldOptions) (MeshWeldReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshWeldReport{}, errors.New("meshweld: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshWeldReport{}, errors.New("meshweld: output path is required")
	}
	if err := mwldmValidateOptions(opts); err != nil {
		return MeshWeldReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshWeldReport{}, fmt.Errorf("meshweld: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshWeldReport{}, fmt.Errorf("meshweld: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshWeldReport{}, fmt.Errorf("meshweld: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshWeldReport{}, fmt.Errorf("meshweld: load %s: %s", inPath, d.Message)
			}
		}
		return MeshWeldReport{}, fmt.Errorf("meshweld: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	// Preserve raw authored normals, tangents, and skinning weights from the source GLB
	// because scenemodel.Build may omit tangents on non-normal-mapped materials.
	if rawBytes, readErr := os.ReadFile(absIn); readErr == nil {
		mwldmSyncAuthoredAttributes(sc.Built, rawBytes)
	}

	rep, err := MeshWeldBuilt(sc.Built, opts)
	if err != nil {
		return MeshWeldReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshWeldReport{}, fmt.Errorf("meshweld: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWeldReport{}, fmt.Errorf("meshweld: mkdir: %w", err)
	}
	if err := mwldmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWeldReport{}, fmt.Errorf("meshweld: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mwldmSyncAuthoredAttributes(b *scenemodel.Built, rawBytes []byte) {
	doc, err := gltf.Load(rawBytes, nil)
	if err != nil || doc == nil {
		return
	}

	var rawPrims []*gltf.Primitive
	var walk func(nodeIdx int)
	walk = func(nodeIdx int) {
		if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
			return
		}
		nd := &doc.Nodes[nodeIdx]
		if nd.Mesh >= 0 && nd.Mesh < len(doc.Meshes) {
			gm := &doc.Meshes[nd.Mesh]
			for pi := range gm.Primitives {
				rawPrims = append(rawPrims, &gm.Primitives[pi])
			}
		}
		for _, ch := range nd.Children {
			walk(ch)
		}
	}

	if len(doc.Scenes) > 0 {
		si := doc.Scene
		if si < 0 || si >= len(doc.Scenes) {
			si = 0
		}
		for _, rootIdx := range doc.Scenes[si].Roots {
			walk(rootIdx)
		}
	} else {
		for ni := range doc.Nodes {
			if doc.Nodes[ni].Parent < 0 {
				walk(ni)
			}
		}
	}

	var builtParts []*scenemodel.Part
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) == 0 {
				continue
			}
			builtParts = append(builtParts, &d.Parts[pi])
		}
	}

	if len(rawPrims) != len(builtParts) {
		return
	}
	for i, part := range builtParts {
		rp := rawPrims[i]
		n := len(part.Mesh.Positions)
		if len(rp.Positions) != n || n == 0 {
			continue
		}
		if len(rp.Normals) == n {
			part.Mesh.Normals = append([]math3d.Vec3(nil), rp.Normals...)
		}
		if len(rp.Tangents) == n {
			part.Mesh.Tangents = append([]math3d.Vec4(nil), rp.Tangents...)
		} else {
			part.Mesh.Tangents = nil
		}
		if part.Skin != nil && len(rp.Weights0) == n {
			part.Skin.Weights = append([]math3d.Vec4(nil), rp.Weights0...)
		}
	}
}

type mwldmCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mwldmCluster struct {
	seedPos   [3]float64
	seedUV    [2]float64
	seedNorm  [3]float64
	hasNorm   bool
	posSum    [3]float64
	normSum   [3]float64
	uvSum     [2]float64
	uv2Sum    [2]float64
	tanSum    [3]float64
	tanWSum   float64
	linColSum [4]float64
	colSum    [4]float64
	vColSum   [4]float64
	members   []int
	count     int
}

func mwldmWeldPart(p *scenemodel.Part, opts MeshWeldOptions, rep *MeshWeldReport) {
	mwldmWeldMeshAndSkin(&p.Mesh, &p.VertexColors, p.Skin, opts, rep)
}

func mwldmWeldMeshAndSkin(
	m *render3d.Mesh,
	vertexColorsPtr *[]math3d.Vec4,
	skin *scenemodel.PartSkin,
	opts MeshWeldOptions,
	rep *MeshWeldReport,
) {
	n := len(m.Positions)
	if n == 0 {
		return
	}

	hasNormals := len(m.Normals) == n
	hasUVs := len(m.UVs) == n
	hasUV2s := len(m.UV2s) == n
	hasTangents := len(m.Tangents) == n
	hasLinearColors := len(m.LinearColors) == n
	hasColors := len(m.Colors) == n
	hasPartVColors := vertexColorsPtr != nil && len(*vertexColorsPtr) == n
	hasSkin := skin != nil && len(skin.Joints) == n && len(skin.Weights) == n

	checkUVs := opts.RespectUVs && hasUVs
	checkNormals := opts.RespectNormals && hasNormals

	distSq := opts.Distance * opts.Distance
	uvThreshSq := opts.UVThreshold * opts.UVThreshold
	invDist := 1.0 / opts.Distance
	cosThresh := math.Cos(opts.NormalAngleDeg*math.Pi/180.0) - mwldmCosEps

	unitNormals := make([][3]float64, 0)
	unitNormalsOK := make([]bool, 0)
	if hasNormals {
		unitNormals = make([][3]float64, n)
		unitNormalsOK = make([]bool, n)
		for i, nv := range m.Normals {
			unitNormals[i], unitNormalsOK[i] = mwldmNormalize3(mwldmVec3To64(nv))
		}
	}

	// Deterministic greedy spatial hash clustering in ascending vertex order.
	grid := make(map[mwldmCellKey][]int, n)
	clusters := make([]mwldmCluster, 0, n)
	vertToCluster := make([]int, n)

	// Connected mode joins only the ends of short edges, under the same UV and normal seam tests as the spatial search.
	var roots []int
	if opts.Mode == WeldModeConnected {
		roots = weldConnectedRoots(n, mwldmTriCount(m), func(t int) (uint32, uint32, uint32) {
			return mwldmTriIndices(m, t)
		}, m.Positions, distSq, func(a, b int) bool {
			if checkUVs {
				du := float64(m.UVs[a].X) - float64(m.UVs[b].X)
				dv := float64(m.UVs[a].Y) - float64(m.UVs[b].Y)
				if du*du+dv*dv > uvThreshSq {
					return false
				}
			}
			if checkNormals && unitNormalsOK[a] && unitNormalsOK[b] && opts.NormalAngleDeg < mwldmMaxNormalAngleDeg {
				if mwldmDot3(unitNormals[a], unitNormals[b]) < cosThresh {
					return false
				}
			}
			return true
		})
	}

	for i := range n {
		pos := mwldmVec3To64(m.Positions[i])
		finitePos := mwldmIsFinite3(pos)
		var uv [2]float64
		if hasUVs {
			uv = [2]float64{float64(m.UVs[i].X), float64(m.UVs[i].Y)}
		}
		var norm [3]float64
		normOK := false
		if hasNormals {
			norm = unitNormals[i]
			normOK = unitNormalsOK[i]
		}

		bestCluster := -1
		bestDistSq := math.Inf(1)

		var cell mwldmCellKey
		if roots != nil {
			if r := roots[i]; r != i {
				bestCluster = vertToCluster[r]
			}
		} else if finitePos {
			cell = mwldmCellKey{
				X: mwldmCellCoord(pos[0], invDist),
				Y: mwldmCellCoord(pos[1], invDist),
				Z: mwldmCellCoord(pos[2], invDist),
			}
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						nbCell := mwldmCellKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
						bucket := grid[nbCell]
						for _, cid := range bucket {
							cl := &clusters[cid]
							d2 := mwldmDistSq3(pos, cl.seedPos)
							if d2 > distSq {
								continue
							}
							if checkUVs {
								du := uv[0] - cl.seedUV[0]
								dv := uv[1] - cl.seedUV[1]
								if du*du+dv*dv > uvThreshSq {
									continue
								}
							}
							if checkNormals && normOK && cl.hasNorm && opts.NormalAngleDeg < mwldmMaxNormalAngleDeg {
								if mwldmDot3(norm, cl.seedNorm) < cosThresh {
									continue
								}
							}
							if d2 < bestDistSq || (d2 == bestDistSq && (bestCluster < 0 || cid < bestCluster)) {
								bestDistSq = d2
								bestCluster = cid
							}
						}
					}
				}
			}
		}

		if bestCluster < 0 {
			bestCluster = len(clusters)
			clusters = append(clusters, mwldmCluster{
				seedPos:  pos,
				seedUV:   uv,
				seedNorm: norm,
				hasNorm:  normOK,
			})
			if finitePos {
				grid[cell] = append(grid[cell], bestCluster)
			}
		}

		cl := &clusters[bestCluster]
		vertToCluster[i] = bestCluster
		cl.count++
		if hasSkin {
			cl.members = append(cl.members, i)
		}
		if finitePos {
			cl.posSum[0] += pos[0]
			cl.posSum[1] += pos[1]
			cl.posSum[2] += pos[2]
		}
		if hasNormals {
			if normOK {
				cl.normSum[0] += norm[0]
				cl.normSum[1] += norm[1]
				cl.normSum[2] += norm[2]
			} else {
				nv := mwldmVec3To64(m.Normals[i])
				if mwldmIsFinite3(nv) {
					cl.normSum[0] += nv[0]
					cl.normSum[1] += nv[1]
					cl.normSum[2] += nv[2]
				}
			}
		}
		if hasUVs {
			cl.uvSum[0] += uv[0]
			cl.uvSum[1] += uv[1]
		}
		if hasUV2s {
			cl.uv2Sum[0] += float64(m.UV2s[i].X)
			cl.uv2Sum[1] += float64(m.UV2s[i].Y)
		}
		if hasTangents {
			tv := m.Tangents[i]
			cl.tanSum[0] += float64(tv.X)
			cl.tanSum[1] += float64(tv.Y)
			cl.tanSum[2] += float64(tv.Z)
			cl.tanWSum += float64(tv.W)
		}
		if hasLinearColors {
			c := m.LinearColors[i]
			cl.linColSum[0] += float64(c.X)
			cl.linColSum[1] += float64(c.Y)
			cl.linColSum[2] += float64(c.Z)
			cl.linColSum[3] += float64(c.W)
		}
		if hasColors {
			c := uint32(m.Colors[i])
			cl.colSum[0] += float64((c >> 24) & 0xff)
			cl.colSum[1] += float64((c >> 16) & 0xff)
			cl.colSum[2] += float64((c >> 8) & 0xff)
			cl.colSum[3] += float64(c & 0xff)
		}
		if hasPartVColors {
			c := (*vertexColorsPtr)[i]
			cl.vColSum[0] += float64(c.X)
			cl.vColSum[1] += float64(c.Y)
			cl.vColSum[2] += float64(c.Z)
			cl.vColSum[3] += float64(c.W)
		}
	}

	// Remap triangles and optionally drop degenerate triangles.
	triBefore := mwldmTriCount(m)
	remappedIdx := make([]uint32, 0, triBefore*3)
	degenDropped := 0

	for t := range triBefore {
		i0, i1, i2 := mwldmTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			if opts.DropDegenerates {
				degenDropped++
			}
			continue
		}
		c0 := uint32(vertToCluster[i0])
		c1 := uint32(vertToCluster[i1])
		c2 := uint32(vertToCluster[i2])
		if opts.DropDegenerates && (c0 == c1 || c1 == c2 || c0 == c2) {
			degenDropped++
			continue
		}
		remappedIdx = append(remappedIdx, c0, c1, c2)
	}

	// Determine which clusters survive compaction (preserving ascending cluster order).
	numClusters := len(clusters)
	clusterToOut := make([]int, numClusters)
	for i := range clusterToOut {
		clusterToOut[i] = -1
	}

	var keptClusters []int
	if triBefore > 0 && len(remappedIdx) > 0 {
		used := make([]bool, numClusters)
		for _, cid := range remappedIdx {
			used[cid] = true
		}
		keptClusters = make([]int, 0, numClusters)
		for cid, isUsed := range used {
			if isUsed {
				clusterToOut[cid] = len(keptClusters)
				keptClusters = append(keptClusters, cid)
			}
		}
		for i, cid := range remappedIdx {
			remappedIdx[i] = uint32(clusterToOut[cid])
		}
	} else {
		keptClusters = make([]int, numClusters)
		for cid := range numClusters {
			clusterToOut[cid] = cid
			keptClusters[cid] = cid
		}
	}

	outN := len(keptClusters)
	newPositions := make([]math3d.Vec3, outN)
	var newNormals []math3d.Vec3
	if hasNormals {
		newNormals = make([]math3d.Vec3, outN)
	}
	var newUVs []math3d.Vec2
	if hasUVs {
		newUVs = make([]math3d.Vec2, outN)
	}
	var newUV2s []math3d.Vec2
	if hasUV2s {
		newUV2s = make([]math3d.Vec2, outN)
	}
	var newTangents []math3d.Vec4
	if hasTangents {
		newTangents = make([]math3d.Vec4, outN)
	}
	var newLinearColors []math3d.Vec4
	if hasLinearColors {
		newLinearColors = make([]math3d.Vec4, outN)
	}
	var newColors []core.Color
	if hasColors {
		newColors = make([]core.Color, outN)
	}
	var newPartVColors []math3d.Vec4
	if hasPartVColors {
		newPartVColors = make([]math3d.Vec4, outN)
	}
	var newJoints [][4]uint16
	var newWeights []math3d.Vec4
	if hasSkin {
		newJoints = make([][4]uint16, outN)
		newWeights = make([]math3d.Vec4, outN)
	}

	for outIdx, cid := range keptClusters {
		cl := &clusters[cid]
		invC := 1.0 / float64(cl.count)

		newPositions[outIdx] = math3d.Vec3{
			X: mwldmCleanZero32(float32(cl.posSum[0] * invC)),
			Y: mwldmCleanZero32(float32(cl.posSum[1] * invC)),
			Z: mwldmCleanZero32(float32(cl.posSum[2] * invC)),
		}

		var unitN [3]float64
		if hasNormals {
			if u, ok := mwldmNormalize3(cl.normSum); ok {
				unitN = u
			} else if cl.hasNorm {
				unitN = cl.seedNorm
			} else {
				unitN = [3]float64{0, 1, 0}
			}
			newNormals[outIdx] = math3d.Vec3{
				X: mwldmCleanZero32(float32(unitN[0])),
				Y: mwldmCleanZero32(float32(unitN[1])),
				Z: mwldmCleanZero32(float32(unitN[2])),
			}
		}

		if hasUVs {
			newUVs[outIdx] = math3d.Vec2{
				X: mwldmCleanZero32(float32(cl.uvSum[0] * invC)),
				Y: mwldmCleanZero32(float32(cl.uvSum[1] * invC)),
			}
		}
		if hasUV2s {
			newUV2s[outIdx] = math3d.Vec2{
				X: mwldmCleanZero32(float32(cl.uv2Sum[0] * invC)),
				Y: mwldmCleanZero32(float32(cl.uv2Sum[1] * invC)),
			}
		}
		if hasTangents {
			tVec := cl.tanSum
			if hasNormals {
				// Gram-Schmidt orthogonalize welded tangent against welded normal.
				d := mwldmDot3(unitN, tVec)
				tVec = [3]float64{
					tVec[0] - unitN[0]*d,
					tVec[1] - unitN[1]*d,
					tVec[2] - unitN[2]*d,
				}
			}
			tUnit, ok := mwldmNormalize3(tVec)
			if !ok {
				if hasNormals {
					tUnit = mwldmFallbackTangent(unitN)
				} else {
					tUnit = [3]float64{1, 0, 0}
				}
			}
			wSign := float32(1)
			if cl.tanWSum < 0 {
				wSign = -1
			}
			newTangents[outIdx] = math3d.Vec4{
				X: mwldmCleanZero32(float32(tUnit[0])),
				Y: mwldmCleanZero32(float32(tUnit[1])),
				Z: mwldmCleanZero32(float32(tUnit[2])),
				W: wSign,
			}
		}
		if hasLinearColors {
			newLinearColors[outIdx] = math3d.Vec4{
				X: mwldmCleanZero32(float32(cl.linColSum[0] * invC)),
				Y: mwldmCleanZero32(float32(cl.linColSum[1] * invC)),
				Z: mwldmCleanZero32(float32(cl.linColSum[2] * invC)),
				W: mwldmCleanZero32(float32(cl.linColSum[3] * invC)),
			}
		}
		if hasColors {
			r := uint32(mwldmClampByte(cl.colSum[0] * invC))
			g := uint32(mwldmClampByte(cl.colSum[1] * invC))
			b := uint32(mwldmClampByte(cl.colSum[2] * invC))
			a := uint32(mwldmClampByte(cl.colSum[3] * invC))
			newColors[outIdx] = core.Color(r<<24 | g<<16 | b<<8 | a)
		}
		if hasPartVColors {
			newPartVColors[outIdx] = math3d.Vec4{
				X: mwldmCleanZero32(float32(cl.vColSum[0] * invC)),
				Y: mwldmCleanZero32(float32(cl.vColSum[1] * invC)),
				Z: mwldmCleanZero32(float32(cl.vColSum[2] * invC)),
				W: mwldmCleanZero32(float32(cl.vColSum[3] * invC)),
			}
		}
		if hasSkin {
			newJoints[outIdx], newWeights[outIdx] = mwldmMergeSkinWeights(skin, cl.members)
		}
	}

	m.Positions = newPositions
	m.Normals = newNormals
	m.UVs = newUVs
	m.UV2s = newUV2s
	m.Tangents = newTangents
	m.LinearColors = newLinearColors
	m.Colors = newColors
	if triBefore > 0 {
		if len(remappedIdx) > 0 {
			m.Indices = remappedIdx
		} else {
			m.Indices = nil
		}
	}
	if hasPartVColors {
		if hasLinearColors {
			*vertexColorsPtr = newLinearColors
		} else {
			*vertexColorsPtr = newPartVColors
		}
	}
	if hasSkin {
		skin.Joints = newJoints
		skin.Weights = newWeights
	}

	if opts.RecomputeNormals && len(m.Positions) > 0 && len(m.Indices) >= 3 {
		mwldmRecalcSmoothNormals(m)
		if hasTangents {
			if hasUVs {
				if err := authorcore.GenerateGLTFAwareTangents(m); err != nil || len(m.Tangents) != len(m.Positions) {
					mwldmReorthoTangents(m)
				}
			} else {
				mwldmReorthoTangents(m)
			}
		}
	}

	if rep != nil {
		rep.VerticesBefore += n
		rep.VerticesAfter += outN
		rep.VerticesMerged += n - outN
		rep.TrianglesBefore += triBefore
		rep.TrianglesAfter += len(remappedIdx) / 3
		rep.DegeneratesDropped += degenDropped
	}
}

type mwldmJointWeight struct {
	joint  uint16
	weight float64
}

func mwldmMergeSkinWeights(skin *scenemodel.PartSkin, members []int) ([4]uint16, math3d.Vec4) {
	if len(members) == 0 {
		return [4]uint16{}, math3d.Vec4{X: 1}
	}
	if len(members) == 1 {
		idx := members[0]
		return skin.Joints[idx], skin.Weights[idx]
	}

	acc := make(map[uint16]float64, 8)
	for _, vi := range members {
		j := skin.Joints[vi]
		w := skin.Weights[vi]
		ws := [4]float64{float64(w.X), float64(w.Y), float64(w.Z), float64(w.W)}
		for k := range 4 {
			if mwldmIsFiniteFloat(ws[k]) && ws[k] > 0 {
				acc[j[k]] += ws[k]
			}
		}
	}

	pairs := make([]mwldmJointWeight, 0, len(acc))
	for j, w := range acc {
		pairs = append(pairs, mwldmJointWeight{joint: j, weight: w})
	}
	slices.SortFunc(pairs, func(a, b mwldmJointWeight) int {
		if a.weight > b.weight {
			return -1
		}
		if a.weight < b.weight {
			return 1
		}
		if a.joint < b.joint {
			return -1
		}
		if a.joint > b.joint {
			return 1
		}
		return 0
	})

	if len(pairs) > 4 {
		pairs = pairs[:4]
	}
	sum := 0.0
	for _, p := range pairs {
		sum += p.weight
	}
	if sum <= mwldmEps || !mwldmIsFiniteFloat(sum) {
		return skin.Joints[members[0]], math3d.Vec4{X: 1}
	}

	var outJ [4]uint16
	var outW [4]float32
	inv := 1.0 / sum
	for i, p := range pairs {
		outJ[i] = p.joint
		outW[i] = mwldmCleanZero32(float32(p.weight * inv))
	}
	return outJ, math3d.Vec4{X: outW[0], Y: outW[1], Z: outW[2], W: outW[3]}
}

func mwldmRecalcSmoothNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	tc := mwldmTriCount(m)
	if n == 0 || tc == 0 {
		return
	}

	acc := make([][3]float64, n)
	fallback := make([][3]float64, n)
	hasFallback := make([]bool, n)

	for t := range tc {
		i0, i1, i2 := mwldmTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		if i0 == i1 || i1 == i2 || i2 == i0 {
			continue
		}
		p0 := mwldmVec3To64(m.Positions[i0])
		p1 := mwldmVec3To64(m.Positions[i1])
		p2 := mwldmVec3To64(m.Positions[i2])
		fn, area := mwldmTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mwldmCornerAngle(p0, p1, p2),
			mwldmCornerAngle(p1, p2, p0),
			mwldmCornerAngle(p2, p0, p1),
		}
		verts := [3]uint32{i0, i1, i2}
		for c := range 3 {
			v := verts[c]
			w := area * angles[c]
			if w <= 1e-18 {
				w = angles[c]
			}
			if w <= 1e-18 {
				w = area
			}
			acc[v][0] += fn[0] * w
			acc[v][1] += fn[1] * w
			acc[v][2] += fn[2] * w
			if !hasFallback[v] {
				fallback[v] = fn
				hasFallback[v] = true
			}
		}
	}

	out := make([]math3d.Vec3, n)
	for i := range n {
		if u, ok := mwldmNormalize3(acc[i]); ok {
			out[i] = math3d.Vec3{
				X: mwldmCleanZero32(float32(u[0])),
				Y: mwldmCleanZero32(float32(u[1])),
				Z: mwldmCleanZero32(float32(u[2])),
			}
		} else if hasFallback[i] {
			fn := fallback[i]
			out[i] = math3d.Vec3{
				X: mwldmCleanZero32(float32(fn[0])),
				Y: mwldmCleanZero32(float32(fn[1])),
				Z: mwldmCleanZero32(float32(fn[2])),
			}
		} else {
			out[i] = math3d.Vec3{Y: 1}
		}
	}
	m.Normals = out
}

func mwldmReorthoTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.Tangents) != n || len(m.Normals) != n {
		return
	}
	for i := range n {
		nv, okN := mwldmNormalize3(mwldmVec3To64(m.Normals[i]))
		if !okN {
			nv = [3]float64{0, 1, 0}
		}
		t := m.Tangents[i]
		tv := [3]float64{float64(t.X), float64(t.Y), float64(t.Z)}
		d := mwldmDot3(nv, tv)
		ortho := [3]float64{tv[0] - nv[0]*d, tv[1] - nv[1]*d, tv[2] - nv[2]*d}
		tUnit, okT := mwldmNormalize3(ortho)
		if !okT {
			tUnit = mwldmFallbackTangent(nv)
		}
		wSign := float32(1)
		if t.W < 0 {
			wSign = -1
		}
		m.Tangents[i] = math3d.Vec4{
			X: mwldmCleanZero32(float32(tUnit[0])),
			Y: mwldmCleanZero32(float32(tUnit[1])),
			Z: mwldmCleanZero32(float32(tUnit[2])),
			W: wSign,
		}
	}
}

func mwldmTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mwldmEps || !mwldmIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mwldmCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mwldmEps || lv <= mwldmEps {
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

func mwldmFallbackTangent(n [3]float64) [3]float64 {
	var ref [3]float64
	if math.Abs(n[0]) < 0.9 {
		ref = [3]float64{1, 0, 0}
	} else {
		ref = [3]float64{0, 1, 0}
	}
	d := mwldmDot3(n, ref)
	proj := [3]float64{
		ref[0] - n[0]*d,
		ref[1] - n[1]*d,
		ref[2] - n[2]*d,
	}
	if unit, ok := mwldmNormalize3(proj); ok {
		return unit
	}
	return [3]float64{1, 0, 0}
}

func mwldmCellCoord(v, invDist float64) int64 {
	s := math.Floor(v * invDist)
	if !mwldmIsFiniteFloat(s) {
		return 0
	}
	if s > mwldmCellCoordLimit {
		return int64(mwldmCellCoordLimit)
	}
	if s < -mwldmCellCoordLimit {
		return -int64(mwldmCellCoordLimit)
	}
	return int64(s)
}

func mwldmTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mwldmTriIndices(m *render3d.Mesh, tri int) (uint32, uint32, uint32) {
	base := tri * 3
	if len(m.Indices) >= base+3 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func mwldmUnionAABB(a, b math3d.AABB) math3d.AABB {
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

func mwldmVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mwldmDistSq3(a, b [3]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	dz := a[2] - b[2]
	return dx*dx + dy*dy + dz*dz
}

func mwldmDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mwldmNormalize3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= mwldmEps || !mwldmIsFiniteFloat(l) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mwldmIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwldmIsFinite3(v [3]float64) bool {
	return mwldmIsFiniteFloat(v[0]) && mwldmIsFiniteFloat(v[1]) && mwldmIsFiniteFloat(v[2])
}

func mwldmCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mwldmCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mwldmClampByte(v float64) uint8 {
	if !mwldmIsFiniteFloat(v) || v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func mwldmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshweld-*.tmp")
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
