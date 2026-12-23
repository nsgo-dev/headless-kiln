package meshbar

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbarrelCommand = &clikit.Command{
	Name:    "meshbarrel",
	Summary: "Generate procedural wooden barrels, oil drums, explosive barrels, kegs, and sci-fi canisters",
	Define:  mbrlDefine,
}

type mbrlResult struct {
	clikit.Result
	authormeshbathtub.MeshBarrelReport
}

func mbrlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshBarrelOptions()
	var (
		outPath   string
		style     string
		height    float64
		radius    float64
		bulge     float64
		hoops     int
		segments  int
		openTop   bool
		bodyColor string
		hoopColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "barrel `style`: wooden, oildrum, explosive, keg, or scifi")
	fs.Float64Var(&height, "height", defaults.Height, "overall barrel `height` in meters (> 0)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "base `radius` in meters (> 0)")
	fs.Float64Var(&bulge, "bulge", defaults.Bulge, "belly `bulge` factor 0..0.4 (-1 uses style default: 0.15 for wooden/keg, 0.0 for oildrum/explosive/scifi)")
	fs.IntVar(&hoops, "hoops", defaults.Hoops, "number of metal `hoops` or ribs (0..12)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` (6..128)")
	fs.BoolVar(&openTop, "open-top", defaults.OpenTop, "remove top lid and carve a hollow interior cavity")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor, "body material base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&hoopColor, "hoop-color", defaults.HoopColor, "hoop/rim material base `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for stave/dent variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh barrel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh barrel needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "wooden", "oildrum", "explosive", "keg", "scifi":
		default:
			return clikit.Usagef("-style must be wooden, oildrum, explosive, keg, or scifi, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}

		bulgeSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "bulge" {
				bulgeSet = true
			}
		})
		if math.IsNaN(bulge) || math.IsInf(bulge, 0) {
			return clikit.Usagef("-bulge must be finite, got %v", bulge)
		}
		if bulgeSet && (bulge < 0 || bulge > 0.4) {
			return clikit.Usagef("-bulge must be in [0, 0.4], got %v", bulge)
		}

		if hoops < 0 || hoops > 12 {
			return clikit.Usagef("-hoops must be in [0, 12], got %d", hoops)
		}
		if segments < 6 || segments > 128 {
			return clikit.Usagef("-segments must be in [6, 128], got %d", segments)
		}

		opts := authormeshbathtub.MeshBarrelOptions{
			Style:     style,
			Height:    height,
			Radius:    radius,
			Bulge:     bulge,
			Hoops:     hoops,
			Segments:  segments,
			OpenTop:   openTop,
			BodyColor: bodyColor,
			HoopColor: hoopColor,
			Seed:      seed,
		}

		rep, err := authormeshbathtub.WriteMeshBarrelGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrlResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshbarrel"},
			MeshBarrelReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, radius=%.2fm, bulge=%.2f, hoops=%d, openTop=%v, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Radius, rep.Bulge, rep.Hoops, rep.OpenTop, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
