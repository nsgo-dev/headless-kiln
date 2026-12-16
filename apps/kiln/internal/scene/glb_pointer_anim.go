package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Extensions written by WritePointerAnimationGLB.
const (
	ExtAnimationPointer          = "KHR_animation_pointer"
	ExtTextureTransform          = "KHR_texture_transform"
	ExtMaterialsEmissiveStrength = "KHR_materials_emissive_strength"
)

// Pointer target kinds: the glTF object a PointerTarget names.
const (
	PointerMaterial = "material"
	PointerLight    = "light"
	PointerCamera   = "camera"
)

// pointerProp is one animatable property: its path below the object, its width in floats, the value glTF assumes when it is absent (nil when there is none, so the property must be present), the extension the path enters and, for lights and cameras, the type the object must have.
type pointerProp struct {
	path     []string
	width    int
	absent   []float64
	ext      string
	objType  string
	textured string
}

// pointerTextures are the material textureInfo slots, by their name in a target, and their path below the material.
var pointerTextures = map[string][]string{
	"baseColorTexture":         {"pbrMetallicRoughness", "baseColorTexture"},
	"metallicRoughnessTexture": {"pbrMetallicRoughness", "metallicRoughnessTexture"},
	"normalTexture":            {"normalTexture"},
	"occlusionTexture":         {"occlusionTexture"},
	"emissiveTexture":          {"emissiveTexture"},
}

var pointerProps = func() map[string]map[string]pointerProp {
	mat := map[string]pointerProp{
		"emissiveFactor":   {path: []string{"emissiveFactor"}, width: 3, absent: []float64{0, 0, 0}},
		"emissiveStrength": {path: []string{"extensions", ExtMaterialsEmissiveStrength, "emissiveStrength"}, width: 1, absent: []float64{1}, ext: ExtMaterialsEmissiveStrength},
		"baseColorFactor":  {path: []string{"pbrMetallicRoughness", "baseColorFactor"}, width: 4, absent: []float64{1, 1, 1, 1}},
		"metallicFactor":   {path: []string{"pbrMetallicRoughness", "metallicFactor"}, width: 1, absent: []float64{1}},
		"roughnessFactor":  {path: []string{"pbrMetallicRoughness", "roughnessFactor"}, width: 1, absent: []float64{1}},
		"alphaCutoff":      {path: []string{"alphaCutoff"}, width: 1, absent: []float64{0.5}},
	}
	for tex, at := range pointerTextures {
		for prop, p := range map[string]pointerProp{
			"offset":   {width: 2, absent: []float64{0, 0}},
			"scale":    {width: 2, absent: []float64{1, 1}},
			"rotation": {width: 1, absent: []float64{0}},
		} {
			p.path = append(slices.Clone(at), "extensions", ExtTextureTransform, prop)
			p.ext = ExtTextureTransform
			p.textured = tex
			mat[tex+"."+prop] = p
		}
	}
	return map[string]map[string]pointerProp{
		PointerMaterial: mat,
		PointerLight: {
			"intensity":           {path: []string{"intensity"}, width: 1, absent: []float64{1}},
			"color":               {path: []string{"color"}, width: 3, absent: []float64{1, 1, 1}},
			"range":               {path: []string{"range"}, width: 1},
			"spot.innerConeAngle": {path: []string{"spot", "innerConeAngle"}, width: 1, absent: []float64{0}, objType: "spot"},
			"spot.outerConeAngle": {path: []string{"spot", "outerConeAngle"}, width: 1, absent: []float64{math.Pi / 4}, objType: "spot"},
		},
		PointerCamera: {
			"yfov":  {path: []string{"perspective", "yfov"}, width: 1, objType: "perspective"},
			"znear": {width: 1},
			"zfar":  {width: 1},
			"xmag":  {path: []string{"orthographic", "xmag"}, width: 1, objType: "orthographic"},
			"ymag":  {path: []string{"orthographic", "ymag"}, width: 1, objType: "orthographic"},
		},
	}
}()

