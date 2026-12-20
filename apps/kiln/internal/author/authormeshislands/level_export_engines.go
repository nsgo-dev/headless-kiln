package authormeshislands

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/particleexport"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// lightIntensityNote is the note of every engine whose level holds a light.
const lightIntensityNote = "light intensities are written as the scene gives them; each engine lights in its own units, so balance them there"

// godot writes the level as a Godot 4 text scene, <name>.tscn, per https://docs.godotengine.org/en/stable/contributing/development/file_formats/tscn.html: each prototype .glb an ext_resource PackedScene instanced by the placements, groups as Node3D, lights as Light3D nodes and colliders as a body with a CollisionShape3D. Godot is right-handed, Y up and in metres like Kiln, so transforms go over as they are, each Transform3D its basis rows then its origin. Resource paths are relative to the scene, which Godot resolves against the scene's own folder, so the level folder can sit anywhere in a project.
func (lv *level) godot() ([]DestructExportFile, []string, error) {
	var notes []string
	var ext, subs, body strings.Builder
	extID := make([]string, len(lv.protos))
	for i, p := range lv.protos {
		extID[i] = fmt.Sprintf("%d_%s", i+1, p.Name)
		fmt.Fprintf(&ext, "[ext_resource type=\"PackedScene\" path=%q id=%q]\n\n", lv.files[i], extID[i])
	}
	// Each particles3d emitter is a scene of its own beside the level, instanced under its object's node.
	effID := make([]string, len(lv.effects))
	var effFiles []DestructExportFile
	for k, le := range lv.effects {
		effID[k] = fmt.Sprintf("p%d_%s", k+1, le.eff.Name)
		fmt.Fprintf(&ext, "[ext_resource type=\"PackedScene\" path=%q id=%q]\n\n", le.eff.Name+".particles.tscn", effID[k])
		data, en := particleexport.Godot(le.eff)
		effFiles = append(effFiles, DestructExportFile{Name: le.eff.Name + ".particles.tscn", Data: data})
		effFiles = append(effFiles, lv.effectTexture(k)...)
		notes = append(notes, en...)
	}
	nsub := 0
	paths := make([]string, len(lv.nodes))
	lights := false
	fmt.Fprintf(&body, "[node name=%q type=\"Node3D\"]\n", levelName(lv.name))
	for i, n := range lv.nodes {
		parent := "."
		if n.parent >= 0 {
			parent = paths[n.parent]
			paths[i] = parent + "/" + n.name
		} else {
			paths[i] = n.name
		}
		lightType := ""
		if n.light != nil {
			lights = true
			notes = append(notes, lightNotes(n.name, n.light)...)
			switch n.light.Kind {
			case sceneformat.LightDirectional:
				lightType = "DirectionalLight3D"
			case sceneformat.LightPoint:
				lightType = "OmniLight3D"
			case sceneformat.LightSpot:
				lightType = "SpotLight3D"
			default:
				notes = append(notes, fmt.Sprintf("%s: Godot has no %s light; left out", n.name, n.light.Kind))
			}
		}
		// A light with nothing else is the node itself; beside a placement, a collider or children it is a child named Light.
		lightIsNode := lightType != "" && n.proto < 0 && n.collider == nil && len(n.children) == 0
		body.WriteString("\n")
		switch {
		case n.proto >= 0:
			fmt.Fprintf(&body, "[node name=%q parent=%q instance=ExtResource(%q)]\n", n.name, parent, extID[n.proto])
		case lightIsNode:
			fmt.Fprintf(&body, "[node name=%q type=%q parent=%q]\n", n.name, lightType, parent)
		default:
			fmt.Fprintf(&body, "[node name=%q type=\"Node3D\" parent=%q]\n", n.name, parent)
		}
		if !isIdentity16(n.local) {
			fmt.Fprintf(&body, "transform = %s\n", godotTransform(n.local))
		}
		taken := map[string]bool{}
		for _, c := range n.children {
			taken[strings.ToLower(lv.nodes[c].name)] = true
		}
		if n.effect >= 0 {
			fmt.Fprintf(&body, "\n[node name=%q parent=%q instance=ExtResource(%q)]\n", uniqueLevelName("Particles", taken), paths[i], effID[n.effect])
		}
		if lightType != "" {
			if !lightIsNode {
				name := uniqueLevelName("Light", taken)
				fmt.Fprintf(&body, "\n[node name=%q type=%q parent=%q]\n", name, lightType, paths[i])
			}
			notes = append(notes, godotLight(&body, n.name, n.light)...)
		}
		if n.collider != nil {
			shape := colliderShape(n.collider)
			if !primitiveCollider(shape) {
				notes = append(notes, fmt.Sprintf("%s: the %s collider is not carried; add a CollisionShape3D in Godot", n.name, shape))
				continue
			}
			nsub++
			sub := fmt.Sprintf("%s_%d", godotShapes[shape], nsub)
			fmt.Fprintf(&subs, "[sub_resource type=%q id=%q]\n", godotShapes[shape], sub)
			switch shape {
			case "box":
				fmt.Fprintf(&subs, "size = Vector3(%s, %s, %s)\n", fnum(colliderFloat(n.collider, "width")), fnum(colliderFloat(n.collider, "height")), fnum(colliderFloat(n.collider, "depth")))
			case "sphere":
				fmt.Fprintf(&subs, "radius = %s\n", fnum(colliderFloat(n.collider, "radius")))
			default:
				fmt.Fprintf(&subs, "radius = %s\nheight = %s\n", fnum(colliderFloat(n.collider, "radius")), fnum(colliderFloat(n.collider, "height")))
			}
			subs.WriteString("\n")
			kind := bodyKind(n)
			bodyName := uniqueLevelName(godotBodies[kind], taken)
			fmt.Fprintf(&body, "\n[node name=%q type=%q parent=%q]\n", bodyName, godotBodies[kind], paths[i])
			if kind == "dynamic" {
				fmt.Fprintf(&body, "mass = %s\n", fnum(n.body["mass"].(float64)))
			}
			fmt.Fprintf(&body, "\n[node name=\"CollisionShape3D\" type=\"CollisionShape3D\" parent=%q]\n", paths[i]+"/"+bodyName)
			off, rot := colliderOffset(n.collider)
			if m := Mat4FromTRS(off, rot, [3]float64{1, 1, 1}); !isIdentity16(m) {
				fmt.Fprintf(&body, "transform = %s\n", godotTransform(m))
			}
			fmt.Fprintf(&body, "shape = SubResource(%q)\n", sub)
		}
	}
	if lights {
		notes = append(notes, lightIntensityNote)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "[gd_scene load_steps=%d format=3]\n\n", len(lv.protos)+len(lv.effects)+nsub+1)
	out.WriteString(ext.String())
	out.WriteString(subs.String())
	out.WriteString(body.String())
	return append([]DestructExportFile{{Name: lv.name + ".tscn", Data: []byte(out.String())}}, effFiles...), notes, nil
}

