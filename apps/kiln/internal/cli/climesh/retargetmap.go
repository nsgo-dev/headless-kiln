package climesh

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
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
	Rename  *animcore.RigRenameReport     `json:"rename,omitempty"`
	IKBones *animcore.UnrealIKBonesReport `json:"ikBones,omitempty"`
	PairMap *animcore.RigPairMap          `json:"pairMap,omitempty"`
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
