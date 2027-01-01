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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbximport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ModelDirFS returns the directory of the model file at absModel as a file system, and the name the scene loader reads the model by in it: an .fbx, .vox, .ply, .map, USD, Collada, Alembic, 3MF, .blend or VRM file converted to a .glb served beside it (scenefbximport.FBXModelFS, sceneboids.VoxModelFS, scenelighting.PLYModelFS, scenepagoda.MapModelFS, sceneimport.ModelFS, sceneface.ImportVRM), any other model as it is.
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
	if IsUSD(absModel) || IsCollada(absModel) || IsAlembic(absModel) || Is3MF(absModel) || IsBlend(absModel) {
		if IsBlend(absModel) {
			dir = sceneimport.BlendDir(filepath.Dir(absModel))
		}
		fsys, name, _, err := sceneimport.ModelFS(dir, base)
		return fsys, name, err
	}
	if IsVRM(absModel) {
		glb, _, err := ConvertVRMFile(absModel)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", base, err)
		}
		return scenelod.ReplaceFS(dir, map[string][]byte{base + ".glb": glb}), base + ".glb", nil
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

// IsUSD reports whether path names a USD file: .usda, .usdc, .usdz or .usd.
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

// IsVRM reports whether path names a VRM avatar, a .vrm file.
func IsVRM(path string) bool { return strings.EqualFold(filepath.Ext(path), ".vrm") }

// ConvertVRMFile converts the VRM 0.x or 1.0 avatar at path to the .glb kiln works on (sceneface.ImportVRM).
func ConvertVRMFile(path string) ([]byte, scenelod.VRMImportReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, scenelod.VRMImportReport{}, err
	}
	return sceneface.ImportVRM(data)
}

// IsAlembic reports whether path names an Alembic .abc file.
func IsAlembic(path string) bool { return sceneimport.IsAlembic(path) }

// ConvertAlembicFile converts the Alembic cache at path to GLB bytes.
func ConvertAlembicFile(path string) ([]byte, sceneimport.Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, sceneimport.Report{}, err
	}
	return sceneimport.ConvertAlembic(data)
}

// Is3MF reports whether path names a 3D Manufacturing Format .3mf package.
func Is3MF(path string) bool { return sceneimport.Is3MF(path) }

// Convert3MFFile converts the .3mf package at path to GLB bytes.
func Convert3MFFile(path string) ([]byte, sceneimport.Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, sceneimport.Report{}, err
	}
	return sceneimport.Convert3MF(data)
}

// IsBlend reports whether path names a Blender .blend file.
func IsBlend(path string) bool { return sceneimport.IsBlend(path) }

// ConvertBlendFile converts the .blend file at path to GLB bytes, reading the images, fonts and other files it links by its relative // paths (sceneimport.BlendDir).
func ConvertBlendFile(path string, opts sceneimport.BlendOptions) ([]byte, sceneimport.Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, sceneimport.Report{}, err
	}
	if opts.FileName == "" {
		opts.FileName = filepath.Base(path)
	}
	return sceneimport.ConvertBlend(data, sceneimport.BlendDir(filepath.Dir(path)), ".", opts)
}

// ImportGLB converts the model file at path that is not glTF to GLB bytes: an .fbx, .vox, .ply, .map, USD, Collada, Alembic, 3MF, .blend or VRM file as kiln convert converts it with its default flags, and an .obj or .stl through the scene loader, with its clips. A .blend file that draws nothing, which kiln convert writes as a GLB of its nodes, is sceneimport.ErrBlendDrawsNothing, as the callers need a model. ok is false for a .glb or .gltf, which a caller reads as it is.
func ImportGLB(path string) (glb []byte, ok bool, err error) {
	switch {
	case IsMap(path):
		glb, _, err = ConvertMapFile(path, scenepagoda.MapOptions{})
	case IsVox(path):
		glb, _, err = ConvertVoxFile(path, sceneboids.VoxOptions{})
	case IsPLY(path):
		glb, _, err = ConvertPLYFile(path)
	case IsFBX(path):
		glb, _, err = ConvertFBXFile(path)
	case IsUSD(path):
		glb, _, err = ConvertUSDFile(path)
	case IsCollada(path):
		glb, _, err = ConvertColladaFile(path)
	case IsAlembic(path):
		glb, _, err = ConvertAlembicFile(path)
	case Is3MF(path):
		glb, _, err = Convert3MFFile(path)
	case IsVRM(path):
		glb, _, err = ConvertVRMFile(path)
	case IsBlend(path):
		var rep sceneimport.Report
		if glb, rep, err = ConvertBlendFile(path, sceneimport.BlendOptions{}); err == nil && !rep.Draws() {
			glb, err = nil, sceneimport.ErrBlendDrawsNothing
		}
	case isOBJOrSTL(path):
		glb, err = assetSceneGLB(path)
	default:
		return nil, false, nil
	}
	return glb, true, err
}

// assetSceneGLB loads the model at path as kiln import stages it and writes it as a .glb, its clips sampled at 30 frames a second, as kiln convert does for an .obj, .stl or .gltf.
func assetSceneGLB(path string) ([]byte, error) {
	sc, _, err := LoadAssetScene(path)
	if err != nil {
		return nil, err
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
	return glb, err
}

// ImportModelGLB is ImportGLB that also converts a .gltf, as kiln convert does, for a command that reads only .glb files (clikit.IO.ImportModel).
func ImportModelGLB(path string) (glb []byte, ok bool, err error) {
	if strings.EqualFold(filepath.Ext(path), ".gltf") {
		glb, err = assetSceneGLB(path)
		return glb, true, err
	}
	return ImportGLB(path)
}

// isOBJOrSTL reports whether path names an .obj or .stl file.
func isOBJOrSTL(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".obj" || ext == ".stl"
}

// ReadModelGLTF returns the model file at path as glTF: a .glb or .gltf file's own bytes, and any other model file converted by ImportGLB.
func ReadModelGLTF(path string) ([]byte, error) {
	if glb, ok, err := ImportGLB(path); ok {
		return glb, err
	}
	return os.ReadFile(path)
}

// loadGLTFDocument parses the model at path as a glTF document: a .glb as it is, any other model file but a .gltf converted by ImportGLB, a .gltf with the files it names.
func LoadGLTFDocument(path string) (*gltf.Document, error) {
	if glb, ok, err := ImportGLB(path); ok {
		if err != nil {
			return nil, err
		}
		return modelfile.Load(glb, nil)
	}
	if strings.EqualFold(filepath.Ext(path), ".glb") {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return modelfile.Load(data, nil)
	}
	return modelfile.LoadFS(os.DirFS(filepath.Dir(path)), filepath.Base(path))
}
