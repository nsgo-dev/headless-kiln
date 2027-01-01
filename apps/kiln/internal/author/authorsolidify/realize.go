package authorsolidify

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const extGPUInstancing = "EXT_mesh_gpu_instancing"

// RealizeReport describes the result of RealizeInstancesGLB.
type RealizeReport struct {
	Input              string `json:"input,omitempty"`
	Output             string `json:"output,omitempty"`
	InstancedNodes     int    `json:"instancedNodes"`
	Instances          int    `json:"instances"`
	NodesBefore        int    `json:"nodesBefore"`
	NodesAfter         int    `json:"nodesAfter"`
	InputBytes         int    `json:"inputBytes"`
	OutputBytes        int    `json:"outputBytes"`
	RemovedAccessors   int    `json:"removedAccessors"`
	RemovedBufferViews int    `json:"removedBufferViews"`
}

// RealizeInstancesFile reads the GLB at inPath, realizes its EXT_mesh_gpu_instancing instances and writes the result to outPath.
func RealizeInstancesFile(inPath, outPath string) (RealizeReport, error) {
	in, err := os.ReadFile(inPath)
	if err != nil {
		return RealizeReport{}, fmt.Errorf("realize: read %s: %w", inPath, err)
	}
	out, rep, err := RealizeInstancesGLB(in)
	if err != nil {
		return RealizeReport{}, err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return RealizeReport{}, fmt.Errorf("realize: mkdir: %w", err)
	}
	if err := mstpWriteFileAtomic(outPath, out); err != nil {
		return RealizeReport{}, fmt.Errorf("realize: write %s: %w", outPath, err)
	}
	rep.Input, rep.Output = inPath, outPath
	return rep, nil
}

// RealizeInstancesGLB is Blender's Realize Instances for glTF: every node carrying EXT_mesh_gpu_instancing gets one child node per instance, sharing the node's mesh and holding that instance's TRANSLATION, ROTATION and SCALE, so loaders that ignore the extension (Kiln's renderer among them) see every copy. The instanced node keeps its own transform and children, the extension and its now unused accessors are removed, and the BIN chunk is compacted.
func RealizeInstancesGLB(in []byte) ([]byte, RealizeReport, error) {
	c, err := mstpUnpackGLB(in)
	if err != nil {
		return nil, RealizeReport{}, fmt.Errorf("realize: %w", err)
	}
	var nodes []map[string]json.RawMessage
	if raw, ok := c.doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, RealizeReport{}, fmt.Errorf("realize: decode nodes: %w", err)
		}
	}
	rep := RealizeReport{InputBytes: len(in), NodesBefore: len(nodes)}

	// NSGo Game's loader refuses unsupported required extensions, so read the accessors from a copy that only lists the extension as used.
	readable, err := realizeReadableDoc(c)
	if err != nil {
		return nil, RealizeReport{}, err
	}
	animatedWeights, err := realizeAnimatedWeightNodes(c.doc)
	if err != nil {
		return nil, RealizeReport{}, err
	}

	base := len(nodes)
	for i := range base {
		node := nodes[i]
		var exts map[string]json.RawMessage
		if raw, ok := node["extensions"]; ok {
			if err := json.Unmarshal(raw, &exts); err != nil {
				return nil, RealizeReport{}, fmt.Errorf("realize: decode nodes[%d].extensions: %w", i, err)
			}
		}
		rawInst, ok := exts[extGPUInstancing]
		if !ok {
			continue
		}
		if _, ok := node["mesh"]; !ok {
			return nil, RealizeReport{}, fmt.Errorf("realize: nodes[%d] uses %s without a mesh", i, extGPUInstancing)
		}
		if _, ok := node["skin"]; ok {
			return nil, RealizeReport{}, fmt.Errorf("realize: nodes[%d] is a skinned mesh; %s instances of skinned meshes are not supported", i, extGPUInstancing)
		}
		if animatedWeights[i] {
			return nil, RealizeReport{}, fmt.Errorf("realize: nodes[%d] animates morph weights, which the realized instances would not receive", i)
		}
		trs, err := realizeInstanceTRS(readable, rawInst, i)
		if err != nil {
			return nil, RealizeReport{}, err
		}

		name := fmt.Sprintf("node_%d", i)
		if raw, ok := node["name"]; ok {
			_ = json.Unmarshal(raw, &name)
		}
		var children []int
		if raw, ok := node["children"]; ok {
			if err := json.Unmarshal(raw, &children); err != nil {
				return nil, RealizeReport{}, fmt.Errorf("realize: decode nodes[%d].children: %w", i, err)
			}
		}
		for k, t := range trs {
			child := map[string]json.RawMessage{
				"name": realizeJSON(fmt.Sprintf("%s.%04d", name, k)),
				"mesh": node["mesh"],
			}
			if w, ok := node["weights"]; ok {
				child["weights"] = w
			}
			if t.Pos != (math3d.Vec3{}) {
				child["translation"] = realizeJSON([3]float32{t.Pos.X, t.Pos.Y, t.Pos.Z})
			}
			if t.Rot != (math3d.Quat{W: 1}) {
				child["rotation"] = realizeJSON([4]float32{t.Rot.X, t.Rot.Y, t.Rot.Z, t.Rot.W})
			}
			if t.Scale != (math3d.Vec3{X: 1, Y: 1, Z: 1}) {
				child["scale"] = realizeJSON([3]float32{t.Scale.X, t.Scale.Y, t.Scale.Z})
			}
			children = append(children, len(nodes))
			nodes = append(nodes, child)
		}
		delete(node, "mesh")
		delete(node, "weights")
		node["children"] = realizeJSON(children)
		delete(exts, extGPUInstancing)
		if len(exts) == 0 {
			delete(node, "extensions")
		} else {
			node["extensions"] = realizeJSON(exts)
		}
		rep.InstancedNodes++
		rep.Instances += len(trs)
	}
	if rep.InstancedNodes == 0 {
		return nil, RealizeReport{}, fmt.Errorf("realize: no node uses %s; there is nothing to realize", extGPUInstancing)
	}
	c.doc["nodes"] = realizeJSON(nodes)
	if err := mstpRemoveExtensionRef(c.doc, extGPUInstancing); err != nil {
		return nil, RealizeReport{}, fmt.Errorf("realize: %w", err)
	}
	rep.RemovedAccessors, rep.RemovedBufferViews, err = mstpCompactBuffers(c)
	if err != nil {
		return nil, RealizeReport{}, fmt.Errorf("realize: compact buffers: %w", err)
	}
	out, err := mstpPackGLB(c)
	if err != nil {
		return nil, RealizeReport{}, fmt.Errorf("realize: %w", err)
	}
	rep.NodesAfter = len(nodes)
	rep.OutputBytes = len(out)
	return out, rep, nil
}

