package climesh

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbximport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// ModelDirFS returns the directory of the model file at absModel as a file system, and the name the scene loader reads the model by in it: an .fbx, .vox, .ply, .map, USD or Collada file converted to a .glb served beside it (scenefbximport.FBXModelFS, sceneboids.VoxModelFS, scenelighting.PLYModelFS, scenepagoda.MapModelFS, sceneimport.ModelFS), any other model as it is.
func ModelDirFS(absModel string) (fs.FS, string, error) {
	dir, base := os.DirFS(filepath.Dir(absModel)), filepath.Base(absModel)
	if IsMap(absModel) {
		fsys, name, _, err := scenepagoda.MapModelFS(dir, base)
		return fsys, name, err
	}
	if IsVox(absModel) {
		fsys, name, _, err := sceneboids.VoxModelFS(dir, base)
		return fsys, name, err
	}
	if IsPLY(absModel) {
		fsys, name, _, err := scenelighting.PLYModelFS(dir, base)
		return fsys, name, err
	}
	if IsUSD(absModel) || IsCollada(absModel) {
		fsys, name, _, err := sceneimport.ModelFS(dir, base)
		return fsys, name, err
	}
	fsys, name, _, err := scenefbximport.FBXModelFS(dir, base)
	return fsys, name, err
}

// isVox reports whether path names a MagicaVoxel .vox file.
func IsVox(path string) bool { return strings.EqualFold(filepath.Ext(path), ".vox") }

// convertVoxFile converts the .vox at path to GLB bytes.
func ConvertVoxFile(path string, opts sceneboids.VoxOptions) ([]byte, sceneboids.VoxReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, sceneboids.VoxReport{}, err
	}
	return sceneboids.ConvertVox(data, opts)
}

// isPLY reports whether path names a Stanford .ply file.
func IsPLY(path string) bool { return strings.EqualFold(filepath.Ext(path), ".ply") }

// convertPLYFile converts the .ply mesh at path to GLB bytes.
func ConvertPLYFile(path string) ([]byte, scenelighting.PLYReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, scenelighting.PLYReport{}, err
	}
	return scenelighting.ConvertPLY(data)
}

// isMap reports whether path names a Quake .map file.
func IsMap(path string) bool { return strings.EqualFold(filepath.Ext(path), ".map") }

// convertMapFile converts the .map at path to GLB bytes, its textures read from textures/ beside it, and adds an empty node for each point entity that is not a light, named as its scene object, placed and turned as MapReport.Points has it.
func ConvertMapFile(path string, opts scenepagoda.MapOptions) ([]byte, scenepagoda.MapReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, scenepagoda.MapReport{}, err
	}
	opts.Textures = os.DirFS(filepath.Dir(path))
	glb, rep, err := scenepagoda.ConvertMap(data, opts)
	if err != nil {
		return nil, rep, err
	}
	var specs []authormeshislands.SocketSpec
	for _, p := range rep.Points {
		if p.Light != nil {
			continue
		}
		half := p.Yaw / 2
		specs = append(specs, authormeshislands.SocketSpec{Name: p.Name, LocalPosition: p.Position, LocalRotation: [4]float64{0, math.Sin(half), 0, math.Cos(half)}, HasQuat: true})
	}
	if len(specs) > 0 {
		if glb, _, err = authorcrowd.UpsertSockets(glb, specs); err != nil {
			return nil, rep, fmt.Errorf("scene: mark the .map's point entities: %w", err)
		}
	}
	return glb, rep, nil
}

// isFBX reports whether path names an .fbx file.
func IsFBX(path string) bool { return strings.EqualFold(filepath.Ext(path), ".fbx") }

// convertFBXFile converts the .fbx at path to GLB bytes, reading the textures it names from beside it.
func ConvertFBXFile(path string) ([]byte, scenefbx.FBXReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, scenefbx.FBXReport{}, err
	}
	glb, rep, err := scenefbximport.ConvertFBX(data, os.DirFS(filepath.Dir(path)), ".")
	if err != nil {
		return nil, rep, err
	}
	return glb, rep, nil
}

// IsUSD reports whether path names a USD file: .usda, .usdz or .usd.
func IsUSD(path string) bool { return sceneimport.IsUSD(path) }

// ConvertUSDFile converts the USD file at path to GLB bytes, the layers, references and textures it names read from beside it.
func ConvertUSDFile(path string) ([]byte, sceneimport.Report, error) {
	return sceneimport.ConvertUSD(os.DirFS(filepath.Dir(path)), filepath.Base(path))
}

// IsCollada reports whether path names a Collada .dae file.
func IsCollada(path string) bool { return sceneimport.IsCollada(path) }

// ConvertColladaFile converts the .dae at path to GLB bytes, reading the images it names from beside it.
func ConvertColladaFile(path string) ([]byte, sceneimport.Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, sceneimport.Report{}, err
	}
	return sceneimport.ConvertCollada(data, os.DirFS(filepath.Dir(path)), ".")
}

// loadGLTFDocument parses the model at path as a glTF document: a .glb as it is, an .fbx, .vox, .ply, .map, USD or Collada file converted, a .gltf with the files it names.
func LoadGLTFDocument(path string) (*gltf.Document, error) {
	switch {
	case IsMap(path):
		glb, _, err := ConvertMapFile(path, scenepagoda.MapOptions{})
		if err != nil {
			return nil, err
		}
		return gltf.Load(glb, nil)
	case IsVox(path):
		glb, _, err := ConvertVoxFile(path, sceneboids.VoxOptions{})
		if err != nil {
			return nil, err
		}
		return gltf.Load(glb, nil)
	case IsPLY(path):
		glb, _, err := ConvertPLYFile(path)
		if err != nil {
			return nil, err
		}
		return gltf.Load(glb, nil)
	case IsFBX(path):
		glb, _, err := ConvertFBXFile(path)
		if err != nil {
			return nil, err
		}
		return gltf.Load(glb, nil)
	case IsUSD(path):
		glb, _, err := ConvertUSDFile(path)
		if err != nil {
			return nil, err
		}
		return gltf.Load(glb, nil)
	case IsCollada(path):
		glb, _, err := ConvertColladaFile(path)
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
