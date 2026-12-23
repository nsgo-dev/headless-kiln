package sceneimport

import (
	"encoding/binary"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// extrasBlackList holds the custom properties Blender's glTF exporter leaves out of extras, and _RNA_UI, where Blender before 3.0 kept the other properties' settings.
var extrasBlackList = map[string]bool{"cycles": true, "cycles_visibility": true, "cycles_curves": true, "glTF2ExportSettings": true, "gltf2_mesh_applied": true, "gltf2_KHR_materials_variants_variants": true, "gltf2_active_variant": true, "gltf2_variant_default_materials": true, "gltf2_variant_mesh_data": true, "_RNA_UI": true}

// The ID property types (IDProperty.type) and string subtypes.
const (
	idpString    = 0
	idpInt       = 1
	idpFloat     = 2
	idpArray     = 5
	idpGroup     = 6
	idpID        = 7
	idpDouble    = 8
	idpIDPArray  = 9
	idpBool      = 10
	idpBytesType = 1
)

// idExtras returns the custom properties of ID v as Blender's glTF exporter writes them to extras, nil when it has none (propExtras).
func idExtras(v blend.Value) map[string]any {
	if !v.Valid() {
		return nil
	}
	id := v.Sub("id")
	return propExtras(id.Get("properties"), id.Get("system_properties"))
}

// propExtras returns ID property groups as Blender's glTF exporter writes them to extras: the custom properties, then the system properties an add-on's properties are kept in, of each group in its order, but those of extrasBlackList; numbers, booleans and strings as they are, arrays and lists as JSON arrays, groups as JSON objects and an ID as its name and Python type. A byte string is left out, as is a group holding one, a property that names no ID, and a number that is not finite, which JSON cannot hold. It returns nil when no property is left.
func propExtras(groups ...blend.Value) map[string]any {
	out := map[string]any{}
	for _, g := range groups {
		if !g.Valid() || g.Int("type") != idpGroup {
			continue
		}
		for _, p := range g.Sub("data").List("group") {
			name := p.String("name")
			if extrasBlackList[name] {
				continue
			}
			if v, ok := idPropValue(p, false); ok && v != nil {
				out[name] = v
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// idPropValue returns ID property p as JSON, false when JSON cannot hold it. Within a group, inGroup, a failure fails the group, as Python's json fails on the whole of it; at the top a list keeps a failed item as null.
func idPropValue(p blend.Value, inGroup bool) (any, bool) {
	f := p.File()
	d := p.Sub("data")
	val, val2 := uint32(d.Int("val")), uint32(d.Int("val2"))
	finite := func(x float64) (any, bool) { return x, !math.IsNaN(x) && !math.IsInf(x, 0) }
	switch p.Int("type") {
	case idpString:
		if p.Int("subtype") == idpBytesType {
			return nil, false
		}
		return d.CString("pointer"), true
	case idpInt:
		return int64(int32(val)), true
	case idpBool:
		return val != 0, true
	case idpFloat:
		return finite(float64(math.Float32frombits(val)))
	case idpDouble:
		return finite(doubleProp(f, val, val2))
	case idpArray:
		return idPropArray(p)
	case idpGroup:
		out := map[string]any{}
		for _, q := range d.List("group") {
			v, ok := idPropValue(q, true)
			if !ok {
				return nil, false
			}
			out[q.String("name")] = v
		}
		return out, true
	case idpID:
		b := f.ResolveID(d.Ptr("pointer"))
		if b == nil {
			return nil, true
		}
		return idRef(f.View(b)), true
	case idpIDPArray:
		b := d.Deref("pointer")
		var out []any
		if b != nil {
			items := f.ElemsAs(b, "IDProperty")
			for _, q := range items[:min(len(items), int(p.Int("len")))] {
				v, ok := idPropValue(q, true)
				if !ok {
					if inGroup {
						return nil, false
					}
					v = nil
				}
				out = append(out, v)
			}
		}
		if out == nil {
			out = []any{}
		}
		return out, true
	}
	return nil, false
}

// idPropArray returns array property p, of integers, floats, doubles or booleans, as a JSON array.
func idPropArray(p blend.Value) (any, bool) {
	f := p.File()
	n := int(p.Int("len"))
	out := make([]any, 0, max(n, 0))
	b := p.Sub("data").Deref("pointer")
	if b == nil || n <= 0 {
		return out, true
	}
	switch p.Int("subtype") {
	case idpInt:
		for _, v := range f.Int32s(b)[:min(n, len(b.Data)/4)] {
			out = append(out, int64(v))
		}
	case idpFloat:
		for _, v := range f.Float32s(b)[:min(n, len(b.Data)/4)] {
			if x := float64(v); math.IsNaN(x) || math.IsInf(x, 0) {
				return nil, false
			}
			out = append(out, float64(v))
		}
	case idpDouble:
		for i := range min(n, len(b.Data)/8) {
			x := math.Float64frombits(f.Order.Uint64(b.Data[i*8:]))
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return nil, false
			}
			out = append(out, x)
		}
	case idpBool:
		for _, c := range b.Data[:min(n, len(b.Data))] {
			out = append(out, c != 0)
		}
	default:
		return nil, false
	}
	return out, true
}

// doubleProp reads a double property's value from its two halves.
func doubleProp(f *blend.File, val, val2 uint32) float64 {
	bits := uint64(val) | uint64(val2)<<32
	if f.Order == binary.BigEndian {
		bits = uint64(val2) | uint64(val)<<32
	}
	return math.Float64frombits(bits)
}

// idTypes are the Python types of IDs by their two-letter code, as the exporter names an ID a property points to; idRef picks the subtype of a light, curve, light probe, node tree or texture.
var idTypes = map[string]string{"OB": "Object", "ME": "Mesh", "MA": "Material", "CA": "Camera", "IM": "Image", "GR": "Collection", "WO": "World", "AC": "Action", "AR": "Armature", "LT": "Lattice", "MB": "MetaBall", "TX": "Text", "SK": "Speaker", "CV": "Curves", "PT": "PointCloud", "VO": "Volume", "PA": "ParticleSettings", "PL": "Palette", "MS": "Mask", "LS": "FreestyleLineStyle", "GP": "GreasePencil", "SC": "Scene", "BR": "Brush", "WS": "WorkSpace", "SN": "Screen", "WM": "WindowManager", "KE": "Key", "SO": "Sound", "VF": "VectorFont", "MC": "MovieClip", "CF": "CacheFile", "LI": "Library", "PC": "PaintCurve"}

var (
	lightIDTypes = map[int64]string{0: "PointLight", 1: "SunLight", 2: "SpotLight", 4: "AreaLight"}
	curveIDTypes = map[int64]string{2: "Curve", 3: "SurfaceCurve", 4: "TextCurve"}
	probeIDTypes = map[int64]string{0: "LightProbeSphere", 1: "LightProbePlane", 2: "LightProbeVolume"}
	texIDTypes   = map[int64]string{1: "CloudsTexture", 2: "WoodTexture", 3: "MarbleTexture", 4: "MagicTexture", 5: "BlendTexture", 6: "StucciTexture", 7: "NoiseTexture", 8: "ImageTexture", 12: "VoronoiTexture", 13: "DistortedNoiseTexture"}
)

// idRef returns ID v as the exporter writes an ID a property points to: its name and its Python type, the type left out when kiln does not know it.
func idRef(v blend.Value) map[string]any {
	full := v.Sub("id").String("name")
	if len(full) < 2 {
		return map[string]any{"name": full}
	}
	out := map[string]any{"name": full[2:]}
	var typ string
	switch code := full[:2]; code {
	case "LA":
		typ = lightIDTypes[v.Int("type")]
	case "CU":
		typ = curveIDTypes[v.Int("ob_type", "type")]
	case "LP":
		typ = probeIDTypes[v.Int("type")]
	case "TE":
		typ = texIDTypes[v.Int("type")]
	case "NT":
		typ = v.String("idname")
	default:
		typ = idTypes[code]
	}
	if typ != "" {
		out["type"] = typ
	}
	return out
}

// addExtras writes to glb the custom properties of what bi converted, as Blender's glTF exporter writes them with its Custom Properties option: each object's on its nodes, the copies a collection instances among them, a mesh object's mesh data's on its mesh, beside the morph targets' names ExportGLB writes there (targetNames), each material's on the materials made from it, a camera's and a light's data's on its camera and light, each bone's on its joint, each action's on the clip named after it and the scene's on the scene.
func addExtras(glb []byte, bi *blendImport) ([]byte, error) {
	g, err := splitGLB(glb)
	if err != nil {
		return nil, err
	}
	doc, err := decodeGLTF(g.doc)
	if err != nil {
		return nil, err
	}
	f := bi.sc.Value.File()
	objects := map[string]blend.Value{}
	for _, b := range f.BlocksByCode(blend.IDCode("OB")) {
		v := f.View(b)
		if _, ok := objects[v.IDName()]; !ok && v.Sub("id").Ptr("lib") == 0 {
			objects[v.IDName()] = v
		}
	}
	nodes := glbObjects(glbList(doc, "nodes"))
	meshes, cameras, lights := glbList(doc, "meshes"), glbList(doc, "cameras"), glbList(doc, "lights")
	set := func(m map[string]any, ex map[string]any) {
		if len(ex) == 0 {
			return
		}
		have, _ := m["extras"].(map[string]any)
		if have == nil {
			have = map[string]any{}
		}
		for k, v := range ex {
			if _, ok := have[k]; !ok {
				have[k] = v
			}
		}
		m["extras"] = have
	}
	at := func(l []any, v any) map[string]any {
		if v == nil {
			return nil
		}
		i := glbIndex(v)
		if i < 0 || i >= len(l) {
			return nil
		}
		m, _ := l[i].(map[string]any)
		return m
	}
	// A node named after a bone of an armature, below the armature's node or another such joint, is the bone's joint.
	joint := map[int]bool{}
	var walk func(i int, bones map[string]blend.Value)
	walk = func(i int, bones map[string]blend.Value) {
		kids, _ := nodes[i]["children"].([]any)
		for _, c := range kids {
			ci := glbIndex(c)
			if ci < 0 || ci >= len(nodes) || joint[ci] {
				continue
			}
			name, _ := nodes[ci]["name"].(string)
			bone, ok := bones[name]
			if !ok {
				continue
			}
			joint[ci] = true
			set(nodes[ci], propExtras(bone.Get("prop"), bone.Get("system_properties")))
			walk(ci, bones)
		}
	}
	for i, n := range nodes {
		name, _ := n["name"].(string)
		o, ok := objects[name]
		if ok && o.Int("type") == objArmature {
			walk(i, armatureBones(o.Get("data")))
		}
	}
	for i, n := range nodes {
		name, _ := n["name"].(string)
		o, ok := objects[name]
		if !ok || joint[i] {
			continue
		}
		set(n, idExtras(o))
		data := o.Get("data")
		if !data.Valid() {
			continue
		}
		if m := at(meshes, n["mesh"]); m != nil && o.Int("type") == objMesh {
			set(m, idExtras(data))
		}
		if c := at(cameras, n["camera"]); c != nil && o.Int("type") == objCamera {
			set(c, idExtras(data))
		}
		if ext, ok := n["extensions"].(map[string]any); ok && o.Int("type") == objLight {
			if lp, ok := ext["KHR_lights_punctual"].(map[string]any); ok {
				if l := at(lights, lp["light"]); l != nil {
					set(l, idExtras(data))
				}
			}
		}
	}
	mats := map[string]*blend.Material{}
	for key, i := range bi.mats {
		if key.m != nil && i < len(bi.ix.mats) {
			mats[bi.ix.mats[i].Name] = key.m
		}
	}
	for _, m := range glbObjects(glbList(doc, "materials")) {
		name, _ := m["name"].(string)
		if mt := mats[name]; mt != nil {
			set(m, idExtras(mt.Value))
		}
	}
	actions := map[string]blend.Value{}
	for _, b := range f.BlocksByCode(blend.IDCode("AC")) {
		v := f.View(b)
		if _, ok := actions[v.IDName()]; !ok {
			actions[v.IDName()] = v
		}
	}
	for _, a := range glbObjects(glbList(doc, "animations")) {
		name, _ := a["name"].(string)
		if v, ok := actions[name]; ok {
			set(a, idExtras(v))
		}
	}
	if scs := glbObjects(glbList(doc, "scenes")); len(scs) > 0 {
		set(scs[0], idExtras(bi.sc.Value))
	}
	return encodeGLTF(doc, g.bin)
}

// The object types (Object.type) addExtras tells apart.
const (
	objMesh     = 1
	objLight    = 10
	objCamera   = 11
	objArmature = 25
)

// armatureBones returns the bones of armature data v by name, children after their parents.
func armatureBones(v blend.Value) map[string]blend.Value {
	out := map[string]blend.Value{}
	var add func(l []blend.Value)
	add = func(l []blend.Value) {
		for _, b := range l {
			name := b.String("name")
			if _, ok := out[name]; !ok {
				out[name] = b
			}
			add(b.List("childbase"))
		}
	}
	if v.Valid() {
		add(v.List("bonebase"))
	}
	return out
}
