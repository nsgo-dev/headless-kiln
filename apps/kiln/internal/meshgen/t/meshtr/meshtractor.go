package meshtr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtractorCommand = &clikit.Command{
	Name:    "meshtractor",
	Summary: "Generate procedural agricultural tractor GLBs (farm, vintage, articulated, tracked, loader, modern, open-station, prairie)",
	Define:  mtrctDefine,
}

type mtrctResult struct {
	clikit.Result
	authormeshuvcopy.MeshTractorReport
}

func mtrctDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTractorOptions()
	var (
		outPath          string
		preset           string
		length           float64
		width            float64
		height           float64
		rearWheelRadius  float64
		frontWheelRadius float64
		cab              bool
		loaderLift       float64
		segments         int
		seed             int64
		paintColor       string
		rimColor         string
		tireColor        string
		glassColor       string
		lightColor       string
		asJSON           bool
		farm             mtrcfFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "tractor `preset`: farm, vintage, articulated, tracked, or loader, or modern, open-station, or prairie for the modern glazed-cab row-crop tractor, 1950s open-station tractor and articulated dual-wheel prairie tractor, which take -steer and -lit and default to 2.55 x 4.60 x 3.10 m")
	fs.Float64Var(&length, "length", defaults.Length, "overall tractor `length` in meters (0 uses preset default)")
	fs.Float64Var(&width, "width", defaults.Width, "overall tractor `width` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", defaults.Height, "overall tractor `height` in meters (0 uses preset default)")
	fs.Float64Var(&rearWheelRadius, "rear-wheel-radius", defaults.RearWheelRadius, "rear tire or track pod `radius` in meters (0 uses preset default)")
	fs.Float64Var(&frontWheelRadius, "front-wheel-radius", defaults.FrontWheelRadius, "front tire or track pod `radius` in meters (0 uses preset default)")
	fs.BoolVar(&cab, "cab", defaults.Cab, "include enclosed glazed operator cab (false uses open ROPS station)")
	fs.Float64Var(&loaderLift, "loader-lift", defaults.LoaderLift, "front loader arm `lift` fraction in [0, 1] for loader preset")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial wheel and cylinder `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for tread and detail variation")
	fs.StringVar(&paintColor, "paint-color", defaults.PaintColor, "body paint `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&rimColor, "rim-color", defaults.RimColor, "wheel rim and grille `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&tireColor, "tire-color", defaults.TireColor, "rubber tire and chassis `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "cab glass tint `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive work light `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	farm.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh tractor takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tractor needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mtrcfStyles[preset]; ok {
			return mtrcfRun(a, set, mtrcfArgs{
				preset: preset, width: width, length: length, height: height, seed: seed, out: outPath, asJSON: asJSON, flags: farm,
			})
		}
		switch preset {
		case "farm", "vintage", "articulated", "tracked", "loader":
		default:
			return clikit.Usagef("-preset must be farm, vintage, articulated, tracked, loader, modern, open-station, or prairie, got %q", preset)
		}
		for _, name := range mtrcfOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -preset modern, open-station, or prairie only", name)
			}
		}

		for _, dim := range []struct {
			flag string
			val  float64
		}{
			{"-length", length},
			{"-width", width},
			{"-height", height},
			{"-rear-wheel-radius", rearWheelRadius},
			{"-front-wheel-radius", frontWheelRadius},
		} {
			if math.IsNaN(dim.val) || math.IsInf(dim.val, 0) || dim.val < 0 {
				return clikit.Usagef("%s must be finite and >= 0, got %v", dim.flag, dim.val)
			}
		}

		if math.IsNaN(loaderLift) || math.IsInf(loaderLift, 0) || loaderLift < 0 || loaderLift > 1 {
			return clikit.Usagef("-loader-lift must be in [0, 1], got %v", loaderLift)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshuvcopy.MeshTractorOptions{
			Preset:           preset,
			Length:           length,
			Width:            width,
			Height:           height,
			RearWheelRadius:  rearWheelRadius,
			FrontWheelRadius: frontWheelRadius,
			Cab:              cab,
			LoaderLift:       loaderLift,
			Segments:         segments,
			Seed:             seed,
			PaintColor:       paintColor,
			RimColor:         rimColor,
			TireColor:        tireColor,
			GlassColor:       glassColor,
			LightColor:       lightColor,
		}

		rep, err := authormeshuvcopy.WriteMeshTractorGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrctResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshtractor"},
			MeshTractorReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, length=%.2f, width=%.2f, height=%.2f, cab=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Cab, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
