package authorbuild

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AnimBoundsExtrasKey is the extras key the animated culling bounds are written under, on the glTF scene (model space) and on each mesh node (node space).
const AnimBoundsExtrasKey = "kiln_bounds"

// AnimBoundsEngines are the engines AnimBoundsEngineFiles writes settings for.
var AnimBoundsEngines = []string{"godot", "unreal", "unity"}

// AnimBoundsOptions configures ComputeAnimBounds.
type AnimBoundsOptions struct {
	// Clips names the embedded clips to sample; empty samples every clip.
	Clips []string
	// FPS is the sample rate in frames per second (1-240); every key time is sampled as well.
	FPS int
	// Pad grows every animated box by this many metres on each side; bind-pose boxes stay exact.
	Pad float64
}

// AnimBox is an axis-aligned box.
type AnimBox struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// AnimBoundsExceed is how far an animated box reaches past the bind-pose box on each side, each component >= 0: Neg below the bind minimum, Pos above the bind maximum.
type AnimBoundsExceed struct {
	Neg [3]float64 `json:"neg"`
	Pos [3]float64 `json:"pos"`
}

// AnimBoundsClip is one sampled clip's box in model space.
type AnimBoundsClip struct {
	Name     string           `json:"name"`
	Duration float64          `json:"duration"`
	Samples  int              `json:"samples"`
	Bounds   AnimBox          `json:"bounds"`
	Exceed   AnimBoundsExceed `json:"exceed"`
}

// AnimBoundsMesh is one drawn node's boxes: Bind, Combined and Clips in the node's own space, Model the combined box in model space.
type AnimBoundsMesh struct {
	// Node is the glTF node index, -1 when the mesh is drawn on no glTF node.
	Node     int                `json:"node"`
	Name     string             `json:"name"`
	Bind     AnimBox            `json:"bind"`
	Combined AnimBox            `json:"combined"`
	Model    AnimBox            `json:"model"`
	Clips    map[string]AnimBox `json:"clips"`
}

// AnimBoundsReport holds the model-space boxes of every sampled clip and their union, and each mesh node's boxes.
type AnimBoundsReport struct {
	FPS      int              `json:"fps"`
	Pad      float64          `json:"pad"`
	Bind     AnimBox          `json:"bind"`
	Combined AnimBox          `json:"combined"`
	Exceed   AnimBoundsExceed `json:"exceed"`
	Clips    []AnimBoundsClip `json:"clips"`
	Meshes   []AnimBoundsMesh `json:"meshes"`
}

// animBoxAcc accumulates points into a box.
type animBoxAcc struct {
	box AnimBox
	ok  bool
}

func (a *animBoxAcc) Add(p [3]float64) {
	if !a.ok {
		a.box, a.ok = AnimBox{Min: p, Max: p}, true
		return
	}
	for k := range 3 {
		a.box.Min[k] = math.Min(a.box.Min[k], p[k])
		a.box.Max[k] = math.Max(a.box.Max[k], p[k])
	}
}

func (a *animBoxAcc) Union(b animBoxAcc) {
	if b.ok {
		a.Add(b.box.Min)
		a.Add(b.box.Max)
	}
}

// out is the box padded by pad and rounded outward to 1e-6, so it still holds every point it accumulated to float32 precision.
func (a animBoxAcc) out(pad float64) AnimBox {
	var b AnimBox
	for k := range 3 {
		b.Min[k] = animFloor6(a.box.Min[k] - pad)
		b.Max[k] = animCeil6(a.box.Max[k] + pad)
	}
	return b
}

// animFloor6 and animCeil6 round v down or up to 1e-6, snapping to the nearest 1e-6 when v is within float32 precision of it, so float32 data such as -0.1 stays -0.1.
func animFloor6(v float64) float64 {
	if r := authormeshchest.R6(v); math.Abs(r-v) <= animF32Eps(v) {
		return r
	}
	return mbfxNormalizeZero(math.Floor(v*1e6) / 1e6)
}

func animCeil6(v float64) float64 {
	if r := authormeshchest.R6(v); math.Abs(r-v) <= animF32Eps(v) {
		return r
	}
	return mbfxNormalizeZero(math.Ceil(v*1e6) / 1e6)
}

func animF32Eps(v float64) float64 { return 1.2e-7 * math.Max(1, math.Abs(v)) }

