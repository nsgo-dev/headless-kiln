package kiln

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

// SceneOptions configures LoadScene, LoadSceneFS, and LoadSceneBytes.
type SceneOptions struct {
	// Camera, when non-empty, selects the camera with this ID (CameraIDs) as the only current camera: a scene camera object, or a camera on a glTF node of a model as "<object>/<name>" or "<object>/#<index>".
	Camera string
	// StudioLighting replaces scene lights with Kiln's calibrated 3-point studio lookdev rig and ensures ambient fill and backdrop sky when missing.
	StudioLighting bool
	// Isolate restricts visible drawables to these object IDs and their subtrees. Lights and cameras are never hidden.
	Isolate []string
	// Hide excludes these object IDs and their subtrees from rendering.
	Hide []string
	// BakeProbes bakes any unbaked reflectionProbe and lightProbeGrid objects at rest pose after loading.
	BakeProbes bool
	// ProbeCacheDir overrides the probe cache directory when BakeProbes is true (empty uses <user cache dir>/kiln/probes; "-" disables disk caching).
	ProbeCacheDir string
}

// ModelOptions configures LoadModel and LoadModelFS for standalone .glb, .gltf, .obj, and .stl models.
// The zero value auto-frames the model with a 3/4 camera, centers it horizontally, grounds its bottom at Y=0, and lights it with a key/fill rig without a ground plane (ready for transparent compositing).
type ModelOptions struct {
	// NoCenter disables horizontal centering at X=0, Z=0 (and Y=0 when NoGround is also true).
	NoCenter bool
	// NoGround disables placing the bottom of the model at Y=0.
	NoGround bool
	// Floor adds a neutral ground plane under the model (matching kiln import -floor).
	Floor bool
	// NormalizeSize, when > 0, uniformly scales the model so its largest dimension equals NormalizeSize metres.
	NormalizeSize float64
	// StudioLighting replaces the default key/fill lights with Kiln's 3-point studio lookdev rig.
	StudioLighting bool
}

// Scene holds a loaded and built 3D scene ready for animation and headless rendering.
type Scene struct {
	inner *sceneclothedit1.Scene
}

// LoadScene reads and builds a *.scene.yaml file from the local filesystem.
// Relative assets (materials, models, lightmaps, instanced scenes) resolve against filepath.Dir(scenePath).
func LoadScene(scenePath string, opts SceneOptions) (*Scene, []Diagnostic, error) {
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{Camera: opts.Camera})
	return finalizeScene(sc, ds, err, opts)
}

// LoadSceneFS reads and builds a *.scene.yaml file from fsys.
// Relative assets resolve against the directory of scenePath within fsys.
func LoadSceneFS(fsys fs.FS, scenePath string, opts SceneOptions) (*Scene, []Diagnostic, error) {
	if fsys == nil {
		return nil, nil, errors.New("kiln: nil filesystem")
	}
	clean := path.Clean(filepath.ToSlash(scenePath))
	if !fs.ValidPath(clean) || clean == "." {
		return nil, nil, fmt.Errorf("kiln: invalid scene path %q", scenePath)
	}
	data, err := fs.ReadFile(fsys, clean)
	if err != nil {
		return nil, nil, err
	}
	dir := path.Dir(clean)
	subFS := fsys
	if dir != "." {
		subFS, err = fs.Sub(fsys, dir)
		if err != nil {
			return nil, nil, err
		}
	}
	return LoadSceneBytes(clean, data, subFS, opts)
}

// LoadSceneBytes parses, lints, and builds an in-memory *.scene.yaml document whose logical path is scenePath.
// When fsys is non-nil, relative assets resolve from fsys; otherwise they resolve from os.DirFS(filepath.Dir(scenePath)).
func LoadSceneBytes(scenePath string, data []byte, fsys fs.FS, opts SceneOptions) (*Scene, []Diagnostic, error) {
	sc, ds, err := sceneclothedit1.LoadBytes(scenePath, data, scenecore2.LoadOptions{
		Camera: opts.Camera,
		FS:     fsys,
	})
	return finalizeScene(sc, ds, err, opts)
}

// LoadModel loads a standalone .glb, .gltf, .obj, or .stl model from the local filesystem into a ready-to-render Scene with auto-framing, grounding, and optional scale normalization.
func LoadModel(modelPath string, opts ModelOptions) (*Scene, []Diagnostic, error) {
	absPath, err := filepath.Abs(modelPath)
	if err != nil {
		return nil, nil, err
	}
	dir := filepath.Dir(absPath)
	base := filepath.Base(absPath)
	return LoadModelFS(os.DirFS(dir), base, opts)
}

// LoadModelFS loads a standalone .glb, .gltf, .obj, or .stl model from fsys into a ready-to-render Scene with auto-framing, grounding, and optional scale normalization.
func LoadModelFS(fsys fs.FS, modelPath string, opts ModelOptions) (*Scene, []Diagnostic, error) {
	sc, ds, err := sceneclothedit1.LoadModelFS(fsys, modelPath, scenecore2.ImportOptions{
		Center:        !opts.NoCenter,
		Ground:        !opts.NoGround,
		Floor:         opts.Floor,
		NormalizeSize: opts.NormalizeSize,
	})
	return finalizeScene(sc, ds, err, SceneOptions{
		StudioLighting: opts.StudioLighting,
	})
}

