package scene

import (
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// PartsSplitMode selects how SplitParts separates a model into individual pieces.
type PartsSplitMode string

const (
	PartsSplitByPart     PartsSplitMode = "part"
	PartsSplitByMaterial PartsSplitMode = "material"
	PartsSplitByIsland   PartsSplitMode = "island"
)

// ParsePartsSplitMode parses a -by flag value into a PartsSplitMode.
func ParsePartsSplitMode(s string) (PartsSplitMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(PartsSplitByPart):
		return PartsSplitByPart, nil
	case string(PartsSplitByMaterial):
		return PartsSplitByMaterial, nil
	case string(PartsSplitByIsland):
		return PartsSplitByIsland, nil
	default:
		return "", fmt.Errorf("want part, material or island, got %q", s)
	}
}

// PartsSplitPivot selects how SplitParts repositions each split piece's origin.
type PartsSplitPivot string

const (
	PartsSplitPivotNone   PartsSplitPivot = "none"
	PartsSplitPivotBottom PartsSplitPivot = "bottom"
	PartsSplitPivotCenter PartsSplitPivot = "center"
)

// ParsePartsSplitPivot parses a -center-pivot flag value into a PartsSplitPivot.
func ParsePartsSplitPivot(s string) (PartsSplitPivot, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(PartsSplitPivotNone):
		return PartsSplitPivotNone, nil
	case string(PartsSplitPivotBottom), "bottom-center":
		return PartsSplitPivotBottom, nil
	case string(PartsSplitPivotCenter), "bounds-center":
		return PartsSplitPivotCenter, nil
	default:
		return "", fmt.Errorf("want none, bottom or center, got %q", s)
	}
}

// PartInfo describes one drawable part in a model for ListParts.
type PartInfo struct {
	Index     int    `json:"index"`
	Name      string `json:"name"`
	Drawable  string `json:"drawable"`
	PartIndex int    `json:"partIndex"`
	Material  string `json:"material"`
	Vertices  int    `json:"vertices"`
	Triangles int    `json:"triangles"`
	Islands   int    `json:"islands"`
	Bounds    *Box   `json:"bounds,omitempty"`
	Skinned   bool   `json:"skinned"`
}

// PartsListReport summarizes every part in a model.
type PartsListReport struct {
	Parts          []PartInfo `json:"parts"`
	PartCount      int        `json:"partCount"`
	DrawableCount  int        `json:"drawableCount"`
	TotalVertices  int        `json:"totalVertices"`
	TotalTriangles int        `json:"totalTriangles"`
	TotalIslands   int        `json:"totalIslands"`
	WorldBounds    *Box       `json:"worldBounds,omitempty"`
}

// PartsSplitOptions configures SplitParts.
type PartsSplitOptions struct {
	By          PartsSplitMode
	CenterPivot PartsSplitPivot
}

// SplitPieceInfo summarizes one separated piece produced by SplitParts.
type SplitPieceInfo struct {
	Name      string `json:"name"`
	File      string `json:"file"`
	Material  string `json:"material,omitempty"`
	Vertices  int    `json:"vertices"`
	Triangles int    `json:"triangles"`
	Bounds    *Box   `json:"bounds,omitempty"`
	Skinned   bool   `json:"skinned"`
	Bytes     int    `json:"bytes,omitempty"`
}

// SplitPiece pairs a separated scene with its metadata.
type SplitPiece struct {
	Info  SplitPieceInfo
	Built *scenemodel.Built
}

// PartsSplitReport summarizes the pieces produced by SplitParts.
type PartsSplitReport struct {
	By          string           `json:"by"`
	CenterPivot string           `json:"centerPivot"`
	PieceCount  int              `json:"pieceCount"`
	Pieces      []SplitPieceInfo `json:"pieces"`
}

// MergePartInput is one loaded asset passed to MergeParts.
type MergePartInput struct {
	Name  string
	Built *scenemodel.Built
}

// PartsMergeOptions configures MergeParts.
type PartsMergeOptions struct {
	JoinSameMaterial bool
}

// PartsMergeReport summarizes the result of MergeParts.
type PartsMergeReport struct {
	Inputs          int  `json:"inputs"`
	PartsBefore     int  `json:"partsBefore"`
	PartsAfter      int  `json:"partsAfter"`
	MaterialsBefore int  `json:"materialsBefore"`
	MaterialsAfter  int  `json:"materialsAfter"`
	TotalVertices   int  `json:"totalVertices"`
	TotalTriangles  int  `json:"totalTriangles"`
	WorldBounds     *Box `json:"worldBounds,omitempty"`
}