func animExceed(bind, anim AnimBox) AnimBoundsExceed {
	var e AnimBoundsExceed
	for k := range 3 {
		e.Neg[k] = mbfxNormalizeZero(math.Max(0, authormeshchest.R6(bind.Min[k]-anim.Min[k])))
		e.Pos[k] = mbfxNormalizeZero(math.Max(0, authormeshchest.R6(anim.Max[k]-bind.Max[k])))
	}
	return e
}

// animSampleTimes is every frame from 0 to duration at fps, the end and each key time, ascending and distinct.
func animSampleTimes(duration float64, fps int, keys []float64) []float64 {
	n := int(math.Round(duration * float64(fps)))
	times := make([]float64, 0, n+2+len(keys))
	for f := 0; f <= n; f++ {
		times = append(times, min(float64(f)/float64(fps), duration))
	}
	times = append(times, duration)
	times = append(times, keys...)
	slices.Sort(times)
	return slices.Compact(times)
}

// animBoundsMeshAcc gathers one drawn node's boxes while sampling.
type animBoundsMeshAcc struct {
	node     *scene3d.Node
	parts    []meshCachePart
	gltf     int
	name     string
	bind     animBoxAcc
	model    animBoxAcc
	combined animBoxAcc
	clip     animBoxAcc
	clips    map[string]AnimBox
}

// ComputeAnimBounds samples each chosen clip of b at o.FPS and at its key times, with skins and morph targets posed, and returns the boxes that hold every sampled vertex: per clip and combined in model space, and per mesh node in its node space. Bind-pose boxes come from the unposed mesh positions, which a glTF POSITION accessor's min and max describe. b is left at its rest pose.
func ComputeAnimBounds(b *scenemodel.Built, o AnimBoundsOptions) (AnimBoundsReport, error) {
	if b == nil {
		return AnimBoundsReport{}, errors.New("animbounds: nil built scene")
	}
	if o.FPS < 1 || o.FPS > 240 {
		return AnimBoundsReport{}, fmt.Errorf("animbounds: fps must be between 1 and 240, got %d", o.FPS)
	}
	if math.IsNaN(o.Pad) || math.IsInf(o.Pad, 0) || o.Pad < 0 {
		return AnimBoundsReport{}, fmt.Errorf("animbounds: pad must be finite and >= 0, got %v", o.Pad)
	}
	parts, total := meshCacheParts(b)
	if total == 0 {
		return AnimBoundsReport{}, errors.New("animbounds: model has no mesh vertices")
	}
	clips := slices.Clone(o.Clips)
	all := sceneclothproxy.ClipNames(b)
	if len(clips) == 0 {
		clips = all
	}
	if len(clips) == 0 {
		return AnimBoundsReport{}, errors.New("animbounds: model has no animation clips")
	}
	for i, c := range clips {
		j := animclipsel.Find(all, c)
		if j < 0 {
			return AnimBoundsReport{}, fmt.Errorf("animbounds: no clip %q (have %s)", c, strings.Join(all, ", "))
		}
		clips[i] = all[j]
	}

	// glTF node index of each scene node, for naming meshes and writing node extras.
	gltfIndex := map[*scene3d.Node]int{}
	gltfName := map[*scene3d.Node]string{}
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		m := b.Models[id]
		if m == nil || m.Doc == nil {
			continue
		}
		for i, n := range m.Nodes {
			if n != nil && i < len(m.Doc.Nodes) {
				if _, seen := gltfIndex[n]; !seen {
					gltfIndex[n], gltfName[n] = i, m.Doc.Nodes[i].Name
				}
			}
		}
	}
	var meshes []*animBoundsMeshAcc
	byNode := map[*scene3d.Node]*animBoundsMeshAcc{}
	for _, pt := range parts {
		m := byNode[pt.d.Node]
		if m == nil {
			m = &animBoundsMeshAcc{node: pt.d.Node, gltf: -1, name: pt.d.Object, clips: map[string]AnimBox{}}
			if i, ok := gltfIndex[pt.d.Node]; ok {
				m.gltf, m.name = i, gltfName[pt.d.Node]
				if m.name == "" {
					m.name = fmt.Sprintf("node%d", i)
				}
			}
			byNode[pt.d.Node] = m
			meshes = append(meshes, m)
		}
		m.parts = append(m.parts, pt)
	}

	rep := AnimBoundsReport{FPS: o.FPS, Pad: o.Pad, Clips: []AnimBoundsClip{}, Meshes: []AnimBoundsMesh{}}
	var bind, combined animBoxAcc
	for _, m := range meshes {
		world := m.node.WorldMatrix()
		for _, pt := range m.parts {
			for _, p := range pt.d.Parts[pt.pi].Mesh.Positions {
				q := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
				m.bind.Add(q)
				bind.Add(mat4Apply(world, q))
			}
		}
	}

	for _, name := range clips {
		poser, err := sceneclothproxy.NewClipPoser(b, name)
		if err != nil {
			return AnimBoundsReport{}, fmt.Errorf("animbounds: %w", err)
		}
		times := animSampleTimes(poser.Duration, o.FPS, poser.KeyTimes())
		var clipBox animBoxAcc
		for _, m := range meshes {
			m.clip = animBoxAcc{}
		}
		for _, t := range times {
			poser.Pose(t)
			for _, m := range meshes {
				world := m.node.WorldMatrix()
				for _, pt := range m.parts {
					pos, _ := meshCachePosed(pt, false)
					for _, q := range pos {
						m.clip.Add(q)
						w := mat4Apply(world, q)
						m.model.Add(w)
						clipBox.Add(w)
					}
				}
			}
		}
		poser.Restore()
		for _, m := range meshes {
			m.clips[name] = m.clip.out(o.Pad)
			m.combined.Union(m.clip)
		}
		combined.Union(clipBox)
		cb := clipBox.out(o.Pad)
		rep.Clips = append(rep.Clips, AnimBoundsClip{Name: name, Duration: authormeshchest.R6(poser.Duration), Samples: len(times), Bounds: cb})
	}

	rep.Bind = bind.out(0)
	rep.Combined = combined.out(o.Pad)
	rep.Exceed = animExceed(rep.Bind, rep.Combined)
	for i := range rep.Clips {
		rep.Clips[i].Exceed = animExceed(rep.Bind, rep.Clips[i].Bounds)
	}
	for _, m := range meshes {
		rep.Meshes = append(rep.Meshes, AnimBoundsMesh{
			Node: m.gltf, Name: m.name,
			Bind: m.bind.out(0), Combined: m.combined.out(o.Pad), Model: m.model.out(o.Pad),
			Clips: m.clips,
		})
	}
	return rep, nil
}

