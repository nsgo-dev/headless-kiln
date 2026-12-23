package texmi

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

var TexmipCommand = &clikit.Command{
	Name:    "texmip",
	Summary: "Generate mipmap chains, preview strips and block-compressed KTX2 or DDS textures with sRGB-linear filtering, normal renormalization, and alpha-cutout preservation",
	Define:  tmipDefine,
}

type tmipResult struct {
	clikit.Result
	mediacore.TexMipReport
	// Manifest is the -manifest file holding the report.
	Manifest string `json:"manifest,omitempty"`
}

func tmipDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediacore.DefaultTexMipOptions()
	var (
		inPath      string
		outDir      string
		filter      string
		srgb        bool
		normalMap   bool
		alphaCutout float64
		wrap        bool
		minSize     int
		maxLevels   int
		prefix      string
		stripPath   string
		manifest    string
		ktx2Path    string
		ddsPath     string
		format      string
		role        string
		target      string
		roughNormal string
		channel     string
		smoothness  bool
		strength    float64
		asJSON      bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for generated mipmap PNG levels (required without -o or -dds)")
	fs.StringVar(&ktx2Path, "o", "", "output .ktx2 `file` holding the chain in -format, or without one as Basis Universal UASTC, which needs the full chain (default -min-size and -max-levels); sRGB when -srgb applies")
	fs.StringVar(&ddsPath, "dds", "", "output .dds `file` holding the chain in -format, a BC format; with a DX10 header for BC4, BC5, BC7 and sRGB")
	fs.StringVar(&format, "format", "", "block `format` of -o and -dds: "+strings.Join(mediacore.TexBlockFormats, ", ")+" (astc4 is astc4x4); BC4 and EAC R11 store red, BC5 and EAC RG11 red and green, and these four are linear only (default -role's format, else UASTC for -o)")
	fs.StringVar(&role, "role", "", "texture `role` choosing -format for -target and the filtering: color (BC7 or ASTC 4x4, sRGB), normal (BC5 or EAC RG11, -normal-map), mask (BC4 or EAC R11, red, linear) or data (BC7 or ASTC 4x4, linear); flags given explicitly win")
	fs.StringVar(&target, "target", "desktop", "`platform` of -role's format: desktop or mobile")
	fs.StringVar(&filter, "filter", defaults.Filter, "downsampling `filter`: box, bilinear, or lanczos")
	fs.BoolVar(&srgb, "srgb", defaults.SRGB, "convert RGB from sRGB to linear light before downsampling and back to sRGB (ignored with -normal-map)")
	fs.BoolVar(&normalMap, "normal-map", defaults.NormalMap, "treat input as tangent-space normal map and renormalize each mip pixel to unit length")
	fs.Float64Var(&alphaCutout, "alpha-cutout", defaults.AlphaCutout, "preserve alpha-test coverage fraction at this `threshold` in [0, 1] (0 disables)")
	fs.BoolVar(&wrap, "wrap", defaults.Wrap, "wrap coordinates toroidally at texture borders for tileable textures")
	fs.IntVar(&minSize, "min-size", defaults.MinSize, "stop once both width and height are <= `pixels` (>= 1)")
	fs.IntVar(&maxLevels, "max-levels", defaults.MaxLevels, "maximum number of mip `levels` to generate (0 = full chain)")
	fs.StringVar(&prefix, "prefix", defaults.Prefix, "filename `prefix` for output levels (<prefix>0.png, <prefix>1.png, ...)")
	fs.StringVar(&roughNormal, "roughness-from-normal", "", "tangent-space normal map `file` whose variance over each texel's footprint raises the roughness of every level after the first (Toksvig variance added to GGX alpha squared), so shiny normal-mapped surfaces stop shimmering at a distance; the input is filtered as linear data and its OpenGL or DirectX green convention gives the same result")
	fs.StringVar(&channel, "channel", "g", "`channel` holding roughness with -roughness-from-normal: r, g (glTF metallic-roughness and ORM), b or a")
	fs.BoolVar(&smoothness, "smoothness", false, "with -roughness-from-normal, the channel holds smoothness (1 - roughness), as Unity mask maps do")
	fs.Float64Var(&strength, "strength", 1, "with -roughness-from-normal, scale of the variance added to alpha squared (`k`, >= 0)")
	fs.StringVar(&stripPath, "strip", "", "optional output PNG `file` packing all mip levels side-by-side horizontally")
	fs.StringVar(&manifest, "manifest", "", "optional output JSON `file` holding the report: each level's size, file and alpha coverage, and the source, filter and outputs")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texmip takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texmip requires -in <image>")
		}
		if strings.TrimSpace(outDir) == "" && strings.TrimSpace(ktx2Path) == "" && strings.TrimSpace(ddsPath) == "" {
			return clikit.Usagef("texmip requires -out-dir <dir>, -o <file.ktx2> or -dds <file.dds>")
		}
		if ddsPath != "" && !strings.EqualFold(filepath.Ext(ddsPath), ".dds") {
			return clikit.Usagef("-dds writes a .dds file, got %q", ddsPath)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		format = strings.ToLower(strings.TrimSpace(format))
		if format == "astc4" {
			// astc4 is the name kiln texaudit and the perf budgets give ASTC 4x4.
			format = mediacore.TexFormatASTC4x4
		}
		if role = strings.ToLower(strings.TrimSpace(role)); role != "" {
			target = strings.ToLower(strings.TrimSpace(target))
			if target != "desktop" && target != "mobile" {
				return clikit.Usagef("-target must be desktop or mobile, got %q", target)
			}
			preset, presetSRGB, err := mediacore.TexCompressPreset(role, target == "mobile")
			if err != nil {
				return clikit.Usagef("-role must be color, normal, mask or data, got %q", role)
			}
			if format == "" {
				format = preset
			}
			if !set["srgb"] {
				srgb = presetSRGB
			}
			if !set["normal-map"] {
				normalMap = role == mediacore.TexRoleNormal
			}
		} else if set["target"] {
			return clikit.Usagef("-target picks the format of -role, which is not set")
		}
		if format != "" {
			if !slices.Contains(mediacore.TexBlockFormats, format) {
				return clikit.Usagef("-format must be one of %s, got %q", strings.Join(mediacore.TexBlockFormats, ", "), format)
			}
			if ktx2Path == "" && ddsPath == "" {
				return clikit.Usagef("-format %s needs -o <file.ktx2> or -dds <file.dds>", format)
			}
			if !mediacore.TexFormatHasSRGB(format) && !normalMap {
				if set["srgb"] && srgb {
					return clikit.Usagef("-format %s stores linear data only; drop -srgb", format)
				}
				srgb = false
			}
		}
		if ddsPath != "" {
			if format == "" {
				return clikit.Usagef("-dds needs -format or -role")
			}
			if !mediacore.TexFormatInDDS(format) {
				return clikit.Usagef("DDS holds the BC formats only, not %s; write it with -o <file.ktx2>", format)
			}
		}
		if ktx2Path != "" && !strings.EqualFold(filepath.Ext(ktx2Path), ".ktx2") {
			return clikit.Usagef("-o writes a .ktx2 mip chain, got %q; PNG levels go to -out-dir", ktx2Path)
		}
		ch := strings.Index("rgba", strings.ToLower(strings.TrimSpace(channel)))
		if len(strings.TrimSpace(channel)) != 1 || ch < 0 {
			return clikit.Usagef("-channel must be r, g, b or a, got %q", channel)
		}
		if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 {
			return clikit.Usagef("-strength must be a number >= 0, got %v", strength)
		}
		if roughNormal != "" && normalMap {
			return clikit.Usagef("-roughness-from-normal takes the roughness map as -in, not a normal map")
		}
		if roughNormal != "" && ch == 3 && alphaCutout > 0 {
			return clikit.Usagef("-alpha-cutout and -channel a both rewrite alpha")
		}

		cleanFilter := strings.ToLower(strings.TrimSpace(filter))
		switch cleanFilter {
		case "box", "bilinear", "lanczos":
		default:
			return clikit.Usagef("-filter must be box, bilinear, or lanczos, got %q", filter)
		}
		if math.IsNaN(alphaCutout) || math.IsInf(alphaCutout, 0) || alphaCutout < 0 || alphaCutout > 1 {
			return clikit.Usagef("-alpha-cutout must be between 0 and 1, got %v", alphaCutout)
		}
		if minSize < 1 {
			return clikit.Usagef("-min-size must be >= 1, got %d", minSize)
		}
		if maxLevels < 0 {
			return clikit.Usagef("-max-levels must be >= 0, got %d", maxLevels)
		}
		if prefix == "" || strings.ContainsAny(prefix, `/\`) {
			return clikit.Usagef("-prefix must be a non-empty filename prefix without path separators, got %q", prefix)
		}

		opts := mediacore.TexMipOptions{
			Filter:      cleanFilter,
			SRGB:        srgb,
			NormalMap:   normalMap,
			AlphaCutout: alphaCutout,
			Wrap:        wrap,
			MinSize:     minSize,
			MaxLevels:   maxLevels,
			Prefix:      prefix,
			StripPath:   stripPath,
			KTX2Path:    ktx2Path,
			DDSPath:     ddsPath,
			Format:      format,

			RoughnessFromNormal: roughNormal,
			Roughness:           mediacore.SpecularAAOptions{Channel: ch, Smoothness: smoothness, Strength: strength},
		}
		report, err := mediatexspecaa.TexMipFile(inPath, outDir, opts)
		if err != nil {
			return err
		}
		if manifest != "" {
			if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFileAtomic(manifest, func(w io.Writer) error {
				enc := json.NewEncoder(w)
				enc.SetIndent("", "  ")
				enc.SetEscapeHTML(false)
				return enc.Encode(report)
			}); err != nil {
				return err
			}
		}

		doc := tmipResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "texmip",
				Diagnostics: []diag.Diagnostic{},
			},
			TexMipReport: report,
			Manifest:     manifest,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			dest, extra := report.OutDir, ""
			if report.Strip != "" {
				extra = ", strip=" + report.Strip
			}
			if manifest != "" {
				extra += ", manifest=" + manifest
			}
			for _, o := range [][2]string{{"ktx2", report.KTX2}, {"dds", report.DDS}} {
				switch {
				case o[1] != "" && dest == "":
					dest = o[1]
				case o[1] != "":
					extra += ", " + o[0] + "=" + o[1]
				}
			}
			fmt.Fprintf(w, "generated %d mip levels from %dx%d (filter=%s, srgb=%t, normalMap=%t) -> %s%s\n",
				report.LevelCount, report.SrcWidth, report.SrcHeight, report.Filter, report.SRGB, report.NormalMap, dest, extra)
			if report.Format != "" {
				fmt.Fprintf(w, "%s PSNR (dB):", report.Format)
				for _, l := range report.Levels {
					fmt.Fprintf(w, " L%d", l.Level)
					for _, c := range []struct {
						name string
						v    *float64
					}{{"r", l.PSNR.R}, {"g", l.PSNR.G}, {"b", l.PSNR.B}, {"a", l.PSNR.A}} {
						if c.v != nil {
							fmt.Fprintf(w, " %s=%.2f", c.name, *c.v)
						}
					}
				}
				fmt.Fprintln(w)
			}
			if report.RoughnessFromNormal != "" {
				fmt.Fprintf(w, "roughness (%s) raised from %s:", report.RoughnessChannel, report.RoughnessFromNormal)
				for _, l := range report.Levels[1:] {
					fmt.Fprintf(w, " L%d +%.3f", l.Level, l.RoughnessRaise)
				}
				fmt.Fprintln(w)
			}
		})
	}
}
