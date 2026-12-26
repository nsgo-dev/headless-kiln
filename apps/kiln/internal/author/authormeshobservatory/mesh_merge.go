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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// MeshMergeLayout selects how input assets are placed when merging.
type MeshMergeLayout string

const (
	// MeshMergeLayoutOrigin keeps every input mesh at its own world-space coordinates (Blender Ctrl+J).
	MeshMergeLayoutOrigin MeshMergeLayout = "origin"
	// MeshMergeLayoutRow places inputs side-by-side along +X with spacing gap, grounded at y=0.
	MeshMergeLayoutRow MeshMergeLayout = "row"
	// MeshMergeLayoutRowZ places inputs side-by-side along +Z with spacing gap, grounded at y=0.
	MeshMergeLayoutRowZ MeshMergeLayout = "row-z"
	// MeshMergeLayoutStackY stands each input on the one before it along +Y with spacing gap, the first at y=0.
	MeshMergeLayoutStackY MeshMergeLayout = "stack-y"
	// MeshMergeLayoutGrid arranges inputs in an XZ grid of Cols columns with spacing gap, grounded at y=0.
	MeshMergeLayoutGrid MeshMergeLayout = "grid"
	// MeshMergeLayoutCircle centres inputs on a ring around the origin in the XZ plane, the first at +X, grounded at y=0.
	MeshMergeLayoutCircle MeshMergeLayout = "circle"

	// DefaultMeshMergeSpacing is the default gap in metres between bounding boxes for every layout but MeshMergeLayoutStackY, whose inputs touch.
	DefaultMeshMergeSpacing = 0.5
)

// ParseMeshMergeLayout parses a -layout flag value. Empty defaults to origin.
func ParseMeshMergeLayout(s string) (MeshMergeLayout, error) {
	switch MeshMergeLayout(strings.ToLower(strings.TrimSpace(s))) {
	case "", MeshMergeLayoutOrigin:
		return MeshMergeLayoutOrigin, nil
	case MeshMergeLayoutRow, MeshMergeLayoutRowZ, MeshMergeLayoutStackY, MeshMergeLayoutGrid, MeshMergeLayoutCircle:
		return MeshMergeLayout(strings.ToLower(strings.TrimSpace(s))), nil
	default:
		return "", fmt.Errorf("unknown layout %q (want origin, row, row-z, stack-y, grid or circle)", s)
	}
}

// MeshMergeAlign selects how the inputs of a row, a stack or a grid line up across it.
type MeshMergeAlign string

const (
	// MeshMergeAlignCenter lines up the centres of the inputs' bounding boxes.
	MeshMergeAlignCenter MeshMergeAlign = "center"
	// MeshMergeAlignMin lines up the low sides of the inputs' bounding boxes.
	MeshMergeAlignMin MeshMergeAlign = "min"
	// MeshMergeAlignMax lines up the high sides of the inputs' bounding boxes.
	MeshMergeAlignMax MeshMergeAlign = "max"
)

// ParseMeshMergeAlign parses an -align flag value. Empty defaults to center.
func ParseMeshMergeAlign(s string) (MeshMergeAlign, error) {
	switch a := MeshMergeAlign(strings.ToLower(strings.TrimSpace(s))); a {
	case "":
		return MeshMergeAlignCenter, nil
	case MeshMergeAlignCenter, MeshMergeAlignMin, MeshMergeAlignMax:
		return a, nil
	default:
		return "", fmt.Errorf("unknown alignment %q (want center, min or max)", s)
	}
}

// MeshMergeBounds holds the world-space axis-aligned bounding box of the merged mesh.
type MeshMergeBounds struct {
	Min    [3]float64 `json:"min"`
	Max    [3]float64 `json:"max"`
	Size   [3]float64 `json:"size"`
	Center [3]float64 `json:"center"`
}

