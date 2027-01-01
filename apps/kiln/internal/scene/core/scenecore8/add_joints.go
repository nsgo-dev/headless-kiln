package scenecore8

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// AddJoints appends joints to the binary glTF glb in order, after every existing node so no index changes, and adds each to every skin holding its parent or a node it adopts (skin 0 when none does) with the inverse bind matrix of its rest pose; a skin whose skeleton it adopts gets it as its skeleton. No vertex is weighted to the new joints, and the animations are left as they are.
func AddJoints(glb []byte, joints []scenecore1.NewJoint) ([]byte, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("add joints: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, errors.New("add joints: the model has no skin")
	}
	ed, err := NewGLBEditor(glb)
	if err != nil {
		return nil, fmt.Errorf("add joints: %w", err)
	}
	oldWorlds := ed.WorldMatrices()
	ibms := make([][]math3d.Mat4, len(ed.Skins))
	for si := range ed.Skins {
		bind := ed.SkinBindBaseMatrix(si, oldWorlds, doc)
		joints := ed.SkinJoints(si)
		if si < len(doc.Skins) && len(doc.Skins[si].InverseBindMatrices) == len(joints) {
			ibms[si] = slices.Clone(doc.Skins[si].InverseBindMatrices)
			continue
		}
		for _, j := range joints {
			inv, ok := oldWorlds[j].Inverse()
			if !ok {
				return nil, fmt.Errorf("add joints: joint %q has a singular matrix", ed.NodeName(j))
			}
			ibms[si] = append(ibms[si], inv.Mul(bind))
		}
	}
	added := make([]int, len(joints))
	for i, nj := range joints {
		if nj.Parent < -1 || nj.Parent >= len(ed.Nodes) {
			return nil, fmt.Errorf("add joints: %q: parent %d is out of range", nj.Name, nj.Parent)
		}
		idx := ed.InternalAppendNode(nj.Name, nj.Local)
		added[i] = idx
		parents := ed.ParentMap()
		for _, c := range nj.Adopt {
			if c < 0 || c >= idx || c == nj.Parent {
				return nil, fmt.Errorf("add joints: %q cannot adopt node %d", nj.Name, c)
			}
			if p := parents[c]; p >= 0 {
				ed.SetNodeChildren(p, slices.DeleteFunc(ed.NodeChildren(p), func(k int) bool { return k == c }))
			}
		}
		ed.SetNodeChildren(idx, slices.Clone(nj.Adopt))
		if nj.Parent >= 0 {
			ed.SetNodeChildren(nj.Parent, append(ed.NodeChildren(nj.Parent), idx))
		} else {
			placed := false
			for si := range ed.Scenes {
				roots := ed.SceneNodes(si)
				at := slices.IndexFunc(roots, func(r int) bool { return slices.Contains(nj.Adopt, r) })
				if at < 0 {
					continue
				}
				roots = slices.DeleteFunc(roots, func(r int) bool { return slices.Contains(nj.Adopt, r) })
				ed.SetSceneNodes(si, slices.Insert(roots, min(at, len(roots)), idx))
				placed = true
			}
			if !placed && len(ed.Scenes) > 0 {
				ed.SetSceneNodes(0, append(ed.SceneNodes(0), idx))
			}
		}
		worlds := ed.WorldMatrices()
		inv, ok := worlds[idx].Inverse()
		if !ok {
			return nil, fmt.Errorf("add joints: %q has a singular matrix", nj.Name)
		}
		var skins []int
		for si := range ed.Skins {
			js := ed.SkinJoints(si)
			if slices.Contains(js, nj.Parent) || slices.ContainsFunc(nj.Adopt, func(c int) bool { return slices.Contains(js, c) }) {
				skins = append(skins, si)
			}
		}
		if len(skins) == 0 {
			skins = []int{0}
		}
		for _, si := range skins {
			ed.SetSkinJoints(si, append(ed.SkinJoints(si), idx))
			ibms[si] = append(ibms[si], inv.Mul(ed.SkinBindBaseMatrix(si, oldWorlds, doc)))
			if slices.Contains(nj.Adopt, ed.skinSkeleton(si)) {
				ed.setSkinSkeleton(si, idx)
			}
		}
	}
	for si := range ed.Skins {
		if err := ed.WriteSkinIBMs(si, ibms[si]); err != nil {
			return nil, fmt.Errorf("add joints: %w", err)
		}
	}
	return ed.Pack()
}

// AddGLBAnimationChannels adds, for each i, the channels of add[i] keyed at add[i].Times to animation i of the binary glTF glb, leaving its other channels, its name and its events as they are; an entry with no channels changes nothing.
func AddGLBAnimationChannels(glb []byte, add []scenecore4.GLBNodeAnimation) ([]byte, error) {
	ed, err := NewGLBEditor(glb)
	if err != nil {
		return nil, fmt.Errorf("add animation channels: %w", err)
	}
	if len(add) > len(ed.Animations) {
		return nil, fmt.Errorf("add animation channels: %d clips for %d animations", len(add), len(ed.Animations))
	}
	floats := func(values []float32) []byte {
		raw := make([]byte, 0, 4*len(values))
		for _, v := range values {
			raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
		}
		return raw
	}
	for ai, a := range add {
		if len(a.Channels) == 0 {
			continue
		}
		if len(a.Times) == 0 {
			return nil, fmt.Errorf("add animation channels: animation %d: no key times", ai)
		}
		// Existing samplers and channels stay verbatim, extensions and pointer targets included.
		var samplers, channels []json.RawMessage
		for key, dst := range map[string]*[]json.RawMessage{"samplers": &samplers, "channels": &channels} {
			if raw, ok := ed.Animations[ai][key]; ok {
				if err := json.Unmarshal(raw, dst); err != nil {
					return nil, fmt.Errorf("add animation channels: animation %d: %s: %w", ai, key, err)
				}
			}
		}
		input := ed.InternalAppendAccessorBytes(floats(a.Times), 5126, "SCALAR", len(a.Times))
		ed.Accessors[input]["min"], _ = json.Marshal([]float32{slices.Min(a.Times)})
		ed.Accessors[input]["max"], _ = json.Marshal([]float32{slices.Max(a.Times)})
		for _, ch := range a.Channels {
			typ, comps := "VEC3", 3
			switch ch.Path {
			case "translation", "scale":
			case "rotation":
				typ, comps = "VEC4", 4
			default:
				return nil, fmt.Errorf("add animation channels: unsupported path %q", ch.Path)
			}
			if ch.Node < 0 || ch.Node >= len(ed.Nodes) || len(ch.Values) != comps*len(a.Times) {
				return nil, fmt.Errorf("add animation channels: animation %d: node %d %s does not fit", ai, ch.Node, ch.Path)
			}
			out := ed.InternalAppendAccessorBytes(floats(ch.Values), 5126, typ, len(a.Times))
			sb, _ := json.Marshal(map[string]any{"input": input, "output": out, "interpolation": "LINEAR"})
			cb, _ := json.Marshal(map[string]any{"sampler": len(samplers), "target": map[string]any{"node": ch.Node, "path": ch.Path}})
			samplers, channels = append(samplers, sb), append(channels, cb)
		}
		ed.Animations[ai]["samplers"], _ = json.Marshal(samplers)
		ed.Animations[ai]["channels"], _ = json.Marshal(channels)
	}
	return ed.Pack()
}
