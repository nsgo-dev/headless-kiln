package cliuv

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// camtrackCommand generates a Blender-style Follow-Path + Track-To 3D camera timeline cutscene (*.cutscene.yaml).
var CamtrackCommand = &cliassemble2.Command{
	Name:    "camtrack",
	Args:    "[scene.yaml | model]",
	Summary: "Generate a cinematic Follow-Path + Track-To camera cutscene (*.cutscene.yaml)",
	Define:  defineCamTrack,
}

type CamTrackResult struct {
	clicore.JSONResult
	File      string     `json:"file"`
	Preset    string     `json:"preset"`
	Camera    string     `json:"camera"`
	Duration  float64    `json:"duration"`
	FPS       int        `json:"fps"`
	Ease      string     `json:"ease"`
	Keyframes int        `json:"keyframes"`
	Target    [3]float64 `json:"target"`
	Radius    float64    `json:"radius"`
	Loop      bool       `json:"loop,omitempty"`
	Shake     float64    `json:"shake,omitempty"`
	// FocalLength is the focal length -focal-mm keyed.
	FocalLength float64 `json:"focalLength,omitempty"`
	// Lens is the lens sidecar -focus-target and -fstop wrote.
	Lens string `json:"lens,omitempty"`
}

func defineCamTrack(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	assetRoot := fs.String("asset-root", "", clicore.AssetRootUsage)
	var (
		out        string
		preset     string
		cameraID   string
		duration   float64
		fps        int
		ease       string
		targetStr  string
		radius     float64
		angleDeg   float64
		startAngle float64
		elevation  float64
		fov        float64
		pointsStr  string
		shake      float64
		seed       int64
		loop       bool
		asJSON     bool
		focalMM    float64
		focusOn    string
		fstop      float64
	)
	fs.StringVar(&out, "o", "", "output timeline cutscene `file` (*.cutscene.yaml, required)")
	fs.StringVar(&preset, "preset", animbvh.CamPresetOrbit, "camera rig preset `name`: "+strings.Join(animbvh.AllCamPresets, ", "))
	fs.StringVar(&cameraID, "camera", "", "camera track `id` (defaults to the scene's active camera or main_camera)")
	fs.Float64Var(&duration, "duration", animbvh.DefaultCamDuration, "cutscene duration in `seconds`")
	fs.IntVar(&fps, "fps", animbvh.DefaultCamFPS, fmt.Sprintf("keyframe sampling rate in `frames` per second (1-%d)", animcore.MaxFPS))
	fs.StringVar(&ease, "ease", animbvh.DefaultCamEase, "Blender easing `curve` (e.g. linear, sine-in-out, quad-in-out, cubic-out, expo-in-out, back-out)")
	fs.StringVar(&targetStr, "target", "", "explicit 3D look-at point `x,y,z` (defaults to scene/model world bounds center)")
	fs.Float64Var(&radius, "radius", 0, "camera distance `r` from target (0 auto-frames from scene/model bounds)")
	fs.Float64Var(&angleDeg, "angle-deg", animbvh.DefaultCamAngleDeg, "orbit sweep angle in `degrees` (orbit preset)")
	fs.Float64Var(&startAngle, "start-angle", 0, "starting azimuth angle in `degrees` around +Y (0=+Z, 90=+X)")
	fs.Float64Var(&elevation, "elevation", animbvh.DefaultCamElevation, "camera elevation angle in `degrees` (-85 to 85)")
	fs.Float64Var(&fov, "fov", animbvh.DefaultCamFOV, "vertical field of view in `degrees` (1 to 179)")
	fs.StringVar(&pointsStr, "points", "", "semicolon-separated 3D Catmull-Rom control points `x,y,z;...` (flythrough preset)")
	fs.Float64Var(&shake, "shake", 0, "Perlin camera shake amplitude in world `units` (0 disables shake except handheld default)")
	fs.Int64Var(&seed, "seed", 0, "deterministic `seed` for handheld breathing and camera shake Perlin noise")
	fs.BoolVar(&loop, "loop", false, "make the camera motion repeat seamlessly (t=duration matches t=0)")
	fs.Float64Var(&focalMM, "focal-mm", 0, "key the lens as a focal length in `mm` on a 36x24 mm sensor instead of -fov (the cutscene's focalLength)")
	fs.StringVar(&focusOn, "focus-target", "", "object `id` the camera keeps in focus, written to the lens sidecar <stem>.lens.yaml beside -o, since NSGo Game cutscenes have no focus field; export -cameras reads it")
	fs.Float64Var(&fstop, "fstop", 0, "lens aperture as an f-`number`, written to the lens sidecar beside -o; export -cameras reads it")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("camtrack takes at most one scene or model argument, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("-o is required")
		}

		elevSet := false
		angleSet := false
		fovSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "elevation":
				elevSet = true
			case "angle-deg":
				angleSet = true
			case "fov":
				fovSet = true
			}
		})
		if fovSet && focalMM != 0 {
			return clicore.Usagef("-fov and -focal-mm cannot be used together")
		}
		if math.IsNaN(focalMM) || math.IsInf(focalMM, 0) || focalMM < 0 {
			return clicore.Usagef("-focal-mm must be positive, got %v", focalMM)
		}
		if math.IsNaN(fstop) || math.IsInf(fstop, 0) || fstop < 0 {
			return clicore.Usagef("-fstop must be positive, got %v", fstop)
		}

		opts := animbvh.CameraTrackOptions{
			Preset:        preset,
			Camera:        cameraID,
			Duration:      duration,
			FPS:           fps,
			Ease:          ease,
			Radius:        radius,
			AngleDeg:      angleDeg,
			HasAngle:      angleSet,
			StartAngleDeg: startAngle,
			ElevationDeg:  elevation,
			HasElevation:  elevSet,
			FOV:           fov,
			FocalMM:       focalMM,
			Shake:         shake,
			Seed:          seed,
			Loop:          loop,
		}

		if strings.TrimSpace(targetStr) != "" {
			v, err := animbvh.ParseVec3(targetStr)
			if err != nil {
				return clicore.Usagef("-target: %v", err)
			}
			opts.Target = v
			opts.HasTarget = true
		}

		if strings.TrimSpace(pointsStr) != "" {
			pts, err := animbvh.ParsePoints(pointsStr)
			if err != nil {
				return clicore.Usagef("-points: %v", err)
			}
			opts.Points = pts
		}

		var (
			sc         *sceneclothedit1.Scene
			isSceneArg bool
			allDiags   []diag.Diagnostic
		)

		doc := CamTrackResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "camtrack"},
			File:       out,
		}

		if len(args) == 1 {
			inPath := args[0]
			if clispatial.IsModelFile(inPath) {
				var err error
				sc, allDiags, _, err = cliassemble2.LoadModelGLB(inPath, clicore.ModelVars{})
				if err != nil {
					return err
				}
				doc.Diagnostics = allDiags
				if diag.HasErrors(allDiags) || sc == nil || sc.Built == nil {
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
			} else {
				var err error
				sc, allDiags, err = sceneclothedit1.Load(inPath, scenecore2.LoadOptions{AssetRoot: *assetRoot})
				if err != nil {
					return err
				}
				doc.Diagnostics = allDiags
				if diag.HasErrors(allDiags) || sc == nil || sc.Built == nil {
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				isSceneArg = true
				opts.Scene = relativeSceneRef(out, inPath)
			}

			if focusOn != "" && sc.LookupNode(focusOn).Node == nil {
				return clicore.Usagef("-focus-target %q names no object in %s", focusOn, inPath)
			}
			if bounds, ok, err := scenescatter.SubjectBounds(sc.Built, ""); err == nil && ok {
				b := bounds
				opts.Bounds = &b
			}
			if opts.Camera == "" {
				if detected := activeCameraID(sc.Built); detected != "" {
					opts.Camera = detected
				}
			}
		}

		built, err := animbvh.BuildCameraTrack(opts)
		if err != nil {
			return clicore.Usagef("%v", err)
		}

		if err := WriteBytesAtomic(out, built.YAML); err != nil {
			return err
		}
		if focusOn != "" || fstop > 0 {
			lens, err := animimport.EncodeLens(built.Report.Camera, animimport.Lens{FocusTarget: focusOn, FStop: fstop})
			if err != nil {
				return err
			}
			doc.Lens = animimport.LensPath(out)
			if err := WriteBytesAtomic(doc.Lens, lens); err != nil {
				return err
			}
		}

		// Validate the generated cutscene against the loaded 3D scene when one was supplied.
		if isSceneArg && sc != nil && sc.Built != nil {
			_, loadDiags, err := animimport.Load(out, sc, animimport.Options{FPS: built.Report.FPS, Loop: built.Report.Loop})
			if err != nil {
				return fmt.Errorf("validate generated cutscene: %w", err)
			}
			allDiags = append(allDiags, loadDiags...)
			doc.Diagnostics = allDiags
			if diag.HasErrors(loadDiags) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		doc.Diagnostics = allDiags
		doc.Preset = built.Report.Preset
		doc.Camera = built.Report.Camera
		doc.Duration = built.Report.Duration
		doc.FPS = built.Report.FPS
		doc.Ease = built.Report.Ease
		doc.Keyframes = built.Report.Keyframes
		doc.Target = built.Report.Target
		doc.Radius = built.Report.Radius
		doc.Loop = built.Report.Loop
		doc.Shake = built.Report.Shake
		doc.FocalLength = built.Report.FocalLength

		if asJSON {
			return a.Finish(true, &doc, &doc.JSONResult)
		}

		fmt.Fprintf(a.Stdout, "wrote %s (%s, camera=%s, %.2fs @ %d fps, %d keyframes, target=[%.3g, %.3g, %.3g], radius=%.3g)\n",
			out, built.Report.Preset, built.Report.Camera, built.Report.Duration, built.Report.FPS,
			built.Report.Keyframes, built.Report.Target[0], built.Report.Target[1], built.Report.Target[2], built.Report.Radius)
		return a.Finish(false, &doc, &doc.JSONResult)
	}
}

// activeCameraID returns the active camera's object ID from b, falling back to the first camera ID or "".
func activeCameraID(b *scenemodel.Built) string {
	if b == nil || len(b.Cameras) == 0 {
		return ""
	}
	for _, c := range b.Cameras {
		if c != nil && c.Doc.Current && c.Object != "" {
			return c.Object
		}
	}
	for _, c := range b.Cameras {
		if c != nil && c.Object != "" {
			return c.Object
		}
	}
	return ""
}

// relativeSceneRef computes the slash-separated path to scenePath relative to outCutscene's directory.
func relativeSceneRef(outCutscene, scenePath string) string {
	outDir, err1 := filepath.Abs(filepath.Dir(outCutscene))
	absScene, err2 := filepath.Abs(scenePath)
	if err1 == nil && err2 == nil {
		if rel, err := filepath.Rel(outDir, absScene); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(filepath.Base(scenePath))
}
