package scenemesh

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SplitParts separates b into individual standalone scenes according to opts.By
// (part, material or island) and optionally recenters each piece's pivot.
// Input b is never mutated.
func SplitParts(b *scenemodel.Built, opts scenescatter.PartsSplitOptions) ([]scenescatter.SplitPiece, scenescatter.PartsSplitReport, error) {
	if b == nil {
		return nil, scenescatter.PartsSplitReport{}, errors.New("scene: nil built scene")
	}
	mode, err := scenescatter.ParsePartsSplitMode(string(opts.By))
	if err != nil {
		return nil, scenescatter.PartsSplitReport{}, fmt.Errorf("invalid split mode: %w", err)
	}
	pivotMode, err := scenescatter.ParsePartsSplitPivot(string(opts.CenterPivot))
	if err != nil {
		return nil, scenescatter.PartsSplitReport{}, fmt.Errorf("invalid center-pivot mode: %w", err)
	}

	partNames, _ := scenelod.ResolveGLTFMaterials(b)
	usedFiles := map[string]int{}

	type pieceSpec struct {
		name     string
		material string
		entries  []scenescatter.DrawablePartEntry
	}
	var specs []pieceSpec

	switch mode {
	case scenescatter.PartsSplitByPart:
		for _, d := range b.Drawables {
			if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				nodeName, _ := scenescatter.PartDisplayName(d, pi)
				pieceName := nodeName
				if len(d.Parts) > 1 {
					pieceName = fmt.Sprintf("%s_%d", nodeName, pi)
				}
				matName := scenescatter.ResolvedPartMaterialName(p, partNames)
				specs = append(specs, pieceSpec{
					name:     pieceName,
					material: matName,
					entries: []scenescatter.DrawablePartEntry{{
						Drawable: d,
						Part:     scenescatter.ClonePartWithName(*p, matName),
					}},
				})
			}
		}

	case scenescatter.PartsSplitByMaterial:
		groupIdx := map[string]int{}
		for _, d := range b.Drawables {
			if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				matName := scenescatter.ResolvedPartMaterialName(p, partNames)
				idx, ok := groupIdx[matName]
				if !ok {
					idx = len(specs)
					groupIdx[matName] = idx
					specs = append(specs, pieceSpec{
						name:     matName,
						material: matName,
					})
				}
				specs[idx].entries = append(specs[idx].entries, scenescatter.DrawablePartEntry{
					Drawable: d,
					Part:     scenescatter.ClonePartWithName(*p, matName),
				})
			}
		}

	case scenescatter.PartsSplitByIsland:
		for _, d := range b.Drawables {
			if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				nodeName, _ := scenescatter.PartDisplayName(d, pi)
				baseName := nodeName
				if len(d.Parts) > 1 {
					baseName = fmt.Sprintf("%s_%d", nodeName, pi)
				}
				matName := scenescatter.ResolvedPartMaterialName(p, partNames)
				islands := scenescatter.MeshLooseIslands(p.Mesh)
				if len(islands) == 0 {
					continue
				}
				for ii, triIndices := range islands {
					sub := scenescatter.ExtractSubMesh(*p, triIndices)
					sub.Material.Name = matName
					pieceName := baseName
					if len(islands) > 1 {
						pieceName = fmt.Sprintf("%s_island_%02d", baseName, ii+1)
					}
					specs = append(specs, pieceSpec{
						name:     pieceName,
						material: matName,
						entries: []scenescatter.DrawablePartEntry{{
							Drawable: d,
							Part:     sub,
						}},
					})
				}
			}
		}
	}

	if len(specs) == 0 {
		return nil, scenescatter.PartsSplitReport{}, errors.New("scene: model has no visible geometry to split")
	}

	pieces := make([]scenescatter.SplitPiece, 0, len(specs))
	rep := scenescatter.PartsSplitReport{
		By:          string(mode),
		CenterPivot: string(pivotMode),
		Pieces:      make([]scenescatter.SplitPieceInfo, 0, len(specs)),
	}

	for _, sp := range specs {
		pieceBuilt := scenescatter.BuildSubsetScene(sp.entries)

		if pivotMode != scenescatter.PartsSplitPivotNone {
			origin := scenescatter.PivotOriginBottomCenter
			if pivotMode == scenescatter.PartsSplitPivotCenter {
				origin = scenescatter.PivotOriginBoundsCenter
			}
			if _, err := ApplyPivot(pieceBuilt, scenescatter.PivotOptions{
				Origin:          origin,
				ApplyTransforms: true,
			}); err != nil {
				return nil, scenescatter.PartsSplitReport{}, fmt.Errorf("split piece %q pivot: %w", sp.name, err)
			}
		}

		slug := scenescatter.UniqueSlug(scenescatter.SanitizePartFilename(sp.name), usedFiles)
		filename := slug + ".glb"
		verts, tris, skinned := scenescatter.CountBuiltStats(pieceBuilt)
		var bBox *scenecore4.Box
		if wb, ok := RestWorldBounds(pieceBuilt); ok {
			bBox = scenescatter.InternalBox(wb)
		}
		info := scenescatter.SplitPieceInfo{
			Name:      sp.name,
			File:      filename,
			Material:  sp.material,
			Vertices:  verts,
			Triangles: tris,
			Bounds:    bBox,
			Skinned:   skinned,
		}
		pieces = append(pieces, scenescatter.SplitPiece{Info: info, Built: pieceBuilt})
		rep.Pieces = append(rep.Pieces, info)
	}
	rep.PieceCount = len(pieces)
	return pieces, rep, nil
}

