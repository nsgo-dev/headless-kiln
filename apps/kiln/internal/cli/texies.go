package cli

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/lightcookie"
)

var texiesCommand = &command{
	name:    "texies",
	args:    "<file.ies>",
	summary: "Turn an IES LM-63 photometric profile into engine textures (1D and lat-long profiles, spot and cubemap cookies), a floor and wall preview, and its peak candela and lumens",
	define:  defineTexIES,
}

type texiesResult struct {
	result
	lightcookie.IESReport
}

func defineTexIES(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir, name, outputs, latlong, preview, layout string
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
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texies needs one .ies file")
		}
		if strings.TrimSpace(outDir) == "" {
			return usagef("texies needs -out-dir <directory>")
		}
		outs, err := lightcookie.ParseOutputs(outputs)
		if err != nil {
			return usagef("-outputs: %v", err)
		}
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0]))
		}
		if strings.ContainsAny(name, `/\`) {
			return usagef("-name must not contain path separators, got %q", name)
		}
		llW, llH, err := parseWxH(latlong)
		if err != nil {
			return usagef("-latlong: %v", err)
		}
		pvW, pvH, err := parseWxH(preview)
		if err != nil {
			return usagef("-preview: %v", err)
		}
		for _, c := range []struct {
			flag string
			v    int
		}{{"profile-width", profileWidth}, {"spot-size", spotSize}, {"cube-size", cubeSize}, {"latlong", llW}, {"latlong", llH}, {"preview", pvW}, {"preview", pvH}} {
			if c.v < 2 || c.v > lightcookie.MaxSize {
				return usagef("-%s sizes must be in 2..%d, got %d", c.flag, lightcookie.MaxSize, c.v)
			}
		}
		if spotSize < lightcookie.MinSize || border < 1 || 2*border >= spotSize {
			return usagef("-spot-size must be at least %d and -border at least 1 and under half of it", lightcookie.MinSize)
		}
		if math.IsNaN(spotAngle) || spotAngle != 0 && (spotAngle < lightcookie.MinSpotAngle || spotAngle > lightcookie.MaxSpotAngle) {
			return usagef("-spot-angle must be 0 or in %g..%g, got %v", lightcookie.MinSpotAngle, lightcookie.MaxSpotAngle, spotAngle)
		}
		l, err := lightcookie.ParseLayout(layout)
		if err != nil {
			return usagef("-layout: %v", err)
		}
		rep, err := lightcookie.WriteIES(args[0], lightcookie.IESOptions{
			OutDir: outDir, Name: name, Outputs: outs, ProfileWidth: profileWidth,
			LatLongWidth: llW, LatLongHeight: llH, SpotSize: spotSize, SpotAngle: spotAngle, Border: border,
			CubeSize: cubeSize, Layout: l, PreviewWidth: pvW, PreviewHeight: pvH, Linear: linear,
		})
		if err != nil {
			return err
		}
		doc := texiesResult{result: result{Version: jsonVersion, Command: "texies"}, IESReport: rep}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s: %s type C, %s symmetry, peak %.1f cd at %g/%g degrees, %.1f lm", rep.Input, rep.Format, rep.Symmetry, rep.PeakCandela, rep.PeakVertical, rep.PeakHorizontal, rep.Lumens)
			if rep.BeamAngle > 0 {
				fmt.Fprintf(a.stdout, ", beam %.1f, field %.1f degrees", rep.BeamAngle, rep.FieldAngle)
			}
			fmt.Fprintln(a.stdout)
			for _, o := range rep.Outputs {
				fmt.Fprintf(a.stdout, "  %-8s %s (%dx%d %s)\n", o.Kind, strings.Join(o.Files, ", "), o.Width, o.Height, o.ColorSpace)
			}
			for _, e := range rep.Engines {
				fmt.Fprintf(a.stdout, "  %s: %s\n", e.Engine, e.Note)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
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
