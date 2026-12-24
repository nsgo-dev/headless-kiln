package decalset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"
)

// Engines are the targets kiln decals writes, nsgo being the scene itself.
var Engines = []string{"nsgo", "godot", "unity", "unreal"}

// File is one engine file, named relative to the output directory.
type File struct {
	Name string
	Data []byte
}

// AngleFade is the start and end, in degrees between a surface's normal and the projection, over which every engine but Godot fades a decal on turned surfaces, so the second face of a corner stays bare.
var AngleFade = [2]float64{60, 85}

// Godot fades: a decal fades out on surfaces turned past normal_fade from its projection, and toward its box's top and bottom over upper_fade and lower_fade.
const (
	godotNormalFade = 0.4
	godotEdgeFade   = 0.15
)

// GodotScene is a .tscn of a Node3D holding, when model is set, an instance of the level model and a Decal node per decal. A Godot Decal projects along its local -Y over size.y, so its basis is right, normal and -up. Paths are relative to the .tscn; textures is the directory of the PNGs.
func GodotScene(res *Result, name, model, textures string) []byte {
	var b strings.Builder
	type ext struct{ typ, path, id string }
	var exts []ext
	if model != "" {
		exts = append(exts, ext{"PackedScene", model, "level"})
	}
	for _, t := range res.Textures() {
		exts = append(exts, ext{"Texture2D", path.Join(textures, t+".png"), t})
		if HasNormal(t) {
			exts = append(exts, ext{"Texture2D", path.Join(textures, t+"_normal.png"), t + "_normal"})
		}
	}
	fmt.Fprintf(&b, "[gd_scene load_steps=%d format=3]\n\n", len(exts)+1)
	for _, e := range exts {
		fmt.Fprintf(&b, "[ext_resource type=%q path=%q id=%q]\n", e.typ, e.path, e.id)
	}
	fmt.Fprintf(&b, "\n[node name=%q type=\"Node3D\"]\n", godotName(name))
	if model != "" {
		b.WriteString("\n[node name=\"level\" parent=\".\" instance=ExtResource(\"level\")]\n")
	}
	for _, d := range res.Decals {
		fmt.Fprintf(&b, "\n[node name=%q type=\"Decal\" parent=\".\" groups=[\"kiln_decals\", %q]]\n", d.ID, "decal_"+d.Rule)
		x, y, z := d.Right, d.Normal, scale(d.Up, -1)
		v := []float64{x[0], y[0], z[0], x[1], y[1], z[1], x[2], y[2], z[2], d.Position[0], d.Position[1], d.Position[2]}
		fmt.Fprintf(&b, "transform = Transform3D(%s)\n", nums(v))
		fmt.Fprintf(&b, "size = Vector3(%s)\n", nums([]float64{d.Size[0], d.Size[2], d.Size[1]}))
		fmt.Fprintf(&b, "texture_albedo = ExtResource(%q)\n", d.Texture)
		if HasNormal(d.Texture) {
			fmt.Fprintf(&b, "texture_normal = ExtResource(%q)\n", d.Texture+"_normal")
		}
		fmt.Fprintf(&b, "upper_fade = %s\nlower_fade = %s\nnormal_fade = %s\n", fnum(godotEdgeFade), fnum(godotEdgeFade), fnum(godotNormalFade))
		if res.Layers != 0 {
			fmt.Fprintf(&b, "cull_mask = %d\n", res.Layers)
		}
	}
	return []byte(b.String())
}

// engineDecal is one decal in an engine's axes and units: Forward is the projection direction, Size its width, height and depth.
type engineDecal struct {
	ID       string     `json:"id"`
	Rule     string     `json:"rule"`
	Texture  string     `json:"texture"`
	Normal   string     `json:"normal,omitempty"`
	Position [3]float64 `json:"position"`
	Forward  [3]float64 `json:"forward"`
	Up       [3]float64 `json:"up"`
	Size     [3]float64 `json:"size"`
}

// Sidecar is the decal list an engine script reads.
type Sidecar struct {
	Version int    `json:"version"`
	Engine  string `json:"engine"`
	Axes    string `json:"axes"`
	// Scale is the engine's length units per metre.
	Scale float64 `json:"scale"`
	// AngleFade is the start and end, in degrees from the projection, over which a decal fades on turned surfaces.
	AngleFade [2]float64    `json:"angleFade"`
	Layers    int           `json:"layers,omitempty"`
	Decals    []engineDecal `json:"decals"`
	Manual    []string      `json:"manual"`
}

// SidecarVersion is the schema version of the Unity and Unreal sidecars.
const SidecarVersion = 1