// PointerProperties lists the animatable properties of a target kind, sorted.
func PointerProperties(kind string) []string {
	props := make([]string, 0, len(pointerProps[kind]))
	for p := range pointerProps[kind] {
		props = append(props, p)
	}
	slices.Sort(props)
	return props
}

// PointerTarget is a parsed animation target, "<kind>:<name>.<property>", such as material:Lava.baseColorTexture.offset, light:Torch.intensity or camera:Main.yfov. Name is a material name or, for lights and cameras, the name of the node they are on; "#N" names the material or node with index N.
type PointerTarget struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Property string `json:"property"`
	// Width is the number of floats in one value: 1 for SCALAR, 2 to 4 for VEC2 to VEC4.
	Width int `json:"width"`
}

func (t PointerTarget) String() string { return t.Kind + ":" + t.Name + "." + t.Property }

// ParsePointerTarget parses "<kind>:<name>.<property>". The property is matched from the end, so names may contain dots, as Blender's "Material.001" does.
func ParsePointerTarget(s string) (PointerTarget, error) {
	s = strings.TrimSpace(s)
	kind, rest, ok := strings.Cut(s, ":")
	kind = strings.ToLower(strings.TrimSpace(kind))
	props, known := pointerProps[kind]
	if !ok || !known {
		return PointerTarget{}, fmt.Errorf("target %q: want material:<name>.<property>, light:<node>.<property> or camera:<node>.<property>", s)
	}
	best := ""
	for p := range props {
		if strings.HasSuffix(rest, "."+p) && len(p) > len(best) {
			best = p
		}
	}
	if best == "" {
		return PointerTarget{}, fmt.Errorf("target %q: unknown %s property (want one of %s)", s, kind, strings.Join(PointerProperties(kind), ", "))
	}
	name := strings.TrimSuffix(rest, "."+best)
	if name == "" {
		return PointerTarget{}, fmt.Errorf("target %q: missing %s name before .%s", s, kind, best)
	}
	return PointerTarget{Kind: kind, Name: name, Property: best, Width: props[best].width}, nil
}

// PointerTrack is the keyed values of one target: Times in seconds, strictly increasing, and Width floats per time in Values.
type PointerTrack struct {
	Target PointerTarget
	// Interpolation is LINEAR or STEP.
	Interpolation string
	Times         []float32
	Values        []float32
}

// PointerChannelReport describes one channel WritePointerAnimationGLB wrote.
type PointerChannelReport struct {
	Target        string `json:"target"`
	Pointer       string `json:"pointer"`
	Accessor      string `json:"accessorType"`
	Keys          int    `json:"keys"`
	Interpolation string `json:"interpolation"`
	// Replaced is true when the clip already animated this pointer.
	Replaced bool `json:"replaced,omitempty"`
}

