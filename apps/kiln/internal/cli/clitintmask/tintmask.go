package clitintmask

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
)

var TintmaskCommand = &cliassemble2.Command{
	Name:    "tintmask",
	Args:    "<model>",
	Summary: "Bake channel-packed RGBA tint masks for runtime recolouring (team colours, dyes, customization) from material slots, named parts, vertex colour IDs or an ID map, with a greyscale tintable base, a palette preset file, Unity, Unreal and Godot material snippets and NSGo Game WGSL materials",
	Define:  defineTintmask,
}

type TintmaskResult struct {
	clicore.JSONResult
	Input     string                      `json:"input"`
	Source    string                      `json:"source"`
	Size      int                         `json:"size"`
	Margin    int                         `json:"margin"`
	Channels  []scenelighting.TintChannel `json:"channels,omitempty"`
	Presets   []tintPreset                `json:"presets,omitempty"`
	Covered   float64                     `json:"uvCoverage"`
	Overlap   int                         `json:"overlapTexels,omitempty"`
	Unmatched int                         `json:"unmatchedTexels,omitempty"`
	Clipped   float64                     `json:"clipped,omitempty"`
	MaxError  float64                     `json:"maxError"`
	Files     []string                    `json:"files,omitempty"`
	Preview   string                      `json:"preview,omitempty"`
}

// tintPreset is one named palette: a #rrggbb sRGB colour per channel in use, and the recoloured base colour -variants wrote for it.
type tintPreset struct {
	Name    string            `json:"name"`
	Colors  map[string]string `json:"colors"`
	Variant string            `json:"variant,omitempty"`
}

// tintPalette is the <model>.palette.json file: the textures, the channels with their regions and default colours, the presets and each engine's parameter names.
type TintPalette struct {
	Version    int                          `json:"version"`
	Model      string                       `json:"model"`
	Source     string                       `json:"source"`
	Mask       string                       `json:"mask"`
	Base       string                       `json:"base"`
	Channels   []scenelighting.TintChannel  `json:"channels"`
	Presets    []tintPreset                 `json:"presets"`
	Parameters map[string]map[string]string `json:"parameters"`
}

// tintPresetFlag is a repeatable -preset name=#rrggbb,...
type tintPresetFlag []string

func (p *tintPresetFlag) String() string { return strings.Join(*p, " ") }

func (p *tintPresetFlag) Set(s string) error {
	*p = append(*p, s)
	return nil
}

