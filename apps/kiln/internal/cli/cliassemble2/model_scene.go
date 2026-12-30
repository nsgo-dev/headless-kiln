package cliassemble2

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// loadModelGLB loads the .glb that a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file builds with its build command's default flags (and the -param and -seed values), or an imported .glb, .gltf, .obj or .stl as it is, into a one-object scene. A built model is what kiln render and kiln check -budget hold to account, so they see the smoothing, decimation, baked textures and skin the shipped file has. The scene is nil when a diagnostic is an error. use says how the build used the build cache.
func LoadModelGLB(path string, vars clicore.ModelVars) (sc *sceneclothedit1.Scene, ds []diag.Diagnostic, use climesh.BuildCacheUse, err error) {
	if vars.Variant != "" {
		sc, ds, err := climesh.LoadModelVariant(path, vars.Variant)
		return sc, ds, "", err
	}
	modelPath := path
	var buildDiags []diag.Diagnostic
	if kind, define := ModelBuilder(path); define != nil {
		dir, err := os.MkdirTemp("", "kiln-model-*")
		if err != nil {
			return nil, nil, "", err
		}
		defer os.RemoveAll(dir)
		modelPath = filepath.Join(dir, clicore.SanitizeFilePart(clicore.SceneBase(path))+".glb")
		var cache *clicore.BuildCache
		if !vars.NoCache {
			cache = clicore.OpenBuildCache(path, kind, vars.Args())
		}
		use = climesh.BuildCacheOff
		if cache != nil {
			use = climesh.BuildCacheMiss
		}
		if glb, ds, ok := cache.Lookup(); ok {
			if err := os.WriteFile(modelPath, glb, 0o644); err != nil {
				return nil, nil, "", err
			}
			sc, ds, err := clibakemaps.LoadBuiltGLB(path, modelPath, ds)
			return sc, ds, climesh.BuildCacheHit, err
		}
		var out bytes.Buffer
		fs := flag.NewFlagSet("kiln "+kind, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		exec := define(&App{Stdin: bytes.NewReader(nil), Stdout: &out, Stderr: io.Discard, ForCache: true}, fs)
		args := append([]string{"-o", modelPath, "-json"}, vars.Args()...)
		if err := fs.Parse(args); err != nil {
			return nil, nil, use, err
		}
		runErr := exec([]string{path})
		var built clicore.JSONResult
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
		cache.Store(modelPath, buildDiags)
	}
	sc, ds, err = clibakemaps.LoadBuiltGLB(path, modelPath, buildDiags)
	return sc, ds, use, err
}

// modelBuilder returns the command that builds a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file into a mesh, and nil for anything else. It names the define functions rather than the commands, which would close an initialization cycle through the command table.
func ModelBuilder(path string) (string, func(*App, *flag.FlagSet) func([]string) error) {
	switch {
	case clicore.IsCADFile(path):
		return "cad", defineCAD
	case clibakemaps.IsSculptFile(path):
		return "sculpt", DefineSculpt
	case clicore.IsAssemblyFile(path):
		return "assemble", defineAssemble
	}
	return "", nil
}

// loadModelScene is loadModelGLB staged for rendering: the calibrated studio lights unless the model brings lights of its own, and a current camera at the 3/4 view kiln cad -preview and kiln sculpt -preview use, framing the model for images of the given aspect (width / height). With camera set it selects that camera of the model instead.
func LoadModelScene(path, camera string, aspect float32, vars clicore.ModelVars) (*sceneclothedit1.Scene, []diag.Diagnostic, climesh.BuildCacheUse, error) {
	sc, ds, use, err := LoadModelGLB(path, vars)
	if sc == nil {
		return nil, ds, use, err
	}
	b := sc.Built
	if len(b.Lights) == 0 {
		scenecore8.ApplyStudioLighting(b)
	}
	if camera != "" {
		if _, ok := scenecore5.SetActiveCamera(b, camera); !ok {
			return nil, ds, use, clicore.Usagef("-camera: %s has no camera %q; its cameras: %v", path, camera, scenecore4.CameraIDs(b))
		}
		return sc, ds, use, nil
	}
	bounds, ok, _ := scenecore8.TargetBounds(b, "")
	if !ok {
		return sc, ds, use, nil
	}
	cam := scenecore7.OrbitCamera(bounds, 32, 22, 0, 38, aspect)
	n := scene3d.NewNode(climesh.ModelCameraID)
	n.SetPosition(cam.Pos)
	n.SetRotation(cam.Rot)
	fov := math3d.RadToDeg(cam.Projection.FOVY)
	near, far := cam.Projection.Near, cam.Projection.Far
	mc := &scenemodel.Camera{Node: n, Object: climesh.ModelCameraID}
	mc.Doc.FOV, mc.Doc.Near, mc.Doc.Far = &fov, &near, &far
	b.Cameras = append(b.Cameras, mc)
	scenecore4.SetActiveCameraPtr(b, mc)
	return sc, ds, use, nil
}
