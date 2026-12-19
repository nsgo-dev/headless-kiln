package cmdh

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var HeightmapCommand = &clikit.Command{
	Name:    "heightmap",
	Args:    "<height.png>",
	Summary: "Convert an 8-bit or 16-bit PNG heightmap into a 3D terrain or relief mesh with optional albedo texture, edge skirts or solid slab base",
	Define:  defineHeightmap,
}

type heightmapResult struct {
	clikit.Result
	Input string `json:"input"`
	File  string `json:"file"`
	Bytes int    `json:"bytes"`
	authorcrowd.HeightmapMeshReport
}

func defineHeightmap(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width      float64
		depth      float64
		height     float64
		resolution int
		smooth     int
		skirt      float64
		solidBase  float64
		albedoPath string
		invert     bool
		colorHex   string
		roughness  float64
		out        string
		asJSON     bool
	)

	fs.Float64Var(&width, "width", authorcrowd.DefaultHeightmapWidth,
		"terrain extent along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", authorcrowd.DefaultHeightmapDepth,
		"terrain extent along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", authorcrowd.DefaultHeightmapHeight,
		"peak elevation in `metres` for luminance 1.0 (> 0)")
	fs.IntVar(&resolution, "resolution", authorcrowd.DefaultHeightmapResolution,
		fmt.Sprintf("subdivided grid cells `N` per axis (clamped %d-%d)", authorcrowd.MinHeightmapResolution, authorcrowd.MaxHeightmapResolution))
	fs.IntVar(&smooth, "smooth", authorcrowd.DefaultHeightmapSmooth,
		fmt.Sprintf("Laplacian heightfield smoothing passes `N` before mesh emission (clamped %d-%d)", authorcrowd.MinHeightmapSmooth, authorcrowd.MaxHeightmapSmooth))
	fs.Float64Var(&skirt, "skirt", authorcrowd.DefaultHeightmapSkirt,
		"downward vertical border skirt depth in `metres` (>= 0; mutually exclusive with -solid-base)")
	fs.Float64Var(&solidBase, "solid-base", authorcrowd.DefaultHeightmapSolidBase,
		"watertight relief slab base depth below y = 0 in `metres` (>= 0; mutually exclusive with -skirt)")
	fs.StringVar(&albedoPath, "albedo", "",
		"optional albedo `.png` texture embedded as the glTF material's baseColorTexture")
	fs.BoolVar(&invert, "invert", false,
		"invert normalized height values (1 - h)")
	fs.StringVar(&colorHex, "color", "",
		fmt.Sprintf("optional sRGB hex fallback material colour `#RRGGBB` when -albedo is omitted (default %s)", authorcrowd.DefaultHeightmapColor))
	fs.Float64Var(&roughness, "roughness", authorcrowd.DefaultHeightmapRoughness,
		"PBR roughness factor `f` in [0, 1]")
	fs.StringVar(&out, "o", "",
		"output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("heightmap takes one PNG heightmap file, got %d arguments", len(args))
		}
		if out == "" {
			return clikit.Usagef("heightmap needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be > 0, got %v", height)
		}
		if math.IsNaN(skirt) || math.IsInf(skirt, 0) || skirt < 0 {
			return clikit.Usagef("-skirt must be >= 0, got %v", skirt)
		}
		if math.IsNaN(solidBase) || math.IsInf(solidBase, 0) || solidBase < 0 {
			return clikit.Usagef("-solid-base must be >= 0, got %v", solidBase)
		}
		if skirt > 0 && solidBase > 0 {
			return clikit.Usagef("-skirt and -solid-base are mutually exclusive")
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
			return clikit.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if colorHex != "" {
			if _, err := authorcrowd.ParseHeightmapColor(colorHex); err != nil {
				return clikit.Usagef("-color %q must be a 6-digit hex colour (#RRGGBB)", colorHex)
			}
		}

		inPath := args[0]
		built, rep, err := authorcrowd.GenerateHeightmapBuilt(authorcrowd.HeightmapMeshOptions{
			HeightmapPath: inPath,
			Width:         width,
			Depth:         depth,
			Height:        height,
			Resolution:    resolution,
			Smooth:        smooth,
			Skirt:         skirt,
			SolidBase:     solidBase,
			AlbedoPath:    albedoPath,
			Invert:        invert,
			Color:         colorHex,
			Roughness:     roughness,
			RoughnessSet:  true,
		})
		if err != nil {
			return err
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

		doc := heightmapResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "heightmap",
				Diagnostics: []diag.Diagnostic{},
			},
			Input:               inPath,
			File:                out,
			Bytes:               len(glbBytes),
			HeightmapMeshReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "heightmap %dx%d -> %dx%d grid (%.2fm x %.2fm, elev %.3f..%.3fm, %d verts, %d tris) -> %s (%d bytes)\n",
				rep.InputWidth, rep.InputHeight, rep.Resolution, rep.Resolution,
				rep.Width, rep.Depth, rep.MinElevation, rep.MaxElevation,
				rep.Vertices, rep.Triangles, out, len(glbBytes))
		})
	}
}
