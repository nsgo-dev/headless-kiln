package clitexpack

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var ViewmodelCommand = &cliassemble2.Command{
	Name:    "viewmodel",
	Args:    "[<model.glb>]",
	Summary: "Build a first-person shooter's viewmodel from a rigged humanoid facing +Z, or from template arms: the arms cut off and capped, re-rooted under a camera bone at the eye, a weapon socket on the right hand with a left-hand IK target and an optional weapon, and idle, walk, aim-down-sights and reload clips",
	Define:  defineViewmodel,
}

type ViewmodelResult struct {
	clicore.JSONResult
	Input  string `json:"input,omitempty"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	*authormeshislands.ViewmodelReport
}

func defineViewmodel(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out, eye, hip, sight, weapon, grip string
		shoulders, reload, asJSON          bool
		cut, fov, adsDistance              float64
		fps                                int
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb) (default out/<name>-viewmodel.glb, or out/viewmodel.glb for the template arms)")
	fs.BoolVar(&shoulders, "shoulders", false, "keep the clavicles as a shoulder stub and cut across them instead of across the upper arms")
	fs.Float64Var(&cut, "cut", authormeshislands.DefaultViewmodelCut, "how far along the upper arm (or, with -shoulders, the clavicle) to cut, as a `fraction` from its joint toward the next")
	fs.StringVar(&eye, "eye", "", "the camera bone's position as `x,y,z` metres in the model's frame (default between the eye bones, else 8 cm above and 9 cm in front of the head joint)")
	fs.Float64Var(&fov, "fov", authormeshislands.DefaultViewmodelFOV, "the vertical field of view hint in `degrees` the viewmodel camera renders at, written to its glTF camera")
	fs.StringVar(&hip, "hip", "", fmt.Sprintf("where the weapon socket sits when held at the hip, `x,y,z` metres in camera space (+X right, +Y up, -Z forward; default %s)", vmFmt(authormeshislands.DefaultViewmodelHip)))
	fs.StringVar(&sight, "sight", "", fmt.Sprintf("the sight point the ads clips put on the camera's forward axis, `x,y,z` metres in socket space (+Z along the barrel, +Y up; default the weapon's socket_sight node, else %s)", vmFmt(authormeshislands.DefaultViewmodelSight)))
	fs.Float64Var(&adsDistance, "ads-distance", authormeshislands.DefaultViewmodelADSDistance, "how far in front of the eye the sight sits when aiming, in `metres`")
	fs.StringVar(&weapon, "weapon", "", "attach the weapon `file` (.glb) at the socket, its socket_grip node in the right hand and +Z along the barrel; its socket_sight node sets the sight and the -grip node the left hand's grip")
	fs.StringVar(&grip, "grip", authormeshislands.DefaultViewmodelForegrip, "the weapon's `node` the left hand's IK holds")
	fs.BoolVar(&reload, "reload", false, "add a placeholder reload clip: the weapon tilts and the left hand drops to the magazine and back, with mag_out and mag_in events")
	fs.IntVar(&fps, "fps", authormeshislands.DefaultViewmodelFPS, "clip sample `rate`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("viewmodel takes at most one .glb file, got %d arguments", len(args))
		}
		o := authormeshislands.ViewmodelOptions{Shoulders: shoulders, Cut: cut, FOV: fov, ADSDistance: adsDistance, Grip: grip, Reload: reload, FPS: fps}
		for _, v := range []struct {
			name, s string
			dst     **[3]float64
		}{{"eye", eye, &o.Eye}, {"hip", hip, &o.Hip}, {"sight", sight, &o.Sight}} {
			if v.s == "" {
				continue
			}
			p, err := clispatial.ParseVec3CSV(v.s)
			if err != nil {
				return clicore.Usagef("-%s: %v", v.name, err)
			}
			*v.dst = &p
		}
		doc := ViewmodelResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "viewmodel", Diagnostics: []diag.Diagnostic{}}}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		var in []byte
		name := "viewmodel"
		if len(args) == 1 {
			doc.Input = args[0]
			if !strings.EqualFold(filepath.Ext(args[0]), ".glb") {
				return clicore.Usagef("viewmodel takes a .glb file, got %q", args[0])
			}
			var err error
			if in, err = os.ReadFile(args[0]); err != nil {
				return fail(err)
			}
			name = strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0])) + "-viewmodel"
		}
		if weapon != "" {
			var err error
			if o.Weapon, err = os.ReadFile(weapon); err != nil {
				return fail(err)
			}
		}
		if out == "" {
			out = filepath.Join("out", name+".glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		data, rep, err := authormeshislands.BuildViewmodel(in, o)
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return fail(err)
		}
		doc.Output, doc.Bytes, doc.ViewmodelReport = out, len(data), &rep
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "viewmodel of %s: %d joints under %s, %d triangles, %d seams capped -> %s (%d bytes)\n", rep.Source, len(rep.Joints), authormeshislands.ViewmodelCameraBone, rep.Triangles, rep.SeamLoops, out, len(data))
			for _, c := range rep.Clips {
				fmt.Fprintf(w, "  %-7s %.2f s, %d frames, hands within %.1f mm (right) and %.1f mm (left)\n", c.Name, c.Duration, c.Frames, 1000*c.RightError, 1000*c.LeftError)
			}
			fmt.Fprintf(w, "render at a %.0f deg vertical FOV, near %.2f m, in its own pass without shadows\n", rep.FOV, rep.Near)
			for _, n := range rep.Notes {
				fmt.Fprintf(w, "note: %s\n", n)
			}
		})
	}
}

func vmFmt(v [3]float64) string { return fmt.Sprintf("%g,%g,%g", v[0], v[1], v[2]) }
