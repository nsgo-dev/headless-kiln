package spawns

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Engines are the engines EngineFiles writes for, in order.
var Engines = []string{"unity", "unreal", "godot"}

// File is one sidecar file, named relative to the output model's directory.
type File struct {
	Name string
	Data []byte
}

// unrealCapsuleHalfHeight lifts a Player Start to stand on the floor: its capsule is 92 cm half-height (ANavigationObjectBase).
const unrealCapsuleHalfHeight = 92.0

// JSON encodes v indented, without HTML escaping and with a trailing newline.
func JSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// EngineFiles returns the sidecars of res for engine, named after the output model's stem: Godot <stem>.spawns.tscn, Unity <stem>.spawns.unity.json and its editor script <stem>.spawns.unity.cs, Unreal <stem>.spawns.unreal.json and its editor script <stem>.spawns.unreal.py.
func EngineFiles(res *Result, stem, engine string) ([]File, error) {
	switch engine {
	case "godot":
		return []File{{Name: stem + ".spawns.tscn", Data: godotScene(res, stem)}}, nil
	case "unity":
		return unityFiles(res, stem)
	case "unreal":
		return unrealFiles(res, stem)
	}
	return nil, fmt.Errorf("spawns: unknown engine %q, want %s", engine, strings.Join(Engines, ", "))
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

func fnum(v float64) string { return strconv.FormatFloat(round6(v), 'g', -1, 64) }

func degrees(rad float64) float64 { return round6(rad * 180 / math.Pi) }

// godotScene is a Godot 4 scene of Marker3D nodes with the glTF transforms (Godot shares glTF's axes), each in the groups kiln_<kind> and, for team markers, kiln_team_<n>, with kind, team and pickup kind as metadata.
func godotScene(res *Result, stem string) []byte {
	var b strings.Builder
	b.WriteString("[gd_scene format=3]\n\n")
	fmt.Fprintf(&b, "[node name=%q type=\"Node3D\"]\n", safeName(stem)+"_markers")
	for _, m := range res.Markers {
		groups := []string{strconv.Quote("kiln_" + string(m.Kind))}
		if m.Team >= 0 {
			groups = append(groups, strconv.Quote(fmt.Sprintf("kiln_team_%d", m.Team)))
		}
		fmt.Fprintf(&b, "\n[node name=%q type=\"Marker3D\" parent=\".\" groups=[%s]]\n", m.Name, strings.Join(groups, ", "))
		c, s := math.Cos(m.Yaw), math.Sin(m.Yaw)
		p := m.Position
		fmt.Fprintf(&b, "transform = Transform3D(%s, 0, %s, 0, 1, 0, %s, 0, %s, %s, %s, %s)\n", fnum(c), fnum(s), fnum(-s), fnum(c), fnum(p[0]), fnum(p[1]), fnum(p[2]))
		fmt.Fprintf(&b, "metadata/kind = %q\n", string(m.Kind))
		fmt.Fprintf(&b, "metadata/team = %d\n", m.Team)
		if m.PickupKind != "" {
			fmt.Fprintf(&b, "metadata/pickup_kind = %q\n", m.PickupKind)
		}
	}
	return []byte(b.String())
}

// engineMarker is a marker in an engine's axes and units, Yaw in degrees about the engine's up axis.
type engineMarker struct {
	Name       string     `json:"name"`
	Kind       Kind       `json:"kind"`
	Team       int        `json:"team"`
	Index      int        `json:"index"`
	Position   [3]float64 `json:"position"`
	Yaw        float64    `json:"yaw"`
	PickupKind string     `json:"pickupKind,omitempty"`
}

type engineFile struct {
	Level   string         `json:"level"`
	Axes    string         `json:"axes"`
	Folder  string         `json:"folder,omitempty"`
	Markers []engineMarker `json:"markers"`
}

// unityFiles mirror X as Unity's glTF importers (glTFast, UnityGLTF) do, so a forward of (sin yaw, cos yaw) in X and Z turns to a Unity yaw of -yaw.
func unityFiles(res *Result, stem string) ([]File, error) {
	doc := engineFile{Level: stem, Axes: "Unity, left-handed Y up, metres: glTF X mirrored (glTFast, UnityGLTF)"}
	for _, m := range res.Markers {
		doc.Markers = append(doc.Markers, engineMarker{Name: m.Name, Kind: m.Kind, Team: m.Team, Index: m.Index, Position: round3([3]float64{-m.Position[0], m.Position[1], m.Position[2]}), Yaw: degrees(-m.Yaw), PickupKind: m.PickupKind})
	}
	data, err := JSON(doc)
	if err != nil {
		return nil, err
	}
	jsonName := stem + ".spawns.unity.json"
	script := strings.NewReplacer("__LEVEL__", stem, "__JSON__", jsonName, "__CLASS__", "SpawnMarkers_"+safeName(stem)).Replace(unityScript)
	return []File{{Name: jsonName, Data: data}, {Name: stem + ".spawns.unity.cs", Data: []byte(script)}}, nil
}

// unrealFiles swap Y and Z and scale to centimetres as Unreal's glTF importer does; that turns a forward of (sin yaw, cos yaw) in X and Z to Unreal (sin yaw, cos yaw) in X and Y, a yaw of 90 degrees - yaw. Player Starts stand on the floor at their capsule's half height.
func unrealFiles(res *Result, stem string) ([]File, error) {
	doc := engineFile{Level: stem, Axes: "Unreal, left-handed Z up, centimetres: glTF Y and Z swapped (Unreal's glTF importer); Player Starts lifted by their capsule's 92 cm half height", Folder: "Kiln/" + safeName(stem) + "_markers"}
	for _, m := range res.Markers {
		p := [3]float64{m.Position[0] * 100, m.Position[2] * 100, m.Position[1] * 100}
		yaw := 0.0
		if m.Kind == KindSpawn || m.Kind == KindRespawn {
			p[2] += unrealCapsuleHalfHeight
			yaw = 90 - m.Yaw*180/math.Pi
		}
		doc.Markers = append(doc.Markers, engineMarker{Name: m.Name, Kind: m.Kind, Team: m.Team, Index: m.Index, Position: round3(p), Yaw: round6(yaw), PickupKind: m.PickupKind})
	}
	data, err := JSON(doc)
	if err != nil {
		return nil, err
	}
	jsonName := stem + ".spawns.unreal.json"
	script := strings.NewReplacer("__LEVEL__", stem, "__JSON__", jsonName).Replace(unrealScript)
	return []File{{Name: jsonName, Data: data}, {Name: stem + ".spawns.unreal.py", Data: []byte(script)}}, nil
}

// unityScript finds its own folder through CallerFilePath, as the `kiln export -level` script does, and makes one empty GameObject per marker under <level>_markers, grouped by kind and team. #if UNITY_EDITOR lets the file sit outside an Editor folder, beside the JSON it reads.
const unityScript = `#if UNITY_EDITOR
// Places the Kiln gameplay markers of __LEVEL__ in the open scene from __JSON__ beside this file: Tools > Kiln > Place Spawn Markers > __LEVEL__.
// The positions assume the level model was imported with a glTF importer that mirrors X (glTFast, UnityGLTF).
using System;
using System.IO;
using System.Runtime.CompilerServices;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;

namespace Kiln
{
    public static class __CLASS__
    {
        [Serializable]
        public class Marker
        {
            public string name;
            public string kind;
            public int team;
            public int index;
            public float[] position;
            public float yaw;
            public string pickupKind;
        }

        [Serializable]
        public class Markers
        {
            public string level;
            public Marker[] markers;
        }

        [MenuItem("Tools/Kiln/Place Spawn Markers/__LEVEL__")]
        static void Place()
        {
            Markers data = JsonUtility.FromJson<Markers>(File.ReadAllText(Path.Combine(Folder(), "__JSON__")));
            var root = new GameObject(data.level + "_markers");
            Undo.RegisterCreatedObjectUndo(root, "Place Kiln spawn markers");
            foreach (Marker m in data.markers)
            {
                Transform parent = Group(root.transform, m.kind + "s");
                if (m.team >= 0)
                {
                    parent = Group(parent, "team_" + m.team);
                }
                var go = new GameObject(m.name);
                go.transform.SetParent(parent, false);
                go.transform.localPosition = new Vector3(m.position[0], m.position[1], m.position[2]);
                go.transform.localRotation = Quaternion.Euler(0f, m.yaw, 0f);
            }
            Selection.activeGameObject = root;
            EditorSceneManager.MarkSceneDirty(root.scene);
            Debug.Log("Kiln spawns: placed " + data.markers.Length + " markers");
        }

        static Transform Group(Transform parent, string name)
        {
            Transform t = parent.Find(name);
            if (t == null)
            {
                t = new GameObject(name).transform;
                t.SetParent(parent, false);
            }
            return t;
        }

        static string Folder([CallerFilePath] string source = "")
        {
            return Path.GetDirectoryName(source);
        }
    }
}
#endif
`

// unrealScript spawns Player Start actors for spawns and respawns, their Player Start Tag naming the team, and Target Point actors for objectives and pickups, through EditorActorSubsystem.spawn_actor_from_class (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/EditorActorSubsystem), tagging every actor kiln, its kind, team and pickup kind and filing it in one World Outliner folder per kind.
const unrealScript = `"""Place the Kiln gameplay markers of __LEVEL__ in the open Unreal Engine 5 level.

Run with Tools > Execute Python Script, with this file beside __JSON__.
Spawns and respawns become Player Start actors whose Player Start Tag names the team (Team0, Team0Respawn), objectives and pickups Target Point actors; every actor is labelled after its socket, tagged kiln, its kind, team and pickup kind, and filed in a World Outliner folder per kind.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
with open(os.path.join(HERE, "__JSON__"), encoding="utf-8") as f:
    DATA = json.load(f)
ACTORS = unreal.get_editor_subsystem(unreal.EditorActorSubsystem)

for m in DATA["markers"]:
    player = m["kind"] in ("spawn", "respawn")
    actor = ACTORS.spawn_actor_from_class(
        unreal.PlayerStart if player else unreal.TargetPoint,
        unreal.Vector(*m["position"]),
        unreal.Rotator(roll=0.0, pitch=0.0, yaw=m["yaw"]),
    )
    actor.set_actor_label(m["name"])
    actor.set_folder_path(DATA["folder"] + "/" + m["kind"])
    tags = ["kiln", m["kind"]]
    if m["team"] >= 0:
        tags.append("team%d" % m["team"])
    if m.get("pickupKind"):
        tags.append(m["pickupKind"])
    actor.set_editor_property("tags", [unreal.Name(t) for t in tags])
    if player:
        actor.set_editor_property("player_start_tag", unreal.Name("Team%d%s" % (m["team"], "Respawn" if m["kind"] == "respawn" else "")))
unreal.log("Kiln spawns: placed %d markers" % len(DATA["markers"]))
`
