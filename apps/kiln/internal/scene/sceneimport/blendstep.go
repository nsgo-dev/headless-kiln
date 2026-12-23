package sceneimport

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// stepPaths reports, for translation, rotation and scale in that order, whether every curve of curves that sets it is stepped (blend.FCurve.Stepped), one set by no curve among them: Blender's glTF exporter writes such a path of an object or bone as a STEP channel, sampled at every frame as the others are, and a path any other curve sets as LINEAR unless its values hold throughout (heldVec3, heldQuat), observed through its output.
func stepPaths(curves map[string][]*blend.FCurve) [3]bool {
	step := [3]bool{true, true, true}
	for prop, cs := range curves {
		k := -1
		switch prop {
		case "location", "delta_location":
			k = 0
		case "rotation_euler", "delta_rotation_euler", "rotation_quaternion", "delta_rotation_quaternion", "rotation_axis_angle":
			k = 1
		case "scale", "delta_scale":
			k = 2
		}
		if k < 0 {
			continue
		}
		for _, c := range cs {
			if !c.Stepped() {
				step[k] = false
			}
		}
	}
	return step
}

// heldVec3 and heldQuat report whether every value of vs is within 1e-6 of the first.
func heldVec3(vs []math3d.Vec3) bool {
	for _, v := range vs {
		if !near32(v.X, vs[0].X) || !near32(v.Y, vs[0].Y) || !near32(v.Z, vs[0].Z) {
			return false
		}
	}
	return true
}

func heldQuat(vs []math3d.Quat) bool {
	for _, v := range vs {
		if !near32(v.X, vs[0].X) || !near32(v.Y, vs[0].Y) || !near32(v.Z, vs[0].Z) || !near32(v.W, vs[0].W) {
			return false
		}
	}
	return true
}

func near32(a, b float32) bool { return math.Abs(float64(a-b)) <= 1e-6 }

// glbStep is whether the channel of animation anim that sets path of the node named node holds its values from one time to the next.
type glbStep struct {
	anim, node, path string
	step             bool
}

// setStepChannels sets the interpolation of the channels of glb that steps holds as stepping to STEP. NSGo Game's ExportGLB writes every channel LINEAR (scenemodel.GLBChannel has no interpolation), so the channels are found again by animation, node name and path; a channel steps only when every one of steps for its animation, node name and path does, so nodes of the same name never step a channel that should not.
func setStepChannels(glb []byte, steps []glbStep) ([]byte, error) {
	type key struct{ anim, node, path string }
	stepping := map[key]bool{}
	for _, s := range steps {
		k := key{s.anim, s.node, s.path}
		if v, ok := stepping[k]; ok {
			stepping[k] = v && s.step
		} else {
			stepping[k] = s.step
		}
	}
	some := false
	for _, v := range stepping {
		some = some || v
	}
	if !some {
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
	var nodes []struct {
		Name string `json:"name"`
	}
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, fmt.Errorf("GLB nodes: %w", err)
		}
	}
	var anims []map[string]json.RawMessage
	if raw, ok := doc["animations"]; ok {
		if err := json.Unmarshal(raw, &anims); err != nil {
			return nil, fmt.Errorf("GLB animations: %w", err)
		}
	}
	changed := false
	for ai, a := range anims {
		var name string
		_ = json.Unmarshal(a["name"], &name)
		var channels []struct {
			Sampler int `json:"sampler"`
			Target  struct {
				Node *int   `json:"node"`
				Path string `json:"path"`
			} `json:"target"`
		}
		var samplers []map[string]json.RawMessage
		if err := json.Unmarshal(a["channels"], &channels); err != nil {
			return nil, fmt.Errorf("GLB animation %d channels: %w", ai, err)
		}
		if err := json.Unmarshal(a["samplers"], &samplers); err != nil {
			return nil, fmt.Errorf("GLB animation %d samplers: %w", ai, err)
		}
		users := make([]int, len(samplers))
		for _, c := range channels {
			if c.Sampler >= 0 && c.Sampler < len(samplers) {
				users[c.Sampler]++
			}
		}
		edited := false
		for _, c := range channels {
			if c.Target.Node == nil || *c.Target.Node < 0 || *c.Target.Node >= len(nodes) || c.Sampler < 0 || c.Sampler >= len(samplers) || users[c.Sampler] != 1 {
				continue
			}
			if stepping[key{name, nodes[*c.Target.Node].Name, c.Target.Path}] {
				samplers[c.Sampler]["interpolation"] = json.RawMessage(`"STEP"`)
				edited = true
			}
		}
		if !edited {
			continue
		}
		raw, err := json.Marshal(samplers)
		if err != nil {
			return nil, err
		}
		a["samplers"] = raw
		changed = true
	}
	if !changed {
		return glb, nil
	}
	raw, err := json.Marshal(anims)
	if err != nil {
		return nil, err
	}
	doc["animations"] = raw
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