// effectTexture is the k-th emitter's particle texture file, or none.
func (lv *level) effectTexture(k int) []DestructExportFile {
	le := lv.effects[k]
	if le.texture == nil {
		return nil
	}
	return []DestructExportFile{{Name: le.eff.Texture, Data: le.texture}}
}

// effectNotes are the notes of the engines that carry no particle emitters.
func (lv *level) effectNotes(engine string) []string {
	if len(lv.effects) == 0 {
		return nil
	}
	var names []string
	for _, le := range lv.effects {
		names = append(names, le.eff.Name)
	}
	return []string{fmt.Sprintf("particles3d emitters are not carried to %s: %s", engine, strings.Join(names, ", "))}
}

var godotShapes = map[string]string{"box": "BoxShape3D", "sphere": "SphereShape3D", "capsule": "CapsuleShape3D", "cylinder": "CylinderShape3D"}

var godotBodies = map[string]string{"static": "StaticBody3D", "kinematic": "AnimatableBody3D", "dynamic": "RigidBody3D", "trigger": "Area3D"}

// godotLight writes l's properties under the light node just opened.
func godotLight(b *strings.Builder, name string, l *sceneformat.LightDoc) []string {
	var notes []string
	c := lightColor(l)
	fmt.Fprintf(b, "light_color = Color(%s, %s, %s, 1)\nlight_energy = %s\n", fnum(c[0]), fnum(c[1]), fnum(c[2]), fnum(lightIntensity(l)))
	if l.Shadows {
		b.WriteString("shadow_enabled = true\n")
	}
	prefix := "omni"
	if l.Kind == sceneformat.LightSpot {
		prefix = "spot"
		fmt.Fprintf(b, "spot_angle = %s\n", fnum(lightOuterCone(l)))
		if l.InnerCone > 0 {
			notes = append(notes, fmt.Sprintf("%s: Godot spot lights have no inner cone; tune spot_angle_attenuation", name))
		}
	}
	if l.Kind != sceneformat.LightDirectional {
		if l.Range > 0 {
			fmt.Fprintf(b, "%s_range = %s\n", prefix, fnum(float64(l.Range)))
		} else {
			notes = append(notes, fmt.Sprintf("%s: the light has no range; Godot's default %s_range applies", name, prefix))
		}
	}
	return notes
}

