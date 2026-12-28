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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

var LipCommand = &cliassemble2.Command{
	Name:    "lip",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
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
	// Lang is the dialogue language when it is not English; Subtitles is the -subtitles file the visemes were timed from.
	Lang      string `json:"lang,omitempty"`
	Subtitles string `json:"subtitles,omitempty"`
	// SRTFile and VTTFile are the subtitle files written, with SubtitleCount cues each.
	SRTFile       string `json:"srtFile,omitempty"`
	VTTFile       string `json:"vttFile,omitempty"`
	SubtitleCount int    `json:"subtitleCount,omitempty"`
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
		lang          string
		subtitlesPath string
		subtitleFill  bool
		srtPath       string
		vttPath       string
		asJSON        bool
	)
	fs.StringVar(&text, "text", "", "dialogue `text` converted to timed visemes, read in -lang (mutually exclusive with -cues); with -audio it gives the viseme order and the recording times it")
	fs.StringVar(&lang, "lang", authormorph.LipLangEN, "`language` -text and -subtitles are read in: en (English spelling rules), ja (kana or Hepburn romaji; give kanji a reading as 漢字{かんじ}), ko (Hangul) or zh (pinyin with tone numbers, marks or none; give Hanzi a reading as 你好{ni3 hao3})")
	fs.StringVar(&subtitlesPath, "subtitles", "", "timed dialogue `file` (.srt or .vtt): each cue's text, read in -lang, is spoken from the cue's start, compressed to end with a shorter cue and stretched by at most 1.2x for a longer one, the mouth resting for the rest (mutually exclusive with -text, -cues and -audio)")
	fs.BoolVar(&subtitleFill, "subtitle-fill", false, "with -subtitles, stretch each line over its whole cue however slow that makes it, for cues spotted as the slots a dub must fill")
	fs.StringVar(&srtPath, "srt", "", "also write the dialogue as SubRip subtitles to an .srt `file`, a cue per phrase timed from the visemes and split at pauses")
	fs.StringVar(&vttPath, "vtt", "", "also write the dialogue as WebVTT subtitles to a .vtt `file`, a cue per phrase timed from the visemes and split at pauses")
	fs.Float64Var(&wpm, "wpm", authormorph.DefaultLipSyncWPM, "speaking rate in words per `minute` for -text and -subtitles; ja, ko and zh are timed by syllables at 3, 2.4 and 2 per word, 7.5 morae and 6 and 5 syllables a second at 150")
	fs.StringVar(&cuesSpec, "cues", "", "explicit timed viseme `cues` (e.g. 0.0:SIL,0.2:AA,0.4:OH,0.6:PP,0.8:SIL), or a .json file of them as -export-cues or -timeline writes")
	fs.StringVar(&audioPath, "audio", "", "voice-over `wav` (16-bit PCM) to time the visemes from: rule-based analysis of level, hiss, stop closures and formants that opens and closes the mouth with the voice and rests it in silence; add -text to align the text's visemes, the reliable mode")
	fs.Float64Var(&smooth, "smooth", authormorph.DefaultLipAudioSmooth, "with -audio, co-articulation window in `seconds`: the shortest a viseme holds and how long each change blends")
	fs.StringVar(&set, "set", "auto", "morph target `set` to drive: auto (any known naming), visemes (the Oculus viseme_ shapes) or arkit (ARKit blend shapes)")
	fs.StringVar(&exportCues, "export-cues", "", "also write the timed viseme cues to a JSON `file` that -cues reads back")
	fs.IntVar(&fps, "fps", authormorph.DefaultLipSyncFPS, fmt.Sprintf("animation sample rate `N` in frames per second (1-%d)", authormorph.MaxLipSyncFPS))
	fs.Float64Var(&intensity, "intensity", authormorph.DefaultLipSyncIntensity, "viseme morph weight scale `multiplier` (> 0)")
	fs.StringVar(&clipName, "clip-name", authormorph.DefaultLipSyncClipName, "glTF animation clip `name`")
	fs.Float64Var(&blinkInterval, "blink-interval", authormorph.DefaultLipSyncBlinkInterval, "seconds between natural periodic eye `blinks`")
	fs.BoolVar(&noBlinks, "no-blinks", false, "disable periodic eye blink keyframes")
	fs.BoolVar(&autoMorph, "auto-morph", false, "generate the facial morph targets of kiln morph -pack facial on the face found on the model's head if the mesh has none (kiln mesh -add-shapes visemes gives a finer set)")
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
		hasSubs := subtitlesPath != ""
		if hasCues && (hasText || hasAudio) {
			return clicore.Usagef("-cues is mutually exclusive with -text and -audio")
		}
		if hasSubs && (hasText || hasCues || hasAudio) {
			return clicore.Usagef("-subtitles is mutually exclusive with -text, -cues and -audio")
		}
		if !hasText && !hasCues && !hasAudio && !hasSubs {
			return clicore.Usagef("specify -text, -cues, -subtitles or -audio")
		}
		if !slices.Contains(authormorph.LipLangs, lang) {
			return clicore.Usagef("-lang %q: want %s", lang, strings.Join(authormorph.LipLangs, ", "))
		}
		if lang != authormorph.LipLangEN && !hasText && !hasSubs {
			return clicore.Usagef("-lang reads -text or -subtitles; give one of them")
		}
		if subtitleFill && !hasSubs {
			return clicore.Usagef("-subtitle-fill applies to -subtitles")
		}
		if hasSubs {
			if ext := strings.ToLower(filepath.Ext(subtitlesPath)); ext != ".srt" && ext != ".vtt" {
				return clicore.Usagef("-subtitles %q must end with .srt or .vtt", subtitlesPath)
			}
		}
		if srtPath != "" && strings.ToLower(filepath.Ext(srtPath)) != ".srt" {
			return clicore.Usagef("-srt %q must end with .srt", srtPath)
		}
		if vttPath != "" && strings.ToLower(filepath.Ext(vttPath)) != ".vtt" {
			return clicore.Usagef("-vtt %q must end with .vtt", vttPath)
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
		if (hasText || hasSubs) && (math.IsNaN(wpm) || math.IsInf(wpm, 0) || wpm <= 0) {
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
		if lang != authormorph.LipLangEN {
			doc.Lang = lang
		}
		addUnread := func(warnings []string) {
			for _, w := range warnings {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Warning,
					Code:     diag.CodeLipUnreadText,
					Stage:    diag.StageAnim,
					Message:  w,
					Fix:      "give the characters a reading in braces after them, or write the line in -lang's own script",
				})
			}
		}
		var subsText string
		if hasSubs {
			data, err := os.ReadFile(subtitlesPath)
			if err != nil {
				return err
			}
			subs, err := authormorph.ParseSubtitles(data, filepath.Ext(subtitlesPath))
			if err != nil {
				return clicore.Usagef("-subtitles %s: %v", subtitlesPath, err)
			}
			cues, warnings, err := authormorph.SubtitleVisemeCues(subs, lang, wpm, subtitleFill)
			addUnread(warnings)
			if err != nil {
				return clicore.Usagef("-subtitles %s: %v", subtitlesPath, err)
			}
			parsedCues = cues
			texts := make([]string, len(subs))
			for i, s := range subs {
				texts[i] = strings.Join(strings.Fields(s.Text), " ")
			}
			subsText = strings.Join(texts, " ")
			doc.Subtitles = subtitlesPath
		} else if hasText && lang != authormorph.LipLangEN {
			_, warnings, err := authormorph.TextToVisemesLang(text, lang, wpm)
			addUnread(warnings)
			if err != nil {
				return clicore.Usagef("-text: %v", err)
			}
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
			cues, rep, err := authormorph.LipAudioCues(pcm, authormorph.LipAudioOptions{Text: text, Lang: lang, Smooth: smooth})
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
			Lang:          lang,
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
		if hasSubs {
			res.Timeline.Text = subsText
		}

		var subtitles []authormorph.SubtitleCue
		if srtPath != "" || vttPath != "" {
			subtitles = authormorph.LipSubtitles(res.Timeline.Cues, res.Timeline.Duration, authormorph.DefaultLipSubtitlePause)
			if len(subtitles) == 0 {
				return clicore.Usagef("-srt and -vtt write the dialogue's words, and these visemes carry none: give -text or -subtitles, or -cues whose entries name their words")
			}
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

		for _, sub := range []struct {
			path   string
			format func([]authormorph.SubtitleCue) []byte
			field  *string
		}{{srtPath, authormorph.FormatSRT, &doc.SRTFile}, {vttPath, authormorph.FormatVTT, &doc.VTTFile}} {
			if sub.path == "" {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(sub.path), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sub.path, sub.format(subtitles)); err != nil {
				return err
			}
			*sub.field = sub.path
			doc.SubtitleCount = len(subtitles)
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
			for _, f := range []string{doc.SRTFile, doc.VTTFile} {
				if f != "" {
					fmt.Fprintf(a.Stdout, "subtitles: %s (%d cues)\n", f, doc.SubtitleCount)
				}
			}
		}

		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