// MeshMergeOptions configures MergeBuiltMeshes and MergeGLBFiles.
type MeshMergeOptions struct {
	Layout MeshMergeLayout
	// Align lines up the inputs of a row, a stack or a grid across it (default MeshMergeAlignCenter).
	Align MeshMergeAlign
	// Cols is the number of columns of MeshMergeLayoutGrid (0 makes the grid square, ceil(sqrt(N)) wide).
	Cols int
	// Radius is the radius in metres of MeshMergeLayoutCircle (0 fits the widest input with Spacing between neighbours).
	Radius          float64
	Spacing         float64
	HasSpacing      bool
	DedupMaterials  bool
	MergeByMaterial bool
	Ground          bool
	Center          bool
	// DedupVerts welds the vertices of each merged primitive within WeldEpsilon whose normals, UVs, tangents and colours also match.
	DedupVerts bool
	// WeldEpsilon is the distance in metres within which DedupVerts welds (0 means DefaultMeshMergeWeldEpsilon).
	WeldEpsilon float64
	// RecomputeNormals recomputes smooth area-weighted vertex normals of each merged primitive.
	RecomputeNormals bool
}

// DefaultMeshMergeOptions returns the default Blender Ctrl+J + draw-call batching merge settings.
func DefaultMeshMergeOptions() MeshMergeOptions {
	return MeshMergeOptions{
		Layout:          MeshMergeLayoutOrigin,
		Spacing:         DefaultMeshMergeSpacing,
		DedupMaterials:  true,
		MergeByMaterial: true,
	}
}

// MeshMergePlacement is how far one input was moved and the size of its world-space bounding box, both in metres.
type MeshMergePlacement struct {
	Input  string     `json:"input,omitempty"`
	Offset [3]float64 `json:"offset"`
	Size   [3]float64 `json:"size"`
}

// MeshMergeReport summarizes draw-call, material, geometry and bounds metrics for a mesh merge.
type MeshMergeReport struct {
	Inputs           int              `json:"inputs"`
	Layout           MeshMergeLayout  `json:"layout"`
	PrimitivesBefore int              `json:"primitivesBefore"`
	PrimitivesAfter  int              `json:"primitivesAfter"`
	MaterialsBefore  int              `json:"materialsBefore"`
	MaterialsAfter   int              `json:"materialsAfter"`
	VerticesTotal    int              `json:"verticesTotal"`
	TrianglesTotal   int              `json:"trianglesTotal"`
	Bounds           *MeshMergeBounds `json:"bounds,omitempty"`
	// Placements holds where each input went, in input order.
	Placements []MeshMergePlacement `json:"placements,omitempty"`
}

type mmergeAttrKey struct {
	hasNormals  bool
	hasUV0      bool
	hasUV1      bool
	hasTangents bool
	hasColors   bool
	hasPacked   bool
}

type mmergePartEntry struct {
	inputIdx  int
	origMatID uint32
	part      scenemodel.Part
}

func mmergeNormalizeOptions(o *MeshMergeOptions) error {
	layout, err := ParseMeshMergeLayout(string(o.Layout))
	if err != nil {
		return fmt.Errorf("merge: %w", err)
	}
	o.Layout = layout

	if o.Align, err = ParseMeshMergeAlign(string(o.Align)); err != nil {
		return fmt.Errorf("merge: %w", err)
	}
	if o.Cols < 0 {
		return fmt.Errorf("merge: cols must be >= 0, got %d", o.Cols)
	}
	if math.IsNaN(o.Radius) || math.IsInf(o.Radius, 0) || o.Radius < 0 {
		return fmt.Errorf("merge: radius must be finite and >= 0, got %v", o.Radius)
	}
	if !o.HasSpacing && o.Spacing == 0 && o.Layout != MeshMergeLayoutStackY {
		o.Spacing = DefaultMeshMergeSpacing
	}
	if math.IsNaN(o.Spacing) || math.IsInf(o.Spacing, 0) || o.Spacing < 0 {
		return fmt.Errorf("merge: spacing must be finite and >= 0, got %v", o.Spacing)
	}
	if math.IsNaN(o.WeldEpsilon) || math.IsInf(o.WeldEpsilon, 0) || o.WeldEpsilon < 0 {
		return fmt.Errorf("merge: weld epsilon must be finite and >= 0, got %v", o.WeldEpsilon)
	}
	if o.WeldEpsilon == 0 {
		o.WeldEpsilon = DefaultMeshMergeWeldEpsilon
	}
	return nil
}

