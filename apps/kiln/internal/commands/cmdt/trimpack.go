package cmdt

import (
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
)

// trimpackCommand synthesizes horizontally tileable procedural PBR trim-sheet texture packs and the sheet kiln trim map -sheet reads.
var TrimpackCommand = &clikit.Command{
	Name:    "trimpack",
	Summary: "Generate horizontally tileable procedural PBR trim-sheet maps, plain or weathered, with a trimsheet.json manifest and the trimsheet.trim.yaml sheet kiln trim map -sheet reads",
	Define:  defineTrimPack,
	Out:     clikit.OutMaps,
}

// trimpackSheet is the name of the kiln trim sheet trimpack writes beside its maps.
const trimpackSheet = "trimsheet.trim.yaml"

type trimpackResult struct {
	clikit.Result
	Style     mediatrimsheet.TrimStyle       `json:"style"`
	Size      int                            `json:"size"`
	Width     float64                        `json:"width"`
	Seed      int64                          `json:"seed"`
	BitDepth  int                            `json:"bitDepth"`
	Wear      *float64                       `json:"wear,omitempty"`
	DirectX   bool                           `json:"directx"`
	OutDir    string                         `json:"outDir"`
	Albedo    string                         `json:"albedo"`
	Normal    string                         `json:"normal"`
	ORM       string                         `json:"orm"`
	Roughness string                         `json:"roughness"`
	Metallic  string                         `json:"metallic"`
	AO        string                         `json:"ao"`
	Emissive  string                         `json:"emissive,omitempty"`
	Height    string                         `json:"height"`
	Manifest  string                         `json:"manifest"`
	Trim      string                         `json:"trim"`
	Strips    []mediatrimsheet.TrimStripInfo `json:"strips"`
}

