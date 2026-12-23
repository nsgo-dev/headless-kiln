package meshro

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshrollercoasterCommand = &clikit.Command{
	Name:    "meshrollercoaster",
	Summary: "Generate procedural roller-coaster track, trestle, and train landmark GLBs (loop, wooden, corkscrew, minetrain, cyberpunk)",
	Define:  mrrcDefine,
}

type mrrcResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshRollercoasterReport
}

func mrrcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshshrinkwrap.DefaultMeshRollercoasterOptions()
	var (
		outPath      string
		preset       string
		length       float64
		height       float64
		loopRadius   float64
		trackWidth   float64
		cars         int
		supports     int
		segments     int
		seed         int64
		railColor    string
		supportColor string
		carColor     string
		footerColor  string
		lightColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "coaster `preset`: loop, wooden, corkscrew, minetrain, or cyberpunk")
	fs.Float64Var(&length, "length", defaults.Length, "overall track span `length` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "track crest or loop elevation `height` in meters (> 0)")
	fs.Float64Var(&loopRadius, "loop-radius", defaults.LoopRadius, "vertical loop or corkscrew helix `radius` in meters (> 0)")
	fs.Float64Var(&trackWidth, "track-width", defaults.TrackWidth, "running rail gauge `width` in meters (> 0)")
	fs.IntVar(&cars, "cars", defaults.Cars, "number of coaster train `cars` (0..12)")
	fs.IntVar(&supports, "supports", defaults.Supports, "number of support bents or columns `count` (2..32)")
	fs.IntVar(&segments, "segments", defaults.Segments, "track spline subdivision `segments` (24..256)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for structural variation")
	fs.StringVar(&railColor, "rail-color", "", "running rails and spine `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&supportColor, "support-color", "", "support columns or wooden trestle `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&carColor, "car-color", "", "coaster train car `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&footerColor, "footer-color", "", "concrete footer or rock pier `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", "", "emissive headlight or neon LED `#RRGGBB` color (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh rollercoaster takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh rollercoaster needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "loop", "wooden", "corkscrew", "minetrain", "cyberpunk":
		default:
			return clikit.Usagef("-preset must be loop, wooden, corkscrew, minetrain, or cyberpunk, got %q", preset)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(loopRadius) || math.IsInf(loopRadius, 0) || loopRadius <= 0 {
			return clikit.Usagef("-loop-radius must be finite and > 0, got %v", loopRadius)
		}
		if math.IsNaN(trackWidth) || math.IsInf(trackWidth, 0) || trackWidth <= 0 {
			return clikit.Usagef("-track-width must be finite and > 0, got %v", trackWidth)
		}
		if cars < 0 || cars > 12 {
			return clikit.Usagef("-cars must be in [0, 12], got %d", cars)
		}
		if supports < 2 || supports > 32 {
			return clikit.Usagef("-supports must be in [2, 32], got %d", supports)
		}
		if segments < 24 || segments > 256 {
			return clikit.Usagef("-segments must be in [24, 256], got %d", segments)
		}

		opts := authormeshshrinkwrap.MeshRollercoasterOptions{
			Preset:       preset,
			Length:       length,
			Height:       height,
			LoopRadius:   loopRadius,
			TrackWidth:   trackWidth,
			Cars:         cars,
			Supports:     supports,
			Segments:     segments,
			Seed:         seed,
			RailColor:    railColor,
			SupportColor: supportColor,
			CarColor:     carColor,
			FooterColor:  footerColor,
			LightColor:   lightColor,
		}

		rep, err := authormeshshrinkwrap.WriteMeshRollercoasterGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrrcResult{
			Result:                  clikit.Result{Version: clikit.JSONVersion, Command: "meshrollercoaster"},
			MeshRollercoasterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.1f, height=%.1f, cars=%d, supports=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Height, rep.Cars, rep.Supports, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
