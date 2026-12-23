package meshsa

import (
	"flag"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

type mrdrResult struct {
	clikit.Result
	authormeshrocket.MeshRadarReport
}

// mrdrPresets maps the -preset values of gen mesh satellitedish that build the pedestal satellite dish, footplate rooftop dish and concrete-pier radio telescope gen mesh radar made as its dish, rooftop and observatory styles, before they moved to satellitedish, to that builder's own style names.
var mrdrPresets = map[string]string{"pedestal": "dish", "rooftop-plate": "rooftop", "observatory-pier": "observatory"}

// mrdrOnly are the flags that only those presets read.
var mrdrOnly = []string{"dish-color", "base-color", "accent-color"}

// mrdrFlags are those presets' own flags.
type mrdrFlags struct {
	dishColor   string
	baseColor   string
	accentColor string
}

func (f *mrdrFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&f.dishColor, "dish-color", "", "with -preset pedestal, rooftop-plate or observatory-pier, dish base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&f.baseColor, "base-color", "", "with -preset pedestal, rooftop-plate or observatory-pier, pedestal or pier base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&f.accentColor, "accent-color", "", "with -preset pedestal, rooftop-plate or observatory-pier, feed-horn, trim, and counterweight accent `color` in #RRGGBB hex (empty uses style default)")
}

// mrdrArgs are the satellite dish flags those presets read besides their own.
type mrdrArgs struct {
	preset    string
	diameter  float64
	elevation float64
	azimuth   float64
	out       string
	asJSON    bool
	flags     mrdrFlags
}

func mrdrPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}

// mrdrRun builds -preset pedestal, rooftop-plate or observatory-pier with those builds' own defaults for every flag left unset: -elev 35, -yaw 0 and the style's own dish size; -diameter is twice the radius that builder takes, -yaw takes -180 to 180 and -elev 0 to 85 with them.
func mrdrRun(a *clikit.IO, set map[string]bool, v mrdrArgs) error {
	for _, name := range []string{"scale", "beacon", "finish", "seed", "height", "ribs", "lit"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -preset %s", name, v.preset)
		}
	}
	style := mrdrPresets[v.preset]
	defaults := authormeshrocket.DefaultMeshRadarOptions()
	radius := authormeshrocket.MeshRadarStyleDefaultRadius(style)
	if set["diameter"] {
		if math.IsNaN(v.diameter) || math.IsInf(v.diameter, 0) || v.diameter < 0.3 || v.diameter > 50.0 {
			return clikit.Usagef("-diameter must be finite and in [0.3, 50.0] with -preset %s, got %v", v.preset, v.diameter)
		}
		radius = v.diameter / 2
	}
	yaw := mrdrPick(set, "yaw", v.azimuth, defaults.Yaw)
	elevation := mrdrPick(set, "elev", v.elevation, defaults.Elevation)
	if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < -180 || yaw > 180 {
		return clikit.Usagef("-yaw must be finite and in [-180, 180] with -preset %s, got %v", v.preset, yaw)
	}
	if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < 0 || elevation > 85 {
		return clikit.Usagef("-elev must be finite and in [0, 85] with -preset %s, got %v", v.preset, elevation)
	}

	opts := authormeshrocket.MeshRadarOptions{
		Style:       style,
		Radius:      radius,
		Yaw:         yaw,
		Elevation:   elevation,
		DishColor:   v.flags.dishColor,
		BaseColor:   v.flags.baseColor,
		AccentColor: v.flags.accentColor,
	}

	rep, err := authormeshrocket.WriteMeshRadarGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mrdrResult{
		Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshsatellitedish"},
		MeshRadarReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%.2f, yaw=%.1f, elev=%.1f, verts=%d, tris=%d, mats=%d)\n",
			rep.Output, rep.Style, rep.Radius, rep.Yaw, rep.Elevation, rep.Vertices, rep.Triangles, len(rep.Materials))
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}
