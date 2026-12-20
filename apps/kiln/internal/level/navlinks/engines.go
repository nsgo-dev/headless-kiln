package navlinks

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

func vec3(v [3]float64) string {
	return "Vector3(" + fnum(v[0]) + ", " + fnum(v[1]) + ", " + fnum(v[2]) + ")"
}

// godotScene is a Godot 4 scene of one NavigationLink3D per link under a Node3D, positions unchanged since Godot shares glTF's axes. A link's travel_cost is its cost multiplier, which Godot multiplies by the link's length as NSGo Game does, and its navigation_layers the kind's layer alone, so an agent uses the kinds whose layers its own navigation_layers include. Godot snaps endpoints within the map's link connection radius, 1 m by default, so the snap radius is only recorded as metadata.
func godotScene(set *scenelighting.NavLinkSet, opt Options) []byte {
	var b strings.Builder
	b.WriteString("[gd_scene format=3]\n\n")
	fmt.Fprintf(&b, "[node name=%q type=\"Node3D\"]\n", safeName(opt.Stem)+"_navlinks")
	fmt.Fprintf(&b, "metadata/kiln_snap_radius = %s\n", fnum(opt.SnapRadius))
	for _, l := range set.Links {
		k := KindOf(l.Type)
		fmt.Fprintf(&b, "\n[node name=%q type=\"NavigationLink3D\" parent=\".\" groups=[%q]]\n", Name(l), "kiln_"+k.Area)
		fmt.Fprintf(&b, "bidirectional = %t\n", l.Bidirectional)
		fmt.Fprintf(&b, "navigation_layers = %d\n", 1<<(k.GodotLayer-1))
		fmt.Fprintf(&b, "start_position = %s\n", vec3(l.Start))
		fmt.Fprintf(&b, "end_position = %s\n", vec3(l.End))
		b.WriteString("enter_cost = 0.0\n")
		fmt.Fprintf(&b, "travel_cost = %s\n", fnum(l.CostMultiplier))
		fmt.Fprintf(&b, "metadata/kiln_type = %q\n", string(l.Type))
		fmt.Fprintf(&b, "metadata/kiln_link_id = %d\n", l.ID)
	}
	return []byte(b.String())
}

type engineArea struct {
	Name string  `json:"name"`
	Cost float64 `json:"cost"`
}

type unityLink struct {
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	Area          string     `json:"area"`
	Start         [3]float64 `json:"start"`
	End           [3]float64 `json:"end"`
	Bidirectional bool       `json:"bidirectional"`
	CostModifier  float64    `json:"costModifier"`
	Width         float64    `json:"width"`
}

type unityDoc struct {
	Level string       `json:"level"`
	Axes  string       `json:"axes"`
	Areas []engineArea `json:"areas"`
	Links []unityLink  `json:"links"`
}

// areas are the areas of the kinds set uses, in Kinds order, named by name.
func areas(set *scenelighting.NavLinkSet, name func(Kind) string) []engineArea {
	out := []engineArea{}
	for _, k := range Kinds {
		for _, l := range set.Links {
			if l.Type == k.Type {
				out = append(out, engineArea{Name: name(k), Cost: k.BaseCost})
				break
			}
		}
	}
	return out
}

func unityArea(k Kind) string { return strings.ToUpper(k.Area[:1]) + k.Area[1:] }

