package cliassemble2

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// cameraCommand builds calibrated game-genre camera rigs, frustums and controller manifests for a 3D asset or scene YAML.
var CameraCommand = &Command{
	Name:    "camera",
	Args:    "[model" + clicore.ModelArgExts + " | scene.yaml]",
	Summary: "Build a calibrated game-genre camera rig, frustum and controller manifest for a GLB asset or scene YAML",
	Define:  defineCamera,
}

type CameraListResult struct {
	clicore.JSONResult
	Presets []scenelighting.CameraPreset `json:"presets"`
}

type CameraApplyResult struct {
	clicore.JSONResult
	Input     string `json:"input"`
	InputKind string `json:"inputKind"`
	Output    string `json:"output"`
	// Converted is the .glb a model file the scene cannot load was converted to beside it, which the scene draws.
	Converted string                        `json:"converted,omitempty"`
	SpecFile  string                        `json:"specFile,omitempty"`
	Report    scenelighting.CameraRigReport `json:"report"`
}

func defineCamera(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		preset   = scenelighting.CameraPresetThirdPerson
		out      string
		specPath string
		distance = 0.0
		fov      = 0.0
		aspect   = scenelighting.DefaultCameraAspect
		yaw      = 0.0
		pitch    = 0.0
		shoulder = 0.0
		list     bool
		asJSON   bool
	)
	presetNames := strings.Join(scenelighting.CameraPresetNames(), ", ")
	fs.StringVar(&preset, "preset", scenelighting.CameraPresetThirdPerson, "game-genre camera `preset`: "+presetNames)
	fs.StringVar(&out, "o", "", "output scene YAML `file` (default <dir>/<stem>-<preset>.scene.yaml for assets, out/<stem>-<preset>.scene.yaml for scenes; '-' writes YAML to stdout; may be the input scene, which is then rewritten)")
	fs.StringVar(&specPath, "spec", "", "optional engine-ready camera controller manifest JSON `file` (position, target, FOV, clamps, damping, frustum corners, screen-fill)")
	fs.Float64Var(&distance, "distance", 0, "override camera boom/framing distance in `metres` (0 auto-frames from target bounds)")
	fs.Float64Var(&fov, "fov", 0, "override vertical field of view in `degrees` (0 uses preset default)")
	fs.Float64Var(&aspect, "aspect", scenelighting.DefaultCameraAspect, "viewport `ratio` width/height (default 16/9)")
	fs.Float64Var(&yaw, "yaw", 0, "override camera azimuth angle around +Y in `degrees`")
	fs.Float64Var(&pitch, "pitch", 0, "override camera elevation angle in `degrees` (positive looks down, negative looks up)")
	fs.Float64Var(&shoulder, "shoulder", 0, "override horizontal right-shoulder offset in `metres`")
	fs.BoolVar(&list, "list", false, "list available game-genre camera presets and exit")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if list {
			if len(args) > 0 {
				return clicore.Usagef("camera -list takes no positional arguments, got %d", len(args))
			}
			presets := scenelighting.CameraPresets()
			doc := CameraListResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "camera"},
				Presets:    presets,
			}
			if !asJSON {
				tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
				for _, p := range presets {
					fmt.Fprintf(tw, "%s\t%s\n", p.Name, p.Summary)
				}
				_ = tw.Flush()
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if len(args) != 1 {
			return clicore.Usagef("expected one model file or scene YAML path, got %d (or pass -list)", len(args))
		}

		resolvedPreset, err := scenelighting.LookupCameraPreset(preset)
		if err != nil {
			return clicore.Usagef("-preset: %v", err)
		}

		var distSet, fovSet, yawSet, pitchSet, shoulderSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "distance":
				distSet = true
			case "fov":
				fovSet = true
			case "yaw":
				yawSet = true
			case "pitch":
				pitchSet = true
			case "shoulder":
				shoulderSet = true
			}
		})

		if distSet && (math.IsNaN(distance) || math.IsInf(distance, 0) || distance <= 0) {
			return clicore.Usagef("-distance must be finite and > 0, got %v", distance)
		}
		if fovSet && (math.IsNaN(fov) || math.IsInf(fov, 0) || fov <= 0 || fov >= 180) {
			return clicore.Usagef("-fov must be finite and in (0, 180), got %v", fov)
		}
		if math.IsNaN(aspect) || math.IsInf(aspect, 0) || aspect <= 0 {
			return clicore.Usagef("-aspect must be finite and > 0, got %v", aspect)
		}
		if math.IsNaN(yaw) || math.IsInf(yaw, 0) {
			return clicore.Usagef("-yaw must be finite, got %v", yaw)
		}
		if math.IsNaN(pitch) || math.IsInf(pitch, 0) {
			return clicore.Usagef("-pitch must be finite, got %v", pitch)
		}
		if math.IsNaN(shoulder) || math.IsInf(shoulder, 0) {
			return clicore.Usagef("-shoulder must be finite, got %v", shoulder)
		}

		inPath := args[0]
		ext := strings.ToLower(filepath.Ext(inPath))
		isAsset := clicore.IsMeshModel(inPath)
		isScene := ext == ".yaml" || ext == ".yml"
		if !isAsset && !isScene {
			return clicore.Usagef("input %q must be a model file (.glb, .gltf, .obj, .stl, .fbx, .usda, .usdz, .dae, .3mf, .blend, .vox, .ply or .map) or a .scene.yaml file", inPath)
		}

		out = strings.TrimSpace(out)
		if out == "" {
			if isAsset {
				stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
				out = filepath.Join(filepath.Dir(inPath), stem+"-"+resolvedPreset.Name+".scene.yaml")
			} else {
				out = filepath.Join("out", clicore.MoodSceneStem(inPath)+"-"+resolvedPreset.Name+".scene.yaml")
			}
		}
		if out == "-" && asJSON {
			return clicore.Usagef("-o - cannot be combined with -json")
		}

		opts := scenelighting.CameraRigOptions{
			Preset:      resolvedPreset.Name,
			Distance:    distance,
			HasDistance: distSet,
			FOVDeg:      fov,
			HasFOV:      fovSet,
			Aspect:      aspect,
			YawDeg:      yaw,
			HasYaw:      yawSet,
			PitchDeg:    pitch,
			HasPitch:    pitchSet,
			Shoulder:    shoulder,
			HasShoulder: shoulderSet,
		}

		var (
			doc       *sceneformat.SceneDoc
			report    scenelighting.CameraRigReport
			ds        []diag.Diagnostic
			inputKind string
			model     *climesh.SceneModel
		)

		if isAsset {
			inputKind = "asset"
			var err error
			if model, err = climesh.OpenSceneModel(inPath, out); err != nil {
				return err
			}
			doc, report, ds, err = scenelighting.BuildCameraScene(model.FS, model.Name, model.Ref, opts)
			if err != nil {
				return err
			}
		} else {
			inputKind = "scene"
			raw, err := os.ReadFile(inPath)
			if err != nil {
				return err
			}
			doc, err = sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: inPath})
			if err != nil {
				return fmt.Errorf("parse scene %s: %w", inPath, err)
			}
			// Measure world bounds when the scene can be built so auto-framing matches its geometry.
			if sc, _, loadErr := sceneclothedit1.Load(inPath, scenecore2.LoadOptions{SkipAutoLightmaps: true}); loadErr == nil && sc != nil && sc.Built != nil {
				if bounds, ok, _ := scenescatter.SubjectBounds(sc.Built, ""); ok {
					b := bounds
					opts.Bounds = &b
				}
			}
			report, err = scenelighting.ApplyCameraRig(doc, opts)
			if err != nil {
				return err
			}
		}

		encoded, err := sceneformat.Encode(doc)
		if err != nil {
			return fmt.Errorf("encode scene: %w", err)
		}

		specPath = strings.TrimSpace(specPath)
		if specPath != "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(report.Spec); err != nil {
				return fmt.Errorf("encode camera spec: %w", err)
			}
			if err := os.MkdirAll(filepath.Dir(specPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(specPath, buf.Bytes()); err != nil {
				return err
			}
		}

		if out == "-" {
			_, err := a.Stdout.Write(encoded)
			return err
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		var converted string
		if model != nil {
			if err := model.WriteConverted(); err != nil {
				return err
			}
			converted = model.Converted
		}
		if err := mediaexr.WriteFile(out, encoded); err != nil {
			return err
		}

		res := CameraApplyResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "camera", Diagnostics: ds},
			Input:      inPath,
			InputKind:  inputKind,
			Output:     out,
			Converted:  converted,
			SpecFile:   specPath,
			Report:     report,
		}
		if !asJSON && converted != "" {
			fmt.Fprintln(a.Stdout, converted)
		}
		if !asJSON {
			sp := report.Spec
			fmt.Fprintf(a.Stdout, "%s (preset=%s, fov=%.2g deg, yaw=%.2g deg, pitch=%.2g deg, boom=%.3gm, fill=%.0f%%x%.0f%%)\n",
				out, sp.Preset, sp.FOVDeg, sp.YawDeg, sp.PitchDeg, sp.Controller.BoomLength,
				sp.Framing.ScreenFillWidth*100, sp.Framing.ScreenFillHeight*100)
		}
		return a.Finish(asJSON, &res, &res.JSONResult)
	}
}
