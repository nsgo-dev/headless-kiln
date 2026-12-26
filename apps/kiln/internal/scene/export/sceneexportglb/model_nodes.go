package sceneexportglb

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// modelExport is how a scene made by loading a model file (scenecore8.ModelFileTag) is written: as that file, with its own nodes, cameras and lights.
type modelExport struct {
	built *scenemodel.Built
	opts  scenemodel.ExportOptions
	// cameras and lights are the model's own, by what stands for them in built.
	cameras map[*scenemodel.Camera]*gltf.Camera
	lights  map[*scenemodel.Light]*gltf.Light
	// restore puts back the transforms of the nodes the wrapper's was folded into.
	restore func()
}

// modelWrapper returns the object ID and node b draws a model file with, or a nil node when b was not loaded from one.
func modelWrapper(b *scenemodel.Built) (string, *scene3d.Node) {
	for id, n := range b.Objects {
		if !n.HasTag(scenecore8.ModelFileTag) || b.Models[id] == nil {
			continue
		}
		if layer := n.Parent(); layer != nil && layer.Parent() != nil && b.Layers[layer.Name] == layer {
			return id, n
		}
	}
	return "", nil
}

// newModelExport returns how to write b with opts as the model file it was loaded from, or nil when b was not loaded from one or opts lay out the nodes themselves.
//
// The model's root nodes take the place of the object that draws it, unless that object carries something of its own (wrapperRoots), and the preview camera, lights and floor are left out. What the exporter would drop is kept: the model's empty nodes, such as sockets, its collision-only and hidden nodes, node extras, lights, and a skinned mesh's place among the nodes.
func newModelExport(b *scenemodel.Built, opts scenemodel.ExportOptions) *modelExport {
	if opts.Flatten || len(opts.Scenes) > 0 {
		return nil
	}
	id, wrapper := modelWrapper(b)
	if wrapper == nil {
		return nil
	}
	model := b.Models[id]
	view := *b
	x := &modelExport{built: &view, opts: opts, cameras: map[*scenemodel.Camera]*gltf.Camera{}, lights: map[*scenemodel.Light]*gltf.Light{}, restore: func() {}}

	index := map[*scene3d.Node]int{}
	empty := map[*scene3d.Node]bool{}
	skinned := map[*scene3d.Node]bool{}
	view.Lights = nil
	for ni, n := range model.Nodes {
		if n == nil {
			continue
		}
		gn := &model.Doc.Nodes[ni]
		index[n], empty[n], skinned[n] = ni, gn.Mesh < 0, gn.Skin >= 0
		if gn.Light >= 0 && gn.Light < len(model.Doc.Lights) {
			// Only the kind matters here: finish writes the light the file had.
			l := &scenemodel.Light{Node: n, Object: id, Doc: sceneformat.LightDoc{Kind: sceneformat.LightKind(model.Doc.Lights[gn.Light].Type)}}
			view.Lights = append(view.Lights, l)
			x.lights[l] = &model.Doc.Lights[gn.Light]
		}
	}
	view.Drawables = append(slices.Clone(b.Drawables), undrawnMeshes(b, id)...)
	view.Cameras = nil
	for _, c := range b.Cameras {
		if c == nil || c.Node.HasTag(scenecore8.PreviewTag) {
			continue
		}
		view.Cameras = append(view.Cameras, c)
		if ni, ok := index[c.Node]; ok && c.ModelCamera {
			x.cameras[c] = &model.Doc.Cameras[model.Doc.Nodes[ni].Camera]
		}
	}

	x.opts.Lights = true
	x.opts.NodeExtras = true
	x.opts.NodeVisibility = true
	x.opts.KeepNodes = func(n *scene3d.Node) bool {
		return empty[n] || opts.KeepNodes != nil && opts.KeepNodes(n)
	}
	// A mesh of the model the command bound to a skeleton is still written on a root node, where every viewer draws it right.
	x.opts.KeepSkinnedInPlace = true
	for _, d := range b.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		if _, ok := index[d.Node]; ok && !skinned[d.Node] {
			x.opts.KeepSkinnedInPlace = opts.KeepSkinnedInPlace
		}
	}

	scene := scenemodel.GLBScene{Name: "Scene"}
	for _, layer := range wrapper.Parent().Parent().Children() {
		if b.Layers[layer.Name] != layer {
			continue
		}
		for _, n := range layer.Children() {
			switch {
			case n.HasTag(scenecore8.PreviewTag):
			case n == wrapper:
				var roots []*scene3d.Node
				roots, x.restore = wrapperRoots(b, id, wrapper, opts.Animations)
				scene.Nodes = append(scene.Nodes, roots...)
			default:
				scene.Nodes = append(scene.Nodes, n)
			}
		}
	}
	x.opts.Scenes = []scenemodel.GLBScene{scene}
	return x
}