// realizeReadableDoc loads c through NSGo Game with EXT_mesh_gpu_instancing dropped from extensionsRequired, so its accessors can be decoded.
func realizeReadableDoc(c *mstpGLBContainer) (*gltf.Document, error) {
	doc := make(map[string]json.RawMessage, len(c.doc))
	for k, v := range c.doc {
		doc[k] = v
	}
	if raw, ok := doc["extensionsRequired"]; ok {
		var req []string
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("realize: decode extensionsRequired: %w", err)
		}
		kept := req[:0]
		for _, e := range req {
			if e != extGPUInstancing {
				kept = append(kept, e)
			}
		}
		if len(kept) == 0 {
			delete(doc, "extensionsRequired")
		} else {
			doc["extensionsRequired"] = realizeJSON(kept)
		}
	}
	glb, err := mstpPackGLB(&mstpGLBContainer{doc: doc, binData: c.binData, hasBin: c.hasBin})
	if err != nil {
		return nil, fmt.Errorf("realize: %w", err)
	}
	d, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("realize: %w", err)
	}
	return d, nil
}

// realizeInstanceTRS decodes one node's EXT_mesh_gpu_instancing attributes into per-instance transforms; a missing attribute is the identity, and present ones must agree on the instance count.
func realizeInstanceTRS(doc *gltf.Document, rawExt json.RawMessage, nodeIdx int) ([]math3d.Transform, error) {
	var ext struct {
		Attributes map[string]int `json:"attributes"`
	}
	if err := json.Unmarshal(rawExt, &ext); err != nil {
		return nil, fmt.Errorf("realize: decode nodes[%d].extensions.%s: %w", nodeIdx, extGPUInstancing, err)
	}
	count := -1
	setCount := func(attr string, n int) error {
		if count >= 0 && n != count {
			return fmt.Errorf("realize: nodes[%d] %s has %d instances but another attribute has %d", nodeIdx, attr, n, count)
		}
		count = n
		return nil
	}
	var pos, scale []math3d.Vec3
	var rot []math3d.Vec4
	if idx, ok := ext.Attributes["TRANSLATION"]; ok {
		v, err := doc.ReadVec3(idx)
		if err != nil {
			return nil, fmt.Errorf("realize: nodes[%d] TRANSLATION: %w", nodeIdx, err)
		}
		if err := setCount("TRANSLATION", len(v)); err != nil {
			return nil, err
		}
		pos = v
	}
	if idx, ok := ext.Attributes["ROTATION"]; ok {
		v, err := doc.ReadVec4(idx)
		if err != nil {
			return nil, fmt.Errorf("realize: nodes[%d] ROTATION: %w", nodeIdx, err)
		}
		if err := setCount("ROTATION", len(v)); err != nil {
			return nil, err
		}
		rot = v
	}
	if idx, ok := ext.Attributes["SCALE"]; ok {
		v, err := doc.ReadVec3(idx)
		if err != nil {
			return nil, fmt.Errorf("realize: nodes[%d] SCALE: %w", nodeIdx, err)
		}
		if err := setCount("SCALE", len(v)); err != nil {
			return nil, err
		}
		scale = v
	}
	if count < 0 {
		return nil, fmt.Errorf("realize: nodes[%d] %s has no TRANSLATION, ROTATION or SCALE attribute", nodeIdx, extGPUInstancing)
	}
	out := make([]math3d.Transform, count)
	for k := range out {
		t := math3d.Transform{Rot: math3d.Quat{W: 1}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
		if pos != nil {
			t.Pos = pos[k]
		}
		if rot != nil {
			t.Rot = math3d.Quat{X: rot[k].X, Y: rot[k].Y, Z: rot[k].Z, W: rot[k].W}
		}
		if scale != nil {
			t.Scale = scale[k]
		}
		out[k] = t
	}
	return out, nil
}

// realizeAnimatedWeightNodes returns the nodes whose morph weights an animation channel targets.
func realizeAnimatedWeightNodes(doc map[string]json.RawMessage) (map[int]bool, error) {
	raw, ok := doc["animations"]
	if !ok {
		return nil, nil
	}
	var anims []struct {
		Channels []struct {
			Target struct {
				Node *int   `json:"node"`
				Path string `json:"path"`
			} `json:"target"`
		} `json:"channels"`
	}
	if err := json.Unmarshal(raw, &anims); err != nil {
		return nil, fmt.Errorf("realize: decode animations: %w", err)
	}
	out := map[int]bool{}
	for _, a := range anims {
		for _, ch := range a.Channels {
			if ch.Target.Node != nil && strings.EqualFold(ch.Target.Path, "weights") {
				out[*ch.Target.Node] = true
			}
		}
	}
	return out, nil
}

func realizeJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
