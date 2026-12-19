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
		list      bool
		asJSON    bool
	)
	presetNames := strings.Join(scenelighting.MoodPresetNames(), ", ")
	fs.StringVar(&preset, "preset", "", "atmosphere `preset`: "+presetNames)
	fs.StringVar(&out, "o", "", "output scene YAML `file` (default out/<name>-<preset>.scene.yaml; '-' writes YAML to stdout; may be the input path for atomic in-place rewrite)")
	fs.Float64Var(&intensity, "intensity", 1.0, "light and ambient intensity `multiplier` (>= 0)")
	fs.Float64Var(&fog, "fog", 1.0, "fog strength `multiplier` (>= 0; 0 disables fog)")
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
			return clicore.Usagef("-%v", err)
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < 0 {
			return clicore.Usagef("-intensity must be finite and >= 0, got %v", intensity)
		}
		if math.IsNaN(fog) || math.IsInf(fog, 0) || fog < 0 {
			return clicore.Usagef("-fog must be finite and >= 0, got %v", fog)
		}

		scenePath := args[0]
		out = strings.TrimSpace(out)
		if out == "" {
			out = filepath.Join("out", clicore.MoodSceneStem(scenePath)+"-"+resolvedPreset.Name+".scene.yaml")
		}
		if out == "-" && asJSON {
			return clicore.Usagef("-o - cannot be combined with -json")
		}

		raw, err := os.ReadFile(scenePath)
		if err != nil {
			return err
		}
		doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: scenePath})
		if err != nil {
			return fmt.Errorf("parse scene %s: %w", scenePath, err)
		}

		report, err := scenelighting.ApplyMood(doc, resolvedPreset.Name, scenelighting.MoodOptions{
			Intensity: intensity,
			Fog:       fog,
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
			fmt.Fprintf(a.Stdout, "%s (preset=%s, intensity=%.2g, fog=%s/%.2g, tonemap=%s, exposure=%.2g, lights=%d)\n",
				out, report.Preset, report.IntensityScale, report.FogMode, report.FogScale,
				report.Tonemapping, report.Exposure, len(report.LightsAdded))
		}
		return a.Finish(asJSON, &res, &res.JSONResult)
	}
}