// PartsFilterOptions configures FilterParts.
type PartsFilterOptions struct {
	Keep []string
	Drop []string
}

// PartsFilterReport summarizes the parts kept and dropped by FilterParts.
type PartsFilterReport struct {
	PartsBefore    int      `json:"partsBefore"`
	PartsAfter     int      `json:"partsAfter"`
	Kept           []string `json:"kept"`
	Dropped        []string `json:"dropped,omitempty"`
	TotalVertices  int      `json:"totalVertices"`
	TotalTriangles int      `json:"totalTriangles"`
	WorldBounds    *Box     `json:"worldBounds,omitempty"`
}

// ParseGlobList splits a comma-separated glob string into trimmed non-empty patterns
// and validates each pattern with path.Match.
func ParseGlobList(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	raw := strings.Split(s, ",")
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		pat := strings.TrimSpace(item)
		if pat == "" {
			continue
		}
		if _, err := path.Match(pat, ""); err != nil {
			return nil, fmt.Errorf("invalid glob %q: %w", pat, err)
		}
		out = append(out, pat)
	}
	return out, nil
}

// ListParts inspects every visible drawable/part in b without mutating b.
func ListParts(b *scenemodel.Built) PartsListReport {
	var rep PartsListReport
	if b == nil {
		return rep
	}
	partNames, _ := resolveGLTFMaterials(b)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	worldBounds := math3d.AABBEmpty()
	hasWorldBounds := false

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !nodeChainVisible(d.Node)) {
			continue
		}
		if len(d.Parts) == 0 {
			continue
		}
		rep.DrawableCount++
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nodeName, partLabel := partDisplayName(d, pi)
			matName := resolvedPartMaterialName(p, partNames)
			verts := len(p.Mesh.Positions)
			tris := triangleCount(p.Mesh)
			islands := len(meshLooseIslands(p.Mesh))
			skinned := partSkinned(d, p)

			var bBox *Box
			if pb, ok := partWorldBounds(d, p, jms); ok {
				bBox = box(pb)
				worldBounds = worldBounds.Union(pb)
				hasWorldBounds = true
			}

			rep.Parts = append(rep.Parts, PartInfo{
				Index:     len(rep.Parts),
				Name:      partLabel,
				Drawable:  nodeName,
				PartIndex: pi,
				Material:  matName,
				Vertices:  verts,
				Triangles: tris,
				Islands:   islands,
				Bounds:    bBox,
				Skinned:   skinned,
			})
			rep.TotalVertices += verts
			rep.TotalTriangles += tris
			rep.TotalIslands += islands
		}
	}
	rep.PartCount = len(rep.Parts)
	if hasWorldBounds {
		rep.WorldBounds = box(worldBounds)
	}
	return rep
}

