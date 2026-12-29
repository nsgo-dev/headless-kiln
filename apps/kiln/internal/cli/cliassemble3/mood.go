package cliassemble3

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// moodCommand applies calibrated game-environment atmosphere, lighting and look presets to a scene file.
var MoodCommand = &cliassemble2.Command{
	Name:    "mood",
	Args:    "[scene.yaml]",
	Summary: "Apply a calibrated game-environment atmosphere, lighting and look preset to a scene YAML",
	Define:  defineMood,
}

func defineMood(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		preset    string
		out       string
		intensity = 1.0
		fog       = 1.0
		post      string
		list      bool
		asJSON    bool
	)
	presetNames := strings.Join(scenelighting.MoodPresetNames(), ", ")
	fs.StringVar(&preset, "preset", "", "atmosphere `preset`: "+presetNames)
	fs.StringVar(&out, "o", "", "output scene YAML `file` (default <dir>/<name>-<preset>.scene.yaml beside the input; another directory must be above the scene's files, whose paths are rewritten; '-' writes YAML to stdout; may be the input path for atomic in-place rewrite)")
	fs.Float64Var(&intensity, "intensity", 1.0, "light and ambient intensity `multiplier` (>= 0)")
	fs.Float64Var(&fog, "fog", 1.0, "fog strength `multiplier` (>= 0; 0 disables fog)")
	fs.StringVar(&post, "post", "none", "post-processing `level`: none keeps the scene's own, preset writes the preset's calibrated profile (colour grade LUT, glow, vignette, lens), subtle and strong scale it ("+strings.Join(scenelighting.MoodPostNames(), ", ")+")")
	fs.BoolVar(&list, "list", false, "list available atmosphere presets and exit")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if list {
			if len(args) > 0 {
				return clicore.Usagef("mood -list takes no positional arguments, got %d", len(args))
			}
			presets := scenelighting.MoodPresets()
			doc := clicore.MoodListResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "mood"},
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
			return clicore.Usagef("expected one scene YAML path, got %d (or pass -list)", len(args))
		}
		preset = strings.TrimSpace(preset)
		if preset == "" {
			return clicore.Usagef("-preset is required (one of: %s)", presetNames)
		}
		resolvedPreset, err := scenelighting.LookupMoodPreset(preset)
		if err != nil {
			return clicore.Usagef("-preset: %v", err)
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < 0 {
			return clicore.Usagef("-intensity must be finite and >= 0, got %v", intensity)
		}
		if math.IsNaN(fog) || math.IsInf(fog, 0) || fog < 0 {
			return clicore.Usagef("-fog must be finite and >= 0, got %v", fog)
		}
		if err := scenelighting.ValidateMoodPost(post); err != nil {
			return clicore.Usagef("-%v", err)
		}

		scenePath := args[0]
		out = strings.TrimSpace(out)
		if out == "" {
			out = climesh.SceneOutputBeside(scenePath, resolvedPreset.Name)
		}
		if out == "-" && asJSON {
			return clicore.Usagef("-o - cannot be combined with -json")
		}
		lut, err := scenelighting.MoodPostLUT(resolvedPreset.Name, post)
		if err != nil {
			return err
		}
		lutName := ""
		if lut != nil {
			if out == "-" {
				return clicore.Usagef("-post %s writes a colour grade LUT beside the output scene, so it needs -o <file>, not -o -", post)
			}
			lutName = clicore.MoodSceneStem(out) + ".grade.cube"
		}

		raw, err := os.ReadFile(scenePath)
		if err != nil {
			return err
		}
		doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: scenePath})
		if err != nil {
			return fmt.Errorf("parse scene %s: %w", scenePath, err)
		}
		if err := climesh.MoveSceneRefs(doc, scenePath, out); err != nil {
			return err
		}

		report, err := scenelighting.ApplyMood(doc, resolvedPreset.Name, scenelighting.MoodOptions{
			Intensity: intensity,
			Fog:       fog,
			Post:      post,
			LUT:       lutName,
		})
		if err != nil {
			return err
		}

		encoded, err := sceneformat.Encode(doc)
		if err != nil {
			return fmt.Errorf("encode scene: %w", err)
		}

		if out == "-" {
			_, err := a.Stdout.Write(encoded)
			return err
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if lut != nil {
			if err := mediaexr.WriteFile(filepath.Join(filepath.Dir(out), lutName), lut); err != nil {
				return err
			}
		}
		if err := mediaexr.WriteFile(out, encoded); err != nil {
			return err
		}

		res := clicore.MoodApplyResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "mood"},
			Input:      scenePath,
			Output:     out,
			Report:     report,
		}
		if !asJSON {
			postNote := ""
			if report.Post != "" {
				postNote = fmt.Sprintf(", post=%s/%d fields", report.Post, len(report.PostFields))
			}
			fmt.Fprintf(a.Stdout, "%s (preset=%s, intensity=%.2g, fog=%s/%.2g, tonemap=%s, exposure=%.2g, lights=%d%s)\n",
				out, report.Preset, report.IntensityScale, report.FogMode, report.FogScale,
				report.Tonemapping, report.Exposure, len(report.LightsAdded), postNote)
		}
		return a.Finish(asJSON, &res, &res.JSONResult)
	}
}
