package authormeshislands

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportcamera"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// DestructSidecarVersion is the schema version of the engine sidecars a destructible kit exports.
const DestructSidecarVersion = 1

// DestructSidecar is the JSON an engine's import script or runtime component reads beside the exported model: the chunk hierarchy by node name, which chunks are anchored, their mass and the bonds between neighbours.
type DestructSidecar struct {
	Version          int                    `json:"version"`
	Engine           string                 `json:"engine"`
	Model            string                 `json:"model"`
	Root             string                 `json:"root"`
	Axes             string                 `json:"axes"`
	MaterialPreset   DestructMaterialPreset `json:"materialPreset"`
	Levels           int                    `json:"levels"`
	DamageThresholds []float64              `json:"damageThresholds,omitempty"`
	Chunks           []DestructSidecarChunk `json:"chunks"`
	Bonds            []DestructSidecarBond  `json:"bonds"`
	// Manual lists the steps the engine cannot take from the model and sidecar alone.
	Manual []string `json:"manual,omitempty"`
}

// DestructSidecarChunk is one chunk node of the exported model.
type DestructSidecarChunk struct {
	Name         string     `json:"name"`
	Path         string     `json:"path"`
	Level        int        `json:"level"`
	Parent       string     `json:"parent,omitempty"`
	Children     []string   `json:"children,omitempty"`
	Volume       float64    `json:"volume"`
	MassKg       float64    `json:"massKg"`
	CenterOfMass [3]float64 `json:"centerOfMass"`
	Anchored     bool       `json:"anchored"`
}

// DestructSidecarBond joins two neighbouring chunks of one level; it breaks under a force above BondStrength newtons.
type DestructSidecarBond struct {
	A            string     `json:"a"`
	B            string     `json:"b"`
	Level        int        `json:"level"`
	Area         float64    `json:"area"`
	Centroid     [3]float64 `json:"centroid"`
	BondStrength float64    `json:"bondStrength"`
}

func writeDestructExports(looks destructLooks, ps []destructPiece, chunks []DestructChunkRecord, manifest DestructManifest, engines []string, uvOrigin cadcore.Vec3, uvScale float64) ([]DestructExportFile, error) {
	if len(engines) == 0 {
		return nil, nil
	}
	name := looks.name
	rest := buildHierarchyDestructScene(looks, ps, true, uvOrigin, uvScale)
	var out []DestructExportFile
	wroteGLB := false
	glb := func() error {
		if wroteGLB {
			return nil
		}
		data, err := sceneexportglb.EncodeGLBFull(rest.Built, nil)
		if err != nil {
			return fmt.Errorf("destruct: encode %s.glb: %w", name, err)
		}
		out = append(out, DestructExportFile{Name: name + ".glb", Data: data})
		wroteGLB = true
		return nil
	}
	for _, engine := range DestructExportEngines {
		if !slices.Contains(engines, engine) {
			continue
		}
		switch engine {
		case "unreal":
			fbx, _, _, err := sceneexportcamera.EncodeFBX(rest.Built, nil, sceneexportsolid.SolidOptions{})
			if err != nil {
				return nil, fmt.Errorf("destruct: encode %s.fbx: %w", name, err)
			}
			sc := destructSidecar("unreal", name+".fbx", "FBX Y up, metres (UnitScaleFactor 100: Unreal imports centimetres)", looks, ps, chunks, manifest)
			sc.Manual = destructUnrealManual
			js, err := marshalDestructJSON(sc)
			if err != nil {
				return nil, err
			}
			script := strings.NewReplacer("__SIDECAR__", name+".unreal.json", "__NAME__", name).Replace(destructUnrealScript)
			out = append(out,
				DestructExportFile{Name: name + ".fbx", Data: fbx},
				DestructExportFile{Name: name + ".unreal.json", Data: js},
				DestructExportFile{Name: name + "_unreal_import.py", Data: []byte(script)},
			)
		case "unity", "godot":
			if err := glb(); err != nil {
				return nil, err
			}
			js, err := marshalDestructJSON(destructSidecar(engine, name+".glb", "glTF Y up, right-handed, metres", looks, ps, chunks, manifest))
			if err != nil {
				return nil, err
			}
			out = append(out, DestructExportFile{Name: name + "." + engine + ".json", Data: js})
		case "nsgo":
			if err := glb(); err != nil {
				return nil, err
			}
			yml, err := destructNSGoScene(name, ps, chunks, looks.preset)
			if err != nil {
				return nil, err
			}
			out = append(out, DestructExportFile{Name: name + ".scene.yaml", Data: yml})
		}
	}
	return out, nil
}

func marshalDestructJSON(v any) ([]byte, error) {
	js, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("destruct: marshal sidecar: %w", err)
	}
	return append(js, '\n'), nil
}

