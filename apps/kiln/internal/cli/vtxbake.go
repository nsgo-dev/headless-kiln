package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var vtxbakeCommand = &command{
	name:    "vtxbake",
	args:    "<input.glb>",
	summary: "Bake procedural vertex color masks (ao, curvature, height, slope, island or 4-channel pack) into glTF COLOR_0",
	define:  vbakDefine,
}

type vbakResult struct {
	result
	Bytes int `json:"bytes,omitempty"`
	author.VtxBakeReport
}

func vbakDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr  string
		samples  int
		radius   float64
		contrast float64
		invert   bool
		seed     int64
		out      string
		asJSON   bool
	)
	fs.StringVar(&modeStr, "mode", string(author.VtxBakeModeAO), "vertex bake `mode`: ao, curvature, height, slope, island or pack (R=AO G=Curvature B=Height A=Slope)")
	fs.IntVar(&samples, "samples", author.DefaultVtxBakeSamples, fmt.Sprintf("hemisphere ray `count` per vertex for ao/pack (%d-%d)", author.MinVtxBakeSamples, author.MaxVtxBakeSamples))
	fs.Float64Var(&radius, "radius", 0, "maximum AO ray `distance` in metres (0 = auto 0.25 * bounding diagonal)")
	fs.Float64Var(&contrast, "contrast", author.DefaultVtxBakeContrast, fmt.Sprintf("contrast `multiplier` around 0.5 (%.1f-%.1f)", author.MinVtxBakeContrast, author.MaxVtxBakeContrast))
	fs.BoolVar(&invert, "invert", false, "invert baked channel values (1 - v) after contrast")
	fs.Int64Var(&seed, "seed", author.DefaultVtxBakeSeed, "deterministic `seed` for -mode island colors")
	fs.StringVar(&out, "o", "", "required output `.glb` path")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("vtxbake takes one input .glb file, got %d arguments", len(args))
		}
		inPath := args[0]

		if strings.TrimSpace(out) == "" {
			return usagef("-o output .glb path is required")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		mode, err := author.ParseVtxBakeMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if samples < author.MinVtxBakeSamples || samples > author.MaxVtxBakeSamples {
			return usagef("-samples must be between %d and %d, got %d", author.MinVtxBakeSamples, author.MaxVtxBakeSamples, samples)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return usagef("-radius must be >= 0, got %v", radius)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < author.MinVtxBakeContrast || contrast > author.MaxVtxBakeContrast {
			return usagef("-contrast must be between %.1f and %.1f, got %v", author.MinVtxBakeContrast, author.MaxVtxBakeContrast, contrast)
		}

		opts := author.VtxBakeOptions{
			Mode:     mode,
			Samples:  samples,
			Radius:   radius,
			Contrast: contrast,
			Invert:   invert,
			Seed:     seed,
		}

		doc := vbakResult{
			result: result{Version: jsonVersion, Command: "vtxbake"},
		}

		rep, err := author.BakeVertexColorsGLB(inPath, out, opts)
		if err != nil {
			return err
		}
		for k := range 4 {
			rep.MinRGBA[k] = sig6(rep.MinRGBA[k])
			rep.MaxRGBA[k] = sig6(rep.MaxRGBA[k])
			rep.MeanRGBA[k] = sig6(rep.MeanRGBA[k])
		}
		doc.VtxBakeReport = rep

		if fi, err := os.Stat(out); err == nil {
			doc.Bytes = int(fi.Size())
		}

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s, %d vertices, %d triangles, %d islands, %d bytes)\n",
				out, rep.Mode, rep.Vertices, rep.Triangles, rep.Islands, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
