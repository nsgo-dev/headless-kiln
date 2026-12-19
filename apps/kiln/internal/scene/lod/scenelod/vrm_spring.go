package scenelod

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// humanoidSkin returns the skin of b whose joints include Hips and Head, as kiln rig names a humanoid's.
func HumanoidSkin(b *scenemodel.Built) *scenemodel.Skin {
	skins := slices.Clone(b.Skins)
	for _, d := range b.Drawables {
		if d != nil && d.Skin != nil && !slices.Contains(skins, d.Skin) {
			skins = append(skins, d.Skin)
		}
	}
	for _, sk := range skins {
		var hips, head bool
		for _, j := range sk.Joints {
			if j != nil {
				hips = hips || j.Name == "Hips"
				head = head || j.Name == "Head"
			}
		}
		if hips && head {
			return sk
		}
	}
	return nil
}

func R6s(x float64) float64 { return math.Round(x*1e6) / 1e6 }

func V3(p math3d.Vec3) [3]float64 { return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} }

// glbParts splits a binary glTF into its JSON document and BIN chunk.
func GlbParts(glb []byte) (map[string]json.RawMessage, []byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, nil, errors.New("truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, nil, errors.New("malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, nil, err
	}
	return doc, bin, nil
}

// glbNodeNames returns the index of the first node of each name.
func GlbNodeNames(doc map[string]json.RawMessage) (map[string]int, error) {
	var nodes []struct {
		Name string `json:"name"`
	}
	if raw, ok := doc["nodes"]; ok {
		if err := json.Unmarshal(raw, &nodes); err != nil {
			return nil, fmt.Errorf("nodes: %w", err)
		}
	}
	out := map[string]int{}
	for i, n := range nodes {
		if _, dup := out[n.Name]; !dup && n.Name != "" {
			out[n.Name] = i
		}
	}
	return out, nil
}

// setGLBExtension sets the top-level extension name of doc to v and lists it in extensionsUsed.
func InternalSetGLBExtension(doc map[string]json.RawMessage, name string, v any) error {
	exts := map[string]json.RawMessage{}
	if raw, ok := doc["extensions"]; ok {
		if err := json.Unmarshal(raw, &exts); err != nil {
			return fmt.Errorf("extensions: %w", err)
		}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	exts[name] = raw
	if doc["extensions"], err = json.Marshal(exts); err != nil {
		return err
	}
	return UseGLBExtension(doc, name)
}

func UseGLBExtension(doc map[string]json.RawMessage, name string) error {
	var used []string
	if raw, ok := doc["extensionsUsed"]; ok {
		if err := json.Unmarshal(raw, &used); err != nil {
			return fmt.Errorf("extensionsUsed: %w", err)
		}
	}
	if !slices.Contains(used, name) {
		used = append(used, name)
	}
	var err error
	doc["extensionsUsed"], err = json.Marshal(used)
	return err
}

// CarryGLBSpringBones copies the VRMC_springBone extension of the binary glTF src into dst, re-pointing each joint and collider at the node of dst with the same name, so a model that kiln mesh rewrites keeps its springs. It returns dst unchanged and false when src has none, and an error when dst lacks a node they name.
func CarryGLBSpringBones(src, dst []byte) ([]byte, bool, error) {
	sdoc, _, err := GlbParts(src)
	if err != nil {
		return dst, false, nil
	}
	var exts map[string]json.RawMessage
	if raw, ok := sdoc["extensions"]; !ok || json.Unmarshal(raw, &exts) != nil || exts["VRMC_springBone"] == nil {
		return dst, false, nil
	}
	var sb map[string]any
	if err := json.Unmarshal(exts["VRMC_springBone"], &sb); err != nil {
		return nil, false, fmt.Errorf("carry spring bones: %w", err)
	}
	var snodes []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(sdoc["nodes"], &snodes); err != nil {
		return nil, false, fmt.Errorf("carry spring bones: nodes: %w", err)
	}
	ddoc, bin, err := GlbParts(dst)
	if err != nil {
		return nil, false, fmt.Errorf("carry spring bones: %w", err)
	}
	dnodes, err := GlbNodeNames(ddoc)
	if err != nil {
		return nil, false, fmt.Errorf("carry spring bones: %w", err)
	}
	remap := func(m map[string]any, key string) error {
		f, ok := m[key].(float64)
		if !ok {
			return nil
		}
		i := int(f)
		if i < 0 || i >= len(snodes) {
			return fmt.Errorf("carry spring bones: node %d is out of range", i)
		}
		j, ok := dnodes[snodes[i].Name]
		if !ok {
			return fmt.Errorf("carry spring bones: the output has no node %q", snodes[i].Name)
		}
		m[key] = j
		return nil
	}
	list := func(v any) []any { l, _ := v.([]any); return l }
	for _, c := range list(sb["colliders"]) {
		if m, ok := c.(map[string]any); ok {
			if err := remap(m, "node"); err != nil {
				return nil, false, err
			}
		}
	}
	for _, s := range list(sb["springs"]) {
		m, ok := s.(map[string]any)
		if !ok {
			continue
		}
		if err := remap(m, "center"); err != nil {
			return nil, false, err
		}
		for _, j := range list(m["joints"]) {
			if jm, ok := j.(map[string]any); ok {
				if err := remap(jm, "node"); err != nil {
					return nil, false, err
				}
			}
		}
	}
	if err := InternalSetGLBExtension(ddoc, "VRMC_springBone", sb); err != nil {
		return nil, false, fmt.Errorf("carry spring bones: %w", err)
	}
	jb, err := json.Marshal(ddoc)
	if err != nil {
		return nil, false, err
	}
	return scenecore1.PackGLB(jb, bin), true, nil
}
