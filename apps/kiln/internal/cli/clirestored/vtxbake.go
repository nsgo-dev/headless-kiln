package clirestored

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
)

var vtxbakeCommand = &cliassemble2.Command{
	Name:    "vtxbake",
	Args:    "<input.glb>",
	Summary: "Bake procedural vertex color masks (ao, curvature, height, slope, island or 4-channel pack) into glTF COLOR_0",
	Define:  vbakDefine,
}

type VbakResult struct {
	clicore.JSONResult
	Bytes int `json:"bytes,omitempty"`
	authormeshcolorbake.VtxBakeReport
}

func vbakDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&modeStr, "mode", string(authormeshcolorbake.VtxBakeModeAO), "vertex bake `mode`: ao, curvature, height, slope, island or pack (R=AO G=Curvature B=Height A=Slope)")
	fs.IntVar(&samples, "samples", authormeshcolorbake.DefaultVtxBakeSamples, fmt.Sprintf("hemisphere ray `count` per vertex for ao/pack (%d-%d)", authormeshcolorbake.MinVtxBakeSamples, authormeshcolorbake.MaxVtxBakeSamples))
	fs.Float64Var(&radius, "radius", 0, "maximum AO ray `distance` in metres (0 = auto 0.25 * bounding diagonal)")
	fs.Float64Var(&contrast, "contrast", authormeshcolorbake.DefaultVtxBakeContrast, fmt.Sprintf("contrast `multiplier` around 0.5 (%.1f-%.1f)", authormeshcolorbake.MinVtxBakeContrast, authormeshcolorbake.MaxVtxBakeContrast))
	fs.BoolVar(&invert, "invert", false, "invert baked channel values (1 - v) after contrast")
	fs.Int64Var(&seed, "seed", authormeshcolorbake.DefaultVtxBakeSeed, "deterministic `seed` for -mode island colors")
	fs.StringVar(&out, "o", "", "required output `.glb` path")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("vtxbake takes one input .glb file, got %d arguments", len(args))
		}
		inPath := args[0]

		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("-o output .glb path is required")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		mode, err := authormeshcolorbake.ParseVtxBakeMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		if samples < authormeshcolorbake.MinVtxBakeSamples || samples > authormeshcolorbake.MaxVtxBakeSamples {
			return clicore.Usagef("-samples must be between %d and %d, got %d", authormeshcolorbake.MinVtxBakeSamples, authormeshcolorbake.MaxVtxBakeSamples, samples)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clicore.Usagef("-radius must be >= 0, got %v", radius)
		}
		if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < authormeshcolorbake.MinVtxBakeContrast || contrast > authormeshcolorbake.MaxVtxBakeContrast {
			return clicore.Usagef("-contrast must be between %.1f and %.1f, got %v", authormeshcolorbake.MinVtxBakeContrast, authormeshcolorbake.MaxVtxBakeContrast, contrast)
		}

		opts := authormeshcolorbake.VtxBakeOptions{
			Mode:     mode,
			Samples:  samples,
			Radius:   radius,
			Contrast: contrast,
			Invert:   invert,
			Seed:     seed,
		}

		doc := VbakResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "vtxbake"},
		}

		rep, err := authormeshcolorbake.BakeVertexColorsGLB(inPath, out, opts)
		if err != nil {
			return err
		}
		for k := range 4 {
			rep.MinRGBA[k] = clispatial.Sig6(rep.MinRGBA[k])
			rep.MaxRGBA[k] = clispatial.Sig6(rep.MaxRGBA[k])
			rep.MeanRGBA[k] = clispatial.Sig6(rep.MeanRGBA[k])
		}
		doc.VtxBakeReport = rep

		if fi, err := os.Stat(out); err == nil {
			doc.Bytes = int(fi.Size())
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %d vertices, %d triangles, %d islands, %d bytes)\n",
				out, rep.Mode, rep.Vertices, rep.Triangles, rep.Islands, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