// MergeGLBFiles loads one or more GLB files, merges them with opts, and returns the combined GLB bytes and report.
func MergeGLBFiles(paths []string, opts MeshMergeOptions) ([]byte, MeshMergeReport, error) {
	if len(paths) < 1 {
		return nil, MeshMergeReport{}, errors.New("merge: need at least 1 input GLB file")
	}
	builts := make([]*scenemodel.Built, len(paths))
	for i, p := range paths {
		b, err := mmergeLoadGLB(p)
		if err != nil {
			return nil, MeshMergeReport{}, fmt.Errorf("merge: load %q: %w", p, err)
		}
		builts[i] = b
	}
	merged, rep, err := MergeBuiltMeshes(builts, opts)
	if err != nil {
		return nil, MeshMergeReport{}, err
	}
	for i, p := range paths {
		rep.Placements[i].Input = p
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(merged, nil)
	if err != nil {
		return nil, MeshMergeReport{}, fmt.Errorf("merge: export GLB: %w", err)
	}
	return glbBytes, rep, nil
}

func mmergeLoadGLB(path string) (*scenemodel.Built, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	wrapper := filepath.Join(dir, "_kiln_merge_wrapper.scene.yaml")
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

// MergeBuiltMeshes combines one or more built scenes into a single static built scene,
// baking node world transforms, applying the requested layout, deduplicating PBR materials,
// and optionally collapsing primitives by material.
func MergeBuiltMeshes(inputs []*scenemodel.Built, opts MeshMergeOptions) (*scenemodel.Built, MeshMergeReport, error) {
	if len(inputs) < 1 {
		return nil, MeshMergeReport{}, errors.New("merge: need at least 1 input")
	}
	if err := mmergeNormalizeOptions(&opts); err != nil {
		return nil, MeshMergeReport{}, err
	}

	rep := MeshMergeReport{
		Inputs: len(inputs),
		Layout: opts.Layout,
	}

	groups := make([]mmergeInputGroup, len(inputs))
	totalParts := 0

	for i, b := range inputs {
		if b == nil {
			return nil, MeshMergeReport{}, fmt.Errorf("merge: input %d is nil", i)
		}
		seenMats := make(map[uint32]bool)
		g := &groups[i]
		g.bMin = math3d.Vec3{X: float32(math.Inf(1)), Y: float32(math.Inf(1)), Z: float32(math.Inf(1))}
		g.bMax = math3d.Vec3{X: float32(math.Inf(-1)), Y: float32(math.Inf(-1)), Z: float32(math.Inf(-1))}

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
				baked := mmergeBakePartWorld(p, worldMat)
				if len(baked.Mesh.Indices) < 3 {
					continue
				}
				if !seenMats[p.MaterialID] {
					seenMats[p.MaterialID] = true
					rep.MaterialsBefore++
				}
				rep.PrimitivesBefore++
				totalParts++

				for _, v := range baked.Mesh.Positions {
					if !g.hasVert {
						g.bMin, g.bMax = v, v
						g.hasVert = true
					} else {
						g.bMin = mmergeMinVec3(g.bMin, v)
						g.bMax = mmergeMaxVec3(g.bMax, v)
					}
				}
				g.entries = append(g.entries, mmergePartEntry{
					inputIdx:  i,
					origMatID: p.MaterialID,
					part:      baked,
				})
			}
		}
	}

	if totalParts == 0 {
		return nil, MeshMergeReport{}, errors.New("merge: inputs contain no renderable triangles")
	}

	offsets := mmergeOffsets(groups, opts)

	// Flatten entries and apply layout translations.
	allEntries := make([]mmergePartEntry, 0, totalParts)
	for i := range groups {
		off := mmergeVec3(offsets[i])
		for ei := range groups[i].entries {
			e := groups[i].entries[ei]
			if off.X != 0 || off.Y != 0 || off.Z != 0 {
				mmergeTranslatePositions(e.part.Mesh.Positions, off)
			}
			allEntries = append(allEntries, e)
		}
	}

	// Optional final -ground / -center pass on the combined geometry.
	if opts.Ground || opts.Center {
		cMin, cMax, ok := mmergeEntriesBounds(allEntries)
		if ok {
			var by [3]float64
			if opts.Ground {
				by[1] = -float64(cMin.Y)
			}
			if opts.Center {
				by[0] = -(float64(cMin.X) + float64(cMax.X)) * 0.5
				by[2] = -(float64(cMin.Z) + float64(cMax.Z)) * 0.5
			}
			for i := range offsets {
				for k := range by {
					offsets[i][k] += by[k]
				}
			}
			if shift := mmergeVec3(by); shift.X != 0 || shift.Y != 0 || shift.Z != 0 {
				for i := range allEntries {
					mmergeTranslatePositions(allEntries[i].part.Mesh.Positions, shift)
				}
			}
		}
	}

	rep.Placements = make([]MeshMergePlacement, len(groups))
	for i := range groups {
		g, pl := &groups[i], &rep.Placements[i]
		if !g.hasVert {
			continue
		}
		size := g.size()
		for k := range 3 {
			pl.Offset[k], pl.Size[k] = mmergeRound6(offsets[i][k]), mmergeRound6(size[k])
		}
	}

	// Material deduplication or per-input remapping.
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
		if opts.DedupMaterials {
			h := mmergeMaterialHash(e.part.Material, texCache)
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
	rep.MaterialsAfter = int(nextMatID - 1)

	// Merge primitives sharing the same material ID and compatible vertex attribute layout.
	var finalParts []scenemodel.Part
	if opts.MergeByMaterial {
		type mergeGroupKey struct {
			matID uint32
			attrs mmergeAttrKey
		}
		groupIdx := make(map[mergeGroupKey]int)
		var grouped [][]scenemodel.Part
		for i := range allEntries {
			p := allEntries[i].part
			k := mergeGroupKey{matID: p.MaterialID, attrs: mmergePartAttrs(&p)}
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
				finalParts[gi] = mmergeConcatParts(members)
			}
		}
	} else {
		finalParts = make([]scenemodel.Part, len(allEntries))
		for i := range allEntries {
			finalParts[i] = allEntries[i].part
		}
	}

	// Optional vertex welding and smooth normal recomputation per output primitive.
	for i := range finalParts {
		if opts.DedupVerts {
			mmergeWeldDeduplicatePart(&finalParts[i], opts.WeldEpsilon)
		}
		if opts.RecomputeNormals {
			mmergeWeldRecomputeNormals(&finalParts[i].Mesh)
		}
	}

	// Assign sequential mesh IDs and compute final metrics & bounds.
	aabb := math3d.AABBEmpty()
	var bMin, bMax math3d.Vec3
	hasVert := false
	for i := range finalParts {
		finalParts[i].MeshID = uint32(i + 1)
		rep.VerticesTotal += len(finalParts[i].Mesh.Positions)
		rep.TrianglesTotal += len(finalParts[i].Mesh.Indices) / 3
		for _, v := range finalParts[i].Mesh.Positions {
			aabb = aabb.ExpandPoint(v)
			if !hasVert {
				bMin, bMax = v, v
				hasVert = true
			} else {
				bMin = mmergeMinVec3(bMin, v)
				bMax = mmergeMaxVec3(bMax, v)
			}
		}
	}
	rep.PrimitivesAfter = len(finalParts)
	if hasVert {
		rep.Bounds = mmergeMakeBounds(bMin, bMax)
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
		Materials: rep.MaterialsAfter,
	}
	return out, rep, nil
}