func destructSidecar(engine, model, axes string, looks destructLooks, ps []destructPiece, chunks []DestructChunkRecord, manifest DestructManifest) DestructSidecar {
	sc := DestructSidecar{
		Version:          DestructSidecarVersion,
		Engine:           engine,
		Model:            model,
		Root:             looks.name,
		Axes:             axes,
		MaterialPreset:   looks.preset,
		Levels:           manifest.Levels,
		DamageThresholds: manifest.DamageThresholds,
		Chunks:           make([]DestructSidecarChunk, 0, len(ps)),
		Bonds:            []DestructSidecarBond{},
	}
	index := make(map[string]int, len(ps))
	for i := range ps {
		index[ps[i].name] = i
	}
	paths := make([]string, len(ps))
	for i := range ps {
		p := &ps[i]
		rec := &chunks[i]
		parentPath := looks.name
		if p.parent >= 0 {
			parentPath = paths[p.parent]
		}
		paths[i] = parentPath + "/" + p.name
		c := DestructSidecarChunk{
			Name:         p.name,
			Path:         paths[i],
			Level:        p.level,
			Parent:       rec.Parent,
			Volume:       rec.Volume,
			MassKg:       rec.MassKg,
			CenterOfMass: rec.CenterOfMass,
			Anchored:     p.anchored,
		}
		for _, ch := range p.children {
			c.Children = append(c.Children, ps[ch].name)
		}
		sc.Chunks = append(sc.Chunks, c)
		for _, n := range p.nbrs {
			if index[n.ID] > i {
				sc.Bonds = append(sc.Bonds, DestructSidecarBond{A: p.name, B: n.ID, Level: p.level, Area: n.Area, Centroid: n.Centroid, BondStrength: n.BondStrength})
			}
		}
	}
	return sc
}

// destructNSGoScene writes an NSGo Game scene of the first level: one rigid body per chunk drawing its node of the model, its descendants merged into it, with a convex hull collider of them; anchored chunks static; and a breakable fixed joint at the centroid of each bond between chunks that are not both static, breaking above the bond strength.
func destructNSGoScene(name string, ps []destructPiece, chunks []DestructChunkRecord, preset DestructMaterialPreset) ([]byte, error) {
	var objs []sceneformat.ObjectDoc
	for i := range ps {
		p := &ps[i]
		if p.level != 1 {
			continue
		}
		kind := "dynamic"
		if p.anchored {
			kind = "static"
		}
		com := p.shard.CenterOfMass
		objs = append(objs, sceneformat.ObjectDoc{
			ID:        p.name,
			X:         float32(authormeshchest.R6(com.X)),
			Y:         float32(authormeshchest.R6(com.Y)),
			PosZ:      float32(authormeshchest.R6(com.Z)),
			Model:     name + ".glb",
			ModelNode: p.name,
			Components: map[string]any{
				sceneformat.Body3DComponentName: map[string]any{
					"version":     sceneformat.PhysicsComponentVersion,
					"kind":        kind,
					"mass":        chunks[i].MassKg,
					"friction":    preset.Friction,
					"restitution": preset.Restitution,
				},
				sceneformat.Collider3DComponentName: map[string]any{
					"version": sceneformat.PhysicsComponentVersion,
					"shape":   "convex",
				},
			},
		})
	}
	for i := range ps {
		p := &ps[i]
		if p.level != 1 {
			continue
		}
		for _, n := range p.nbrs {
			j := slices.IndexFunc(ps, func(q destructPiece) bool { return q.name == n.ID })
			if j <= i || (p.anchored && ps[j].anchored) {
				continue
			}
			objs = append(objs, sceneformat.ObjectDoc{
				ID:   "bond_" + strings.TrimPrefix(p.name, "chunk_") + "_" + strings.TrimPrefix(n.ID, "chunk_"),
				X:    float32(n.Centroid[0]),
				Y:    float32(n.Centroid[1]),
				PosZ: float32(n.Centroid[2]),
				Components: map[string]any{
					sceneformat.Joint3DComponentName: map[string]any{
						"version":    sceneformat.PhysicsComponentVersion,
						"kind":       "fixed",
						"bodyA":      p.name,
						"bodyB":      n.ID,
						"breakForce": n.BondStrength,
					},
				},
			})
		}
	}
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    name + " destructible",
		Layers:  []sceneformat.LayerDoc{{Name: "main", Objects: objs}},
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("destruct: validate %s.scene.yaml: %w", name, err)
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("destruct: encode %s.scene.yaml: %w", name, err)
	}
	return data, nil
}

var destructUnrealManual = []string{
	"Run the import script from the Unreal Editor (Tools > Execute Python Script): it imports the FBX as one Static Mesh per deepest-level chunk, places them at their rest positions and selects them.",
	"Fracture Mode > Generate > New turns the selection into a Geometry Collection with one bone per chunk.",
	"For each chunk with children, select those children's bones and press Cluster, rebuilding the hierarchy the FBX nodes carry.",
	"Select the bones of the anchored chunks and use Set Anchors (or an Anchor Field) to make them static.",
	"Run configure('<Geometry Collection asset path>') from the script to write the per-level damage thresholds, clustering and density.",
	"Chaos builds its own connection graph from proximity; the bonds here are for reference and are not imported.",
}

