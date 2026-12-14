package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshgraveCommand = &command{
	name:    "meshgrave",
	summary: "Generate procedural Gothic cemetery tombstones, Celtic crosses, obelisks, sarcophagi and burial mounds as GLB",
	define:  mgrvDefine,
}

type mgrvResult struct {
	result
	author.MeshGraveReport
}

func mgrvDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshGraveOptions()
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
		fmt.Sprintf("monument `style`: %s", strings.Join(author.MeshGraveStyles(), ", ")))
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
			return usagef("meshgrave takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshgrave needs -o <output.glb>")
		}

		style, err := author.ParseMeshGraveStyle(styleStr)
		if err != nil {
			return usagef("-style: %v", err)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be > 0 and finite, got %v", height)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return usagef("-width must be > 0 and finite, got %v", width)
		}
		if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < author.MinMeshGraveTilt || tilt > author.MaxMeshGraveTilt {
			return usagef("-tilt must be in [%.0f, %.0f] degrees, got %v", author.MinMeshGraveTilt, author.MaxMeshGraveTilt, tilt)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return usagef("-wear must be in [0, 1], got %v", wear)
		}
		if _, err := author.ParseMeshGraveColor(stoneColor); err != nil {
			return usagef("-stone-color: %v", err)
		}
		if _, err := author.ParseMeshGraveColor(moundColor); err != nil {
			return usagef("-mound-color: %v", err)
		}

		opts := author.MeshGraveOptions{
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

		rep, err := author.BuildMeshGraveGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrvResult{
			result:          result{Version: jsonVersion, Command: "meshgrave"},
			MeshGraveReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, %d verts, %d tris, %d submeshes, %d bytes)\n",
				rep.Output, rep.Style, rep.Vertices, rep.Triangles, rep.Submeshes, rep.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
