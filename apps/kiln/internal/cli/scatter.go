package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scatter/scenescatter"
)

// scatterCommand distributes instanced meshes across a surface using Blender-style Poisson-disk sampling.
var scatterCommand = &command{
	name:    "scatter",
	args:    "<surface>",
	summary: "Distribute instanced meshes across a surface with Poisson-disk sampling",
	define:  defineScatter,
}

type scatterResult struct {
	result
	Surface        string                            `json:"surface"`
	Instances      []string                          `json:"instances,omitempty"`
	IncludeSurface bool                              `json:"includeSurface,omitempty"`
	PointsOnly     bool                              `json:"pointsOnly,omitempty"`
	File           string                            `json:"file,omitempty"`
	Bytes          int                               `json:"bytes,omitempty"`
	Meshes         int                               `json:"meshes,omitempty"`
	Materials      int                               `json:"materials,omitempty"`
	Rules          string                            `json:"rules,omitempty"`
	Layers         []scenescatter.ScatterLayerResult `json:"layers,omitempty"`
	Stats          scenescatter.ScatterStats         `json:"stats"`
	Points         []scenescatter.ScatterPoint       `json:"points"`
}

// scatterListFlag collects repeatable and/or comma-separated file paths.
type scatterListFlag struct {
	items []string
}

func (f *scatterListFlag) String() string { return strings.Join(f.items, ",") }

func (f *scatterListFlag) Set(val string) error {
	added := 0
	for _, raw := range strings.Split(val, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		f.items = append(f.items, tok)
		added++
	}
	if added == 0 {
		return fmt.Errorf("empty list value %q", val)
	}
	return nil
}

