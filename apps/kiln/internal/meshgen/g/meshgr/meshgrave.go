package meshgr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgraveCommand = &clikit.Command{
	Name:    "meshgrave",
	Summary: "Generate procedural Gothic cemetery tombstones, Celtic crosses, obelisks, sarcophagi and burial mounds as GLB",
	Define:  mgrvDefine,
}

type mgrvResult struct {
	clikit.Result
	authorcore.MeshGraveReport
}

func mgrvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshGraveOptions()
	var (
		outPath    string
		styleStr   string
		height     float64
		width      float64
		tilt       float64
		wear       float64
		mound      bool
		stoneColor string
		moundColor string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&styleStr, "style", defaults.Style,
		fmt.Sprintf("monument `style`: %s; kiln gen mesh obelisk is the full version of obelisk and kiln gen mesh sarcophagus of sarcophagus", strings.Join(authorcore.MeshGraveStyles(), ", ")))
	fs.Float64Var(&height, "height", defaults.Height, "total monument height in `meters`")
	fs.Float64Var(&width, "width", defaults.Width, "monument width in `meters`")
	fs.Float64Var(&tilt, "tilt", defaults.Tilt, "weathered lean angle in `degrees` (-25..25)")
	fs.Float64Var(&wear, "wear", defaults.Wear, "deterministic corner chipping and weathering intensity (0..1)")
	fs.BoolVar(&mound, "mound", defaults.Mound, "add an earthy burial mound and stone border curb submesh")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "carved stone sRGB `#RRGGBB` color")
	fs.StringVar(&moundColor, "mound-color", defaults.MoundColor, "burial mound sRGB `#RRGGBB` color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for chipping and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh grave takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh grave needs -o <output.glb>")
		}

		style, err := authorcore.ParseMeshGraveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be > 0 and finite, got %v", height)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be > 0 and finite, got %v", width)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < authorcore.MinMeshGraveTilt || tilt > authorcore.MaxMeshGraveTilt {
			return clikit.Usagef("-tilt must be in [%.0f, %.0f] degrees, got %v", authorcore.MinMeshGraveTilt, authorcore.MaxMeshGraveTilt, tilt)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be in [0, 1], got %v", wear)
		}
		if _, err := authorcore.ParseMeshGraveColor(stoneColor); err != nil {
			return clikit.Usagef("-stone-color: %v", err)
		}
		if _, err := authorcore.ParseMeshGraveColor(moundColor); err != nil {
			return clikit.Usagef("-mound-color: %v", err)
		}

		opts := authorcore.MeshGraveOptions{
			Style:      style,
			Height:     height,
			Width:      width,
			Tilt:       tilt,
			Wear:       wear,
			Mound:      mound,
			StoneColor: stoneColor,
			MoundColor: moundColor,
			Seed:       seed,
		}

		rep, err := authorcore.BuildMeshGraveGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrvResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshgrave"},
			MeshGraveReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %d verts, %d tris, %d submeshes, %d bytes)\n",
				rep.Output, rep.Style, rep.Vertices, rep.Triangles, rep.Submeshes, rep.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
