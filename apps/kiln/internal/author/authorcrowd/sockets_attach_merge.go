package authorcrowd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
)

// attachExtensions are the glTF extensions appendModel carries over from an attached model: the ones that refer to nothing by index or whose indices it moves. Material extensions, KHR_materials_* and VRMC_materials_*, are carried over too.
var attachExtensions = map[string]bool{
	"EXT_lightmap":               true,
	"EXT_mesh_gpu_instancing":    true,
	"EXT_meshopt_compression":    true,
	"EXT_texture_avif":           true,
	"EXT_texture_webp":           true,
	"KHR_animation_pointer":      true,
	"KHR_draco_mesh_compression": true,
	"KHR_lights_punctual":        true,
	"KHR_mesh_quantization":      true,
	"KHR_meshopt_compression":    true,
	"KHR_node_visibility":        true,
	"KHR_texture_basisu":         true,
	"KHR_texture_transform":      true,
	"MOZ_lightmap":               true,
	"MSFT_lod":                   true,
	"MSFT_texture_dds":           true,
}

func attachCarries(ext string) bool {
	return attachExtensions[ext] || strings.HasPrefix(ext, "KHR_materials_") || strings.HasPrefix(ext, "VRMC_materials_")
}

// attachSections are the arrays of a glTF document whose objects an attached model adds to.
var attachSections = []string{"accessors", "animations", "bufferViews", "buffers", "cameras", "images", "materials", "meshes", "nodes", "samplers", "skins", "textures"}

// modelAppender adds the objects of one glTF document after those of another. Every index the added objects hold moves up by the number of objects of its kind that were there, so nothing the document held changes.
type modelAppender struct {
	// base is how many objects of each section the document held, and of the KHR_lights_punctual lights and KHR_materials_variants variants under those names.
	base map[string]int
	// binMerged reports that the model's binary chunk follows the document's in buffer 0, from binOffset.
	binMerged bool
	binOffset int
	dropped   map[string]bool
}

// decodeObjects decodes a glTF array of objects, keeping its numbers as they are written.
func decodeObjects(raw json.RawMessage) ([]map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out []map[string]any
	return out, dec.Decode(&out)
}

func rawList(raw json.RawMessage) ([]json.RawMessage, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var out []json.RawMessage
	return out, json.Unmarshal(raw, &out)
}

// appendModel adds every object of the glTF document src, whose binary chunk is bin, after those of g, its nodes under no parent yet, and returns the index its first node has there and the extensions it left out. name is what a clip of src is prefixed with when g has a clip of that name.
func (g *GlbSocketDoc) appendModel(src map[string]json.RawMessage, bin []byte, name string) (firstNode int, dropped []string, err error) {
	a := &modelAppender{base: map[string]int{}, dropped: map[string]bool{}}
	host := map[string][]json.RawMessage{}
	add := map[string][]map[string]any{}
	for _, s := range attachSections {
		if s == "nodes" {
			host[s] = g.RawNodes
		} else if host[s], err = rawList(g.Doc[s]); err != nil {
			return 0, nil, fmt.Errorf("parse GLB %s: %w", s, err)
		}
		a.base[s] = len(host[s])
		if add[s], err = decodeObjects(src[s]); err != nil {
			return 0, nil, fmt.Errorf("parse its %s: %w", s, err)
		}
	}

	if add["buffers"], err = a.placeBuffers(g, host, add["buffers"], bin); err != nil {
		return 0, nil, err
	}
	if err := a.appendRootLists(g, src); err != nil {
		return 0, nil, err
	}
	a.renameClips(host["animations"], add["animations"], name)
	for _, s := range attachSections {
		for _, o := range add[s] {
			a.move(s, o)
		}
	}
	if err := a.mergeExtensionNames(g, src); err != nil {
		return 0, nil, err
	}
	for _, s := range attachSections {
		if len(add[s]) == 0 && s != "buffers" {
			continue
		}
		list := host[s]
		for _, o := range add[s] {
			raw, err := json.Marshal(o)
			if err != nil {
				return 0, nil, err
			}
			list = append(list, raw)
		}
		if s == "nodes" {
			g.RawNodes = list
			continue
		}
		if len(list) == 0 {
			continue
		}
		if g.Doc[s], err = json.Marshal(list); err != nil {
			return 0, nil, err
		}
	}
	if err := g.viewNodes(a.base["nodes"]); err != nil {
		return 0, nil, err
	}
	return a.base["nodes"], slices.Sorted(maps.Keys(a.dropped)), nil
}