func defineScatter(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		instances      scatterListFlag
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
	)
	fs.Var(&instances, "instance", "instance mesh `file`s (.glb, .gltf, .obj, .stl, *.scene.yaml, *.cad.yaml, *.sculpt.yaml), comma-separated or repeatable")
	fs.StringVar(&weightsStr, "weights", "", "comma-separated non-negative selection `weights` matching -instance (default: uniform)")
	fs.StringVar(&out, "o", "", "output `.glb` file (required unless -points-only)")
	fs.IntVar(&count, "count", 0, "target number `N` of placed instances (defaults to 100 when neither -count nor -density is set)")
	fs.Float64Var(&density, "density", 0, "target instance density in `pts/m^2` of eligible surface area (excludes -count)")
	fs.Float64Var(&minDist, "min-dist", 0, "Poisson-disk minimum spacing in `metres` between placed instances")
	fs.StringVar(&densityAttr, "density-attr", "", "scale density per point by a surface `attribute` in [0, 1]: color:<r|g|b|a> (COLOR_0), weight:<joint> (skin weight) or texture:<r|g|b|a> (-density-texture through TEXCOORD_0)")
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

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("scatter takes one surface file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if rulesPath != "" {
			for _, name := range scatterLayerFlags {
				if set[name] {
					return usagef("-%s is a per-layer flag; set it in the -rules file", name)
				}
			}
			return a.runScatterRules(args[0], rulesPath, out, seed, includeSurface, pointsOnly, asJSON)
		}

		if count < 0 {
			return usagef("-count must be >= 0, got %d", count)
		}
		if math.IsNaN(density) || math.IsInf(density, 0) || density < 0 {
			return usagef("-density must be finite and >= 0, got %v", density)
		}
		if count > 0 && density > 0 {
			return usagef("-count and -density are mutually exclusive")
		}
		if math.IsNaN(minDist) || math.IsInf(minDist, 0) || minDist < 0 {
			return usagef("-min-dist must be finite and >= 0, got %v", minDist)
		}
		if math.IsNaN(maxSlope) || math.IsInf(maxSlope, 0) || maxSlope < 0 || maxSlope > 180 {
			return usagef("-max-slope must be in [0, 180], got %v", maxSlope)
		}
		if set["min-height"] && (math.IsNaN(minHeight) || math.IsInf(minHeight, 0)) {
			return usagef("-min-height must be finite, got %v", minHeight)
		}
		if set["max-height"] && (math.IsNaN(maxHeight) || math.IsInf(maxHeight, 0)) {
			return usagef("-max-height must be finite, got %v", maxHeight)
		}
		if set["min-height"] && set["max-height"] && minHeight > maxHeight {
			return usagef("-min-height (%v) exceeds -max-height (%v)", minHeight, maxHeight)
		}
		if math.IsNaN(normalAlign) || math.IsInf(normalAlign, 0) || normalAlign < 0 || normalAlign > 1 {
			return usagef("-normal-align must be in [0, 1], got %v", normalAlign)
		}
		if math.IsNaN(tiltMax) || math.IsInf(tiltMax, 0) || tiltMax < 0 || tiltMax > 180 {
			return usagef("-tilt-max must be in [0, 180], got %v", tiltMax)
		}
		if math.IsNaN(sink) || math.IsInf(sink, 0) {
			return usagef("-sink must be finite, got %v", sink)
		}

		var dattr *scenescatter.ScatterDensityAttr
		if densityAttr != "" {
			parsed, perr := scenescatter.ParseScatterDensityAttr(densityAttr)
			if perr != nil {
				return usagef("-density-attr: %v", perr)
			}
			dattr = &parsed
		}
		if dattr == nil && (densityTexture != "" || set["density-threshold"]) {
			return usagef("-density-texture and -density-threshold need -density-attr")
		}
		if dattr != nil {
			if (dattr.Kind == scenescatter.ScatterDensityTexture) != (densityTexture != "") {
				return usagef("-density-texture goes with -density-attr texture:<channel> and only with it")
			}
			if math.IsNaN(densityThresh) || math.IsInf(densityThresh, 0) || densityThresh < 0 || densityThresh > 1 {
				return usagef("-density-threshold must be in [0, 1], got %v", densityThresh)
			}
			dattr.Threshold = densityThresh
		}

		scaleMin, scaleMax, err := parseScaleRange(scaleRangeStr)
		if err != nil {
			return usagef("-scale-range: %v", err)
		}

		var weights []float64
		if strings.TrimSpace(weightsStr) != "" {
			weights, err = parseFloatList(weightsStr)
			if err != nil {
				return usagef("-weights: %v", err)
			}
			var sum float64
			for i, w := range weights {
				if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
					return usagef("-weights[%d] must be finite and >= 0, got %v", i, w)
				}
				sum += w
			}
			if sum <= 0 {
				return usagef("-weights must have a positive sum")
			}
		}

		if !pointsOnly {
			if len(instances.items) == 0 {
				return usagef("scatter needs at least one -instance mesh (or -points-only)")
			}
			if out == "" {
				return usagef("scatter needs -o <out.glb> (or -points-only)")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return usagef("-o must end in .glb, got %q", out)
			}
		}
		if len(weights) > 0 && len(instances.items) > 0 && len(weights) != len(instances.items) {
			return usagef("-weights has %d values but -instance has %d files", len(weights), len(instances.items))
		}

		surfPath := args[0]
		surfScene, ds, surfStem, err := loadBakeInput(surfPath)
		if err != nil {
			return err
		}
		doc := scatterResult{
			result: result{
				Version:     jsonVersion,
				Command:     "scatter",
				Diagnostics: ds,
			},
			Surface:        surfPath,
			Instances:      instances.items,
			IncludeSurface: includeSurface,
			PointsOnly:     pointsOnly,
			Points:         []scenescatter.ScatterPoint{},
		}
		if diag.HasErrors(ds) {
			return a.finishReport(asJSON, &doc, &doc.result, nil)
		}

		if dattr != nil && densityTexture != "" {
			img, ierr := decodeImageFile(densityTexture)
			if ierr != nil {
				return ierr
			}
			dattr.Texture = img
		}

		instCount := len(instances.items)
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
		if err != nil {
			return err
		}
		doc.Stats = stats
		if pts != nil {
			doc.Points = pts
		}

		if pointsOnly {
			return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
				fmt.Fprintf(w, "placed %d/%d points on %s (eligible area %.3f / %.3f m^2)\n",
					stats.PlacedCount, stats.TargetCount, surfPath, stats.EligibleArea, stats.SurfaceArea)
			})
		}

		instScenes := make([]*sceneclothedit1.Scene, 0, len(instances.items))
		for _, ip := range instances.items {
			isc, ids, _, ierr := loadBakeInput(ip)
			doc.Diagnostics = append(doc.Diagnostics, ids...)
			if ierr != nil {
				return ierr
			}
			if diag.HasErrors(ids) {
				return a.finishReport(asJSON, &doc, &doc.result, nil)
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
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "placed %d/%d instances -> %s (%d bytes, %d shared meshes)\n",
				stats.PlacedCount, stats.TargetCount, out, len(glbBytes), report.Meshes)
		})
	}
}

func parseScaleRange(s string) (float64, float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) == 1 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return 0, 0, fmt.Errorf("want positive scale or min,max, got %q", s)
		}
		return v, v, nil
	}
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("want min,max, got %q", s)
	}
	lo, errLo := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	hi, errHi := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errLo != nil || errHi != nil || math.IsNaN(lo) || math.IsInf(lo, 0) || math.IsNaN(hi) || math.IsInf(hi, 0) || lo <= 0 || lo > hi {
		return 0, 0, fmt.Errorf("want 0 < min <= max, got %q", s)
	}
	return lo, hi, nil
}

func parseFloatList(s string) ([]float64, error) {
	parts := strings.Split(s, ",")
	out := make([]float64, 0, len(parts))
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if tok == "" {
			continue
		}
		v, err := strconv.ParseFloat(tok, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid number %q", tok)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no numbers in %q", s)
	}
	return out, nil
}
