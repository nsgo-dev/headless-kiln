package meshpi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshpivotCommand = &clikit.Command{
	Name:    "meshpivot",
	Args:    "<input.glb>",
	Summary: "Align a GLB mesh origin and ground pivot to a bounding-box preset, vertex centroid, or custom point",
	Define:  mpvtDefine,
}

type mpvtResult struct {
	clikit.Result
	authormeshpotion.MeshPivotReport
}

func mpvtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr string
		centroid  bool
		customX   float64
		customY   float64
		customZ   float64
		offsetX   float64
		offsetY   float64
		offsetZ   float64
		outPath   string
		asJSON    bool
	)

	fs.StringVar(&presetStr, "preset", string(authormeshpotion.MeshPivotBottomCenter), "pivot alignment `preset`: bottom-center, center, top-center, min-corner, max-corner, front-bottom, back-bottom or custom")
	fs.BoolVar(&centroid, "centroid", false, "use vertex centroid instead of bounding-box center when -preset is center")
	fs.Float64Var(&customX, "x", 0, "custom pivot X coordinate in `metres` when -preset is custom")
	fs.Float64Var(&customY, "y", 0, "custom pivot Y coordinate in `metres` when -preset is custom")
	fs.Float64Var(&customZ, "z", 0, "custom pivot Z coordinate in `metres` when -preset is custom")
	fs.Float64Var(&offsetX, "offset-x", 0, "fine X translation offset in `metres` added after the preset shift")
	fs.Float64Var(&offsetY, "offset-y", 0, "fine Y translation offset in `metres` added after the preset shift")
	fs.Float64Var(&offsetZ, "offset-z", 0, "fine Z translation offset in `metres` added after the preset shift")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshpivot takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshpivot needs -o <output.glb>")
		}
		preset, err := authormeshpotion.ParseMeshPivotPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		for _, fc := range []struct {
			name string
			val  float64
		}{
			{"-x", customX},
			{"-y", customY},
			{"-z", customZ},
			{"-offset-x", offsetX},
			{"-offset-y", offsetY},
			{"-offset-z", offsetZ},
		} {
			if math.IsNaN(fc.val) || math.IsInf(fc.val, 0) {
				return clikit.Usagef("%s must be finite, got %v", fc.name, fc.val)
			}
		}

		opts := authormeshpotion.DefaultMeshPivotOptions()
		opts.Preset = preset
		opts.Centroid = centroid
		opts.X = customX
		opts.Y = customY
		opts.Z = customZ
		opts.OffsetX = offsetX
		opts.OffsetY = offsetY
		opts.OffsetZ = offsetZ

		rep, err := authormeshpotion.AlignMeshPivotGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mpvtResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshpivot"},
			MeshPivotReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d verts, %d prims, preset=%s, delta=[%.4g %.4g %.4g])\n",
				rep.Output, rep.Vertices, rep.Primitives, rep.Preset,
				rep.Delta[0], rep.Delta[1], rep.Delta[2])
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
