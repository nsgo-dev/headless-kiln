package clirestored

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

var SwatchCommand = &cliassemble2.Command{
	Name:    "swatch",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Bake a multi-material GLB into a single-draw-call color-palette atlas with remapped swatch UVs, each material reduced to one flat color; to keep textures use kiln atlas",
	Define:  defineSwatch,
}

type SwatchResult struct {
	clicore.JSONResult
	Input      string `json:"input"`
	File       string `json:"file,omitempty"`
	PaletteOut string `json:"paletteOut,omitempty"`
	Bytes      int    `json:"bytes,omitempty"`
	authorsolidify.PBRSwatchReport
}

func defineSwatch(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		cellSize   int
		packPBR    bool
		paletteOut string
		out        string
		asJSON     bool
	)

	fs.IntVar(&cellSize, "cell-size", authorsolidify.DefaultPBRSwatchCellSize, "width and height in `pixels` of each swatch cell in the baked palette (>= 1)")
	fs.BoolVar(&packPBR, "pack-pbr", true, "bake a metallicRoughness palette texture (G=roughness, B=metallic) alongside baseColor")
	fs.StringVar(&paletteOut, "palette-out", "", "optional output PNG `file` for the baked baseColor color-palette texture")
	fs.StringVar(&out, "o", "", "output single-draw-call GLB `file` (required, must end with .glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("swatch takes one input GLB file, got %d arguments", len(args))
		}
		inPath := args[0]

		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("swatch requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if cellSize < 1 {
			return clicore.Usagef("-cell-size must be >= 1, got %d", cellSize)
		}
		if strings.TrimSpace(paletteOut) != "" && !strings.EqualFold(filepath.Ext(paletteOut), ".png") {
			return clicore.Usagef("-palette-out %q must end with .png", paletteOut)
		}

		doc := SwatchResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "swatch"},
			Input:      inPath,
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		doc.Diagnostics = append(doc.Diagnostics, scenefbx.ModelRig(sc.Built).Dropped(inPath, "swatch", "kiln atlas packs the materials and keeps skins and clips")...)
		doc.Diagnostics = append(doc.Diagnostics, clibakemaps.HiddenDropped(sc, inPath, "swatch")...)
		opts := authorsolidify.PBRSwatchOptions{
			CellSize: cellSize,
			PackPBR:  packPBR,
		}
		baked, palettePNG, rep, err := authorsolidify.BakePBRSwatchBuilt(sc.Built, opts)
		if err != nil {
			return err
		}

		for _, f := range rep.Flattened {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeSwatchTextureFlattened, Stage: diag.StageMesh, File: inPath,
				Message: fmt.Sprintf("material %q loses its %s: a swatch holds one flat color, metalness, roughness and glow, the averages of the textures", f.Material, strings.Join(f.Textures, ", ")),
				Fix:     "use kiln atlas, which packs the textures into one atlas",
			})
		}

		outBytes, _, err := sceneexportglb.ExportGLB(baked, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}

		if strings.TrimSpace(paletteOut) != "" {
			if err := os.MkdirAll(filepath.Dir(paletteOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(paletteOut, palettePNG); err != nil {
				return err
			}
			doc.PaletteOut = paletteOut
		}

		doc.File = out
		doc.Bytes = len(outBytes)
		doc.PBRSwatchReport = rep

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (mats %d->%d, prims %d->%d, swatches=%d, tex=%dx%d, mr=%t, emissive=%t, verts=%d tris=%d, %d bytes)\n",
				out,
				rep.MaterialsBefore, rep.MaterialsAfter,
				rep.PrimitivesBefore, rep.PrimitivesAfter,
				rep.SwatchCount,
				rep.TextureWidth, rep.TextureHeight,
				rep.HasMetallicRoughnessMap, rep.HasEmissiveMap,
				rep.Vertices, rep.Triangles,
				len(outBytes),
			)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