// godotTransform is m as a Godot Transform3D: the basis rows, then the origin.
func godotTransform(m [16]float64) string {
	v := []float64{m[0], m[4], m[8], m[1], m[5], m[9], m[2], m[6], m[10], m[12], m[13], m[14]}
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = fnum(x)
	}
	return "Transform3D(" + strings.Join(s, ", ") + ")"
}

func isIdentity16(m [16]float64) bool {
	id := Mat4Identity()
	for i := range 16 {
		if num(m[i]) != id[i] {
			return false
		}
	}
	return true
}

// levelPrototypeFile is one prototype in an engine's placement file.
type levelPrototypeFile struct {
	Name      string `json:"name"`
	File      string `json:"file"`
	Instances int    `json:"instances"`
}

// levelLightSpec is a light in an engine's placement file, in its units: Unity's spot angles are full cone angles in degrees, Unreal's half-angles, and Unreal's range and area size are in centimetres.
type levelLightSpec struct {
	Type           string     `json:"type"`
	Color          [3]float64 `json:"color"`
	Intensity      float64    `json:"intensity"`
	Range          float64    `json:"range,omitempty"`
	SpotAngle      float64    `json:"spotAngle,omitempty"`
	InnerSpotAngle float64    `json:"innerSpotAngle,omitempty"`
	AreaSize       [2]float64 `json:"areaSize,omitzero"`
	Shadows        bool       `json:"shadows"`
}

// levelLight is l in an engine's placement file, its range and area size scaled by unit, and the notes on what it leaves out. Area lights take the object's world scale, as NSGo Game sizes them.
func (lv *level) levelLight(i int, unit float64, spotFull bool, types map[sceneformat.LightKind]string) (*levelLightSpec, []string) {
	n := lv.nodes[i]
	l := n.light
	notes := lightNotes(n.name, l)
	typ := types[l.Kind]
	if l.Kind == sceneformat.LightArea {
		typ = types[sceneformat.LightKind("area-"+string(l.Shape))]
		if l.Shape == "" {
			typ = types["area-rect"]
		}
	}
	s := &levelLightSpec{Type: typ, Color: lightColor(l), Intensity: lightIntensity(l), Shadows: l.Shadows}
	if l.Kind != sceneformat.LightDirectional {
		if l.Range > 0 {
			s.Range = num(float64(l.Range) * unit)
		} else {
			notes = append(notes, fmt.Sprintf("%s: the light has no range; the engine's default applies", n.name))
		}
	}
	if l.Kind == sceneformat.LightSpot {
		f := 1.0
		if spotFull {
			f = 2
		}
		s.SpotAngle = num(lightOuterCone(l) * f)
		s.InnerSpotAngle = num(float64(l.InnerCone) * f)
	}
	if l.Kind == sceneformat.LightArea {
		w := n.world
		sx := math.Sqrt(w[0]*w[0] + w[1]*w[1] + w[2]*w[2])
		sy := math.Sqrt(w[4]*w[4] + w[5]*w[5] + w[6]*w[6])
		s.AreaSize = [2]float64{num(float64(l.Size[0]) * sx * unit), num(float64(l.Size[1]) * sy * unit)}
	}
	return s, notes
}

