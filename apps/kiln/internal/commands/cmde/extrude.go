package cmde

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteextrude"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var ExtrudeCommand = &clikit.Command{
	Name:    "extrude",
	Summary: "Extrude and bevel 2D polygon contours, game-art emblem presets or sprites into 3D meshes",
	Define:  defineExtrude,
}

type extrudeResult struct {
	clikit.Result
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	*authorglb.Extrude2DReport
	Sprite *spriteextrude.Report `json:"sprite,omitempty"`
}

func defineExtrude(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		preset     string
		points     string
		depth      float64
		bevel      float64
		bevelSteps int
		scale      float64
		teeth      int
		axis       string
		ground     bool
		colorHex   string
		metallic   float64
		roughness  float64
		emissive   string
		out        string
		asJSON     bool
		imagePath  string
		style      string
		cutoff     float64
		pixelSize  float64
		size       float64
		pivot      string
		tolerance  float64
	)

	fs.StringVar(&preset, "preset", authorglb.DefaultExtrude2DPreset,
		fmt.Sprintf("built-in 2D emblem/prop `preset` (ignored when -points is set): %s", strings.Join(authorglb.Extrude2DPresets(), ", ")))
	fs.StringVar(&points, "points", "",
		"custom semicolon-separated closed 2D polygon `x,y` coordinates in metres (e.g. \"0,0;1,0;1,1;0,1\")")
	fs.Float64Var(&depth, "depth", authorglb.DefaultExtrude2DDepth,
		"extrusion thickness in `metres` (> 0); with -image, one pixel unless set")
	fs.Float64Var(&bevel, "bevel", authorglb.DefaultExtrude2DBevel,
		"front and back chamfer/bevel inset and height in `metres` (>= 0); with -image, smooth style only and 0 unless set")
	fs.IntVar(&bevelSteps, "bevel-steps", authorglb.DefaultExtrude2DBevelSteps,
		fmt.Sprintf("quarter-circle bevel profile steps `N` when -bevel > 0 (clamped %d-%d)", authorglb.MinExtrude2DBevelSteps, authorglb.MaxExtrude2DBevelSteps))
	fs.Float64Var(&scale, "scale", authorglb.DefaultExtrude2DScale,
		"uniform 2D contour scale factor `s` (> 0)")
	fs.IntVar(&teeth, "teeth", authorglb.DefaultExtrude2DTeeth,
		fmt.Sprintf("gear tooth count `N` for -preset gear (clamped %d-%d)", authorglb.MinExtrude2DTeeth, authorglb.MaxExtrude2DTeeth))
	fs.StringVar(&axis, "axis", authorglb.DefaultExtrude2DAxis,
		"extrusion `axis`: z (upright emblem) or y (flat floor tile/coin)")
	fs.BoolVar(&ground, "ground", true,
		"snap minimum Y coordinate to y = 0")
	fs.StringVar(&colorHex, "color", authorglb.DefaultExtrude2DColor,
		"sRGB hex material colour `#RRGGBB`; with -image, multiplies the sprite (white unless set)")
	fs.Float64Var(&metallic, "metallic", authorglb.DefaultExtrude2DMetallic,
		"PBR metallic factor `f` in [0, 1]; with -image, 0 unless set")
	fs.Float64Var(&roughness, "roughness", authorglb.DefaultExtrude2DRoughness,
		"PBR roughness factor `f` in [0, 1]; with -image, 0.8 unless set")
	fs.StringVar(&emissive, "emissive", "",
		"optional sRGB hex emissive colour `#RRGGBB`")
	fs.StringVar(&imagePath, "image", "",
		"extrude a sprite `image` (PNG) into a textured item mesh instead of a contour; -preset, -points, -teeth, -scale and -ground do not apply")
	fs.StringVar(&style, "style", spriteextrude.StylePixel,
		"with -image, `style`: pixel (a column per opaque pixel, merged) or smooth (the traced outline, optionally bevelled)")
	fs.Float64Var(&cutoff, "alpha-cutoff", spriteextrude.DefaultAlphaCutoff,
		"with -image, the alpha `f` in (0, 1] at or above which a pixel is solid, also the material's cutout")
	fs.Float64Var(&pixelSize, "pixel-size", spriteextrude.DefaultPixelSize,
		"with -image, the edge of one pixel in `metres`")
	fs.Float64Var(&size, "size", 0,
		"with -image, the image's longer side in `metres`, instead of -pixel-size")
	fs.StringVar(&pivot, "pivot", spriteextrude.PivotCenter,
		"with -image, the `pivot` placed on the origin: center or bottom of the opaque pixels, or x,y fractions of the image from its top left, y down")
	fs.Float64Var(&tolerance, "tolerance", spriteextrude.DefaultTolerance,
		"with -image -style smooth, the farthest in `pixels` the simplified outline may stray from the traced one")
	fs.StringVar(&out, "o", "",
		"output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("extrude takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("extrude needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be > 0, got %v", depth)
		}
		if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < 0 {
			return clikit.Usagef("-bevel must be >= 0, got %v", bevel)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be > 0, got %v", scale)
		}
		if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
			return clikit.Usagef("-metallic must be in [0, 1], got %v", metallic)
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
			return clikit.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if colorHex != "" {
			if _, err := authorglb.ParseExtrude2DColor(colorHex); err != nil {
				return clikit.Usagef("-color %q must be a 6-digit hex colour (#RRGGBB)", colorHex)
			}
		}
		if emissive != "" {
			if _, err := authorglb.ParseExtrude2DColor(emissive); err != nil {
				return clikit.Usagef("-emissive %q must be a 6-digit hex colour (#RRGGBB)", emissive)
			}
		}

		if imagePath != "" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			for _, name := range []string{"preset", "points", "teeth", "scale", "ground"} {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -image", name)
				}
			}
			return runExtrudeImage(a, extrudeImageArgs{
				path: imagePath, style: style, cutoff: cutoff, pixelSize: pixelSize, size: size, pivot: pivot,
				tolerance: tolerance, depth: depth, depthSet: set["depth"], bevel: bevel, bevelSet: set["bevel"], bevelSteps: bevelSteps,
				axis: axis, color: colorHex, colorSet: set["color"], metallic: metallic, metallicSet: set["metallic"],
				roughness: roughness, roughnessSet: set["roughness"], emissive: emissive, out: out, asJSON: asJSON,
			})
		}

		if err := clikit.OnlyWith(fs, false, "-image", "style", "alpha-cutoff", "pixel-size", "size", "pivot", "tolerance"); err != nil {
			return err
		}

		opts := authorglb.Extrude2DOptions{
			Preset:       preset,
			Points:       points,
			Depth:        depth,
			Bevel:        bevel,
			BevelSet:     true,
			BevelSteps:   bevelSteps,
			Scale:        scale,
			Teeth:        teeth,
			Axis:         axis,
			Ground:       ground,
			GroundSet:    true,
			Color:        colorHex,
			Metallic:     metallic,
			MetallicSet:  true,
			Roughness:    roughness,
			RoughnessSet: true,
			Emissive:     emissive,
		}

		built, rep, err := authorglb.GenerateExtrude2D(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := extrudeResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "extrude",
				Diagnostics: []diag.Diagnostic{},
			},
			File:            out,
			Bytes:           len(glbBytes),
			Extrude2DReport: &rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "extruded %s 2D contour (%d pts, depth %.3fm, bevel %.3fm/%d steps, axis %s, %d verts, %d tris) -> %s (%d bytes)\n",
				rep.Preset, rep.ContourPoints, rep.Depth, rep.Bevel, rep.BevelSteps, rep.Axis, rep.Vertices, rep.Triangles, out, len(glbBytes))
		})
	}
}