func defineTintmask(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		sourceStr string
		chans     [4]string
		none      string
		idMap     string
		tolerance float64
		size      int
		margin    int
		presets   tintPresetFlag
		variants  bool
		preview   string
		out       string
		asJSON    bool
	)
	fs.StringVar(&sourceStr, "source", string(scenelighting.TintSourceMaterial), "region `source`: "+strings.Join(scenelighting.TintSources(), ", ")+"; with no channel given, material and part fill r, g, b and a with the first four regions")
	for k, role := range scenelighting.TintChannelRoles {
		fs.StringVar(&chans[k], scenelighting.TintChannelNames[k], "", fmt.Sprintf("comma-separated %s-channel `regions`: material or node names (globs), or #rrggbb ID colours with -source vcolor or idmap", role))
	}
	fs.StringVar(&none, "none", "", "comma-separated #rrggbb ID `colours` that belong to no channel, such as an ID map's background, so borders towards them stay soft")
	fs.StringVar(&idMap, "id-map", "", "ID map `image` over the model's UVs (needs -source idmap); its anti-aliased borders stay soft in the masks")
	fs.Float64Var(&tolerance, "tolerance", scenelighting.DefaultTintTolerance, "how far an ID colour may sit from a listed colour, or the blend of two, in sRGB `units` over the RGB cube")
	fs.IntVar(&size, "size", 1024, "mask and base texture size `N` (power of two in 64..4096)")
	fs.IntVar(&margin, "margin", 4, "how many `texels` (0..64) the regions grow into the UV padding, so mips do not bleed across seams")
	fs.Var(&presets, "preset", "named `palette` name=#rrggbb,... giving the r, g, b and a colours in order (an empty entry keeps the default); repeatable")
	// NSGo Game's built-in PBR tint mask multiplies the base by the product of lerp(1, c_i, m_i) (pkg/render3d/tint_mask.go:18), while kiln's masks and engine snippets mix (1 - sum m_i) * base + sum m_i * c_i * base, which differ on soft borders, so the nsgo materials tint with a WGSL shader of their own: https://github.com/nsgo-dev/nsgo-game/issues/4100
	fs.BoolVar(&variants, "variants", false, "also write each palette's recoloured base colour, <model>_<preset>_basecolor.png, for materials without a tint mask such as NSGo Game's built-in PBR one")
	fs.StringVar(&preview, "preview", "", "optional PNG `file` showing the original model, then the tinted model with the default palette and each preset, side by side, rendered on the CPU")
	fs.StringVar(&out, "o", "", "output `directory` (default out/<model>-tint)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("tintmask takes one model file, got %d arguments", len(args))
		}
		source, err := scenelighting.ParseTintSource(sourceStr)
		if err != nil {
			return clicore.Usagef("-source: %v", err)
		}
		if !scenecore5.IsValidBakeSize(size) {
			return clicore.Usagef("-size must be a power of two between 64 and %d, got %d", scenecore3.MaxTextureSize, size)
		}
		if margin < 0 || margin > 64 {
			return clicore.Usagef("-margin must be between 0 and 64, got %d", margin)
		}
		if !(tolerance > 0) || tolerance > 2 {
			return clicore.Usagef("-tolerance must be in (0, 2], got %v", tolerance)
		}
		idSource := source == scenelighting.TintSourceVColor || source == scenelighting.TintSourceIDMap
		if (idMap != "") != (source == scenelighting.TintSourceIDMap) {
			return clicore.Usagef("-id-map and -source idmap go together")
		}
		if none != "" && !idSource {
			return clicore.Usagef("-none needs -source vcolor or idmap")
		}
		opts := scenelighting.TintMaskOptions{Source: source, Tolerance: tolerance, Size: size, Margin: margin, None: tintList(none)}
		for k := range chans {
			opts.Channels[k] = tintList(chans[k])
			if idSource {
				for _, c := range opts.Channels[k] {
					if _, err := sceneproctex.ParseHexColorRGB(c); err != nil {
						return clicore.Usagef("-%s: %v", scenelighting.TintChannelNames[k], err)
					}
				}
			}
		}
		for _, c := range opts.None {
			if _, err := sceneproctex.ParseHexColorRGB(c); err != nil {
				return clicore.Usagef("-none: %v", err)
			}
		}
		parsed, err := parseTintPresets(presets)
		if err != nil {
			return err
		}
		if idMap != "" {
			if opts.IDMap, err = climesh.DecodeImageFile(idMap); err != nil {
				return err
			}
		}

		inPath := args[0]
		sc, ds, stem, err := clibakemaps.LoadBakeInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc := TintmaskResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "tintmask", Diagnostics: ds}, Input: inPath, Source: string(source), Size: size, Margin: margin}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-tint")
		}
		stem = clicore.SanitizeFilePart(stem)

		res, err := scenelighting.BakeTintMasks(sc.Built, opts)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		doc.Diagnostics = append(doc.Diagnostics, res.Diagnostics...)
		doc.Channels = res.Channels
		doc.Covered = clispatial.Sig6(float64(res.Covered) / float64(size*size))
		doc.Overlap = res.Overlap
		doc.Unmatched = res.Unmatched
		doc.Clipped = clispatial.Sig6(res.Clipped)
		doc.MaxError = clispatial.Sig6(res.MaxError)
		for i := range doc.Channels {
			doc.Channels[i].Coverage = clispatial.Sig6(doc.Channels[i].Coverage)
			for c := range 3 {
				doc.Channels[i].DefaultLinear[c] = clispatial.Sig6(doc.Channels[i].DefaultLinear[c])
			}
		}

		// Palettes: the default, then each -preset over it.
		used := map[string]bool{}
		def := tintPreset{Name: "default", Colors: map[string]string{}}
		for _, c := range res.Channels {
			used[c.Channel] = true
			def.Colors[c.Channel] = c.Default
		}
		palettes := []tintPreset{def}
		for _, p := range parsed {
			full := tintPreset{Name: p.Name, Colors: map[string]string{}}
			for ch, col := range def.Colors {
				full.Colors[ch] = col
			}
			for ch, col := range p.Colors {
				if !used[ch] {
					return clicore.Usagef("-preset %s sets channel %s, which no region uses", p.Name, ch)
				}
				full.Colors[ch] = col
			}
			palettes = append(palettes, full)
		}

		write := func(name string, data []byte) error {
			p := filepath.Join(out, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(p, data); err != nil {
				return err
			}
			doc.Files = append(doc.Files, p)
			return nil
		}
		writePNG := func(name string, img image.Image) error {
			p := filepath.Join(out, name)
			if err := climesh.WritePNGFile(p, img); err != nil {
				return err
			}
			doc.Files = append(doc.Files, p)
			return nil
		}
		maskFile, baseFile := stem+"_tintmask.png", stem+"_tintbase.png"
		if err := writePNG(maskFile, res.Mask); err != nil {
			return err
		}
		if err := writePNG(baseFile, res.Base); err != nil {
			return err
		}
		recolored := make([]*image.NRGBA, len(palettes))
		for i := range palettes {
			if !variants && preview == "" {
				break
			}
			lin, err := tintLinearPalette(palettes[i])
			if err != nil {
				return err
			}
			recolored[i] = scenelighting.ApplyTintPalette(res.Base, res.Mask, lin)
			if variants {
				name := stem + "_" + clicore.SanitizeFilePart(palettes[i].Name) + "_basecolor.png"
				if err := writePNG(name, recolored[i]); err != nil {
					return err
				}
				palettes[i].Variant = name
			}
		}

		pal := TintPalette{Version: 1, Model: filepath.Base(inPath), Source: string(source), Mask: maskFile, Base: baseFile, Channels: doc.Channels, Presets: palettes, Parameters: tintParameters()}
		data, err := json.MarshalIndent(pal, "", "  ")
		if err != nil {
			return err
		}
		if err := write(stem+".palette.json", append(data, '\n')); err != nil {
			return err
		}
		engineFiles, err := tintEngineFiles(out, stem, maskFile, baseFile, palettes)
		if err != nil {
			return err
		}
		for _, f := range engineFiles {
			if err := write(f.name, []byte(f.text)); err != nil {
				return err
			}
		}
		doc.Presets = palettes

		if preview != "" {
			img, err := tintPreview(inPath, recolored)
			if err != nil {
				return err
			}
			if img != nil {
				if err := climesh.WritePNGFile(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d channels, %dx%d, max error %.4f)\n", filepath.Join(out, maskFile), len(res.Channels), size, size, res.MaxError)
			for _, c := range res.Channels {
				fmt.Fprintf(a.Stdout, "  %s %-9s %s  %s\n", c.Channel, c.Role, c.Default, strings.Join(c.Regions, ", "))
			}
			if doc.Preview != "" {
				fmt.Fprintln(a.Stdout, doc.Preview)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// tintList splits a comma-separated flag value, dropping blanks.
func tintList(s string) []string {
	var out []string
	for f := range strings.SplitSeq(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// parseTintPresets parses -preset name=#rrggbb,... values into channel colours.
func parseTintPresets(specs []string) ([]tintPreset, error) {
	var out []tintPreset
	for _, spec := range specs {
		name, cols, ok := strings.Cut(spec, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, clicore.Usagef("-preset %q must be name=#rrggbb,...", spec)
		}
		if name == "default" || slices.ContainsFunc(out, func(p tintPreset) bool { return p.Name == name }) {
			return nil, clicore.Usagef("-preset name %q is taken", name)
		}
		p := tintPreset{Name: name, Colors: map[string]string{}}
		fields := strings.Split(cols, ",")
		if len(fields) > 4 {
			return nil, clicore.Usagef("-preset %s gives %d colours, at most one per channel r, g, b, a", name, len(fields))
		}
		for k, f := range fields {
			if f = strings.TrimSpace(f); f == "" {
				continue
			}
			rgb, err := sceneproctex.ParseHexColorRGB(f)
			if err != nil {
				return nil, clicore.Usagef("-preset %s: %v", name, err)
			}
			p.Colors[scenelighting.TintChannelNames[k]] = fmt.Sprintf("#%02x%02x%02x", tintByte(rgb[0]), tintByte(rgb[1]), tintByte(rgb[2]))
		}
		if len(p.Colors) == 0 {
			return nil, clicore.Usagef("-preset %s gives no colour", name)
		}
		out = append(out, p)
	}
	return out, nil
}

func tintByte(v float64) uint8 { return uint8(v*255 + 0.5) }

// tintLinearPalette is a preset's colours in linear light, white for channels it leaves out.
func tintLinearPalette(p tintPreset) ([4][3]float64, error) {
	var lin [4][3]float64
	for k, ch := range scenelighting.TintChannelNames {
		lin[k] = [3]float64{1, 1, 1}
		if c, ok := p.Colors[ch]; ok {
			rgb, err := sceneproctex.ParseHexColorRGB(c)
			if err != nil {
				return lin, err
			}
			for i := range 3 {
				lin[k][i] = scenelighting.SRGBToLinear(rgb[i])
			}
		}
	}
	return lin, nil
}

// tintPreview renders the original model, then the model with each recoloured base colour, side by side.
func tintPreview(inPath string, recolored []*image.NRGBA) (*image.RGBA, error) {
	const cell = 320
	sheet := image.NewRGBA(image.Rect(0, 0, cell*(1+len(recolored)), cell))
	for i, img := range append([]*image.NRGBA{nil}, recolored...) {
		sc, _, _, err := clibakemaps.LoadBakeInput(inPath)
		if err != nil {
			return nil, err
		}
		if img != nil {
			// The maps it leaves out are those BakeTintMasks named for the same model.
			_ = scenelighting.ApplyTintTexture(sc.Built, img, "tint_preview")
		}
		wb, ok, _ := scenecore8.TargetBounds(sc.Built, "")
		if !ok {
			return nil, nil
		}
		cam := scenecore7.OrbitCamera(wb, 32, 22, 0, 38, 1.0)
		clibakemaps.SyncBuiltMeshIDs(sc.Built)
		climesh.SyncBuiltMaterialIDs(sc.Built)
		restore := scenecore8.ApplyStudioLighting(sc.Built)
		sess, err := renderanime.NewSession(sc.Built, rendercore.Options{W: cell, H: cell, MSAA: 4})
		if err != nil {
			restore()
			return nil, fmt.Errorf("preview session: %w", err)
		}
		frame, _, err := sess.Frame(cam)
		sess.Close()
		restore()
		if err != nil {
			return nil, fmt.Errorf("preview render: %w", err)
		}
		if frame == nil {
			return nil, errors.New("preview render drew nothing")
		}
		draw.Draw(sheet, image.Rect(i*cell, 0, (i+1)*cell, cell), frame, frame.Bounds().Min, draw.Src)
	}
	return sheet, nil
}
