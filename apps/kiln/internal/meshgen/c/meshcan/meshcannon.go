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
	Summary: "Generate a procedural naval cannon, field artillery, siege mortar, fortress casemate gun, sci-fi plasma turret, howitzer, naval deck gun, coastal mortar, WWII anti-tank gun, Napoleonic field cannon, carronade, or siege gun GLB",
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
		size          mcnnSizeFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "artillery `style`: naval, field, mortar, fortress, or scifi; howitzer, deck-gun, or coastal-mortar for the towed split-trail howitzer, barbette naval deck cannon and coastal bombard mortar, which take -length as the overall length (default 5.8, > 0), -elev 0..65 (default 18), -width and -height; modern-howitzer or wwii for the modern towed 155 mm howitzer and WWII anti-tank gun, which take -length 2.5..16, -elev -5..70 (default 15), -width, -height and -material and no -ammo; or napoleonic, carronade, or siege-gun for the Napoleonic field cannon, naval carronade and fortress siege gun, which take -length as the overall length, -elev -5..25 (default 5), -width and -height; these eight styles default to seed 1 and reject the color flags (kiln gen mesh railgun -style siege makes the sci-fi railgun siege cannon); kiln gen mesh mortar is the full version of mortar")
	fs.Float64Var(&length, "length", defaults.Length, "barrel `length` in metres in [0.25, 20]")
	fs.Float64Var(&elevation, "elev", defaults.Elevation, "barrel pitch elevation `degrees` in [-10, 60] (mortar defaults to 45 when omitted)")
	fs.BoolVar(&ammo, "ammo", defaults.Ammo, "add a stacked pyramid of iron cannonballs (or plasma cells) beside the carriage")
	fs.StringVar(&barrelColor, "barrel-color", "", "optional barrel sRGB `#RRGGBB` material colour override")
	fs.StringVar(&carriageColor, "carriage-color", "", "optional carriage sRGB `#RRGGBB` material colour override")
	fs.StringVar(&accentColor, "accent-color", "", "optional accent/iron/coil sRGB `#RRGGBB` material colour override")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	size.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cannon takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cannon needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		merged := mcnnMergedArgs{style: styleNorm, length: length, elevation: elevation, ammo: ammo, seed: seed, out: outPath, asJSON: asJSON, size: size}
		if _, ok := martlStyles[styleNorm]; ok {
			return martlRun(a, set, merged)
		}
		if _, ok := mcnnfStyles[styleNorm]; ok {
			return mcnnfRun(a, set, merged)
		}
		if _, ok := martgStyles[styleNorm]; ok && styleNorm != "siege" {
			if err := mcnnRejectFlags(set, styleNorm, "ammo", "barrel-color", "carriage-color", "accent-color"); err != nil {
				return err
			}
			return RunArtilleryGun(a, ArtilleryGunArgs{
				Command: "meshcannon", Style: styleNorm, Set: set, LengthFlag: "length", ElevFlag: "elev",
				Width: size.width, Length: length, Height: size.height, Elev: elevation, Material: size.material, Seed: seed, Out: outPath, JSON: asJSON,
			})
		}
		switch authorcrowd.MeshCannonStyle(styleNorm) {
		case authorcrowd.MeshCannonNaval, authorcrowd.MeshCannonField, authorcrowd.MeshCannonMortar, authorcrowd.MeshCannonFortress, authorcrowd.MeshCannonSciFi:
		default:
			return clikit.Usagef("-style must be naval, field, mortar, fortress, scifi, howitzer, deck-gun, coastal-mortar, modern-howitzer, wwii, napoleonic, carronade, or siege-gun, got %q", style)
		}
		if err := mcnnRejectFlags(set, styleNorm, "width", "height", "material"); err != nil {
			return err
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.25 || length > 20.0 {
			return clikit.Usagef("-length must be finite and in [0.25, 20], got %v", length)
		}

		elevSet := set["elev"]
		if elevSet {
			if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < -10.0 || elevation > 60.0 {
				return clikit.Usagef("-elev must be finite and in [-10, 60], got %v", elevation)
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
