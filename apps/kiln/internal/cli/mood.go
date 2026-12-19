package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
)

// moodCommand applies calibrated game-environment atmosphere, lighting and look presets to a scene file.
var moodCommand = &command{
	name:    "mood",
	args:    "[scene.yaml]",
	summary: "Apply a calibrated game-environment atmosphere, lighting and look preset to a scene YAML",
	define:  defineMood,
}

type moodListResult struct {
	result
	Presets []scenelighting.MoodPreset `json:"presets"`
}

type moodApplyResult struct {
	result
	Input  string                        `json:"input"`
	Output string                        `json:"output"`
	Report scenelighting.MoodApplyReport `json:"report"`
}

func defineMood(a *app, fs *flag.FlagSet) func(args []string) error {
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
				return usagef("mood -list takes no positional arguments, got %d", len(args))
			}
			presets := scenelighting.MoodPresets()
			doc := moodListResult{
				result:  result{Version: jsonVersion, Command: "mood"},
				Presets: presets,
			}
			if !asJSON {
				tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
				for _, p := range presets {
					fmt.Fprintf(tw, "%s\t%s\n", p.Name, p.Summary)
				}
				_ = tw.Flush()
			}
			return a.finish(asJSON, &doc, &doc.result)
		}

		if len(args) != 1 {
			return usagef("expected one scene YAML path, got %d (or pass -list)", len(args))
		}
		preset = strings.TrimSpace(preset)
		if preset == "" {
			return usagef("-preset is required (one of: %s)", presetNames)
		}
		resolvedPreset, err := scenelighting.LookupMoodPreset(preset)
		if err != nil {
			return usagef("-%v", err)
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < 0 {
			return usagef("-intensity must be finite and >= 0, got %v", intensity)
		}
		if math.IsNaN(fog) || math.IsInf(fog, 0) || fog < 0 {
			return usagef("-fog must be finite and >= 0, got %v", fog)
		}

		scenePath := args[0]
		out = strings.TrimSpace(out)
		if out == "" {
			out = filepath.Join("out", moodSceneStem(scenePath)+"-"+resolvedPreset.Name+".scene.yaml")
		}
		if out == "-" && asJSON {
			return usagef("-o - cannot be combined with -json")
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
			_, err := a.stdout.Write(encoded)
			return err
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, encoded); err != nil {
			return err
		}

		res := moodApplyResult{
			result: result{Version: jsonVersion, Command: "mood"},
			Input:  scenePath,
			Output: out,
			Report: report,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, intensity=%.2g, fog=%s/%.2g, tonemap=%s, exposure=%.2g, lights=%d)\n",
				out, report.Preset, report.IntensityScale, report.FogMode, report.FogScale,
				report.Tonemapping, report.Exposure, len(report.LightsAdded))
		}
		return a.finish(asJSON, &res, &res.result)
	}
}

func moodSceneStem(path string) string {
	base := filepath.Base(path)
	for _, suf := range []string{".scene.yaml", ".scene.yml", ".yaml", ".yml"} {
		if strings.HasSuffix(strings.ToLower(base), suf) {
			return base[:len(base)-len(suf)]
		}
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}
