package cliassemble3

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// texturePresets are the -preset values of kiln texture: those of the layer synthesizer, then the materials of mediasprite's library, which gen tex bake drew before it was merged into texture.
func texturePresets() []string {
	return slices.Concat(sceneproctex.ProcTexPresets(), mediasprite.PBRMaterials())
}

// libraryPreset is the library material name names, and whether there is one.
func libraryPreset(name string) (mediasprite.PBRMaterial, bool) {
	m, err := mediasprite.ParsePBRMaterial(name)
	return m, err == nil
}

// checkLibraryFlags rejects the flags the library's materials have no use for.
func checkLibraryFlags(set map[string]bool, m mediasprite.PBRMaterial) error {
	for _, f := range []string{"color", "wear-color", "grime-color", "roughness", "metallic", "edge-wear", "crevice-grime", "ao", "curvature", "normal", "basecolor", "palette"} {
		if set[f] {
			return clicore.Usagef("-%s does not apply to -preset %s, which takes -size, -scale, -bump, -wear and -seed", f, m)
		}
	}
	return nil
}

func parseLibrarySize(s string) (w, h int, err error) {
	ws, hs, wide := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	w, err1 := strconv.Atoi(ws)
	h, err2 := w, error(nil)
	if wide {
		h, err2 = strconv.Atoi(hs)
	}
	if err1 != nil || err2 != nil || min(w, h) < mediasprite.MinPBRSize || max(w, h) > mediasprite.MaxPBRSize {
		return 0, 0, fmt.Errorf("size must be N or WxH with sides from %d to %d for this preset, got %q", mediasprite.MinPBRSize, mediasprite.MaxPBRSize, s)
	}
	return w, h, nil
}

// bakeLibraryPreset draws the library material m at the size, scale, bump and seed of opts as the maps kiln texture writes.
func bakeLibraryPreset(m mediasprite.PBRMaterial, opts sceneassembly.ProcTexOptions, wear float64) (*sceneproctex.ProcTexResult, *climesh.TextureLibrary, error) {
	if opts.Scale != math.Trunc(opts.Scale) || opts.Scale < mediasprite.MinPBRScale || opts.Scale > mediasprite.MaxPBRScale {
		return nil, nil, fmt.Errorf("-scale must be a whole number from %d to %d for -preset %s, got %v", mediasprite.MinPBRScale, mediasprite.MaxPBRScale, m, opts.Scale)
	}
	if math.IsNaN(wear) || wear < 0 || wear > 1 {
		return nil, nil, fmt.Errorf("-wear must be in [0, 1], got %v", wear)
	}
	bump := mediasprite.DefaultPBRNormalStrength
	if opts.BumpStrength != nil {
		if bump = *opts.BumpStrength; bump == 0 {
			return nil, nil, fmt.Errorf("-bump must be above 0 for -preset %s", m)
		}
	}
	r, err := mediasprite.BakePBRMaterial(mediasprite.PBRBakeOptions{Material: m, Width: opts.Size, Height: opts.Height, Scale: int(opts.Scale), Wear: wear, NormalStrength: bump, Seed: opts.Seed})
	if err != nil {
		return nil, nil, err
	}
	b := r.Height.Bounds()
	height := image.NewGray16(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			height.SetGray16(x, y, color.Gray16{Y: uint16(r.Height.GrayAt(x, y).Y) * 257})
		}
	}
	return &sceneproctex.ProcTexResult{
		Preset: sceneproctex.ProcTexPreset(m), Name: string(m), Width: b.Dx(), Height: b.Dy(), Seed: opts.Seed,
		BaseColor: r.Albedo, Normal: r.Normal, ORM: r.ORM, HeightMap: height,
		MeanRoughness: r.Roughness.Mean, MeanMetallic: r.Metallic.Mean, MeanAO: r.AO.Mean,
	}, &climesh.TextureLibrary{
		Description: r.Description, Wear: r.Wear, NormalStrength: r.NormalStrength, TileabilityError: r.TileabilityError,
		AO: r.AO, Roughness: r.Roughness, Metallic: r.Metallic,
	}, nil
}

type texturePresetInfo struct {
	Name        string `json:"name"`
	Category    string `json:"category,omitempty"`
	Description string `json:"description,omitempty"`
}

type texturePresetList struct {
	clicore.JSONResult
	Presets []texturePresetInfo `json:"presets"`
}

// listTexturePresets writes the -preset values, with what the library says of its own.
func listTexturePresets(a *cliassemble2.App, set map[string]bool, args []string, asJSON bool) error {
	for f := range set {
		if f != "list" && f != "json" {
			return clicore.Usagef("-%s does not apply to -list", f)
		}
	}
	if len(args) != 0 {
		return clicore.Usagef("texture -list takes no file, got %q", args)
	}
	doc := texturePresetList{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texture", Diagnostics: []diag.Diagnostic{}}}
	for _, p := range sceneproctex.ProcTexPresets() {
		doc.Presets = append(doc.Presets, texturePresetInfo{Name: p})
	}
	for _, m := range mediasprite.PBRMaterialCatalog() {
		doc.Presets = append(doc.Presets, texturePresetInfo{string(m.Name), m.Category, m.Description})
	}
	return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, p := range doc.Presets {
			if p.Description == "" {
				fmt.Fprintln(tw, p.Name)
			} else {
				fmt.Fprintf(tw, "%s\t[%s]\t%s\n", p.Name, p.Category, p.Description)
			}
		}
		_ = tw.Flush()
	})
}