// viewNodes parses the raw nodes from index first on into g.Nodes.
func (g *GlbSocketDoc) viewNodes(first int) error {
	g.Nodes = g.Nodes[:first]
	for i, raw := range g.RawNodes[first:] {
		var view authormeshislands.GlbNodeView
		if err := json.Unmarshal(raw, &view); err != nil {
			return fmt.Errorf("parse GLB node %d: %w", first+i, err)
		}
		g.Nodes = append(g.Nodes, view)
	}
	g.rebuildParents()
	return nil
}

// placeBuffers puts the model's binary chunk after the document's and returns the buffers left to add.
func (a *modelAppender) placeBuffers(g *GlbSocketDoc, host map[string][]json.RawMessage, buffers []map[string]any, bin []byte) ([]map[string]any, error) {
	for i, b := range buffers {
		uri, ok := b["uri"].(string)
		if ok && !strings.HasPrefix(uri, "data:") {
			return nil, fmt.Errorf("its buffer %d is the separate file %q; kiln convert packs it into one .glb", i, uri)
		}
	}
	if len(buffers) == 0 || buffers[0]["uri"] != nil || len(bin) == 0 {
		return buffers, nil
	}
	if a.base["buffers"] > 0 && len(g.Bin) == 0 {
		// The document keeps its data in buffers of its own, so there is no chunk to add to.
		buffers[0]["uri"] = "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(bin)
		buffers[0]["byteLength"] = len(bin)
		return buffers, nil
	}
	for len(g.Bin)%4 != 0 {
		g.Bin = append(g.Bin, 0)
	}
	a.binMerged, a.binOffset = true, len(g.Bin)
	g.Bin = append(g.Bin, bin...)
	first := map[string]json.RawMessage{}
	if a.base["buffers"] > 0 {
		if err := json.Unmarshal(host["buffers"][0], &first); err != nil {
			return nil, fmt.Errorf("parse GLB buffer 0: %w", err)
		}
	}
	first["byteLength"] = json.RawMessage(strconv.Itoa(len(g.Bin)))
	raw, err := json.Marshal(first)
	if err != nil {
		return nil, err
	}
	if a.base["buffers"] == 0 {
		host["buffers"] = []json.RawMessage{raw}
		a.base["buffers"] = 1
	} else {
		host["buffers"][0] = raw
	}
	return buffers[1:], nil
}

// appendRootLists adds the model's lights and material variants to the document's and notes the other root extensions it leaves out.
func (a *modelAppender) appendRootLists(g *GlbSocketDoc, src map[string]json.RawMessage) error {
	var from, to map[string]json.RawMessage
	if raw := src["extensions"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &from); err != nil {
			return fmt.Errorf("parse its extensions: %w", err)
		}
	}
	if raw := g.Doc["extensions"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &to); err != nil {
			return fmt.Errorf("parse GLB extensions: %w", err)
		}
	}
	lists := map[string]string{"KHR_lights_punctual": "lights", "KHR_materials_variants": "variants"}
	changed := false
	for _, ext := range slices.Sorted(maps.Keys(from)) {
		key, ok := lists[ext]
		if !ok {
			a.dropped[ext] = true
			continue
		}
		var added, dst map[string]json.RawMessage
		if err := json.Unmarshal(from[ext], &added); err != nil {
			return fmt.Errorf("parse its %s: %w", ext, err)
		}
		if raw := to[ext]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &dst); err != nil {
				return fmt.Errorf("parse GLB %s: %w", ext, err)
			}
		}
		more, err := rawList(added[key])
		if err != nil {
			return fmt.Errorf("parse its %s: %w", ext, err)
		}
		list, err := rawList(dst[key])
		if err != nil {
			return fmt.Errorf("parse GLB %s: %w", ext, err)
		}
		a.base[key] = len(list)
		if len(more) == 0 {
			continue
		}
		if dst == nil {
			dst = map[string]json.RawMessage{}
		}
		if to == nil {
			to = map[string]json.RawMessage{}
		}
		if dst[key], err = json.Marshal(append(list, more...)); err != nil {
			return err
		}
		if to[ext], err = json.Marshal(dst); err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	raw, err := json.Marshal(to)
	if err != nil {
		return err
	}
	g.Doc["extensions"] = raw
	return nil
}

