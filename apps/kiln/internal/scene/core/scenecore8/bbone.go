package scenecore8

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
)

// appendBBoneTracks adds LINEAR translation, rotation and scale tracks for nodes to animation ai, sharing one time accessor.
func (e *GlbEditor) InternalAppendBBoneTracks(ai int, nodes []int, times []float32, trans, rots, scales [][]float32) error {
	anim := e.Animations[ai]
	var samplers, channels []json.RawMessage
	if raw, ok := anim["samplers"]; ok {
		if err := json.Unmarshal(raw, &samplers); err != nil {
			return fmt.Errorf("animation %d samplers: %w", ai, err)
		}
	}
	if raw, ok := anim["channels"]; ok {
		if err := json.Unmarshal(raw, &channels); err != nil {
			return fmt.Errorf("animation %d channels: %w", ai, err)
		}
	}
	floats := func(vals []float32) []byte {
		raw := make([]byte, 0, 4*len(vals))
		for _, v := range vals {
			raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
		}
		return raw
	}
	input := e.InternalAppendAccessorBytes(floats(times), 5126, "SCALAR", len(times))
	e.Accessors[input]["min"], _ = json.Marshal([]float32{times[0]})
	e.Accessors[input]["max"], _ = json.Marshal([]float32{times[len(times)-1]})
	for k, node := range nodes {
		for _, tr := range []struct {
			path string
			typ  string
			vals []float32
		}{{"translation", "VEC3", trans[k]}, {"rotation", "VEC4", rots[k]}, {"scale", "VEC3", scales[k]}} {
			out := e.InternalAppendAccessorBytes(floats(tr.vals), 5126, tr.typ, len(times))
			s, _ := json.Marshal(map[string]any{"input": input, "output": out, "interpolation": "LINEAR"})
			samplers = append(samplers, s)
			c, _ := json.Marshal(map[string]any{"sampler": len(samplers) - 1, "target": map[string]any{"node": node, "path": tr.path}})
			channels = append(channels, c)
		}
	}
	anim["samplers"], _ = json.Marshal(samplers)
	anim["channels"], _ = json.Marshal(channels)
	return nil
}
