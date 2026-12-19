package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
)

// modelCameraID is the object id of the camera a model file renders through when it brings none of its own.
const modelCameraID = "camera"

// buildCacheUse is how a command's model build used the build cache, reported as buildCache in its -json report: hit when the .glb was reused, miss when it was built (and stored), off with -no-cache or without a cache directory, and empty when nothing was built.
type buildCacheUse = clikit.BuildCacheUse

const (
	buildCacheHit  buildCacheUse = "hit"
	buildCacheMiss buildCacheUse = "miss"
	buildCacheOff  buildCacheUse = "off"
)

// loadModelGLB loads the .glb that a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file builds with its build command's default flags (and the -param and -seed values), or an imported .glb, .gltf, .obj or .stl as it is, into a one-object scene. A built model is what kiln render and kiln check -budget hold to account, so they see the smoothing, decimation, baked textures and skin the shipped file has. The scene is nil when a diagnostic is an error. use says how the build used the build cache.
func loadModelGLB(path string, vars modelVars) (sc *sceneclothedit1.Scene, ds []diag.Diagnostic, use buildCacheUse, err error) {
	if vars.variant != "" {
		sc, ds, err := loadModelVariant(path, vars.variant)
		return sc, ds, "", err
	}
	modelPath := path
	var buildDiags []diag.Diagnostic
	if kind, define := modelBuilder(path); define != nil {
		dir, err := os.MkdirTemp("", "kiln-model-*")
		if err != nil {
			return nil, nil, "", err
		}
		defer os.RemoveAll(dir)
		modelPath = filepath.Join(dir, sanitizeFilePart(sceneBase(path))+".glb")
		var cache *buildCache
		if !vars.noCache {
			cache = openBuildCache(path, kind, vars.args())
		}
		use = buildCacheOff
		if cache != nil {
			use = buildCacheMiss
		}
		if glb, ds, ok := cache.lookup(); ok {
			if err := os.WriteFile(modelPath, glb, 0o644); err != nil {
				return nil, nil, "", err
			}
			sc, ds, err := loadBuiltGLB(path, modelPath, ds)
			return sc, ds, buildCacheHit, err
		}
		var out bytes.Buffer
		fs := flag.NewFlagSet("kiln "+kind, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		exec := define(&app{stdin: bytes.NewReader(nil), stdout: &out, stderr: io.Discard}, fs)
		args := append([]string{"-o", modelPath, "-json"}, vars.args()...)
		if err := fs.Parse(args); err != nil {
			return nil, nil, use, err
		}
		runErr := exec([]string{path})
		var built result
		if err := json.Unmarshal(out.Bytes(), &built); err != nil {
			return nil, nil, use, errors.Join(fmt.Errorf("kiln %s %s wrote no report: %w", kind, path, err), runErr)
		}
		if runErr != nil || diag.HasErrors(built.Diagnostics) {
			if !diag.HasErrors(built.Diagnostics) {
				return nil, built.Diagnostics, use, fmt.Errorf("kiln %s %s: %v", kind, path, runErr)
			}
			return nil, built.Diagnostics, use, nil
		}
		buildDiags = built.Diagnostics
		cache.store(modelPath, buildDiags)
	}
	sc, ds, err = loadBuiltGLB(path, modelPath, buildDiags)
	return sc, ds, use, err
}

// loadBuiltGLB loads modelPath, the .glb built from the model file at path (or path itself), into a one-object scene, after the build's own diagnostics buildDiags.
func loadBuiltGLB(path, modelPath string, buildDiags []diag.Diagnostic) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	sc, ds, _, err := loadBakeInput(modelPath)
	if modelPath != path {
		// The findings of loading the built .glb name the temporary file; the model file is the one to change.
		for i := range ds {
			ds[i].File = path
		}
	}
	ds = append(buildDiags, ds...)
	if err != nil || diag.HasErrors(ds) {
		return nil, ds, err
	}
	if sc == nil || sc.Built == nil {
		return nil, ds, fmt.Errorf("%s built no scene", path)
	}
	sc.Path = path
	return sc, ds, nil
}

