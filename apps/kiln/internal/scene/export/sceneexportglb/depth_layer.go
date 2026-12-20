package sceneexportglb

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// ValidateDepthLayer checks a -depth-layer value: finite and within NSGo Game's render3d.MaxDepthLayer either way.
func ValidateDepthLayer(layer float64) error {
	if math.IsNaN(layer) || math.IsInf(layer, 0) || math.Abs(layer) > float64(render3d.MaxDepthLayer) {
		return fmt.Errorf("must be a number from %v to %v, got %v", -render3d.MaxDepthLayer, render3d.MaxDepthLayer, layer)
	}
	return nil
}

// SetMaterialDepthLayer writes layer as extras.depthLayer of every material of glb named material, keeping its other extras and the rest of the file as they are, and checks NSGo Game's gltf.Material.DepthLayer reads it back. NSGo Game's render3d glTF materials and static batches draw a material with a higher layer over coplanar surfaces of a lower one (positive pulls toward the camera, 0 is unlayered). An error when no material has that name.
//
// NSGo Game v0.7.0's scene loader drops the layer (scenemodel.Material has no depth layer and gltfObject.gltfMaterial in pkg/scenemodel/build.go never reads it), so kiln render and NSGo Game scenes draw the overlay without it; the callers keep their geometric lift for that reason (https://github.com/nsgo-dev/nsgo-game/issues/4244).
func SetMaterialDepthLayer(glb []byte, material string, layer float32) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("depth layer: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("depth layer: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("depth layer: malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("depth layer: %w", err)
	}
	var materials []map[string]json.RawMessage
	if raw, ok := doc["materials"]; ok {
		if err := json.Unmarshal(raw, &materials); err != nil {
			return nil, fmt.Errorf("depth layer: materials: %w", err)
		}
	}
	value, err := json.Marshal(layer)
	if err != nil {
		return nil, err
	}
	found := false
	for i, m := range materials {
		var name string
		if raw, ok := m["name"]; !ok || json.Unmarshal(raw, &name) != nil || name != material {
			continue
		}
		extras := map[string]json.RawMessage{}
		if raw, ok := m["extras"]; ok {
			if t := bytes.TrimSpace(raw); !bytes.Equal(t, []byte("null")) {
				if err := json.Unmarshal(t, &extras); err != nil {
					return nil, fmt.Errorf("depth layer: material %q has extras that are not a JSON object", material)
				}
			}
		}
		delete(extras, "depth_layer")
		extras["depthLayer"] = value
		if m["extras"], err = json.Marshal(extras); err != nil {
			return nil, err
		}
		materials[i] = m
		found = true
	}
	if !found {
		return nil, fmt.Errorf("depth layer: no material is named %q", material)
	}
	if doc["materials"], err = json.Marshal(materials); err != nil {
		return nil, err
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	out := scenecore1.PackGLB(jb, bin)
	check, err := gltf.Load(out, nil)
	if err != nil {
		return nil, fmt.Errorf("depth layer: verify output: %w", err)
	}
	for _, m := range check.Materials {
		if m.Name != material {
			continue
		}
		if got, err := m.DepthLayer(); err != nil || got != layer {
			return nil, fmt.Errorf("depth layer: verify output: material %q reads back depthLayer %v (%v), want %v", material, got, err, layer)
		}
	}
	return out, nil
}
