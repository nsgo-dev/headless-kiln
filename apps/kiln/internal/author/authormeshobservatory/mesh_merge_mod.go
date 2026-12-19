package authormeshobservatory

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultMeshMergeModWeldEpsilon is the default position welding tolerance in metres.
	DefaultMeshMergeModWeldEpsilon = 1e-5

	mmrgModNormDotTol = 1.0 - 1e-4
	mmrgModUVTol      = 1e-4
	mmrgModColorTol   = 1e-3
	mmrgModMinNormLen = 1e-12
)

// MeshMergeModOptions configures MergeMeshesBuilt and MergeMeshesGLB.
type MeshMergeModOptions struct {
	// BatchByMaterial merges submeshes sharing the same material name/properties into one draw call (default true).
	BatchByMaterial bool
	// Recenter shifts the combined bounding box to X-center=0, Z-center=0, Y-min=0 (ground flush).
	Recenter bool
	// DeduplicateVertices welds duplicate vertices within WeldEpsilon that share matching normals and UVs.
	DeduplicateVertices bool
	// WeldEpsilon is the maximum Euclidean distance in metres for vertex welding (default 1e-5, >= 0).
	WeldEpsilon float64
	// RecomputeNormals recomputes smooth area-weighted vertex normals after merging.
	RecomputeNormals bool
	// Spacing is an optional horizontal +X gap in metres between consecutive input bounding boxes (>= 0, default 0).
	Spacing float64
}

// DefaultMeshMergeModOptions returns the default multi-GLB combiner and material batcher options.
func DefaultMeshMergeModOptions() MeshMergeModOptions {
	return MeshMergeModOptions{
		BatchByMaterial:     true,
		Recenter:            false,
		DeduplicateVertices: false,
		WeldEpsilon:         DefaultMeshMergeModWeldEpsilon,
		RecomputeNormals:    false,
		Spacing:             0,
	}
}

// MeshMergeModReport summarizes a MergeMeshesBuilt or MergeMeshesGLB run.
type MeshMergeModReport struct {
	Output          string     `json:"output,omitempty"`
	InputFiles      int        `json:"inputFiles"`
	InputSubmeshes  int        `json:"inputSubmeshes"`
	OutputSubmeshes int        `json:"outputSubmeshes"`
	DrawCallsSaved  int        `json:"drawCallsSaved"`
	TotalVertices   int        `json:"totalVertices"`
	TotalTriangles  int        `json:"totalTriangles"`
	BatchByMaterial bool       `json:"batchByMaterial"`
	BoundsMin       [3]float64 `json:"boundsMin"`
	BoundsMax       [3]float64 `json:"boundsMax"`
}

type mmrgModAttrKey struct {
	hasNormals  bool
	hasUV0      bool
	hasUV1      bool
	hasTangents bool
	hasColors   bool
	hasPacked   bool
}

type mmrgModPartEntry struct {
	inputIdx  int
	origMatID uint32
	part      scenemodel.Part
}

func mmrgModNormalizeOptions(o *MeshMergeModOptions) error {
	if !mmrgModIsFinite(o.Spacing) || o.Spacing < 0 {
		return fmt.Errorf("meshmerge: spacing must be finite and >= 0, got %v", o.Spacing)
	}
	if !mmrgModIsFinite(o.WeldEpsilon) || o.WeldEpsilon < 0 {
		return fmt.Errorf("meshmerge: weld epsilon must be finite and >= 0, got %v", o.WeldEpsilon)
	}
	if o.WeldEpsilon == 0 {
		o.WeldEpsilon = DefaultMeshMergeModWeldEpsilon
	}
	return nil
}

