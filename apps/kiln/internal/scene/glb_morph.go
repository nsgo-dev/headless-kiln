package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/render3d"
)

// AppendGLBMorphTargets gives every mesh primitive of the binary glTF glb, in the order the primitives appear across the meshes, the morph targets of targets (one list per primitive, each target's deltas aligned with the primitive's vertices), named names in mesh.extras.targetNames with default weights of 0, and repacks the file. A target without normal deltas writes POSITION only. This works around a gap in NSGo Game: scenemodel.ExportGLB writes the morph targets of a drawable Build made from a glTF model, but a part built in code has no public way to carry a render3d.MorphMesh.
func AppendGLBMorphTargets(glb []byte, names []string, targets [][]render3d.MorphTarget) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("append glb morph targets: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("append glb morph targets: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("append glb morph targets: malformed BIN chunk")
		}
		bin = append([]byte(nil), rest[8:8+bLen]...)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("append glb morph targets: %w", err)
	}
	var (
		buffers     []map[string]json.RawMessage
		bufferViews []json.RawMessage
		accessors   []json.RawMessage
		meshes      []map[string]json.RawMessage
	)
	for key, dst := range map[string]any{"buffers": &buffers, "bufferViews": &bufferViews, "accessors": &accessors, "meshes": &meshes} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("append glb morph targets: %s: %w", key, err)
			}
		}
	}
	if len(buffers) == 0 {
		return nil, errors.New("append glb morph targets: the file has no buffer")
	}
	if _, external := buffers[0]["uri"]; external {
		return nil, errors.New("append glb morph targets: the first buffer has a uri, so it is not the GLB's BIN chunk")
	}
	// addVec3 appends vs as a tightly packed VEC3 float accessor in its own buffer view, with the min and max a POSITION target needs, and returns its index.
	addVec3 := func(vs []float32, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vs {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v+0))
		}
		bv, _ := json.Marshal(map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 4 * len(vs), "target": 34962})
		bufferViews = append(bufferViews, bv)
		acc := map[string]any{"bufferView": len(bufferViews) - 1, "componentType": 5126, "count": len(vs) / 3, "type": "VEC3"}
		if minmax {
			lo, hi := []float32{0, 0, 0}, []float32{0, 0, 0}
			for i, v := range vs {
				if i < 3 || v < lo[i%3] {
					lo[i%3] = v
				}
				if i < 3 || v > hi[i%3] {
					hi[i%3] = v
				}
			}
			acc["min"], acc["max"] = lo, hi
		}
		ab, _ := json.Marshal(acc)
		accessors = append(accessors, ab)
		return len(accessors) - 1
	}
	k := 0
	for mi := range meshes {
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(meshes[mi]["primitives"], &prims); err != nil {
			return nil, fmt.Errorf("append glb morph targets: meshes[%d].primitives: %w", mi, err)
		}
		for pi := range prims {
			if k >= len(targets) {
				return nil, fmt.Errorf("append glb morph targets: %d target lists for more primitives", len(targets))
			}
			ts := targets[k]
			if len(ts) != len(names) {
				return nil, fmt.Errorf("append glb morph targets: primitive %d has %d targets for %d names", k, len(ts), len(names))
			}
			var attrs map[string]int
			if err := json.Unmarshal(prims[pi]["attributes"], &attrs); err != nil {
				return nil, fmt.Errorf("append glb morph targets: meshes[%d].primitives[%d].attributes: %w", mi, pi, err)
			}
			pa, ok := attrs["POSITION"]
			if !ok || pa < 0 || pa >= len(accessors) {
				return nil, fmt.Errorf("append glb morph targets: primitive %d has no POSITION", k)
			}
			var pacc struct {
				Count int `json:"count"`
			}
			if err := json.Unmarshal(accessors[pa], &pacc); err != nil {
				return nil, err
			}
			list := make([]map[string]int, len(ts))
			for ti, t := range ts {
				if len(t.Positions) != pacc.Count || (len(t.Normals) != 0 && len(t.Normals) != pacc.Count) {
					return nil, fmt.Errorf("append glb morph targets: primitive %d has %d vertices, but target %q has %d position and %d normal deltas", k, pacc.Count, names[ti], len(t.Positions), len(t.Normals))
				}
				vs := make([]float32, 0, 3*pacc.Count)
				for _, v := range t.Positions {
					vs = append(vs, v.X, v.Y, v.Z)
				}
				list[ti] = map[string]int{"POSITION": addVec3(vs, true)}
				if len(t.Normals) > 0 {
					if _, hasNormals := attrs["NORMAL"]; hasNormals {
						vs = vs[:0]
						for _, v := range t.Normals {
							vs = append(vs, v.X, v.Y, v.Z)
						}
						list[ti]["NORMAL"] = addVec3(vs, false)
					}
				}
			}
			tb, err := json.Marshal(list)
			if err != nil {
				return nil, err
			}
			prims[pi]["targets"] = tb
			k++
		}
		pb, err := json.Marshal(prims)
		if err != nil {
			return nil, err
		}
		meshes[mi]["primitives"] = pb
		wb, _ := json.Marshal(make([]float32, len(names)))
		meshes[mi]["weights"] = wb
		extras := map[string]json.RawMessage{}
		if raw, ok := meshes[mi]["extras"]; ok {
			if err := json.Unmarshal(raw, &extras); err != nil {
				return nil, fmt.Errorf("append glb morph targets: meshes[%d].extras: %w", mi, err)
			}
		}
		nb, _ := json.Marshal(names)
		extras["targetNames"] = nb
		eb, _ := json.Marshal(extras)
		meshes[mi]["extras"] = eb
	}
	if k != len(targets) {
		return nil, fmt.Errorf("append glb morph targets: %d target lists for %d primitives", len(targets), k)
	}
	bl, _ := json.Marshal(len(bin))
	buffers[0]["byteLength"] = bl
	for key, v := range map[string]any{"buffers": buffers, "bufferViews": bufferViews, "accessors": accessors, "meshes": meshes} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		doc[key] = raw
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return packGLB(jb, bin), nil
}
