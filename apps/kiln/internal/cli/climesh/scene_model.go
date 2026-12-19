package climesh

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// SceneModel is a model file a scene that kiln writes draws: FS and Name are where the scene builder reads it, and Ref is the path the written scene names it by.
type SceneModel struct {
	FS   fs.FS
	Name string
	Ref  string
	// Converted is the .glb a model a scene's model: cannot load is converted to for the scene to draw, <model file name>.glb as kiln import names it, beside the scene so the scene names it without a directory wherever -o puts it. Empty for a .glb, .gltf, .obj or .stl, which the scene draws where it is.
	Converted string
	glb       []byte
}

// OpenSceneModel prepares the model file at path for a scene written to out, or to stdout when out is "-". A model kiln converts is converted in memory; WriteConverted writes it.
func OpenSceneModel(path, out string) (*SceneModel, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, err
	}
	dir, base := filepath.Dir(abs), filepath.Base(abs)
	if !clicore.IsConvertedModel(abs) {
		ref := base
		if out != "-" {
			if absOut, err := filepath.Abs(out); err == nil {
				if rel, err := filepath.Rel(filepath.Dir(absOut), abs); err == nil && !strings.HasPrefix(rel, "..") {
					ref = filepath.ToSlash(rel)
				}
			}
		}
		return &SceneModel{FS: os.DirFS(dir), Name: base, Ref: ref}, nil
	}
	if out == "-" {
		return nil, clicore.Usagef("-o - has no directory to write %s converted to a .glb beside the scene; name the scene file with -o", path)
	}
	glb, _, err := ImportGLB(abs)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	name := base + ".glb"
	return &SceneModel{
		FS:        scenelod.ReplaceFS(os.DirFS(dir), map[string][]byte{name: glb}),
		Name:      name,
		Ref:       name,
		Converted: filepath.Join(filepath.Dir(out), name),
		glb:       glb,
	}, nil
}

// WriteConverted writes the converted model to m.Converted, if there is one.
func (m *SceneModel) WriteConverted() error {
	if m.Converted == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(m.Converted), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(m.Converted, m.glb)
}