func finalizeScene(sc *sceneclothedit1.Scene, ds []diag.Diagnostic, err error, opts SceneOptions) (*Scene, []Diagnostic, error) {
	if err != nil || sc == nil || sc.Built == nil {
		var wrapped *Scene
		if sc != nil {
			wrapped = &Scene{inner: sc}
		}
		return wrapped, fromInternalDiags(ds), err
	}
	if opts.StudioLighting {
		scenecore8.ApplyStudioLighting(sc.Built)
	}
	if len(opts.Isolate) > 0 || len(opts.Hide) > 0 {
		if _, visErr := scenecore6.ApplyVisibility(sc.Built, opts.Isolate, opts.Hide); visErr != nil {
			return nil, fromInternalDiags(ds), visErr
		}
	}
	if opts.BakeProbes {
		probeDs := scenelighting.BakeProbes(sc, scenelighting.ProbeBakeOptions{CacheDir: opts.ProbeCacheDir})
		if len(probeDs) > 0 {
			ds = append(ds, probeDs...)
			diag.Sort(ds)
		}
	}
	return &Scene{inner: sc}, fromInternalDiags(ds), nil
}

// Built returns the underlying NSGo Game scenemodel.Built, or nil if the scene was not built.
// Callers (such as hardware GPU viewports) can pass the returned *scenemodel.Built directly to scenemodel.NewRenderer.
func (s *Scene) Built() *scenemodel.Built {
	if s == nil || s.inner == nil {
		return nil
	}
	return s.inner.Built
}

// World returns the underlying NSGo Game scene3d.Scene (root node and spatial index), or nil if the scene was not built.
func (s *Scene) World() *scene3d.Scene {
	if s == nil || s.inner == nil {
		return nil
	}
	return s.inner.World
}

// Path returns the logical path the scene was loaded from.
func (s *Scene) Path() string {
	if s == nil || s.inner == nil {
		return ""
	}
	return s.inner.Path
}

// ObjectIDs returns the scene's object IDs in depth-first document order.
func (s *Scene) ObjectIDs() []string {
	if s == nil || s.inner == nil {
		return nil
	}
	return slices.Clone(s.inner.Order)
}

// CameraIDs returns the IDs of all cameras in the built scene: a scene camera's object ID, and for a camera on a glTF node of a model the "<object>/<name>" or "<object>/#<index>" ID NSGo Game gives it (scenemodel.Camera.Object).
func (s *Scene) CameraIDs() []string {
	if s == nil || s.inner == nil || s.inner.Built == nil {
		return nil
	}
	return scenecore4.CameraIDs(s.inner.Built)
}

// Bounds computes the world-space AABB of objectID (including descendant drawables and current skinned pose), or of all visible drawables when objectID is "".
func (s *Scene) Bounds(objectID string) (AABB, bool, error) {
	if s == nil || s.inner == nil || s.inner.Built == nil {
		return AABB{}, false, ErrNotBuilt
	}
	return scenecore8.TargetBounds(s.inner.Built, objectID)
}

// ActiveCamera returns the scene's active camera configured for the given viewport aspect ratio (width/height).
// Call after posing a cutscene so animated camera nodes reflect their current transform.
func (s *Scene) ActiveCamera(aspect float32) (*Camera, bool) {
	if s == nil || s.inner == nil || s.inner.Built == nil {
		return nil, false
	}
	if aspect <= 0 {
		aspect = 16.0 / 9.0
	}
	return s.inner.Built.ActiveCamera(aspect)
}

// SetActiveCamera temporarily selects the camera with objectID as the active camera and returns a restore closure.
func (s *Scene) SetActiveCamera(objectID string) (restore func(), ok bool) {
	if s == nil || s.inner == nil || s.inner.Built == nil {
		return func() {}, false
	}
	return scenecore5.SetActiveCamera(s.inner.Built, objectID)
}

// ApplyStudioLighting temporarily replaces scene lights with Kiln's 3-point studio lookdev rig and returns a restore closure.
func (s *Scene) ApplyStudioLighting() (restore func()) {
	if s == nil || s.inner == nil || s.inner.Built == nil {
		return func() {}
	}
	return scenecore8.ApplyStudioLighting(s.inner.Built)
}

// ApplyVisibility temporarily applies isolate/hide object visibility filters and returns a restore closure.
func (s *Scene) ApplyVisibility(isolateIDs, hideIDs []string) (restore func(), err error) {
	if s == nil || s.inner == nil || s.inner.Built == nil {
		return func() {}, ErrNotBuilt
	}
	return scenecore6.ApplyVisibility(s.inner.Built, isolateIDs, hideIDs)
}