// animBoundsExtras is what the glTF extras hold under AnimBoundsExtrasKey.
type animBoundsExtras struct {
	Space    string             `json:"space"`
	FPS      int                `json:"fps"`
	Pad      float64            `json:"pad"`
	Bind     AnimBox            `json:"bind"`
	Combined AnimBox            `json:"combined"`
	Clips    map[string]AnimBox `json:"clips"`
}

// WriteAnimBoundsGLB returns glb with rep's boxes in extras under AnimBoundsExtrasKey: model space on the default glTF scene, node space on each mesh node. Other extras, accessors and the BIN chunk are kept as they are.
func WriteAnimBoundsGLB(glb []byte, rep AnimBoundsReport) ([]byte, error) {
	c, err := mbfxUnpackGLB(glb)
	if err != nil {
		return nil, fmt.Errorf("animbounds: %w", err)
	}
	set := func(key string, index int, v animBoundsExtras) error {
		var objs []map[string]json.RawMessage
		if raw, ok := c.doc[key]; ok && string(raw) != "null" {
			if err := json.Unmarshal(raw, &objs); err != nil {
				return fmt.Errorf("decode %s: %w", key, err)
			}
		}
		if index < 0 || index >= len(objs) {
			return nil
		}
		extras := map[string]json.RawMessage{}
		if raw, ok := objs[index]["extras"]; ok && string(raw) != "null" {
			if err := json.Unmarshal(raw, &extras); err != nil {
				return fmt.Errorf("%s[%d].extras is not an object, so %s cannot be added to it", key, index, AnimBoundsExtrasKey)
			}
		}
		val, err := json.Marshal(v)
		if err != nil {
			return err
		}
		extras[AnimBoundsExtrasKey] = val
		if objs[index]["extras"], err = json.Marshal(extras); err != nil {
			return err
		}
		if c.doc[key], err = json.Marshal(objs); err != nil {
			return err
		}
		return nil
	}
	sceneIndex := 0
	if raw, ok := c.doc["scene"]; ok {
		if err := json.Unmarshal(raw, &sceneIndex); err != nil {
			return nil, fmt.Errorf("animbounds: decode scene: %w", err)
		}
	}
	modelClips := make(map[string]AnimBox, len(rep.Clips))
	for _, cl := range rep.Clips {
		modelClips[cl.Name] = cl.Bounds
	}
	if err := set("scenes", sceneIndex, animBoundsExtras{Space: "model", FPS: rep.FPS, Pad: rep.Pad, Bind: rep.Bind, Combined: rep.Combined, Clips: modelClips}); err != nil {
		return nil, fmt.Errorf("animbounds: %w", err)
	}
	for _, m := range rep.Meshes {
		if err := set("nodes", m.Node, animBoundsExtras{Space: "node", FPS: rep.FPS, Pad: rep.Pad, Bind: m.Bind, Combined: m.Combined, Clips: m.Clips}); err != nil {
			return nil, fmt.Errorf("animbounds: %w", err)
		}
	}
	out, err := mbfxPackGLB(c)
	if err != nil {
		return nil, fmt.Errorf("animbounds: %w", err)
	}
	return out, nil
}

