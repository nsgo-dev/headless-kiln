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
	"strconv"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// modelCameraID is the object id of the camera a model file renders through when it brings none of its own.
const modelCameraID = "camera"

// loadModelGLB loads the .glb that a *.cad.yaml, *.sculpt.yaml or *.assembly.yaml file builds with its build command's default flags (and a CAD file's -param values), or an imported .glb, .gltf, .obj or .stl as it is, into a one-object scene. A built model is what kiln render and kiln check -budget hold to account, so they see the smoothing, decimation, baked textures and skin the shipped file has. The scene is nil when a diagnostic is an error.
func loadModelGLB(path string, params paramFlag) (*scene.Scene, []diag.Diagnostic, error) {
	modelPath := path
	var buildDiags []diag.Diagnostic
	if kind, define := modelBuilder(path); define != nil {
		dir, err := os.MkdirTemp("", "kiln-model-*")
		if err != nil {
			return nil, nil, err
		}
		defer os.RemoveAll(dir)
		modelPath = filepath.Join(dir, sanitizeFilePart(sceneBase(path))+".glb")
		var out bytes.Buffer
		fs := flag.NewFlagSet("kiln "+kind, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		exec := define(&app{stdin: bytes.NewReader(nil), stdout: &out, stderr: io.Discard}, fs)
		args := []string{"-o", modelPath, "-json"}
		for _, k := range sortedKeys(params) {
			args = append(args, "-param", k+"="+strconv.FormatFloat(params[k], 'f', -1, 64))
		}
		if err := fs.Parse(args); err != nil {
			return nil, nil, err
		}
		runErr := exec([]string{path})
		var built result
		if err := json.Unmarshal(out.Bytes(), &built); err != nil {
			return nil, nil, errors.Join(fmt.Errorf("kiln %s %s wrote no report: %w", kind, path, err), runErr)
		}
		if runErr != nil || diag.HasErrors(built.Diagnostics) {
			if !diag.HasErrors(built.Diagnostics) {
				return nil, built.Diagnostics, fmt.Errorf("kiln %s %s: %v", kind, path, runErr)
			}
			return nil, built.Diagnostics, nil
		}
		buildDiags = built.Diagnostics
	}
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
func loadModelScene(path, camera string, aspect float32, params paramFlag) (*scene.Scene, []diag.Diagnostic, error) {
	sc, ds, err := loadModelGLB(path, params)
	if sc == nil {
		return nil, ds, err
	}
	b := sc.Built
	if len(b.Lights) == 0 {
		scene.ApplyStudioLighting(b)
	}
	if camera != "" {
		if _, ok := scene.SetActiveCamera(b, camera); !ok {
			return nil, ds, usagef("-camera: %s has no camera %q; its cameras: %v", path, camera, scene.CameraIDs(b))
		}
		return sc, ds, nil
	}
	bounds, ok, _ := scene.TargetBounds(b, "")
	if !ok {
		return sc, ds, nil
	}
	cam := scene.OrbitCamera(bounds, 32, 22, 0, 38, aspect)
	n := scene3d.NewNode(modelCameraID)
	n.SetPosition(cam.Pos)
	n.SetRotation(cam.Rot)
	fov := math3d.RadToDeg(cam.Projection.FOVY)
	near, far := cam.Projection.Near, cam.Projection.Far
	mc := &scenemodel.Camera{Node: n, Object: modelCameraID}
	mc.Doc.FOV, mc.Doc.Near, mc.Doc.Far = &fov, &near, &far
	b.Cameras = append(b.Cameras, mc)
	scene.SetActiveCameraPtr(b, mc)
	return sc, ds, nil
}
