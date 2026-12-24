package sceneimport

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// blendScene is one scene of a .blend file as readBlendScene reads it.
type blendScene struct {
	name  string
	b     *scenemodel.Built
	anims []scenemodel.GLBAnimation
	rep   Report
	bi    *blendImport
	// keep holds the nodes the export keeps though they draw nothing.
	keep map[*scene3d.Node]bool
	// skins are the skins of the armatures no mesh deforms, which addArmatureSkins adds.
	skins []armatureSkin
	// extras are the custom properties written outside the built scene, nil without BlendOptions.Extras.
	extras *blendExtras
}

// sceneReport is the report of a scene of a .blend file other than the active one.
type sceneReport struct {
	name string
	rep  Report
}

// unplayed opens the report of an action no object of a scene plays (blendImport.armatureActions).
const unplayed = "no object plays the action"

// addSceneReports adds to rep, the active scene's report, the clips the other scenes add and what they leave out that it does not already say, each naming its scene; an action one scene leaves out because none of its objects play it is not reported when another scene plays it.
func addSceneReports(rep *Report, others []sceneReport) {
	clips := map[string]bool{}
	for _, c := range rep.Clips {
		clips[c] = true
	}
	for _, o := range others {
		for _, c := range o.rep.Clips {
			if !clips[c] {
				clips[c] = true
				rep.Clips = append(rep.Clips, c)
			}
		}
	}
	keep := func(d Drop) bool {
		return d.Kind != "animation" || !strings.HasPrefix(d.Detail, unplayed) || !clips[d.Target]
	}
	seen := map[Drop]bool{}
	kept := rep.Dropped[:0]
	for _, d := range rep.Dropped {
		seen[d] = true
		if keep(d) {
			kept = append(kept, d)
		}
	}
	rep.Dropped = kept
	for _, o := range others {
		for _, d := range o.rep.Dropped {
			if seen[d] || !keep(d) {
				continue
			}
			seen[d] = true
			d.Detail = fmt.Sprintf("in scene %s, %s", o.name, d.Detail)
			rep.Dropped = append(rep.Dropped, d)
		}
	}
}

// exportBlendScenes writes the scenes of a .blend file, parts, the active one first, as one GLB with a glTF scene for each, named after it, in the order of order, Blender's, as Blender's glTF exporter writes every scene of a file by default (io_scene_gltf2/blender/exp/gather.py, gather_gltf2); the active scene is its default scene, and an empty scene is written with its name alone. The scenes share the meshes and materials they hold alike (shareParts), as the exporter writes the mesh and material data of an object two scenes share once. The points of each scene's point clouds and curves and its light, camera and material clips are added to the written GLB, among the nodes of its own glTF scene.
func exportBlendScenes(parts []*blendScene, order []string) ([]byte, error) {
	scenes := parts
	b := parts[0].b
	if len(parts) > 1 {
		scenes = nil
		for _, name := range order {
			if i := slices.IndexFunc(parts, func(p *blendScene) bool { return p.name == name }); i >= 0 {
				scenes = append(scenes, parts[i])
			}
		}
		b = mergeScenes(parts)
	}
	// The scene's lights go into the GLB in glTF's units, as lightDoc converts them; a skinned mesh stays on its object's node, under its name and parent, as Blender's glTF exporter writes it.
	opts := scenemodel.ExportOptions{Cameras: true, Lights: true, KeepSkinnedInPlace: true}
	for i, p := range scenes {
		if p == parts[0] {
			opts.DefaultScene = i
		}
		s := scenemodel.GLBScene{Name: p.name, Nodes: p.b.Layers["main"].Children()}
		if p.extras != nil {
			s.Extras = p.extras.scene
		}
		opts.Scenes = append(opts.Scenes, s)
	}
	keep := map[*scene3d.Node]bool{}
	for _, p := range parts {
		opts.Animations = append(opts.Animations, p.anims...)
		maps.Copy(keep, p.keep)
		if p.extras != nil {
			opts.NodeExtras, opts.ResourceExtras = true, true
		}
	}
	opts.KeepNodes = func(n *scene3d.Node) bool { return keep[n] }
	var buf bytes.Buffer
	if err := scenemodel.ExportGLB(b, &buf, opts); err != nil {
		return nil, fmt.Errorf("scene: write the .blend scene as GLB: %w", err)
	}
	glb := buf.Bytes()
	var err error
	var scopes []map[int]bool
	if len(scenes) > 1 {
		if scopes, err = sceneNodes(glb); err != nil {
			return nil, err
		}
	}
	for i, p := range scenes {
		var scope map[int]bool
		if scopes != nil {
			scope = scopes[i]
		}
		var drops []Drop
		if glb, drops, err = addPointPrimitives(glb, p.bi.bd.points, p.bi.bd.point, scope); err != nil {
			return nil, fmt.Errorf("scene: add the .blend point clouds: %w", err)
		}
		p.rep.Dropped = append(p.rep.Dropped, drops...)
		if glb, err = addArmatureSkins(glb, p.skins, scope); err != nil {
			return nil, fmt.Errorf("scene: add the skins of the .blend armatures no mesh deforms: %w", err)
		}
		var actions map[string]json.RawMessage
		if p.extras != nil {
			actions = p.extras.actions
		}
		if glb, err = addPointerClips(glb, p.bi.ptrClips, scope, actions); err != nil {
			return nil, fmt.Errorf("scene: add the .blend light, camera and material animation: %w", err)
		}
	}
	return glb, nil
}

