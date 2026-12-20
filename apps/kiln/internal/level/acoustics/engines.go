package acoustics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Engines are the engines EngineFiles writes for, in order.
var Engines = []string{"steamaudio", "wwise", "godot", "unity", "unreal"}

// File is one output file, named relative to the output directory.
type File struct {
	Name string
	Data []byte
}

// MeshFile and DebugFile name the acoustic mesh and the debug model `kiln acoustics` always writes for stem.
func MeshFile(stem string) string  { return stem + ".acoustics.glb" }
func DebugFile(stem string) string { return stem + ".acoustics-debug.glb" }

// EngineFiles returns the files that carry lv into engine, named after stem.
func EngineFiles(lv *Level, stem, engine string) ([]File, error) {
	switch engine {
	case "steamaudio":
		return steamAudioFiles(lv, stem)
	case "wwise":
		return wwiseFiles(lv, stem)
	case "godot":
		return godotFiles(lv, stem), nil
	case "unity":
		return unityFiles(lv, stem)
	case "unreal":
		return unrealFiles(lv, stem)
	}
	return nil, fmt.Errorf("acoustics: unknown engine %q, want %s", engine, strings.Join(Engines, ", "))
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

func clamp(v, lo, hi float64) float64 { return math.Min(math.Max(v, lo), hi) }

// reverbParams are the I3DL2-style parameters Unity's AudioReverbZone and Unreal's ReverbEffect share, read from a room's mid-band RT60, its high-to-mid RT60 ratio and its geometry: the first reflection after the shortest crossing of the room, the late reverberation after the mean free path 4V/S.
type reverbParams struct {
	DecayTime        float64 `json:"decayTime"`
	DecayHFRatio     float64 `json:"decayHFRatio"`
	ReflectionsDelay float64 `json:"reflectionsDelay"`
	LateDelay        float64 `json:"lateDelay"`
}

func roomReverb(r *Room) reverbParams {
	p := reverbParams{DecayTime: clamp(r.RT60[1], 0.1, 20), DecayHFRatio: 1}
	if r.RT60[1] > 0 {
		p.DecayHFRatio = clamp(r.RT60[2]/r.RT60[1], 0.1, 2)
	}
	_, h := boxCenterHalf(r)
	size := [3]float64{2 * h[0], 2 * h[1], 2 * h[2]}
	p.ReflectionsDelay = clamp(math.Min(size[0], math.Min(size[1], size[2]))/SpeedOfSound, 0, 0.3)
	if s := r.SurfaceArea + r.OpenArea; s > 0 {
		p.LateDelay = clamp(4*r.Volume/s/SpeedOfSound, 0, 0.1)
	}
	p.DecayTime, p.DecayHFRatio, p.ReflectionsDelay, p.LateDelay = round6(p.DecayTime), round6(p.DecayHFRatio), round6(p.ReflectionsDelay), round6(p.LateDelay)
	return p
}

// irFile is the room's impulse response file, or "" without one.
func irFile(r *Room) string {
	if r.IR == nil {
		return ""
	}
	return r.IR.File
}

func boxCenterHalf(r *Room) ([3]float64, [3]float64) {
	var c, h [3]float64
	for k := range 3 {
		c[k] = (r.Bounds.Min[k] + r.Bounds.Max[k]) / 2
		h[k] = (r.Bounds.Max[k] - r.Bounds.Min[k]) / 2
	}
	return c, h
}

// ---- Steam Audio ----

type steamMaterial struct {
	Name                 string  `json:"name"`
	LowFreqAbsorption    float64 `json:"lowFreqAbsorption"`
	MidFreqAbsorption    float64 `json:"midFreqAbsorption"`
	HighFreqAbsorption   float64 `json:"highFreqAbsorption"`
	Scattering           float64 `json:"scattering"`
	LowFreqTransmission  float64 `json:"lowFreqTransmission"`
	MidFreqTransmission  float64 `json:"midFreqTransmission"`
	HighFreqTransmission float64 `json:"highFreqTransmission"`
	Triangles            int     `json:"triangles"`
}

type steamDoc struct {
	Level     string          `json:"level"`
	Axes      string          `json:"axes"`
	Mesh      string          `json:"mesh"`
	OBJ       string          `json:"obj"`
	Source    string          `json:"source"`
	Materials []steamMaterial `json:"materials"`
}

// steamAudioFiles are the acoustic mesh as OBJ, one group and material per preset, and the presets under the field names of Steam Audio's material assets (Unity's SteamAudioMaterial, Unreal's SteamAudioMaterial in upper camel case), so each mesh material is matched to its Steam Audio material by name.
func steamAudioFiles(lv *Level, stem string) ([]File, error) {
	doc := steamDoc{
		Level: stem, Axes: "glTF: right-handed, Y up, metres", Mesh: MeshFile(stem), OBJ: stem + ".steamaudio.obj",
		Source:    "Steam Audio's built-in materials (ValveSoftware/steam-audio, Unity plugin Resources/Materials)",
		Materials: []steamMaterial{},
	}
	counts := make([]int, len(lv.Presets))
	if lv.Mesh != nil {
		for _, m := range lv.Mesh.TriMaterial {
			counts[m]++
		}
	}
	for i, p := range lv.Presets {
		doc.Materials = append(doc.Materials, steamMaterial{
			Name: p.Name, LowFreqAbsorption: p.Absorption[0], MidFreqAbsorption: p.Absorption[1], HighFreqAbsorption: p.Absorption[2],
			Scattering: p.Scattering, LowFreqTransmission: p.Transmission[0], MidFreqTransmission: p.Transmission[1], HighFreqTransmission: p.Transmission[2],
			Triangles: counts[i],
		})
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	obj, mtl := steamOBJ(lv, stem)
	return []File{
		{Name: stem + ".steamaudio.json", Data: data},
		{Name: doc.OBJ, Data: obj},
		{Name: stem + ".steamaudio.mtl", Data: mtl},
	}, nil
}

func steamOBJ(lv *Level, stem string) ([]byte, []byte) {
	var o, m strings.Builder
	fmt.Fprintf(&o, "# Kiln acoustic mesh of %s: one group per Steam Audio material\nmtllib %s.steamaudio.mtl\n", stem, stem)
	mesh := lv.Mesh
	if mesh != nil {
		for _, p := range mesh.Positions {
			fmt.Fprintf(&o, "v %s %s %s\n", fnum(p[0]), fnum(p[1]), fnum(p[2]))
		}
	}
	for pi, p := range lv.Presets {
		r, g, b := presetColor(p)
		fmt.Fprintf(&m, "newmtl %s\nKd %s %s %s\n\n", p.Name, fnum(r), fnum(g), fnum(b))
		if mesh == nil {
			continue
		}
		fmt.Fprintf(&o, "g %s\nusemtl %s\n", p.Name, p.Name)
		for ti, tm := range mesh.TriMaterial {
			if tm != pi {
				continue
			}
			i := mesh.Indices[3*ti : 3*ti+3]
			fmt.Fprintf(&o, "f %d %d %d\n", i[0]+1, i[1]+1, i[2]+1)
		}
	}
	return []byte(o.String()), []byte(m.String())
}

// presetColor shades a preset from white (reflective) to dark (absorbent) by its mean absorption.
func presetColor(p Preset) (float64, float64, float64) {
	a := (p.Absorption[0] + p.Absorption[1] + p.Absorption[2]) / 3
	v := 0.95 - 0.8*a
	return v, v * 0.95, v * 0.85
}

// ---- Wwise Spatial Audio ----

type wwiseRoom struct {
	Name             string     `json:"name"`
	Center           [3]float64 `json:"center"`
	Extent           [3]float64 `json:"extent"`
	AuxBus           string     `json:"auxBus"`
	DecayTime        float64    `json:"decayTime"`
	HFRatio          float64    `json:"hfRatio"`
	ReverbLevel      float64    `json:"reverbLevel"`
	TransmissionLoss float64    `json:"transmissionLoss"`
	RT60             Bands      `json:"rt60"`
	Volume           float64    `json:"volume"`
	// ImpulseResponse is the room's -ir WAV, relative to this file, to import as the impulse response of a Wwise Convolution Reverb on the room's aux bus.
	ImpulseResponse string `json:"impulseResponse,omitempty"`
}

type wwisePortal struct {
	Name   string     `json:"name"`
	Center [3]float64 `json:"center"`
	// Front is the axis through the portal, pointing into FrontRoom.
	Front     [3]float64 `json:"front"`
	Up        [3]float64 `json:"up"`
	Extent    [3]float64 `json:"extent"`
	FrontRoom string     `json:"frontRoom"`
	BackRoom  string     `json:"backRoom"`
}

type wwiseDoc struct {
	Level   string        `json:"level"`
	Axes    string        `json:"axes"`
	AuxBus  []wwiseAux    `json:"auxBusses"`
	Rooms   []wwiseRoom   `json:"rooms"`
	Portals []wwisePortal `json:"portals"`
}

type wwiseAux struct {
	Name string `json:"name"`
	// MaxRT60 is the longest mid-band RT60 the bus is suggested for, 0 for no limit.
	MaxRT60 float64 `json:"maxRT60"`
}

// wwiseAuxBusses are the reverb aux busses suggested by mid-band RT60; Kiln names them, the Wwise project has to create them.
var wwiseAuxBusses = []wwiseAux{
	{Name: "Kiln_Reverb_Small", MaxRT60: 0.5},
	{Name: "Kiln_Reverb_Medium", MaxRT60: 1.2},
	{Name: "Kiln_Reverb_Large", MaxRT60: 2.5},
	{Name: "Kiln_Reverb_Hall", MaxRT60: 0},
}

func wwiseAuxFor(rt float64) string {
	for _, a := range wwiseAuxBusses {
		if a.MaxRT60 == 0 || rt <= a.MaxRT60 {
			return a.Name
		}
	}
	return wwiseAuxBusses[len(wwiseAuxBusses)-1].Name
}

// wwiseFiles describe an AkRoom per room and an AkPortal per doorway, in glTF axes because Wwise has none of its own: the Unity or Unreal integration places them in the engine's.
func wwiseFiles(lv *Level, stem string) ([]File, error) {
	doc := wwiseDoc{Level: stem, Axes: "glTF: right-handed, Y up, metres", AuxBus: wwiseAuxBusses, Rooms: []wwiseRoom{}, Portals: []wwisePortal{}}
	for i := range lv.Rooms {
		r := &lv.Rooms[i]
		c, h := boxCenterHalf(r)
		p := roomReverb(r)
		doc.Rooms = append(doc.Rooms, wwiseRoom{
			Name: r.Name, Center: round3v(c), Extent: round3v(h), AuxBus: wwiseAuxFor(r.RT60[1]),
			DecayTime: p.DecayTime, HFRatio: p.DecayHFRatio, ReverbLevel: 1,
			TransmissionLoss: round6(clamp(1-r.Transmission[1], 0, 1)), RT60: r.RT60, Volume: r.Volume, ImpulseResponse: irFile(r),
		})
	}
	for _, p := range lv.Portals {
		doc.Portals = append(doc.Portals, wwisePortal{
			Name: p.Name, Center: p.Center, Front: p.Normal, Up: p.Up,
			Extent:    round3v([3]float64{p.Width / 2, p.Height / 2, p.Depth / 2}),
			FrontRoom: lv.Rooms[p.RoomB].Name, BackRoom: lv.Rooms[p.RoomA].Name,
		})
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	return []File{{Name: stem + ".wwise.json", Data: data}}, nil
}

// ---- Godot ----

// godotCombDelay is the mean of the eight Freeverb comb filter delays Godot's reverb runs (servers/audio/effects/reverb_filter.cpp), in seconds; its comb feedback is 0.7 + 0.28 * room_size.
const godotCombDelay = (0.025306122448979593 + 0.026938775510204082 + 0.028956916099773241 + 0.03074829931972789 + 0.032244897959183672 + 0.03380952380952381 + 0.035306122448979592 + 0.036666666666666667) / 8

// godotRoomSize is the room_size whose comb feedback g decays by 60 dB in rt seconds, 10^(-3·delay/rt) = g, clamped to Godot's range, which spans about 0.6 to 10.7 seconds.
func godotRoomSize(rt float64) float64 {
	if rt <= 0 {
		return 0
	}
	g := math.Pow(10, -3*godotCombDelay/rt)
	return round6(clamp((g-0.7)/0.28, 0, 1))
}

// godotDamping follows Godot's reverb, whose damping raises the comb filters' low-pass corner from 2.5 to 10 kHz: a room that keeps its highs as long as its mids gets 1, one that loses them faster less.
func godotDamping(r *Room) float64 {
	if r.RT60[1] <= 0 {
		return 0.5
	}
	return round6(clamp(r.RT60[2]/r.RT60[1], 0, 1))
}

func godotFiles(lv *Level, stem string) []File {
	var s, b strings.Builder
	s.WriteString("[gd_scene format=3]\n")
	b.WriteString("[gd_resource type=\"AudioBusLayout\" format=3]\n")
	for i := range lv.Rooms {
		r := &lv.Rooms[i]
		_, h := boxCenterHalf(r)
		fmt.Fprintf(&s, "\n[sub_resource type=\"BoxShape3D\" id=\"BoxShape3D_%s\"]\nsize = Vector3(%s, %s, %s)\n", safeName(r.Name), fnum(2*h[0]), fnum(2*h[1]), fnum(2*h[2]))
		p := roomReverb(r)
		fmt.Fprintf(&b, "\n[sub_resource type=\"AudioEffectReverb\" id=\"AudioEffectReverb_%s\"]\nresource_name = %q\npredelay_msec = %s\nroom_size = %s\ndamping = %s\ndry = 0.0\nwet = 1.0\n",
			safeName(r.Name), r.Name, fnum(clamp(p.LateDelay*1000, 20, 500)), fnum(godotRoomSize(r.RT60[1])), fnum(godotDamping(r)))
	}
	fmt.Fprintf(&s, "\n[node name=%q type=\"Node3D\"]\n", safeName(stem)+"_acoustics")
	b.WriteString("\n[resource]\n")
	for i := range lv.Rooms {
		r := &lv.Rooms[i]
		c, _ := boxCenterHalf(r)
		bus := "Kiln_" + safeName(stem) + "_" + safeName(r.Name)
		fmt.Fprintf(&s, "\n[node name=%q type=\"Area3D\" parent=\".\"]\n", safeName(r.Name))
		fmt.Fprintf(&s, "transform = Transform3D(1, 0, 0, 0, 1, 0, 0, 0, 1, %s, %s, %s)\n", fnum(c[0]), fnum(c[1]), fnum(c[2]))
		fmt.Fprintf(&s, "reverb_bus_enabled = true\nreverb_bus_name = &%q\nreverb_bus_amount = 1.0\n", bus)
		fmt.Fprintf(&s, "metadata/kiln_rt60 = [%s, %s, %s]\nmetadata/kiln_volume = %s\n", fnum(r.RT60[0]), fnum(r.RT60[1]), fnum(r.RT60[2]), fnum(r.Volume))
		if f := irFile(r); f != "" {
			// Godot has no convolution reverb, so the impulse response is only noted for one added to the room's bus.
			fmt.Fprintf(&s, "metadata/kiln_impulse_response = %q\n", f)
		}
		fmt.Fprintf(&s, "\n[node name=\"CollisionShape3D\" type=\"CollisionShape3D\" parent=%q]\nshape = SubResource(\"BoxShape3D_%s\")\n", safeName(r.Name), safeName(r.Name))
		n := i + 1
		fmt.Fprintf(&b, "bus/%d/name = &%q\nbus/%d/solo = false\nbus/%d/mute = false\nbus/%d/bypass_fx = false\nbus/%d/volume_db = 0.0\nbus/%d/send = &\"Master\"\nbus/%d/effect/0/effect = SubResource(\"AudioEffectReverb_%s\")\nbus/%d/effect/0/enabled = true\n",
			n, bus, n, n, n, n, n, n, safeName(r.Name), n)
	}
	return []File{
		{Name: stem + ".acoustics.tscn", Data: []byte(s.String())},
		{Name: stem + ".acoustics_bus_layout.tres", Data: []byte(b.String())},
	}
}

// ---- Unity ----

type unityZone struct {
	Name     string     `json:"name"`
	Position [3]float64 `json:"position"`
	// MinDistance is the radius of full reverb, half the box's shortest horizontal side; MaxDistance where it fades out, half the box's diagonal.
	MinDistance float64 `json:"minDistance"`
	MaxDistance float64 `json:"maxDistance"`
	reverbParams
	RT60 Bands `json:"rt60"`
	// ImpulseResponse is the room's -ir WAV, relative to this file, for a convolution reverb plugin: AudioReverbZone takes none.
	ImpulseResponse string `json:"impulseResponse,omitempty"`
}

type unityDoc struct {
	Level string      `json:"level"`
	Axes  string      `json:"axes"`
	Zones []unityZone `json:"zones"`
}

// unityFiles mirror X as Unity's glTF importers (glTFast, UnityGLTF) do. Unity's AudioReverbZone is a sphere, so each room's box becomes the sphere inside it, at full reverb, and the sphere around it, where the reverb has faded.
func unityFiles(lv *Level, stem string) ([]File, error) {
	doc := unityDoc{Level: stem, Axes: "Unity, left-handed Y up, metres: glTF X mirrored (glTFast, UnityGLTF)", Zones: []unityZone{}}
	for i := range lv.Rooms {
		r := &lv.Rooms[i]
		c, h := boxCenterHalf(r)
		doc.Zones = append(doc.Zones, unityZone{
			Name: r.Name, Position: round3v([3]float64{-c[0], c[1], c[2]}),
			MinDistance:  round6(math.Min(h[0], h[2])),
			MaxDistance:  round6(math.Sqrt(h[0]*h[0] + h[1]*h[1] + h[2]*h[2])),
			reverbParams: roomReverb(r), RT60: r.RT60, ImpulseResponse: irFile(r),
		})
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	jsonName := stem + ".acoustics.unity.json"
	script := strings.NewReplacer("__LEVEL__", stem, "__JSON__", jsonName, "__CLASS__", "AcousticZones_"+safeName(stem)).Replace(unityScript)
	return []File{{Name: jsonName, Data: data}, {Name: stem + ".acoustics.unity.cs", Data: []byte(script)}}, nil
}

// unityScript finds its own folder through CallerFilePath, as the other Kiln Unity scripts do, and adds an AudioReverbZone (https://docs.unity3d.com/ScriptReference/AudioReverbZone.html) per room with the User preset and the room's decay, high-frequency ratio and delays.
const unityScript = `#if UNITY_EDITOR
// Adds the Kiln reverb zones of __LEVEL__ from __JSON__ beside this file: Tools > Kiln > Add Reverb Zones > __LEVEL__.
// Positions assume the level model was imported with a glTF importer that mirrors X (glTFast, UnityGLTF). The file must sit under Assets.
// AudioReverbZone has no impulse response input: a zone's impulseResponse in __JSON__, written by kiln acoustics -ir, is for a convolution reverb plugin.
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
        public class Zone
        {
            public string name;
            public float[] position;
            public float minDistance;
            public float maxDistance;
            public float decayTime;
            public float decayHFRatio;
            public float reflectionsDelay;
            public float lateDelay;
        }

        [Serializable]
        public class Data
        {
            public string level;
            public Zone[] zones;
        }

        [MenuItem("Tools/Kiln/Add Reverb Zones/__LEVEL__")]
        static void Add()
        {
            Data data = JsonUtility.FromJson<Data>(File.ReadAllText(Path.Combine(Folder(), "__JSON__")));
            var root = new GameObject(data.level + "_acoustics");
            Undo.RegisterCreatedObjectUndo(root, "Add Kiln reverb zones");
            foreach (Zone z in data.zones)
            {
                var go = new GameObject(z.name);
                go.transform.SetParent(root.transform, false);
                go.transform.localPosition = new Vector3(z.position[0], z.position[1], z.position[2]);
                var zone = go.AddComponent<AudioReverbZone>();
                zone.reverbPreset = AudioReverbPreset.User;
                zone.minDistance = z.minDistance;
                zone.maxDistance = Mathf.Max(z.maxDistance, z.minDistance);
                zone.decayTime = z.decayTime;
                zone.decayHFRatio = z.decayHFRatio;
                zone.reflectionsDelay = z.reflectionsDelay;
                zone.reverbDelay = z.lateDelay;
            }
            Selection.activeGameObject = root;
            EditorSceneManager.MarkSceneDirty(root.scene);
            Debug.Log("Kiln acoustics: added " + data.zones.Length + " reverb zones");
        }

        static string Folder([CallerFilePath] string source = "")
        {
            return Path.GetDirectoryName(source);
        }
    }
}
#endif
`

// ---- Unreal ----

type unrealVolume struct {
	Name     string     `json:"name"`
	Location [3]float64 `json:"location"`
	// Extent is the half size in centimetres.
	Extent [3]float64 `json:"extent"`
	reverbParams
	RT60 Bands `json:"rt60"`
	// ImpulseResponse is the room's -ir WAV, relative to this file, which the script imports as a sound wave to make the Impulse Response of a Convolution Reverb submix effect from.
	ImpulseResponse string `json:"impulseResponse,omitempty"`
}

type unrealDoc struct {
	Level   string         `json:"level"`
	Axes    string         `json:"axes"`
	Folder  string         `json:"folder"`
	Assets  string         `json:"assets"`
	Volumes []unrealVolume `json:"volumes"`
}

// unrealFiles swap Y and Z and scale to centimetres as Unreal's glTF importer does.
func unrealFiles(lv *Level, stem string) ([]File, error) {
	doc := unrealDoc{
		Level: stem, Axes: "Unreal, left-handed Z up, centimetres: glTF Y and Z swapped (Unreal's glTF importer)",
		Folder: "Kiln/" + safeName(stem) + "_acoustics", Assets: "/Game/Kiln/Acoustics/" + safeName(stem), Volumes: []unrealVolume{},
	}
	for i := range lv.Rooms {
		r := &lv.Rooms[i]
		c, h := boxCenterHalf(r)
		doc.Volumes = append(doc.Volumes, unrealVolume{
			Name:         safeName(stem) + "_" + safeName(r.Name),
			Location:     round3v([3]float64{c[0] * 100, c[2] * 100, c[1] * 100}),
			Extent:       round3v([3]float64{h[0] * 100, h[2] * 100, h[1] * 100}),
			reverbParams: roomReverb(r), RT60: r.RT60, ImpulseResponse: irFile(r),
		})
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	jsonName := stem + ".acoustics.unreal.json"
	script := strings.NewReplacer("__LEVEL__", stem, "__JSON__", jsonName).Replace(unrealScript)
	return []File{{Name: jsonName, Data: data}, {Name: stem + ".acoustics.unreal.py", Data: []byte(script)}}, nil
}

// unrealScript makes one ReverbEffect asset per room and spawns an AudioVolume through EditorActorSubsystem.spawn_actor_from_class (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/EditorActorSubsystem) applying it. A volume class spawned that way gets the box volume factory's 200 cm cube brush, so the actor's scale is its extent over 100.
const unrealScript = `"""Place the Kiln reverb volumes of __LEVEL__ in the open Unreal Engine 5 level.

Run with Tools > Execute Python Script, with this file beside __JSON__.
Each room becomes a ReverbEffect asset with its decay time, high-frequency ratio and delays, and an AudioVolume box applying it, labelled after the room and filed in one World Outliner folder. Effects of the same names are updated rather than duplicated.
A room with an impulse response from kiln acoustics -ir also gets it imported as a sound wave named IR_<volume>, to make the Impulse Response asset of a Convolution Reverb submix effect from.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
with open(os.path.join(HERE, "__JSON__"), encoding="utf-8") as f:
    DATA = json.load(f)
ACTORS = unreal.get_editor_subsystem(unreal.EditorActorSubsystem)
TOOLS = unreal.AssetToolsHelpers.get_asset_tools()


def reverb_effect(v):
    name = "Reverb_" + v["name"]
    path = DATA["assets"] + "/" + name
    if unreal.EditorAssetLibrary.does_asset_exist(path):
        effect = unreal.EditorAssetLibrary.load_asset(path)
    else:
        effect = TOOLS.create_asset(name, DATA["assets"], unreal.ReverbEffect, unreal.ReverbEffectFactory())
    effect.set_editor_property("decay_time", v["decayTime"])
    effect.set_editor_property("decay_hf_ratio", v["decayHFRatio"])
    effect.set_editor_property("reflections_delay", v["reflectionsDelay"])
    effect.set_editor_property("late_delay", v["lateDelay"])
    unreal.EditorAssetLibrary.save_asset(path)
    return effect


def import_impulse_response(v):
    task = unreal.AssetImportTask()
    task.set_editor_property("filename", os.path.join(HERE, v["impulseResponse"]))
    task.set_editor_property("destination_path", DATA["assets"])
    task.set_editor_property("destination_name", "IR_" + v["name"])
    task.set_editor_property("automated", True)
    task.set_editor_property("replace_existing", True)
    task.set_editor_property("save", True)
    TOOLS.import_asset_tasks([task])


for v in DATA["volumes"]:
    if v.get("impulseResponse"):
        import_impulse_response(v)
    actor = ACTORS.spawn_actor_from_class(unreal.AudioVolume, unreal.Vector(*v["location"]))
    actor.set_actor_scale3d(unreal.Vector(*[max(e, 1.0) / 100.0 for e in v["extent"]]))
    settings = unreal.ReverbSettings()
    settings.set_editor_property("apply_reverb", True)
    settings.set_editor_property("reverb_effect", reverb_effect(v))
    actor.set_reverb_settings(settings)
    actor.set_actor_label(v["name"])
    actor.set_folder_path(DATA["folder"])
    actor.set_editor_property("tags", [unreal.Name("kiln"), unreal.Name("acoustics")])
unreal.log("Kiln acoustics: placed %d audio volumes" % len(DATA["volumes"]))
`
