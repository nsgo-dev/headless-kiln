package authormeshcolorbake

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
)

// DamageSidecarVersion is the schema version of the engine swap sidecars.
const DamageSidecarVersion = 1

// DamageSidecar is what an engine's damage component reads beside the stage models: which model to show at which health and where the pieces that go at each stage were, in the engine's axes and units.
type DamageSidecar struct {
	Version int                  `json:"version"`
	Engine  string               `json:"engine"`
	Name    string               `json:"name"`
	Axes    string               `json:"axes"`
	Stages  []DamageSidecarStage `json:"stages"`
}

// DamageSidecarStage is one model to swap in once health falls to Health, with the debris to spawn as it does.
type DamageSidecarStage struct {
	Name   string        `json:"name"`
	Model  string        `json:"model"`
	Health float64       `json:"health"`
	Debris []DamageChunk `json:"debris"`
}

// damageFrame maps glTF's right-handed Y-up metres into an engine's frame as its glTF importer does.
type damageFrame struct {
	axes  string
	point func([3]float64) [3]float64
}

var damageFrames = map[string]damageFrame{
	"unity":  {axes: "Unity, left-handed Y up, metres: glTF X mirrored (glTFast, UnityGLTF)", point: func(v [3]float64) [3]float64 { return [3]float64{-v[0], v[1], v[2]} }},
	"unreal": {axes: "Unreal, left-handed Z up, centimetres: glTF Y and Z swapped (Unreal's glTF importer)", point: func(v [3]float64) [3]float64 { return [3]float64{v[0] * 100, v[2] * 100, v[1] * 100} }},
	"godot":  {axes: "Godot, right-handed Y up, metres, as glTF", point: func(v [3]float64) [3]float64 { return v }},
}

func damageSidecars(man DamageManifest, engines []string) ([]DamageFile, error) {
	var out []DamageFile
	for _, engine := range DamageExportEngines {
		if !slices.Contains(engines, engine) {
			continue
		}
		f := damageFrames[engine]
		sc := DamageSidecar{Version: DamageSidecarVersion, Engine: engine, Name: man.Name, Axes: f.axes}
		for _, st := range man.Stages {
			s := DamageSidecarStage{Name: st.Name, Model: st.File, Health: st.Health, Debris: []DamageChunk{}}
			for _, c := range st.Debris {
				c.CenterOfMass = f.point(c.CenterOfMass)
				for k := range c.CenterOfMass {
					c.CenterOfMass[k] = authormeshchest.R6(c.CenterOfMass[k])
				}
				if engine == "unreal" {
					// Unreal's volumes are cubic centimetres.
					c.Volume = authormeshchest.Sig6(c.Volume * math.Pow(100, 3))
				}
				s.Debris = append(s.Debris, c)
			}
			sc.Stages = append(sc.Stages, s)
		}
		js, err := json.MarshalIndent(sc, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("damage: marshal %s sidecar: %w", engine, err)
		}
		name := man.Name + ".damage." + engine + ".json"
		out = append(out, DamageFile{Name: name, Data: append(js, '\n')})
		if engine == "unreal" {
			script := strings.NewReplacer("__SIDECAR__", name, "__NAME__", man.Name).Replace(damageUnrealScript)
			out = append(out, DamageFile{Name: man.Name + "_damage_unreal.py", Data: []byte(script)})
		}
	}
	return out, nil
}

// damageUnrealScript imports every stage as a Static Mesh and tags each with its stage and health as asset metadata (EditorAssetLibrary.set_metadata_tag, https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/EditorAssetLibrary), which a Blueprint reads back to pick the mesh for the current health; Unreal has no asset that swaps meshes by health on its own.
const damageUnrealScript = `"""Import Kiln damage stages into Unreal Engine 5 as Static Meshes.

Run with Tools > Execute Python Script, with this file beside the stage .glb files and __SIDECAR__.
Each stage becomes /Game/Damage/__NAME__/<stage>, tagged with the metadata KilnDamageStage, KilnDamageHealth and KilnDamageIndex; show the mesh of the last stage whose health is at or above the actor's.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
SIDECAR = os.path.join(HERE, "__SIDECAR__")
DESTINATION = "/Game/Damage/__NAME__"


def main():
    with open(SIDECAR, encoding="utf-8") as f:
        data = json.load(f)
    tasks = []
    for stage in data["stages"]:
        task = unreal.AssetImportTask()
        task.filename = os.path.join(HERE, stage["model"])
        task.destination_path = DESTINATION
        task.destination_name = stage["name"]
        task.automated = True
        task.replace_existing = True
        task.save = True
        tasks.append(task)
    unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks(tasks)
    for index, (stage, task) in enumerate(zip(data["stages"], tasks)):
        for path in task.imported_object_paths:
            asset = unreal.load_asset(path)
            if not isinstance(asset, unreal.StaticMesh):
                continue
            unreal.EditorAssetLibrary.set_metadata_tag(asset, "KilnDamageStage", stage["name"])
            unreal.EditorAssetLibrary.set_metadata_tag(asset, "KilnDamageHealth", str(stage["health"]))
            unreal.EditorAssetLibrary.set_metadata_tag(asset, "KilnDamageIndex", str(index))
            unreal.EditorAssetLibrary.save_loaded_asset(asset)
        unreal.log("Kiln damage: %s at health <= %s, %d debris pieces" % (stage["name"], stage["health"], len(stage["debris"])))


main()
`