// mergeExtensionNames adds the extensions the model uses and requires to the document's lists. It fails when the model requires one that was left out.
func (a *modelAppender) mergeExtensionNames(g *GlbSocketDoc, src map[string]json.RawMessage) error {
	for _, key := range []string{"extensionsRequired", "extensionsUsed"} {
		var have, more []string
		if raw := g.Doc[key]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &have); err != nil {
				return fmt.Errorf("parse GLB %s: %w", key, err)
			}
		}
		if raw := src[key]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &more); err != nil {
				return fmt.Errorf("parse its %s: %w", key, err)
			}
		}
		n := len(have)
		for _, ext := range more {
			if !attachCarries(ext) {
				if key == "extensionsRequired" {
					return fmt.Errorf("it requires the glTF extension %s, which cannot be carried over", ext)
				}
				continue
			}
			if !slices.Contains(have, ext) {
				have = append(have, ext)
			}
		}
		if len(have) == n {
			continue
		}
		raw, err := json.Marshal(have)
		if err != nil {
			return err
		}
		g.Doc[key] = raw
	}
	return nil
}

// renameClips prefixes the clips of the model that share a name with one the document has.
func (a *modelAppender) renameClips(have []json.RawMessage, clips []map[string]any, prefix string) {
	taken := map[string]bool{}
	for _, raw := range have {
		var v struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &v) == nil {
			taken[v.Name] = true
		}
	}
	for _, c := range clips {
		name, _ := c["name"].(string)
		if taken[name] {
			name = freeName(strings.TrimSuffix(prefix+"_"+name, "_"), func(s string) bool { return taken[s] })
			c["name"] = name
		}
		taken[name] = true
	}
}

// freeName is name, or name with the first of _2, _3 and so on that is not taken.
func freeName(name string, taken func(string) bool) string {
	if !taken(name) {
		return name
	}
	for i := 2; ; i++ {
		if s := fmt.Sprintf("%s_%d", name, i); !taken(s) {
			return s
		}
	}
}

// index moves the index m holds under key into section up.
func (a *modelAppender) index(m map[string]any, key, section string) {
	if i, ok := jsonInt(m[key]); ok {
		m[key] = i + a.base[section]
	}
}

// indices moves every index of the list v into section up.
func (a *modelAppender) indices(v any, section string) {
	list, _ := v.([]any)
	for k := range list {
		if i, ok := jsonInt(list[k]); ok {
			list[k] = i + a.base[section]
		}
	}
}

// attributes moves the accessor of every vertex attribute of v up.
func (a *modelAppender) attributes(v any) {
	m, _ := v.(map[string]any)
	for k := range m {
		a.index(m, k, "accessors")
	}
}

func jsonInt(v any) (int, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(n.String())
	return i, err == nil
}

func object(m map[string]any, key string) map[string]any {
	o, _ := m[key].(map[string]any)
	return o
}

func objects(m map[string]any, key string) []map[string]any {
	list, _ := m[key].([]any)
	var out []map[string]any
	for _, v := range list {
		if o, ok := v.(map[string]any); ok {
			out = append(out, o)
		}
	}
	return out
}

