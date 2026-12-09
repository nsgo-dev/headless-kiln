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

// exportCommand exports a built 3D scene (and optional timeline cutscenes or posed frame) to .glb, .obj or .stl.
var exportCommand = &command{
	name:    "export",
	args:    "<scene.yaml>",
	summary: "Export a 3D scene (and one or more timeline cutscenes as named glTF clips, or a posed frame) to .glb, .obj or .stl",
	define:  defineExport,
}

type exportResult struct {
	result
	Scene          string   `json:"scene"`
	Anim           string   `json:"anim,omitempty"`
	Anims          []string `json:"anims,omitempty"`
	Format         string   `json:"format"`
	File           string   `json:"file,omitempty"`
	Only           []string `json:"only,omitempty"`
	Bytes          int      `json:"bytes,omitempty"`
	Triangles      int      `json:"triangles,omitempty"`
	Animations     int      `json:"animations,omitempty"`
	AnimationNames []string `json:"animationNames,omitempty"`
	FPS            int      `json:"fps,omitempty"`
}

type exportAnimSpec struct {
	name string
	file string
}

// animListFlag collects repeatable (and/or comma-separated) -anim [name=]file.cutscene.yaml values.
type animListFlag struct {
	items []exportAnimSpec
}

func (a *animListFlag) String() string {
	var parts []string
	for _, it := range a.items {
		if it.name != "" {
			parts = append(parts, it.name+"="+it.file)
		} else {
			parts = append(parts, it.file)
		}
	}
	return strings.Join(parts, ",")
}

func (a *animListFlag) Set(val string) error {
	for _, raw := range strings.Split(val, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		var spec exportAnimSpec
		if eq := strings.IndexByte(tok, '='); eq >= 0 {
			spec.name = strings.TrimSpace(tok[:eq])
			spec.file = strings.TrimSpace(tok[eq+1:])
			if spec.name == "" || spec.file == "" {
				return fmt.Errorf("invalid -anim %q: want [name=]file.cutscene.yaml", tok)
			}
		} else {
			spec.file = tok
		}
		a.items = append(a.items, spec)
	}
	if len(a.items) == 0 {
		return fmt.Errorf("-anim %q names no cutscene file", val)
	}
	return nil
}

func cutsceneClipBase(path string) string {
	b := filepath.Base(path)
	for _, ext := range []string{".yaml", ".yml"} {
		if s, ok := strings.CutSuffix(b, ext); ok {
			b = s
			break
		}
	}
	if s := strings.TrimSuffix(b, ".cutscene"); s != "" {
		b = s
	}
	return b
}

