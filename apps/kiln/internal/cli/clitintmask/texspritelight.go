package clitintmask

import (
	"flag"
	"fmt"
	"image"
	"image/draw"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritelit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var TexspritelightCommand = &cliassemble2.Command{
	Name:    "texspritelight",
	Args:    "<sprite.png>",
	Summary: "Generate normal, specular, roughness, AO and parallax height maps for hand-drawn 2D sprites from their alpha",
	Define:  clikit.OneInput(tslDefine),
}

type TslResult struct {
	clicore.JSONResult
	Engine string `json:"engine"`
	mediasprite.TexSpriteLightReport
	Preview *TslPreview `json:"preview,omitempty"`
}

// TslPreview describes the -preview and -preview-gif outputs.
type TslPreview struct {
	Sheet      string `json:"sheet,omitempty"`
	GIF        string `json:"gif,omitempty"`
	GIFFrames  int    `json:"gifFrames,omitempty"`
	LightColor string `json:"lightColor"`
	Ambient    string `json:"ambient"`
	// Frame is the atlas frame the preview lights, as x, y, w, h on the sheet, when -atlas is set.
	Frame *[4]int `json:"frame,omitempty"`
	spritelit.Report
}

// tslEngines are the -engine values and whether each reads DirectX (green down) normals; NSGo Game's lights2d decodes green down too, its y pointing down the screen.
var tslEngines = map[string]bool{"generic": false, "unity": false, "godot": false, "unreal": true, "nsgo": true}

// tslFlatTilted is the TiltedFraction below which texspritelight reports spritelight-flat-normals.
const tslFlatTilted = 0.02

// tslGIFFPS is the -preview-gif frame rate; the GIF has four frames per -preview-frames position, so the default orbit takes two seconds.
const tslGIFFPS = 16

// tslRects is a repeatable x,y,w,h flag.
type tslRects []image.Rectangle

func (r *tslRects) String() string {
	parts := make([]string, len(*r))
	for i, b := range *r {
		parts[i] = fmt.Sprintf("%d,%d,%d,%d", b.Min.X, b.Min.Y, b.Dx(), b.Dy())
	}
	return strings.Join(parts, ";")
}

func (r *tslRects) Set(v string) error {
	f := strings.Split(v, ",")
	if len(f) != 4 {
		return fmt.Errorf("want x,y,w,h, got %q", v)
	}
	var n [4]int
	for i, p := range f {
		x, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return fmt.Errorf("want integer x,y,w,h, got %q", v)
		}
		n[i] = x
	}
	if n[2] <= 0 || n[3] <= 0 {
		return fmt.Errorf("width and height must be > 0, got %q", v)
	}
	*r = append(*r, image.Rect(n[0], n[1], n[0]+n[2], n[1]+n[3]))
	return nil
}

func tslDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := mediasprite.DefaultTexSpriteLightOptions()
	opts := d
	var (
		inPath, atlasPath, maskPath, outDir, name, mapsList, engine string
		previewPath, gifPath, lightColor, ambient                   string
		asJSON                                                      bool
		occluders                                                   tslRects
	)
	po := spritelit.DefaultOptions()
	fs.StringVar(&inPath, "in", "", "sprite or sprite sheet PNG `file` with alpha (the same as the argument)")
	fs.StringVar(&atlasPath, "atlas", "", "atlas JSON `file` of the sheet (kiln sprite's kiln or texturepacker, kiln texatlas's json, phaser or unity); each frame is processed alone")
	fs.StringVar(&maskPath, "height-mask", "", "optional height mask `file` the size of -in whose luminance embosses the sprite")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for <name>_<map>.png (required)")
	fs.StringVar(&name, "name", "", "base `name` of the outputs (default: the input's file name without extension)")
	fs.StringVar(&mapsList, "maps", "normal,specular,roughness,ao", "comma-separated `maps` to write: normal, specular, roughness, ao, height")
	fs.StringVar(&engine, "engine", "generic", "target `engine`: generic or unity or godot (OpenGL normals, green up), unreal (DirectX, green down) or nsgo (NSGo Game's lights2d, green down)")
	fs.BoolVar(&opts.FlipY, "directx", false, "write DirectX normals (green down) whatever -engine says")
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
	fs.StringVar(&previewPath, "preview", "", "write a contact sheet PNG `file` of the sprite lit as NSGo Game's lights2d shades it: a point light at -preview-frames positions around it, ambient alone and a directional light")
	fs.StringVar(&gifPath, "preview-gif", "", "write an animated GIF `file` of the point light orbiting the sprite")
	fs.IntVar(&po.Frames, "preview-frames", po.Frames, "`number` of point light positions on the -preview sheet, 1 to 64; the GIF has four times as many")
	fs.StringVar(&lightColor, "light-color", "#ffffff", "preview lights' CSS `color`")
	fs.Float64Var(&po.LightZ, "light-z", po.LightZ, "preview point light's `height` in pixels above the sprite, lights2d's Light.Height")
	fs.Float64Var(&po.LightRadius, "light-radius", 0, "preview point light's reach in `pixels` (default 2.5 times the sprite's longer side)")
	fs.StringVar(&ambient, "ambient", "#262633", "preview ambient light CSS `color`")
	fs.Var(&occluders, "occluder", "`x,y,w,h` rectangle in the sprite's pixels that casts shadows in the preview (repeatable)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func([]string) error {
		if strings.TrimSpace(outDir) == "" {
			return clicore.Usagef("texspritelight needs -out-dir <dir>")
		}
		if err := clikit.CheckValue("profile", opts.Profile, mediasprite.TexSpriteLightProfileRound, mediasprite.TexSpriteLightProfileLinear, mediasprite.TexSpriteLightProfileFlatTop, mediasprite.TexSpriteLightProfilePillow); err != nil {
			return err
		}
		engine = strings.ToLower(strings.TrimSpace(engine))
		directX, ok := tslEngines[engine]
		if !ok {
			return clicore.Usagef("-engine must be generic, unity, godot, unreal or nsgo, got %q", engine)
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
		wantPreview := previewPath != "" || gifPath != ""
		if err := clikit.OnlyWith(fs, wantPreview, "-preview or -preview-gif", "preview-frames", "light-color", "light-z", "light-radius", "ambient", "occluder"); err != nil {
			return err
		}
		if wantPreview {
			if po.Frames < 1 || po.Frames > 64 {
				return clicore.Usagef("-preview-frames must be between 1 and 64, got %d", po.Frames)
			}
			var err error
			if po.LightColor, err = colora11y.ParseCSS(lightColor); err != nil {
				return clicore.Usagef("-light-color: %v", err)
			}
			if po.Ambient, err = colora11y.ParseCSS(ambient); err != nil {
				return clicore.Usagef("-ambient: %v", err)
			}
			po.Occluders = occluders
		}
		files := mediasprite.TexSpriteLightFiles{Input: inPath, Atlas: atlasPath, HeightMask: maskPath, OutDir: outDir, Name: name, Maps: maps}
		report, inputs, err := mediasprite.TexSpriteLightFile(files, opts)
		if err != nil {
			return err
		}
		doc := TslResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texspritelight"}, Engine: engine, TexSpriteLightReport: report}
		if report.TiltedFraction < tslFlatTilted {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Info, Code: diag.CodeSpritelightFlatNormals, Stage: diag.StageBake, File: inPath,
				Message: fmt.Sprintf("only %.1f%% of the sprite's pixels lean more than %d degrees, so 2D lights shade it almost evenly and it looks unlit", 100*report.TiltedFraction, mediasprite.TexSpriteLightTilt),
				Fix:     "raise -bevel or -depth, use -profile pillow, add -relief, or paint a -height-mask",
			})
		}
		if wantPreview {
			if doc.Preview, err = tslPreview(inputs, previewPath, gifPath, lightColor, ambient, po); err != nil {
				return err
			}
			if !opts.FlipY {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Info, Code: diag.CodeSpritelightGreenUp, Stage: diag.StageBake, File: inPath,
					Message: fmt.Sprintf("the preview shades green-down normals, which NSGo Game's lights2d decodes, but -engine %s writes the normal map green up, so lights2d would light it from the opposite side vertically", engine),
					Fix:     "write the normal map for NSGo Game with -engine nsgo",
				})
			}
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s: %dx%d, %d frame(s), profile=%s, bevel=%g, flipY=%t, maxHeight=%.2fpx, meanAO=%.3f\n",
				report.Input, report.Width, report.Height, report.Frames, report.Profile, report.Bevel, report.FlipY, report.MaxHeight, report.MeanAO)
			for _, m := range mediasprite.TexSpriteLightMapNames {
				if p, ok := report.Outputs[m]; ok {
					fmt.Fprintf(a.Stdout, "  %-9s %s\n", m, p)
				}
			}
			if p := doc.Preview; p != nil {
				if p.Sheet != "" {
					fmt.Fprintf(a.Stdout, "  %-9s %s\n", "preview", p.Sheet)
				}
				if p.GIF != "" {
					fmt.Fprintf(a.Stdout, "  %-9s %s\n", "gif", p.GIF)
				}
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// tslPreview shades the sprite (the atlas's first frame with -atlas) with the green-down normal map lights2d decodes and writes the -preview sheet and -preview-gif animation.
func tslPreview(in mediasprite.TexSpriteLightInputs, sheetPath, gifPath, lightColor, ambient string, po spritelit.Options) (*TslPreview, error) {
	opts := in.Options
	opts.FlipY = true
	maps, _, err := mediasprite.TexSpriteLight(in.Source, opts)
	if err != nil {
		return nil, err
	}
	b := in.Source.Bounds()
	r := image.Rect(0, 0, b.Dx(), b.Dy())
	out := &TslPreview{LightColor: lightColor, Ambient: ambient}
	if len(opts.Frames) > 0 {
		r = opts.Frames[0]
		out.Frame = &[4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()}
	}
	diffuse := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(diffuse, diffuse.Rect, in.Source, b.Min.Add(r.Min), draw.Src)
	normal := image.NewNRGBA(diffuse.Rect)
	draw.Draw(normal, normal.Rect, maps.Normal, r.Min, draw.Src)
	po.Specular = image.NewNRGBA(diffuse.Rect)
	draw.Draw(po.Specular, po.Specular.Rect, maps.Specular, r.Min, draw.Src)

	if out.Report, err = spritelit.Preview(diffuse, normal, po); err != nil {
		return nil, err
	}
	if sheetPath != "" {
		if err := mediaexr.WritePNG(sheetPath, spritelit.Sheet(out.Report)); err != nil {
			return nil, err
		}
		out.Sheet = sheetPath
	}
	if gifPath != "" {
		frames, err := spritelit.Orbit(diffuse, normal, po, 4*po.Frames)
		if err != nil {
			return nil, err
		}
		if err := mediacore.WriteGIF(gifPath, frames, tslGIFFPS, true); err != nil {
			return nil, err
		}
		out.GIF, out.GIFFrames = gifPath, len(frames)
	}
	return out, nil
}
