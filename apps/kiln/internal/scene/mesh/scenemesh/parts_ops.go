package scenemesh

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MergeParts combines two or more scenes into one cleanly named scene, preserving
// materials, textures, transforms and skins, each input under a node of its own. opts
// moves the inputs, shares identical materials and joins compatible rigid parts that
// share one into fewer draw calls. Input scenes are never mutated.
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
		groupBase = scenecore8.PartNodeName(groupBase)
		groupName := scenescatter.UniqueSlug(groupBase, usedGroups)
		groupNode := scene3d.NewNode(groupName)
		if idx < len(opts.Offsets) && opts.Offsets[idx] != (math3d.Vec3{}) {
			groupNode.SetPosition(opts.Offsets[idx])
		}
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

	if opts.JoinSameMaterial || opts.DedupMaterials {
		if _, err := scenelod.MergeMaterials(merged, scenelod.MaterialMergeOptions{
			Tolerance: 1e-4,
			JoinParts: opts.JoinSameMaterial,
		}); err != nil {
			return nil, scenescatter.PartsMergeReport{}, fmt.Errorf("merge materials: %w", err)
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
	if len(opts.Keep) == 0 && len(opts.Drop) == 0 && opts.MinTris <= 0 && !opts.All {
		return nil, scenescatter.PartsFilterReport{}, errors.New("scene: filter requires a -keep or -drop pattern or -min-tris")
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
	matched := map[string]bool{}
	isKept := map[*scenemodel.Part]bool{}

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !scenecore4.NodeChainVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			index := partsBefore
			partsBefore++
			nodeName, partLabel := scenescatter.PartDisplayName(d, pi)
			matName := scenescatter.ResolvedPartMaterialName(p, partNames)
			available = append(available, partLabel)

			keepOK := len(opts.Keep) == 0 || scenescatter.MatchPartPatterns(opts.Keep, index, nodeName, d.Object, partLabel, matName, matched)
			dropMatch := scenescatter.MatchPartPatterns(opts.Drop, index, nodeName, d.Object, partLabel, matName, matched)
			if keepOK && !dropMatch && scenecore2.TriangleCount(p.Mesh) >= opts.MinTris {
				isKept[p] = true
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
		KeptParts:      isKept,
	}
	for _, pat := range slices.Concat(opts.Keep, opts.Drop) {
		if !matched[pat] {
			rep.Unmatched = append(rep.Unmatched, pat)
		}
	}
	if wb, ok := RestWorldBounds(filtered); ok {
		rep.WorldBounds = scenescatter.InternalBox(wb)
	}
	return filtered, rep, nil
}