// SplitParts separates b into individual standalone scenes according to opts.By
// (part, material or island) and optionally recenters each piece's pivot.
// Input b is never mutated.
func SplitParts(b *scenemodel.Built, opts PartsSplitOptions) ([]SplitPiece, PartsSplitReport, error) {
	if b == nil {
		return nil, PartsSplitReport{}, errors.New("scene: nil built scene")
	}
	mode, err := ParsePartsSplitMode(string(opts.By))
	if err != nil {
		return nil, PartsSplitReport{}, fmt.Errorf("invalid split mode: %w", err)
	}
	pivotMode, err := ParsePartsSplitPivot(string(opts.CenterPivot))
	if err != nil {
		return nil, PartsSplitReport{}, fmt.Errorf("invalid center-pivot mode: %w", err)
	}

	partNames, _ := resolveGLTFMaterials(b)
	usedFiles := map[string]int{}

	type pieceSpec struct {
		name     string
		material string
		entries  []drawablePartEntry
	}
	var specs []pieceSpec

	switch mode {
	case PartsSplitByPart:
		for _, d := range b.Drawables {
			if d == nil || (d.Node != nil && !nodeChainVisible(d.Node)) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				nodeName, _ := partDisplayName(d, pi)
				pieceName := nodeName
				if len(d.Parts) > 1 {
					pieceName = fmt.Sprintf("%s_%d", nodeName, pi)
				}
				matName := resolvedPartMaterialName(p, partNames)
				specs = append(specs, pieceSpec{
					name:     pieceName,
					material: matName,
					entries: []drawablePartEntry{{
						drawable: d,
						part:     clonePartWithName(*p, matName),
					}},
				})
			}
		}

	case PartsSplitByMaterial:
		groupIdx := map[string]int{}
		for _, d := range b.Drawables {
			if d == nil || (d.Node != nil && !nodeChainVisible(d.Node)) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				matName := resolvedPartMaterialName(p, partNames)
				idx, ok := groupIdx[matName]
				if !ok {
					idx = len(specs)
					groupIdx[matName] = idx
					specs = append(specs, pieceSpec{
						name:     matName,
						material: matName,
					})
				}
				specs[idx].entries = append(specs[idx].entries, drawablePartEntry{
					drawable: d,
					part:     clonePartWithName(*p, matName),
				})
			}
		}

	case PartsSplitByIsland:
		for _, d := range b.Drawables {
			if d == nil || (d.Node != nil && !nodeChainVisible(d.Node)) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				nodeName, _ := partDisplayName(d, pi)
				baseName := nodeName
				if len(d.Parts) > 1 {
					baseName = fmt.Sprintf("%s_%d", nodeName, pi)
				}
				matName := resolvedPartMaterialName(p, partNames)
				islands := meshLooseIslands(p.Mesh)
				if len(islands) == 0 {
					continue
				}
				for ii, triIndices := range islands {
					sub := extractSubMesh(*p, triIndices)
					sub.Material.Name = matName
					pieceName := baseName
					if len(islands) > 1 {
						pieceName = fmt.Sprintf("%s_island_%02d", baseName, ii+1)
					}
					specs = append(specs, pieceSpec{
						name:     pieceName,
						material: matName,
						entries: []drawablePartEntry{{
							drawable: d,
							part:     sub,
						}},
					})
				}
			}
		}
	}

	if len(specs) == 0 {
		return nil, PartsSplitReport{}, errors.New("scene: model has no visible geometry to split")
	}

	pieces := make([]SplitPiece, 0, len(specs))
	rep := PartsSplitReport{
		By:          string(mode),
		CenterPivot: string(pivotMode),
		Pieces:      make([]SplitPieceInfo, 0, len(specs)),
	}

	for _, sp := range specs {
		pieceBuilt := buildSubsetScene(sp.entries)

		if pivotMode != PartsSplitPivotNone {
			origin := PivotOriginBottomCenter
			if pivotMode == PartsSplitPivotCenter {
				origin = PivotOriginBoundsCenter
			}
			if _, err := ApplyPivot(pieceBuilt, PivotOptions{
				Origin:          origin,
				ApplyTransforms: true,
			}); err != nil {
				return nil, PartsSplitReport{}, fmt.Errorf("split piece %q pivot: %w", sp.name, err)
			}
		}

		slug := uniqueSlug(sanitizePartFilename(sp.name), usedFiles)
		filename := slug + ".glb"
		verts, tris, skinned := countBuiltStats(pieceBuilt)
		var bBox *Box
		if wb, ok := RestWorldBounds(pieceBuilt); ok {
			bBox = box(wb)
		}
		info := SplitPieceInfo{
			Name:      sp.name,
			File:      filename,
			Material:  sp.material,
			Vertices:  verts,
			Triangles: tris,
			Bounds:    bBox,
			Skinned:   skinned,
		}
		pieces = append(pieces, SplitPiece{Info: info, Built: pieceBuilt})
		rep.Pieces = append(rep.Pieces, info)
	}
	rep.PieceCount = len(pieces)
	return pieces, rep, nil
}