// undrawnMeshes returns the triangle meshes of the nodes of the model of object id that a scene draws nothing for, such as collision-only nodes, as the model file has them.
func undrawnMeshes(b *scenemodel.Built, id string) []*scenemodel.Drawable {
	var meshID, materialID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			meshID, materialID = max(meshID, d.Parts[i].MeshID), max(materialID, d.Parts[i].MaterialID)
		}
	}
	model := b.Models[id]
	materials := map[int]uint32{}
	var out []*scenemodel.Drawable
	for ni, n := range model.Nodes {
		gn := &model.Doc.Nodes[ni]
		if n == nil || gn.Mesh < 0 || gn.Mesh >= len(model.Doc.Meshes) || gn.IsDrawable() {
			continue
		}
		d := &scenemodel.Drawable{Node: n, Object: id}
		for _, prim := range model.Doc.Meshes[gn.Mesh].Primitives {
			if prim.Mode != gltf.ModeTriangles || len(prim.Positions) == 0 {
				continue
			}
			if _, ok := materials[prim.Material]; !ok {
				materialID++
				materials[prim.Material] = materialID
			}
			meshID++
			p := scenemodel.Part{Mesh: render3d.Mesh{Positions: prim.Positions, Normals: prim.Normals, Indices: prim.Indices}, MeshID: meshID, MaterialID: materials[prim.Material]}
			p.Material = scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1}
			if prim.Material >= 0 && prim.Material < len(model.Doc.Materials) {
				m := &model.Doc.Materials[prim.Material]
				p.Material.Name, p.Material.BaseColor, p.Material.Metallic, p.Material.Roughness = m.Name, m.BaseColorFactor, m.MetallicFactor, m.RoughnessFactor
			}
			d.Parts = append(d.Parts, p)
		}
		if len(d.Parts) > 0 {
			out = append(out, d)
		}
	}
	return out
}

// wrapperRoots returns the nodes written for wrapper, the object id that draws a model file, and what puts back the transforms it changed for that: the model's root nodes when wrapper has no transform of its own, or only the axis and unit conversion it was loaded with, which moves into those roots; wrapper itself when a command moved it, gave it geometry or anims move it.
func wrapperRoots(b *scenemodel.Built, id string, wrapper *scene3d.Node, anims []scenemodel.GLBAnimation) ([]*scene3d.Node, func()) {
	keep, restore := []*scene3d.Node{wrapper}, func() {}
	roots := wrapper.Children()
	if len(roots) == 0 {
		return keep, restore
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node == wrapper {
			return keep, restore
		}
		if d.Skin != nil {
			for _, j := range d.Skin.Joints {
				if j == wrapper {
					return keep, restore
				}
			}
		}
	}
	moved := map[*scene3d.Node]bool{}
	for _, a := range anims {
		for _, ch := range a.Channels {
			moved[ch.Node] = true
			if ch.Node == nil && ch.NodeName == id {
				return keep, restore
			}
		}
		for _, p := range a.Pointers {
			if p.Target != nil {
				moved[p.Target.Node] = true
			}
		}
	}
	if moved[wrapper] {
		return keep, restore
	}
	at := wrapper.Local
	if at == math3d.TransformIdentity() {
		return roots, restore
	}
	doc, _ := wrapper.UserData.(*sceneformat.ObjectDoc)
	if at != sceneformat.ObjectLocalTransform3D(doc) || at.Scale.X <= 0 || at.Scale.X != at.Scale.Y || at.Scale.X != at.Scale.Z {
		return keep, restore
	}
	for _, r := range roots {
		if moved[r] {
			return keep, restore
		}
	}
	was := make([]math3d.Transform, len(roots))
	for i, r := range roots {
		was[i] = r.Local
		r.SetLocal(at.Mul(r.Local))
	}
	return roots, func() {
		for i, r := range roots {
			r.SetLocal(was[i])
		}
	}
}

