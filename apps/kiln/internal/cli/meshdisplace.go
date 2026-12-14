package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshdisplaceCommand = &command{
	name:    "meshdisplace",
	args:    "<input.glb>",
	summary: "Displace GLB mesh vertices from a PNG heightmap along welded normals or an axis",
	define:  mdspDefine,
}

type mdspResult struct {
	result
	author.MeshDisplaceReport
}

func mdspDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshDisplaceOptions()
	var (
		mapPath          string
		strength         float64
		midlevel         float64
		directionStr     string
		channelStr       string
		uvScale          float64
		wrap             bool
		pinBorders       bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.StringVar(&mapPath, "map", "", "heightmap PNG `file` (required)")
	fs.Float64Var(&strength, "strength", defaults.Strength, "signed displacement scale in `metres` (negative carves inward)")
	fs.Float64Var(&midlevel, "midlevel", defaults.Midlevel, "heightmap `value` in [0, 1] producing zero displacement")
	fs.StringVar(&directionStr, "direction", defaults.Direction, "displacement `direction`: normal, x, y, or z")
	fs.StringVar(&channelStr, "channel", defaults.Channel, "heightmap `channel`: luma, r, g, b, or a")
	fs.Float64Var(&uvScale, "uv-scale", defaults.UVScale, "UV tiling `scale` multiplier (> 0)")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "wrap UVs modulo 1.0 for seamless tiling (false clamps to [0, 1])")
	fs.BoolVar(&pinBorders, "pin-borders", defaults.PinBorders, "lock open boundary edges to zero displacement")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth vertex normals after displacement")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("meshdisplace takes one input GLB file, got %d arguments", len(args))
		}
		mapPath = strings.TrimSpace(mapPath)
		if mapPath == "" {
			return usagef("meshdisplace needs -map <heightmap.png>")
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshdisplace needs -o <output.glb>")
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) {
			return usagef("-strength must be finite, got %v", strength)
		}
		if math.IsNaN(midlevel) || math.IsInf(midlevel, 0) || midlevel < 0 || midlevel > 1 {
			return usagef("-midlevel must be in [0, 1], got %v", midlevel)
		}
		if math.IsNaN(uvScale) || math.IsInf(uvScale, 0) || uvScale <= 0 {
			return usagef("-uv-scale must be finite and > 0, got %v", uvScale)
		}

		dir, err := author.ParseMeshDisplaceDirection(directionStr)
		if err != nil {
			return usagef("-direction: %v", err)
		}
		ch, err := author.ParseMeshDisplaceChannel(channelStr)
		if err != nil {
			return usagef("-channel: %v", err)
		}

		opts := author.MeshDisplaceOptions{
			MapPath:          mapPath,
			Strength:         strength,
			Midlevel:         midlevel,
			Direction:        dir,
			Channel:          ch,
			UVScale:          uvScale,
			Wrap:             wrap,
			PinBorders:       pinBorders,
			RecomputeNormals: recomputeNormals,
		}

		rep, err := author.DisplaceMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mdspResult{
			result:             result{Version: jsonVersion, Command: "meshdisplace"},
			MeshDisplaceReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d prims, %d verts, %d pinned, dir=%s, ch=%s, strength=%.4g, midlevel=%.4g, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesProcessed, rep.VerticesPinned,
				rep.Direction, rep.Channel, rep.Strength, rep.Midlevel, rep.MaxDisplacement)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