// AnimBoundsInEngine maps a model-space box into engine's axes and units, the way Kiln's other engine exports do (see ragdollEngines).
func AnimBoundsInEngine(engine string, b AnimBox) (AnimBox, error) {
	e, ok := authormeshislands.RagdollEngines[engine]
	if !ok {
		return AnimBox{}, fmt.Errorf("animbounds: unknown engine %q (want %s)", engine, strings.Join(AnimBoundsEngines, ", "))
	}
	lo := e.Point(cadcore.Vec3{X: b.Min[0], Y: b.Min[1], Z: b.Min[2]})
	hi := e.Point(cadcore.Vec3{X: b.Max[0], Y: b.Max[1], Z: b.Max[2]})
	var out AnimBox
	for k := range 3 {
		out.Min[k], out.Max[k] = math.Min(lo[k], hi[k]), math.Max(lo[k], hi[k])
	}
	return out, nil
}

// AnimBoundsUnityScriptName is the file name of the Unity editor script AnimBoundsEngineFiles writes beside the Unity sidecar.
const AnimBoundsUnityScriptName = "KilnAnimBounds.cs"

// AnimBoundsEngineFiles returns the files that carry rep's boxes into each engine for the model file named model: a Godot EditorScenePostImport script setting custom_aabb (<stem>.bounds.gd, which the model's .import must name), an Unreal editor script setting the Skeletal Mesh bounds extensions (<stem>.bounds.unreal.py), and a Unity sidecar (<stem>.bounds.unity.json) with the editor script that applies it (KilnAnimBounds.cs).
func AnimBoundsEngineFiles(rep AnimBoundsReport, model string, engines []string) ([]authormeshislands.DestructExportFile, error) {
	stem := strings.TrimSuffix(model, ".glb")
	var out []authormeshislands.DestructExportFile
	for _, engine := range engines {
		switch engine {
		case "godot":
			data, err := animBoundsGodot(rep, model)
			if err != nil {
				return nil, err
			}
			out = append(out, authormeshislands.DestructExportFile{Name: stem + ".bounds.gd", Data: data})
		case "unreal":
			data, err := animBoundsUnreal(rep, model)
			if err != nil {
				return nil, err
			}
			out = append(out, authormeshislands.DestructExportFile{Name: stem + ".bounds.unreal.py", Data: data})
		case "unity":
			data, err := animBoundsUnity(rep, model)
			if err != nil {
				return nil, err
			}
			out = append(out, authormeshislands.DestructExportFile{Name: stem + ".bounds.unity.json", Data: data}, authormeshislands.DestructExportFile{Name: AnimBoundsUnityScriptName, Data: []byte(animBoundsUnityScript)})
		default:
			return nil, fmt.Errorf("animbounds: unknown engine %q (want %s)", engine, strings.Join(AnimBoundsEngines, ", "))
		}
	}
	return out, nil
}

// animBoundsJSONBox is a box in an engine sidecar or script.
type animBoundsJSONBox struct {
	Name string     `json:"name,omitempty"`
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
}

func animBoundsEngineBox(engine, name string, b AnimBox) (animBoundsJSONBox, error) {
	e, err := AnimBoundsInEngine(engine, b)
	if err != nil {
		return animBoundsJSONBox{}, err
	}
	return animBoundsJSONBox{Name: name, Min: e.Min, Max: e.Max}, nil
}

// godotNodeName is name as Godot's scene importer names a node (String.validate_node_name): . : @ / " % become _.
func godotNodeName(name string) string {
	return strings.NewReplacer(".", "_", ":", "_", "@", "_", "/", "_", `"`, "_", "%", "_").Replace(name)
}

