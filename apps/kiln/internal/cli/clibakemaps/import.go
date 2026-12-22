package clibakemaps

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

type ImportResult struct {
	clicore.JSONResult
	Model      string          `json:"model"`
	Scene      string          `json:"scene,omitempty"`
	Preview    string          `json:"preview,omitempty"`
	Triangles  int             `json:"triangles"`
	Vertices   int             `json:"vertices"`
	Meshes     int             `json:"meshes"`
	Materials  int             `json:"materials"`
	Animations []string        `json:"animations,omitempty"`
	Bounds     *scenecore4.Box `json:"bounds,omitempty"`
	Scale      float64         `json:"scale"`
	Offset     scenecore2.Vec  `json:"offset"`
	// Converted is the .glb an .fbx, .vox, .ply, .map, USD, Collada, Alembic, 3MF, .blend or VRM model was converted to, which the scene draws, and FBX, Vox, PLY, Map, USD, Collada, Alembic, ThreeMF, Blend or VRM what the conversion read and left out.
	Converted string                    `json:"converted,omitempty"`
	FBX       *scenefbx.FBXReport       `json:"fbx,omitempty"`
	Vox       *sceneboids.VoxReport     `json:"vox,omitempty"`
	PLY       *scenelighting.PLYReport  `json:"ply,omitempty"`
	Map       *scenepagoda.MapReport    `json:"map,omitempty"`
	USD       *sceneimport.Report       `json:"usd,omitempty"`
	Collada   *sceneimport.Report       `json:"collada,omitempty"`
	Alembic   *sceneimport.Report       `json:"alembic,omitempty"`
	ThreeMF   *sceneimport.Report       `json:"threeMF,omitempty"`
	Blend     *sceneimport.Report       `json:"blend,omitempty"`
	VRM       *scenelod.VRMImportReport `json:"vrm,omitempty"`
	// Cutscene is the cutscene written beside the scene that plays, looping, the clips a .blend file's objects and shape keys play as their active action (Blend.ActiveClips), as the scene file has no field for a model's starting clip.
	Cutscene string `json:"cutscene,omitempty"`
	// MaterialFiles are the material files written beside the scene: the floor's and, with -look toon, the one laid over the model.
	MaterialFiles []string `json:"materialFiles,omitempty"`
	// SoundFiles are the files written beside the scene for a .blend file staged with -look blend: each speaker's sound and the sound resource its emitter plays.
	SoundFiles []string `json:"soundFiles,omitempty"`
}