// levelColliderSpec is a collider in Unity's placement file: its centre and rotation in the object's frame and Unity's axes, its size, and its object's body.
type levelColliderSpec struct {
	Shape    string     `json:"shape"`
	Center   [3]float64 `json:"center"`
	Rotation [4]float64 `json:"rotation"`
	Size     [3]float64 `json:"size"`
	Radius   float64    `json:"radius"`
	Height   float64    `json:"height"`
	Body     string     `json:"body"`
	Mass     float64    `json:"mass"`
}

// levelUnityNode is a node in Unity's placement file: parent and prototype are indices, -1 for none, and the transform is local, in Unity's axes.
type levelUnityNode struct {
	Name      string             `json:"name"`
	Parent    int                `json:"parent"`
	Prototype int                `json:"prototype"`
	Position  [3]float64         `json:"position"`
	Rotation  [4]float64         `json:"rotation"`
	Scale     [3]float64         `json:"scale"`
	Light     *levelLightSpec    `json:"light,omitempty"`
	Collider  *levelColliderSpec `json:"collider,omitempty"`
	// Particles is the prefab the level's particle script builds for the node's particles3d emitter, beside the placement file.
	Particles string `json:"particles,omitempty"`
}

type levelUnityFile struct {
	Level      string               `json:"level"`
	Axes       string               `json:"axes"`
	Prototypes []levelPrototypeFile `json:"prototypes"`
	Nodes      []levelUnityNode     `json:"nodes"`
}

var unityLightTypes = map[sceneformat.LightKind]string{sceneformat.LightDirectional: "directional", sceneformat.LightPoint: "point", sceneformat.LightSpot: "spot", "area-rect": "rect", "area-disk": "disk"}

// unity writes <name>.unity.json, every node's local transform mirrored across X as Unity's glTF importers (glTFast, UnityGLTF) mirror the prototypes, and <name>.unity.cs, the editor script that builds the level from it (Tools > Kiln > Build Level).
func (lv *level) unity() ([]DestructExportFile, []string, error) {
	e := RagdollEngines["unity"]
	var notes []string
	doc := levelUnityFile{Level: lv.name, Axes: e.Axes, Prototypes: lv.prototypeFiles()}
	lights := false
	for i, n := range lv.nodes {
		if !lv.localTRSHolds(i) {
			notes = append(notes, fmt.Sprintf("%s: its transform shears under the nodes the level leaves out, which a Unity Transform cannot hold", n.name))
		}
		un := levelUnityNode{Name: n.name, Parent: n.parent, Prototype: n.proto, Position: nums3(e.MapPoint(n.pos)), Rotation: nums4(e.MapQuat(n.rot)), Scale: nums3(e.MapScale(n.scale))}
		if n.light != nil {
			lights = true
			var ln []string
			un.Light, ln = lv.levelLight(i, 1, true, unityLightTypes)
			notes = append(notes, ln...)
			if n.light.Kind == sceneformat.LightArea {
				notes = append(notes, fmt.Sprintf("%s: Unity area lights are baked only", n.name))
			}
		}
		if n.collider != nil {
			shape := colliderShape(n.collider)
			if shape != "box" && shape != "sphere" && shape != "capsule" {
				notes = append(notes, fmt.Sprintf("%s: the %s collider is not carried; Unity has no primitive collider for it", n.name, shape))
			} else {
				off, rot := colliderOffset(n.collider)
				c := &levelColliderSpec{Shape: shape, Center: nums3(e.MapPoint(off)), Rotation: nums4(e.MapQuat(rot)), Radius: colliderFloat(n.collider, "radius"), Height: colliderFloat(n.collider, "height"), Body: bodyKind(n)}
				if shape == "box" {
					c.Size = [3]float64{colliderFloat(n.collider, "width"), colliderFloat(n.collider, "height"), colliderFloat(n.collider, "depth")}
				}
				if c.Body == "dynamic" || c.Body == "kinematic" {
					c.Mass = colliderFloat(n.body, "mass")
				}
				un.Collider = c
			}
		}
		if n.effect >= 0 {
			un.Particles = particleexport.UnityPrefab(lv.effects[n.effect].eff)
		}
		doc.Nodes = append(doc.Nodes, un)
	}
	if lights {
		notes = append(notes, lightIntensityNote)
	}
	data, err := encodeLevelJSON(doc)
	if err != nil {
		return nil, nil, err
	}
	jsonName := lv.name + ".unity.json"
	script := strings.NewReplacer("__LEVEL__", lv.name, "__JSON__", jsonName, "__CLASS__", "Level_"+strings.ReplaceAll(levelName(lv.name), "-", "_")).Replace(levelUnityScript)
	out := []DestructExportFile{{Name: jsonName, Data: data}, {Name: lv.name + ".unity.cs", Data: []byte(script)}}
	if len(lv.effects) > 0 {
		// One script builds every emitter's prefab (Tools > Kiln > Build Particles > <level>), which Build Level then places.
		effs := make([]*particleexport.Effect, len(lv.effects))
		for k, le := range lv.effects {
			effs[k] = le.eff
		}
		files, en, err := particleexport.UnityFiles(effs, lv.name)
		if err != nil {
			return nil, nil, err
		}
		for _, f := range files {
			out = append(out, DestructExportFile{Name: f.Name, Data: f.Data})
		}
		for k := range lv.effects {
			out = append(out, lv.effectTexture(k)...)
		}
		notes = append(notes, en...)
	}
	return out, notes, nil
}