// MergeParts combines two or more scenes into one cleanly named scene, preserving
// materials, textures, transforms and skins. When opts.JoinSameMaterial is set,
// identical materials are deduplicated and compatible rigid parts sharing a material
// are concatenated into fewer draw calls. Input scenes are never mutated.
func MergeParts(inputs []scenescatter.MergePartInput, opts scenescatter.PartsMergeOptions) (*scenemodel.Built, scenescatter.PartsMergeReport, error) {
	if len(inputs) < 2 {
		return nil, scenescatter.PartsMergeReport{}, fmt.Errorf("scene: merge requires at least 2 inputs, got %d", len(inputs))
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
			return nil, scenescatter.PartsMergeReport{}, fmt.Errorf("scene: merge input %d (%q) is not built", idx+1, in.Name)
		}
		groupBase := strings.TrimSpace(in.Name)
		if groupBase == "" {
			groupBase = fmt.Sprintf("part_%d", idx+1)
		}
		groupName := scenescatter.UniqueSlug(groupBase, usedGroups)
		groupNode := scene3d.NewNode(groupName)
		_ = root.AddChild(groupNode)

		partNames, _ := scenelod.ResolveGLTFMaterials(in.Built)
		nodeMap := map[*scene3d.Node]*scene3d.Node{}
		scenescatter.CloneSceneLayersInto(in.Built, groupNode, nodeMap)

		skinMap := map[*scenemodel.Skin]*scenemodel.Skin{}
		matIDMap := map[uint32]uint32{}

		for _, d := range in.Built.Drawables {
			if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
				continue
			}
			if len(d.Parts) == 0 {
				continue
			}

			var dstNode *scene3d.Node
			if d.Node != nil {
				dstNode = scenescatter.EnsureNodeCloned(d.Node, groupNode, nodeMap)
			} else {
				dstNode = scene3d.NewNode(scenescatter.UniqueSlug(groupBase, usedObjects))
				_ = groupNode.AddChild(dstNode)
			}

			objBase := d.Object
			if objBase == "" {
				objBase = dstNode.Name
			}
			if objBase == "" {
				objBase = groupName
			}
			objName := scenescatter.UniqueSlug(objBase, usedObjects)
			if dstNode.Name == "" {
				dstNode.Name = objName
			}
			merged.Objects[objName] = dstNode

			var dstSkin *scenemodel.Skin
			if d.Skin != nil {
				dstSkin = scenescatter.CloneSkinInto(d.Skin, groupNode, nodeMap, skinMap, &merged.Skins)
			}

			parts := make([]scenemodel.Part, len(d.Parts))
			for pi := range d.Parts {
				p := &d.Parts[pi]
				matName := scenescatter.ResolvedPartMaterialName(p, partNames)
				cp := scenescatter.ClonePartWithName(*p, matName)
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
		return nil, scenescatter.PartsMergeReport{}, errors.New("scene: merge inputs contain no visible geometry")
	}
	merged.Meshes = int(nextMeshID - 1)
	merged.Materials = matsBefore

	if opts.JoinSameMaterial {
		if _, err := scenelod.MergeMaterials(merged, scenelod.MaterialMergeOptions{
			Tolerance: 1e-4,
			JoinParts: true,
		}); err != nil {
			return nil, scenescatter.PartsMergeReport{}, fmt.Errorf("join-same-material: %w", err)
		}
	}

	partsAfter, matsAfter, totalVerts, totalTris := scenescatter.SummarizeBuilt(merged)
	merged.Meshes = partsAfter
	merged.Materials = matsAfter

	rep := scenescatter.PartsMergeReport{
		Inputs:          len(inputs),
		PartsBefore:     partsBefore,
		PartsAfter:      partsAfter,
		MaterialsBefore: matsBefore,
		MaterialsAfter:  matsAfter,
		TotalVertices:   totalVerts,
		TotalTriangles:  totalTris,
	}
	if wb, ok := RestWorldBounds(merged); ok {
		rep.WorldBounds = scenescatter.InternalBox(wb)
	}
	return merged, rep, nil
}

