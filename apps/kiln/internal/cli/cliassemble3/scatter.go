package cliassemble3

import (
	"errors"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshformula"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scatterplacement"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// scatterCommand distributes instanced meshes across a surface using Blender-style Poisson-disk sampling.
var ScatterCommand = &cliassemble2.Command{
	Name:    "scatter",
	Args:    "<surface>",
	Summary: "Distribute instanced meshes across a surface with Poisson-disk sampling; for a ready-made biome of plants and rocks use kiln ecosystem",
	Define:  defineScatter,
	OutExts: []string{".glb", ".yaml"},
}

func defineScatter(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		instances      clispatial.ScatterListFlag
		weightsStr     string
		out            string
		count          int
		density        float64
		minDist        float64
		seed           int64
		maxSlope       float64
		minHeight      float64
		maxHeight      float64
		normalAlign    float64
		scaleRangeStr  string
		yawRandom      bool
		tiltMax        float64
		sink           float64
		includeSurface bool
		pointsOnly     bool
		asJSON         bool
		densityAttr    string
		densityTexture string
		densityThresh  float64
		rulesPath      string
		engine         string
		apply          bool
		heightmapRes   int
	)
	fs.Var(&instances, "instance", "instance mesh `file`s ("+clicore.ModelArgExts+", *.scene.yaml, *.cad.yaml, *.sculpt.yaml), comma-separated or repeatable")
	fs.StringVar(&weightsStr, "weights", "", "comma-separated non-negative selection `weights` matching -instance (default: uniform)")
	fs.StringVar(&out, "o", "", "output `.glb` file, or .placement.yaml file with -engine nsgo (required unless -points-only)")
	fs.IntVar(&count, "count", 0, "target number `N` of placed instances (defaults to 100 when neither -count nor -density is set)")
	fs.Float64Var(&density, "density", 0, "target instance density in `pts/m^2` of eligible surface area (excludes -count)")
	fs.Float64Var(&minDist, "min-dist", 0, "Poisson-disk minimum spacing in `metres` between the centres of placed instances; at 0 they may overlap, so give at least the width of the widest one")
	fs.StringVar(&densityAttr, "density-attr", "", "scale density per point by a surface `attribute` in [0, 1]: color:<r|g|b|a> (COLOR_0), weight:<joint> (skin weight), texture:<r|g|b|a> (-density-texture through TEXCOORD_0) or formula:<expression> of kiln meshformula, such as 'formula:slope < 25 && noise(x,y,z) > 0'")
	fs.StringVar(&densityTexture, "density-texture", "", "density mask image `file` sampled by -density-attr texture:<channel>")
	fs.Float64Var(&densityThresh, "density-threshold", 0, "drop points whose -density-attr factor is below `t` in [0, 1]")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed`")
	fs.Float64Var(&maxSlope, "max-slope", 90, "maximum surface slope from +Y in `degrees` (0-180)")
	fs.Float64Var(&minHeight, "min-height", 0, "minimum surface Y elevation in `metres`")
	fs.Float64Var(&maxHeight, "max-height", 0, "maximum surface Y elevation in `metres`")
	fs.Float64Var(&normalAlign, "normal-align", 0, "blend instance up-axis from world +Y (0) to surface normal (1)")
	fs.StringVar(&scaleRangeStr, "scale-range", "1,1", "uniform random scale `min,max` (e.g. 0.8,1.3)")
	fs.BoolVar(&yawRandom, "yaw-random", true, "random yaw rotation (0-360 deg) around the aligned up-axis")
	fs.Float64Var(&tiltMax, "tilt-max", 0, "maximum random pitch/roll tilt jitter in `degrees` (0-180)")
	fs.Float64Var(&sink, "sink", 0, "embed each instance into the surface by `metres` along its negative aligned up-axis")
	fs.StringVar(&rulesPath, "rules", "", "place the ordered layers, dependencies and keep-out zones of a rules `file` (.yaml) instead of the per-layer flags")
	fs.BoolVar(&includeSurface, "include-surface", false, "include the base surface mesh in the exported .glb")
	fs.BoolVar(&pointsOnly, "points-only", false, "compute and report placed transforms without exporting a .glb")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&engine, "engine", "", "write the layers for an `engine` instead of baking them: nsgo writes -o <name>.placement.yaml, an NSGo Game procedural placement the game re-runs per streamed cell, beside a prototype .glb per instance and the surface baked to a terrain")
	fs.BoolVar(&apply, "apply", false, "with -engine nsgo, also write <name>.scene.yaml: the baked terrain with the placement applied by NSGo Game, to compare with kiln's own scatter")
	fs.IntVar(&heightmapRes, "heightmap-res", scatterplacement.DefaultHeightmapRes, "with -engine nsgo, heightmap `samples` along the longer side of the surface")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("scatter takes one surface file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		switch engine {
		case "":
			if apply || set["heightmap-res"] {
				return clicore.Usagef("-apply and -heightmap-res go with -engine nsgo")
			}
		case "nsgo":
			if pointsOnly || includeSurface {
				return clicore.Usagef("-points-only and -include-surface bake instances; -engine nsgo writes a placement instead")
			}
		default:
			return clicore.Usagef("-engine must be nsgo, got %q", engine)
		}
		placementRun := scatterPlacementRun{surface: args[0], rulesPath: rulesPath, out: out, seed: seed, heightmapRes: heightmapRes, apply: apply, asJSON: asJSON}
		if rulesPath != "" {
			for _, name := range clispatial.ScatterLayerFlags {
				if set[name] {
					return clicore.Usagef("-%s is a per-layer flag; set it in the -rules file", name)
				}
			}
			if engine == "nsgo" {
				data, err := os.ReadFile(rulesPath)
				if err != nil {
					return err
				}
				rules, err := scenewaterbody.ParseScatterRules(data)
				if err != nil {
					return clicore.Usagef("-rules %s: %v", rulesPath, err)
				}
				placementRun.rules, placementRun.dir = rules, filepath.Dir(rulesPath)
				return runScatterPlacement(a, placementRun)
			}
			return a.RunScatterRules(args[0], rulesPath, out, seed, includeSurface, pointsOnly, asJSON)
		}

		if count < 0 {
			return clicore.Usagef("-count must be >= 0, got %d", count)
		}
		if math.IsNaN(density) || math.IsInf(density, 0) || density < 0 {
			return clicore.Usagef("-density must be finite and >= 0, got %v", density)
		}
		if count > 0 && density > 0 {
			return clicore.Usagef("-count and -density are mutually exclusive")
		}
		if math.IsNaN(minDist) || math.IsInf(minDist, 0) || minDist < 0 {
			return clicore.Usagef("-min-dist must be finite and >= 0, got %v", minDist)
		}
		if math.IsNaN(maxSlope) || math.IsInf(maxSlope, 0) || maxSlope < 0 || maxSlope > 180 {
			return clicore.Usagef("-max-slope must be in [0, 180], got %v", maxSlope)
		}
		if set["min-height"] && (math.IsNaN(minHeight) || math.IsInf(minHeight, 0)) {
			return clicore.Usagef("-min-height must be finite, got %v", minHeight)
		}
		if set["max-height"] && (math.IsNaN(maxHeight) || math.IsInf(maxHeight, 0)) {
			return clicore.Usagef("-max-height must be finite, got %v", maxHeight)
		}
		if set["min-height"] && set["max-height"] && minHeight > maxHeight {
			return clicore.Usagef("-min-height (%v) exceeds -max-height (%v)", minHeight, maxHeight)
		}
		if math.IsNaN(normalAlign) || math.IsInf(normalAlign, 0) || normalAlign < 0 || normalAlign > 1 {
			return clicore.Usagef("-normal-align must be in [0, 1], got %v", normalAlign)
		}
		if math.IsNaN(tiltMax) || math.IsInf(tiltMax, 0) || tiltMax < 0 || tiltMax > 180 {
			return clicore.Usagef("-tilt-max must be in [0, 180], got %v", tiltMax)
		}
		if math.IsNaN(sink) || math.IsInf(sink, 0) {
			return clicore.Usagef("-sink must be finite, got %v", sink)
		}

		var dattr *scenescatter.ScatterDensityAttr
		if densityAttr != "" {
			parsed, perr := scenescatter.ParseScatterDensityAttr(densityAttr)
			if perr != nil {
				return clicore.Usagef("-density-attr: %v", perr)
			}
			dattr = &parsed
		}
		if dattr == nil && (densityTexture != "" || set["density-threshold"]) {
			return clicore.Usagef("-density-texture and -density-threshold need -density-attr")
		}
		if dattr != nil {
			if (dattr.Kind == scenescatter.ScatterDensityTexture) != (densityTexture != "") {
				return clicore.Usagef("-density-texture goes with -density-attr texture:<channel> and only with it")
			}
			if math.IsNaN(densityThresh) || math.IsInf(densityThresh, 0) || densityThresh < 0 || densityThresh > 1 {
				return clicore.Usagef("-density-threshold must be in [0, 1], got %v", densityThresh)
			}
			dattr.Threshold = densityThresh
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

		if engine == "nsgo" {
			spec := scenewaterbody.ScatterLayerSpec{
				Name:             "scatter",
				Assets:           instances.Items,
				Weights:          weights,
				Count:            count,
				Density:          density,
				MinDist:          minDist,
				Scale:            []float64{scaleMin, scaleMax},
				YawRandom:        &yawRandom,
				TiltMax:          tiltMax,
				NormalAlign:      normalAlign,
				Sink:             sink,
				DensityAttr:      densityAttr,
				DensityTexture:   densityTexture,
				DensityThreshold: densityThresh,
			}
			if set["max-slope"] {
				spec.MaxSlope = &maxSlope
			}
			if set["min-height"] {
				spec.MinHeight = &minHeight
			}
			if set["max-height"] {
				spec.MaxHeight = &maxHeight
			}
			rules := &scenewaterbody.ScatterRules{Layers: []scenewaterbody.ScatterLayerSpec{spec}}
			if err := rules.Validate(); err != nil {
				return clicore.Usagef("%v", err)
			}
			placementRun.rules, placementRun.dir = rules, "."
			return runScatterPlacement(a, placementRun)
		}

		if !pointsOnly {
			if len(instances.Items) == 0 {
				return clicore.Usagef("scatter needs at least one -instance mesh (or -points-only)")
			}
			if out == "" {
				return clicore.Usagef("scatter needs -o <out.glb> (or -points-only)")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o must end in .glb, got %q", out)
			}
		}
		if len(weights) > 0 && len(instances.Items) > 0 && len(weights) != len(instances.Items) {
			return clicore.Usagef("-weights has %d values but -instance has %d files", len(weights), len(instances.Items))
		}

		surfPath := args[0]
		surfScene, ds, surfStem, err := clibakemaps.LoadBakeInput(surfPath)
		if err != nil {
			return err
		}
		doc := clispatial.ScatterResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "scatter",
				Diagnostics: ds,
			},
			Surface:        surfPath,
			Instances:      instances.Items,
			IncludeSurface: includeSurface,
			PointsOnly:     pointsOnly,
			Points:         []scenescatter.ScatterPoint{},
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}

		if dattr != nil && densityTexture != "" {
			img, ierr := climesh.DecodeImageFile(densityTexture)
			if ierr != nil {
				return ierr
			}
			dattr.Texture = img
		}

		instCount := len(instances.Items)
		if instCount == 0 {
			instCount = max(1, len(weights))
		}
		opts := scenescatter.ScatterOptions{
			Count:         count,
			Density:       density,
			MinDist:       minDist,
			Seed:          seed,
			MaxSlopeDeg:   maxSlope,
			MaxSlopeSet:   true,
			HasMinHeight:  set["min-height"],
			MinHeight:     minHeight,
			HasMaxHeight:  set["max-height"],
			MaxHeight:     maxHeight,
			NormalAlign:   normalAlign,
			ScaleMin:      scaleMin,
			ScaleMax:      scaleMax,
			YawRandom:     yawRandom,
			TiltMaxDeg:    tiltMax,
			Sink:          sink,
			InstanceCount: instCount,
			Weights:       weights,
			DensityAttr:   dattr,
		}

		pts, stats, err := sceneclothedit3.ScatterPointsFromScene(surfScene, opts)
		if formula := (*meshformula.Error)(nil); errors.As(err, &formula) {
			return clicore.Usagef("-density-attr: %v", err)
		}
		if err != nil {
			return err
		}
		doc.Stats = stats
		if pts != nil {
			doc.Points = pts
		}

		if pointsOnly {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "placed %d/%d points on %s (eligible area %.3f / %.3f m^2)\n",
					stats.PlacedCount, stats.TargetCount, surfPath, stats.EligibleArea, stats.SurfaceArea)
			})
		}

		instScenes := make([]*sceneclothedit1.Scene, 0, len(instances.Items))
		for _, ip := range instances.Items {
			isc, ids, _, ierr := clibakemaps.LoadBakeInput(ip)
			doc.Diagnostics = append(doc.Diagnostics, ids...)
			if ierr != nil {
				return ierr
			}
			if diag.HasErrors(ids) {
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			instScenes = append(instScenes, isc)
		}

		built, err := sceneclothedit1.BuildScatteredScene(surfStem, surfScene, instScenes, pts, includeSurface)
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
			fmt.Fprintf(w, "placed %d/%d instances -> %s (%d bytes, %d shared meshes)\n",
				stats.PlacedCount, stats.TargetCount, out, len(glbBytes), report.Meshes)
		})
	}
}
