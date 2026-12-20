package navarea

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"math"
	"strconv"
	"strings"
)

// Engines are the engines EngineFiles writes for, in order.
var Engines = []string{"godot", "unity", "unreal", "nsgo"}

// File is one engine file, named relative to the output directory.
type File struct {
	Name string
	Data []byte
}

// Agent is the agent the mesh was built for, recorded beside it.
type Agent struct {
	Radius   float64 `json:"radius"`
	Height   float64 `json:"height"`
	MaxClimb float64 `json:"maxClimb"`
	MaxSlope float64 `json:"maxSlope"`
}

// EngineFiles returns the files that carry nm into engine, named after stem: Godot <stem>.navmesh.tres, a NavigationMesh of every polygon, and with areas <stem>.navmesh.tscn, one NavigationRegion3D per area with its travel cost; Unity <stem>.navmesh.unity.json and the editor script <stem>.navmesh.unity.cs that bakes it; Unreal <stem>.navmesh.unreal.json and the editor script <stem>.navmesh.unreal.py that places its NavModifierVolumes; NSGo Game the files NSGoFiles writes, without their diagnostics. Godot, Unity and Unreal costs are scaled so the cheapest area costs 1, as Unity requires.
func EngineFiles(nm *scenescatter.NavMeshData, agent Agent, stem, engine string) ([]File, error) {
	switch engine {
	case "godot":
		files := []File{{Name: stem + ".navmesh.tres", Data: godotResource(nm, agent, nil)}}
		if len(nm.Areas) > 0 {
			files = append(files, File{Name: stem + ".navmesh.tscn", Data: godotScene(nm, agent, stem)})
		}
		return files, nil
	case "unity":
		return unityFiles(nm, agent, stem)
	case "unreal":
		return unrealFiles(nm, agent, stem)
	case "nsgo":
		files, _, err := NSGoFiles(nm, agent, stem)
		return files, err
	}
	return nil, fmt.Errorf("navmesh: unknown engine %q, want %s", engine, strings.Join(Engines, ", "))
}

func safeName(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			b[i] = '_'
		}
	}
	if len(b) == 0 {
		return "level"
	}
	return string(b)
}

func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func fnum(v float64) string { return strconv.FormatFloat(round6(v), 'g', -1, 64) }

func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// engineCosts scales the area costs so the cheapest is 1.
func engineCosts(nm *scenescatter.NavMeshData) map[string]float64 {
	out := map[string]float64{}
	lo := math.Inf(1)
	for _, a := range nm.Areas {
		lo = math.Min(lo, a.Cost)
	}
	for _, a := range nm.Areas {
		out[a.Name] = round6(a.Cost / lo)
	}
	return out
}

// godotResource is a Godot 4 NavigationMesh of the polygons keep accepts, or all of them when keep is nil, with the vertices they use. Godot shares glTF's axes, so positions and polygon order go in unchanged.
func godotResource(nm *scenescatter.NavMeshData, agent Agent, keep func(*scenescatter.NavPoly) bool) []byte {
	var b strings.Builder
	b.WriteString("[gd_resource type=\"NavigationMesh\" format=3]\n\n[resource]\n")
	writeGodotMesh(&b, nm, agent, keep)
	return []byte(b.String())
}