// MergeParts combines two or more scenes into one cleanly named scene, preserving
// materials, textures, transforms and skins. When opts.JoinSameMaterial is set,
// identical materials are deduplicated and compatible rigid parts sharing a material
// are concatenated into fewer draw calls. Input scenes are never mutated.
func MergeParts(inputs []MergePartInput, opts PartsMergeOptions) (*scenemodel.Built, PartsMergeReport, error) {
	if len(inputs) < 2 {
		return nil, PartsMergeReport{}, fmt.Errorf("scene: merge requires at least 2 inputs, got %d", len(inputs))
	}

	root := scene3d.NewNode("main")
	merged := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	var (
		nextMeshID uint32 = 1
		nextMatID  uint32 = 1
	)
	usedGroups := map[string]int{}
	usedObjects := map[string]int{}
	partsBefore := 0
	matsBefore := 0

	for idx, in := range inputs {
		if in.Built == nil {
			return nil, PartsMergeReport{}, fmt.Errorf("scene: merge input %d (%q) is not built", idx+1, in.Name)
		}
		groupBase := strings.TrimSpace(in.Name)
		if groupBase == "" {
			groupBase = fmt.Sprintf("part_%d", idx+1)
		}
		groupName := uniqueSlug(groupBase, usedGroups)
		groupNode := scene3d.NewNode(groupName)
		_ = root.AddChild(groupNode)

		partNames, _ := resolveGLTFMaterials(in.Built)
		nodeMap := map[*scene3d.Node]*scene3d.Node{}
		cloneSceneLayersInto(in.Built, groupNode, nodeMap)

		skinMap := map[*scenemodel.Skin]*scenemodel.Skin{}
		matIDMap := map[uint32]uint32{}

		for _, d := range in.Built.Drawables {
			if d == nil || (d.Node != nil && !nodeChainVisible(d.Node)) {
				continue
			}
			if len(d.Parts) == 0 {
				continue
			}

			var dstNode *scene3d.Node
			if d.Node != nil {
				dstNode = ensureNodeCloned(d.Node, groupNode, nodeMap)
			} else {
				dstNode = scene3d.NewNode(uniqueSlug(groupBase, usedObjects))
				_ = groupNode.AddChild(dstNode)
			}

			objBase := d.Object
			if objBase == "" {
				objBase = dstNode.Name
			}
			if objBase == "" {
				objBase = groupName
			}
			objName := uniqueSlug(objBase, usedObjects)
			if dstNode.Name == "" {
				dstNode.Name = objName
			}
			merged.Objects[objName] = dstNode

			var dstSkin *scenemodel.Skin
			if d.Skin != nil {
				dstSkin = cloneSkinInto(d.Skin, groupNode, nodeMap, skinMap, &merged.Skins)
			}

			parts := make([]scenemodel.Part, len(d.Parts))
			for pi := range d.Parts {
				p := &d.Parts[pi]
				matName := resolvedPartMaterialName(p, partNames)
				cp := clonePartWithName(*p, matName)
				newMID, ok := matIDMap[p.MaterialID]
				if !ok {
					newMID = nextMatID
					nextMatID++
					matIDMap[p.MaterialID] = newMID
					matsBefore++
				}
				cp.MaterialID = newMID
				cp.MeshID = nextMeshID
				nextMeshID++
				parts[pi] = cp
				partsBefore++
			}

			merged.Drawables = append(merged.Drawables, &scenemodel.Drawable{
				Node:            dstNode,
				Object:          objName,
				Parts:           parts,
				Skin:            dstSkin,
				Shadow:          d.Shadow,
				VisibilityRange: d.VisibilityRange,
				ExtraCullMargin: d.ExtraCullMargin,
				SkipOcclusion:   d.SkipOcclusion,
			})
		}
	}

	if len(merged.Drawables) == 0 {
		return nil, PartsMergeReport{}, errors.New("scene: merge inputs contain no visible geometry")
	}
	merged.Meshes = int(nextMeshID - 1)
	merged.Materials = matsBefore

	if opts.JoinSameMaterial {
		if _, err := MergeMaterials(merged, MaterialMergeOptions{
			Tolerance: 1e-4,
			JoinParts: true,
		}); err != nil {
			return nil, PartsMergeReport{}, fmt.Errorf("join-same-material: %w", err)
		}
	}

	partsAfter, matsAfter, totalVerts, totalTris := summarizeBuilt(merged)
	merged.Meshes = partsAfter
	merged.Materials = matsAfter

	rep := PartsMergeReport{
		Inputs:          len(inputs),
		PartsBefore:     partsBefore,
		PartsAfter:      partsAfter,
		MaterialsBefore: matsBefore,
		MaterialsAfter:  matsAfter,
		TotalVertices:   totalVerts,
		TotalTriangles:  totalTris,
	}
	if wb, ok := RestWorldBounds(merged); ok {
		rep.WorldBounds = box(wb)
	}
	return merged, rep, nil
}

