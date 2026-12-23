package sceneimport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// blendScenePart is one Blender scene converted to a GLB of its own.
type blendScenePart struct {
	name string
	glb  []byte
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

// glbKinds are the arrays of a glTF document whose elements others index or that join of several scenes concatenates; lights and variants stand for the arrays of the KHR_lights_punctual and KHR_materials_variants root extensions.
var glbKinds = []string{"nodes", "animations", "skins", "meshes", "materials", "textures", "images", "samplers", "accessors", "bufferViews", "cameras", "lights", "variants"}

// shared are the kinds joinScenes writes once when two scenes hold identical elements of them, as Blender's glTF exporter writes the mesh, material, camera or light data of an object two scenes share once, each after the kinds its elements index, so elements that differed only in which copy of an identical element they indexed become identical too; nodes, skins and animations stay one per scene, as the exporter writes them.
var shared = []string{"bufferViews", "accessors", "images", "samplers", "textures", "materials", "variants", "meshes", "cameras", "lights"}

// joinScenes writes the scenes of a .blend file, each converted to a GLB of its own, as one GLB with a glTF scene for each, named after it and in the order of order, Blender's, as Blender's glTF exporter writes every scene of a file by default (io_scene_gltf2/blender/exp/gather.py, gather_gltf2); the first part, the active scene, is its default scene. The parts' elements follow one another in the order of parts, so the first part keeps its indices, and the meshes, materials, textures, images, samplers, accessors, buffer views, cameras, lights and material variants two parts hold identically are written once. NSGo Game's ExportGLB writes a single glTF scene named "Scene" (scenemodel/export_glb.go, exportGLTFRoot.Scenes), which joinScenes renames after the Blender scene also when the file has one.
func joinScenes(parts []blendScenePart, order []string) ([]byte, error) {
	if len(parts) == 1 {
		return renameScene(parts[0].glb, parts[0].name)
	}
	out := map[string]any{}
	lists := map[string][]any{}
	var bin []byte
	var sceneNodes [][]any
	var sceneExtras []any
	used, required := map[string]bool{}, map[string]bool{}
	for pi, p := range parts {
		g, err := splitGLB(p.glb)
		if err != nil {
			return nil, err
		}
		doc, err := decodeGLTF(g.doc)
		if err != nil {
			return nil, err
		}
		if pi == 0 {
			for k, v := range doc {
				switch k {
				case "scene", "scenes", "buffers", "extensionsUsed", "extensionsRequired":
				default:
					out[k] = v
				}
			}
		}
		for _, k := range glbKinds {
			off := len(lists[k])
			remapRefs(doc, k, func(i int) int { return i + off })
		}
		// The binary chunk is padded to 16 bytes, so every buffer view keeps its alignment.
		for len(bin)%16 != 0 {
			bin = append(bin, 0)
		}
		base := len(bin)
		bin = append(bin, g.bin...)
		for _, bv := range glbList(doc, "bufferViews") {
			if v, ok := bv.(map[string]any); ok {
				v["byteOffset"] = json.Number(strconv.Itoa(glbIndex(v["byteOffset"]) + base))
				v["buffer"] = json.Number("0")
			}
		}
		for _, k := range glbKinds {
			lists[k] = append(lists[k], glbList(doc, k)...)
		}
		var roots, extras any
		if scs := glbList(doc, "scenes"); len(scs) > 0 {
			if sc, ok := scs[0].(map[string]any); ok {
				roots, extras = sc["nodes"], sc["extras"]
			}
		}
		l, _ := roots.([]any)
		sceneNodes = append(sceneNodes, l)
		sceneExtras = append(sceneExtras, extras)
		for _, k := range glbStrings(doc["extensionsUsed"]) {
			used[k] = true
		}
		for _, k := range glbStrings(doc["extensionsRequired"]) {
			required[k] = true
		}
	}
	for k, l := range lists {
		setGLBList(out, k, l)
	}
	for _, k := range shared {
		shareIdentical(out, k, bin)
	}
	bin = packBufferViews(out, bin)
	var scenes []any
	active := 0
	for _, name := range order {
		pi := slices.IndexFunc(parts, func(p blendScenePart) bool { return p.name == name })
		if pi < 0 {
			continue
		}
		if pi == 0 {
			active = len(scenes)
		}
		sc := map[string]any{"name": name}
		// Blender's glTF exporter writes an empty scene without nodes, as glTF requires at least one where it has the property.
		if len(sceneNodes[pi]) > 0 {
			sc["nodes"] = sceneNodes[pi]
		}
		if sceneExtras[pi] != nil {
			sc["extras"] = sceneExtras[pi]
		}
		scenes = append(scenes, sc)
	}
	out["scenes"] = scenes
	out["scene"] = json.Number(strconv.Itoa(active))
	if len(bin) > 0 {
		out["buffers"] = []any{map[string]any{"byteLength": json.Number(strconv.Itoa(len(bin)))}}
	} else {
		delete(out, "buffers")
	}
	if len(used) > 0 {
		out["extensionsUsed"] = slices.Sorted(maps.Keys(used))
	}
	if len(required) > 0 {
		out["extensionsRequired"] = slices.Sorted(maps.Keys(required))
	}
	return encodeGLTF(out, bin)
}

// renameScene names glb's default scene name.
func renameScene(glb []byte, name string) ([]byte, error) {
	if name == "" {
		return glb, nil
	}
	g, err := splitGLB(glb)
	if err != nil {
		return nil, err
	}
	var scenes []map[string]json.RawMessage
	if err := json.Unmarshal(g.doc["scenes"], &scenes); err != nil || len(scenes) == 0 {
		return glb, nil
	}
	raw, err := json.Marshal(name)
	if err != nil {
		return nil, err
	}
	scenes[0]["name"] = raw
	if g.doc["scenes"], err = json.Marshal(scenes); err != nil {
		return nil, err
	}
	return g.join()
}

// decodeGLTF decodes a glTF document's top-level properties, keeping numbers as they were written.
func decodeGLTF(doc map[string]json.RawMessage) (map[string]any, error) {
	out := make(map[string]any, len(doc))
	for k, raw := range doc {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		var v any
		if err := d.Decode(&v); err != nil {
			return nil, fmt.Errorf("GLB %s: %w", k, err)
		}
		out[k] = v
	}
	return out, nil
}

func encodeGLTF(doc map[string]any, bin []byte) ([]byte, error) {
	g := &glbChunks{doc: map[string]json.RawMessage{}, bin: bin}
	for k, v := range doc {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		g.doc[k] = raw
	}
	return g.join()
}

// glbList returns the elements of kind in doc, a top-level array or that of a root extension.
func glbList(doc map[string]any, kind string) []any {
	switch kind {
	case "lights", "variants":
		ext, _ := doc["extensions"].(map[string]any)
		name := map[string]string{"lights": "KHR_lights_punctual", "variants": "KHR_materials_variants"}[kind]
		e, _ := ext[name].(map[string]any)
		l, _ := e[kind].([]any)
		return l
	}
	l, _ := doc[kind].([]any)
	return l
}

func setGLBList(doc map[string]any, kind string, l []any) {
	switch kind {
	case "lights", "variants":
		name := map[string]string{"lights": "KHR_lights_punctual", "variants": "KHR_materials_variants"}[kind]
		ext, _ := doc["extensions"].(map[string]any)
		if len(l) == 0 {
			if ext != nil {
				delete(ext, name)
				if len(ext) == 0 {
					delete(doc, "extensions")
				}
			}
			return
		}
		if ext == nil {
			ext = map[string]any{}
			doc["extensions"] = ext
		}
		e, _ := ext[name].(map[string]any)
		if e == nil {
			e = map[string]any{}
			ext[name] = e
		}
		e[kind] = l
		return
	}
	if len(l) == 0 {
		delete(doc, kind)
		return
	}
	doc[kind] = l
}

func glbStrings(v any) []string {
	l, _ := v.([]any)
	var out []string
	for _, s := range l {
		if s, ok := s.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// glbIndex reads an index or byte offset, 0 when absent.
func glbIndex(v any) int {
	n, _ := v.(json.Number)
	i, _ := strconv.Atoi(string(n))
	return i
}

func glbObjects(l []any) []map[string]any {
	out := make([]map[string]any, 0, len(l))
	for _, v := range l {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func glbObject(m map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		m, _ = m[k].(map[string]any)
	}
	return m
}

// remapRefs replaces every index doc holds into its elements of kind with what f returns for it.
func remapRefs(doc map[string]any, kind string, f func(int) int) {
	one := func(m map[string]any, key string) {
		if m == nil {
			return
		}
		if _, ok := m[key].(json.Number); ok {
			m[key] = json.Number(strconv.Itoa(f(glbIndex(m[key]))))
		}
	}
	many := func(m map[string]any, key string) {
		if m == nil {
			return
		}
		l, _ := m[key].([]any)
		for i, v := range l {
			if _, ok := v.(json.Number); ok {
				l[i] = json.Number(strconv.Itoa(f(glbIndex(v))))
			}
		}
	}
	values := func(m map[string]any) {
		for k := range m {
			one(m, k)
		}
	}
	nodes := glbObjects(glbList(doc, "nodes"))
	meshes := glbObjects(glbList(doc, "meshes"))
	var prims []map[string]any
	for _, m := range meshes {
		prims = append(prims, glbObjects(asList(m["primitives"]))...)
	}
	anims := glbObjects(glbList(doc, "animations"))
	switch kind {
	case "nodes":
		for _, s := range glbObjects(glbList(doc, "scenes")) {
			many(s, "nodes")
		}
		for _, n := range nodes {
			many(n, "children")
		}
		for _, s := range glbObjects(glbList(doc, "skins")) {
			many(s, "joints")
			one(s, "skeleton")
		}
		for _, a := range anims {
			for _, c := range glbObjects(asList(a["channels"])) {
				one(glbObject(c, "target"), "node")
			}
		}
	case "meshes":
		for _, n := range nodes {
			one(n, "mesh")
		}
	case "skins":
		for _, n := range nodes {
			one(n, "skin")
		}
	case "cameras":
		for _, n := range nodes {
			one(n, "camera")
		}
	case "lights":
		for _, n := range nodes {
			one(glbObject(n, "extensions", "KHR_lights_punctual"), "light")
		}
	case "accessors":
		for _, p := range prims {
			values(glbObject(p, "attributes"))
			one(p, "indices")
			for _, t := range glbObjects(asList(p["targets"])) {
				values(t)
			}
		}
		for _, s := range glbObjects(glbList(doc, "skins")) {
			one(s, "inverseBindMatrices")
		}
		for _, a := range anims {
			for _, s := range glbObjects(asList(a["samplers"])) {
				one(s, "input")
				one(s, "output")
			}
		}
	case "materials":
		for _, p := range prims {
			one(p, "material")
			for _, mp := range glbObjects(asList(glbObject(p, "extensions", "KHR_materials_variants")["mappings"])) {
				one(mp, "material")
			}
		}
	case "variants":
		for _, p := range prims {
			for _, mp := range glbObjects(asList(glbObject(p, "extensions", "KHR_materials_variants")["mappings"])) {
				many(mp, "variants")
			}
		}
	case "textures":
		// Every texture reference of a material, its core properties' and its extensions', is a textureInfo under a key ending in Texture.
		var walk func(v any)
		walk = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				for k, c := range v {
					if m, ok := c.(map[string]any); ok && strings.HasSuffix(k, "Texture") {
						one(m, "index")
					}
					walk(c)
				}
			case []any:
				for _, c := range v {
					walk(c)
				}
			}
		}
		for _, m := range glbObjects(glbList(doc, "materials")) {
			walk(m)
		}
	case "images":
		for _, t := range glbObjects(glbList(doc, "textures")) {
			one(t, "source")
			for _, e := range glbObject(t, "extensions") {
				if e, ok := e.(map[string]any); ok {
					one(e, "source")
				}
			}
		}
	case "samplers":
		for _, t := range glbObjects(glbList(doc, "textures")) {
			one(t, "sampler")
		}
	case "bufferViews":
		for _, a := range glbObjects(glbList(doc, "accessors")) {
			one(a, "bufferView")
			one(glbObject(a, "sparse", "indices"), "bufferView")
			one(glbObject(a, "sparse", "values"), "bufferView")
		}
		for _, im := range glbObjects(glbList(doc, "images")) {
			one(im, "bufferView")
		}
	}
	// KHR_animation_pointer channels name what they animate by a JSON pointer, its first index that of the element.
	prefix := map[string]string{"nodes": "/nodes/", "meshes": "/meshes/", "materials": "/materials/", "cameras": "/cameras/", "lights": "/extensions/KHR_lights_punctual/lights/"}[kind]
	if prefix == "" {
		return
	}
	for _, a := range anims {
		for _, c := range glbObjects(asList(a["channels"])) {
			e := glbObject(c, "target", "extensions", "KHR_animation_pointer")
			p, _ := e["pointer"].(string)
			if !strings.HasPrefix(p, prefix) {
				continue
			}
			rest := p[len(prefix):]
			end := strings.IndexByte(rest, '/')
			if end < 0 {
				end = len(rest)
			}
			if i, err := strconv.Atoi(rest[:end]); err == nil {
				e["pointer"] = prefix + strconv.Itoa(f(i)) + rest[end:]
			}
		}
	}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// shareIdentical writes the elements of kind in doc that are identical once, keeping the first, and points what indexed the others at it; a buffer view is identical to another when its bytes in bin and its other properties are.
func shareIdentical(doc map[string]any, kind string, bin []byte) {
	l := glbList(doc, kind)
	if len(l) < 2 {
		return
	}
	first := map[string]int{}
	to := make([]int, len(l))
	var kept []any
	for i, v := range l {
		key, err := json.Marshal(v)
		if err != nil {
			to[i] = len(kept)
			kept = append(kept, v)
			continue
		}
		if kind == "bufferViews" {
			if m, ok := v.(map[string]any); ok {
				off, n := glbIndex(m["byteOffset"]), glbIndex(m["byteLength"])
				c := make(map[string]any, len(m))
				for k, x := range m {
					if k != "byteOffset" {
						c[k] = x
					}
				}
				key, _ = json.Marshal(c)
				if off >= 0 && n >= 0 && off+n <= len(bin) {
					key = append(key, bin[off:off+n]...)
				}
			}
		}
		if j, ok := first[string(key)]; ok {
			to[i] = j
			continue
		}
		first[string(key)] = len(kept)
		to[i] = len(kept)
		kept = append(kept, v)
	}
	if len(kept) == len(l) {
		return
	}
	remapRefs(doc, kind, func(i int) int {
		if i >= 0 && i < len(to) {
			return to[i]
		}
		return i
	})
	setGLBList(doc, kind, kept)
}

// packBufferViews returns bin holding only the bytes doc's buffer views take, each at an offset that is a multiple of 16, and sets their offsets to match.
func packBufferViews(doc map[string]any, bin []byte) []byte {
	var out []byte
	for _, v := range glbObjects(glbList(doc, "bufferViews")) {
		off, n := glbIndex(v["byteOffset"]), glbIndex(v["byteLength"])
		for len(out)%16 != 0 {
			out = append(out, 0)
		}
		v["byteOffset"] = json.Number(strconv.Itoa(len(out)))
		if off >= 0 && n >= 0 && off+n <= len(bin) {
			out = append(out, bin[off:off+n]...)
		}
	}
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return out
}