// MergeMeshesGLB loads one or more GLB files, combines them according to opts, and writes the combined GLB to outPath.
func MergeMeshesGLB(inPaths []string, outPath string, opts MeshMergeModOptions) (MeshMergeModReport, error) {
	if len(inPaths) == 0 {
		return MeshMergeModReport{}, errors.New("meshmerge: at least 1 input GLB path is required")
	}
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshMergeModReport{}, errors.New("meshmerge: output path is required")
	}
	if err := mmrgModNormalizeOptions(&opts); err != nil {
		return MeshMergeModReport{}, err
	}

	builts := make([]*scenemodel.Built, len(inPaths))
	for i, p := range inPaths {
		p = strings.TrimSpace(p)
		if p == "" {
			return MeshMergeModReport{}, fmt.Errorf("meshmerge: input path %d is empty", i)
		}
		b, err := mmrgModLoadGLB(p)
		if err != nil {
			return MeshMergeModReport{}, fmt.Errorf("meshmerge: load %q: %w", p, err)
		}
		builts[i] = b
	}

	merged, rep, err := MergeMeshesBuilt(builts, opts)
	if err != nil {
		return MeshMergeModReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(merged, nil)
	if err != nil {
		return MeshMergeModReport{}, fmt.Errorf("meshmerge: export GLB: %w", err)
	}
	if err := mmrgModWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMergeModReport{}, fmt.Errorf("meshmerge: write %q: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// MergeMeshesBuilt combines one or more built scenes into a single static built scene,
// baking world transforms, applying optional horizontal spacing and recentering,
// batching submeshes by identical material, and optionally welding vertices and recomputing normals.
func MergeMeshesBuilt(inputs []*scenemodel.Built, opts MeshMergeModOptions) (*scenemodel.Built, MeshMergeModReport, error) {
	if len(inputs) == 0 {
		return nil, MeshMergeModReport{}, errors.New("meshmerge: at least 1 input scene is required")
	}
	if err := mmrgModNormalizeOptions(&opts); err != nil {
		return nil, MeshMergeModReport{}, err
	}

	type inputGroup struct {
		entries []mmrgModPartEntry
		bMin    math3d.Vec3
		bMax    math3d.Vec3
		hasVert bool
	}

	groups := make([]inputGroup, len(inputs))
	totalParts := 0

	for i, b := range inputs {
		if b == nil {
			return nil, MeshMergeModReport{}, fmt.Errorf("meshmerge: input %d is nil", i)
		}
		g := &groups[i]
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			if d.Node != nil && (!d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled()) {
				continue
			}
			worldMat := math3d.Mat4Identity()
			if d.Node != nil {
				worldMat = d.Node.WorldMatrix()
			}
			for pi := range d.Parts {
				p := d.Parts[pi]
				if len(p.Mesh.Positions) == 0 {
					continue
				}
				baked := mmrgModBakePartWorld(p, worldMat)
				if len(baked.Mesh.Indices) < 3 {
					continue
				}
				totalParts++
				for _, v := range baked.Mesh.Positions {
					if !g.hasVert {
						g.bMin, g.bMax = v, v
						g.hasVert = true
					} else {
						g.bMin = mmrgModMinVec3(g.bMin, v)
						g.bMax = mmrgModMaxVec3(g.bMax, v)
					}
				}
				g.entries = append(g.entries, mmrgModPartEntry{
					inputIdx:  i,
					origMatID: p.MaterialID,
					part:      baked,
				})
			}
		}
	}

	if totalParts == 0 {
		return nil, MeshMergeModReport{}, errors.New("meshmerge: inputs contain no renderable triangles")
	}

	// Apply optional horizontal +X spacing between consecutive non-empty input bounding boxes.
	allEntries := make([]mmrgModPartEntry, 0, totalParts)
	var cursorX float64
	hasPrev := false
	for i := range groups {
		g := &groups[i]
		if !g.hasVert {
			continue
		}
		var shiftX float32
		if opts.Spacing > 0 {
			if hasPrev {
				shiftX = float32(cursorX - float64(g.bMin.X))
				cursorX = float64(g.bMax.X) + float64(shiftX) + opts.Spacing
			} else {
				cursorX = float64(g.bMax.X) + opts.Spacing
				hasPrev = true
			}
		}
		for ei := range g.entries {
			e := g.entries[ei]
			if shiftX != 0 {
				mmrgModTranslatePositions(e.part.Mesh.Positions, math3d.Vec3{X: shiftX})
			}
			allEntries = append(allEntries, e)
		}
	}

	// Optional recentering: X-center = 0, Z-center = 0, Y-min = 0.
	if opts.Recenter {
		cMin, cMax, ok := mmrgModEntriesBounds(allEntries)
		if ok {
			shift := math3d.Vec3{
				X: -float32((float64(cMin.X) + float64(cMax.X)) * 0.5),
				Y: -cMin.Y,
				Z: -float32((float64(cMin.Z) + float64(cMax.Z)) * 0.5),
			}
			if shift.X != 0 || shift.Y != 0 || shift.Z != 0 {
				for i := range allEntries {
					mmrgModTranslatePositions(allEntries[i].part.Mesh.Positions, shift)
				}
			}
		}
	}

	// Material remapping and optional draw-call batching by identical material.
	type canonicalMat struct {
		id  uint32
		mat scenemodel.Material
	}
	var nextMatID uint32 = 1
	texCache := make(map[*scenemodel.Texture][32]byte)
	byHash := make(map[[32]byte]canonicalMat)
	type inputMatKey struct {
		inputIdx  int
		origMatID uint32
	}
	byInputMat := make(map[inputMatKey]canonicalMat)

	for i := range allEntries {
		e := &allEntries[i]
		if opts.BatchByMaterial {
			h := mmrgModMaterialHash(e.part.Material, texCache)
			cm, ok := byHash[h]
			if !ok {
				cm = canonicalMat{id: nextMatID, mat: e.part.Material}
				nextMatID++
				byHash[h] = cm
			}
			e.part.MaterialID = cm.id
			e.part.Material = cm.mat
		} else {
			k := inputMatKey{inputIdx: e.inputIdx, origMatID: e.origMatID}
			cm, ok := byInputMat[k]
			if !ok {
				cm = canonicalMat{id: nextMatID, mat: e.part.Material}
				nextMatID++
				byInputMat[k] = cm
			}
			e.part.MaterialID = cm.id
			e.part.Material = cm.mat
		}
	}
	materialsCount := int(nextMatID - 1)

	var finalParts []scenemodel.Part
	if opts.BatchByMaterial {
		type mergeGroupKey struct {
			matID uint32
			attrs mmrgModAttrKey
		}
		groupIdx := make(map[mergeGroupKey]int)
		var grouped [][]scenemodel.Part
		for i := range allEntries {
			p := allEntries[i].part
			k := mergeGroupKey{matID: p.MaterialID, attrs: mmrgModPartAttrs(&p)}
			gi, ok := groupIdx[k]
			if !ok {
				gi = len(grouped)
				groupIdx[k] = gi
				grouped = append(grouped, nil)
			}
			grouped[gi] = append(grouped[gi], p)
		}
		finalParts = make([]scenemodel.Part, len(grouped))
		for gi, members := range grouped {
			if len(members) == 1 {
				finalParts[gi] = members[0]
			} else {
				finalParts[gi] = mmrgModConcatParts(members)
			}
		}
	} else {
		finalParts = make([]scenemodel.Part, len(allEntries))
		for i := range allEntries {
			finalParts[i] = allEntries[i].part
		}
	}

	// Optional vertex deduplication and smooth normal recomputation per output submesh.
	for i := range finalParts {
		if opts.DeduplicateVertices {
			mmrgModDeduplicatePart(&finalParts[i], opts.WeldEpsilon)
		}
		if opts.RecomputeNormals {
			mmrgModRecomputeNormals(&finalParts[i].Mesh)
		}
	}

	// Assign sequential mesh IDs and compute final report metrics and bounds.
	aabb := math3d.AABBEmpty()
	var bMin, bMax math3d.Vec3
	hasVert := false
	totalVerts := 0
	totalTris := 0
	for i := range finalParts {
		finalParts[i].MeshID = uint32(i + 1)
		totalVerts += len(finalParts[i].Mesh.Positions)
		totalTris += len(finalParts[i].Mesh.Indices) / 3
		for _, v := range finalParts[i].Mesh.Positions {
			aabb = aabb.ExpandPoint(v)
			if !hasVert {
				bMin, bMax = v, v
				hasVert = true
			} else {
				bMin = mmrgModMinVec3(bMin, v)
				bMax = mmrgModMaxVec3(bMax, v)
			}
		}
	}

	var boundsMin, boundsMax [3]float64
	if hasVert {
		boundsMin = [3]float64{
			mmrgModCleanZero64(float64(bMin.X)),
			mmrgModCleanZero64(float64(bMin.Y)),
			mmrgModCleanZero64(float64(bMin.Z)),
		}
		boundsMax = [3]float64{
			mmrgModCleanZero64(float64(bMax.X)),
			mmrgModCleanZero64(float64(bMax.Y)),
			mmrgModCleanZero64(float64(bMax.Z)),
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("merged")
	node.SetParent(root, false)
	node.SetLocalBounds(aabb)

	out := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"merged": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "merged",
			Parts:  finalParts,
		}},
		Meshes:    len(finalParts),
		Materials: materialsCount,
	}

	rep := MeshMergeModReport{
		InputFiles:      len(inputs),
		InputSubmeshes:  totalParts,
		OutputSubmeshes: len(finalParts),
		DrawCallsSaved:  totalParts - len(finalParts),
		TotalVertices:   totalVerts,
		TotalTriangles:  totalTris,
		BatchByMaterial: opts.BatchByMaterial,
		BoundsMin:       boundsMin,
		BoundsMax:       boundsMax,
	}
	return out, rep, nil
}