// FilterParts non-destructively keeps or drops parts of b whose names match
// opts.Keep and opts.Drop glob patterns, returning a new built scene.
func FilterParts(b *scenemodel.Built, opts PartsFilterOptions) (*scenemodel.Built, PartsFilterReport, error) {
	if b == nil {
		return nil, PartsFilterReport{}, errors.New("scene: nil built scene")
	}
	if len(opts.Keep) == 0 && len(opts.Drop) == 0 {
		return nil, PartsFilterReport{}, errors.New("scene: filter requires at least one -keep or -drop pattern")
	}
	for _, pat := range opts.Keep {
		if _, err := path.Match(pat, ""); err != nil {
			return nil, PartsFilterReport{}, fmt.Errorf("invalid -keep glob %q: %w", pat, err)
		}
	}
	for _, pat := range opts.Drop {
		if _, err := path.Match(pat, ""); err != nil {
			return nil, PartsFilterReport{}, fmt.Errorf("invalid -drop glob %q: %w", pat, err)
		}
	}

	partNames, _ := resolveGLTFMaterials(b)
	var (
		entries   []drawablePartEntry
		available []string
		kept      []string
		dropped   []string
	)
	partsBefore := 0

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !nodeChainVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			partsBefore++
			nodeName, partLabel := partDisplayName(d, pi)
			matName := resolvedPartMaterialName(p, partNames)
			available = append(available, partLabel)

			keepOK := len(opts.Keep) == 0 || matchAnyPartPattern(opts.Keep, nodeName, d.Object, partLabel, matName)
			dropMatch := len(opts.Drop) > 0 && matchAnyPartPattern(opts.Drop, nodeName, d.Object, partLabel, matName)
			if keepOK && !dropMatch {
				kept = append(kept, partLabel)
				entries = append(entries, drawablePartEntry{
					drawable: d,
					part:     clonePartWithName(*p, matName),
				})
			} else {
				dropped = append(dropped, partLabel)
			}
		}
	}

	if len(entries) == 0 {
		return nil, PartsFilterReport{}, fmt.Errorf("no parts matched filter (available: %s)", strings.Join(available, ", "))
	}

	filtered := buildSubsetScene(entries)
	partsAfter, _, totalVerts, totalTris := summarizeBuilt(filtered)

	rep := PartsFilterReport{
		PartsBefore:    partsBefore,
		PartsAfter:     partsAfter,
		Kept:           kept,
		Dropped:        dropped,
		TotalVertices:  totalVerts,
		TotalTriangles: totalTris,
	}
	if wb, ok := RestWorldBounds(filtered); ok {
		rep.WorldBounds = box(wb)
	}
	return filtered, rep, nil
}

type drawablePartEntry struct {
	drawable *scenemodel.Drawable
	part     scenemodel.Part
}

// buildSubsetScene creates a standalone built scene containing the given drawable/part
// entries, preserving each source drawable's transform hierarchy, materials and skins.
func buildSubsetScene(entries []drawablePartEntry) *scenemodel.Built {
	root := scene3d.NewNode("main")
	out := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	nodeMap := map[*scene3d.Node]*scene3d.Node{}
	skinMap := map[*scenemodel.Skin]*scenemodel.Skin{}
	drawableMap := map[*scenemodel.Drawable]*scenemodel.Drawable{}
	matIDMap := map[uint32]uint32{}
	usedObjects := map[string]int{}
	var nextMeshID uint32 = 1
	var nextMatID uint32 = 1

	for _, e := range entries {
		srcD := e.drawable
		dstD, exists := drawableMap[srcD]
		if !exists {
			var dstNode *scene3d.Node
			if srcD.Node != nil {
				dstNode = ensureNodeCloned(srcD.Node, root, nodeMap)
			} else {
				objName := srcD.Object
				if objName == "" {
					objName = "part"
				}
				dstNode = scene3d.NewNode(objName)
				_ = root.AddChild(dstNode)
			}

			objBase := srcD.Object
			if objBase == "" {
				objBase = dstNode.Name
			}
			if objBase == "" {
				objBase = "part"
			}
			objName := uniqueSlug(objBase, usedObjects)
			out.Objects[objName] = dstNode

			var dstSkin *scenemodel.Skin
			if srcD.Skin != nil {
				dstSkin = cloneSkinInto(srcD.Skin, root, nodeMap, skinMap, &out.Skins)
			}

			dstD = &scenemodel.Drawable{
				Node:            dstNode,
				Object:          objName,
				Skin:            dstSkin,
				Shadow:          srcD.Shadow,
				VisibilityRange: srcD.VisibilityRange,
				ExtraCullMargin: srcD.ExtraCullMargin,
				SkipOcclusion:   srcD.SkipOcclusion,
			}
			drawableMap[srcD] = dstD
			out.Drawables = append(out.Drawables, dstD)
		}

		p := e.part
		newMID, ok := matIDMap[p.MaterialID]
		if !ok {
			newMID = nextMatID
			nextMatID++
			matIDMap[p.MaterialID] = newMID
		}
		p.MaterialID = newMID
		p.MeshID = nextMeshID
		nextMeshID++
		dstD.Parts = append(dstD.Parts, p)
	}

	// Recompute local bounds for every drawable node so bounds reflect the subset.
	for _, d := range out.Drawables {
		if d.Node == nil {
			continue
		}
		bounds := math3d.AABBEmpty()
		hasPts := false
		for pi := range d.Parts {
			for _, pos := range d.Parts[pi].Mesh.Positions {
				bounds = bounds.ExpandPoint(pos)
				hasPts = true
			}
		}
		if hasPts {
			d.Node.SetLocalBounds(bounds)
		}
	}

	out.Meshes = int(nextMeshID - 1)
	out.Materials = len(matIDMap)
	return out
}

