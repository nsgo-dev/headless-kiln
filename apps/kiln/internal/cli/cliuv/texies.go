package cliuv

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/lightcookie"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var TexiesCommand = &cliassemble2.Command{
	Name:    "texies",
	Args:    "<file.ies>",
	Summary: "Turn an IES LM-63 photometric profile into engine textures (1D and lat-long profiles, spot and cubemap cookies), a floor and wall preview, and its peak candela and lumens",
	Define:  defineTexIES,
}

type TexiesResult struct {
	clicore.JSONResult
	lightcookie.IESReport
	// Attached is the scene spot light -scene and -light gave the spot cookie to.
	Attached *lightcookie.Attachment `json:"attached,omitempty"`
}

func defineTexIES(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir, name, outputs, latlong, preview, layout string
		scene, light, assetRoot                         string
		profileWidth, spotSize, cubeSize, border        int
		spotAngle                                       float64
		linear, asJSON                                  bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for <name>_<output>.png (required)")
	fs.StringVar(&name, "name", "", "base `name` of the output files (default: the IES file's name)")
	fs.StringVar(&outputs, "outputs", "all", "comma-separated `outputs`: profile (1D, vertical angle), latlong (horizontal by vertical angle), spot (spot cookie), cube (point cubemap cookie), preview (floor and wall lit by the profile), or all")
	fs.IntVar(&profileWidth, "profile-width", 256, "1D profile width in `pixels`")
	fs.StringVar(&latlong, "latlong", "256x128", "lat-long profile `WxH` in pixels")
	fs.IntVar(&spotSize, "spot-size", 256, "spot cookie side in `pixels`")
	fs.Float64Var(&spotAngle, "spot-angle", 0, fmt.Sprintf("spot cookie half angle in `degrees`, %g..%g (0 = the profile's 1%% cutoff, kept within 5..80)", lightcookie.MinSpotAngle, lightcookie.MaxSpotAngle))
	fs.IntVar(&border, "border", lightcookie.DefaultBorder, "black `pixels` along each edge of the spot cookie")
	fs.IntVar(&cubeSize, "cube-size", lightcookie.DefaultFaceSize, "cubemap cookie face side in `pixels`")
	fs.StringVar(&layout, "layout", "hcross", "cubemap cookie `layout`: hcross, vcross, strip or faces, as texcubemap writes them")
	fs.StringVar(&preview, "preview", "512x256", "preview `WxH` in pixels")
	fs.BoolVar(&linear, "linear", false, "write the cookies' transmittance linear instead of sRGB-encoded; the profiles are always linear 16-bit")
	fs.StringVar(&scene, "scene", "", "scene `file` to edit in place, rewritten with two-space indents and its comments kept: the spot light -light gets the spot cookie, turned to the light's own frame, as its projector, its outerCone the cookie's half angle and its innerCone one degree inside it, and a point light gets the cube cookie")
	fs.StringVar(&light, "light", "", "`id` of the spot or point light in -scene")
	fs.StringVar(&assetRoot, "asset-root", "", "project `directory` the -scene projector path starts from, which must contain -out-dir (defaults to the scene directory)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("texies needs one .ies file")
		}
		if strings.TrimSpace(outDir) == "" {
			return clicore.Usagef("texies needs -out-dir <directory>")
		}
		outs, err := lightcookie.ParseOutputs(outputs)
		if err != nil {
			return clicore.Usagef("-outputs: %v", err)
		}
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0]))
		}
		if strings.ContainsAny(name, `/\`) {
			return clicore.Usagef("-name must not contain path separators, got %q", name)
		}
		llW, llH, err := parseWxH(latlong)
		if err != nil {
			return clicore.Usagef("-latlong: %v", err)
		}
		pvW, pvH, err := parseWxH(preview)
		if err != nil {
			return clicore.Usagef("-preview: %v", err)
		}
		for _, c := range []struct {
			flag string
			v    int
		}{{"profile-width", profileWidth}, {"spot-size", spotSize}, {"cube-size", cubeSize}, {"latlong", llW}, {"latlong", llH}, {"preview", pvW}, {"preview", pvH}} {
			if c.v < 2 || c.v > lightcookie.MaxSize {
				return clicore.Usagef("-%s sizes must be in 2..%d, got %d", c.flag, lightcookie.MaxSize, c.v)
			}
		}
		if spotSize < lightcookie.MinSize || border < 1 || 2*border >= spotSize {
			return clicore.Usagef("-spot-size must be at least %d and -border at least 1 and under half of it", lightcookie.MinSize)
		}
		if math.IsNaN(spotAngle) || spotAngle != 0 && (spotAngle < lightcookie.MinSpotAngle || spotAngle > lightcookie.MaxSpotAngle) {
			return clicore.Usagef("-spot-angle must be 0 or in %g..%g, got %v", lightcookie.MinSpotAngle, lightcookie.MaxSpotAngle, spotAngle)
		}
		l, err := lightcookie.ParseLayout(layout)
		if err != nil {
			return clicore.Usagef("-layout: %v", err)
		}
		if (scene == "") != (light == "") {
			return clicore.Usagef("-scene and -light go together")
		}
		if assetRoot != "" && scene == "" {
			return clicore.Usagef("-asset-root needs -scene")
		}
		if scene != "" && linear {
			return clicore.Usagef("-scene cannot take -linear: NSGo Game loads a projector as sRGB")
		}
		var spotRoll float64
		cookieOut := lightcookie.OutSpot
		if scene != "" {
			kind, err := lightcookie.LightKind(scene, light)
			if err != nil {
				return err
			}
			if kind == string(sceneformat.LightPoint) {
				cookieOut = lightcookie.OutCube
				if l == "faces" {
					return clicore.Usagef("-scene with a point light needs -layout hcross, vcross or strip: NSGo Game reads a point light's cubemap from one image")
				}
			}
			if !slices.Contains(outs, cookieOut) {
				return clicore.Usagef("-scene needs the %s output in -outputs for the %s light %q", cookieOut, kind, light)
			}
			// The light and the cookie's place under the asset root are checked, and a spot cookie turned to the light's frame, before anything is written.
			if err := lightcookie.CheckAttach(lightcookie.AttachOptions{Scene: scene, Light: light, Cookie: lightcookie.IESFile(outDir, name, cookieOut), AssetRoot: assetRoot, Point: cookieOut == lightcookie.OutCube}); err != nil {
				return err
			}
			if cookieOut == lightcookie.OutSpot {
				if spotRoll, err = lightcookie.SpotCookieRoll(scene, light); err != nil {
					return err
				}
			}
		}
		rep, err := lightcookie.WriteIES(args[0], lightcookie.IESOptions{
			OutDir: outDir, Name: name, Outputs: outs, ProfileWidth: profileWidth,
			LatLongWidth: llW, LatLongHeight: llH, SpotSize: spotSize, SpotAngle: spotAngle, SpotRoll: spotRoll, Border: border,
			CubeSize: cubeSize, Layout: l, PreviewWidth: pvW, PreviewHeight: pvH, Linear: linear,
		})
		if err != nil {
			return err
		}
		doc := TexiesResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texies"}, IESReport: rep}
		if scene != "" {
			cookie := ""
			for _, o := range rep.Outputs {
				if o.Kind == cookieOut {
					cookie = o.Files[0]
				}
			}
			opts := lightcookie.AttachOptions{Scene: scene, Light: light, Cookie: cookie, AssetRoot: assetRoot, HalfAngle: rep.SpotAngle}
			if cookieOut == lightcookie.OutCube {
				opts.Point, opts.HalfAngle = true, 0
			}
			att, err := lightcookie.AttachProjector(opts)
			if err != nil {
				return err
			}
			doc.Attached = &att
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s: %s type C, %s symmetry, peak %.1f cd at %g/%g degrees, %.1f lm", rep.Input, rep.Format, rep.Symmetry, rep.PeakCandela, rep.PeakVertical, rep.PeakHorizontal, rep.Lumens)
			if rep.BeamAngle > 0 {
				fmt.Fprintf(a.Stdout, ", beam %.1f, field %.1f degrees", rep.BeamAngle, rep.FieldAngle)
			}
			fmt.Fprintln(a.Stdout)
			for _, o := range rep.Outputs {
				fmt.Fprintf(a.Stdout, "  %-8s %s (%dx%d %s)\n", o.Kind, strings.Join(o.Files, ", "), o.Width, o.Height, o.ColorSpace)
			}
			for _, e := range rep.Engines {
				fmt.Fprintf(a.Stdout, "  %s: %s\n", e.Engine, e.Note)
			}
			if att := doc.Attached; att != nil && att.OuterCone != nil {
				fmt.Fprintf(a.Stdout, "%s: %s projects %s, cone %g degrees (inner %g)\n", att.Scene, att.Light, att.Projector, *att.OuterCone, *att.InnerCone)
			} else if att != nil {
				fmt.Fprintf(a.Stdout, "%s: %s projects %s\n", att.Scene, att.Light, att.Projector)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func parseWxH(s string) (int, int, error) {
	w, h, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	var wi, hi int
	if ok {
		_, err1 := fmt.Sscanf(w, "%d", &wi)
		_, err2 := fmt.Sscanf(h, "%d", &hi)
		ok = err1 == nil && err2 == nil && fmt.Sprint(wi) == w && fmt.Sprint(hi) == h
	}
	if !ok {
		return 0, 0, fmt.Errorf("want WxH such as 256x128, got %q", s)
	}
	return wi, hi, nil
}