func mmrgModLoadGLB(path string) (*scenemodel.Built, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	wrapper := filepath.Join(dir, "_kiln_meshmerge_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML("asset", "asset", base), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		return nil, err
	}
	if diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, errors.New(d.Message)
			}
		}
	}
	if sc == nil || sc.Built == nil {
		return nil, errors.New("empty built scene")
	}
	return sc.Built, nil
}

func mmrgModBakePartWorld(p scenemodel.Part, world math3d.Mat4) scenemodel.Part {
	out := scenemodel.Part{
		MeshID:     p.MeshID,
		MaterialID: p.MaterialID,
		Material:   p.Material,
	}

	src := p.Mesh
	nVerts := len(src.Positions)
	identity := world.ApproxEqual(math3d.Mat4Identity(), 1e-6)
	flipWinding := !identity && world.Det() < 0

	pos := make([]math3d.Vec3, nVerts)
	if identity {
		copy(pos, src.Positions)
	} else {
		for i, v := range src.Positions {
			pos[i] = world.TransformPoint(v)
		}
	}

	var nrm []math3d.Vec3
	if len(src.Normals) == nVerts {
		nrm = make([]math3d.Vec3, nVerts)
		if identity {
			copy(nrm, src.Normals)
		} else {
			nMat := world
			if inv, ok := world.Inverse(); ok {
				nMat = inv.Transpose()
			}
			for i, v := range src.Normals {
				n := nMat.TransformDir(v)
				if l := n.Len(); l > mmrgModMinNormLen {
					n = n.Scale(1 / l)
				}
				nrm[i] = n
			}
		}
	}

	var tan []math3d.Vec4
	if len(src.Tangents) == nVerts {
		tan = make([]math3d.Vec4, nVerts)
		if identity {
			copy(tan, src.Tangents)
		} else {
			for i, t := range src.Tangents {
				d := world.TransformDir(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
				if l := d.Len(); l > mmrgModMinNormLen {
					d = d.Scale(1 / l)
				}
				w := t.W
				if flipWinding {
					w = -w
				}
				tan[i] = math3d.Vec4{X: d.X, Y: d.Y, Z: d.Z, W: w}
			}
		}
	}

	var uvs []math3d.Vec2
	if len(src.UVs) == nVerts {
		uvs = make([]math3d.Vec2, nVerts)
		copy(uvs, src.UVs)
	}

	var uv2s []math3d.Vec2
	if len(src.UV2s) == nVerts {
		uv2s = make([]math3d.Vec2, nVerts)
		copy(uv2s, src.UV2s)
	}

	var linColors []math3d.Vec4
	if len(p.VertexColors) == nVerts {
		linColors = make([]math3d.Vec4, nVerts)
		copy(linColors, p.VertexColors)
	} else if len(src.LinearColors) == nVerts {
		linColors = make([]math3d.Vec4, nVerts)
		copy(linColors, src.LinearColors)
	}

	var packedColors []core.Color
	if len(src.Colors) == nVerts {
		packedColors = make([]core.Color, nVerts)
		copy(packedColors, src.Colors)
	}

	var idx []uint32
	if len(src.Indices) > 0 {
		triLen := (len(src.Indices) / 3) * 3
		idx = make([]uint32, triLen)
		copy(idx, src.Indices[:triLen])
	} else {
		triLen := (nVerts / 3) * 3
		idx = make([]uint32, triLen)
		for i := range triLen {
			idx[i] = uint32(i)
		}
	}
	if flipWinding {
		for i := 0; i+2 < len(idx); i += 3 {
			idx[i+1], idx[i+2] = idx[i+2], idx[i+1]
		}
	}

	out.Mesh = render3d.Mesh{
		Positions:    pos,
		Normals:      nrm,
		UVs:          uvs,
		UV2s:         uv2s,
		Tangents:     tan,
		Colors:       packedColors,
		LinearColors: linColors,
		Indices:      idx,
	}
	out.VertexColors = linColors
	return out
}

func mmrgModPartAttrs(p *scenemodel.Part) mmrgModAttrKey {
	n := len(p.Mesh.Positions)
	return mmrgModAttrKey{
		hasNormals:  len(p.Mesh.Normals) == n && n > 0,
		hasUV0:      len(p.Mesh.UVs) == n && n > 0,
		hasUV1:      len(p.Mesh.UV2s) == n && n > 0,
		hasTangents: len(p.Mesh.Tangents) == n && n > 0,
		hasColors:   (len(p.VertexColors) == n || len(p.Mesh.LinearColors) == n) && n > 0,
		hasPacked:   len(p.Mesh.Colors) == n && n > 0,
	}
}

func mmrgModConcatParts(parts []scenemodel.Part) scenemodel.Part {
	first := parts[0]
	attrs := mmrgModPartAttrs(&first)

	totalVerts := 0
	totalIdx := 0
	for i := range parts {
		totalVerts += len(parts[i].Mesh.Positions)
		totalIdx += len(parts[i].Mesh.Indices)
	}

	pos := make([]math3d.Vec3, 0, totalVerts)
	var nrm []math3d.Vec3
	if attrs.hasNormals {
		nrm = make([]math3d.Vec3, 0, totalVerts)
	}
	var uvs []math3d.Vec2
	if attrs.hasUV0 {
		uvs = make([]math3d.Vec2, 0, totalVerts)
	}
	var uv2s []math3d.Vec2
	if attrs.hasUV1 {
		uv2s = make([]math3d.Vec2, 0, totalVerts)
	}
	var tan []math3d.Vec4
	if attrs.hasTangents {
		tan = make([]math3d.Vec4, 0, totalVerts)
	}
	var linColors []math3d.Vec4
	if attrs.hasColors {
		linColors = make([]math3d.Vec4, 0, totalVerts)
	}
	var packedColors []core.Color
	if attrs.hasPacked {
		packedColors = make([]core.Color, 0, totalVerts)
	}
	idx := make([]uint32, 0, totalIdx)

	for i := range parts {
		m := &parts[i].Mesh
		base := uint32(len(pos))
		pos = append(pos, m.Positions...)
		if attrs.hasNormals {
			nrm = append(nrm, m.Normals...)
		}
		if attrs.hasUV0 {
			uvs = append(uvs, m.UVs...)
		}
		if attrs.hasUV1 {
			uv2s = append(uv2s, m.UV2s...)
		}
		if attrs.hasTangents {
			tan = append(tan, m.Tangents...)
		}
		if attrs.hasColors {
			if len(parts[i].VertexColors) == len(m.Positions) {
				linColors = append(linColors, parts[i].VertexColors...)
			} else {
				linColors = append(linColors, m.LinearColors...)
			}
		}
		if attrs.hasPacked {
			packedColors = append(packedColors, m.Colors...)
		}
		for _, vi := range m.Indices {
			idx = append(idx, base+vi)
		}
	}

	return scenemodel.Part{
		MeshID:       first.MeshID,
		MaterialID:   first.MaterialID,
		Material:     first.Material,
		VertexColors: linColors,
		Mesh: render3d.Mesh{
			Positions:    pos,
			Normals:      nrm,
			UVs:          uvs,
			UV2s:         uv2s,
			Tangents:     tan,
			Colors:       packedColors,
			LinearColors: linColors,
			Indices:      idx,
		},
	}
}

type mmrgModCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func mmrgModDeduplicatePart(p *scenemodel.Part, eps float64) {
	m := &p.Mesh
	n := len(m.Positions)
	if n == 0 || len(m.Indices) < 3 {
		return
	}

	hasNormals := len(m.Normals) == n
	hasUV0 := len(m.UVs) == n
	hasUV1 := len(m.UV2s) == n
	hasTangents := len(m.Tangents) == n
	hasLinColors := len(m.LinearColors) == n
	hasPacked := len(m.Colors) == n

	invEps := 1.0 / eps
	epsSq := eps * eps

	grid := make(map[mmrgModCellKey][]uint32, n)
	remap := make([]uint32, n)

	newPos := make([]math3d.Vec3, 0, n)
	var newNrm []math3d.Vec3
	if hasNormals {
		newNrm = make([]math3d.Vec3, 0, n)
	}
	var newUV0 []math3d.Vec2
	if hasUV0 {
		newUV0 = make([]math3d.Vec2, 0, n)
	}
	var newUV1 []math3d.Vec2
	if hasUV1 {
		newUV1 = make([]math3d.Vec2, 0, n)
	}
	var newTan []math3d.Vec4
	if hasTangents {
		newTan = make([]math3d.Vec4, 0, n)
	}
	var newLin []math3d.Vec4
	if hasLinColors {
		newLin = make([]math3d.Vec4, 0, n)
	}
	var newPacked []core.Color
	if hasPacked {
		newPacked = make([]core.Color, 0, n)
	}

	for i := range n {
		pos := m.Positions[i]
		cx := int64(math.Floor(float64(pos.X) * invEps))
		cy := int64(math.Floor(float64(pos.Y) * invEps))
		cz := int64(math.Floor(float64(pos.Z) * invEps))

		found := false
		var matchIdx uint32
		for dx := int64(-1); dx <= 1 && !found; dx++ {
			for dy := int64(-1); dy <= 1 && !found; dy++ {
				for dz := int64(-1); dz <= 1 && !found; dz++ {
					bucket := grid[mmrgModCellKey{X: cx + dx, Y: cy + dy, Z: cz + dz}]
					for _, cand := range bucket {
						cp := newPos[cand]
						ddx := float64(pos.X) - float64(cp.X)
						ddy := float64(pos.Y) - float64(cp.Y)
						ddz := float64(pos.Z) - float64(cp.Z)
						if ddx*ddx+ddy*ddy+ddz*ddz > epsSq {
							continue
						}
						if hasNormals && !mmrgModNormalsMatch(m.Normals[i], newNrm[cand]) {
							continue
						}
						if hasUV0 && !mmrgModUVMatch(m.UVs[i], newUV0[cand]) {
							continue
						}
						if hasUV1 && !mmrgModUVMatch(m.UV2s[i], newUV1[cand]) {
							continue
						}
						if hasTangents && !mmrgModTangentsMatch(m.Tangents[i], newTan[cand]) {
							continue
						}
						if hasLinColors && !mmrgModVec4Match(m.LinearColors[i], newLin[cand], mmrgModColorTol) {
							continue
						}
						if hasPacked && m.Colors[i] != newPacked[cand] {
							continue
						}
						matchIdx = cand
						found = true
						break
					}
				}
			}
		}

		if found {
			remap[i] = matchIdx
			continue
		}

		ni := uint32(len(newPos))
		remap[i] = ni
		newPos = append(newPos, pos)
		if hasNormals {
			newNrm = append(newNrm, m.Normals[i])
		}
		if hasUV0 {
			newUV0 = append(newUV0, m.UVs[i])
		}
		if hasUV1 {
			newUV1 = append(newUV1, m.UV2s[i])
		}
		if hasTangents {
			newTan = append(newTan, m.Tangents[i])
		}
		if hasLinColors {
			newLin = append(newLin, m.LinearColors[i])
		}
		if hasPacked {
			newPacked = append(newPacked, m.Colors[i])
		}
		key := mmrgModCellKey{X: cx, Y: cy, Z: cz}
		grid[key] = append(grid[key], ni)
	}

	newIdx := make([]uint32, 0, len(m.Indices))
	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		r0, r1, r2 := remap[i0], remap[i1], remap[i2]
		if r0 == r1 || r1 == r2 || r2 == r0 {
			continue
		}
		newIdx = append(newIdx, r0, r1, r2)
	}

	m.Positions = newPos
	m.Normals = newNrm
	m.UVs = newUV0
	m.UV2s = newUV1
	m.Tangents = newTan
	m.LinearColors = newLin
	m.Colors = newPacked
	m.Indices = newIdx
	p.VertexColors = newLin
}