func writeGodotMesh(b *strings.Builder, nm *scenescatter.NavMeshData, agent Agent, keep func(*scenescatter.NavPoly) bool) {
	remap := map[int]int{}
	var verts []string
	var polys []string
	for i := range nm.Polys {
		p := &nm.Polys[i]
		if keep != nil && !keep(p) {
			continue
		}
		idx := make([]string, len(p.Vertices))
		for k, vi := range p.Vertices {
			ni, ok := remap[vi]
			if !ok {
				ni = len(verts)
				remap[vi] = ni
				v := nm.Vertices[vi]
				verts = append(verts, fnum(v[0])+", "+fnum(v[1])+", "+fnum(v[2]))
			}
			idx[k] = strconv.Itoa(ni)
		}
		polys = append(polys, "PackedInt32Array("+strings.Join(idx, ", ")+")")
	}
	fmt.Fprintf(b, "vertices = PackedVector3Array(%s)\n", strings.Join(verts, ", "))
	fmt.Fprintf(b, "polygons = [%s]\n", strings.Join(polys, ", "))
	fmt.Fprintf(b, "agent_height = %s\nagent_radius = %s\nagent_max_climb = %s\nagent_max_slope = %s\n", fnum(agent.Height), fnum(agent.Radius), fnum(agent.MaxClimb), fnum(agent.MaxSlope))
}

// godotScene puts each area's polygons in its own NavigationRegion3D whose travel_cost is the area's; Godot joins regions along the edges they share.
func godotScene(nm *scenescatter.NavMeshData, agent Agent, stem string) []byte {
	costs := engineCosts(nm)
	var b strings.Builder
	b.WriteString("[gd_scene format=3]\n")
	var used []scenescatter.NavArea
	for _, a := range nm.Areas {
		if a.Polys == 0 {
			continue
		}
		used = append(used, a)
		fmt.Fprintf(&b, "\n[sub_resource type=\"NavigationMesh\" id=\"NavigationMesh_%s\"]\n", safeName(a.Name))
		writeGodotMesh(&b, nm, agent, func(p *scenescatter.NavPoly) bool { return p.AreaType == a.Name })
	}
	fmt.Fprintf(&b, "\n[node name=%q type=\"Node3D\"]\n", safeName(stem)+"_navmesh")
	for _, a := range used {
		fmt.Fprintf(&b, "\n[node name=%q type=\"NavigationRegion3D\" parent=\".\"]\n", safeName(a.Name))
		fmt.Fprintf(&b, "navigation_mesh = SubResource(\"NavigationMesh_%s\")\n", safeName(a.Name))
		fmt.Fprintf(&b, "travel_cost = %s\n", fnum(costs[a.Name]))
		fmt.Fprintf(&b, "metadata/kiln_area = %q\n", a.Name)
	}
	return []byte(b.String())
}

type engineArea struct {
	Name string  `json:"name"`
	Cost float64 `json:"cost"`
	// KilnCost is the area's cost before scaling.
	KilnCost float64 `json:"kilnCost"`
}

type unityPoly struct {
	Area     string    `json:"area"`
	Vertices []float64 `json:"vertices"`
}

type unityDoc struct {
	Level       string       `json:"level"`
	Axes        string       `json:"axes"`
	AgentRadius float64      `json:"agentRadius"`
	AgentHeight float64      `json:"agentHeight"`
	AgentClimb  float64      `json:"agentClimb"`
	AgentSlope  float64      `json:"agentSlope"`
	Areas       []engineArea `json:"areas"`
	Polys       []unityPoly  `json:"polys"`
}

func engineAreas(nm *scenescatter.NavMeshData) []engineArea {
	if len(nm.Areas) == 0 {
		return []engineArea{{Name: Walk, Cost: 1, KilnCost: 1}}
	}
	costs := engineCosts(nm)
	var out []engineArea
	for _, a := range nm.Areas {
		out = append(out, engineArea{Name: a.Name, Cost: costs[a.Name], KilnCost: a.Cost})
	}
	return out
}

func polyArea(p *scenescatter.NavPoly) string {
	if p.AreaType == "" {
		return Walk
	}
	return p.AreaType
}

