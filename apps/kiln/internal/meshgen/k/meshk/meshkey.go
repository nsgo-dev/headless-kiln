package meshk

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshkeyCommand = &clikit.Command{
	Name:    "meshkey",
	Summary: "Generate procedural quest-item keys (skeleton, ornate, modern, arcane, keycard) with seeded bit teeth, PBR metals, and optional emissive gems",
	Define:  mkeyDefine,
}

type mkeyResult struct {
	clikit.Result
	authormeshbook.MeshKeyReport
}

func mkeyDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshKeyOptions()
	var (
		style       string
		length      float64
		teeth       int
		gem         bool
		metalColor  string
		accentColor string
		seed        int64
		outPath     string
		asJSON      bool
	)

	fs.StringVar(&style, "style", defaults.Style, "key `style`: skeleton, ornate, modern, arcane, or keycard")
	fs.Float64Var(&length, "length", defaults.Length, "overall key `length` in metres (> 0)")
	fs.IntVar(&teeth, "teeth", defaults.Teeth, "number of bit notches or cuts `N` (2-6)")
	fs.BoolVar(&gem, "gem", defaults.Gem, "add a faceted glowing gem or status accent in the key bow (enabled by default for ornate and arcane)")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "primary metal sRGB `#RRGGBB` base color (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent gem or stripe sRGB `#RRGGBB` color (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for bit tooth profile variation")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh key takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh key needs -o <output.glb>")
		}

		gemSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "gem" {
				gemSet = true
			}
		})

		opts := authormeshbook.MeshKeyOptions{
			Style:       style,
			Length:      length,
			Teeth:       teeth,
			Gem:         gem,
			GemSet:      gemSet,
			MetalColor:  metalColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authormeshbook.WriteMeshKeyGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh key:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mkeyResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshkey"},
			MeshKeyReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.3gm, teeth=%d, gem=%t, seed=%d, %d verts, %d tris, %d submeshes)\n",
				rep.Output, rep.Style, rep.Length, rep.Teeth, rep.Gem, rep.Seed,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
