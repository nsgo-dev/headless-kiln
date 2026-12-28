package clitintmask

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/lightcookie"
)

var TexcookieCommand = &cliassemble2.Command{
	Name:    "texcookie",
	Summary: "Generate light cookies (gobos): window, blinds, bars, fan, flashlight, foliage, caustics and stained-glass patterns for spot lights or as point-light cubemaps",
	Define:  defineTexCookie,
}

type TexcookieResult struct {
	clicore.JSONResult
	lightcookie.CookieReport
	// Attached is the scene spot light -scene and -light gave the cookie to.
	Attached *lightcookie.Attachment `json:"attached,omitempty"`
}

func defineTexCookie(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, outDir, preset, kind, layout, prefix string
		scene, light, assetRoot                   string
		border, count, rows                       int
		seed                                      int64
		softness                                  float64
		linear, asJSON                            bool
	)
	fs.StringVar(&out, "o", "", "output PNG `file`: the spot cookie, or the cubemap in -layout hcross, vcross or strip")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -layout faces (<prefix>_px.png, ...)")
	fs.StringVar(&preset, "style", "window", "cookie `style`: "+strings.Join(lightcookie.PresetSummaries(), ", "))
	fs.StringVar(&kind, "kind", lightcookie.KindSpot, "light `kind`: spot (one square texture across the cone) or point (a cubemap around the light)")
	// A spot cookie spans the round cone with one square image and a point cookie's cubemap faces are square, so -size takes N only.
	sizeFlag := clikit.SquareSizeVar(fs, lightcookie.DefaultSize, lightcookie.MinSize, lightcookie.MaxSize)
	fs.Lookup("size").Usage = fmt.Sprintf("spot cookie or cubemap face side `N` in pixels, %d..%d (%d for point unless given); square only", lightcookie.MinSize, lightcookie.MaxSize, lightcookie.DefaultFaceSize)
	fs.Int64Var(&seed, "seed", 1, "random `seed` of the foliage, caustics and stained-glass patterns")
	fs.Float64Var(&softness, "softness", 0, "edge softness, 0 (crisp) to 1 (very soft), as from a large or distant light")
	fs.IntVar(&border, "border", lightcookie.DefaultBorder, "black `pixels` along each edge of a spot cookie, so clamped sampling stays dark outside it")
	fs.IntVar(&count, "count", 0, "style repeat `count`: window panes across, slats, bars, blades, rings, or the foliage, caustics and stained-glass density (0 = the style's own)")
	fs.IntVar(&rows, "rows", 0, "window panes down (0 = the style's own)")
	fs.StringVar(&layout, "layout", "hcross", "point cookie `layout`: hcross, vcross, strip or faces, as texcubemap writes them")
	fs.StringVar(&prefix, "prefix", "cookie", "file name `prefix` for -layout faces")
	fs.BoolVar(&linear, "linear", false, "write linear transmittance instead of sRGB-encoded values")
	fs.StringVar(&scene, "scene", "", "scene `file` to edit in place, rewritten with two-space indents and its comments kept: the spot light -light, or with -kind point the point light, gets the cookie as its projector, so kiln render and NSGo Game project it")
	fs.StringVar(&light, "light", "", "`id` of the spot or point light in -scene")
	fs.StringVar(&assetRoot, "asset-root", "", "project `directory` the -scene projector path starts from, which must contain -o (defaults to the scene directory)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("gen tex cookie takes no positional arguments, got %d", len(args))
		}
		if kind != lightcookie.KindSpot && kind != lightcookie.KindPoint {
			return clicore.Usagef("-kind must be spot or point, got %q", kind)
		}
		if err := clikit.CheckValue("style", preset, lightcookie.Presets()...); err != nil {
			return err
		}
		if _, err := lightcookie.ParseLayout(layout); err != nil {
			return clicore.Usagef("-layout: %v", err)
		}
		sizeSet := false
		fs.Visit(func(f *flag.Flag) { sizeSet = sizeSet || f.Name == "size" })
		size := sizeFlag.W
		if !sizeSet || size == 0 {
			size = lightcookie.DefaultSize
			if kind == lightcookie.KindPoint {
				size = lightcookie.DefaultFaceSize
			}
		}
		if size < lightcookie.MinSize || size > lightcookie.MaxSize {
			return clicore.Usagef("-size must be in %d..%d, got %d", lightcookie.MinSize, lightcookie.MaxSize, size)
		}
		if math.IsNaN(softness) || softness < 0 || softness > lightcookie.MaxSoftness {
			return clicore.Usagef("-softness must be in 0..%g, got %v", lightcookie.MaxSoftness, softness)
		}
		dst := out
		if kind == lightcookie.KindPoint {
			l, err := lightcookie.ParseLayout(layout)
			if err != nil {
				return clicore.Usagef("-layout: %v", err)
			}
			layout = l
			if layout == "faces" {
				if strings.TrimSpace(outDir) == "" {
					return clicore.Usagef("gen tex cookie -layout faces needs -out-dir <directory>")
				}
				if strings.ContainsAny(prefix, `/\`) || strings.TrimSpace(prefix) == "" {
					return clicore.Usagef("-prefix must be a non-empty name without path separators, got %q", prefix)
				}
				dst = outDir
			}
		} else {
			layout = ""
		}
		if strings.TrimSpace(dst) == "" {
			return clicore.Usagef("gen tex cookie needs -o <file.png>")
		}
		if (scene == "") != (light == "") {
			return clicore.Usagef("-scene and -light go together")
		}
		if assetRoot != "" && scene == "" {
			return clicore.Usagef("-asset-root needs -scene")
		}
		if scene != "" && layout == "faces" {
			return clicore.Usagef("-scene needs -layout hcross, vcross or strip: NSGo Game reads a point light's cubemap from one image")
		}
		if scene != "" && linear {
			return clicore.Usagef("-scene cannot take -linear: NSGo Game loads a projector as sRGB")
		}
		if scene != "" {
			// The light and the cookie's place under the asset root are checked before anything is written.
			if err := lightcookie.CheckAttach(lightcookie.AttachOptions{Scene: scene, Light: light, Cookie: dst, AssetRoot: assetRoot, Point: kind == lightcookie.KindPoint}); err != nil {
				return err
			}
		}
		rep, err := lightcookie.WriteCookie(lightcookie.Options{
			Preset: preset, Kind: kind, Size: size, Seed: seed, Softness: softness,
			Border: border, Count: count, Rows: rows, Linear: linear,
		}, dst, layout, prefix)
		if err != nil {
			return err
		}
		doc := TexcookieResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texcookie"}, CookieReport: rep}
		if scene != "" {
			att, err := lightcookie.AttachProjector(lightcookie.AttachOptions{Scene: scene, Light: light, Cookie: dst, AssetRoot: assetRoot, Point: kind == lightcookie.KindPoint})
			if err != nil {
				return err
			}
			doc.Attached = &att
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s %s cookie, %dx%d, mean %.3f, open %.3f)\n", strings.Join(rep.Files, ", "), rep.Preset, rep.Kind, rep.Width, rep.Height, rep.Mean, rep.Open)
			if doc.Attached != nil {
				fmt.Fprintf(a.Stdout, "%s: %s projects %s\n", doc.Attached.Scene, doc.Attached.Light, doc.Attached.Projector)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
