package cliassemble3

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/game/pkg/sound"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var LipCommand = &cliassemble2.Command{
	Name:    "lip",
	Args:    "<model.glb>",
	Summary: "Bake procedural lip-sync viseme morph-target and jaw animation from dialogue text, timed cues or a voice-over recording into a GLB",
	Define:  defineLip,
}

type LipResult struct {
	clicore.JSONResult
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
	Audio         string   `json:"audio,omitempty"`
	// AudioReport describes the -audio analysis.
	AudioReport *authormorph.LipAudioReport `json:"audioReport,omitempty"`
	CuesFile    string                      `json:"cuesFile,omitempty"`
	// JawJoint is the jaw joint the clip turns about its signed local JawAxis, opening at most JawMax degrees.
	JawJoint string  `json:"jawJoint,omitempty"`
	JawAxis  string  `json:"jawAxis,omitempty"`
	JawMax   float64 `json:"jawMax,omitempty"`
}

func defineLip(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
		audioPath     string
		set           string
		exportCues    string
		smooth        float64
		jaw           string
		jawMax        float64
		jawAxis       string
		asJSON        bool
	)
	fs.StringVar(&text, "text", "", "English dialogue `text` converted to timed visemes (mutually exclusive with -cues); with -audio it gives the viseme order and the recording times it")
	fs.Float64Var(&wpm, "wpm", authormorph.DefaultLipSyncWPM, "speaking rate in words per `minute` for -text")
	fs.StringVar(&cuesSpec, "cues", "", "explicit timed viseme `cues` (e.g. 0.0:SIL,0.2:AA,0.4:OH,0.6:PP,0.8:SIL), or a .json file of them as -export-cues or -timeline writes")
	fs.StringVar(&audioPath, "audio", "", "voice-over `wav` (16-bit PCM) to time the visemes from: heuristic analysis of level, zero crossings and band energies that opens and closes the mouth with the voice and rests it in silence; add -text for the viseme order")
	fs.Float64Var(&smooth, "smooth", authormorph.DefaultLipAudioSmooth, "with -audio, co-articulation window in `seconds`: the shortest a viseme holds and how long each change blends")
	fs.StringVar(&set, "set", "auto", "morph target `set` to drive: auto (any known naming), visemes (the Oculus viseme_ shapes) or arkit (ARKit blend shapes)")
	fs.StringVar(&exportCues, "export-cues", "", "also write the timed viseme cues to a JSON `file` that -cues reads back")
	fs.IntVar(&fps, "fps", authormorph.DefaultLipSyncFPS, fmt.Sprintf("animation sample rate `N` in frames per second (1-%d)", authormorph.MaxLipSyncFPS))
	fs.Float64Var(&intensity, "intensity", authormorph.DefaultLipSyncIntensity, "viseme morph weight scale `multiplier` (> 0)")
	fs.StringVar(&clipName, "clip-name", authormorph.DefaultLipSyncClipName, "glTF animation clip `name`")
	fs.Float64Var(&blinkInterval, "blink-interval", authormorph.DefaultLipSyncBlinkInterval, "seconds between natural periodic eye `blinks`")
	fs.BoolVar(&noBlinks, "no-blinks", false, "disable periodic eye blink keyframes")
	fs.BoolVar(&autoMorph, "auto-morph", false, "generate facial morph targets (kiln morph -pack facial) if the mesh has none")
	fs.StringVar(&out, "o", "", "output animated GLB `file` (default out/<name>-lip.glb)")
	fs.StringVar(&timelinePath, "timeline", "", "optional output JSON `file` with viseme cues and per-target weight curves")
	fs.StringVar(&jaw, "jaw", authormorph.LipJawAuto, "turn the rig's jaw joint (Jaw, jaw, FACIAL_C_Jaw or any naming kiln retargetmap maps) with the visemes: `mode` auto (when the rig has one), on (require one) or off")
	fs.Float64Var(&jawMax, "jaw-max", authormorph.DefaultLipJawMax, fmt.Sprintf("the jaw's widest opening in `degrees`, on an open vowel (at most %g); left unset, it is halved when viseme shapes open the mouth too", authormorph.MaxLipJawMax))
	fs.StringVar(&jawAxis, "jaw-axis", "auto", "the jaw joint's local `axis` to turn about: x, y or z, or auto for the one whose rotation moves the chin down; the direction is always the one that opens the mouth")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("lip takes one model file, got %d arguments", len(args))
		}
		inputPath := args[0]

		hasText := strings.TrimSpace(text) != ""
		hasCues := strings.TrimSpace(cuesSpec) != ""
		hasAudio := audioPath != ""
		if hasCues && (hasText || hasAudio) {
			return clicore.Usagef("-cues is mutually exclusive with -text and -audio")
		}
		if !hasText && !hasCues && !hasAudio {
			return clicore.Usagef("specify -text, -cues or -audio")
		}
		if math.IsNaN(smooth) || math.IsInf(smooth, 0) || smooth < 0 {
			return clicore.Usagef("-smooth must be finite and >= 0, got %v", smooth)
		}
		if set == "auto" {
			set = ""
		} else if !slices.Contains(authormorph.LipSyncSets, set) {
			return clicore.Usagef("-set %q: want auto, %s", set, strings.Join(authormorph.LipSyncSets, " or "))
		}
		if exportCues != "" && strings.ToLower(filepath.Ext(exportCues)) != ".json" {
			return clicore.Usagef("-export-cues %q must end with .json", exportCues)
		}
		if hasText && (math.IsNaN(wpm) || math.IsInf(wpm, 0) || wpm <= 0) {
			return clicore.Usagef("-wpm must be finite and > 0, got %v", wpm)
		}
		if fps < 1 || fps > authormorph.MaxLipSyncFPS {
			return clicore.Usagef("-fps must be between 1 and %d, got %d", authormorph.MaxLipSyncFPS, fps)
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity <= 0 {
			return clicore.Usagef("-intensity must be finite and > 0, got %v", intensity)
		}
		if strings.TrimSpace(clipName) == "" {
			return clicore.Usagef("-clip-name must not be empty")
		}
		if !slices.Contains(authormorph.LipJawModes, jaw) {
			return clicore.Usagef("-jaw %q: want auto, on or off", jaw)
		}
		if !slices.Contains(authormorph.LipJawAxes, jawAxis) {
			return clicore.Usagef("-jaw-axis %q: want auto, x, y or z", jawAxis)
		}
		if math.IsNaN(jawMax) || jawMax <= 0 || jawMax > authormorph.MaxLipJawMax {
			return clicore.Usagef("-jaw-max must be > 0 and at most %g, got %v", authormorph.MaxLipJawMax, jawMax)
		}
		jawMaxSet := false
		fs.Visit(func(f *flag.Flag) { jawMaxSet = jawMaxSet || f.Name == "jaw-max" })
		if !jawMaxSet {
			jawMax = 0
		}
		if !noBlinks && (math.IsNaN(blinkInterval) || math.IsInf(blinkInterval, 0) || blinkInterval <= 0) {
			return clicore.Usagef("-blink-interval must be finite and > 0, got %v", blinkInterval)
		}

		var parsedCues []authormorph.VisemeCue
		if hasCues && strings.EqualFold(filepath.Ext(strings.TrimSpace(cuesSpec)), ".json") {
			data, err := os.ReadFile(strings.TrimSpace(cuesSpec))
			if err != nil {
				return err
			}
			if parsedCues, err = authormorph.ParseVisemeCuesJSON(data); err != nil {
				return clicore.Usagef("-cues %s: %v", cuesSpec, err)
			}
		} else if hasCues {
			var err error
			parsedCues, err = authormorph.ParseVisemeCues(cuesSpec)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
		}

		if out == "" {
			stem := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
			out = filepath.Join("out", stem+"-lip.glb")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if timelinePath != "" && strings.ToLower(filepath.Ext(timelinePath)) != ".json" {
			return clicore.Usagef("-timeline %q must end with .json", timelinePath)
		}

		doc := LipResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lip"},
			Input:      inputPath,
		}

		if hasAudio {
			data, err := os.ReadFile(audioPath)
			if err != nil {
				return err
			}
			pcm, err := sound.DecodePCM(data)
			if err != nil {
				return fmt.Errorf("-audio %s: %w", audioPath, err)
			}
			cues, rep, err := authormorph.LipAudioCues(pcm, authormorph.LipAudioOptions{Text: text, Smooth: smooth})
			if err != nil {
				return fmt.Errorf("-audio %s: %w", audioPath, err)
			}
			parsedCues = cues
			doc.Audio = audioPath
			doc.AudioReport = &rep
		}

		bakeText := text
		if hasAudio {
			bakeText = ""
		}
		opts := authormorph.LipSyncOptions{
			Text:          bakeText,
			WPM:           wpm,
			Cues:          parsedCues,
			FPS:           fps,
			Intensity:     intensity,
			ClipName:      strings.TrimSpace(clipName),
			BlinkInterval: blinkInterval,
			NoBlinks:      noBlinks,
			Set:           set,
			Jaw:           jaw,
			JawMax:        jawMax,
			JawAxis:       jawAxis,
		}

		var (
			res         *authormorph.LipSyncResult
			autoMorphed bool
		)

		isGLB := strings.EqualFold(filepath.Ext(inputPath), ".glb")
		if isGLB {
			raw, err := os.ReadFile(inputPath)
			if err != nil {
				return err
			}
			res, err = authormorph.BakeLipSyncGLB(raw, opts)
			// -auto-morph still adds the facial pack to a rig whose jaw alone could talk.
			if err != nil || (autoMorph && len(res.Timeline.MappedTargets) == 0) {
				if err != nil && (!errors.Is(err, authormorph.ErrNoFacialMorphTargets) || !autoMorph) {
					return err
				}
				sc, ds, lerr := climesh.LoadMeshInput(inputPath)
				if lerr != nil && sc == nil {
					return lerr
				}
				doc.Diagnostics = append(doc.Diagnostics, ds...)
				if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				glbBytes, morphed, merr := authormorph.EnsureFacialMorphTargetsGLB(sc.Built)
				if merr != nil {
					return merr
				}
				autoMorphed = morphed
				res, err = authormorph.BakeLipSyncGLB(glbBytes, opts)
				if err != nil {
					return err
				}
			}
		} else {
			sc, ds, err := climesh.LoadMeshInput(inputPath)
			if err != nil && sc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			var glbBytes []byte
			if autoMorph {
				var merr error
				glbBytes, autoMorphed, merr = authormorph.EnsureFacialMorphTargetsGLB(sc.Built)
				if merr != nil {
					return merr
				}
			} else {
				var modelAnims []scenemodel.GLBAnimation
				clips, _ := scenefbx.ModelClips(sc.Built, fps)
				for _, mc := range clips {
					modelAnims = append(modelAnims, mc.Animation)
				}
				glbBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims)
				if err != nil {
					return err
				}
			}
			res, err = authormorph.BakeLipSyncGLB(glbBytes, opts)
			if err != nil {
				return err
			}
		}

		if hasAudio {
			res.Timeline.Text = strings.TrimSpace(text)
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, res.GLB); err != nil {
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
			if err := mediaexr.WriteFile(timelinePath, buf.Bytes()); err != nil {
				return err
			}
			doc.TimelineFile = timelinePath
		}

		if exportCues != "" {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(res.Timeline.Cues); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(exportCues), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(exportCues, buf.Bytes()); err != nil {
				return err
			}
			doc.CuesFile = exportCues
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
		doc.JawJoint = res.Timeline.JawJoint
		doc.JawAxis = res.Timeline.JawAxis
		doc.JawMax = res.Timeline.JawMax

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (clip %q, %.2fs @ %d fps, %d frames, %d cues, %d blinks, scheme=%s, %d bytes)\n",
				out, doc.ClipName, doc.Duration, doc.FPS, doc.FrameCount, doc.CueCount, doc.BlinkCount, doc.Scheme, doc.Bytes)
			if autoMorphed {
				fmt.Fprintln(a.Stdout, "auto-morphed: generated facial morph target pack")
			}
			if len(doc.MappedTargets) > 0 {
				fmt.Fprintf(a.Stdout, "targets: %s\n", strings.Join(doc.MappedTargets, ", "))
			}
			if doc.JawJoint != "" {
				fmt.Fprintf(a.Stdout, "jaw: %s about %s, up to %g degrees\n", doc.JawJoint, doc.JawAxis, doc.JawMax)
			}
			if timelinePath != "" {
				fmt.Fprintf(a.Stdout, "timeline: %s\n", timelinePath)
			}
			if r := doc.AudioReport; r != nil {
				fmt.Fprintf(a.Stdout, "audio: %s (%.2fs, %d of %d frames voiced, aligned to text: %t)\n", doc.Audio, r.AudioSeconds, r.SpeechFrames, r.Frames, r.Aligned)
			}
			if exportCues != "" {
				fmt.Fprintf(a.Stdout, "cues: %s\n", exportCues)
			}
		}

		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