// ensureNodeCloned clones src and its ancestor chain up to the scene root under dstRoot,
// reusing any ancestor already present in nodeMap so world matrices match exactly.
func ensureNodeCloned(src *scene3d.Node, dstRoot *scene3d.Node, nodeMap map[*scene3d.Node]*scene3d.Node) *scene3d.Node {
	if existing, ok := nodeMap[src]; ok {
		return existing
	}
	var chain []*scene3d.Node
	for cur := src; cur != nil; cur = cur.Parent() {
		if _, ok := nodeMap[cur]; ok {
			break
		}
		chain = append(chain, cur)
	}
	// Walk from highest unmapped ancestor down to src.
	var parent *scene3d.Node
	if len(chain) > 0 {
		top := chain[len(chain)-1]
		if top.Parent() != nil {
			parent = nodeMap[top.Parent()]
		}
	}
	if parent == nil {
		parent = dstRoot
	}
	for i := len(chain) - 1; i >= 0; i-- {
		cur := chain[i]
		// Skip synthetic identity root/layer wrapper if it sits at the very top with no transform.
		if i == len(chain)-1 && cur.Parent() == nil && (cur.Name == "main" || cur.Name == "root") && cur.Local == math3d.TransformIdentity() {
			nodeMap[cur] = parent
			continue
		}
		dst := scene3d.NewNode(cur.Name)
		dst.SetLocal(cur.Local)
		dst.SetLocalBounds(cur.LocalBounds)
		dst.Visible = cur.Visible
		dst.Enabled = cur.Enabled
		dst.Layer = cur.Layer
		_ = parent.AddChild(dst)
		nodeMap[cur] = dst
		parent = dst
	}
	return nodeMap[src]
}

// cloneSkinInto clones srcSkin once into skinMap, ensuring every joint node is cloned under dstRoot.
func cloneSkinInto(srcSkin *scenemodel.Skin, dstRoot *scene3d.Node, nodeMap map[*scene3d.Node]*scene3d.Node, skinMap map[*scenemodel.Skin]*scenemodel.Skin, dstSkins *[]*scenemodel.Skin) *scenemodel.Skin {
	if existing, ok := skinMap[srcSkin]; ok {
		return existing
	}
	joints := make([]*scene3d.Node, len(srcSkin.Joints))
	for i, j := range srcSkin.Joints {
		if j != nil {
			joints[i] = ensureNodeCloned(j, dstRoot, nodeMap)
		}
	}
	cp := &scenemodel.Skin{
		Name:        srcSkin.Name,
		Joints:      joints,
		InverseBind: slices.Clone(srcSkin.InverseBind),
		WorldSpace:  srcSkin.WorldSpace,
	}
	skinMap[srcSkin] = cp
	*dstSkins = append(*dstSkins, cp)
	return cp
}

func clonePartWithName(p scenemodel.Part, matName string) scenemodel.Part {
	out := p
	out.Mesh = cloneMesh(p.Mesh)
	out.VertexColors = slices.Clone(p.VertexColors)
	if p.Skin != nil {
		out.Skin = &scenemodel.PartSkin{
			Joints:  slices.Clone(p.Skin.Joints),
			Weights: slices.Clone(p.Skin.Weights),
		}
	}
	if matName != "" {
		out.Material.Name = matName
	}
	return out
}

func partDisplayName(d *scenemodel.Drawable, pi int) (nodeName, partLabel string) {
	nodeName = d.Object
	if d.Node != nil && d.Node.Name != "" {
		nodeName = d.Node.Name
	}
	if nodeName == "" {
		nodeName = "part"
	}
	partLabel = nodeName
	if len(d.Parts) > 1 {
		partLabel = fmt.Sprintf("%s[%d]", nodeName, pi)
	}
	return nodeName, partLabel
}

func resolvedPartMaterialName(p *scenemodel.Part, partNames map[*scenemodel.Part]string) string {
	if p.Material.Name != "" {
		return p.Material.Name
	}
	if n := partNames[p]; n != "" {
		return n
	}
	return fmt.Sprintf("material_%d", p.MaterialID)
}

