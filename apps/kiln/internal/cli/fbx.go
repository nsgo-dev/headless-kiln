package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// modelDirFS returns the directory of the model file at absModel as a file system, and the name the scene loader reads the model by in it: an .fbx, .vox or .ply converted to a .glb served beside it (scene.FBXModelFS, scene.VoxModelFS, scene.PLYModelFS), any other model as it is.
func modelDirFS(absModel string) (fs.FS, string, error) {
	dir, base := os.DirFS(filepath.Dir(absModel)), filepath.Base(absModel)
	if isVox(absModel) {
		fsys, name, _, err := scene.VoxModelFS(dir, base)
		return fsys, name, err
	}
	if isPLY(absModel) {
		fsys, name, _, err := scene.PLYModelFS(dir, base)
		return fsys, name, err
	}
	fsys, name, _, err := scene.FBXModelFS(dir, base)
	return fsys, name, err
}

// isVox reports whether path names a MagicaVoxel .vox file.
func isVox(path string) bool { return strings.EqualFold(filepath.Ext(path), ".vox") }

// convertVoxFile converts the .vox at path to GLB bytes.
func convertVoxFile(path string, opts scene.VoxOptions) ([]byte, scene.VoxReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, scene.VoxReport{}, err
	}
	return scene.ConvertVox(data, opts)
}

// isPLY reports whether path names a Stanford .ply file.
func isPLY(path string) bool { return strings.EqualFold(filepath.Ext(path), ".ply") }

// convertPLYFile converts the .ply mesh at path to GLB bytes.
func convertPLYFile(path string) ([]byte, scene.PLYReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, scene.PLYReport{}, err
	}
	return scene.ConvertPLY(data)
}

// isFBX reports whether path names an .fbx file.
func isFBX(path string) bool { return strings.EqualFold(filepath.Ext(path), ".fbx") }

// convertFBXFile converts the .fbx at path to GLB bytes, reading the textures it names from beside it.
func convertFBXFile(path string) ([]byte, scene.FBXReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, scene.FBXReport{}, err
	}
	glb, rep, err := scene.ConvertFBX(data, os.DirFS(filepath.Dir(path)), ".")
	if err != nil {
		return nil, rep, err
	}
	return glb, rep, nil
}

// loadGLTFDocument parses the model at path as a glTF document: a .glb as it is, an .fbx, .vox or .ply converted, a .gltf with the files it names.
func loadGLTFDocument(path string) (*gltf.Document, error) {
	switch {
	case isVox(path):
		glb, _, err := convertVoxFile(path, scene.VoxOptions{})
		if err != nil {
			return nil, err
		}
		return gltf.Load(glb, nil)
	case isPLY(path):
		glb, _, err := convertPLYFile(path)
		if err != nil {
			return nil, err
		}
		return gltf.Load(glb, nil)
	case isFBX(path):
		glb, _, err := convertFBXFile(path)
		if err != nil {
			return nil, err
		}
		return gltf.Load(glb, nil)
	case strings.EqualFold(filepath.Ext(path), ".glb"):
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return gltf.Load(data, nil)
	}
	return gltf.LoadFS(os.DirFS(filepath.Dir(path)), filepath.Base(path))
}