func animBoundsGodot(rep AnimBoundsReport, model string) ([]byte, error) {
	combined, err := animBoundsEngineBox("godot", "", rep.Combined)
	if err != nil {
		return nil, err
	}
	meshes := map[string]animBoundsJSONBox{}
	for _, m := range rep.Meshes {
		bx, err := animBoundsEngineBox("godot", "", m.Model)
		if err != nil {
			return nil, err
		}
		meshes[godotNodeName(m.Name)] = bx
	}
	cj, err := json.Marshal(combined)
	if err != nil {
		return nil, err
	}
	mj, err := json.Marshal(meshes)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.WriteString("@tool\nextends EditorScenePostImport\n\n")
	fmt.Fprintf(&b, "# Written by kiln meshboundsfix -anim for %s: boxes holding every sampled pose of its clips, in model space, metres, glTF axes as Godot imports them.\n", model)
	b.WriteString("# Name this script in the model's .import (import_script/path): each MeshInstance3D gets its own box, or the whole model's when its name is not listed, as GeometryInstance3D.custom_aabb in its own space.\n")
	for _, c := range rep.Clips {
		fmt.Fprintf(&b, "# %s: min %v max %v\n", c.Name, c.Bounds.Min, c.Bounds.Max)
	}
	fmt.Fprintf(&b, "const COMBINED := %s\nconst MESHES := %s\n", cj, mj)
	b.WriteString(`

func _post_import(scene: Node) -> Object:
	for mi in scene.find_children("*", "MeshInstance3D", true, false):
		var box: Dictionary = MESHES.get(String(mi.name), COMBINED)
		var to_model := Transform3D.IDENTITY
		var n: Node = mi
		while n != null and n != scene:
			if n is Node3D:
				to_model = (n as Node3D).transform * to_model
			n = n.get_parent()
		var lo := Vector3(box["min"][0], box["min"][1], box["min"][2])
		var hi := Vector3(box["max"][0], box["max"][1], box["max"][2])
		(mi as MeshInstance3D).custom_aabb = to_model.affine_inverse() * AABB(lo, hi - lo)
	return scene
`)
	return []byte(b.String()), nil
}

func animBoundsUnreal(rep AnimBoundsReport, model string) ([]byte, error) {
	bind, err := AnimBoundsInEngine("unreal", rep.Bind)
	if err != nil {
		return nil, err
	}
	anim, err := AnimBoundsInEngine("unreal", rep.Combined)
	if err != nil {
		return nil, err
	}
	ext := animExceed(bind, anim)
	var b strings.Builder
	fmt.Fprintf(&b, "# Animated culling bounds for %s, written by kiln meshboundsfix -anim.\n", model)
	b.WriteString("# Import the model with Unreal's glTF importer as a Skeletal Mesh, select it in the Content Browser and run this script (Tools > Execute Python Script).\n")
	b.WriteString("# It extends the mesh's imported (bind-pose) bounds so they hold every sampled pose: Unreal axes (glTF Y and Z swapped), centimetres.\n")
	b.WriteString("# A Skeletal Mesh Component with a Physics Asset bounds itself by its bodies instead, unless it turns off Use Physics Asset bounds (bComponentUseFixedSkelBounds).\n")
	fmt.Fprintf(&b, "# bind min %v max %v; animated min %v max %v\n", bind.Min, bind.Max, anim.Min, anim.Max)
	for _, c := range rep.Clips {
		cb, err := AnimBoundsInEngine("unreal", c.Bounds)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "# %s: min %v max %v\n", c.Name, cb.Min, cb.Max)
	}
	fmt.Fprintf(&b, "import unreal\n\nPOSITIVE = (%s, %s, %s)\nNEGATIVE = (%s, %s, %s)\n",
		pyFloat(ext.Pos[0]), pyFloat(ext.Pos[1]), pyFloat(ext.Pos[2]), pyFloat(ext.Neg[0]), pyFloat(ext.Neg[1]), pyFloat(ext.Neg[2]))
	b.WriteString(`

def apply():
    changed = 0
    for asset in unreal.EditorUtilityLibrary.get_selected_assets():
        if not isinstance(asset, unreal.SkeletalMesh):
            continue
        asset.set_editor_property("positive_bounds_extension", unreal.Vector(*POSITIVE))
        asset.set_editor_property("negative_bounds_extension", unreal.Vector(*NEGATIVE))
        unreal.EditorAssetLibrary.save_loaded_asset(asset)
        changed += 1
    if changed == 0:
        unreal.log_warning("kiln bounds: select the model's Skeletal Mesh in the Content Browser first")
    else:
        unreal.log("kiln bounds: extended %d skeletal mesh(es)" % changed)


apply()
`)
	return []byte(b.String()), nil
}

