package clicore

import (
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

type LodLevelResult struct {
	Level int     `json:"level"`
	Ratio float64 `json:"ratio"`
	// RatioReached is the level's share of the triangles of the model the chain was decimated from, above Ratio when decimation could not reach it.
	RatioReached float64 `json:"ratioReached,omitempty"`
	// File is the file holding the level: the one .glb of the whole chain, or a file of its own in the other formats.
	File string `json:"file"`
	// MinScreenRatio is the import sidecar's threshold for the level in a .glb chain: the smallest share of the viewport height at which the engine draws it.
	MinScreenRatio *float32 `json:"minScreenRatio,omitempty"`
	// Sidecars are the files an .obj level references, written beside it: its material library and base colour maps.
	Sidecars  []string `json:"sidecars,omitempty"`
	Triangles int      `json:"triangles"`
	// KeptTriangles are the triangles of Triangles that every level draws undecimated: a painted face's decals.
	KeptTriangles int `json:"keptTriangles,omitempty"`
	Vertices      int `json:"vertices"`
	Bytes         int `json:"bytes,omitempty"`
	// Target is the triangle count -lods asked of the level, when it named one rather than a ratio.
	Target int `json:"target,omitempty"`
	// Deviation is how far the level lies from the model it was decimated from.
	Deviation *scenemesh.Deviation `json:"deviation,omitempty"`
	// Shells counts the separate shells the level leaves out, when any are.
	Shells *scenelod.ShellReport `json:"shells,omitempty"`
	// FreeSeams says the level was decimated across the UV seams and its texture coordinates projected back from the source, as -free-seams does, which kiln does by itself for a level that holding the seams kept well past its target.
	FreeSeams bool `json:"freeSeams,omitempty"`
}

// isMeshModel reports whether path names a model file kiln mesh loads on its own rather than a scene; an .fbx, .vox, .ply, .map, USD, Collada, Alembic, 3MF, .blend or VRM file is converted as it loads (climesh.LoadMeshInput).
func IsMeshModel(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".glb", ".gltf", ".obj", ".stl", ".fbx", ".vox", ".ply", ".map", ".usda", ".usdc", ".usdz", ".usd", ".dae", ".abc", ".3mf", ".blend", ".vrm":
		return true
	}
	return false
}

// IsConvertedModel reports whether path names a model file IsMeshModel takes that a scene's model: cannot load, which kiln converts to a .glb as it reads it: an .fbx, .vox, .ply, .map, USD, Collada, Alembic, 3MF, .blend or VRM file.
func IsConvertedModel(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".glb", ".gltf", ".obj", ".stl":
		return false
	}
	return IsMeshModel(path)
}

// ModelArgExts lists the model file extensions IsMeshModel takes for a command's Args, after the stem: model + ModelArgExts reads model.glb|.gltf|...
const ModelArgExts = clikit.ModelArgExts
