package meshgr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgramophoneCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshgramophone",
	Summary: "Generate procedural antique gramophone and phonograph GLBs (victorian, cylinder, victrola, portable, steampunk, morning-glory horn, Edison cylinder, record cabinet)",
	Define:  mgrmDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"morning-glory", "gramophone"}, {"edison-cylinder", "cylinder"}, {"record-cabinet", "victrola"}},
	Command: mphgCommand,
})

type mgrmResult struct {
	clikit.Result
	authormeshhydrant.MeshGramophoneReport
}

func mgrmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshGramophoneOptions()
	var (
		outPath    string
		preset     string
		baseWidth  float64
		baseHeight float64
		hornLength float64
		hornRadius float64
		hornFlutes int
		crankAngle float64
		segments   int
		seed       int64
		woodColor  string
		brassColor string
		vinylColor string
		feltColor  string
		labelColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "gramophone `style`: victorian, cylinder, victrola, portable, or steampunk")
	fs.Float64Var(&baseWidth, "base-width", defaults.BaseWidth, "plinth or cabinet `width` in meters (> 0)")
	fs.Float64Var(&baseHeight, "base-height", defaults.BaseHeight, "plinth or cabinet `height` in meters (> 0)")
	fs.Float64Var(&hornLength, "horn-length", defaults.HornLength, "acoustic horn `length` in meters (> 0)")
	fs.Float64Var(&hornRadius, "horn-radius", defaults.HornRadius, "acoustic horn bell mouth `radius` in meters (> 0)")
	fs.IntVar(&hornFlutes, "horn-flutes", defaults.HornFlutes, "number of morning-glory horn `flutes` (0..24)")
	fs.Float64Var(&crankAngle, "crank-angle", defaults.CrankAngle, "side wind-up crank `angle` in degrees")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe and cylinder `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle prop variation")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "plinth wood or suitcase leatherette `color` in #RRGGBB hex")
	fs.StringVar(&brassColor, "brass-color", defaults.BrassColor, "horn, tonearm, crank, and hardware `color` in #RRGGBB hex")
	fs.StringVar(&vinylColor, "vinyl-color", defaults.VinylColor, "78-RPM shellac record or wax cylinder `color` in #RRGGBB hex")
	fs.StringVar(&feltColor, "felt-color", defaults.FeltColor, "turntable felt mat and acoustic cloth `color` in #RRGGBB hex")
	fs.StringVar(&labelColor, "label-color", defaults.LabelColor, "record center paper label and emblem `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gramophone takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gramophone needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "victorian", "cylinder", "victrola", "portable", "steampunk":
		default:
			return clikit.Usagef("-style must be victorian, cylinder, victrola, portable, or steampunk, got %q", preset)
		}

		if math.IsNaN(baseWidth) || math.IsInf(baseWidth, 0) || baseWidth <= 0 {
			return clikit.Usagef("-base-width must be finite and > 0, got %v", baseWidth)
		}
		if math.IsNaN(baseHeight) || math.IsInf(baseHeight, 0) || baseHeight <= 0 {
			return clikit.Usagef("-base-height must be finite and > 0, got %v", baseHeight)
		}
		if math.IsNaN(hornLength) || math.IsInf(hornLength, 0) || hornLength <= 0 {
			return clikit.Usagef("-horn-length must be finite and > 0, got %v", hornLength)
		}
		if math.IsNaN(hornRadius) || math.IsInf(hornRadius, 0) || hornRadius <= 0 {
			return clikit.Usagef("-horn-radius must be finite and > 0, got %v", hornRadius)
		}
		if hornFlutes < 0 || hornFlutes > 24 {
			return clikit.Usagef("-horn-flutes must be in [0, 24], got %d", hornFlutes)
		}
		if math.IsNaN(crankAngle) || math.IsInf(crankAngle, 0) {
			return clikit.Usagef("-crank-angle must be finite, got %v", crankAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshhydrant.MeshGramophoneOptions{
			Preset:     preset,
			BaseWidth:  baseWidth,
			BaseHeight: baseHeight,
			HornLength: hornLength,
			HornRadius: hornRadius,
			HornFlutes: hornFlutes,
			CrankAngle: crankAngle,
			Segments:   segments,
			Seed:       seed,
			WoodColor:  woodColor,
			BrassColor: brassColor,
			VinylColor: vinylColor,
			FeltColor:  feltColor,
			LabelColor: labelColor,
		}

		rep, err := authormeshhydrant.WriteMeshGramophoneGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrmResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshgramophone"},
			MeshGramophoneReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, base=%.2fx%.2f, horn=%.2fx%.2f, flutes=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.BaseWidth, rep.BaseHeight, rep.HornLength, rep.HornRadius,
				rep.HornFlutes, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