// finish writes the model's cameras and lights into glb, which report describes, as the model file had them: the exporter names a camera after its scene object, writes no aspect ratio and turns an infinite far plane into a finite one, and a scene light holds its colour in 8 bits.
func (x *modelExport) finish(glb []byte, report *scenemodel.ExportReport) ([]byte, error) {
	cameras := map[int]any{}
	for c, i := range report.CameraIndex {
		if gc := x.cameras[c]; gc != nil {
			cameras[i] = gltfCamera(gc)
		}
	}
	lights := map[int]any{}
	for l, i := range report.LightIndex {
		lights[i] = gltfLight(x.lights[l])
	}
	if len(cameras) == 0 && len(lights) == 0 {
		return glb, nil
	}
	doc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return nil, fmt.Errorf("scene: %w", err)
	}
	if err := setItems(doc, "cameras", cameras); err != nil {
		return nil, err
	}
	if len(lights) > 0 {
		var exts, ext map[string]json.RawMessage
		if err := json.Unmarshal(doc["extensions"], &exts); err != nil {
			return nil, fmt.Errorf("scene: extensions: %w", err)
		}
		if err := json.Unmarshal(exts[extLights], &ext); err != nil {
			return nil, fmt.Errorf("scene: %s: %w", extLights, err)
		}
		if err := setItems(ext, "lights", lights); err != nil {
			return nil, err
		}
		if exts[extLights], err = json.Marshal(ext); err != nil {
			return nil, err
		}
		if doc["extensions"], err = json.Marshal(exts); err != nil {
			return nil, err
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return scenecore1.PackGLB(out, bin), nil
}

const extLights = "KHR_lights_punctual"

// setItems replaces the items of the JSON array doc[key] at the indices of items.
func setItems(doc map[string]json.RawMessage, key string, items map[int]any) error {
	if len(items) == 0 {
		return nil
	}
	var list []json.RawMessage
	err := json.Unmarshal(doc[key], &list)
	for i, item := range items {
		if err == nil {
			list[i], err = json.Marshal(item)
		}
	}
	if err == nil {
		doc[key], err = json.Marshal(list)
	}
	if err != nil {
		return fmt.Errorf("scene: %s: %w", key, err)
	}
	return nil
}

// gltfCamera is c as glTF JSON.
func gltfCamera(c *gltf.Camera) map[string]any {
	lens := map[string]any{"znear": c.ZNear}
	if c.ZFar > 0 {
		lens["zfar"] = c.ZFar
	}
	if c.Type == gltf.CameraOrthographic {
		lens["xmag"], lens["ymag"] = c.XMag, c.YMag
	} else {
		lens["yfov"] = c.YFOV
		if c.AspectRatio > 0 {
			lens["aspectRatio"] = c.AspectRatio
		}
	}
	return named(c.Name, c.Extras, map[string]any{"type": c.Type, string(c.Type): lens})
}

// gltfLight is l as KHR_lights_punctual JSON.
func gltfLight(l *gltf.Light) map[string]any {
	out := map[string]any{"type": l.Type, "color": l.Color, "intensity": l.Intensity}
	if l.Range > 0 {
		out["range"] = l.Range
	}
	if l.Type == gltf.LightSpot {
		out["spot"] = map[string]any{"innerConeAngle": l.InnerCone, "outerConeAngle": l.OuterCone}
	}
	return named(l.Name, l.Extras, out)
}

// named sets the name and extras of the glTF object out, each when it has one, and returns out.
func named(name string, extras json.RawMessage, out map[string]any) map[string]any {
	if name != "" {
		out["name"] = name
	}
	if len(extras) > 0 {
		out["extras"] = extras
	}
	return out
}
