package authorcrowd

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// closeHands closes the fingers and thumb of each hand of g that a model of reps went into round what it now holds, in the first clips clips of the document, whose durations are durs: glb is g as encoded. A hand without finger bones, or whose fingers reach nothing of the model, such as one behind a shield's straps, keeps its own.
func (g *GlbSocketDoc) closeHands(glb []byte, models []SocketAttachment, reps []SocketAttachReport, durs []float64) error {
	if len(durs) == 0 || !slices.ContainsFunc(models, func(m SocketAttachment) bool { return !m.KeepFingers }) {
		return nil
	}
	var doc *gltf.Document
	for i := range reps {
		parent := g.Parents[reps[i].NodeIndex]
		if models[i].KeepFingers || parent < 0 {
			continue
		}
		side := g.handSide(parent)
		if side < 0 {
			continue
		}
		if doc == nil {
			var err error
			if doc, err = modelfile.Load(glb, nil); err != nil {
				return err
			}
		}
		tris, _ := animbvh.PropTriangles(doc, reps[i].NodeIndex)
		pose, ok := animbvh.HeldFingers(doc, side, tris)
		if !ok {
			continue
		}
		names, err := g.holdBones(pose, durs)
		if err != nil {
			return err
		}
		reps[i].Closed = names
	}
	return nil
}

// holdBones makes the first len(durs) clips of g, of those durations, hold the rotations pose gives its bones, in place of the clips' own curves of them, and returns the names of the clips. Everything else of a clip stays as it is.
func (g *GlbSocketDoc) holdBones(pose *scenelod.PoseAsset, durs []float64) ([]string, error) {
	clips, err := rawList(g.Doc["animations"])
	if err != nil {
		return nil, fmt.Errorf("parse GLB animations: %w", err)
	}
	accessors, err := rawList(g.Doc["accessors"])
	if err != nil {
		return nil, fmt.Errorf("parse GLB accessors: %w", err)
	}
	views, err := rawList(g.Doc["bufferViews"])
	if err != nil {
		return nil, fmt.Errorf("parse GLB bufferViews: %w", err)
	}
	buffers, err := decodeObjects(g.Doc["buffers"])
	if err != nil {
		return nil, fmt.Errorf("parse GLB buffers: %w", err)
	}
	if len(buffers) == 0 || buffers[0]["uri"] != nil {
		// The document keeps its data in buffers of its own, so there is no chunk to add to.
		return nil, nil
	}
	add := func(typ string, bounds bool, vals ...float32) int {
		for len(g.Bin)%4 != 0 {
			g.Bin = append(g.Bin, 0)
		}
		view, _ := json.Marshal(map[string]any{"buffer": 0, "byteOffset": len(g.Bin), "byteLength": 4 * len(vals)})
		for _, v := range vals {
			g.Bin = binary.LittleEndian.AppendUint32(g.Bin, math.Float32bits(v))
		}
		acc := map[string]any{"bufferView": len(views), "componentType": 5126, "count": 2, "type": typ}
		if bounds {
			acc["min"], acc["max"] = []float32{vals[0]}, []float32{vals[1]}
		}
		raw, _ := json.Marshal(acc)
		views, accessors = append(views, view), append(accessors, raw)
		return len(accessors) - 1
	}

	outputs := map[int]int{}
	var bones []int
	for i, n := range g.Nodes {
		if b, ok := pose.Bones[n.Name]; ok && b.Quaternion != nil && g.SkinJoints[i] {
			q := b.Quaternion
			x, y, z, w := float32(q[0]), float32(q[1]), float32(q[2]), float32(q[3])
			outputs[i] = add("VEC4", false, x, y, z, w, x, y, z, w)
			bones = append(bones, i)
		}
	}
	inputs := map[float32]int{}
	var names []string
	for i, dur := range durs {
		var clip map[string]json.RawMessage
		if err := json.Unmarshal(clips[i], &clip); err != nil {
			return nil, fmt.Errorf("parse GLB animation %d: %w", i, err)
		}
		samplers, err := rawList(clip["samplers"])
		if err != nil {
			return nil, fmt.Errorf("parse GLB animation %d: %w", i, err)
		}
		channels, err := rawList(clip["channels"])
		if err != nil {
			return nil, fmt.Errorf("parse GLB animation %d: %w", i, err)
		}
		channels = slices.DeleteFunc(channels, func(raw json.RawMessage) bool {
			var ch struct {
				Target struct {
					Node *int   `json:"node"`
					Path string `json:"path"`
				} `json:"target"`
			}
			return json.Unmarshal(raw, &ch) == nil && ch.Target.Node != nil && ch.Target.Path == "rotation" && slices.Contains(bones, *ch.Target.Node)
		})
		// Two keys may not share a time, so a pose of one moment is held a while.
		end := float32(dur)
		if end <= 0 {
			end = 1.0 / 30
		}
		if _, ok := inputs[end]; !ok {
			inputs[end] = add("SCALAR", true, 0, end)
		}
		for _, b := range bones {
			ch, _ := json.Marshal(map[string]any{"sampler": len(samplers), "target": map[string]any{"node": b, "path": "rotation"}})
			sm, _ := json.Marshal(map[string]any{"input": inputs[end], "output": outputs[b]})
			samplers, channels = append(samplers, sm), append(channels, ch)
		}
		if clip["samplers"], err = json.Marshal(samplers); err != nil {
			return nil, err
		}
		if clip["channels"], err = json.Marshal(channels); err != nil {
			return nil, err
		}
		if clips[i], err = json.Marshal(clip); err != nil {
			return nil, err
		}
		var name string
		if json.Unmarshal(clip["name"], &name) != nil || name == "" {
			name = fmt.Sprintf("#%d", i)
		}
		names = append(names, name)
	}

	buffers[0]["byteLength"] = len(g.Bin)
	for key, list := range map[string]any{"animations": clips, "accessors": accessors, "bufferViews": views, "buffers": buffers} {
		if g.Doc[key], err = json.Marshal(list); err != nil {
			return nil, err
		}
	}
	return names, nil
}
