package scenecore8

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// WritePointerAnimationGLB adds tracks to the clip named clip of glb, creating it when the file has none by that name, as glTF channels whose target path is "pointer" with a KHR_animation_pointer JSON pointer, the way Blender's glTF exporter writes animated material, light and camera properties. A property the file leaves out is written with the value glTF assumes for it, and a texture transform or emissive strength adds its extension to the material, so every pointer resolves and the still model looks the same. The clip's other channels, the other clips and the rest of the file are kept; a channel the clip already has for the same pointer is replaced, its old accessors left unreferenced.
// The pointer channels are patched into the JSON because this edits an existing file in place: NSGo Game's ExportGLB rebuilds a file from a model, renumbering its materials, lights and cameras, and writes pointer channels with LINEAR interpolation only and never for lights.
func WritePointerAnimationGLB(glb []byte, clip string, tracks []scenecore4.PointerTrack) ([]byte, scenecore4.PointerAnimationReport, error) {
	return writePointerAnimation(glb, clip, tracks, func(ed *GlbEditor) int {
		for i, a := range ed.Animations {
			var name string
			_ = json.Unmarshal(a["name"], &name)
			if name == clip {
				return i
			}
		}
		return -1
	}, nil)
}

// WritePointerAnimationGLBAt is WritePointerAnimationGLB writing tracks into the animation at index anim of glb, whatever its name, or, when anim is negative, into a new animation named clip that carries extras, JSON, as its extras when they are not empty. A caller writing a file of several glTF scenes picks with it which of the clips sharing a name the tracks go into.
func WritePointerAnimationGLBAt(glb []byte, anim int, clip string, extras json.RawMessage, tracks []scenecore4.PointerTrack) ([]byte, scenecore4.PointerAnimationReport, error) {
	return writePointerAnimation(glb, clip, tracks, func(*GlbEditor) int { return anim }, extras)
}