// PointerAnimationReport describes what WritePointerAnimationGLB wrote.
type PointerAnimationReport struct {
	Clip     string                 `json:"clip"`
	Created  bool                   `json:"created"`
	Channels []PointerChannelReport `json:"channels"`
	// ExtensionsAdded are the extensions newly listed in extensionsUsed.
	ExtensionsAdded []string `json:"extensionsAdded,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
}

var accessorTypes = [...]string{1: "SCALAR", 2: "VEC2", 3: "VEC3", 4: "VEC4"}

// WritePointerAnimationGLB adds tracks to the clip named clip of glb, creating it when the file has none by that name, as glTF channels whose target path is "pointer" with a KHR_animation_pointer JSON pointer, the way Blender's glTF exporter writes animated material, light and camera properties. A property the file leaves out is written with the value glTF assumes for it, and a texture transform or emissive strength adds its extension to the material, so every pointer resolves and the still model looks the same. The clip's other channels, the other clips and the rest of the file are kept; a channel the clip already has for the same pointer is replaced, its old accessors left unreferenced.
// The pointer channels are patched into the JSON because NSGo Game can neither write nor load them; move to it once https://github.com/nsgo-dev/nsgo-game/issues/4033 lands.
//
// It edits the JSON chunk itself because NSGo Game's gltf package neither writes nor reads pointer channels: gltf.Parse refuses any channel whose target path is not translation, rotation, scale or weights, so the file this returns cannot be loaded back by NSGo Game or by Kiln commands built on it.
func WritePointerAnimationGLB(glb []byte, clip string, tracks []PointerTrack) ([]byte, PointerAnimationReport, error) {
	rep := PointerAnimationReport{Clip: clip}
	if strings.TrimSpace(clip) == "" {
		return nil, rep, errors.New("clip name is empty")
	}
	if len(tracks) == 0 {
		return nil, rep, errors.New("no tracks to write")
	}
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, rep, err
	}
	pd := &pointerDoc{ed: ed, sections: map[string]any{}}

	type resolved struct {
		track   PointerTrack
		pointer string
	}
	res := make([]resolved, 0, len(tracks))
	seen := map[string]string{}
	for _, tr := range tracks {
		if err := checkPointerTrack(tr); err != nil {
			return nil, rep, err
		}
		ptr, warn, err := pd.resolve(tr)
		if err != nil {
			return nil, rep, err
		}
		if prev, dup := seen[ptr]; dup {
			return nil, rep, fmt.Errorf("%s and %s both animate %s", prev, tr.Target, ptr)
		}
		seen[ptr] = tr.Target.String()
		rep.Warnings = append(rep.Warnings, warn...)
		res = append(res, resolved{tr, ptr})
	}
	if err := pd.store(); err != nil {
		return nil, rep, err
	}

	ai := -1
	for i, a := range ed.animations {
		var name string
		_ = json.Unmarshal(a["name"], &name)
		if name == clip {
			ai = i
			break
		}
	}
	if ai < 0 {
		name, _ := json.Marshal(clip)
		ed.animations = append(ed.animations, map[string]json.RawMessage{"name": name})
		ai = len(ed.animations) - 1
		rep.Created = true
	}
	ed.hasAnims = true
	anim := ed.animations[ai]
	var channels, samplers []map[string]json.RawMessage
	if raw, ok := anim["channels"]; ok {
		if err := json.Unmarshal(raw, &channels); err != nil {
			return nil, rep, fmt.Errorf("animation %q: channels: %w", clip, err)
		}
	}
	if raw, ok := anim["samplers"]; ok {
		if err := json.Unmarshal(raw, &samplers); err != nil {
			return nil, rep, fmt.Errorf("animation %q: samplers: %w", clip, err)
		}
	}

	for _, r := range res {
		tr := r.track
		times := make([]byte, 0, 4*len(tr.Times))
		for _, t := range tr.Times {
			times = binary.LittleEndian.AppendUint32(times, math.Float32bits(t))
		}
		in := ed.appendAccessorBytes(times, 5126, "SCALAR", len(tr.Times))
		ed.accessors[in]["min"], _ = json.Marshal([]float32{tr.Times[0]})
		ed.accessors[in]["max"], _ = json.Marshal([]float32{tr.Times[len(tr.Times)-1]})
		vals := make([]byte, 0, 4*len(tr.Values))
		for _, v := range tr.Values {
			vals = binary.LittleEndian.AppendUint32(vals, math.Float32bits(v))
		}
		accType := accessorTypes[tr.Target.Width]
		out := ed.appendAccessorBytes(vals, 5126, accType, len(tr.Times))

		sampler := map[string]json.RawMessage{}
		sampler["input"], _ = json.Marshal(in)
		sampler["output"], _ = json.Marshal(out)
		sampler["interpolation"], _ = json.Marshal(tr.Interpolation)

		cr := PointerChannelReport{Target: tr.Target.String(), Pointer: r.pointer, Accessor: accType, Keys: len(tr.Times), Interpolation: tr.Interpolation}
		ci := channelForPointer(channels, r.pointer)
		if ci >= 0 {
			var si int
			if err := json.Unmarshal(channels[ci]["sampler"], &si); err != nil || si < 0 || si >= len(samplers) {
				return nil, rep, fmt.Errorf("animation %q channel %d has no valid sampler", clip, ci)
			}
			samplers[si] = sampler
			cr.Replaced = true
		} else {
			samplers = append(samplers, sampler)
			ch := map[string]any{
				"sampler": len(samplers) - 1,
				"target": map[string]any{
					"path":       "pointer",
					"extensions": map[string]any{ExtAnimationPointer: map[string]any{"pointer": r.pointer}},
				},
			}
			raw, _ := json.Marshal(ch)
			var m map[string]json.RawMessage
			_ = json.Unmarshal(raw, &m)
			channels = append(channels, m)
		}
		rep.Channels = append(rep.Channels, cr)
	}
	anim["channels"], _ = json.Marshal(channels)
	anim["samplers"], _ = json.Marshal(samplers)

	exts := []string{ExtAnimationPointer}
	exts = append(exts, pd.exts...)
	added, err := addExtensionsUsed(ed.rawDoc, exts)
	if err != nil {
		return nil, rep, err
	}
	rep.ExtensionsAdded = added
	outGLB, err := ed.pack()
	if err != nil {
		return nil, rep, err
	}
	return outGLB, rep, nil
}

func checkPointerTrack(tr PointerTrack) error {
	if tr.Target.Width < 1 || tr.Target.Width > 4 {
		return fmt.Errorf("%s: width %d", tr.Target, tr.Target.Width)
	}
	if tr.Interpolation != "LINEAR" && tr.Interpolation != "STEP" {
		return fmt.Errorf("%s: interpolation %q (want LINEAR or STEP)", tr.Target, tr.Interpolation)
	}
	if len(tr.Times) == 0 {
		return fmt.Errorf("%s: no keys", tr.Target)
	}
	if len(tr.Values) != len(tr.Times)*tr.Target.Width {
		return fmt.Errorf("%s: %d values for %d keys of %d", tr.Target, len(tr.Values), len(tr.Times), tr.Target.Width)
	}
	for i, t := range tr.Times {
		if math.IsNaN(float64(t)) || math.IsInf(float64(t), 0) || t < 0 || (i > 0 && t <= tr.Times[i-1]) {
			return fmt.Errorf("%s: key times must be finite, >= 0 and increasing, got %g at key %d", tr.Target, t, i)
		}
	}
	for _, v := range tr.Values {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return fmt.Errorf("%s: values must be finite", tr.Target)
		}
	}
	return nil
}

// channelForPointer returns the index of the pointer channel animating ptr, or -1.
func channelForPointer(channels []map[string]json.RawMessage, ptr string) int {
	for i, ch := range channels {
		var target struct {
			Path       string `json:"path"`
			Extensions struct {
				Pointer struct {
					Pointer string `json:"pointer"`
				} `json:"KHR_animation_pointer"`
			} `json:"extensions"`
		}
		if json.Unmarshal(ch["target"], &target) == nil && target.Path == "pointer" && target.Extensions.Pointer.Pointer == ptr {
			return i
		}
	}
	return -1
}

// addExtensionsUsed appends the names doc's extensionsUsed lacks and returns them.
func addExtensionsUsed(doc map[string]json.RawMessage, names []string) ([]string, error) {
	var used []string
	if raw, ok := doc["extensionsUsed"]; ok {
		if err := json.Unmarshal(raw, &used); err != nil {
			return nil, fmt.Errorf("extensionsUsed: %w", err)
		}
	}
	var added []string
	for _, n := range names {
		if !slices.Contains(used, n) {
			used = append(used, n)
			added = append(added, n)
		}
	}
	doc["extensionsUsed"], _ = json.Marshal(used)
	return added, nil
}

// pointerDoc holds the decoded JSON sections pointer targets resolve into: materials, cameras and the top-level extensions (KHR_lights_punctual), decoded with json.Number so untouched numbers keep their text.
type pointerDoc struct {
	ed       *glbEditor
	sections map[string]any
	exts     []string
}

func (pd *pointerDoc) section(key string) (any, error) {
	if v, ok := pd.sections[key]; ok {
		return v, nil
	}
	raw, ok := pd.ed.rawDoc[key]
	if !ok {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	pd.sections[key] = v
	return v, nil
}

func (pd *pointerDoc) store() error {
	for key, v := range pd.sections {
		raw, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		pd.ed.rawDoc[key] = raw
	}
	return nil
}

func (pd *pointerDoc) addExt(name string) {
	if !slices.Contains(pd.exts, name) {
		pd.exts = append(pd.exts, name)
	}
}

// resolve finds the object tr.Target names, makes sure its property is present and returns the JSON pointer to it with any warnings.
func (pd *pointerDoc) resolve(tr PointerTrack) (string, []string, error) {
	t := tr.Target
	prop := pointerProps[t.Kind][t.Property]
	var (
		obj     map[string]any
		ptrBase string
		warns   []string
	)
	switch t.Kind {
	case PointerMaterial:
		sec, err := pd.section("materials")
		if err != nil {
			return "", nil, err
		}
		mats, _ := sec.([]any)
		idx, err := pickByName(mats, t.Name, "material")
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", t, err)
		}
		obj, _ = mats[idx].(map[string]any)
		ptrBase = "/materials/" + strconv.Itoa(idx)
		if prop.textured != "" {
			if _, ok := walk(obj, pointerTextures[prop.textured]).(map[string]any); !ok {
				return "", nil, fmt.Errorf("%s: material %q has no %s", t, t.Name, prop.textured)
			}
		}
		warns = materialWarnings(t, obj, tr)
	case PointerLight:
		node, err := pd.nodeIndex(t)
		if err != nil {
			return "", nil, err
		}
		var ext struct {
			Lights *struct {
				Light *int `json:"light"`
			} `json:"KHR_lights_punctual"`
		}
		_ = json.Unmarshal(pd.ed.nodes[node]["extensions"], &ext)
		if ext.Lights == nil || ext.Lights.Light == nil {
			return "", nil, fmt.Errorf("%s: node %q has no KHR_lights_punctual light", t, pd.ed.nodeName(node))
		}
		sec, err := pd.section("extensions")
		if err != nil {
			return "", nil, err
		}
		lights, _ := walk(sec, []string{"KHR_lights_punctual", "lights"}).([]any)
		li := *ext.Lights.Light
		if li < 0 || li >= len(lights) {
			return "", nil, fmt.Errorf("%s: node %q points at light %d, which the file does not define", t, pd.ed.nodeName(node), li)
		}
		obj, _ = lights[li].(map[string]any)
		ptrBase = "/extensions/KHR_lights_punctual/lights/" + strconv.Itoa(li)
	case PointerCamera:
		node, err := pd.nodeIndex(t)
		if err != nil {
			return "", nil, err
		}
		var ci *int
		if raw, ok := pd.ed.nodes[node]["camera"]; ok {
			_ = json.Unmarshal(raw, &ci)
		}
		sec, err := pd.section("cameras")
		if err != nil {
			return "", nil, err
		}
		cams, _ := sec.([]any)
		if ci == nil || *ci < 0 || *ci >= len(cams) {
			return "", nil, fmt.Errorf("%s: node %q has no camera", t, pd.ed.nodeName(node))
		}
		obj, _ = cams[*ci].(map[string]any)
		ptrBase = "/cameras/" + strconv.Itoa(*ci)
		if camType, _ := obj["type"].(string); len(prop.path) == 0 {
			if camType != "perspective" && camType != "orthographic" {
				return "", nil, fmt.Errorf("%s: camera type %q is neither perspective nor orthographic", t, camType)
			}
			prop.path = []string{camType, t.Property}
		}
	}
	if obj == nil {
		return "", nil, fmt.Errorf("%s: the %s is not a JSON object", t, t.Kind)
	}
	if prop.objType != "" {
		typ, _ := obj["type"].(string)
		if typ != prop.objType {
			return "", nil, fmt.Errorf("%s: %s is %q, and %s needs %q", t, t.Kind, typ, t.Property, prop.objType)
		}
	}
	if err := ensureProperty(obj, prop.path, prop.absent, prop.width); err != nil {
		return "", nil, fmt.Errorf("%s: %w", t, err)
	}
	if prop.ext != "" {
		pd.addExt(prop.ext)
	}
	return ptrBase + "/" + strings.Join(prop.path, "/"), warns, nil
}

// nodeIndex finds the node a light or camera target names.
func (pd *pointerDoc) nodeIndex(t PointerTarget) (int, error) {
	nodes := make([]any, len(pd.ed.nodes))
	for i := range pd.ed.nodes {
		nodes[i] = map[string]any{"name": pd.ed.nodeName(i)}
	}
	i, err := pickByName(nodes, t.Name, "node")
	if err != nil {
		return 0, fmt.Errorf("%s: %w", t, err)
	}
	return i, nil
}

// pickByName returns the index of the one object in list called name, or with index N for "#N".
func pickByName(list []any, name, kind string) (int, error) {
	if n, ok := strings.CutPrefix(name, "#"); ok {
		if i, err := strconv.Atoi(n); err == nil {
			if i < 0 || i >= len(list) {
				return 0, fmt.Errorf("%s #%d out of range (the file has %d)", kind, i, len(list))
			}
			return i, nil
		}
	}
	found := -1
	var names []string
	for i, o := range list {
		m, _ := o.(map[string]any)
		s, _ := m["name"].(string)
		if s == "" {
			continue
		}
		names = append(names, strconv.Quote(s))
		if s != name {
			continue
		}
		if found >= 0 {
			return 0, fmt.Errorf("%s name %q is shared by #%d and #%d; name it by index", kind, name, found, i)
		}
		found = i
	}
	if found < 0 {
		if len(names) == 0 {
			return 0, fmt.Errorf("no %s named %q (the file has no named %ss)", kind, name, kind)
		}
		return 0, fmt.Errorf("no %s named %q (have %s)", kind, name, strings.Join(names, ", "))
	}
	return found, nil
}

func walk(v any, path []string) any {
	for _, k := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

// ensureProperty makes sure obj has the property at path, creating the objects on the way and writing absent, glTF's value for a missing property, when it has none.
func ensureProperty(obj map[string]any, path []string, absent []float64, width int) error {
	m := obj
	for _, k := range path[:len(path)-1] {
		next, ok := m[k]
		if !ok {
			child := map[string]any{}
			m[k] = child
			m = child
			continue
		}
		if m, ok = next.(map[string]any); !ok {
			return fmt.Errorf("%s is not a JSON object", k)
		}
	}
	leaf := path[len(path)-1]
	if v, ok := m[leaf]; ok {
		n := 1
		if arr, isArr := v.([]any); isArr {
			n = len(arr)
		}
		if n != width {
			return fmt.Errorf("%s holds %d values, want %d", leaf, n, width)
		}
		return nil
	}
	if absent == nil {
		return fmt.Errorf("%s is not set, and glTF gives it no default to animate from", leaf)
	}
	if width == 1 {
		m[leaf] = absent[0]
	} else {
		m[leaf] = slices.Clone(absent)
	}
	return nil
}

// materialWarnings reports keys that the material's alpha mode ignores.
func materialWarnings(t PointerTarget, mat map[string]any, tr PointerTrack) []string {
	mode, _ := mat["alphaMode"].(string)
	if mode == "" {
		mode = "OPAQUE"
	}
	switch t.Property {
	case "baseColorFactor":
		if mode != "OPAQUE" {
			return nil
		}
		for i := 3; i < len(tr.Values); i += 4 {
			if tr.Values[i] < 1 {
				return []string{fmt.Sprintf("%s: alpha keys below 1 have no effect while alphaMode is OPAQUE; set it to BLEND or MASK", t)}
			}
		}
	case "alphaCutoff":
		if mode != "MASK" {
			return []string{fmt.Sprintf("%s: alphaCutoff only applies when alphaMode is MASK, not %s", t, mode)}
		}
	}
	return nil
}
