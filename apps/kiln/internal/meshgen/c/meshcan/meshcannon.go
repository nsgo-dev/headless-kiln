package meshcan

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcannonCommand = &clikit.Command{
	Name:    "meshcannon",
	Summary: "Generate a procedural naval cannon, field artillery, siege mortar, fortress casemate gun, or sci-fi plasma turret GLB",
	Define:  mcnnDefine,
}

type mcnnResult struct {
	clikit.Result
	authorcrowd.MeshCannonReport
}

func mcnnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshCannonOptions()
	var (
		outPath       string
		style         string
		length        float64
		elevation     float64
		ammo          bool
		barrelColor   string
		carriageColor string
		accentColor   string
		seed          int64
		asJSON        bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "artillery `style`: naval, field, mortar, fortress, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "barrel `length` in metres in [0.25, 20]")
	fs.Float64Var(&elevation, "elevation", defaults.Elevation, "barrel pitch elevation `degrees` in [-10, 60] (mortar defaults to 45 when omitted)")
	fs.BoolVar(&ammo, "ammo", defaults.Ammo, "add a stacked pyramid of iron cannonballs (or plasma cells) beside the carriage")
	fs.StringVar(&barrelColor, "barrel-color", "", "optional barrel sRGB `#RRGGBB` material colour override")
	fs.StringVar(&carriageColor, "carriage-color", "", "optional carriage sRGB `#RRGGBB` material colour override")
	fs.StringVar(&accentColor, "accent-color", "", "optional accent/iron/coil sRGB `#RRGGBB` material colour override")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cannon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cannon needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch authorcrowd.MeshCannonStyle(styleNorm) {
		case authorcrowd.MeshCannonNaval, authorcrowd.MeshCannonField, authorcrowd.MeshCannonMortar, authorcrowd.MeshCannonFortress, authorcrowd.MeshCannonSciFi:
		default:
			return clikit.Usagef("-style must be naval, field, mortar, fortress, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.25 || length > 20.0 {
			return clikit.Usagef("-length must be finite and in [0.25, 20], got %v", length)
		}

		elevSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "elevation" {
				elevSet = true
			}
		})
		if elevSet {
			if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < -10.0 || elevation > 60.0 {
				return clikit.Usagef("-elevation must be finite and in [-10, 60], got %v", elevation)
			}
		}

		opts := authorcrowd.MeshCannonOptions{
			Style:         authorcrowd.MeshCannonStyle(styleNorm),
			Length:        length,
			HasElevation:  elevSet,
			Ammo:          ammo,
			BarrelColor:   strings.TrimSpace(barrelColor),
			CarriageColor: strings.TrimSpace(carriageColor),
			AccentColor:   strings.TrimSpace(accentColor),
			Seed:          seed,
		}
		if elevSet {
			opts.Elevation = elevation
		}

		rep, err := authorcrowd.WriteMeshCannonGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcnnResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshcannon"},
			MeshCannonReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s cannon, len=%.4gm, elev=%.4gdeg, ammo=%t, %d verts, %d tris, %d mats, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Length, rep.Elevation, rep.Ammo,
				rep.Vertices, rep.Triangles, len(rep.Materials), rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