// pyFloat writes v as a Python float literal.
func pyFloat(v float64) string {
	s := fmt.Sprintf("%g", v)
	if !strings.ContainsAny(s, ".eEn") {
		s += ".0"
	}
	return s
}

// animBoundsUnitySidecar is the JSON KilnAnimBounds.cs reads with JsonUtility.
type animBoundsUnitySidecar struct {
	Version  int                 `json:"version"`
	Model    string              `json:"model"`
	Axes     string              `json:"axes"`
	Combined animBoundsJSONBox   `json:"combined"`
	Meshes   []animBoundsJSONBox `json:"meshes"`
}

func animBoundsUnity(rep AnimBoundsReport, model string) ([]byte, error) {
	combined, err := animBoundsEngineBox("unity", "", rep.Combined)
	if err != nil {
		return nil, err
	}
	sc := animBoundsUnitySidecar{Version: 1, Model: model, Axes: authormeshislands.RagdollEngines["unity"].Axes, Combined: combined, Meshes: []animBoundsJSONBox{}}
	for _, m := range rep.Meshes {
		bx, err := animBoundsEngineBox("unity", m.Name, m.Model)
		if err != nil {
			return nil, err
		}
		sc.Meshes = append(sc.Meshes, bx)
	}
	data, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

const animBoundsUnityScript = `#if UNITY_EDITOR
// Applies Kiln animated culling bounds (*.bounds.unity.json, from kiln meshboundsfix -anim). Put this file in an Editor folder, select the model's root in the scene or prefab, and run Tools > Kiln > Apply Animated Bounds, choosing the sidecar.
// Each SkinnedMeshRenderer gets the box of the mesh node with its name, or the whole model's, as localBounds in its root bone's space (its own when it has no root bone), and stops updating its bounds off screen. The boxes are in model space with glTF X mirrored, as glTFast and UnityGLTF import.
using System;
using System.IO;
using UnityEditor;
using UnityEngine;

public static class KilnAnimBounds
{
    [Serializable]
    public class Box
    {
        public string name;
        public float[] min;
        public float[] max;
    }

    [Serializable]
    public class Sidecar
    {
        public int version;
        public string model;
        public Box combined;
        public Box[] meshes;
    }

    [MenuItem("Tools/Kiln/Apply Animated Bounds")]
    static void Apply()
    {
        GameObject root = Selection.activeGameObject;
        if (root == null)
        {
            Debug.LogError("Kiln bounds: select the model's root first");
            return;
        }
        string path = EditorUtility.OpenFilePanel("Kiln animated bounds", Application.dataPath, "json");
        if (string.IsNullOrEmpty(path))
        {
            return;
        }
        Sidecar sc = JsonUtility.FromJson<Sidecar>(File.ReadAllText(path));
        int changed = 0;
        foreach (SkinnedMeshRenderer smr in root.GetComponentsInChildren<SkinnedMeshRenderer>(true))
        {
            Box box = sc.combined;
            foreach (Box m in sc.meshes)
            {
                if (m.name == smr.gameObject.name)
                {
                    box = m;
                    break;
                }
            }
            Transform space = smr.rootBone != null ? smr.rootBone : smr.transform;
            Bounds b = new Bounds();
            for (int i = 0; i < 8; i++)
            {
                Vector3 corner = new Vector3((i & 1) != 0 ? box.max[0] : box.min[0], (i & 2) != 0 ? box.max[1] : box.min[1], (i & 4) != 0 ? box.max[2] : box.min[2]);
                Vector3 p = space.InverseTransformPoint(root.transform.TransformPoint(corner));
                if (i == 0)
                {
                    b = new Bounds(p, Vector3.zero);
                }
                else
                {
                    b.Encapsulate(p);
                }
            }
            Undo.RecordObject(smr, "Kiln animated bounds");
            smr.localBounds = b;
            smr.updateWhenOffscreen = false;
            EditorUtility.SetDirty(smr);
            changed++;
        }
        Debug.Log("Kiln bounds: set " + changed + " skinned mesh renderer(s) from " + Path.GetFileName(path));
    }
}
#endif
`