// variantUsage is the usage of -variant on the commands that draw a model.
const variantUsage = "draw a .glb or .gltf with the materials of its KHR_materials_variants variant `name`, as kiln inspect lists them"

// checkVariantInput reports -variant given with an input that is not a .glb or .gltf, the only files that carry variants.
func checkVariantInput(variant, path string) error {
	if variant == "" {
		return nil
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".glb" && ext != ".gltf" {
		return usagef("-variant needs a .glb or .gltf model, got %s", path)
	}
	return nil
}

// loadModelVariant loads the .glb or .gltf at path into a one-object scene, as loadBakeInput does, with every primitive drawing the material the named KHR_materials_variants variant gives it. The scene is nil when a diagnostic is an error.
func loadModelVariant(path, variant string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, nil, err
	}
	sel, err := authorbuild.SelectGLBVariant(data, variant)
	if ve, ok := errors.AsType[*authorbuild.VariantError](err); ok {
		return nil, nil, usagef("-variant: %s: %v", path, ve)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	dir, name := filepath.Dir(abs), filepath.Base(abs)
	stem := sanitizeFilePart(strings.TrimSuffix(name, filepath.Ext(name)))
	wrapper := filepath.Join(dir, "_kiln_bakemaps_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(stem, stem, name), scenecore2.LoadOptions{FS: scenelod.ReplaceFS(os.DirFS(dir), map[string][]byte{name: sel})})
	ds = scenecore4.WrappedModelDiagnostics(wrapper, path, ds)
	if err != nil || diag.HasErrors(ds) {
		return nil, ds, err
	}
	if sc == nil || sc.Built == nil {
		return nil, ds, fmt.Errorf("%s built no scene", path)
	}
	sc.Path = path
	return sc, ds, nil
}

// modelBuilder returns the command that builds a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file into a mesh, and nil for anything else. It names the define functions rather than the commands, which would close an initialization cycle through the command table.
func modelBuilder(path string) (string, func(*app, *flag.FlagSet) func([]string) error) {
	switch {
	case isCADFile(path):
		return "cad", defineCAD
	case isSculptFile(path):
		return "sculpt", defineSculpt
	case isAssemblyFile(path):
		return "assemble", defineAssemble
	}
	return "", nil
}

// loadModelScene is loadModelGLB staged for rendering: the calibrated studio lights unless the model brings lights of its own, and a current camera at the 3/4 view kiln cad -preview and kiln sculpt -preview use, framing the model for images of the given aspect (width / height). With camera set it selects that camera of the model instead.
func loadModelScene(path, camera string, aspect float32, vars modelVars) (*sceneclothedit1.Scene, []diag.Diagnostic, buildCacheUse, error) {
	sc, ds, use, err := loadModelGLB(path, vars)
	if sc == nil {
		return nil, ds, use, err
	}
	b := sc.Built
	if len(b.Lights) == 0 {
		scenecore8.ApplyStudioLighting(b)
	}
	if camera != "" {
		if _, ok := scenecore5.SetActiveCamera(b, camera); !ok {
			return nil, ds, use, usagef("-camera: %s has no camera %q; its cameras: %v", path, camera, scenecore4.CameraIDs(b))
		}
		return sc, ds, use, nil
	}
	bounds, ok, _ := scenecore8.TargetBounds(b, "")
	if !ok {
		return sc, ds, use, nil
	}
	cam := scenecore7.OrbitCamera(bounds, 32, 22, 0, 38, aspect)
	n := scene3d.NewNode(modelCameraID)
	n.SetPosition(cam.Pos)
	n.SetRotation(cam.Rot)
	fov := math3d.RadToDeg(cam.Projection.FOVY)
	near, far := cam.Projection.Near, cam.Projection.Far
	mc := &scenemodel.Camera{Node: n, Object: modelCameraID}
	mc.Doc.FOV, mc.Doc.Near, mc.Doc.Far = &fov, &near, &far
	b.Cameras = append(b.Cameras, mc)
	scenecore4.SetActiveCameraPtr(b, mc)
	return sc, ds, use, nil
}