var manuals = map[string][]string{
	"unity": {
		"The sidecar assumes a glTF importer that mirrors X (glTFast, UnityGLTF) with the level at the origin.",
		"URP draws DecalProjectors only with the Decal renderer feature added to the URP renderer asset.",
		"Put KilnDecalsImporter.cs in an Editor folder, copy the textures folder into Assets beside the sidecar, and run Tools > Kiln > Place Decals, choosing the sidecar: it makes a Shader Graphs/Decal material per texture and a DecalProjector per decal under a KilnDecals object.",
	},
	"unreal": {
		"The sidecar assumes Unreal's glTF importer (Y and Z swapped, centimetres) with the level at the origin.",
		"Run kiln_decals_unreal.py with Tools > Execute Python Script and choose nothing: it reads the sidecar beside it, imports the textures into /Game/KilnDecals, makes a deferred decal material per texture (colour and opacity from the PNG) and spawns a DecalActor per decal. Normal maps are not wired; add them to the materials by hand.",
	},
}

// EngineSidecar is the plan in Unity's or Unreal's axes, for its script.
func EngineSidecar(res *Result, engine, textures string) ([]byte, error) {
	sc := Sidecar{Version: SidecarVersion, Engine: engine, AngleFade: AngleFade, Layers: res.Layers, Decals: []engineDecal{}, Manual: manuals[engine]}
	var conv func([3]float64) [3]float64
	switch engine {
	case "unity":
		sc.Axes, sc.Scale = "Unity, left-handed Y up, metres: glTF X mirrored (glTFast, UnityGLTF)", 1
		conv = func(v [3]float64) [3]float64 { return [3]float64{-v[0], v[1], v[2]} }
	case "unreal":
		sc.Axes, sc.Scale = "Unreal, left-handed Z up, centimetres: glTF Y and Z swapped (Unreal's glTF importer)", 100
		conv = func(v [3]float64) [3]float64 { return [3]float64{v[0], v[2], v[1]} }
	default:
		return nil, fmt.Errorf("no sidecar for engine %q", engine)
	}
	for _, d := range res.Decals {
		e := engineDecal{ID: d.ID, Rule: d.Rule, Texture: path.Join(textures, d.Texture+".png"),
			Position: round6(scale(conv(d.Position), sc.Scale)), Forward: round6(conv(scale(d.Normal, -1))), Up: round6(conv(d.Up)), Size: round6(scale(d.Size, sc.Scale))}
		if HasNormal(d.Texture) {
			e.Normal = path.Join(textures, d.Texture+"_normal.png")
		}
		sc.Decals = append(sc.Decals, e)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(sc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// EngineFiles are the files for engine beside a scene stem: Godot's .tscn, or Unity's and Unreal's sidecar and script.
func EngineFiles(res *Result, engine, stem, model, textures string) ([]File, error) {
	switch engine {
	case "godot":
		return []File{{stem + ".tscn", GodotScene(res, stem, model, textures)}}, nil
	case "unity", "unreal":
		data, err := EngineSidecar(res, engine, textures)
		if err != nil {
			return nil, err
		}
		script := File{"KilnDecalsImporter.cs", []byte(unityScript)}
		if engine == "unreal" {
			script = File{"kiln_decals_unreal.py", []byte(strings.ReplaceAll(unrealScript, "{{SIDECAR}}", stem+".unreal.json"))}
		}
		return []File{{stem + "." + engine + ".json", data}, script}, nil
	}
	return nil, fmt.Errorf("unknown engine %q", engine)
}

func godotName(s string) string {
	return strings.NewReplacer(".", "_", ":", "_", "@", "_", "/", "_", "\"", "_", "%", "_", " ", "_").Replace(s)
}

func fnum(v float64) string {
	v = r6(v)
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func nums(v []float64) string {
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = fnum(x)
	}
	return strings.Join(s, ", ")
}

// unityScript places URP DecalProjectors (https://docs.unity3d.com/Packages/com.unity.render-pipelines.universal@17.0/manual/renderer-feature-decal.html) from the sidecar: each projects along its forward over size.z, so its rotation is LookRotation(forward, up) and its pivot the box's centre.
const unityScript = `#if UNITY_EDITOR
// Places Kiln projected decals (*.unity.json). Put this file in an Editor folder and run Tools > Kiln > Place Decals.
using System;
using System.Collections.Generic;
using System.IO;
using UnityEditor;
using UnityEngine;
using UnityEngine.Rendering.Universal;

public static class KilnDecalsImporter
{
    [Serializable]
    public class Sidecar
    {
        public int version;
        public string engine;
        public float[] angleFade;
        public Decal[] decals;
    }

    [Serializable]
    public class Decal
    {
        public string id;
        public string rule;
        public string texture;
        public string normal;
        public float[] position;
        public float[] forward;
        public float[] up;
        public float[] size;
    }

    static Vector3 V(float[] a) => new Vector3(a[0], a[1], a[2]);

    [MenuItem("Tools/Kiln/Place Decals")]
    public static void Place()
    {
        string path = EditorUtility.OpenFilePanel("Kiln decals sidecar", Application.dataPath, "json");
        if (string.IsNullOrEmpty(path)) return;
        var sc = JsonUtility.FromJson<Sidecar>(File.ReadAllText(path));
        string dir = Path.GetDirectoryName(path);
        string assetDir = "Assets" + dir.Substring(Application.dataPath.Length).Replace('\\', '/');
        var shader = Shader.Find("Shader Graphs/Decal");
        if (shader == null) { Debug.LogError("Kiln decals: URP's Shader Graphs/Decal shader is missing"); return; }
        var materials = new Dictionary<string, Material>();
        var root = new GameObject("KilnDecals");
        Undo.RegisterCreatedObjectUndo(root, "Place Kiln decals");
        foreach (var d in sc.decals)
        {
            if (!materials.TryGetValue(d.texture, out var mat))
            {
                mat = new Material(shader);
                var tex = AssetDatabase.LoadAssetAtPath<Texture2D>(assetDir + "/" + d.texture);
                if (tex == null) Debug.LogWarning("Kiln decals: missing texture " + d.texture);
                mat.SetTexture("_Base_Map", tex);
                if (!string.IsNullOrEmpty(d.normal))
                {
                    string np = assetDir + "/" + d.normal;
                    var ti = AssetImporter.GetAtPath(np) as TextureImporter;
                    if (ti != null && ti.textureType != TextureImporterType.NormalMap) { ti.textureType = TextureImporterType.NormalMap; ti.SaveAndReimport(); }
                    mat.SetTexture("_Normal_Map", AssetDatabase.LoadAssetAtPath<Texture2D>(np));
                }
                string mp = assetDir + "/" + Path.GetFileNameWithoutExtension(d.texture) + "_decal.mat";
                AssetDatabase.CreateAsset(mat, mp);
                materials[d.texture] = mat;
            }
            var go = new GameObject(d.id);
            go.transform.SetParent(root.transform, false);
            go.transform.position = V(d.position);
            go.transform.rotation = Quaternion.LookRotation(V(d.forward), V(d.up));
            var p = go.AddComponent<DecalProjector>();
            p.material = mat;
            p.size = V(d.size);
            p.pivot = Vector3.zero;
            p.startAngleFade = sc.angleFade[0];
            p.endAngleFade = sc.angleFade[1];
        }
        AssetDatabase.SaveAssets();
        Debug.Log("Kiln decals: placed " + sc.decals.Length + " decals");
    }
}
#endif
`

// unrealScript spawns DecalActors (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/DecalActor): a decal projects along its actor's +X, and DecalSize holds the half depth, half width and half height.
const unrealScript = `# Places Kiln projected decals in the open level. Run with Tools > Execute Python Script; it reads {{SIDECAR}} beside this file.
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
DEST = "/Game/KilnDecals"


def import_texture(rel):
    src = os.path.join(HERE, rel)
    name = os.path.splitext(os.path.basename(rel))[0]
    task = unreal.AssetImportTask()
    task.filename = src
    task.destination_path = DEST
    task.destination_name = name
    task.automated = True
    task.replace_existing = True
    task.save = True
    unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks([task])
    return unreal.load_asset(DEST + "/" + name)


def decal_material(rel):
    tex = import_texture(rel)
    name = "M_" + os.path.splitext(os.path.basename(rel))[0]
    tools = unreal.AssetToolsHelpers.get_asset_tools()
    mat = tools.create_asset(name, DEST, unreal.Material, unreal.MaterialFactoryNew())
    mat.set_editor_property("material_domain", unreal.MaterialDomain.MD_DEFERRED_DECAL)
    mat.set_editor_property("blend_mode", unreal.BlendMode.BLEND_TRANSLUCENT)
    lib = unreal.MaterialEditingLibrary
    sample = lib.create_material_expression(mat, unreal.MaterialExpressionTextureSample, -400, 0)
    sample.set_editor_property("texture", tex)
    lib.connect_material_property(sample, "RGB", unreal.MaterialProperty.MP_BASE_COLOR)
    lib.connect_material_property(sample, "A", unreal.MaterialProperty.MP_OPACITY)
    lib.recompile_material(mat)
    unreal.EditorAssetLibrary.save_loaded_asset(mat)
    return mat


def main():
    with open(os.path.join(HERE, "{{SIDECAR}}")) as f:
        sc = json.load(f)
    actors = unreal.get_editor_subsystem(unreal.EditorActorSubsystem)
    materials = {}
    for d in sc["decals"]:
        if d["texture"] not in materials:
            materials[d["texture"]] = decal_material(d["texture"])
        fwd = unreal.Vector(*d["forward"])
        up = unreal.Vector(*d["up"])
        rot = unreal.MathLibrary.make_rot_from_xz(fwd, up)
        actor = actors.spawn_actor_from_class(unreal.DecalActor, unreal.Vector(*d["position"]), rot)
        actor.set_actor_label(d["id"])
        actor.set_folder_path("KilnDecals")
        comp = actor.get_editor_property("decal")
        comp.set_decal_material(materials[d["texture"]])
        w, h, depth = d["size"]
        comp.set_editor_property("decal_size", unreal.Vector(depth / 2, w / 2, h / 2))
    unreal.log("Kiln decals: placed %d decals" % len(sc["decals"]))


main()
`
