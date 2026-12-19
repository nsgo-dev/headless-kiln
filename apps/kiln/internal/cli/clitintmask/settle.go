package clitintmask

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

// settleCommand simulates Blender-style rigid-body drop and pile settling onto a ground mesh or flat floor.
var SettleCommand = &cliassemble2.Command{
	Name:    "settle",
	Summary: "Drop and settle rigid-body prop piles onto a ground mesh or flat floor",
	Define:  defineSettle,
}

type SettleResult struct {
	clicore.JSONResult
	Ground        string                   `json:"ground,omitempty"`
	Props         []string                 `json:"props"`
	IncludeGround bool                     `json:"includeGround,omitempty"`
	PointsOnly    bool                     `json:"pointsOnly,omitempty"`
	File          string                   `json:"file,omitempty"`
	Bytes         int                      `json:"bytes,omitempty"`
	Meshes        int                      `json:"meshes,omitempty"`
	Materials     int                      `json:"materials,omitempty"`
	Stats         sceneboids.SettleStats   `json:"stats"`
	Settled       []sceneboids.SettledProp `json:"settled"`
}

func defineSettle(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		groundPath    string
		props         clispatial.ScatterListFlag
		weightsStr    string
		out           string
		count         int
		dropHeight    float64
		spread        float64
		scaleRangeStr string
		seed          int64
		steps         int
		friction      float64
		restitution   float64
		randomRot     bool
		includeGround bool
		pointsOnly    bool
		asJSON        bool
	)
	fs.StringVar(&groundPath, "ground", "", "optional ground/terrain `file` (.glb, .gltf, .obj, .stl, *.scene.yaml, *.cad.yaml, *.sculpt.yaml); defaults to a flat Y=0 floor")
	fs.Var(&props, "prop", "prop mesh `file`s (.glb, .gltf, .obj, .stl, *.scene.yaml, *.cad.yaml, *.sculpt.yaml), comma-separated or repeatable")
	fs.StringVar(&weightsStr, "weights", "", "comma-separated non-negative selection `weights` matching -prop (default: uniform)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required unless -points-only)")
	fs.IntVar(&count, "count", sceneboids.DefaultSettleCount, "number `N` of rigid-body prop instances to drop")
	fs.Float64Var(&dropHeight, "drop-height", sceneboids.DefaultSettleDropHeight, "initial drop clearance in `metres` above the ground surface")
	fs.Float64Var(&spread, "spread", sceneboids.DefaultSettleSpread, "horizontal spawn disk radius in `metres`")
	fs.StringVar(&scaleRangeStr, "scale-range", "1,1", "uniform random scale `min,max` (e.g. 0.7,1.3)")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed`")
	fs.IntVar(&steps, "steps", sceneboids.DefaultSettleSteps, "maximum rigid-body simulation `steps` (stops early when max velocity < 1e-3)")
	fs.Float64Var(&friction, "friction", sceneboids.DefaultSettleFriction, "Coulomb friction `coefficient` (>= 0)")
	fs.Float64Var(&restitution, "restitution", sceneboids.DefaultSettleRestitution, "bounce restitution `e` in [0, 1]")
	fs.BoolVar(&randomRot, "random-rot", true, "randomize initial 3D orientation of each spawned prop")
	fs.BoolVar(&includeGround, "include-ground", false, "include the ground mesh in the exported .glb")
	fs.BoolVar(&pointsOnly, "points-only", false, "simulate and report settled transforms without exporting a .glb")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("settle takes no positional arguments, got %d", len(args))
		}
		if len(props.Items) == 0 {
			return clicore.Usagef("settle needs at least one -prop mesh")
		}
		if count <= 0 {
			return clicore.Usagef("-count must be > 0, got %d", count)
		}
		if steps <= 0 {
			return clicore.Usagef("-steps must be > 0, got %d", steps)
		}
		if math.IsNaN(dropHeight) || math.IsInf(dropHeight, 0) || dropHeight < 0 {
			return clicore.Usagef("-drop-height must be finite and >= 0, got %v", dropHeight)
		}
		if math.IsNaN(spread) || math.IsInf(spread, 0) || spread < 0 {
			return clicore.Usagef("-spread must be finite and >= 0, got %v", spread)
		}
		if math.IsNaN(friction) || math.IsInf(friction, 0) || friction < 0 {
			return clicore.Usagef("-friction must be finite and >= 0, got %v", friction)
		}
		if math.IsNaN(restitution) || math.IsInf(restitution, 0) || restitution < 0 || restitution > 1 {
			return clicore.Usagef("-restitution must be in [0, 1], got %v", restitution)
		}
		scaleMin, scaleMax, err := clispatial.ParseScaleRange(scaleRangeStr)
		if err != nil {
			return clicore.Usagef("-scale-range: %v", err)
		}

		var weights []float64
		if strings.TrimSpace(weightsStr) != "" {
			weights, err = clispatial.ParseFloatList(weightsStr)
			if err != nil {
				return clicore.Usagef("-weights: %v", err)
			}
			if len(weights) != len(props.Items) {
				return clicore.Usagef("-weights has %d values but -prop has %d files", len(weights), len(props.Items))
			}
			var sum float64
			for i, w := range weights {
				if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
					return clicore.Usagef("-weights[%d] must be finite and >= 0, got %v", i, w)
				}
				sum += w
			}
			if sum <= 0 {
				return clicore.Usagef("-weights must have a positive sum")
			}
		}

		if !pointsOnly {
			if out == "" {
				return clicore.Usagef("settle needs -o <out.glb> (or -points-only)")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o must end in .glb, got %q", out)
			}
		}

		doc := SettleResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "settle",
				Diagnostics: []diag.Diagnostic{},
			},
			Ground:        groundPath,
			Props:         props.Items,
			IncludeGround: includeGround,
			PointsOnly:    pointsOnly,
			Settled:       []sceneboids.SettledProp{},
		}

		var groundScene *sceneclothedit1.Scene
		stem := "settle"
		if groundPath != "" {
			gsc, gds, gStem, gerr := clibakemaps.LoadBakeInput(groundPath)
			doc.Diagnostics = append(doc.Diagnostics, gds...)
			if gerr != nil {
				return gerr
			}
			if diag.HasErrors(gds) {
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			groundScene = gsc
			if gStem != "" {
				stem = gStem
			}
		}

		propScenes := make([]*sceneclothedit1.Scene, 0, len(props.Items))
		for _, pp := range props.Items {
			psc, pds, pStem, perr := clibakemaps.LoadBakeInput(pp)
			doc.Diagnostics = append(doc.Diagnostics, pds...)
			if perr != nil {
				return perr
			}
			if diag.HasErrors(pds) {
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			if groundPath == "" && stem == "settle" && pStem != "" {
				stem = pStem
			}
			propScenes = append(propScenes, psc)
		}

		settled, stats, err := sceneboids.SettleProps(groundScene, propScenes, sceneboids.SettleOptions{
			Count:          count,
			DropHeight:     dropHeight,
			DropHeightSet:  true,
			Spread:         spread,
			SpreadSet:      true,
			ScaleMin:       scaleMin,
			ScaleMax:       scaleMax,
			Seed:           seed,
			Steps:          steps,
			Friction:       friction,
			FrictionSet:    true,
			Restitution:    restitution,
			RestitutionSet: true,
			RandomRotation: randomRot,
			RandomRotSet:   true,
			Weights:        weights,
		})
		if err != nil {
			return err
		}
		doc.Stats = stats
		if settled != nil {
			doc.Settled = settled
		}

		if pointsOnly {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "settled %d/%d props in %d/%d steps (max velocity %.4f m/s)\n",
					stats.SettledCount, stats.Count, stats.StepsRun, stats.MaxSteps, stats.MaxVelocity)
			})
		}

		built, err := sceneboids.BuildSettledScene(stem, groundScene, propScenes, settled, includeGround)
		if err != nil {
			return err
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(built.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(glbBytes)
		doc.Meshes = report.Meshes
		doc.Materials = report.Materials
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "settled %d/%d props in %d/%d steps -> %s (%d bytes, %d shared meshes)\n",
				stats.SettledCount, stats.Count, stats.StepsRun, stats.MaxSteps, out, len(glbBytes), report.Meshes)
		})
	}
}
