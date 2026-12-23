package meshfo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshforkliftCommand = &clikit.Command{
	Name:    "meshforklift",
	Summary: "Generate procedural industrial forklift GLBs (warehouse, reach, terrain, container, pallet)",
	Define:  mfrkDefine,
}

type mfrkResult struct {
	clikit.Result
	authormeshglobe.MeshForkliftReport
}

func mfrkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshForkliftOptions()
	var (
		outPath    string
		preset     string
		length     float64
		width      float64
		height     float64
		mastHeight float64
		forkHeight float64
		forkSpread float64
		tiltAngle  float64
		segments   int
		seed       int64
		paintColor string
		steelColor string
		tireColor  string
		seatColor  string
		lightColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "forklift `preset`: warehouse, reach, terrain, container, or pallet")
	fs.Float64Var(&length, "length", 0, "overall chassis `length` in meters (0 uses preset default)")
	fs.Float64Var(&width, "width", 0, "overall vehicle `width` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "overall cab/ROPS `height` in meters (0 uses preset default)")
	fs.Float64Var(&mastHeight, "mast-height", 0, "vertical lifting mast `height` in meters (0 uses preset default)")
	fs.Float64Var(&forkHeight, "fork-height", 0, "fork carriage `elevation` in meters (0 uses preset default)")
	fs.Float64Var(&forkSpread, "fork-spread", 0, "center-to-center fork `spacing` in meters (0 uses preset default)")
	fs.Float64Var(&tiltAngle, "tilt-angle", defaults.TiltAngle, "mast tilt `degrees` (-20..20, negative tilts back)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for tires and cylinders (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for hardware variation")
	fs.StringVar(&paintColor, "paint-color", "", "painted chassis/counterweight `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&steelColor, "steel-color", "", "forged steel mast/cage/forks `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&tireColor, "tire-color", "", "rubber tire `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&seatColor, "seat-color", "", "operator seat and grip `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", "", "emissive beacon and floodlight `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh forklift takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh forklift needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "warehouse", "reach", "terrain", "container", "pallet":
		default:
			return clikit.Usagef("-preset must be warehouse, reach, terrain, container, or pallet, got %q", preset)
		}

		checkNonNeg := func(name string, v float64) error {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return clikit.Usagef("%s must be finite and >= 0, got %v", name, v)
			}
			return nil
		}
		if err := checkNonNeg("-length", length); err != nil {
			return err
		}
		if err := checkNonNeg("-width", width); err != nil {
			return err
		}
		if err := checkNonNeg("-height", height); err != nil {
			return err
		}
		if err := checkNonNeg("-mast-height", mastHeight); err != nil {
			return err
		}
		if err := checkNonNeg("-fork-height", forkHeight); err != nil {
			return err
		}
		if err := checkNonNeg("-fork-spread", forkSpread); err != nil {
			return err
		}
		if math.IsNaN(tiltAngle) || math.IsInf(tiltAngle, 0) || tiltAngle < -20 || tiltAngle > 20 {
			return clikit.Usagef("-tilt-angle must be in [-20, 20], got %v", tiltAngle)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshglobe.MeshForkliftOptions{
			Preset:     preset,
			Length:     length,
			Width:      width,
			Height:     height,
			MastHeight: mastHeight,
			ForkHeight: forkHeight,
			ForkSpread: forkSpread,
			TiltAngle:  tiltAngle,
			Segments:   segments,
			Seed:       seed,
			PaintColor: paintColor,
			SteelColor: steelColor,
			TireColor:  tireColor,
			SeatColor:  seatColor,
			LightColor: lightColor,
		}

		rep, err := authormeshglobe.WriteMeshForkliftGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mfrkResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshforklift"},
			MeshForkliftReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, mast=%.2fm, forks=%.2fm, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.MastHeight, rep.ForkHeight, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
