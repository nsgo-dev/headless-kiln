package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var lipCommand = &command{
	name:    "lip",
	args:    "<model.glb>",
	summary: "Bake procedural lip-sync viseme morph-target animation from dialogue text or timed cues into a GLB",
	define:  defineLip,
}

type lipResult struct {
	result
	Input         string   `json:"input"`
	File          string   `json:"file,omitempty"`
	Bytes         int      `json:"bytes,omitempty"`
	TimelineFile  string   `json:"timelineFile,omitempty"`
	ClipName      string   `json:"clipName,omitempty"`
	FPS           int      `json:"fps,omitempty"`
	Duration      float64  `json:"duration,omitempty"`
	FrameCount    int      `json:"frameCount,omitempty"`
	CueCount      int      `json:"cueCount,omitempty"`
	BlinkCount    int      `json:"blinkCount,omitempty"`
	Scheme        string   `json:"scheme,omitempty"`
	AutoMorphed   bool     `json:"autoMorphed,omitempty"`
	MappedTargets []string `json:"mappedTargets,omitempty"`
	AnimatedNodes []int    `json:"animatedNodes,omitempty"`
	Replaced      []string `json:"replaced,omitempty"`
}

func defineLip(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		text          string
		wpm           float64
		cuesSpec      string
		fps           int
		intensity     float64
		clipName      string
		blinkInterval float64
		noBlinks      bool
		autoMorph     bool
		out           string
		timelinePath  string
		asJSON        bool
	)
	fs.StringVar(&text, "text", "", "English dialogue `text` converted to timed visemes (mutually exclusive with -cues)")
	fs.Float64Var(&wpm, "wpm", author.DefaultLipSyncWPM, "speaking rate in words per `minute` for -text")
	fs.StringVar(&cuesSpec, "cues", "", "explicit timed viseme `cues` (e.g. 0.0:SIL,0.2:AA,0.4:OH,0.6:PP,0.8:SIL)")
	fs.IntVar(&fps, "fps", author.DefaultLipSyncFPS, fmt.Sprintf("animation sample rate `N` in frames per second (1-%d)", author.MaxLipSyncFPS))
	fs.Float64Var(&intensity, "intensity", author.DefaultLipSyncIntensity, "viseme morph weight scale `multiplier` (> 0)")
	fs.StringVar(&clipName, "clip-name", author.DefaultLipSyncClipName, "glTF animation clip `name`")
	fs.Float64Var(&blinkInterval, "blink-interval", author.DefaultLipSyncBlinkInterval, "seconds between natural periodic eye `blinks`")
	fs.BoolVar(&noBlinks, "no-blinks", false, "disable periodic eye blink keyframes")
	fs.BoolVar(&autoMorph, "auto-morph", false, "generate facial morph targets (kiln morph -pack facial) if the mesh has none")
	fs.StringVar(&out, "o", "", "output animated GLB `file` (default out/<name>-lip.glb)")
	fs.StringVar(&timelinePath, "timeline", "", "optional output JSON `file` with viseme cues and per-target weight curves")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("lip takes one model file, got %d arguments", len(args))
		}
		inputPath := args[0]

		hasText := strings.TrimSpace(text) != ""
		hasCues := strings.TrimSpace(cuesSpec) != ""
		if hasText && hasCues {
			return usagef("-text and -cues are mutually exclusive")
		}
		if !hasText && !hasCues {
			return usagef("specify -text or -cues")
		}
		if hasText && (math.IsNaN(wpm) || math.IsInf(wpm, 0) || wpm <= 0) {
			return usagef("-wpm must be finite and > 0, got %v", wpm)
		}
		if fps < 1 || fps > author.MaxLipSyncFPS {
			return usagef("-fps must be between 1 and %d, got %d", author.MaxLipSyncFPS, fps)
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity <= 0 {
			return usagef("-intensity must be finite and > 0, got %v", intensity)
		}
		if strings.TrimSpace(clipName) == "" {
			return usagef("-clip-name must not be empty")
		}
		if !noBlinks && (math.IsNaN(blinkInterval) || math.IsInf(blinkInterval, 0) || blinkInterval <= 0) {
			return usagef("-blink-interval must be finite and > 0, got %v", blinkInterval)
		}

		var parsedCues []author.VisemeCue
		if hasCues {
			var err error
			parsedCues, err = author.ParseVisemeCues(cuesSpec)
			if err != nil {
				return usagef("%v", err)
			}
		}

		if out == "" {
			stem := sanitizeFilePart(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
			out = filepath.Join("out", stem+"-lip.glb")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return usagef("-o %q must end with .glb", out)
		}
		if timelinePath != "" && strings.ToLower(filepath.Ext(timelinePath)) != ".json" {
			return usagef("-timeline %q must end with .json", timelinePath)
		}

		doc := lipResult{
			result: result{Version: jsonVersion, Command: "lip"},
			Input:  inputPath,
		}

		opts := author.LipSyncOptions{
			Text:          text,
			WPM:           wpm,
			Cues:          parsedCues,
			FPS:           fps,
			Intensity:     intensity,
			ClipName:      strings.TrimSpace(clipName),
			BlinkInterval: blinkInterval,
			NoBlinks:      noBlinks,
		}

		var (
			res         *author.LipSyncResult
			autoMorphed bool
		)

		isGLB := strings.EqualFold(filepath.Ext(inputPath), ".glb")
		if isGLB {
			raw, err := os.ReadFile(inputPath)
			if err != nil {
				return err
			}
			res, err = author.BakeLipSyncGLB(raw, opts)
			if err != nil {
				if !errors.Is(err, author.ErrNoFacialMorphTargets) || !autoMorph {
					return err
				}
				sc, ds, lerr := loadMeshInput(inputPath)
				if lerr != nil && sc == nil {
					return lerr
				}
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
					return a.finish(asJSON, &doc, &doc.result)
				}
				glbBytes, morphed, merr := author.EnsureFacialMorphTargetsGLB(sc.Built)
				if merr != nil {
					return merr
				}
				autoMorphed = morphed
				res, err = author.BakeLipSyncGLB(glbBytes, opts)
				if err != nil {
					return err
				}
			}
		} else {
			sc, ds, err := loadMeshInput(inputPath)
			if err != nil && sc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			var glbBytes []byte
			if autoMorph {
				var merr error
				glbBytes, autoMorphed, merr = author.EnsureFacialMorphTargetsGLB(sc.Built)
				if merr != nil {
					return merr
				}
			} else {
				var modelAnims []scenemodel.GLBAnimation
				clips, _ := scene.ModelClips(sc.Built, fps)
				for _, mc := range clips {
					modelAnims = append(modelAnims, mc.Animation)
				}
				glbBytes, _, err = scene.ExportGLB(sc.Built, modelAnims)
				if err != nil {
					return err
				}
			}
			res, err = author.BakeLipSyncGLB(glbBytes, opts)
			if err != nil {
				return err
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, res.GLB); err != nil {
			return err
		}

		if timelinePath != "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(res.Timeline); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(timelinePath), 0o755); err != nil {
				return err
			}
			if err := media.WriteFile(timelinePath, buf.Bytes()); err != nil {
				return err
			}
			doc.TimelineFile = timelinePath
		}

		doc.File = out
		doc.Bytes = len(res.GLB)
		doc.ClipName = res.Timeline.ClipName
		doc.FPS = res.Timeline.FPS
		doc.Duration = res.Timeline.Duration
		doc.FrameCount = res.Timeline.FrameCount
		doc.CueCount = len(res.Timeline.Cues)
		doc.BlinkCount = len(res.Timeline.Blinks)
		doc.Scheme = res.Timeline.Scheme
		doc.AutoMorphed = autoMorphed
		doc.MappedTargets = res.Timeline.MappedTargets
		doc.AnimatedNodes = res.AnimatedNodes
		doc.Replaced = res.Replaced

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (clip %q, %.2fs @ %d fps, %d frames, %d cues, %d blinks, scheme=%s, %d bytes)\n",
				out, doc.ClipName, doc.Duration, doc.FPS, doc.FrameCount, doc.CueCount, doc.BlinkCount, doc.Scheme, doc.Bytes)
			if autoMorphed {
				fmt.Fprintln(a.stdout, "auto-morphed: generated facial morph target pack")
			}
			if len(doc.MappedTargets) > 0 {
				fmt.Fprintf(a.stdout, "targets: %s\n", strings.Join(doc.MappedTargets, ", "))
			}
			if timelinePath != "" {
				fmt.Fprintf(a.stdout, "timeline: %s\n", timelinePath)
			}
		}

		return a.finish(asJSON, &doc, &doc.result)
	}
}
