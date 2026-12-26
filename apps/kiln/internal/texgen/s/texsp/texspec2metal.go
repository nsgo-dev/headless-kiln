package texsp

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
)

var Texspec2metalCommand = &clikit.Command{
	Name:    "texspec2metal",
	Args:    "-diffuse <diffuse.png> -specular <specular.png>",
	Summary: "Convert PBR Specular/Glossiness textures into glTF 2.0 Metallic/Roughness maps",
	Define:  ts2mDefine,
}

type ts2mResult struct {
	clikit.Result
	mediatexthatch.TexSpec2MetalReport
}

func ts2mDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexthatch.DefaultTexSpec2MetalOptions()
	var (
		diffPath           string
		specPath           string
		glossPath          string
		outDir             string
		prefix             string
		f0                 float64
		glossFromSpecAlpha bool
		defaultGloss       float64
		packORM            bool
		asJSON             bool
	)

	fs.StringVar(&diffPath, "diffuse", "", "input diffuse (albedo) PNG or JPEG `file` (required)")
	fs.StringVar(&specPath, "specular", "", "input specular RGB (and optional gloss alpha) PNG or JPEG `file` (required)")
	fs.StringVar(&glossPath, "gloss", "", "optional separate glossiness grayscale PNG or JPEG `file` (overrides specular alpha)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for generated Metallic/Roughness PNG files (required)")
	fs.StringVar(&prefix, "prefix", "", "output filename `prefix` (defaults to diffuse filename stem)")
	fs.Float64Var(&f0, "f0", defaults.DielectricF0, "dielectric linear F0 reflectance in (0, 1)")
	fs.BoolVar(&glossFromSpecAlpha, "gloss-from-spec-alpha", defaults.GlossFromSpecAlpha, "read glossiness from specular alpha channel when -gloss is omitted")
	fs.Float64Var(&defaultGloss, "default-gloss", defaults.DefaultGloss, "fallback glossiness in [0, 1] when neither -gloss nor specular alpha is used")
	fs.BoolVar(&packORM, "pack-orm", defaults.PackORM, "also write a glTF 2.0 packed ORM PNG (R=255 AO, G=roughness, B=metallic)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texspec2metal takes flags only, got unexpected positional argument %q", args[0])
		}
		if strings.TrimSpace(diffPath) == "" {
			return clikit.Usagef("texspec2metal requires -diffuse <file>")
		}
		if strings.TrimSpace(specPath) == "" {
			return clikit.Usagef("texspec2metal requires -specular <file>")
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("texspec2metal requires -out-dir <dir>")
		}
		if math.IsNaN(f0) || math.IsInf(f0, 0) || f0 <= 0 || f0 >= 1 {
			return clikit.Usagef("-f0 must be in (0, 1), got %v", f0)
		}
		if math.IsNaN(defaultGloss) || math.IsInf(defaultGloss, 0) || defaultGloss < 0 || defaultGloss > 1 {
			return clikit.Usagef("-default-gloss must be in [0, 1], got %v", defaultGloss)
		}
		if strings.ContainsAny(prefix, `/\`) || strings.Contains(prefix, "..") {
			return clikit.Usagef("-prefix must not contain path separators or '..', got %q", prefix)
		}

		opts := mediatexthatch.DefaultTexSpec2MetalOptions()
		opts.Prefix = prefix
		opts.DielectricF0 = f0
		opts.GlossFromSpecAlpha = glossFromSpecAlpha
		opts.DefaultGloss = defaultGloss
		opts.PackORM = packORM

		report, err := mediatexthatch.TexSpec2MetalFiles(diffPath, specPath, glossPath, outDir, opts)
		if err != nil {
			return err
		}

		doc := ts2mResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "texspec2metal"},
			TexSpec2MetalReport: report,
		}
		if !asJSON {
			names := make([]string, len(report.Files))
			for i, p := range report.Files {
				names[i] = filepath.Base(p)
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, meanMetallic=%.3f, meanRoughness=%.3f, wrote=%d: %s)\n",
				report.OutDir, report.Width, report.Height,
				report.MeanMetallic, report.MeanRoughness,
				len(report.Files), strings.Join(names, ", "))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
