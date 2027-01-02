// Package scene loads a kiln scene file, an NSGo Game scene (sceneformat v4), and reports everything wrong with it as diagnostics: schema, parse, kiln's document lints and the build, which goes on past objects that fail so one run reports them all.
package scenecore2

import (
	"context"
	"errors"
	"io/fs"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// ErrNotBuilt is the error of a scene or model that could not be built at all; the diagnostics say why. Load returns it wrapped with them, see NotBuilt.
var ErrNotBuilt = errors.New("scene: nothing could be built")

// NotBuilt returns ErrNotBuilt with the diagnostics that say why, so the error alone names the cause and its fix.
func NotBuilt(ds []diag.Diagnostic) error { return diag.Failed(ErrNotBuilt, ds) }

// LoadOptions configures Load.
type LoadOptions struct {
	// AssetRoot and ProjectPath identify an explicit project directory and its slash-separated scene path for sidecar discovery.
	AssetRoot, ProjectPath string
	// Camera, when set, names the camera to look through: a camera object of the scene, or a camera on a glTF node of a model by the ID NSGo Game gives it ("<object>/<name>" or "<object>/#<index>", see CameraIDs). It becomes the only current camera.
	Camera string
	// FS, when non-nil, replaces os.DirFS(filepath.Dir(path)) as the asset filesystem for resolving materials, models, lightmaps and instanced scenes.
	FS fs.FS
	// SkipAutoLightmaps disables probing for a <scene>.lightmaps.yaml sidecar (used for synthetic wrapper scenes around standalone models).
	SkipAutoLightmaps bool
	// Context, when non-nil, cancels scene loading before/between build attempts.
	Context context.Context
	// MaterialVariants keeps each glTF primitive's KHR_materials_variants on its built part, for a command that re-exports the model as a .glb, whose exporter writes them back. Other commands load without it, so the variant materials do not count among the built materials.
	MaterialVariants bool
	// PackedImages leaves the pictures of glTF models as they lie in the file, for a command that only passes them on: the exporter writes them back byte for byte.
	PackedImages bool
}