func (lv *level) prototypeFiles() []levelPrototypeFile {
	out := make([]levelPrototypeFile, len(lv.protos))
	for i, p := range lv.protos {
		out[i] = levelPrototypeFile{Name: p.Name, File: lv.files[i], Instances: len(p.Nodes)}
	}
	return out
}

// levelUnrealTransform is a world transform in Unreal's axes and centimetres, its rotation a quaternion (x, y, z, w).
type levelUnrealTransform struct {
	Name     string     `json:"name"`
	Location [3]float64 `json:"location"`
	Rotation [4]float64 `json:"rotation"`
	Scale    [3]float64 `json:"scale"`
}

type levelUnrealPrototype struct {
	levelPrototypeFile
	// Instanced draws every placement from one HISM component, whose instances Transforms lists.
	Instanced  bool                   `json:"instanced"`
	Transforms []levelUnrealTransform `json:"transforms,omitempty"`
}

// levelUnrealActor is a Static Mesh actor (Prototype an index) or a light (Prototype -1), filed in Folder.
type levelUnrealActor struct {
	levelUnrealTransform
	Prototype int             `json:"prototype"`
	Folder    string          `json:"folder"`
	Light     *levelLightSpec `json:"light,omitempty"`
}

type levelUnrealFile struct {
	Level             string                 `json:"level"`
	Axes              string                 `json:"axes"`
	Content           string                 `json:"content"`
	Folder            string                 `json:"folder"`
	InstanceThreshold int                    `json:"instanceThreshold"`
	Prototypes        []levelUnrealPrototype `json:"prototypes"`
	Actors            []levelUnrealActor     `json:"actors"`
}

var unrealLightTypes = map[sceneformat.LightKind]string{sceneformat.LightDirectional: "directional", sceneformat.LightPoint: "point", sceneformat.LightSpot: "spot", "area-rect": "rect"}

// unrealLightTurn turns a light so it shines down Unreal's +X where the scene light shines down its -Z, which Unreal's axes make -Y: a quarter turn about Z.
var unrealLightTurn = [4]float64{0, 0, -math.Sqrt2 / 2, math.Sqrt2 / 2}