// writePointerAnimation writes tracks into the animation of glb pick returns the index of, or into a new animation named clip with extras when it returns a negative index.
func writePointerAnimation(glb []byte, clip string, tracks []scenecore4.PointerTrack, pick func(ed *GlbEditor) int, extras json.RawMessage) ([]byte, scenecore4.PointerAnimationReport, error) {
	rep := scenecore4.PointerAnimationReport{Clip: clip}
	if strings.TrimSpace(clip) == "" {
		return nil, rep, errors.New("clip name is empty")
	}
	if len(tracks) == 0 {
		return nil, rep, errors.New("no tracks to write")
	}
	ed, err := NewGLBEditor(glb)
	if err != nil {
		return nil, rep, err
	}
	pd := &pointerDoc{ed: ed, sections: map[string]any{}}

	type resolved struct {
		track   scenecore4.PointerTrack
		pointer string
	}
	res := make([]resolved, 0, len(tracks))
	seen := map[string]string{}
	for _, tr := range tracks {
		if err := scenecore6.CheckPointerTrack(tr); err != nil {
			return nil, rep, err
		}
		ptr, warn, err := pd.Resolve(tr)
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

	ai := pick(ed)
	if ai >= len(ed.Animations) {
		return nil, rep, fmt.Errorf("animation %d is out of range (the file has %d)", ai, len(ed.Animations))
	}
	if ai < 0 {
		name, _ := json.Marshal(clip)
		ed.Animations = append(ed.Animations, map[string]json.RawMessage{"name": name})
		ai = len(ed.Animations) - 1
		if len(extras) > 0 {
			if !json.Valid(extras) {
				return nil, rep, fmt.Errorf("animation %q extras are not valid JSON", clip)
			}
			ed.Animations[ai]["extras"] = slices.Clone(extras)
		}
		rep.Created = true
	}
	ed.hasAnims = true
	anim := ed.Animations[ai]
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
		in := ed.InternalAppendAccessorBytes(times, 5126, "SCALAR", len(tr.Times))
		ed.Accessors[in]["min"], _ = json.Marshal([]float32{tr.Times[0]})
		ed.Accessors[in]["max"], _ = json.Marshal([]float32{tr.Times[len(tr.Times)-1]})
		vals := make([]byte, 0, 4*len(tr.Values))
		for _, v := range tr.Values {
			vals = binary.LittleEndian.AppendUint32(vals, math.Float32bits(v))
		}
		accType := scenecore2.AccessorTypes[tr.Target.Width]
		out := ed.InternalAppendAccessorBytes(vals, 5126, accType, len(tr.Times))

		sampler := map[string]json.RawMessage{}
		sampler["input"], _ = json.Marshal(in)
		sampler["output"], _ = json.Marshal(out)
		sampler["interpolation"], _ = json.Marshal(tr.Interpolation)

		cr := scenecore2.PointerChannelReport{Target: tr.Target.String(), Pointer: r.pointer, Accessor: accType, Keys: len(tr.Times), Interpolation: tr.Interpolation}
		ci := scenecore2.ChannelForPointer(channels, r.pointer)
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
					"extensions": map[string]any{scenecore2.ExtAnimationPointer: map[string]any{"pointer": r.pointer}},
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

	exts := []string{scenecore2.ExtAnimationPointer}
	exts = append(exts, pd.exts...)
	added, err := scenecore2.AddExtensionsUsed(ed.rawDoc, exts)
	if err != nil {
		return nil, rep, err
	}
	rep.ExtensionsAdded = added
	outGLB, err := ed.Pack()
	if err != nil {
		return nil, rep, err
	}
	return outGLB, rep, nil
}

// pointerDoc holds the decoded JSON sections pointer targets resolve into: materials, cameras and the top-level extensions (KHR_lights_punctual), decoded with json.Number so untouched numbers keep their text.
type pointerDoc struct {
	ed       *GlbEditor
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
func (pd *pointerDoc) Resolve(tr scenecore4.PointerTrack) (string, []string, error) {
	t := tr.Target
	prop := scenecore4.PointerProps[t.Kind][t.Property]
	var (
		obj     map[string]any
		ptrBase string
		warns   []string
	)
	switch t.Kind {
	case scenecore2.PointerMaterial:
		sec, err := pd.section("materials")
		if err != nil {
			return "", nil, err
		}
		mats, _ := sec.([]any)
		idx, err := scenecore2.PickByName(mats, t.Name, "material")
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", t, err)
		}
		obj, _ = mats[idx].(map[string]any)
		ptrBase = "/materials/" + strconv.Itoa(idx)
		if prop.Textured != "" {
			if _, ok := scenecore2.Walk(obj, scenecore2.PointerTextures[prop.Textured]).(map[string]any); !ok {
				return "", nil, fmt.Errorf("%s: material %q has no %s", t, t.Name, prop.Textured)
			}
		}
		warns = scenecore6.MaterialWarnings(t, obj, tr)
	case scenecore2.PointerLight:
		node, err := pd.nodeIndex(t)
		if err != nil {
			return "", nil, err
		}
		var ext struct {
			Lights *struct {
				Light *int `json:"light"`
			} `json:"KHR_lights_punctual"`
		}
		_ = json.Unmarshal(pd.ed.Nodes[node]["extensions"], &ext)
		if ext.Lights == nil || ext.Lights.Light == nil {
			return "", nil, fmt.Errorf("%s: node %q has no KHR_lights_punctual light", t, pd.ed.NodeName(node))
		}
		sec, err := pd.section("extensions")
		if err != nil {
			return "", nil, err
		}
		lights, _ := scenecore2.Walk(sec, []string{"KHR_lights_punctual", "lights"}).([]any)
		li := *ext.Lights.Light
		if li < 0 || li >= len(lights) {
			return "", nil, fmt.Errorf("%s: node %q points at light %d, which the file does not define", t, pd.ed.NodeName(node), li)
		}
		obj, _ = lights[li].(map[string]any)
		ptrBase = "/extensions/KHR_lights_punctual/lights/" + strconv.Itoa(li)
	case scenecore2.PointerCamera:
		node, err := pd.nodeIndex(t)
		if err != nil {
			return "", nil, err
		}
		var ci *int
		if raw, ok := pd.ed.Nodes[node]["camera"]; ok {
			_ = json.Unmarshal(raw, &ci)
		}
		sec, err := pd.section("cameras")
		if err != nil {
			return "", nil, err
		}
		cams, _ := sec.([]any)
		if ci == nil || *ci < 0 || *ci >= len(cams) {
			return "", nil, fmt.Errorf("%s: node %q has no camera", t, pd.ed.NodeName(node))
		}
		obj, _ = cams[*ci].(map[string]any)
		ptrBase = "/cameras/" + strconv.Itoa(*ci)
		if camType, _ := obj["type"].(string); len(prop.Path) == 0 {
			if camType != "perspective" && camType != "orthographic" {
				return "", nil, fmt.Errorf("%s: camera type %q is neither perspective nor orthographic", t, camType)
			}
			prop.Path = []string{camType, t.Property}
		}
	}
	if obj == nil {
		return "", nil, fmt.Errorf("%s: the %s is not a JSON object", t, t.Kind)
	}
	if prop.ObjType != "" {
		typ, _ := obj["type"].(string)
		if typ != prop.ObjType {
			return "", nil, fmt.Errorf("%s: %s is %q, and %s needs %q", t, t.Kind, typ, t.Property, prop.ObjType)
		}
	}
	if err := scenecore2.EnsureProperty(obj, prop.Path, prop.Absent, prop.Width); err != nil {
		return "", nil, fmt.Errorf("%s: %w", t, err)
	}
	if prop.Ext != "" {
		pd.addExt(prop.Ext)
	}
	return ptrBase + "/" + strings.Join(prop.Path, "/"), warns, nil
}

// nodeIndex finds the node a light or camera target names.
func (pd *pointerDoc) nodeIndex(t scenecore2.PointerTarget) (int, error) {
	nodes := make([]any, len(pd.ed.Nodes))
	for i := range pd.ed.Nodes {
		nodes[i] = map[string]any{"name": pd.ed.NodeName(i)}
	}
	i, err := scenecore2.PickByName(nodes, t.Name, "node")
	if err != nil {
		return 0, fmt.Errorf("%s: %w", t, err)
	}
	return i, nil
}
