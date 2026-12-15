package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshbulldozerCommand = &command{
	name:    "meshbulldozer",
	summary: "Generate procedural heavy bulldozer GLBs (crawler, mining, military, wheeled, wasteland)",
	define:  mbldDefine,
}

type mbldResult struct {
	result
	author.MeshBulldozerReport
}

func mbldDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath     string
		presetStr   string
		length      float64
		width       float64
		height      float64
		bladeWidth  float64
		bladeHeight float64
		bladeLift   float64
		ripper      bool
		segments    int
		seed        int64
		paintColor  string
		trackColor  string
		steelColor  string
		glassColor  string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&presetStr, "preset", author.DefaultMeshBulldozerPreset,
		fmt.Sprintf("bulldozer `preset`: %s", strings.Join(author.MeshBulldozerPresets(), ", ")))
	fs.Float64Var(&length, "length", 0, "chassis `length` in meters (0 uses preset default)")
	fs.Float64Var(&width, "width", 0, "chassis `width` in meters (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses preset default)")
	fs.Float64Var(&bladeWidth, "blade-width", 0, "front dozer blade `width` in meters (0 uses preset default)")
	fs.Float64Var(&bladeHeight, "blade-height", 0, "front dozer blade `height` in meters (0 uses preset default)")
	fs.Float64Var(&bladeLift, "blade-lift", 0, "front dozer blade vertical lift `offset` in meters (0..3)")
	fs.BoolVar(&ripper, "ripper", author.DefaultMeshBulldozerRipper, "attach rear hydraulic ripper assembly")
	fs.IntVar(&segments, "segments", author.DefaultMeshBulldozerSegments, "radial `segments` for rollers, cylinders, and tires (8..48)")
	fs.Int64Var(&seed, "seed", author.DefaultMeshBulldozerSeed, "deterministic RNG `seed`")
	fs.StringVar(&paintColor, "paint-color", "", "painted hull and cab `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&trackColor, "track-color", "", "tracks/tires `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&steelColor, "steel-color", "", "forged steel blade, push arms, and ripper `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", "", "tinted cab glass `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", "", "emissive work floodlights and amber beacon `#RRGGBB` color (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshbulldozer takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshbulldozer needs -o <output.glb>")
		}

		preset, err := author.ParseMeshBulldozerPreset(presetStr)
		if err != nil {
			return usagef("-preset: %v", err)
		}

		checkDim := func(name string, v float64) error {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return usagef("-%s must be finite and >= 0, got %v", name, v)
			}
			return nil
		}
		for _, pair := range []struct {
			name string
			val  float64
		}{
			{"length", length},
			{"width", width},
			{"height", height},
			{"blade-width", bladeWidth},
			{"blade-height", bladeHeight},
		} {
			if err := checkDim(pair.name, pair.val); err != nil {
				return err
			}
		}
		if math.IsNaN(bladeLift) || math.IsInf(bladeLift, 0) || bladeLift < 0 || bladeLift > 3.0 {
			return usagef("-blade-lift must be finite and in [0, 3], got %v", bladeLift)
		}
		if segments < 8 || segments > 48 {
			return usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := author.MeshBulldozerOptions{
			Preset:      preset,
			Length:      length,
			Width:       width,
			Height:      height,
			BladeWidth:  bladeWidth,
			BladeHeight: bladeHeight,
			BladeLift:   bladeLift,
			Ripper:      ripper,
			Segments:    segments,
			Seed:        seed,
			PaintColor:  paintColor,
			TrackColor:  trackColor,
			SteelColor:  steelColor,
			GlassColor:  glassColor,
			LightColor:  lightColor,
		}

		rep, err := author.WriteMeshBulldozerGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbldResult{
			result:              result{Version: jsonVersion, Command: "meshbulldozer"},
			MeshBulldozerReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (preset=%s, L=%.2fm, W=%.2fm, H=%.2fm, ripper=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.Ripper, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
