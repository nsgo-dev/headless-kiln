package texme

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
)

var Texmetal2specCommand = &clikit.Command{
	Name:    "texmetal2spec",
	Args:    "-basecolor <basecolor.png>",
	Summary: "Convert PBR Metallic/Roughness or packed ORM textures into Specular/Glossiness diffuse, specular, and glossiness maps",
	Define:  tm2sDefine,
}

type tm2sResult struct {
	clikit.Result
	mediatexnormal2height.TexMetal2SpecReport
}

func tm2sDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mediatexnormal2height.DefaultTexMetal2SpecOptions()
	var (
		baseColorPath    string
		metallicPath     string
		roughnessPath    string
		ormPath          string
		outDir           string
		prefix           string
		f0               float64
		defaultMetallic  float64
		defaultRoughness float64
		packGlossAlpha   bool
		asJSON           bool
	)

	fs.StringVar(&baseColorPath, "basecolor", "", "input sRGB BaseColor PNG/JPEG `file` (required)")
	fs.StringVar(&metallicPath, "metallic", "", "optional linear Metallic PNG/JPEG `file` (overrides -orm blue channel)")
	fs.StringVar(&roughnessPath, "roughness", "", "optional linear Roughness PNG/JPEG `file` (overrides -orm green channel)")
	fs.StringVar(&ormPath, "orm", "", "optional packed glTF ORM PNG/JPEG `file` (G=roughness, B=metallic)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for diffuse.png, specular.png, and glossiness.png (required)")
	fs.StringVar(&prefix, "prefix", defaults.Prefix, "optional filename `prefix` prepended to output PNGs")
	fs.Float64Var(&f0, "f0", defaults.DielectricF0, "linear dielectric specular reflectance `f0` in [0, 1]")
	fs.Float64Var(&defaultMetallic, "default-metallic", defaults.DefaultMetallic, "fallback scalar `metallic` in [0, 1] when no metallic/ORM map is supplied")
	fs.Float64Var(&defaultRoughness, "default-roughness", defaults.DefaultRoughness, "fallback scalar `roughness` in [0, 1] when no roughness/ORM map is supplied")
	fs.BoolVar(&packGlossAlpha, "pack-gloss-alpha", defaults.PackGlossInAlpha, "pack glossiness into specular.png alpha channel")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texmetal2spec takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(baseColorPath) == "" {
			return clikit.Usagef("texmetal2spec requires -basecolor <file>")
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("texmetal2spec requires -out-dir <dir>")
		}
		if err := tm2sCheckRange("f0", f0, 0, 1); err != nil {
			return err
		}
		if err := tm2sCheckRange("default-metallic", defaultMetallic, 0, 1); err != nil {
			return err
		}
		if err := tm2sCheckRange("default-roughness", defaultRoughness, 0, 1); err != nil {
			return err
		}

		opts := mediatexnormal2height.TexMetal2SpecOptions{
			DielectricF0:     f0,
			DefaultMetallic:  defaultMetallic,
			DefaultRoughness: defaultRoughness,
			PackGlossInAlpha: packGlossAlpha,
			Prefix:           prefix,
		}

		report, err := mediatexnormal2height.TexMetal2SpecFiles(baseColorPath, metallicPath, roughnessPath, ormPath, outDir, opts)
		if err != nil {
			return err
		}

		doc := tm2sResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "texmetal2spec"},
			TexMetal2SpecReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, f0=%.3f, orm=%v, packGlossAlpha=%v, meanGloss=%.4f, meanSpecLuma=%.4f, files=%d)\n",
				outDir, report.Width, report.Height, report.DielectricF0, report.UsedORM,
				report.PackGlossInAlpha, report.MeanGlossiness, report.MeanSpecLuma, len(report.Files))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tm2sCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be in [%g, %g], got %v", name, lo, hi, v)
	}
	return nil
}
