package meshpo

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpotteryCommand = &clikit.Command{
	Name:    "meshpottery",
	Summary: "Generate a procedural RPG clay pot, Greek amphora, dungeon urn, ceramic vase, or terracotta planter GLB mesh",
	Define:  mpotDefine,
}

type mpotResult struct {
	clikit.Result
	authorcore.MeshPotteryReport
}

func mpotDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshPotteryOptions()
	var (
		styleStr  string
		height    float64
		radius    float64
		segments  int
		handles   bool
		lid       bool
		bodyColor string
		trimColor string
		seed      int64
		outPath   string
		asJSON    bool
	)

	fs.StringVar(&styleStr, "style", defaults.Style,
		fmt.Sprintf("vessel silhouette `style`: %s", strings.Join(authorcore.MeshPotteryStyles(), ", ")))
	fs.Float64Var(&height, "height", defaults.Height,
		"overall vessel body height in `meters` (> 0)")
	fs.Float64Var(&radius, "radius", defaults.Radius,
		"maximum belly radius in `meters` (> 0)")
	fs.IntVar(&segments, "segments", defaults.Segments,
		"radial lathe segments `N` (6..128)")
	fs.BoolVar(&handles, "handles", defaults.Handles,
		"add curved twin side loop handles (defaults to true for amphora and urn, false for others)")
	fs.BoolVar(&lid, "lid", defaults.Lid,
		"add a fitted domed knobbed lid atop the vessel rim")
	fs.StringVar(&bodyColor, "body-color", defaults.BodyColor,
		"main clay/ceramic body PBR hex `color` (#RRGGBB)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor,
		"decorative collar/glaze band PBR hex `color` (#RRGGBB)")
	fs.Int64Var(&seed, "seed", defaults.Seed,
		"deterministic `seed` for subtle handmade ceramic profile variation (0 for canonical)")
	fs.StringVar(&outPath, "o", "",
		"output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh pottery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pottery needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}
		style, err := authorcore.ParseMeshPotteryStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if segments < 6 || segments > 128 {
			return clikit.Usagef("-segments must be in [6, 128], got %d", segments)
		}
		if _, err := authorcore.ParseMeshPotteryColor(bodyColor); err != nil {
			return clikit.Usagef("-body-color: %v", err)
		}
		if _, err := authorcore.ParseMeshPotteryColor(trimColor); err != nil {
			return clikit.Usagef("-trim-color: %v", err)
		}

		setFlags := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		opts := authorcore.MeshPotteryOptions{
			Style:           style,
			Height:          height,
			Radius:          radius,
			Segments:        segments,
			Handles:         handles,
			HandlesExplicit: setFlags["handles"],
			Lid:             lid,
			BodyColor:       bodyColor,
			TrimColor:       trimColor,
			Seed:            seed,
		}

		rep, err := authorcore.MeshPotteryGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpotResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshpottery"},
			MeshPotteryReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, h=%.4g, r=%.4g, segs=%d, handles=%t, lid=%t, %d mats, %d verts, %d tris)\n",
				rep.Output, rep.Style, rep.Height, rep.Radius, rep.Segments,
				rep.Handles, rep.Lid, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