func mmrgModNormalsMatch(a, b math3d.Vec3) bool {
	la := math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
	lb := math.Sqrt(float64(b.X)*float64(b.X) + float64(b.Y)*float64(b.Y) + float64(b.Z)*float64(b.Z))
	if la <= mmrgModMinNormLen && lb <= mmrgModMinNormLen {
		return true
	}
	if la <= mmrgModMinNormLen || lb <= mmrgModMinNormLen {
		return false
	}
	dot := (float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)) / (la * lb)
	return dot >= mmrgModNormDotTol
}

func mmrgModUVMatch(a, b math3d.Vec2) bool {
	return math.Abs(float64(a.X)-float64(b.X)) <= mmrgModUVTol &&
		math.Abs(float64(a.Y)-float64(b.Y)) <= mmrgModUVTol
}

func mmrgModTangentsMatch(a, b math3d.Vec4) bool {
	if (a.W >= 0) != (b.W >= 0) {
		return false
	}
	return mmrgModNormalsMatch(math3d.Vec3{X: a.X, Y: a.Y, Z: a.Z}, math3d.Vec3{X: b.X, Y: b.Y, Z: b.Z})
}

func mmrgModVec4Match(a, b math3d.Vec4, tol float64) bool {
	return math.Abs(float64(a.X)-float64(b.X)) <= tol &&
		math.Abs(float64(a.Y)-float64(b.Y)) <= tol &&
		math.Abs(float64(a.Z)-float64(b.Z)) <= tol &&
		math.Abs(float64(a.W)-float64(b.W)) <= tol
}

func mmrgModRecomputeNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	acc := make([][3]float64, n)
	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		// Unnormalized cross product weights each triangle by twice its surface area.
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		acc[i0][0] += nx
		acc[i0][1] += ny
		acc[i0][2] += nz
		acc[i1][0] += nx
		acc[i1][1] += ny
		acc[i1][2] += nz
		acc[i2][0] += nx
		acc[i2][1] += ny
		acc[i2][2] += nz
	}

	normals := make([]math3d.Vec3, n)
	for i := range n {
		ax, ay, az := acc[i][0], acc[i][1], acc[i][2]
		l := math.Sqrt(ax*ax + ay*ay + az*az)
		if l > mmrgModMinNormLen {
			normals[i] = math3d.Vec3{
				X: float32(ax / l),
				Y: float32(ay / l),
				Z: float32(az / l),
			}
		} else {
			normals[i] = math3d.Vec3{Y: 1}
		}
	}
	m.Normals = normals
}

func mmrgModTranslatePositions(pos []math3d.Vec3, off math3d.Vec3) {
	for i := range pos {
		pos[i].X += off.X
		pos[i].Y += off.Y
		pos[i].Z += off.Z
	}
}

func mmrgModEntriesBounds(entries []mmrgModPartEntry) (math3d.Vec3, math3d.Vec3, bool) {
	var bMin, bMax math3d.Vec3
	ok := false
	for i := range entries {
		for _, v := range entries[i].part.Mesh.Positions {
			if !ok {
				bMin, bMax = v, v
				ok = true
			} else {
				bMin = mmrgModMinVec3(bMin, v)
				bMax = mmrgModMaxVec3(bMax, v)
			}
		}
	}
	return bMin, bMax, ok
}