// move moves up the indices an object of section holds.
func (a *modelAppender) move(section string, o map[string]any) {
	ext := a.extensions(o)
	switch section {
	case "accessors":
		a.index(o, "bufferView", "bufferViews")
		sparse := object(o, "sparse")
		a.index(object(sparse, "indices"), "bufferView", "bufferViews")
		a.index(object(sparse, "values"), "bufferView", "bufferViews")
	case "bufferViews":
		a.bufferRef(o)
		a.bufferRef(object(ext, "EXT_meshopt_compression"))
		a.bufferRef(object(ext, "KHR_meshopt_compression"))
	case "images":
		a.index(o, "bufferView", "bufferViews")
	case "textures":
		a.index(o, "source", "images")
		a.index(o, "sampler", "samplers")
		for name := range ext {
			a.index(object(ext, name), "source", "images")
		}
	case "materials":
		a.textures(o)
		for _, l := range []map[string]any{object(ext, "MOZ_lightmap"), object(ext, "EXT_lightmap"), object(object(o, "extras"), "lightmap")} {
			a.index(l, "index", "textures")
			a.index(l, "texture", "textures")
		}
		a.indices(object(ext, "MSFT_lod")["ids"], "materials")
	case "meshes":
		for _, p := range objects(o, "primitives") {
			ext := a.extensions(p)
			a.attributes(p["attributes"])
			a.index(p, "indices", "accessors")
			a.index(p, "material", "materials")
			for _, t := range objects(p, "targets") {
				a.attributes(t)
			}
			a.index(object(ext, "KHR_draco_mesh_compression"), "bufferView", "bufferViews")
			for _, m := range objects(object(ext, "KHR_materials_variants"), "mappings") {
				a.index(m, "material", "materials")
				a.indices(m["variants"], "variants")
			}
		}
	case "nodes":
		a.indices(o["children"], "nodes")
		a.index(o, "mesh", "meshes")
		a.index(o, "camera", "cameras")
		a.index(o, "skin", "skins")
		a.index(object(ext, "KHR_lights_punctual"), "light", "lights")
		a.attributes(object(ext, "EXT_mesh_gpu_instancing")["attributes"])
		a.indices(object(ext, "MSFT_lod")["ids"], "nodes")
	case "skins":
		a.index(o, "inverseBindMatrices", "accessors")
		a.index(o, "skeleton", "nodes")
		a.indices(o["joints"], "nodes")
	case "animations":
		for _, s := range objects(o, "samplers") {
			a.index(s, "input", "accessors")
			a.index(s, "output", "accessors")
		}
		for _, c := range objects(o, "channels") {
			t := object(c, "target")
			a.index(t, "node", "nodes")
			if p := object(a.extensions(t), "KHR_animation_pointer"); p != nil {
				s, _ := p["pointer"].(string)
				p["pointer"] = a.pointer(s)
			}
		}
	}
}

// extensions removes from o the extensions appendModel does not carry over, notes them, and returns the rest.
func (a *modelAppender) extensions(o map[string]any) map[string]any {
	ext := object(o, "extensions")
	for name := range ext {
		if !attachCarries(name) {
			delete(ext, name)
			a.dropped[name] = true
		}
	}
	if ext != nil && len(ext) == 0 {
		delete(o, "extensions")
	}
	return ext
}

// bufferRef moves the buffer that v, a buffer view or its compressed form, reads up, or into the shared binary chunk.
func (a *modelAppender) bufferRef(v map[string]any) {
	i, ok := jsonInt(v["buffer"])
	if !ok {
		return
	}
	switch {
	case !a.binMerged:
		v["buffer"] = i + a.base["buffers"]
	case i == 0:
		offset, _ := jsonInt(v["byteOffset"])
		v["buffer"], v["byteOffset"] = 0, offset+a.binOffset
	default:
		v["buffer"] = i - 1 + a.base["buffers"]
	}
}

// textures moves the texture of every texture reference in v, a material or a part of one, up: glTF and its extensions name each of them <something>Texture.
func (a *modelAppender) textures(v any) {
	switch v := v.(type) {
	case map[string]any:
		for key, child := range v {
			if key == "extras" {
				continue
			}
			if ref, ok := child.(map[string]any); ok && strings.HasSuffix(key, "Texture") {
				a.index(ref, "index", "textures")
			}
			a.textures(child)
		}
	case []any:
		for _, child := range v {
			a.textures(child)
		}
	}
}

// pointer moves the index in the KHR_animation_pointer target p up.
func (a *modelAppender) pointer(p string) string {
	parts := strings.Split(p, "/")
	at := 1
	if len(parts) > 3 && parts[1] == "extensions" {
		at = 3
	}
	if len(parts) <= at+1 {
		return p
	}
	base, ok := a.base[parts[at]]
	i, err := strconv.Atoi(parts[at+1])
	if !ok || err != nil {
		return p
	}
	parts[at+1] = strconv.Itoa(i + base)
	return strings.Join(parts, "/")
}