// unreal writes <name>.unreal.json, every placement's world transform in Unreal's left-handed Z-up centimetres (glTF Y and Z swapped, as Unreal's glTF importer imports the prototypes), and <name>.unreal.py, the editor script that imports the prototypes and places them: a Static Mesh actor each, or one Hierarchical Instanced Static Mesh component for a prototype placed more than threshold times. Unreal attaches actors only under actors with a root component, so groups become World Outliner folders.
func (lv *level) unreal(threshold int) ([]DestructExportFile, []string, error) {
	e := RagdollEngines["unreal"]
	var notes []string
	root := "Kiln/" + lv.name
	doc := levelUnrealFile{Level: lv.name, Axes: e.Axes, Content: "/Game/Kiln/" + lv.name, Folder: root, InstanceThreshold: threshold}
	for _, p := range lv.prototypeFiles() {
		doc.Prototypes = append(doc.Prototypes, levelUnrealPrototype{levelPrototypeFile: p, Instanced: p.Instances > threshold})
	}
	for _, p := range lv.protos {
		if p.Report.Meshes > 1 {
			notes = append(notes, fmt.Sprintf("%s: the .glb holds %d meshes, which Unreal may import as as many static meshes; the script places the first", p.Name, p.Report.Meshes))
		}
	}
	folders := make([]string, len(lv.nodes))
	lights := false
	for i, n := range lv.nodes {
		folders[i] = root
		if n.parent >= 0 {
			folders[i] = folders[n.parent] + "/" + lv.nodes[n.parent].name
		}
		w, ok := lv.worldTRS(i)
		if !ok && (n.proto >= 0 || n.light != nil) {
			notes = append(notes, fmt.Sprintf("%s: its world transform shears, which an Unreal transform cannot hold", n.name))
		}
		t := levelUnrealTransform{Name: n.name, Location: nums3(e.MapPoint(w.pos)), Rotation: nums4(e.MapQuat(w.rot)), Scale: nums3(e.MapScale(w.scale))}
		if n.proto >= 0 {
			if p := &doc.Prototypes[n.proto]; p.Instanced {
				p.Transforms = append(p.Transforms, t)
			} else {
				doc.Actors = append(doc.Actors, levelUnrealActor{levelUnrealTransform: t, Prototype: n.proto, Folder: folders[i]})
			}
		}
		if n.light != nil {
			lights = true
			spec, ln := lv.levelLight(i, 100, false, unrealLightTypes)
			notes = append(notes, ln...)
			if spec.Type == "" {
				notes = append(notes, fmt.Sprintf("%s: Unreal has no disk area light; left out", n.name))
				continue
			}
			lt := t
			if n.proto >= 0 {
				lt.Name = n.name + "_light"
			}
			lt.Rotation = nums4(rqMul(e.MapQuat(w.rot), unrealLightTurn))
			lt.Scale = [3]float64{1, 1, 1}
			doc.Actors = append(doc.Actors, levelUnrealActor{levelUnrealTransform: lt, Prototype: -1, Folder: folders[i], Light: spec})
		}
		if n.collider != nil {
			notes = append(notes, fmt.Sprintf("%s: the %s collider is not carried; Static Mesh actors collide with their mesh's collision", n.name, colliderShape(n.collider)))
		}
	}
	if lights {
		notes = append(notes, lightIntensityNote)
	}
	data, err := encodeLevelJSON(doc)
	if err != nil {
		return nil, nil, err
	}
	jsonName := lv.name + ".unreal.json"
	script := strings.NewReplacer("__LEVEL__", lv.name, "__JSON__", jsonName).Replace(levelUnrealScript)
	// Niagara systems are built from module stacks Unreal's editor Python does not expose, so no script could set an emitter's modules.
	notes = append(notes, lv.effectNotes("Unreal")...)
	return []DestructExportFile{{Name: jsonName, Data: data}, {Name: lv.name + ".unreal.py", Data: []byte(script)}}, notes, nil
}

