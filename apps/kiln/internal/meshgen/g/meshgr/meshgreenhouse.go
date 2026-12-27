package meshgr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgreenhouseCommand = &clikit.Command{
	Name:    "meshgreenhouse",
	Summary: "Generate a procedural garden greenhouse, Victorian conservatory, geodesic biodome, hoop tunnel, or lean-to sunroom GLB",
	Define:  mgrhDefine,
}

type mgrhResult struct {
	clikit.Result
	authormeshhydrant.MeshGreenhouseReport
}

func mgrhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshGreenhouseOptions()
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		beds       bool
		frameColor string
		baseColor  string
		glassColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "greenhouse `style`: garden, victorian, biodome, hoop, or leanto; kiln gen kit greenhouse makes potting and growing props and a furnished conservatory, and kiln gen kit botanical makes a show garden with a gazebo, koi fountain and palms")
	fs.Float64Var(&width, "width", defaults.Width, "overall structure width along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall structure depth along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "overall structure height along Y in `metres` (> 0)")
	fs.BoolVar(&beds, "beds", defaults.Beds, "add interior raised wooden/concrete soil planter beds")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "optional frame/mullion sRGB `#RRGGBB` material colour override")
	fs.StringVar(&baseColor, "base-color", defaults.BaseColor, "optional brick/stone/alloy base sRGB `#RRGGBB` material colour override")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "optional glass/canopy sRGB `#RRGGBB` material colour override")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh greenhouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh greenhouse needs -o <output.glb>")
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := authormeshhydrant.MeshGreenhouseOptions{
			Style:      authormeshhydrant.MeshGreenhouseStyle(strings.TrimSpace(style)),
			Width:      width,
			Depth:      depth,
			Height:     height,
			Beds:       beds,
			FrameColor: frameColor,
			BaseColor:  baseColor,
			GlassColor: glassColor,
		}

		rep, err := authormeshhydrant.WriteMeshGreenhouseGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgrhResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshgreenhouse"},
			MeshGreenhouseReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s greenhouse, %.4gx%.4gx%.4gm, beds=%v, %d verts, %d tris, %d mats, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Beds,
				rep.Vertices, rep.Triangles, len(rep.Materials), rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
