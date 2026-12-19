package cmdt

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// trackCommand generates procedural game racetracks, speedways, and circuits with banked decks,
// apex rumble kerbs, safety barriers, start/finish gantry, and optional AI racing-line waypoints JSON.
var TrackCommand = &clikit.Command{
	Name:    "track",
	Summary: "Generate a procedural banked racetrack, speedway or circuit with kerbs, barriers, gantry and AI waypoints",
	Define:  defineTrack,
}

type trackResult struct {
	clikit.Result
	File           string                 `json:"file"`
	Bytes          int                    `json:"bytes"`
	Meshes         int                    `json:"meshes"`
	Materials      int                    `json:"materials"`
	WaypointsFile  string                 `json:"waypointsFile,omitempty"`
	WaypointsBytes int                    `json:"waypointsBytes,omitempty"`
	WaypointsCount int                    `json:"waypointsCount,omitempty"`
	Stats          scenespline.TrackStats `json:"stats"`
}

func defineTrack(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		layout        string
		theme         string
		pointsStr     string
		scale         float64
		width         float64
		bankDeg       float64
		samples       int
		waypointsPath string
		seed          int64
		out           string
		asJSON        bool
	)

	fs.StringVar(&layout, "layout", scenespline.DefaultTrackLayout, fmt.Sprintf("circuit `layout`: %s", strings.Join(scenespline.TrackLayouts(), ", ")))
	fs.StringVar(&theme, "theme", scenespline.DefaultTrackTheme, fmt.Sprintf("surface `theme`: %s", strings.Join(scenespline.TrackThemes(), ", ")))
	fs.StringVar(&pointsStr, "points", "", "semicolon-separated 3D `x,y,z` control points for -layout custom (at least 3 points)")
	fs.Float64Var(&scale, "scale", scenespline.DefaultTrackScale, "uniform circuit `scale` multiplier (> 0)")
	fs.Float64Var(&width, "width", scenespline.DefaultTrackWidth, "drivable track surface width in `metres` (default 12.0)")
	fs.Float64Var(&bankDeg, "bank", scenespline.DefaultTrackBankDeg, "maximum corner banking angle in `degrees` (0-45)")
	fs.IntVar(&samples, "samples", scenespline.DefaultTrackSamples, "uniform arc-length loop `samples` (0 chooses automatically)")
	fs.StringVar(&waypointsPath, "waypoints", "", "optional output `.json` file for dense AI racing-line and checkpoint waypoints")
	fs.Int64Var(&seed, "seed", scenespline.DefaultTrackSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("track takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("track needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if waypointsPath != "" && !strings.EqualFold(filepath.Ext(waypointsPath), ".json") {
			return clikit.Usagef("-waypoints must end in .json, got %q", waypointsPath)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		layoutNorm := strings.ToLower(strings.TrimSpace(layout))
		if layoutNorm == "" {
			layoutNorm = scenespline.DefaultTrackLayout
		}

		var pts [][3]float64
		if layoutNorm == scenespline.TrackLayoutCustom {
			if !set["points"] || strings.TrimSpace(pointsStr) == "" {
				return clikit.Usagef("-layout custom requires -points \"x0,y0,z0;...\"")
			}
			var err error
			pts, err = scenespline.ParseTrackPointsFlag(pointsStr)
			if err != nil {
				return clikit.Usagef("-points: %v", err)
			}
		} else if set["points"] && strings.TrimSpace(pointsStr) != "" {
			return clikit.Usagef("-points is only valid with -layout custom")
		}

		spec := scenespline.TrackSpec{
			Layout:  layoutNorm,
			Theme:   theme,
			Points:  pts,
			Scale:   scale,
			Width:   width,
			BankDeg: bankDeg,
			BankSet: set["bank"],
			Samples: samples,
			Seed:    seed,
		}

		res, err := scenespline.BuildTrack(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		glbBytes, report, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		wpBytes := 0
		if waypointsPath != "" {
			raw, err := json.MarshalIndent(res.Waypoints, "", "  ")
			if err != nil {
				return err
			}
			raw = append(raw, '\n')
			if err := os.MkdirAll(filepath.Dir(waypointsPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(waypointsPath, raw); err != nil {
				return err
			}
			wpBytes = len(raw)
		}

		doc := trackResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "track",
				Diagnostics: []diag.Diagnostic{},
			},
			File:           out,
			Bytes:          len(glbBytes),
			Meshes:         report.Meshes,
			Materials:      report.Materials,
			WaypointsFile:  waypointsPath,
			WaypointsBytes: wpBytes,
			WaypointsCount: len(res.Waypoints.Waypoints),
			Stats:          res.Stats,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s %s track (lap %.1f m, width %.1f m, max bank %.1f deg, %d kerbs, %d tris) -> %s (%d bytes)\n",
				res.Stats.Theme, res.Stats.Layout, res.Stats.LapLength, res.Stats.Width,
				res.Stats.MaxBankDeg, res.Stats.KerbSegments, res.Stats.Triangles, out, len(glbBytes))
			if waypointsPath != "" {
				fmt.Fprintf(w, "  waypoints (%d points, %d checkpoints) -> %s (%d bytes)\n",
					len(res.Waypoints.Waypoints), res.Waypoints.CheckpointCount, waypointsPath, wpBytes)
			}
		})
	}
}