// mergeScenes returns one built scene holding the scenes parts were built into apart, for ExportGLB to write with a glTF scene for each: every scene's node tree a layer of its own, and the meshes and materials of their parts numbered anew over all of them (shareParts).
func mergeScenes(parts []*blendScene) *scenemodel.Built {
	out := &scenemodel.Built{Layers: map[string]*scene3d.Node{}, Objects: map[string]*scene3d.Node{}}
	for i, p := range parts {
		out.Layers[strconv.Itoa(i)] = p.b.Layers["main"]
		for _, id := range slices.Sorted(maps.Keys(p.b.Objects)) {
			if _, ok := out.Objects[id]; !ok {
				out.Objects[id] = p.b.Objects[id]
			}
		}
		out.Drawables = append(out.Drawables, p.b.Drawables...)
		out.Cameras = append(out.Cameras, p.b.Cameras...)
		out.Lights = append(out.Lights, p.b.Lights...)
		out.Meshes += p.b.Meshes
	}
	shareParts(out.Drawables)
	return out
}

// shareParts numbers the meshes and materials of the parts of ds, built for scenes read apart, so that parts whose meshes or materials hold the same values share a MeshID or MaterialID, which ExportGLB writes one mesh and material for.
func shareParts(ds []*scenemodel.Drawable) {
	ids := map[[sha256.Size]byte]uint32{}
	id := func(kind byte, v any) uint32 {
		h := sha256.New()
		h.Write([]byte{kind})
		hashValue(h, reflect.ValueOf(v))
		var key [sha256.Size]byte
		h.Sum(key[:0])
		if i, ok := ids[key]; ok {
			return i
		}
		ids[key] = uint32(len(ids) + 1)
		return ids[key]
	}
	for _, d := range ds {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			p.MeshID = id('m', p.Mesh)
			p.MaterialID = id('t', p.Material)
		}
	}
}

// hashValue writes the value v holds to h, following pointers and interfaces, so values built apart that hold the same data write the same bytes; a function or channel writes its address.
func hashValue(h hash.Hash, v reflect.Value) {
	var buf [8]byte
	put := func(x uint64) {
		binary.LittleEndian.PutUint64(buf[:], x)
		h.Write(buf[:])
	}
	switch v.Kind() {
	case reflect.Invalid:
		put(0)
	case reflect.Bool:
		if v.Bool() {
			put(1)
		} else {
			put(0)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		put(uint64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		put(v.Uint())
	case reflect.Float32, reflect.Float64:
		put(math.Float64bits(v.Float()))
	case reflect.Complex64, reflect.Complex128:
		put(math.Float64bits(real(v.Complex())))
		put(math.Float64bits(imag(v.Complex())))
	case reflect.String:
		put(uint64(v.Len()))
		h.Write([]byte(v.String()))
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			put(math.MaxUint64)
			return
		}
		put(uint64(v.Len()))
		if v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8 {
			h.Write(v.Bytes())
			return
		}
		if v.CanInterface() && binary.Size(reflect.Zero(v.Type().Elem()).Interface()) > 0 {
			_ = binary.Write(h, binary.LittleEndian, v.Interface())
			return
		}
		for i := range v.Len() {
			hashValue(h, v.Index(i))
		}
	case reflect.Map:
		if v.IsNil() {
			put(math.MaxUint64)
			return
		}
		put(uint64(v.Len()))
		type entry struct {
			key []byte
			val reflect.Value
		}
		var entries []entry
		for it := v.MapRange(); it.Next(); {
			kh := sha256.New()
			hashValue(kh, it.Key())
			entries = append(entries, entry{kh.Sum(nil), it.Value()})
		}
		slices.SortFunc(entries, func(a, b entry) int { return bytes.Compare(a.key, b.key) })
		for _, e := range entries {
			h.Write(e.key)
			hashValue(h, e.val)
		}
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			put(0)
			return
		}
		put(1)
		if v.Kind() == reflect.Interface {
			h.Write([]byte(v.Elem().Type().String()))
		}
		hashValue(h, v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			hashValue(h, v.Field(i))
		}
	default:
		put(uint64(v.Pointer()))
	}
}

// sceneNodes returns the indices of the nodes under the roots of each glTF scene of glb.
func sceneNodes(glb []byte) ([]map[int]bool, error) {
	g, err := splitGLB(glb)
	if err != nil {
		return nil, err
	}
	var scenes []struct {
		Nodes []int `json:"nodes"`
	}
	var nodes []struct {
		Children []int `json:"children"`
	}
	for key, dst := range map[string]any{"scenes": &scenes, "nodes": &nodes} {
		if raw, ok := g.doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("GLB %s: %w", key, err)
			}
		}
	}
	out := make([]map[int]bool, len(scenes))
	for si, s := range scenes {
		in := map[int]bool{}
		var mark func(i int)
		mark = func(i int) {
			if i < 0 || i >= len(nodes) || in[i] {
				return
			}
			in[i] = true
			for _, c := range nodes[i].Children {
				mark(c)
			}
		}
		for _, r := range s.Nodes {
			mark(r)
		}
		out[si] = in
	}
	return out, nil
}