// destructUnrealScript is the editor script written beside the FBX. Unreal does not turn an FBX node hierarchy into Geometry Collection clusters: Geometry Collections are made from Static Mesh actors selected in the level (Fracture Mode > Generate > New, https://dev.epicgames.com/documentation/en-us/unreal-engine/geometry-collections-user-guide) and their cluster levels with the Cluster tools (https://dev.epicgames.com/documentation/en-us/unreal-engine/cluster-geometry-collections-user-guide-in-unreal-engine), neither of which the Python API exposes, so the script automates the import and placement and the asset settings around those steps. damage_threshold (one per cluster level), enable_clustering, mass and mass_as_density are GeometryCollection editor properties (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/GeometryCollection); combine_meshes and transform_vertex_to_absolute are FbxStaticMeshImportData properties (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/FbxStaticMeshImportData).
const destructUnrealScript = `"""Import a Kiln destructible hierarchy into Unreal Engine 5 for a Chaos Geometry Collection.

Run with Tools > Execute Python Script, with this file beside the FBX and __SIDECAR__.
1. This script imports the FBX as one Static Mesh per deepest-level chunk, places them at their rest positions and selects them.
2. Fracture Mode > Generate > New makes a Geometry Collection of the selection; then, for each cluster the Output Log lists, select its bones and press Cluster, and Set Anchors on the anchored bones it lists.
3. configure("<Geometry Collection asset path>") writes the damage thresholds per level, clustering and density from __SIDECAR__.

The FBX node hierarchy alone does not become clusters: Unreal makes Geometry Collections from Static Mesh actors selected in the level and builds cluster levels with its Cluster tools.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
SIDECAR = os.path.join(HERE, "__SIDECAR__")
DESTINATION = "/Game/Destruct/__NAME__"


def load_sidecar():
    with open(SIDECAR, encoding="utf-8") as f:
        return json.load(f)


def import_pieces():
    data = load_sidecar()
    task = unreal.AssetImportTask()
    task.filename = os.path.join(HERE, data["model"])
    task.destination_path = DESTINATION
    task.automated = True
    task.replace_existing = True
    task.save = True
    options = unreal.FbxImportUI()
    options.import_mesh = True
    options.import_as_skeletal = False
    options.import_animations = False
    options.import_materials = True
    options.mesh_type_to_import = unreal.FBXImportType.FBXIT_STATIC_MESH
    options.static_mesh_import_data.combine_meshes = False
    options.static_mesh_import_data.transform_vertex_to_absolute = True
    task.options = options
    unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks([task])

    leaves = {c["name"] for c in data["chunks"] if not c.get("children")}
    actors = unreal.get_editor_subsystem(unreal.EditorActorSubsystem)
    placed = []
    for path in task.imported_object_paths:
        asset = unreal.load_asset(path)
        if not isinstance(asset, unreal.StaticMesh):
            continue
        name = asset.get_name()
        if not any(name == leaf or name.endswith("_" + leaf) for leaf in leaves):
            continue
        actor = actors.spawn_actor_from_object(asset, unreal.Vector(0.0, 0.0, 0.0))
        actor.set_actor_label(name)
        placed.append(actor)
    actors.set_selected_level_actors(placed)
    unreal.log("Kiln destruct: placed %d of %d chunks; Fracture Mode > Generate > New makes the Geometry Collection" % (len(placed), len(leaves)))
    for c in data["chunks"]:
        if c.get("children"):
            unreal.log("Kiln destruct: cluster %s (level %d): %s" % (c["name"], c["level"], ", ".join(c["children"])))
    anchored = [c["name"] for c in data["chunks"] if c["anchored"] and not c.get("children")]
    if anchored:
        unreal.log("Kiln destruct: anchored bones: %s" % ", ".join(anchored))


def configure(asset_path):
    data = load_sidecar()
    collection = unreal.load_asset(asset_path)
    if not isinstance(collection, unreal.GeometryCollection):
        raise RuntimeError("%s is not a GeometryCollection" % asset_path)
    collection.set_editor_property("enable_clustering", True)
    if data.get("damageThresholds"):
        collection.set_editor_property("damage_threshold", [float(d) for d in data["damageThresholds"]])
    collection.set_editor_property("mass_as_density", True)
    collection.set_editor_property("mass", float(data["materialPreset"]["densityKgM3"]))
    unreal.EditorAssetLibrary.save_loaded_asset(collection)
    unreal.log("Kiln destruct: configured %s" % asset_path)


if __name__ == "__main__":
    import_pieces()
`
