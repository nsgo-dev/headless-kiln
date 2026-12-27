package sceneface

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyAssemblyShapes adds a part's shapes to its built scene, in order, in the part's own coordinates.
func ApplyAssemblyShapes(b *scenemodel.Built, shapes []sceneassembly.AssemblyShape) error {
	for _, sh := range shapes {
		if sh.Preset != "" {
			if _, _, err := AddFaceShapes(b, []string{sh.Preset}); err != nil {
				return fmt.Errorf("shape preset %s: %w", sh.Preset, err)
			}
			continue
		}
		regions := make([]scenecore1.ShapeRegion, len(sh.Regions))
		for i, r := range sh.Regions {
			regions[i] = scenecore1.ShapeRegion{Center: r.Center, Radius: r.Radius, Move: r.Move}
		}
		if _, err := AddShapeDeltas(b, []ShapeDelta{{Name: sh.Name, Delta: RegionShapeDelta(regions)}}, false); err != nil {
			return fmt.Errorf("shape %s: %w", sh.Name, err)
		}
	}
	return nil
}

// MergeAssemblyParts combines multiple compiled parts (organic sculpts with optional skins,
// hard-surface CAD assemblies, and standard models) into one unified *Scene with preserved
// skeletons, skins, PBR materials, and parent-child bone attachments. Identical materials
// share one MaterialID, and the Scene's MaterialNames carry the parts' own names for them.
// A part with autoRig is rigged first (AutoRigAssemblyPart), and what the fit guessed is
// returned as diagnostics on file.
func MergeAssemblyParts(file, name string, parts []sceneassembly.LoadedAssemblyPart) (*sceneclothedit1.Scene, []sceneassembly.AssemblyAttachment, []diag.Diagnostic, error) {
	if name == "" {
		name = "assembly"
	}
	root := scene3d.NewNode("main")
	merged := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: make(map[string]*scene3d.Node),
	}

	nodesByName := map[string]*scene3d.Node{"main": root}
	partDrawables := make(map[string][]*scenemodel.Drawable, len(parts))
	partSkins := make(map[string]*scenemodel.Skin, len(parts))
	partBVHs := make(map[string]*sceneassembly.GarmentSurfaceBVH)
	getPartBVH := func(id string) *sceneassembly.GarmentSurfaceBVH {
		if bvh, ok := partBVHs[id]; ok {
			return bvh
		}
		bvh := sceneassembly.BuildGarmentSurfaceBVH(partDrawables[id])
		partBVHs[id] = bvh
		return bvh
	}
	var attachments []sceneassembly.AssemblyAttachment
	var ds []diag.Diagnostic
	// drawableNames holds the material names of the part each drawable came from, by its MaterialID there.
	drawableNames := map[*scenemodel.Drawable]map[uint32]string{}

	indexTree := func(n *scene3d.Node) {
		n.Walk(func(cur *scene3d.Node) bool {
			if cur.Name != "" {
				if _, exists := nodesByName[cur.Name]; !exists {
					nodesByName[cur.Name] = cur
				}
			}
			return true
		})
	}

	for i, lp := range parts {
		if lp.Scene == nil || lp.Scene.Built == nil {
			return nil, nil, nil, fmt.Errorf("assembly part %q has no built scene", lp.Spec.ID)
		}
		if lp.Spec.AutoRig != nil {
			rds, err := sceneassembly.AutoRigAssemblyPart(lp.Scene, lp.Spec, file, i)
			ds = append(ds, rds...)
			if err != nil {
				return nil, nil, ds, err
			}
		}
		if err := ApplyAssemblyShapes(lp.Scene.Built, lp.Spec.Shapes); err != nil {
			return nil, nil, ds, fmt.Errorf("assembly part %q: %w", lp.Spec.ID, err)
		}
		parent := root
		if lp.Spec.AttachTo != "" {
			target, ok := nodesByName[lp.Spec.AttachTo]
			if !ok {
				return nil, nil, nil, fmt.Errorf("assembly part %q: attachTo target %q not found in earlier parts", lp.Spec.ID, lp.Spec.AttachTo)
			}
			parent = target
			attachments = append(attachments, sceneassembly.AssemblyAttachment{
				Part:     lp.Spec.ID,
				AttachTo: lp.Spec.AttachTo,
			})
		}

		// Create a dedicated transform wrapper node for this part under parent.
		partNode := scene3d.NewNode(scenecore8.PartNodeName(lp.Spec.ID))
		partNode.SetPosition(math3d.Vec3{
			X: float32(lp.Spec.Pos[0]),
			Y: float32(lp.Spec.Pos[1]),
			Z: float32(lp.Spec.Pos[2]),
		})
		if lp.Spec.Rot != [3]float64{} {
			partNode.SetRotation(math3d.QuatFromEuler(
				float32(lp.Spec.Rot[0]),
				float32(lp.Spec.Rot[1]),
				float32(lp.Spec.Rot[2]),
			))
		}
		if lp.Spec.Scale != nil {
			partNode.SetScale(math3d.Vec3{
				X: float32(lp.Spec.Scale[0]),
				Y: float32(lp.Spec.Scale[1]),
				Z: float32(lp.Spec.Scale[2]),
			})
		}
		if err := scenecore8.AttachPart(parent, partNode); err != nil {
			return nil, nil, nil, fmt.Errorf("assembly part %q: attach node: %w", lp.Spec.ID, err)
		}
		merged.Objects[lp.Spec.ID] = partNode
		nodesByName[lp.Spec.ID] = partNode

		// Collect top-level layer roots from the part scene in deterministic key order.
		sb := lp.Scene.Built
		layerNames := make([]string, 0, len(sb.Layers))
		for ln := range sb.Layers {
			layerNames = append(layerNames, ln)
		}
		sort.Strings(layerNames)
		for _, ln := range layerNames {
			layerNode := sb.Layers[ln]
			if layerNode == nil {
				continue
			}
			children := append([]*scene3d.Node(nil), layerNode.Children()...)
			for _, ch := range children {
				if err := ch.SetParent(partNode, false); err != nil {
					return nil, nil, nil, fmt.Errorf("assembly part %q: reparent child %q: %w", lp.Spec.ID, ch.Name, err)
				}
				indexTree(ch)
			}
		}

		// Copy objects map entries (preserving unique names).
		objNames := make([]string, 0, len(sb.Objects))
		for on := range sb.Objects {
			objNames = append(objNames, on)
		}
		sort.Strings(objNames)
		for _, on := range objNames {
			if _, exists := merged.Objects[on]; !exists {
				merged.Objects[on] = sb.Objects[on]
			}
		}

		// Copy drawables and skins.
		var curDrawables []*scenemodel.Drawable
		for _, d := range sb.Drawables {
			if d == nil {
				continue
			}
			curDrawables = append(curDrawables, d)
		}
		partDrawables[lp.Spec.ID] = curDrawables
		var primarySkin *scenemodel.Skin
		for _, sk := range sb.Skins {
			if sk != nil {
				primarySkin = sk
				break
			}
		}
		if primarySkin == nil {
			for _, d := range curDrawables {
				if d.Skin != nil {
					primarySkin = d.Skin
					break
				}
			}
		}
		if primarySkin != nil {
			partSkins[lp.Spec.ID] = primarySkin
		}

		// Optional surface-conform clearance pass against an earlier reference part.
		if ct := strings.TrimSpace(lp.Spec.ConformTo); ct != "" {
			targetBVH := getPartBVH(ct)
			if targetBVH == nil || len(targetBVH.Tris) == 0 {
				return nil, nil, nil, fmt.Errorf("assembly part %q: conformTo target %q has no triangle geometry", lp.Spec.ID, ct)
			}
			sceneassembly.ConformDrawablesToSurface(curDrawables, targetBVH, lp.Spec.ConformOffset)
		}

		// Optional BVH nearest-surface skin weight transfer from an earlier rigged part.
		if ts := strings.TrimSpace(lp.Spec.TransferSkinFrom); ts != "" {
			targetSkin := partSkins[ts]
			targetBVH := getPartBVH(ts)
			if targetSkin == nil || targetBVH == nil || !targetBVH.HasSkin {
				return nil, nil, nil, fmt.Errorf("assembly part %q: transferSkinFrom target %q has no rigged skin", lp.Spec.ID, ts)
			}
			if err := sceneassembly.TransferSkinToDrawables(root, curDrawables, targetSkin, targetBVH); err != nil {
				return nil, nil, nil, fmt.Errorf("assembly part %q: %w", lp.Spec.ID, err)
			}
			partSkins[lp.Spec.ID] = targetSkin
		}

		if !lp.Spec.ReferenceOnly {
			merged.Drawables = append(merged.Drawables, curDrawables...)
			for _, d := range curDrawables {
				drawableNames[d] = lp.Scene.MaterialNames
			}
		}
		for _, sk := range sb.Skins {
			if sk == nil {
				continue
			}
			merged.Skins = append(merged.Skins, sk)
		}
	}

	// Assign deterministic MeshIDs, and MaterialIDs that identical materials share, so the export writes each once; a shared material takes the name of the first part using it that Kiln named.
	var nextMeshID uint32 = 1
	var nextMatID uint32 = 1
	matIDs := map[scenemodel.Material]uint32{}
	matNames := map[uint32]string{}
	for _, d := range merged.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			p.MeshID = nextMeshID
			nextMeshID++
			id, ok := matIDs[p.Material]
			if !ok {
				id = nextMatID
				nextMatID++
				matIDs[p.Material] = id
			}
			if name, named := drawableNames[d][p.MaterialID]; named && matNames[id] == "" {
				matNames[id] = name
			}
			p.MaterialID = id
		}
	}
	merged.Meshes = int(nextMeshID - 1)
	merged.Materials = int(nextMatID - 1)

	if len(merged.Drawables) == 0 {
		return nil, nil, nil, errors.New("assembly produced no drawable geometry")
	}
	return &sceneclothedit1.Scene{Path: name + ".assembly.yaml", Built: merged, MaterialNames: matNames}, attachments, ds, nil
}