// mmergeInputGroup is one input's parts, baked to world space, and their bounds.
type mmergeInputGroup struct {
	entries []mmergePartEntry
	bMin    math3d.Vec3
	bMax    math3d.Vec3
	hasVert bool
}

func (g *mmergeInputGroup) size() [3]float64 {
	return [3]float64{float64(g.bMax.X) - float64(g.bMin.X), float64(g.bMax.Y) - float64(g.bMin.Y), float64(g.bMax.Z) - float64(g.bMin.Z)}
}

func mmergeVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

// mmergeOffsets returns how far opts.Layout moves each input.
func mmergeOffsets(groups []mmergeInputGroup, opts MeshMergeOptions) [][3]float64 {
	offsets := make([][3]float64, len(groups))
	if opts.Layout == MeshMergeLayoutOrigin {
		return offsets
	}
	cols, rows := 0, 0
	var colW, rowD, colX, rowZ []float64
	if opts.Layout == MeshMergeLayoutGrid {
		if cols = opts.Cols; cols == 0 {
			cols = int(math.Ceil(math.Sqrt(float64(len(groups)))))
		}
		cols = min(cols, len(groups))
		rows = (len(groups) + cols - 1) / cols
		colW, colX, rowD, rowZ = make([]float64, cols), make([]float64, cols), make([]float64, rows), make([]float64, rows)
	}
	widest := 0.0
	for i := range groups {
		if g := &groups[i]; g.hasVert {
			size := g.size()
			widest = max(widest, math.Hypot(size[0], size[2]))
			if cols > 0 {
				colW[i%cols] = max(colW[i%cols], size[0])
				rowD[i/cols] = max(rowD[i/cols], size[2])
			}
		}
	}
	for c := 1; c < cols; c++ {
		colX[c] = colX[c-1] + colW[c-1] + opts.Spacing
	}
	for r := 1; r < rows; r++ {
		rowZ[r] = rowZ[r-1] + rowD[r-1] + opts.Spacing
	}
	radius := opts.Radius
	if radius == 0 {
		// Neighbours stand this far apart, measured straight across the ring; a single input has none.
		radius = widest + opts.Spacing
		if len(groups) > 1 {
			radius /= 2 * math.Sin(math.Pi/float64(len(groups)))
		}
	}
	// across moves the input's box on one axis so its Align side is at 0 in a cell span wide.
	across := func(lo, hi, span float64) float64 {
		switch opts.Align {
		case MeshMergeAlignMin:
			return -lo
		case MeshMergeAlignMax:
			return span - hi
		default:
			return 0.5*span - 0.5*(lo+hi)
		}
	}
	cursor := 0.0
	for i := range groups {
		g := &groups[i]
		if !g.hasVert {
			continue
		}
		size := g.size()
		x0, x1, z0, z1 := float64(g.bMin.X), float64(g.bMax.X), float64(g.bMin.Z), float64(g.bMax.Z)
		off := [3]float64{across(x0, x1, 0), -float64(g.bMin.Y), across(z0, z1, 0)}
		switch opts.Layout {
		case MeshMergeLayoutRow:
			off[0] = cursor - x0
			cursor += size[0] + opts.Spacing
		case MeshMergeLayoutRowZ:
			off[2] = cursor - z0
			cursor += size[2] + opts.Spacing
		case MeshMergeLayoutStackY:
			off[1] += cursor
			cursor += size[1] + opts.Spacing
		case MeshMergeLayoutGrid:
			off[0] = colX[i%cols] + across(x0, x1, colW[i%cols])
			off[2] = rowZ[i/cols] + across(z0, z1, rowD[i/cols])
		case MeshMergeLayoutCircle:
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(len(groups)))
			off[0], off[2] = radius*cos-0.5*(x0+x1), radius*sin-0.5*(z0+z1)
		}
		offsets[i] = off
	}
	return offsets
}

