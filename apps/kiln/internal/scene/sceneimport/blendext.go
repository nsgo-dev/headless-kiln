package sceneimport

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// addMaterialExtensions works around scenemodel.Material having no place for KHR_materials_specular, KHR_materials_iridescence and KHR_materials_anisotropy, and ExportGLB dropping its anisotropy (https://github.com/nsgo-dev/nsgo-game/issues/4088); drop it once NSGo Game carries them.
//
// addMaterialExtensions adds, in a GLB scenemodel.ExportGLB wrote, the extensions exts holds by material name to those materials, and lists them as used.
func addMaterialExtensions(glb []byte, exts map[string]map[string]any) ([]byte, error) {
	if len(exts) == 0 {
		return glb, nil
	}
	const (
		magic     = 0x46546C67
		chunkJSON = 0x4E4F534A
	)
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb) != magic {
		return nil, errors.New("not a GLB")
	}
	n := int(binary.LittleEndian.Uint32(glb[12:]))
	if binary.LittleEndian.Uint32(glb[16:]) != chunkJSON || 20+n > len(glb) {
		return nil, errors.New("GLB has no JSON chunk first")
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		return nil, err
	}
	var mats []map[string]json.RawMessage
	if raw, ok := doc["materials"]; ok {
		if err := json.Unmarshal(raw, &mats); err != nil {
			return nil, fmt.Errorf("GLB materials: %w", err)
		}
	}
	var used []string
	if raw, ok := doc["extensionsUsed"]; ok {
		if err := json.Unmarshal(raw, &used); err != nil {
			return nil, fmt.Errorf("GLB extensionsUsed: %w", err)
		}
	}
	changed := false
	for _, m := range mats {
		var name string
		if json.Unmarshal(m["name"], &name) != nil || exts[name] == nil {
			continue
		}
		have := map[string]json.RawMessage{}
		if raw, ok := m["extensions"]; ok {
			if err := json.Unmarshal(raw, &have); err != nil {
				return nil, fmt.Errorf("GLB material %s extensions: %w", name, err)
			}
		}
		for ext, v := range exts[name] {
			raw, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			have[ext] = raw
			if !slices.Contains(used, ext) {
				used = append(used, ext)
			}
		}
		raw, err := json.Marshal(have)
		if err != nil {
			return nil, err
		}
		m["extensions"] = raw
		changed = true
	}
	if !changed {
		return glb, nil
	}
	var err error
	if doc["materials"], err = json.Marshal(mats); err != nil {
		return nil, err
	}
	if doc["extensionsUsed"], err = json.Marshal(used); err != nil {
		return nil, err
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	rest := glb[20+n:]
	out := make([]byte, 12, 12+8+len(js)+len(rest))
	copy(out, glb[:8])
	out = binary.LittleEndian.AppendUint32(out, uint32(len(js)))
	out = binary.LittleEndian.AppendUint32(out, chunkJSON)
	out = append(out, js...)
	out = append(out, rest...)
	binary.LittleEndian.PutUint32(out[8:], uint32(len(out)))
	return out, nil
}
