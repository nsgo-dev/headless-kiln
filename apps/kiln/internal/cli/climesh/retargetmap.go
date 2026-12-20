package climesh

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type RetargetmapResult struct {
	clicore.JSONResult
	Mode    string `json:"mode"`
	Input   string `json:"input"`
	Target  string `json:"target,omitempty"`
	Output  string `json:"output,omitempty"`
	MapFile string `json:"mapFile,omitempty"`
	*animcore.RigBoneMap
	Rename         *animcore.RigRenameReport     `json:"rename,omitempty"`
	IKBones        *animcore.UnrealIKBonesReport `json:"ikBones,omitempty"`
	PairMap        *animcore.RigPairMap          `json:"pairMap,omitempty"`
	BoneMapFile    string                        `json:"boneMapFile,omitempty"`
	BoneMapMissing []string                      `json:"boneMapMissingRoles,omitempty"`
}

func LoadGLTFModel(path string) (*gltf.Document, error) {
	doc, err := LoadGLTFDocument(path)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	return doc, nil
}

func WriteJSONFile(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, buf.Bytes())
}

// WriteNSGoBoneMap writes a rig's canonical slots (slot to bone name) as an NSGo Game humanoid bone map at path, after reading the encoded file back with NSGo Game's own decoder, and returns the humanoid roles it leaves unmapped.
func WriteNSGoBoneMap(path string, slots map[string]string) ([]string, error) {
	m, missing, err := animcore.NSGoBoneMap(slots)
	if err != nil {
		return nil, err
	}
	data, err := anim3d.EncodeBoneMap(m)
	if err == nil {
		_, err = anim3d.DecodeBoneMap(data)
	}
	if err != nil {
		return nil, fmt.Errorf("retargetmap: NSGo Game bone map: %w", err)
	}
	return missing, mediaexr.WriteFile(path, data)
}
