package scenecore4

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// GLBNodeAnimation is a glTF animation whose channels target node indices of an existing document.
type GLBNodeAnimation struct {
	Name     string
	Times    []float32
	Channels []scenecore2.GLBNodeChannel
	// Events are written to the animation's extras as NSGo Game clip events, which anim3d.ClipFromGLTF attaches to the clip.
	Events []scenecore2.GLBClipEvent
	// Loop is whether the clip repeats, written to the animation's extras as "loop", which engine import files follow; nil writes none, and keeps that of a clip it replaces.
	Loop *bool
}

// SetGLBExtension sets the root extension name of the binary glTF glb to value and lists it in extensionsUsed, leaving every other part of the file as it was.
func SetGLBExtension(glb []byte, name string, value json.RawMessage) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("set glb extension: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("set glb extension: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("set glb extension: malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, fmt.Errorf("set glb extension: %w", err)
	}
	exts := map[string]json.RawMessage{}
	var used []string
	if raw, ok := doc["extensions"]; ok {
		if err := json.Unmarshal(raw, &exts); err != nil {
			return nil, fmt.Errorf("set glb extension: extensions: %w", err)
		}
	}
	if raw, ok := doc["extensionsUsed"]; ok {
		if err := json.Unmarshal(raw, &used); err != nil {
			return nil, fmt.Errorf("set glb extension: extensionsUsed: %w", err)
		}
	}
	exts[name] = value
	if !slices.Contains(used, name) {
		used = append(used, name)
	}
	for key, v := range map[string]any{"extensions": exts, "extensionsUsed": used} {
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
	return scenecore1.PackGLB(jb, bin), nil
}