// unityFiles mirror X as Unity's glTF importers (glTFast, UnityGLTF) do. A NavMeshLink's costModifier is the link's cost multiplier, which Unity multiplies by the link's length in place of its area's cost; the area, Jump (Unity's built-in) or a claimed Drop, Vault or Climb, lets an agent's area mask leave a kind out. Width 0 makes each a point link.
func unityFiles(set *scenelighting.NavLinkSet, opt Options) ([]File, error) {
	doc := unityDoc{Level: opt.Stem, Axes: "Unity, left-handed Y up, metres: glTF X mirrored (glTFast, UnityGLTF)", Areas: areas(set, unityArea), Links: []unityLink{}}
	for _, l := range set.Links {
		doc.Links = append(doc.Links, unityLink{
			Name: Name(l), Type: string(l.Type), Area: unityArea(KindOf(l.Type)),
			Start: round3([3]float64{-l.Start[0], l.Start[1], l.Start[2]}), End: round3([3]float64{-l.End[0], l.End[1], l.End[2]}),
			Bidirectional: l.Bidirectional, CostModifier: round6(l.CostMultiplier),
		})
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	jsonName := opt.Stem + ".navlinks.unity.json"
	script := strings.NewReplacer("__LEVEL__", opt.Stem, "__JSON__", jsonName, "__CLASS__", "NavLinks_"+safeName(opt.Stem)).Replace(unityScript)
	return []File{{Name: jsonName, Data: data}, {Name: opt.Stem + ".navlinks.unity.cs", Data: []byte(script)}}, nil
}

// unrealLink is one NavLinkProxy: Location is the actor's position, the link's start, and its point link runs from Left, the actor's origin, to Right, relative to it, in centimetres. Cost is the link's own cost multiplier, for a game that costs links itself; Unreal uses its area's cost.
type unrealLink struct {
	Name          string     `json:"name"`
	Type          string     `json:"type"`
	Area          string     `json:"area"`
	Location      [3]float64 `json:"location"`
	Right         [3]float64 `json:"right"`
	Bidirectional bool       `json:"bidirectional"`
	SnapRadius    float64    `json:"snapRadius"`
	Cost          float64    `json:"cost"`
}

type unrealDoc struct {
	Level  string       `json:"level"`
	Axes   string       `json:"axes"`
	Folder string       `json:"folder"`
	Assets string       `json:"assets"`
	Tag    string       `json:"tag"`
	Areas  []engineArea `json:"areas"`
	Links  []unrealLink `json:"links"`
}

func unrealArea(k Kind) string { return k.Area }

// unrealFiles swap Y and Z and scale to centimetres as Unreal's glTF importer does. Each link becomes a NavLinkProxy whose one point link goes from the actor at the start to the end, both ways or left to right; Unreal costs a link by its NavArea's DefaultCost times its length, so each kind's area costs the kind's BaseCost.
func unrealFiles(set *scenelighting.NavLinkSet, opt Options) ([]File, error) {
	doc := unrealDoc{
		Level: opt.Stem, Axes: "Unreal, left-handed Z up, centimetres: glTF Y and Z swapped (Unreal's glTF importer)",
		Folder: "Kiln/" + safeName(opt.Stem) + "_navlinks", Assets: "/Game/Kiln/NavAreas", Tag: "kiln_navlinks_" + safeName(opt.Stem),
		Areas: areas(set, unrealArea), Links: []unrealLink{},
	}
	ue := func(v [3]float64) [3]float64 { return [3]float64{v[0] * 100, v[2] * 100, v[1] * 100} }
	for _, l := range set.Links {
		s, e := ue(l.Start), ue(l.End)
		doc.Links = append(doc.Links, unrealLink{
			Name: Name(l), Type: string(l.Type), Area: KindOf(l.Type).Area,
			Location: round3(s), Right: round3([3]float64{e[0] - s[0], e[1] - s[1], e[2] - s[2]}),
			Bidirectional: l.Bidirectional, SnapRadius: round6(opt.SnapRadius * 100), Cost: round6(l.CostMultiplier),
		})
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	jsonName := opt.Stem + ".navlinks.unreal.json"
	script := strings.NewReplacer("__LEVEL__", opt.Stem, "__JSON__", jsonName).Replace(unrealScript)
	return []File{{Name: jsonName, Data: data}, {Name: opt.Stem + ".navlinks.unreal.py", Data: []byte(script)}}, nil
}

// unityScript finds its own folder through CallerFilePath, as the other Kiln Unity scripts do, and adds a NavMeshLink (AI Navigation package, https://docs.unity3d.com/Packages/com.unity.ai.navigation@2.0/manual/NavMeshLink.html) to one GameObject per link, grouped by type under <level>_navlinks. It sets the component's properties by name, so it compiles without the package and works with costModifier as an int (1.x) or a float (2.x). The areas go into ProjectSettings/NavMeshAreas.asset with their costs, Jump as Unity's built-in area.
const unityScript = `#if UNITY_EDITOR
// Adds the Kiln off-mesh links of __LEVEL__ from __JSON__ beside this file as NavMeshLink components: Tools > Kiln > Add NavMesh Links > __LEVEL__.
// Needs the AI Navigation package. The positions assume the level model was imported with a glTF importer that mirrors X (glTFast, UnityGLTF). The file must sit under Assets.
using System;
using System.IO;
using System.Reflection;
using System.Runtime.CompilerServices;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;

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
        public class Link
        {
            public string name;
            public string type;
            public string area;
            public float[] start;
            public float[] end;
            public bool bidirectional;
            public float costModifier;
            public float width;
        }

        [Serializable]
        public class Data
        {
            public string level;
            public Area[] areas;
            public Link[] links;
        }

        [MenuItem("Tools/Kiln/Add NavMesh Links/__LEVEL__")]
        static void Add()
        {
            Type linkType = Type.GetType("Unity.AI.Navigation.NavMeshLink, Unity.AI.Navigation");
            if (linkType == null)
            {
                throw new InvalidOperationException("Kiln navlinks: install the AI Navigation package (com.unity.ai.navigation) for NavMeshLink");
            }
            Data data = JsonUtility.FromJson<Data>(File.ReadAllText(Path.Combine(Folder(), "__JSON__")));
            var slots = new System.Collections.Generic.Dictionary<string, int>();
            foreach (Area a in data.areas)
            {
                slots[a.name] = SetArea(a.name, a.cost);
            }
            GameObject old = GameObject.Find(data.level + "_navlinks");
            if (old != null)
            {
                Undo.DestroyObjectImmediate(old);
            }
            var root = new GameObject(data.level + "_navlinks");
            Undo.RegisterCreatedObjectUndo(root, "Add Kiln navmesh links");
            foreach (Link l in data.links)
            {
                Transform parent = root.transform.Find(l.type);
                if (parent == null)
                {
                    parent = new GameObject(l.type).transform;
                    parent.SetParent(root.transform, false);
                }
                var go = new GameObject(l.name);
                go.transform.SetParent(parent, false);
                Component c = go.AddComponent(linkType);
                Set(c, "startPoint", new Vector3(l.start[0], l.start[1], l.start[2]));
                Set(c, "endPoint", new Vector3(l.end[0], l.end[1], l.end[2]));
                Set(c, "width", l.width);
                Set(c, "bidirectional", l.bidirectional);
                Set(c, "costModifier", l.costModifier);
                Set(c, "area", slots[l.area]);
                Set(c, "autoUpdate", false);
            }
            Selection.activeGameObject = root;
            EditorSceneManager.MarkSceneDirty(root.scene);
            Debug.Log("Kiln navlinks: added " + data.links.Length + " NavMesh links");
        }

        // Set assigns a NavMeshLink property by name, converting the value to the property's type, such as costModifier's int in AI Navigation 1.x.
        static void Set(Component c, string name, object value)
        {
            PropertyInfo p = c.GetType().GetProperty(name);
            if (p == null || !p.CanWrite)
            {
                Debug.LogWarning("Kiln navlinks: NavMeshLink has no settable " + name);
                return;
            }
            if (p.PropertyType != value.GetType())
            {
                value = p.PropertyType == typeof(int) ? Mathf.RoundToInt(Convert.ToSingle(value)) : Convert.ChangeType(value, p.PropertyType);
            }
            p.SetValue(c, value);
        }

        // SetArea finds the navigation area of the name, or claims the first unnamed user slot for it, and sets its cost.
        static int SetArea(string name, float cost)
        {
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
                throw new InvalidOperationException("Kiln navlinks: no free navigation area for " + name);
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

// unrealScript makes one Blueprint subclass of NavArea per kind under the JSON's assets path with the kind's DefaultCost, removes the actors an earlier run tagged, and spawns a NavLinkProxy per link through EditorActorSubsystem.spawn_actor_from_class (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/EditorActorSubsystem), replacing its default point link with the link's (FNavigationLink: left, right, direction, snap_radius, area_class).
const unrealScript = `"""Place the Kiln off-mesh links of __LEVEL__ in the open Unreal Engine 5 level as NavLinkProxy actors.

Run with Tools > Execute Python Script, with this file beside __JSON__, in a level with a NavMeshBoundsVolume.
Each link becomes a NavLinkProxy at its start whose point link reaches its end, both ways or left to right, in its kind's NavArea Blueprint (NavArea_Kiln_jump, _drop, _vault, _climb) whose Default Cost is the kind's. Every actor is labelled after its link, tagged kiln, the level's tag and its type, and filed in a World Outliner folder per type; running the script again replaces them.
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


CLASSES = {a["name"]: area_class(a) for a in DATA["areas"]}
for actor in ACTORS.get_all_level_actors():
    if unreal.Name(DATA["tag"]) in actor.tags:
        ACTORS.destroy_actor(actor)
for l in DATA["links"]:
    actor = ACTORS.spawn_actor_from_class(unreal.NavLinkProxy, unreal.Vector(*l["location"]), unreal.Rotator(roll=0.0, pitch=0.0, yaw=0.0))
    link = unreal.NavigationLink()
    link.set_editor_property("left", unreal.Vector(0.0, 0.0, 0.0))
    link.set_editor_property("right", unreal.Vector(*l["right"]))
    link.set_editor_property("direction", unreal.NavLinkDirection.BOTH_WAYS if l["bidirectional"] else unreal.NavLinkDirection.LEFT_TO_RIGHT)
    link.set_editor_property("snap_radius", l["snapRadius"])
    link.set_editor_property("area_class", CLASSES[l["area"]])
    actor.set_editor_property("point_links", [link])
    actor.set_actor_label(l["name"])
    actor.set_folder_path(DATA["folder"] + "/" + l["type"])
    actor.set_editor_property("tags", [unreal.Name("kiln"), unreal.Name(DATA["tag"]), unreal.Name(l["type"])])
unreal.log("Kiln navlinks: placed %d NavLinkProxy actors" % len(DATA["links"]))
`
