package meshpo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpolicecarCommand = &clikit.Command{
	Name:    "meshpolicecar",
	Summary: "Generate procedural police vehicle GLBs (cruiser, suv, swat, pursuit, spinner)",
	Define:  mpcrDefine,
}

type mpcrResult struct {
	clikit.Result
	authormeshpotion.MeshPolicecarReport
}

func mpcrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPolicecarOptions()
	var (
		outPath        string
		preset         string
		length         float64
		width          float64
		height         float64
		wheelRadius    float64
		pushBar        bool
		antennas       int
		segments       int
		seed           int64
		primaryColor   string
		secondaryColor string
		trimColor      string
		tireColor      string
		redLightColor  string
		blueLightColor string
		asJSON         bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "vehicle `preset`: cruiser, suv, swat, pursuit, or spinner")
	fs.Float64Var(&length, "length", defaults.Length, "overall vehicle `length` in meters (0 uses preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "overall vehicle `width` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall vehicle `height` in meters (0 uses preset default)")
	fs.Float64Var(&wheelRadius, "wheel-radius", defaults.WheelRadius, "wheel or hover-pod `radius` in meters (0 uses preset default)")
	fs.BoolVar(&pushBar, "push-bar", defaults.PushBar, "add front steel push-bumper ram bar")
	fs.IntVar(&antennas, "antennas", defaults.Antennas, "number of trunk/roof whip `antennas` (0..6)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for wheels, pods, and lights (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle hardware variation")
	fs.StringVar(&primaryColor, "primary-color", defaults.PrimaryColor, "primary body paint `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&secondaryColor, "secondary-color", defaults.SecondaryColor, "contrasting door/roof panel `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "steel push-bar, rim, and hardware `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&tireColor, "tire-color", defaults.TireColor, "rubber tire and pad `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&redLightColor, "red-light-color", defaults.RedLightColor, "emissive red emergency light `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&blueLightColor, "blue-light-color", defaults.BlueLightColor, "emissive blue emergency light `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh policecar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh policecar needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "cruiser", "suv", "swat", "pursuit", "spinner":
		default:
			return clikit.Usagef("-preset must be cruiser, suv, swat, pursuit, or spinner, got %q", preset)
		}

		for _, dim := range []struct {
			name string
			val  float64
		}{
			{"-length", length},
			{"-width", width},
			{"-height", height},
			{"-wheel-radius", wheelRadius},
		} {
			if math.IsNaN(dim.val) || math.IsInf(dim.val, 0) || dim.val < 0 {
				return clikit.Usagef("%s must be finite and >= 0, got %v", dim.name, dim.val)
			}
		}
		if antennas < 0 || antennas > 6 {
			return clikit.Usagef("-antennas must be in [0, 6], got %d", antennas)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshpotion.MeshPolicecarOptions{
			Preset:         preset,
			Length:         length,
			Width:          width,
			Height:         height,
			WheelRadius:    wheelRadius,
			PushBar:        pushBar,
			Antennas:       antennas,
			Segments:       segments,
			Seed:           seed,
			PrimaryColor:   primaryColor,
			SecondaryColor: secondaryColor,
			TrimColor:      trimColor,
			TireColor:      tireColor,
			RedLightColor:  redLightColor,
			BlueLightColor: blueLightColor,
		}

		rep, err := authormeshpotion.WriteMeshPolicecarGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpcrResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshpolicecar"},
			MeshPolicecarReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.2fx%.2fx%.2f, wheel=%.2f, pushBar=%t, antennas=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.WheelRadius, rep.PushBar, rep.Antennas, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
