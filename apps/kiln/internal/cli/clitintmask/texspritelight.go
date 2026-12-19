package clitintmask

import (
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var TexspritelightCommand = &cliassemble2.Command{
	Name:    "texspritelight",
	Summary: "Generate normal, specular, roughness, AO and parallax height maps for hand-drawn 2D sprites from their alpha",
	Define:  tslDefine,
}

type TslResult struct {
	clicore.JSONResult
	Engine string `json:"engine"`
	mediasprite.TexSpriteLightReport
}

// tslEngines are the -engine values and whether each reads DirectX (green down) normals.
var tslEngines = map[string]bool{"generic": false, "unity": false, "godot": false, "unreal": true}

func tslDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := mediasprite.DefaultTexSpriteLightOptions()
	opts := d
	var (
		inPath, atlasPath, maskPath, outDir, name, mapsList, engine string
		asJSON                                                      bool
	)
	fs.StringVar(&inPath, "in", "", "sprite or sprite sheet PNG `file` with alpha (required)")
	fs.StringVar(&atlasPath, "atlas", "", "atlas JSON `file` of the sheet (kiln sprite's kiln or texturepacker, kiln texatlas's json, phaser or unity); each frame is processed alone")
	fs.StringVar(&maskPath, "height-mask", "", "optional height mask `file` the size of -in whose luminance embosses the sprite")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for <name>_<map>.png (required)")
	fs.StringVar(&name, "name", "", "base `name` of the outputs (default: -in's file name without extension)")
	fs.StringVar(&mapsList, "maps", "normal,specular,roughness,ao", "comma-separated `maps` to write: normal, specular, roughness, ao, height")
	fs.StringVar(&engine, "engine", "generic", "target `engine`: generic or unity or godot (OpenGL normals, green up) or unreal (DirectX, green down)")
	fs.BoolVar(&opts.FlipY, "flip-y", false, "write DirectX normals (green down) whatever -engine says")
	fs.Float64Var(&opts.Bevel, "bevel", d.Bevel, "bevel `width` in pixels over which the height rises from the alpha edge")
	fs.StringVar(&opts.Profile, "profile", d.Profile, "bevel `profile`: round, linear, flat-top or pillow (rises over the whole frame, ignoring -bevel's width)")
	fs.Float64Var(&opts.Depth, "depth", d.Depth, "height the bevel reaches as a `fraction` of its width")
	fs.Float64Var(&opts.Relief, "relief", d.Relief, "`pixels` of height per unit of high-passed luminance added inside the sprite (0 off)")
	fs.Float64Var(&opts.ReliefRadius, "relief-radius", d.ReliefRadius, "Gaussian sigma in `pixels` of the high-pass that -relief keeps detail finer than")
	fs.Float64Var(&opts.MaskStrength, "mask-strength", d.MaskStrength, "`pixels` of height a white -height-mask pixel adds (negative carves)")
	fs.Float64Var(&opts.Specular, "specular", d.Specular, "specular `intensity` in [0..1] of an unoccluded white pixel")
	fs.Float64Var(&opts.Roughness, "roughness", d.Roughness, "`roughness` in [0..1] of an unoccluded pixel; creases are rougher")
	fs.IntVar(&opts.AORadius, "ao-radius", d.AORadius, "ambient occlusion search `radius` in pixels (0 off)")
	fs.Float64Var(&opts.AOStrength, "ao-strength", d.AOStrength, "ambient occlusion `strength`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("texspritelight takes flags only, got %d positional arguments", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clicore.Usagef("texspritelight needs -in <sprite.png>")
		}
		if strings.TrimSpace(outDir) == "" {
			return clicore.Usagef("texspritelight needs -out-dir <dir>")
		}
		engine = strings.ToLower(strings.TrimSpace(engine))
		directX, ok := tslEngines[engine]
		if !ok {
			return clicore.Usagef("-engine must be generic, unity, godot or unreal, got %q", engine)
		}
		opts.FlipY = opts.FlipY || directX
		var maps []string
		for m := range strings.SplitSeq(mapsList, ",") {
			m = strings.ToLower(strings.TrimSpace(m))
			if m == "" {
				continue
			}
			if !slices.Contains(mediasprite.TexSpriteLightMapNames, m) {
				return clicore.Usagef("-maps takes %s, got %q", strings.Join(mediasprite.TexSpriteLightMapNames, ", "), m)
			}
			if !slices.Contains(maps, m) {
				maps = append(maps, m)
			}
		}
		if len(maps) == 0 {
			return clicore.Usagef("-maps needs at least one map")
		}
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		}
		files := mediasprite.TexSpriteLightFiles{Input: inPath, Atlas: atlasPath, HeightMask: maskPath, OutDir: outDir, Name: name, Maps: maps}
		report, err := mediasprite.TexSpriteLightFile(files, opts)
		if err != nil {
			return err
		}
		doc := TslResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texspritelight"}, Engine: engine, TexSpriteLightReport: report}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s: %dx%d, %d frame(s), profile=%s, bevel=%g, flipY=%t, maxHeight=%.2fpx, meanAO=%.3f\n",
				report.Input, report.Width, report.Height, report.Frames, report.Profile, report.Bevel, report.FlipY, report.MaxHeight, report.MeanAO)
			for _, m := range mediasprite.TexSpriteLightMapNames {
				if p, ok := report.Outputs[m]; ok {
					fmt.Fprintf(a.Stdout, "  %-9s %s\n", m, p)
				}
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