// nsgo writes <name>.scene.yaml, an NSGo Game scene whose objects draw the prototype .glb files beside it with the scene's own transforms, lights, groups, colliders and dl's data layers. NSGo Game scenes have no instancing of a model at arbitrary transforms (an object's array repeats on a pattern), so every placement is an object of its own.
func (lv *level) nsgo(dl *levelDataLayers) ([]DestructExportFile, []string, error) {
	var notes []string
	var build func(i int) sceneformat.ObjectDoc
	build = func(i int) sceneformat.ObjectDoc {
		n := lv.nodes[i]
		o := sceneformat.ObjectDoc{ID: n.name}
		if n.proto >= 0 {
			o.Model = lv.files[n.proto]
		}
		if d := n.doc; d != nil && n.exact {
			o.X, o.Y, o.PosZ = d.X, d.Y, d.PosZ
			o.RotX, o.RotY, o.RotZ = d.RotX, d.RotY, d.RotZ
			o.ScaleX, o.ScaleY, o.ScaleZ = d.ScaleX, d.ScaleY, d.ScaleZ
		} else {
			if !lv.localTRSHolds(i) {
				notes = append(notes, fmt.Sprintf("%s: its transform shears under the nodes the level leaves out, which a scene object cannot hold", n.name))
			}
			o.X, o.Y, o.PosZ = float32(n.pos[0]), float32(n.pos[1]), float32(n.pos[2])
			rx, ry, rz := rqEulerXYZ(n.rot)
			o.RotX, o.RotY, o.RotZ = float32(rx), float32(ry), float32(rz)
			for k, dst := range []**float32{&o.ScaleX, &o.ScaleY, &o.ScaleZ} {
				if s := float32(n.scale[k]); s != 1 {
					*dst = &s
				}
			}
		}
		if n.doc != nil {
			o.Groups = n.doc.Groups
		}
		// Only sceneformat.BuiltScene switches data layers: NSGo Game's 3D builder, scenemodel.BuildWith, builds every object whatever its layers, so a 3D game shows and hides the nodes of the layers it switches itself. https://github.com/nsgo-dev/nsgo-game/issues/4171
		o.DataLayers = dl.members[i]
		if n.light != nil {
			l := *n.light
			if l.Projector != "" {
				notes = append(notes, fmt.Sprintf("%s: the light's projector texture is not carried", n.name))
				l.Projector = ""
			}
			o.Light = &l
		}
		if n.doc != nil {
			for _, comp := range []string{sceneformat.Collider3DComponentName, sceneformat.Body3DComponentName} {
				raw, ok := n.doc.Components[comp]
				if !ok {
					continue
				}
				if comp == sceneformat.Collider3DComponentName && colliderShape(n.collider) == "heightfield" {
					notes = append(notes, fmt.Sprintf("%s: the heightfield collider is not carried; its terrain stays with the source scene", n.name))
					continue
				}
				if o.Components == nil {
					o.Components = map[string]any{}
				}
				o.Components[comp] = raw
			}
		}
		if n.effect >= 0 {
			le := lv.effects[n.effect]
			o.Particles3D = &sceneformat.Particles3DRef{File: le.eff.Name + ".particles3d.yaml", Autostart: !le.eff.Stopped}
			if le.eff.Texture != "" {
				notes = append(notes, fmt.Sprintf("%s: the particles' material is not carried; the level's object draws them untextured", n.name))
			}
		}
		for _, c := range n.children {
			o.Children = append(o.Children, build(c))
		}
		return o
	}
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: lv.name, DataLayers: dl.decls}
	for _, r := range lv.roots {
		layer := lv.nodes[r].layer
		if len(doc.Layers) == 0 || doc.Layers[len(doc.Layers)-1].Name != layer {
			doc.Layers = append(doc.Layers, sceneformat.LayerDoc{Name: layer})
		}
		l := &doc.Layers[len(doc.Layers)-1]
		l.Objects = append(l.Objects, build(r))
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("level export: validate %s.scene.yaml: %w", lv.name, err)
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("level export: encode %s.scene.yaml: %w", lv.name, err)
	}
	out := []DestructExportFile{{Name: lv.name + ".scene.yaml", Data: data}}
	for _, le := range lv.effects {
		// The emitter's configuration is NSGo Game's own, so it goes over whole.
		y, err := particles.MarshalConfig3DYAML(le.eff.Config)
		if err != nil {
			return nil, nil, fmt.Errorf("level export: %s particles3d: %w", le.eff.Name, err)
		}
		out = append(out, DestructExportFile{Name: le.eff.Name + ".particles3d.yaml", Data: y})
	}
	return out, notes, nil
}