func mmergeBakePartWorld(p scenemodel.Part, world math3d.Mat4) scenemodel.Part {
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
				if l := n.Len(); l > 1e-12 {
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
				if l := d.Len(); l > 1e-12 {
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

func mmergeTranslatePositions(pos []math3d.Vec3, off math3d.Vec3) {
	for i := range pos {
		pos[i].X += off.X
		pos[i].Y += off.Y
		pos[i].Z += off.Z
	}
}

func mmergeEntriesBounds(entries []mmergePartEntry) (math3d.Vec3, math3d.Vec3, bool) {
	var bMin, bMax math3d.Vec3
	ok := false
	for i := range entries {
		for _, v := range entries[i].part.Mesh.Positions {
			if !ok {
				bMin, bMax = v, v
				ok = true
			} else {
				bMin = mmergeMinVec3(bMin, v)
				bMax = mmergeMaxVec3(bMax, v)
			}
		}
	}
	return bMin, bMax, ok
}

func mmergeMinVec3(a, b math3d.Vec3) math3d.Vec3 {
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

func mmergeMaxVec3(a, b math3d.Vec3) math3d.Vec3 {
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

func mmergeMakeBounds(bMin, bMax math3d.Vec3) *MeshMergeBounds {
	minV := [3]float64{mmergeRound6(float64(bMin.X)), mmergeRound6(float64(bMin.Y)), mmergeRound6(float64(bMin.Z))}
	maxV := [3]float64{mmergeRound6(float64(bMax.X)), mmergeRound6(float64(bMax.Y)), mmergeRound6(float64(bMax.Z))}
	sizeV := [3]float64{
		mmergeRound6(float64(bMax.X) - float64(bMin.X)),
		mmergeRound6(float64(bMax.Y) - float64(bMin.Y)),
		mmergeRound6(float64(bMax.Z) - float64(bMin.Z)),
	}
	centerV := [3]float64{
		mmergeRound6((float64(bMin.X) + float64(bMax.X)) * 0.5),
		mmergeRound6((float64(bMin.Y) + float64(bMax.Y)) * 0.5),
		mmergeRound6((float64(bMin.Z) + float64(bMax.Z)) * 0.5),
	}
	return &MeshMergeBounds{
		Min:    minV,
		Max:    maxV,
		Size:   sizeV,
		Center: centerV,
	}
}

func mmergeRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func mmergePartAttrs(p *scenemodel.Part) mmergeAttrKey {
	n := len(p.Mesh.Positions)
	return mmergeAttrKey{
		hasNormals:  len(p.Mesh.Normals) == n && n > 0,
		hasUV0:      len(p.Mesh.UVs) == n && n > 0,
		hasUV1:      len(p.Mesh.UV2s) == n && n > 0,
		hasTangents: len(p.Mesh.Tangents) == n && n > 0,
		hasColors:   (len(p.VertexColors) == n || len(p.Mesh.LinearColors) == n) && n > 0,
		hasPacked:   len(p.Mesh.Colors) == n && n > 0,
	}
}

func mmergeConcatParts(parts []scenemodel.Part) scenemodel.Part {
	first := parts[0]
	attrs := mmergePartAttrs(&first)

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

	out := scenemodel.Part{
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
	return out
}

func mmergeMaterialHash(m scenemodel.Material, texCache map[*scenemodel.Texture][32]byte) [32]byte {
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
		th := mmergeTextureHash(t, texCache)
		_, _ = h.Write(th[:])
	}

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
	at := sceneuvsets.CoordinatesOf(&m)
	for _, uv := range append(at.Maps[:], at.Rest) {
		writeI32(int32(uv.UVSet))
		for _, v := range []float32{uv.Transform.Offset[0], uv.Transform.Offset[1], uv.Transform.Scale[0], uv.Transform.Scale[1], uv.Transform.Rotation, uv.Transform.Center.X, uv.Transform.Center.Y} {
			writeF32(v)
		}
	}
	if m.Shader != nil {
		writeBool(true)
		writeStr(m.Shader.Path)
		writeI32(int32(m.Shader.Language))
		writeStr(m.Shader.Source)
		writeBool(m.Shader.ManualBindings)
	} else {
		writeBool(false)
	}

	// Outline & stylized features.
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

func mmergeTextureHash(t *scenemodel.Texture, cache map[*scenemodel.Texture][32]byte) [32]byte {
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
