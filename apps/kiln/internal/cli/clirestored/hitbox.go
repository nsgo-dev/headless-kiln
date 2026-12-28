package clirestored

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var HitboxCommand = &cliassemble2.Command{
	Name:    "hitbox",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Generate combat hurtbox/hitbox capsule, sphere and OBB volumes for characters, weapons and props",
	Define:  defineHitbox,
}

type HitboxCommandResult struct {
	clicore.JSONResult
	Input    string                          `json:"input"`
	Preset   authormeshchest.HitboxPreset    `json:"preset"`
	Output   string                          `json:"output,omitempty"`
	Mesh     string                          `json:"mesh,omitempty"`
	Volumes  int                             `json:"volumes"`
	Manifest *authormeshchest.HitboxManifest `json:"manifest,omitempty"`
}

func defineHitbox(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr string
		padding   float64
		meshOut   string
		outPath   string
		jsonOut   bool
	)
	fs.StringVar(&presetStr, "preset", string(authormeshchest.HitboxPresetHumanoid), "combat volume `preset`: humanoid (rigged bones or anatomical fallback), weapon (blade/head sweep + impact box excluding grip) or prop (tight OBB/capsule)")
	fs.Float64Var(&padding, "padding", 0, "uniform inflate/deflate margin in `metres`")
	fs.StringVar(&meshOut, "mesh", "", "optional translucent color-coded debug visualization .glb `file` (red=critical/hitbox, green=torso, yellow=limbs)")
	fs.StringVar(&outPath, "o", "", "output combat hitbox manifest JSON `file` (e.g. hitboxes.json)")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("hitbox takes one model file, got %d arguments", len(args))
		}
		preset, err := authormeshchest.ParseHitboxPreset(presetStr)
		if err != nil {
			return clicore.Usagef("-preset: %v", err)
		}
		if math.IsNaN(padding) || math.IsInf(padding, 0) {
			return clicore.Usagef("-padding must be finite, got %v", padding)
		}
		if meshOut != "" && !strings.EqualFold(filepath.Ext(meshOut), ".glb") {
			return clicore.Usagef("-mesh expects a .glb output path, got %q", meshOut)
		}

		inPath := args[0]
		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := HitboxCommandResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "hitbox", Diagnostics: ds},
			Input:      inPath,
			Preset:     preset,
			Output:     outPath,
			Mesh:       meshOut,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		manifest, err := authormeshchest.GenerateHitboxes(sc, authormeshchest.HitboxOptions{
			Preset:  preset,
			Padding: padding,
		})
		if err != nil {
			return err
		}

		if outPath != "" {
			data, err := json.MarshalIndent(manifest, "", "  ")
			if err != nil {
				return fmt.Errorf("encode hitbox json: %w", err)
			}
			data = append(data, '\n')
			if err := mediaexr.WriteFile(outPath, data); err != nil {
				return err
			}
		}

		if meshOut != "" {
			glb, err := authormeshchest.EncodeHitboxDebugGLB(manifest)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(meshOut, glb); err != nil {
				return err
			}
		}

		rep.Volumes = len(manifest.Volumes)
		rep.Manifest = manifest
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			mode := "unrigged"
			if manifest.Rigged {
				mode = fmt.Sprintf("rigged (%d bones)", manifest.BoneCount)
			}
			fmt.Fprintf(w, "hitbox %s (%s): %d volume(s)\n", manifest.Preset, mode, len(manifest.Volumes))
			tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "NAME\tTYPE\tROLE\tZONE\tBONE\tMULT")
			for _, v := range manifest.Volumes {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%.2fx\n", v.Name, v.Type, v.Role, v.Zone, v.ParentBone, v.DamageMultiplier)
			}
			_ = tw.Flush()
			if outPath != "" {
				fmt.Fprintf(w, "wrote %s\n", outPath)
			}
			if meshOut != "" {
				fmt.Fprintf(w, "wrote %s\n", meshOut)
			}
		})
	}
}
