package clikit

import (
	"os"
	"path/filepath"
	"strings"
)

// ModelArgExts lists the extensions of the model files kiln reads, for a command's Args after the stem: model + ModelArgExts reads model.glb|.gltf|...
const ModelArgExts = ".glb|.gltf|.obj|.stl|.fbx|.usda|.usdc|.usdz|.dae|.abc|.3mf|.blend|.vox|.ply|.map|.vrm"

// ModelGLB returns the path of a .glb holding the model file at path, for command cmd: path itself when it is a .glb, else the model a.ImportModel converts, written to a temporary file that done removes. A command reports path, not the returned one, as its input. Any other file is a usage error.
func (a *IO) ModelGLB(cmd, path string) (glb string, done func(), err error) {
	if strings.EqualFold(filepath.Ext(path), ".glb") {
		return path, func() {}, nil
	}
	if a.ImportModel != nil {
		data, ok, err := a.ImportModel(path)
		if ok {
			if err != nil {
				return "", nil, err
			}
			dir, err := os.MkdirTemp("", "kiln-model-")
			if err != nil {
				return "", nil, err
			}
			glb = filepath.Join(dir, strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))+".glb")
			if err := os.WriteFile(glb, data, 0o644); err != nil {
				os.RemoveAll(dir)
				return "", nil, err
			}
			return glb, func() { os.RemoveAll(dir) }, nil
		}
	}
	return "", nil, Usagef("%s input %q must be a model file (%s)", cmd, path, ModelArgExts)
}