func defineTrimPack(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		styleRaw       string
		out            string
		sz             int
		seed           int64
		worldWidth     float64
		normalStrength float64
		bitDepth       int
		wear           float64
		directX        bool
		asJSON         bool
	)

	fs.StringVar(&styleRaw, "style", string(mediatrimsheet.DefaultTrimPackStyle),
		fmt.Sprintf("trim-sheet preset `style`: %s, or the weathered %s", strings.Join(mediatrimsheet.TrimStyles(), ", "), strings.Join(mediatrimsheet.WeatheredTrimStyles(), ", ")))
	fs.StringVar(&out, "o", "", clikit.MapsUsage("albedo", "normal", "orm", "roughness", "metallic", "ao", "height")+", trimsheet.json and "+trimpackSheet+" among them (required)")
	fs.IntVar(&sz, "size", mediatrimsheet.DefaultTrimPackSize,
		fmt.Sprintf("square texture resolution in `pixels` (%d-%d; at most %d for a weathered style)", mediatrimsheet.MinTrimPackSize, mediatrimsheet.MaxTrimPackSize, mediatrimsheet.MaxWeatheredTrimSize))
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultTrimPackSeed, "deterministic integer `seed`")
	fs.Float64Var(&worldWidth, "width", mediatrimsheet.DefaultTrimPackWorldWidth, "world-space U=1 width in `meters` recorded in trimsheet.json and "+trimpackSheet+" for kiln trim (> 0)")
	fs.Float64Var(&normalStrength, "normal-strength", mediatrimsheet.DefaultTrimPackNormalStrength, "tangent-space normal slope `multiplier` (> 0); a weathered style defaults to its own")
	fs.IntVar(&bitDepth, "bit-depth", mediatrimsheet.DefaultTrimPackBitDepth, "height.png bit depth `N`: 8 or 16")
	fs.Float64Var(&wear, "wear", mediatrimsheet.DefaultTrimWear, "weathered styles: edge wear, grime and roughness variation `amount` (0..1)")
	fs.BoolVar(&directX, "directx", false, "flip the normal map's green channel for DirectX/Unreal (-Y up) instead of OpenGL (+Y up)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("trimpack takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex trimpack requires -o <folder or albedo.png>")
		}
		if math.IsNaN(worldWidth) || math.IsInf(worldWidth, 0) || worldWidth <= 0 {
			return clikit.Usagef("-width must be > 0, got %v", worldWidth)
		}
		if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength <= 0 {
			return clikit.Usagef("-normal-strength must be > 0, got %v", normalStrength)
		}
		if bitDepth != 8 && bitDepth != 16 {
			return clikit.Usagef("-bit-depth must be 8 or 16, got %d", bitDepth)
		}
		if math.IsNaN(wear) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		style, err := mediatrimsheet.ParseTrimStyle(styleRaw)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["wear"] && !style.Weathered() {
			return clikit.Usagef("-wear applies to the weathered styles %s only, not %s", strings.Join(mediatrimsheet.WeatheredTrimStyles(), ", "), style)
		}
		if style.Weathered() && sz > mediatrimsheet.MaxWeatheredTrimSize {
			return clikit.Usagef("-size must be at most %d for the weathered style %s, got %d", mediatrimsheet.MaxWeatheredTrimSize, style, sz)
		}
		opts := mediatrimsheet.TrimSheetOptions{
			Style:      style,
			Size:       sz,
			Seed:       seed,
			WorldWidth: worldWidth,
			BitDepth:   bitDepth,
			Wear:       wear,
			WearSet:    set["wear"],
			DirectX:    directX,
		}
		// A weathered style keeps its own slope unless asked for another.
		if !style.Weathered() || set["normal-strength"] {
			opts.NormalStrength = normalStrength
		}
		res, err := mediatrimsheet.GenerateTrimSheet(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		outDir := clikit.MapDir(out)
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}
		manifestPath, sheetPath := clikit.MapFile(out, "trimsheet.json"), clikit.MapFile(out, trimpackSheet)
		name := func(m string) string { return filepath.Base(clikit.MapPath(out, m)) }
		manifest := mediatrimsheet.TrimSheetManifest{
			Style:     res.Style,
			Size:      res.Size,
			Width:     res.WorldWidth,
			Seed:      res.Seed,
			BitDepth:  res.BitDepth,
			DirectX:   res.DirectX,
			Albedo:    name("albedo"),
			Normal:    name("normal"),
			ORM:       name("orm"),
			Roughness: name("roughness"),
			Metallic:  name("metallic"),
			AO:        name("ao"),
			Height:    name("height"),
			Trim:      filepath.Base(sheetPath),
			Strips:    res.Strips,
		}
		if res.Style.Weathered() {
			manifest.Wear = &res.Wear
		}
		maps := []struct {
			name string
			img  image.Image
		}{
			{manifest.Albedo, res.Albedo},
			{manifest.Normal, res.Normal},
			{manifest.ORM, res.ORM},
			{manifest.Roughness, res.Roughness},
			{manifest.Metallic, res.Metallic},
			{manifest.AO, res.AO},
			{manifest.Height, res.Height},
		}
		if res.Emissive != nil {
			manifest.Emissive = name("emissive")
			maps = append(maps, struct {
				name string
				img  image.Image
			}{manifest.Emissive, res.Emissive})
		}
		for _, m := range maps {
			if err := mediaexr.WritePNG(filepath.Join(outDir, m.name), m.img); err != nil {
				return err
			}
		}

		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(manifest); err != nil {
			return fmt.Errorf("encode trimsheet.json: %w", err)
		}
		if err := mediaexr.WriteFile(manifestPath, buf.Bytes()); err != nil {
			return err
		}
		sheet, err := yaml.Marshal(trimpackSpec(res))
		if err != nil {
			return fmt.Errorf("encode %s: %w", trimpackSheet, err)
		}
		if err := mediaexr.WriteFile(sheetPath, sheet); err != nil {
			return err
		}

		doc := trimpackResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "trimpack",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:     res.Style,
			Size:      res.Size,
			Width:     res.WorldWidth,
			Seed:      res.Seed,
			BitDepth:  res.BitDepth,
			Wear:      manifest.Wear,
			DirectX:   res.DirectX,
			OutDir:    outDir,
			Albedo:    filepath.Join(outDir, manifest.Albedo),
			Normal:    filepath.Join(outDir, manifest.Normal),
			ORM:       filepath.Join(outDir, manifest.ORM),
			Roughness: filepath.Join(outDir, manifest.Roughness),
			Metallic:  filepath.Join(outDir, manifest.Metallic),
			AO:        filepath.Join(outDir, manifest.AO),
			Height:    filepath.Join(outDir, manifest.Height),
			Manifest:  manifestPath,
			Trim:      sheetPath,
			Strips:    res.Strips,
		}
		if manifest.Emissive != "" {
			doc.Emissive = filepath.Join(outDir, manifest.Emissive)
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			names := make([]string, len(maps))
			for i, m := range maps {
				names[i] = m.name
			}
			fmt.Fprintf(w, "generated %s trim sheet (%dx%d px, %d strips, %d-bit height, seed=%d) -> %s (%s, %s, %s)\n",
				res.Style, res.Size, res.Size, len(res.Strips), res.BitDepth, res.Seed, outDir, strings.Join(names, ", "), filepath.Base(manifestPath), manifest.Trim)
		})
	}
}

// trimMatchRank orders the sheet's strips for kiln trim map, which gives each face the first strip whose matcher takes it: the face-direction matchers first, narrow faces before the remaining sides, and the default last so it only takes what no other strip does.
var trimMatchRank = map[string]int{"top": 0, "bottom": 1, "narrow": 2, "sides": 3, "default": 4}

// trimpackSpec returns the kiln trim sheet of res: its width and size, and each strip's UV band and matcher, ordered by trimMatchRank.
func trimpackSpec(res *mediatrimsheet.TrimSheetResult) scenevetclinic.TrimSheetSpec {
	spec := scenevetclinic.TrimSheetSpec{Width: res.WorldWidth, Size: res.Size}
	for _, s := range res.Strips {
		spec.Strips = append(spec.Strips, scenevetclinic.TrimStripSpec{Name: s.Name, U0: s.U0, V0: s.V0, U1: s.U1, V1: s.V1, TileU: s.TileU, Match: s.Match})
	}
	slices.SortStableFunc(spec.Strips, func(a, b scenevetclinic.TrimStripSpec) int {
		return cmp.Compare(trimMatchRank[a.Match], trimMatchRank[b.Match])
	})
	return spec
}