func matchAnyPartPattern(patterns []string, nodeName, objectID, partLabel, matName string) bool {
	for _, pat := range patterns {
		if matchPart(pat, nodeName, objectID, partLabel, matName) {
			return true
		}
	}
	return false
}

// partWorldBounds computes the rest-pose world AABB for one part of d.
func partWorldBounds(d *scenemodel.Drawable, p *scenemodel.Part, jms map[*scenemodel.Skin][]math3d.Mat4) (math3d.AABB, bool) {
	nPos := len(p.Mesh.Positions)
	if nPos == 0 {
		return math3d.AABBEmpty(), false
	}
	bounds := math3d.AABBEmpty()
	skinned := partSkinned(d, p) && skinLengthsMatch(p)
	if !skinned {
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		for _, pos := range p.Mesh.Positions {
			bounds = bounds.ExpandPoint(wm.TransformPoint(pos))
		}
		return bounds, true
	}
	if d.Skin.WorldSpace {
		for _, pos := range p.Mesh.Positions {
			bounds = bounds.ExpandPoint(pos)
		}
		return bounds, true
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = skinRestJointMatrices(d.Skin)
		jms[d.Skin] = jm
	}
	for v, pos := range p.Mesh.Positions {
		wp := blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
		bounds = bounds.ExpandPoint(wp)
	}
	return bounds, true
}

type weldPosKey struct {
	x, y, z int64
}

// meshLooseIslands partitions the triangles of m into connected components using
// welded vertex positions, returning deterministic sorted triangle index slices.
func meshLooseIslands(m render3d.Mesh) [][]int {
	triCount := triangleCount(m)
	nPos := len(m.Positions)
	if triCount == 0 || nPos < 3 {
		return nil
	}

	// Choose a deterministic welding tolerance proportional to mesh size.
	aabb := math3d.AABBEmpty()
	for _, p := range m.Positions {
		aabb = aabb.ExpandPoint(p)
	}
	sz := aabb.Size()
	diag := math.Sqrt(float64(sz.X)*float64(sz.X) + float64(sz.Y)*float64(sz.Y) + float64(sz.Z)*float64(sz.Z))
	tol := max(diag*1e-5, 1e-6)
	invTol := 1.0 / tol

	vertKey := make([]weldPosKey, nPos)
	for i, p := range m.Positions {
		vertKey[i] = weldPosKey{
			x: int64(math.Round(float64(p.X) * invTol)),
			y: int64(math.Round(float64(p.Y) * invTol)),
			z: int64(math.Round(float64(p.Z) * invTol)),
		}
	}

	indexed := len(m.Indices) >= 3
	triKeys := make([][3]weldPosKey, triCount)
	triValid := make([]bool, triCount)
	keyToTris := make(map[weldPosKey][]int, nPos)

	for t := range triCount {
		var i0, i1, i2 int
		if indexed {
			i0 = int(m.Indices[t*3])
			i1 = int(m.Indices[t*3+1])
			i2 = int(m.Indices[t*3+2])
		} else {
			i0, i1, i2 = t*3, t*3+1, t*3+2
		}
		if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= nPos || i1 >= nPos || i2 >= nPos {
			continue
		}
		k0, k1, k2 := vertKey[i0], vertKey[i1], vertKey[i2]
		triKeys[t] = [3]weldPosKey{k0, k1, k2}
		triValid[t] = true
		keyToTris[k0] = append(keyToTris[k0], t)
		if k1 != k0 {
			keyToTris[k1] = append(keyToTris[k1], t)
		}
		if k2 != k0 && k2 != k1 {
			keyToTris[k2] = append(keyToTris[k2], t)
		}
	}

	visited := make([]bool, triCount)
	var islands [][]int
	queue := make([]int, 0, 64)

	for start := range triCount {
		if !triValid[start] || visited[start] {
			continue
		}
		visited[start] = true
		queue = append(queue[:0], start)
		var comp []int
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			comp = append(comp, cur)
			for _, k := range triKeys[cur] {
				for _, nb := range keyToTris[k] {
					if !visited[nb] {
						visited[nb] = true
						queue = append(queue, nb)
					}
				}
			}
		}
		sort.Ints(comp)
		islands = append(islands, comp)
	}
	return islands
}

// extractSubMesh extracts a compact copy of p containing only the triangles in triIndices.
func extractSubMesh(p scenemodel.Part, triIndices []int) scenemodel.Part {
	out, _ := extractSubMeshRemap(p, triIndices)
	return out
}