// FilterParts non-destructively keeps or drops parts of b whose names match
// opts.Keep and opts.Drop glob patterns, returning a new built scene.
func FilterParts(b *scenemodel.Built, opts scenescatter.PartsFilterOptions) (*scenemodel.Built, scenescatter.PartsFilterReport, error) {
	if b == nil {
		return nil, scenescatter.PartsFilterReport{}, errors.New("scene: nil built scene")
	}
	if len(opts.Keep) == 0 && len(opts.Drop) == 0 {
		return nil, scenescatter.PartsFilterReport{}, errors.New("scene: filter requires at least one -keep or -drop pattern")
	}
	for _, pat := range opts.Keep {
		if _, err := path.Match(pat, ""); err != nil {
			return nil, scenescatter.PartsFilterReport{}, fmt.Errorf("invalid -keep glob %q: %w", pat, err)
		}
	}
	for _, pat := range opts.Drop {
		if _, err := path.Match(pat, ""); err != nil {
			return nil, scenescatter.PartsFilterReport{}, fmt.Errorf("invalid -drop glob %q: %w", pat, err)
		}
	}

	partNames, _ := scenelod.ResolveGLTFMaterials(b)
	var (
		entries   []scenescatter.DrawablePartEntry
		available []string
		kept      []string
		dropped   []string
	)
	partsBefore := 0

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			partsBefore++
			nodeName, partLabel := scenescatter.PartDisplayName(d, pi)
			matName := scenescatter.ResolvedPartMaterialName(p, partNames)
			available = append(available, partLabel)

			keepOK := len(opts.Keep) == 0 || scenescatter.MatchAnyPartPattern(opts.Keep, nodeName, d.Object, partLabel, matName)
			dropMatch := len(opts.Drop) > 0 && scenescatter.MatchAnyPartPattern(opts.Drop, nodeName, d.Object, partLabel, matName)
			if keepOK && !dropMatch {
				kept = append(kept, partLabel)
				entries = append(entries, scenescatter.DrawablePartEntry{
					Drawable: d,
					Part:     scenescatter.ClonePartWithName(*p, matName),
				})
			} else {
				dropped = append(dropped, partLabel)
			}
		}
	}

	if len(entries) == 0 {
		return nil, scenescatter.PartsFilterReport{}, fmt.Errorf("no parts matched filter (available: %s)", strings.Join(available, ", "))
	}

	filtered := scenescatter.BuildSubsetScene(entries)
	partsAfter, _, totalVerts, totalTris := scenescatter.SummarizeBuilt(filtered)

	rep := scenescatter.PartsFilterReport{
		PartsBefore:    partsBefore,
		PartsAfter:     partsAfter,
		Kept:           kept,
		Dropped:        dropped,
		TotalVertices:  totalVerts,
		TotalTriangles: totalTris,
	}
	if wb, ok := RestWorldBounds(filtered); ok {
		rep.WorldBounds = scenescatter.InternalBox(wb)
	}
	return filtered, rep, nil
}
