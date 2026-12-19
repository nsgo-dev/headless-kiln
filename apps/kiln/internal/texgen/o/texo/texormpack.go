package texo

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

var TexormpackCommand = &clikit.Command{
	Name:    "texormpack",
	Args:    "[packed.png]",
	Summary: "Pack or unpack PBR channel maps in glTF/Unreal ORM, MRA or Unity Mask layouts",
	Define:  tormDefine,
}

type tormPackResult struct {
	clikit.Result
	mediatexpixelscale.TexORMPackReport
}

type tormUnpackResult struct {
	clikit.Result
	mediatexpixelscale.TexORMUnpackReport
}

func tormDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode            string
		layout          string
		aoPath          string
		roughnessPath   string
		metallicPath    string
		heightPath      string
		aoVal           float64
		roughnessVal    float64
		metallicVal     float64
		heightVal       float64
		invertRoughness bool
		width           int
		heightPx        int
		outPath         string
		outDir          string
		asJSON          bool
	)
	fs.StringVar(&mode, "mode", mediatexpixelscale.TexORMModePack, "operation `mode` (pack or unpack)")
	fs.StringVar(&layout, "layout", mediatexpixelscale.TexORMLayoutORM, "channel `layout` (orm, mra or unity-mask)")
	fs.StringVar(&aoPath, "ao", "", "ambient occlusion input PNG/JPEG `file` (for -mode pack)")
	fs.StringVar(&roughnessPath, "roughness", "", "roughness input PNG/JPEG `file` (for -mode pack)")
	fs.StringVar(&metallicPath, "metallic", "", "metallic input PNG/JPEG `file` (for -mode pack)")
	fs.StringVar(&heightPath, "height", "", "height, detail or alpha input PNG/JPEG `file` (for -mode pack)")
	fs.Float64Var(&aoVal, "ao-val", 1.0, "constant AO value in `[0..1]` when -ao is omitted")
	fs.Float64Var(&roughnessVal, "roughness-val", 0.5, "constant roughness value in `[0..1]` when -roughness is omitted")
	fs.Float64Var(&metallicVal, "metallic-val", 0.0, "constant metallic value in `[0..1]` when -metallic is omitted")
	fs.Float64Var(&heightVal, "height-val", 1.0, "constant height/alpha value in `[0..1]` when -height is omitted")
	fs.BoolVar(&invertRoughness, "invert-roughness", false, "invert roughness <-> smoothness on the fly")
	fs.IntVar(&width, "width", 0, "explicit output `width` in pixels for -mode pack (0 = largest input or 256)")
	fs.IntVar(&heightPx, "height-px", 0, "explicit output `height` in pixels for -mode pack (0 = largest input or 256)")
	fs.StringVar(&outPath, "o", "", "output packed PNG `file` (required for -mode pack)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for unpacked grayscale PNGs (required for -mode unpack)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		resolvedMode, err := mediatexpixelscale.ParseTexORMMode(mode)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		resolvedLayout, err := mediatexpixelscale.ParseTexORMLayout(layout)
		if err != nil {
			return clikit.Usagef("-layout: %v", err)
		}

		switch resolvedMode {
		case mediatexpixelscale.TexORMModePack:
			if len(args) != 0 {
				return clikit.Usagef("texormpack -mode pack takes flags only, got %d positional arguments", len(args))
			}
			if strings.TrimSpace(outPath) == "" {
				return clikit.Usagef("texormpack -mode pack needs -o <output.png>")
			}
			if err := tormCheckFlagRange("ao-val", aoVal, 0.0, 1.0); err != nil {
				return err
			}
			if err := tormCheckFlagRange("roughness-val", roughnessVal, 0.0, 1.0); err != nil {
				return err
			}
			if err := tormCheckFlagRange("metallic-val", metallicVal, 0.0, 1.0); err != nil {
				return err
			}
			if err := tormCheckFlagRange("height-val", heightVal, 0.0, 1.0); err != nil {
				return err
			}
			if width < 0 {
				return clikit.Usagef("-width must be >= 0, got %d", width)
			}
			if heightPx < 0 {
				return clikit.Usagef("-height-px must be >= 0, got %d", heightPx)
			}

			report, err := mediatexpixelscale.PackTexORMFile(mediatexpixelscale.TexORMPackFileOptions{
				Layout:          resolvedLayout,
				AOPath:          aoPath,
				RoughnessPath:   roughnessPath,
				MetallicPath:    metallicPath,
				HeightPath:      heightPath,
				AOVal:           aoVal,
				AOValSet:        true,
				RoughnessVal:    roughnessVal,
				RoughnessValSet: true,
				MetallicVal:     metallicVal,
				MetallicValSet:  true,
				HeightVal:       heightVal,
				HeightValSet:    true,
				InvertRoughness: invertRoughness,
				Width:           width,
				HeightPx:        heightPx,
				OutPath:         outPath,
			})
			if err != nil {
				return err
			}

			doc := tormPackResult{
				Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texormpack"},
				TexORMPackReport: report,
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, layout=%s, ao=%.3f, rough=%.3f, metal=%.3f)\n",
					report.Output, report.Width, report.Height, report.Layout,
					report.MeanAO, report.MeanRoughness, report.MeanMetallic)
			}
			return a.Finish(asJSON, &doc, &doc.Result)

		case mediatexpixelscale.TexORMModeUnpack:
			if len(args) != 1 {
				return clikit.Usagef("texormpack -mode unpack takes one packed input image, got %d arguments", len(args))
			}
			if strings.TrimSpace(outDir) == "" {
				return clikit.Usagef("texormpack -mode unpack needs -out-dir <dir>")
			}

			report, err := mediatexpixelscale.UnpackTexORMFile(args[0], outDir, resolvedLayout, invertRoughness)
			if err != nil {
				return err
			}

			doc := tormUnpackResult{
				Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texormpack"},
				TexORMUnpackReport: report,
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, layout=%s, files=%d, ao=%.3f, rough=%.3f, metal=%.3f)\n",
					report.OutDir, report.Width, report.Height, report.Layout, len(report.Files),
					report.MeanAO, report.MeanRoughness, report.MeanMetallic)
			}
			return a.Finish(asJSON, &doc, &doc.Result)
		}
		return nil
	}
}

func tormCheckFlagRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