func mmrgModMinVec3(a, b math3d.Vec3) math3d.Vec3 {
	if b.X < a.X {
		a.X = b.X
	}
	if b.Y < a.Y {
		a.Y = b.Y
	}
	if b.Z < a.Z {
		a.Z = b.Z
	}
	return a
}

func mmrgModMaxVec3(a, b math3d.Vec3) math3d.Vec3 {
	if b.X > a.X {
		a.X = b.X
	}
	if b.Y > a.Y {
		a.Y = b.Y
	}
	if b.Z > a.Z {
		a.Z = b.Z
	}
	return a
}

func mmrgModIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmrgModCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mmrgModMaterialHash(m scenemodel.Material, texCache map[*scenemodel.Texture][32]byte) [32]byte {
	h := sha256.New()
	var buf [8]byte

	writeF32 := func(v float32) {
		q := int64(math.Round(float64(v) * 1e6))
		binary.LittleEndian.PutUint64(buf[:], uint64(q))
		_, _ = h.Write(buf[:])
	}
	writeBool := func(b bool) {
		if b {
			_, _ = h.Write([]byte{1})
		} else {
			_, _ = h.Write([]byte{0})
		}
	}
	writeI32 := func(v int32) {
		binary.LittleEndian.PutUint32(buf[:4], uint32(v))
		_, _ = h.Write(buf[:4])
	}
	writeStr := func(s string) {
		binary.LittleEndian.PutUint32(buf[:4], uint32(len(s)))
		_, _ = h.Write(buf[:4])
		_, _ = h.Write([]byte(s))
	}
	writeTex := func(slot string, t *scenemodel.Texture) {
		writeStr(slot)
		if t == nil {
			writeBool(false)
			return
		}
		writeBool(true)
		th := mmrgModTextureHash(t, texCache)
		_, _ = h.Write(th[:])
	}

	writeStr(m.Name)

	// Core PBR factors.
	writeF32(m.BaseColor.X)
	writeF32(m.BaseColor.Y)
	writeF32(m.BaseColor.Z)
	writeF32(m.BaseColor.W)
	writeF32(m.Metallic)
	writeF32(m.Roughness)
	writeF32(m.Emissive.X)
	writeF32(m.Emissive.Y)
	writeF32(m.Emissive.Z)

	// Alpha, culling, and shading flags.
	writeI32(int32(m.AlphaMode))
	writeF32(m.AlphaCutoff)
	writeBool(m.AlphaHash)
	writeBool(m.DoubleSided)
	writeBool(m.Unlit)
	writeBool(m.CullFront)
	writeI32(int32(m.DepthWrite))
	writeI32(int32(m.Blend))
	writeBool(m.NoDepthTest)
	writeBool(m.Triplanar)
	writeI32(int32(m.Shading))

	// Extended PBR optics and scales.
	writeF32(m.NormalScale)
	writeF32(m.OcclusionStrength)
	writeF32(m.Clearcoat)
	writeF32(m.ClearcoatRoughness)
	writeF32(m.Transmission)
	writeF32(m.EffectiveIOR())

	// UV transform and custom shader identity.
	writeF32(m.UVTransform.Offset[0])
	writeF32(m.UVTransform.Offset[1])
	writeF32(m.UVTransform.Scale[0])
	writeF32(m.UVTransform.Scale[1])
	if m.Shader != nil {
		writeBool(true)
		writeStr(m.Shader.Path)
		writeI32(int32(m.Shader.Language))
		writeStr(m.Shader.Source)
		writeBool(m.Shader.ManualBindings)
	} else {
		writeBool(false)
	}

	// Outline and stylized features.
	writeF32(m.OutlineColor.X)
	writeF32(m.OutlineColor.Y)
	writeF32(m.OutlineColor.Z)
	writeF32(m.OutlineColor.W)
	writeF32(m.OutlineWidth)
	writeBool(m.OutlineScreen)
	writeI32(int32(m.OutlineWidthSource.VertexChannel))
	writeI32(int32(m.OutlineWidthSource.TextureChannel))
	writeTex("outlineWidth", m.OutlineWidthSource.Texture)
	if m.Toon.Threshold != nil {
		writeBool(true)
		writeF32(*m.Toon.Threshold)
	} else {
		writeBool(false)
	}
	writeI32(int32(m.Toon.Bands))
	writeF32(m.Toon.Rim)
	writeF32(m.Toon.Smoothness)
	writeF32(m.Toon.ShadowColor.X)
	writeF32(m.Toon.ShadowColor.Y)
	writeF32(m.Toon.ShadowColor.Z)
	writeBool(m.Toon.ShadowColorKeyOnly)
	writeF32(m.Toon.Specular.X)
	writeF32(m.Toon.Specular.Y)
	writeF32(m.Toon.Specular.Z)
	writeF32(m.Toon.SpecularSize)
	writeF32(m.Toon.SpecularSmoothness)
	writeBool(m.Toon.SpecularStrands)
	writeF32(m.Rim.Amount)
	writeF32(m.Rim.Tint)
	writeF32(m.Backlight.Color[0])
	writeF32(m.Backlight.Color[1])
	writeF32(m.Backlight.Color[2])
	writeF32(m.Anisotropy.Strength)
	writeF32(m.Anisotropy.Rotation)
	writeF32(m.Sheen.Color[0])
	writeF32(m.Sheen.Color[1])
	writeF32(m.Sheen.Color[2])
	writeF32(m.Sheen.Roughness)
	writeF32(m.Subsurface.Amount)
	writeF32(m.Subsurface.Radius)
	writeF32(m.Subsurface.Color[0])
	writeF32(m.Subsurface.Color[1])
	writeF32(m.Subsurface.Color[2])
	writeF32(m.Volume.ThicknessFactor)
	if math.IsInf(float64(m.Volume.AttenuationDistance), 1) {
		writeBool(true)
	} else {
		writeBool(false)
		writeF32(m.Volume.AttenuationDistance)
	}
	writeF32(m.Volume.AttenuationColor.X)
	writeF32(m.Volume.AttenuationColor.Y)
	writeF32(m.Volume.AttenuationColor.Z)
	writeF32(m.Height.Scale)
	writeI32(int32(m.Height.MinLayers))
	writeI32(int32(m.Height.MaxLayers))

	// Texture slots.
	writeTex("baseColor", m.BaseColorTexture)
	writeTex("metallicRoughness", m.MetallicRoughnessTexture)
	writeTex("roughness", m.RoughnessTexture)
	writeTex("normal", m.NormalTexture)
	writeTex("occlusion", m.OcclusionTexture)
	writeTex("emissive", m.EmissiveTexture)
	writeTex("transmission", m.TransmissionTexture)
	writeTex("height", m.HeightTexture)
	writeTex("sheenColor", m.SheenColorTexture)
	writeTex("sheenRoughness", m.SheenRoughnessTexture)
	writeTex("subsurface", m.SubsurfaceTexture)
	writeTex("subsurfaceColor", m.SubsurfaceColorTexture)
	writeTex("thickness", m.ThicknessTexture)

	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

func mmrgModTextureHash(t *scenemodel.Texture, cache map[*scenemodel.Texture][32]byte) [32]byte {
	if h, ok := cache[t]; ok {
		return h
	}
	h := sha256.New()
	var hdr [16]byte
	binary.LittleEndian.PutUint32(hdr[0:4], uint32(t.Sampler.MinFilter))
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(t.Sampler.MagFilter))
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(t.Sampler.AddressU))
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(t.Sampler.AddressV))
	_, _ = h.Write(hdr[:])
	if t.Mipmaps {
		_, _ = h.Write([]byte{1})
	} else {
		_, _ = h.Write([]byte{0})
	}

	if t.KTX2 != nil {
		_, _ = h.Write([]byte("ktx2:"))
		_, _ = h.Write(t.KTX2.Bytes)
	} else if t.Image != nil {
		bounds := t.Image.Bounds()
		binary.LittleEndian.PutUint32(hdr[0:4], uint32(bounds.Dx()))
		binary.LittleEndian.PutUint32(hdr[4:8], uint32(bounds.Dy()))
		_, _ = h.Write([]byte("img:"))
		_, _ = h.Write(hdr[:8])
		row := make([]byte, bounds.Dx()*4)
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				r, g, b, a := t.Image.At(x, y).RGBA()
				off := (x - bounds.Min.X) * 4
				row[off] = byte(r >> 8)
				row[off+1] = byte(g >> 8)
				row[off+2] = byte(b >> 8)
				row[off+3] = byte(a >> 8)
			}
			_, _ = h.Write(row)
		}
	}

	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	cache[t] = sum
	return sum
}

func mmrgModWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-meshmerge-*.tmp")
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