func defineExport(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		animList animListFlag
		onlyStr  string
		fps      int
		tSec     float64
		frameNum int
		asJSON   bool
	)
	fs.StringVar(&out, "o", "", "output `file` ending in .glb, .obj or .stl (default out/<scene name>.glb)")
	fs.Var(&animList, "anim", "timeline cutscene `spec` ([name=]file.cutscene.yaml); repeatable or comma-separated to embed multiple named animation clips into one .glb, or single clip posed via -t/-frame")
	fs.StringVar(&onlyStr, "only", "", "comma-separated object `ids` (and descendants) to export (selection only)")
	fs.IntVar(&fps, "fps", 30, fmt.Sprintf("cutscene sampling rate `N` in frames per second (%d-%d; needs -anim)", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS))
	fs.Float64Var(&tSec, "t", 0, "pose time in `seconds` before exporting static geometry (needs single -anim; excludes -frame)")
	fs.IntVar(&frameNum, "frame", 0, "1-based pose `frame` before exporting static geometry (needs single -anim; excludes -t)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("export takes one scene file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		hasAnim := len(animList.items) > 0
		if set["fps"] && !hasAnim {
			return usagef("-fps needs -anim, the cutscene it samples")
		}
		if set["t"] && !hasAnim {
			return usagef("-t needs -anim")
		}
		if set["frame"] && !hasAnim {
			return usagef("-frame needs -anim")
		}
		if set["t"] && set["frame"] {
			return usagef("-t and -frame cannot be used together")
		}
		if len(animList.items) > 1 && (set["t"] || set["frame"]) {
			return usagef("multiple -anim clips cannot be combined with static pose flags -t or -frame")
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
		if format != "glb" && len(animList.items) > 1 {
			return usagef("multiple -anim clips are supported only for .glb export, not .%s", format)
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
			Format: format,
			Only:   onlyIDs,
		}
		if len(animList.items) == 1 {
			doc.Anim = animList.items[0].file
		} else if len(animList.items) > 1 {
			for _, it := range animList.items {
				doc.Anims = append(doc.Anims, it.file)
			}
		}
		if diag.HasErrors(ds) || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		restoreVis, err := scene.ApplyVisibility(sc.Built, onlyIDs, nil)
		if err != nil {
			return usagef("-only: %v", strings.TrimPrefix(err.Error(), "-isolate: "))
		}
		defer restoreVis()

		type loadedClip struct {
			name string
			file string
			clip *anim.Clip
		}
		var clips []loadedClip
		usedNames := map[string]bool{}
		for _, spec := range animList.items {
			clip, ads, lerr := anim.Load(spec.file, sc, anim.Options{FPS: fps})
			if lerr != nil {
				return lerr
			}
			doc.Diagnostics = append(doc.Diagnostics, ads...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(ads) || clip == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			clipName := spec.name
			if clipName == "" {
				clipName = cutsceneClipBase(spec.file)
			}
			if usedNames[clipName] {
				return usagef("duplicate -anim clip name %q; prefix with name=file.cutscene.yaml to disambiguate", clipName)
			}
			usedNames[clipName] = true
			clips = append(clips, loadedClip{name: clipName, file: spec.file, clip: clip})
		}

		poseAt := func() error {
			if len(clips) == 0 {
				return nil
			}
			lc := clips[0]
			var t time.Duration
			switch {
			case set["frame"]:
				if frameNum > lc.clip.Frames {
					return usagef("-frame %d is past the last frame (%d) of %s at -fps %d", frameNum, lc.clip.Frames, lc.file, fps)
				}
				t = lc.clip.Time(frameNum)
			case set["t"]:
				if tSec > lc.clip.Length().Seconds() {
					return usagef("-t %v is past the end of %s (%v)", tSec, lc.file, lc.clip.Length())
				}
				t = min(time.Duration(math.Round(tSec*float64(time.Second))), lc.clip.Length())
			}
			lc.clip.Pose(t)
			return nil
		}

		var outBytes []byte
		switch format {
		case "glb":
			var exportOpts scenemodel.GLBExportOptions
			if len(clips) > 0 {
				if set["t"] || set["frame"] {
					if err := poseAt(); err != nil {
						return err
					}
				} else {
					exportOpts.Animations = make([]scenemodel.GLBAnimation, 0, len(clips))
					for _, lc := range clips {
						gltfAnim, serr := lc.clip.SampleGLTFAnimation(fps)
						if serr != nil {
							return fmt.Errorf("export %s: %w", lc.name, serr)
						}
						if lc.name != "" {
							gltfAnim.Name = lc.name
						}
						exportOpts.Animations = append(exportOpts.Animations, gltfAnim)
						doc.AnimationNames = append(doc.AnimationNames, gltfAnim.Name)
					}
					doc.Animations = len(exportOpts.Animations)
					doc.FPS = fps
				}
			}
			if scene.NeedsFullGLBExport(sc.Built) {
				// Neither upstream exporter writes skins and PBR maps together with animations and cameras; see scene.NeedsFullGLBExport.
				outBytes, err = scene.EncodeGLBFull(sc.Built, exportOpts.Animations)
			} else {
				outBytes, err = scenemodel.EncodeGLB(sc.Built, exportOpts)
			}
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
			if len(doc.AnimationNames) > 0 {
				fmt.Fprintf(a.stdout, "%s (%d bytes, %d clips: %s)\n", out, len(outBytes), doc.Animations, strings.Join(doc.AnimationNames, ", "))
			} else {
				fmt.Fprintf(a.stdout, "%s (%d bytes)\n", out, len(outBytes))
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
