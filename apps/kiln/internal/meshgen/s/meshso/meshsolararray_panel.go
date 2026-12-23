package meshso

import (
	"flag"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

type mslrResult struct {
	clikit.Result
	authormeshsplit.MeshSolarReport
}

// mslrStyles maps the -style values of gen mesh solararray that build the base-building panel row, sun-tracking pedestal, rooftop rack, portable camp charger and spacecraft solar wing kiln gen mesh solar made, before it was merged into solararray, to that builder's own style names.
var mslrStyles = map[string]string{"panel-row": "array", "tracker": "tracker", "rooftop": "rooftop", "portable": "portable", "wing": "wing"}

// mslrOnly are the flags that only those styles read.
var mslrOnly = []string{"yaw", "cell-color", "frame-color", "base-color"}

// mslrFlags are those styles' own flags.
type mslrFlags struct {
	yaw        float64
	cellColor  string
	frameColor string
	baseColor  string
}

func (f *mslrFlags) define(fs *flag.FlagSet) {
	defaults := authormeshsplit.DefaultMeshSolarOptions()
	fs.Float64Var(&f.yaw, "yaw", defaults.Yaw, "with -style panel-row, tracker, rooftop, portable or wing, azimuth `rotation` in degrees for the tracker (-180..180)")
	fs.StringVar(&f.cellColor, "cell-color", "", "with -style panel-row, tracker, rooftop, portable or wing, photovoltaic silicon cell `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&f.frameColor, "frame-color", "", "with -style panel-row, tracker, rooftop, portable or wing, aluminum/frame rail `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&f.baseColor, "base-color", "", "with -style panel-row, tracker, rooftop, portable or wing, concrete/steel/hull base `color` in #RRGGBB hex (empty uses style default)")
}

// mslrArgs are the solar array flags those styles read besides their own.
type mslrArgs struct {
	style  string
	panels int
	tilt   float64
	out    string
	asJSON bool
	flags  mslrFlags
}

// mslrRun builds -style panel-row, tracker, rooftop, portable or wing with those builds' own defaults for the flags left unset: 3 panels tilted 30 degrees.
func mslrRun(a *clikit.IO, set map[string]bool, v mslrArgs) error {
	for _, name := range []string{"width", "depth", "height", "material", "lit", "seed", "deploy"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	defaults := authormeshsplit.DefaultMeshSolarOptions()
	panels := mslraPick(set, "panels", v.panels, defaults.Panels)
	tilt := mslraPick(set, "tilt", v.tilt, defaults.Tilt)
	yaw := v.flags.yaw

	if panels < 1 || panels > 6 {
		return clikit.Usagef("-panels must be in [1, 6] with -style %s, got %d", v.style, panels)
	}
	if math.IsNaN(tilt) || math.IsInf(tilt, 0) || tilt < 0 || tilt > 75 {
		return clikit.Usagef("-tilt must be finite and in [0, 75] with -style %s, got %v", v.style, tilt)
	}
	if math.IsNaN(yaw) || math.IsInf(yaw, 0) || yaw < -180 || yaw > 180 {
		return clikit.Usagef("-yaw must be finite and in [-180, 180], got %v", yaw)
	}

	opts := authormeshsplit.MeshSolarOptions{
		Style:      mslrStyles[v.style],
		Panels:     panels,
		Tilt:       tilt,
		Yaw:        yaw,
		CellColor:  v.flags.cellColor,
		FrameColor: v.flags.frameColor,
		BaseColor:  v.flags.baseColor,
	}

	rep, err := authormeshsplit.WriteMeshSolarGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mslrResult{
		Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshsolararray"},
		MeshSolarReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, panels=%d, tilt=%.1f, yaw=%.1f, verts=%d, tris=%d, mats=%d)\n",
			rep.Output, rep.Style, rep.Panels, rep.Tilt, rep.Yaw, rep.Vertices, rep.Triangles, len(rep.Materials))
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mslraPick[T any](set map[string]bool, name string, flagValue, styleDefault T) T {
	if set[name] {
		return flagValue
	}
	return styleDefault
}