// extractSubMeshRemap is extractSubMesh that also returns, for each vertex of the copy, the index of the vertex of p it came from, so per-vertex data the copy does not carry, such as morph target deltas, can follow it.
func extractSubMeshRemap(p scenemodel.Part, triIndices []int) (scenemodel.Part, []int) {
	src := p.Mesh
	nPos := len(src.Positions)
	indexed := len(src.Indices) >= 3

	hasNormals := len(src.Normals) == nPos
	hasUVs := len(src.UVs) == nPos
	hasUV2s := len(src.UV2s) == nPos
	hasTangents := len(src.Tangents) == nPos
	hasColors := len(src.Colors) == nPos
	hasLinearColors := len(src.LinearColors) == nPos
	hasVC := len(p.VertexColors) == nPos
	hasSkin := p.Skin != nil && len(p.Skin.Joints) == nPos && len(p.Skin.Weights) == nPos

	remap := make(map[int]uint32, len(triIndices)*3)
	var origin []int
	var dst render3d.Mesh
	var dstVC []math3d.Vec4
	var dstSkin *scenemodel.PartSkin
	if hasSkin {
		dstSkin = &scenemodel.PartSkin{}
	}

	addVert := func(oldIdx int) uint32 {
		if newIdx, ok := remap[oldIdx]; ok {
			return newIdx
		}
		newIdx := uint32(len(dst.Positions))
		remap[oldIdx] = newIdx
		origin = append(origin, oldIdx)
		dst.Positions = append(dst.Positions, src.Positions[oldIdx])
		if hasNormals {
			dst.Normals = append(dst.Normals, src.Normals[oldIdx])
		}
		if hasUVs {
			dst.UVs = append(dst.UVs, src.UVs[oldIdx])
		}
		if hasUV2s {
			dst.UV2s = append(dst.UV2s, src.UV2s[oldIdx])
		}
		if hasTangents {
			dst.Tangents = append(dst.Tangents, src.Tangents[oldIdx])
		}
		if hasColors {
			dst.Colors = append(dst.Colors, src.Colors[oldIdx])
		}
		if hasLinearColors {
			dst.LinearColors = append(dst.LinearColors, src.LinearColors[oldIdx])
		}
		if hasVC {
			dstVC = append(dstVC, p.VertexColors[oldIdx])
		}
		if hasSkin {
			dstSkin.Joints = append(dstSkin.Joints, p.Skin.Joints[oldIdx])
			dstSkin.Weights = append(dstSkin.Weights, p.Skin.Weights[oldIdx])
		}
		return newIdx
	}

	dst.Indices = make([]uint32, 0, len(triIndices)*3)
	for _, t := range triIndices {
		var i0, i1, i2 int
		if indexed {
			i0 = int(src.Indices[t*3])
			i1 = int(src.Indices[t*3+1])
			i2 = int(src.Indices[t*3+2])
		} else {
			i0, i1, i2 = t*3, t*3+1, t*3+2
		}
		if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= nPos || i1 >= nPos || i2 >= nPos {
			continue
		}
		dst.Indices = append(dst.Indices, addVert(i0), addVert(i1), addVert(i2))
	}

	out := p
	out.Mesh = dst
	out.VertexColors = dstVC
	out.Skin = dstSkin
	out.LODs = nil
	return out, origin
}

func countBuiltStats(b *scenemodel.Built) (verts, tris int, skinned bool) {
	if b == nil {
		return 0, 0, false
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			verts += len(p.Mesh.Positions)
			tris += triangleCount(p.Mesh)
			if partSkinned(d, p) {
				skinned = true
			}
		}
	}
	return verts, tris, skinned
}

func summarizeBuilt(b *scenemodel.Built) (parts, materials, verts, tris int) {
	if b == nil {
		return 0, 0, 0, 0
	}
	mats := map[uint32]bool{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			parts++
			mats[p.MaterialID] = true
			verts += len(p.Mesh.Positions)
			tris += triangleCount(p.Mesh)
		}
	}
	return parts, len(mats), verts, tris
}

func sanitizePartFilename(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	s := strings.Trim(b.String(), "._")
	if s == "" {
		return "part"
	}
	return s
}

func uniqueSlug(base string, used map[string]int) string {
	if used[base] == 0 {
		used[base] = 1
		return base
	}
	for n := used[base] + 1; ; n++ {
		cand := fmt.Sprintf("%s_%d", base, n)
		if used[cand] == 0 {
			used[base] = n
			used[cand] = 1
			return cand
		}
	}
}
