package cli

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// exportCommand exports a built 3D scene (and optional timeline cutscene or posed frame) to .glb, .obj or .stl.
var exportCommand = &command{
	name:    "export",
	args:    "<scene.yaml>",
	summary: "Export a 3D scene (and optional timeline cutscene or posed frame) to .glb, .obj or .stl",
	define:  defineExport,
}

type exportResult struct {
	result
	Scene      string   `json:"scene"`
	Anim       string   `json:"anim,omitempty"`
	Format     string   `json:"format"`
	File       string   `json:"file,omitempty"`
	Only       []string `json:"only,omitempty"`
	Bytes      int      `json:"bytes,omitempty"`
	Triangles  int      `json:"triangles,omitempty"`
	Animations int      `json:"animations,omitempty"`
	FPS        int      `json:"fps,omitempty"`
}

func defineExport(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		animFile string
		onlyStr  string
		fps      int
		tSec     float64
		frameNum int
		asJSON   bool
	)
	fs.StringVar(&out, "o", "", "output `file` ending in .glb, .obj or .stl (default out/<scene name>.glb)")
	fs.StringVar(&animFile, "anim", "", "optional timeline cutscene `file` (*.cutscene.yaml): embedded as glTF animation for .glb, or posed via -t/-frame")
	fs.StringVar(&onlyStr, "only", "", "comma-separated object `ids` (and descendants) to export (selection only)")
	fs.IntVar(&fps, "fps", 30, fmt.Sprintf("cutscene sampling rate `N` in frames per second (%d-%d; needs -anim)", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS))
	fs.Float64Var(&tSec, "t", 0, "pose time in `seconds` before exporting static geometry (needs -anim; excludes -frame)")
	fs.IntVar(&frameNum, "frame", 0, "1-based pose `frame` before exporting static geometry (needs -anim; excludes -t)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("export takes one scene file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["fps"] && animFile == "" {
			return usagef("-fps needs -anim, the cutscene it samples")
		}
		if set["t"] && animFile == "" {
			return usagef("-t needs -anim")
		}
		if set["frame"] && animFile == "" {
			return usagef("-frame needs -anim")
		}
		if set["t"] && set["frame"] {
			return usagef("-t and -frame cannot be used together")
		}
		if fps < cutscene.MinGLTFExportFPS || fps > cutscene.MaxGLTFExportFPS {
			return usagef("-fps must be between %d and %d, got %d", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS, fps)
		}
		if set["t"] && (math.IsNaN(tSec) || math.IsInf(tSec, 0) || tSec < 0) {
			return usagef("-t must be non-negative, got %v", tSec)
		}
		if set["frame"] && frameNum < 1 {
			return usagef("-frame must be at least 1, got %d", frameNum)
		}
		onlyIDs, err := parseListFlag("-only", onlyStr)
		if err != nil {
			return err
		}

		scenePath := args[0]
		if out == "" {
			out = filepath.Join("out", sceneBase(scenePath)+".glb")
		}
		ext := strings.ToLower(filepath.Ext(out))
		var format string
		switch ext {
		case ".glb":
			format = "glb"
		case ".obj":
			format = "obj"
		case ".stl":
			format = "stl"
		default:
			return usagef("-o %q must end with .glb, .obj or .stl", out)
		}

		sc, ds, err := scene.Load(scenePath, scene.LoadOptions{})
		if err != nil && !errors.Is(err, scene.ErrNotBuilt) {
			return err
		}
		if err != nil && !diag.HasErrors(ds) {
			return err
		}
		doc := exportResult{
			result: result{Version: jsonVersion, Command: "export", Diagnostics: ds},
			Scene:  scenePath,
			Anim:   animFile,
			Format: format,
			Only:   onlyIDs,
		}
		if diag.HasErrors(ds) || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		restoreVis, err := scene.ApplyVisibility(sc.Built, onlyIDs, nil)
		if err != nil {
			return usagef("-only: %v", strings.TrimPrefix(err.Error(), "-isolate: "))
		}
		defer restoreVis()

		var clip *anim.Clip
		if animFile != "" {
			var ads []diag.Diagnostic
			clip, ads, err = anim.Load(animFile, sc, anim.Options{FPS: fps})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ads...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(ads) || clip == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		poseAt := func() error {
			if clip == nil {
				return nil
			}
			var t time.Duration
			switch {
			case set["frame"]:
				if frameNum > clip.Frames {
					return usagef("-frame %d is past the last frame (%d) of %s at -fps %d", frameNum, clip.Frames, animFile, fps)
				}
				t = clip.Time(frameNum)
			case set["t"]:
				if tSec > clip.Length().Seconds() {
					return usagef("-t %v is past the end of %s (%v)", tSec, animFile, clip.Length())
				}
				t = min(time.Duration(math.Round(tSec*float64(time.Second))), clip.Length())
			}
			clip.Pose(t)
			return nil
		}

		var outBytes []byte
		switch format {
		case "glb":
			var exportOpts scenemodel.GLBExportOptions
			if clip != nil {
				if set["t"] || set["frame"] {
					if err := poseAt(); err != nil {
						return err
					}
				} else {
					gltfAnim, err := clip.SampleGLTFAnimation(fps)
					if err != nil {
						return fmt.Errorf("export: %w", err)
					}
					exportOpts.Animations = []scenemodel.GLBAnimation{gltfAnim}
					doc.Animations = 1
					doc.FPS = fps
				}
			}
			outBytes, err = scenemodel.EncodeGLB(sc.Built, exportOpts)
			if err != nil {
				return fmt.Errorf("export: %w", err)
			}
		case "obj":
			if err := poseAt(); err != nil {
				return err
			}
			outBytes, doc.Triangles, err = scene.EncodeOBJ(sc.Built)
			if err != nil {
				return fmt.Errorf("export: %w", err)
			}
		case "stl":
			if err := poseAt(); err != nil {
				return err
			}
			outBytes, doc.Triangles, err = scene.EncodeSTL(sc.Built)
			if err != nil {
				return fmt.Errorf("export: %w", err)
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, outBytes, 0o644); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(outBytes)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d bytes)\n", out, len(outBytes))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