// unityFiles mirror X as Unity's glTF importers (glTFast, UnityGLTF) do, which keeps each polygon facing up in Unity's left-handed space without reordering it.
func unityFiles(nm *scenescatter.NavMeshData, agent Agent, stem string) ([]File, error) {
	doc := unityDoc{
		Level: stem, Axes: "Unity, left-handed Y up, metres: glTF X mirrored (glTFast, UnityGLTF)",
		AgentRadius: round6(agent.Radius), AgentHeight: round6(agent.Height), AgentClimb: round6(agent.MaxClimb), AgentSlope: round6(agent.MaxSlope),
		Areas: engineAreas(nm), Polys: []unityPoly{},
	}
	for i := range nm.Polys {
		p := &nm.Polys[i]
		up := unityPoly{Area: polyArea(p)}
		for _, vi := range p.Vertices {
			v := nm.Vertices[vi]
			up.Vertices = append(up.Vertices, round6(-v[0]), round6(v[1]), round6(v[2]))
		}
		doc.Polys = append(doc.Polys, up)
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	jsonName := stem + ".navmesh.unity.json"
	script := strings.NewReplacer("__LEVEL__", stem, "__JSON__", jsonName, "__CLASS__", "NavMeshAreas_"+safeName(stem)).Replace(unityScript)
	return []File{{Name: jsonName, Data: data}, {Name: stem + ".navmesh.unity.cs", Data: []byte(script)}}, nil
}

type unrealVolume struct {
	Name     string     `json:"name"`
	Area     string     `json:"area"`
	Location [3]float64 `json:"location"`
	Yaw      float64    `json:"yaw"`
	// Extent is the half size in centimetres along the volume's rotated X and Y and world Z.
	Extent [3]float64 `json:"extent"`
}

type unrealDoc struct {
	Level   string         `json:"level"`
	Axes    string         `json:"axes"`
	Folder  string         `json:"folder"`
	Assets  string         `json:"assets"`
	Areas   []engineArea   `json:"areas"`
	Volumes []unrealVolume `json:"volumes"`
}

// unrealFiles swap Y and Z and scale to centimetres as Unreal's glTF importer does. Unreal bakes its own mesh, so every polygon outside walk, and every outline left out as unwalkable, becomes a NavModifierVolume box fitted to its smallest enclosing rectangle, reaching from just under the floor to an agent height over it; the box is exact for rectangular patches and spills past the corners of others.
func unrealFiles(nm *scenescatter.NavMeshData, agent Agent, stem string) ([]File, error) {
	doc := unrealDoc{
		Level: stem, Axes: "Unreal, left-handed Z up, centimetres: glTF Y and Z swapped (Unreal's glTF importer)",
		Folder: "Kiln/" + safeName(stem) + "_navareas", Assets: "/Game/Kiln/NavAreas",
		Areas: engineAreas(nm), Volumes: []unrealVolume{},
	}
	height := math.Max(agent.Height, 1)
	add := func(area string, loop [][3]float64) {
		c, u, half, minY, maxY := fitRect(loop)
		lo, hi := minY-0.25, maxY+height
		doc.Volumes = append(doc.Volumes, unrealVolume{
			Name:     fmt.Sprintf("%s_%s_%03d", safeName(stem), area, len(doc.Volumes)),
			Area:     area,
			Location: [3]float64{round6(c[0] * 100), round6(c[1] * 100), round6((lo + hi) / 2 * 100)},
			Yaw:      round6(math.Atan2(u[1], u[0]) * 180 / math.Pi),
			Extent:   [3]float64{round6(half[0] * 100), round6(half[1] * 100), round6((hi - lo) / 2 * 100)},
		})
	}
	for i := range nm.Polys {
		p := &nm.Polys[i]
		if polyArea(p) == Walk {
			continue
		}
		loop := make([][3]float64, len(p.Vertices))
		for k, vi := range p.Vertices {
			loop[k] = nm.Vertices[vi]
		}
		add(p.AreaType, loop)
	}
	if len(nm.Excluded) > 0 {
		doc.Areas = append(doc.Areas, engineArea{Name: Unwalkable})
		for _, loop := range nm.Excluded {
			add(Unwalkable, loop)
		}
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	jsonName := stem + ".navmesh.unreal.json"
	script := strings.NewReplacer("__LEVEL__", stem, "__JSON__", jsonName).Replace(unrealScript)
	return []File{{Name: jsonName, Data: data}, {Name: stem + ".navmesh.unreal.py", Data: []byte(script)}}, nil
}

// fitRect returns the smallest-area rectangle around loop in glTF XZ, as Unreal XY: its centre, its long-side direction, its half size along that direction and across it, and the loop's height range. A convex polygon's smallest rectangle has a side along one of its edges.
func fitRect(loop [][3]float64) (center, dir, half [2]float64, minY, maxY float64) {
	minY, maxY = math.Inf(1), math.Inf(-1)
	for _, v := range loop {
		minY, maxY = math.Min(minY, v[1]), math.Max(maxY, v[1])
	}
	best := math.Inf(1)
	for i := range loop {
		a, b := loop[i], loop[(i+1)%len(loop)]
		dx, dz := b[0]-a[0], b[2]-a[2]
		l := math.Hypot(dx, dz)
		if l < 1e-9 {
			continue
		}
		ux, uz := dx/l, dz/l
		lo0, hi0, lo1, hi1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, v := range loop {
			s, t := v[0]*ux+v[2]*uz, -v[0]*uz+v[2]*ux
			lo0, hi0 = math.Min(lo0, s), math.Max(hi0, s)
			lo1, hi1 = math.Min(lo1, t), math.Max(hi1, t)
		}
		if area := (hi0 - lo0) * (hi1 - lo1); area < best-1e-12 {
			best = area
			ds, dt := (hi0-lo0)/2, (hi1-lo1)/2
			ms, mt := (lo0+hi0)/2, (lo1+hi1)/2
			// glTF (x, z) maps to Unreal (X, Y).
			center = [2]float64{ms*ux - mt*uz, ms*uz + mt*ux}
			dir, half = [2]float64{ux, uz}, [2]float64{ds, dt}
		}
	}
	return center, dir, half, minY, maxY
}

// unityScript finds its own folder through CallerFilePath, as the other Kiln Unity scripts do, and bakes NavMeshData from the polygons with NavMeshBuilder.BuildNavMeshData (https://docs.unity3d.com/ScriptReference/AI.NavMeshBuilder.BuildNavMeshData.html), one mesh build source per area. The areas go into ProjectSettings/NavMeshAreas.asset, walk as the built-in Walkable. Unity bakes with its own agent radius, so on a mesh Kiln already eroded it bakes with a 0.1 m radius on 0.05 m voxels to keep Kiln's clearance close to what Kiln built. The data is saved as an asset and, when the AI Navigation package is installed, held by a NavMeshSurface on the new root so it loads with the scene.
const unityScript = `#if UNITY_EDITOR
// Bakes the Kiln navigation mesh of __LEVEL__ with its areas from __JSON__ beside this file: Tools > Kiln > Bake NavMesh Areas > __LEVEL__.
// The vertices assume the level model was imported with a glTF importer that mirrors X (glTFast, UnityGLTF). The file must sit under Assets.
using System;
using System.Collections.Generic;
using System.IO;
using System.Runtime.CompilerServices;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;
using UnityEngine.AI;

namespace Kiln
{
    public static class __CLASS__
    {
        [Serializable]
        public class Area
        {
            public string name;
            public float cost;
        }

        [Serializable]
        public class Poly
        {
            public string area;
            public float[] vertices;
        }

        [Serializable]
        public class Data
        {
            public string level;
            public float agentRadius;
            public float agentHeight;
            public float agentClimb;
            public float agentSlope;
            public Area[] areas;
            public Poly[] polys;
        }

        [MenuItem("Tools/Kiln/Bake NavMesh Areas/__LEVEL__")]
        static void Bake()
        {
            string folder = Folder();
            string assets = "Assets" + folder.Replace('\\', '/').Substring(Application.dataPath.Length);
            Data data = JsonUtility.FromJson<Data>(File.ReadAllText(Path.Combine(folder, "__JSON__")));
            var root = new GameObject(data.level + "_navmesh");
            Undo.RegisterCreatedObjectUndo(root, "Bake Kiln navmesh areas");
            var sources = new List<NavMeshBuildSource>();
            var bounds = new Bounds();
            bool first = true;
            foreach (Area a in data.areas)
            {
                int area = SetArea(a.name, a.cost);
                var verts = new List<Vector3>();
                var tris = new List<int>();
                foreach (Poly p in data.polys)
                {
                    if (p.area != a.name)
                    {
                        continue;
                    }
                    int start = verts.Count;
                    int n = p.vertices.Length / 3;
                    for (int i = 0; i < n; i++)
                    {
                        var v = new Vector3(p.vertices[3 * i], p.vertices[3 * i + 1], p.vertices[3 * i + 2]);
                        verts.Add(v);
                        if (first)
                        {
                            bounds = new Bounds(v, Vector3.zero);
                            first = false;
                        }
                        bounds.Encapsulate(v);
                    }
                    for (int k = 1; k + 1 < n; k++)
                    {
                        tris.Add(start);
                        tris.Add(start + k);
                        tris.Add(start + k + 1);
                    }
                }
                if (tris.Count == 0)
                {
                    continue;
                }
                var mesh = new Mesh { name = data.level + "_" + a.name, indexFormat = UnityEngine.Rendering.IndexFormat.UInt32 };
                mesh.SetVertices(verts);
                mesh.SetTriangles(tris, 0);
                mesh.RecalculateNormals();
                mesh.RecalculateBounds();
                AssetDatabase.CreateAsset(mesh, assets + "/" + mesh.name + ".navsource.asset");
                var go = new GameObject(a.name);
                go.transform.SetParent(root.transform, false);
                go.AddComponent<MeshFilter>().sharedMesh = mesh;
                sources.Add(new NavMeshBuildSource { shape = NavMeshBuildSourceShape.Mesh, sourceObject = mesh, transform = Matrix4x4.identity, area = area });
            }
            bounds.Expand(new Vector3(1f, 2f * Mathf.Max(data.agentHeight, 1f), 1f));
            NavMeshBuildSettings settings = NavMesh.GetSettingsByID(0);
            settings.agentHeight = data.agentHeight;
            settings.agentClimb = data.agentClimb;
            settings.agentSlope = data.agentSlope;
            if (data.agentRadius > 0f)
            {
                settings.agentRadius = 0.1f;
                settings.overrideVoxelSize = true;
                settings.voxelSize = 0.05f;
            }
            NavMeshData navData = NavMeshBuilder.BuildNavMeshData(settings, sources, bounds, Vector3.zero, Quaternion.identity);
            navData.name = data.level + "_navmesh";
            AssetDatabase.CreateAsset(navData, assets + "/" + navData.name + ".asset");
            AssetDatabase.SaveAssets();
            Type surface = Type.GetType("Unity.AI.Navigation.NavMeshSurface, Unity.AI.Navigation");
            if (surface != null)
            {
                Component s = root.AddComponent(surface);
                surface.GetProperty("navMeshData").SetValue(s, navData);
            }
            else
            {
                NavMesh.AddNavMeshData(navData);
                Debug.LogWarning("Kiln navmesh: install the AI Navigation package and add a NavMeshSurface holding " + navData.name + " to load it with the scene");
            }
            Selection.activeGameObject = root;
            EditorSceneManager.MarkSceneDirty(root.scene);
            Debug.Log("Kiln navmesh: baked " + data.polys.Length + " polygons in " + sources.Count + " areas");
        }

        // SetArea finds the navigation area named after a Kiln area, Walkable for walk, or claims the first unnamed user slot for it, and sets its cost.
        static int SetArea(string name, float cost)
        {
            if (name == "walk")
            {
                name = "Walkable";
            }
            var settings = new SerializedObject(AssetDatabase.LoadAllAssetsAtPath("ProjectSettings/NavMeshAreas.asset")[0]);
            SerializedProperty areas = settings.FindProperty("areas");
            int slot = -1;
            for (int i = 0; i < areas.arraySize; i++)
            {
                string n = areas.GetArrayElementAtIndex(i).FindPropertyRelative("name").stringValue;
                if (n == name)
                {
                    slot = i;
                    break;
                }
                if (slot < 0 && i >= 3 && string.IsNullOrEmpty(n))
                {
                    slot = i;
                }
            }
            if (slot < 0)
            {
                throw new InvalidOperationException("Kiln navmesh: no free navigation area for " + name);
            }
            SerializedProperty e = areas.GetArrayElementAtIndex(slot);
            e.FindPropertyRelative("name").stringValue = name;
            e.FindPropertyRelative("cost").floatValue = cost;
            settings.ApplyModifiedPropertiesWithoutUndo();
            return slot;
        }

        static string Folder([CallerFilePath] string source = "")
        {
            return Path.GetDirectoryName(source);
        }
    }
}
#endif
`

// unrealScript makes one Blueprint subclass of NavArea per area under the JSON's assets path with the area's DefaultCost, uses the engine's NavArea_Null for unwalkable outlines, and spawns NavModifierVolume actors through EditorActorSubsystem.spawn_actor_from_class (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/EditorActorSubsystem). A volume class spawned that way gets the box volume factory's 200 cm cube brush, so the actor's scale is its extent over 100.
const unrealScript = `"""Place the Kiln navigation areas of __LEVEL__ in the open Unreal Engine 5 level.

Run with Tools > Execute Python Script, with this file beside __JSON__, in a level with a NavMeshBoundsVolume.
Each area becomes a NavArea Blueprint whose Default Cost is the area's (NavArea_Null for unwalkable surfaces), and each of its polygons a NavModifierVolume box with that Area Class, labelled after the area and filed in one World Outliner folder. Areas of the same names are updated rather than duplicated.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
with open(os.path.join(HERE, "__JSON__"), encoding="utf-8") as f:
    DATA = json.load(f)
ACTORS = unreal.get_editor_subsystem(unreal.EditorActorSubsystem)
TOOLS = unreal.AssetToolsHelpers.get_asset_tools()


def area_class(area):
    if area["name"] == "unwalkable":
        return unreal.NavArea_Null
    name = "NavArea_Kiln_" + area["name"]
    path = DATA["assets"] + "/" + name
    if not unreal.EditorAssetLibrary.does_asset_exist(path):
        factory = unreal.BlueprintFactory()
        factory.set_editor_property("parent_class", unreal.NavArea)
        TOOLS.create_asset(name, DATA["assets"], unreal.Blueprint, factory)
    cls = unreal.EditorAssetLibrary.load_blueprint_class(path)
    unreal.get_default_object(cls).set_editor_property("default_cost", area["cost"])
    unreal.EditorAssetLibrary.save_asset(path)
    return cls


CLASSES = {a["name"]: area_class(a) for a in DATA["areas"] if a["name"] != "walk"}
for v in DATA["volumes"]:
    actor = ACTORS.spawn_actor_from_class(
        unreal.NavModifierVolume,
        unreal.Vector(*v["location"]),
        unreal.Rotator(roll=0.0, pitch=0.0, yaw=v["yaw"]),
    )
    actor.set_actor_scale3d(unreal.Vector(*[max(e, 1.0) / 100.0 for e in v["extent"]]))
    actor.set_area_class(CLASSES[v["area"]])
    actor.set_actor_label(v["name"])
    actor.set_folder_path(DATA["folder"])
    actor.set_editor_property("tags", [unreal.Name("kiln"), unreal.Name(v["area"])])
unreal.log("Kiln navmesh: placed %d area volumes" % len(DATA["volumes"]))
`
