package climatops

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var FcurveCommand = &cliassemble2.Command{
	Name:    "fcurve",
	OutExts: []string{".glb", ""},
	Args:    "<input.glb> | -engine nsgo -key <curve>...",
	Summary: "Smooth, limit, loop, hold, add noise to or fade the curves of a clip, stacking Blender Graph Editor F-curve modifiers (stepped, noise, cycles, generator, smooth, limits, envelope) on glTF animation channels and baking them, or write keyed curves as NSGo Game curve resources; for one plain pass use kiln animsmooth, kiln animclamp or kiln animsnap, and to close a loop's seam kiln animloop",
	Define:  fcurveDefine,
}

type fcurveResult struct {
	clicore.JSONResult
	*animrootmotion.FCurveStackReport
	Curves []animrootmotion.NSGoCurveReport `json:"curves,omitempty"`
}

// fcurveMods collects repeatable -mod flags in order.
type fcurveMods []string

func (m *fcurveMods) String() string { return strings.Join(*m, " ") }

func (m *fcurveMods) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func fcurveDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		mods          fcurveMods
		clip          string
		node          string
		mask, mapFile string
		maskChildren  bool
		paths         string
		fps           float64
		end           float64
		seed          int64
		out           string
		export        string
		keys          fcurveMods
		asJSON        bool
	)
	fs.Var(&mods, "mod", "modifier `spec` kind[:key=value,...], repeatable and applied top to bottom: stepped:step=2,offset=0; noise:scale=1,strength=1,phase=1,offset=0,depth=0; cycles:mode=repeat|offset|mirror (or before=,after= with none),count=0; generator:c0=0,c1=1,...,c9,additive=false,index (frame-number polynomial; coefficients given replace the default y=frame); smooth:iterations=1,window=5 (Gaussian passes over a window of frames, the first and last frame kept); limits:min=,max=,minx=,maxx=,miny=,maxy=,minz=,maxz= (clamps every component or one, a rotation as intrinsic XYZ Euler angles in degrees); envelope:keys=0:0/10:1 (frame:weight pairs, scaling the change from the rest pose); every kind also takes influence=1 and a start=,end= frame range with blendin=,blendout=")
	fs.StringVar(&clip, "clip", "", "animation clip `name` or 0-based index to modify (all clips when omitted)")
	fs.StringVar(&node, "joints", "*", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the nodes whose channels to modify")
	fs.StringVar(&mask, "mask", "", "modify the channels of these bones in place of -joints: a preset (upper_body, lower_body, arms, head, spine) or comma-separated bone `names` with all their descendants")
	fs.BoolVar(&maskChildren, "mask-children", true, "expand the bone names in -mask to their descendants")
	fs.StringVar(&mapFile, "map", "auto", "bone map a -mask preset finds the bones with: auto, or a boneMap YAML `file` mapping humanoid roles to the rig's bones")
	fs.StringVar(&paths, "channels", "all", "comma-separated channel `paths`: translation, rotation, scale, weights or all")
	fs.Float64Var(&fps, "fps", 0, "bake `rate` in frames per second, which also sets the frame unit of step, scale and offset (0 infers it from the clip's keys, else 30)")
	fs.Float64Var(&end, "end", 0, "extend the bake to this time in `seconds` so cycles repeat past the clip's end, with the clip's events in each")
	fs.Int64Var(&seed, "seed", 0, "noise `seed`")
	fs.StringVar(&out, "o", "", "output `file` (.glb), or with -engine the directory the curve files go in, required")
	fs.StringVar(&export, "engine", "", "write the -key curves for this `engine` instead of editing a .glb: nsgo, an NSGo Game curve resource <name>.curve.yaml in -o per curve, its linear, constant, bezier and shared easing segments and a trailing endless cycles key for key, the rest baked at -fps")
	fs.Var(&keys, "key", "with -engine, a keyed scalar `curve` (repeatable): '<name> = <t>:<value>[@<ease>]; ... [| <modifier>]...', as matanim's -key with a file name for the target, e.g. 'jump = 0:0; 0.3:1@bezier; 1:0 | cycles'; -mod modifiers follow each curve's own")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if export != "" || len(keys) > 0 {
			return fcurveExport(a, fs, args, export, keys, mods, fps, end, seed, out, asJSON)
		}
		if len(args) != 1 {
			return clicore.Usagef("fcurve takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("fcurve input %q must be a .glb file", in)
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("fcurve requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if len(mods) == 0 {
			return clicore.Usagef("fcurve requires at least one -mod, e.g. -mod stepped:step=2")
		}
		parsed := make([]animrootmotion.FCurveModifier, 0, len(mods))
		for _, spec := range mods {
			m, err := animrootmotion.ParseFCurveModifier(spec)
			if err != nil {
				return clicore.Usagef("-mod: %v", err)
			}
			parsed = append(parsed, m)
		}
		if _, err := animrootmotion.ParseFCurvePaths(paths); err != nil {
			return clicore.Usagef("-channels: %v", err)
		}
		if fps != 0 && (math.IsNaN(fps) || fps < 1 || fps > 240) {
			return clicore.Usagef("-fps must be 0 or between 1 and 240, got %v", fps)
		}
		if math.IsNaN(end) || math.IsInf(end, 0) || end < 0 {
			return clicore.Usagef("-end must be a time >= 0, got %v", end)
		}

		if mask == "" && (clicore.FlagSet(fs, "mask-children") || clicore.FlagSet(fs, "map")) {
			return clicore.Usagef("-mask-children and -map go with -mask")
		}
		if mask != "" {
			if clicore.FlagSet(fs, "joints") {
				return clicore.Usagef("-mask and -joints both pick the nodes; give one")
			}
			node = ""
		}

		doc := fcurveResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "fcurve"}}
		bm, d, err := clispatial.LoadBoneMap(mapFile)
		if d != nil {
			doc.Diagnostics = append(doc.Diagnostics, *d)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		rep, err := animrootmotion.ApplyFCurveStackGLB(in, out, animrootmotion.FCurveStackOptions{
			Clip:         clip,
			Node:         node,
			Mask:         mask,
			MaskChildren: maskChildren,
			Map:          bm,
			Paths:        paths,
			FPS:          fps,
			End:          end,
			Seed:         seed,
			Modifiers:    parsed,
		})
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.FCurveStackReport = &rep
		if !asJSON {
			for _, c := range rep.Clips {
				fmt.Fprintf(a.Stdout, "fcurve: %s channels=%d keys=%d fps=%g range=%g-%gs\n", c.Name, c.Channels, c.Keys, c.FPS, c.Start, c.End)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// fcurveExport is kiln fcurve -engine nsgo: each -key curve written as an NSGo Game curve resource.
func fcurveExport(a *cliassemble2.App, fs *flag.FlagSet, args []string, export string, keys, mods fcurveMods, fps, end float64, seed int64, out string, asJSON bool) error {
	if !strings.EqualFold(strings.TrimSpace(export), "nsgo") {
		return clicore.Usagef("-engine must be nsgo, got %q", export)
	}
	if len(keys) == 0 {
		return clicore.Usagef("-engine nsgo needs at least one -key curve, e.g. -key 'jump = 0:0; 0.3:1@bezier; 1:0'")
	}
	if len(args) != 0 {
		return clicore.Usagef("fcurve -engine takes its curves from -key, not %q", args[0])
	}
	var glbOnly []string
	fs.Visit(func(f *flag.Flag) {
		if slices.Contains([]string{"clip", "joints", "channels", "mask", "mask-children", "map"}, f.Name) {
			glbOnly = append(glbOnly, "-"+f.Name)
		}
	})
	if len(glbOnly) > 0 {
		return clicore.Usagef("%s select glTF channels and do not apply to -engine", strings.Join(glbOnly, ", "))
	}
	if strings.TrimSpace(out) == "" {
		return clicore.Usagef("fcurve -engine needs -o <directory>")
	}
	if err := clikit.CheckFolderFlag("o", out); err != nil {
		return err
	}
	if fps != 0 && (math.IsNaN(fps) || fps < 1 || fps > 240) {
		return clicore.Usagef("-fps must be 0 or between 1 and 240, got %v", fps)
	}
	if math.IsNaN(end) || math.IsInf(end, 0) || end < 0 {
		return clicore.Usagef("-end must be a time >= 0, got %v", end)
	}
	opts := animrootmotion.NSGoCurveOptions{FPS: fps, End: end, Seed: seed}
	for _, spec := range mods {
		m, err := animrootmotion.ParseFCurveModifier(spec)
		if err != nil {
			return clicore.Usagef("-mod: %v", err)
		}
		opts.Modifiers = append(opts.Modifiers, m)
	}
	curves := make([]animrootmotion.MatAnimCurve, 0, len(keys))
	for _, rule := range keys {
		c, err := animrootmotion.ParseCurveKey(rule)
		if err != nil {
			return clicore.Usagef("-key: %v", err)
		}
		curves = append(curves, c)
	}
	doc := fcurveResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "fcurve"}}
	reps, err := animrootmotion.WriteNSGoCurves(out, curves, opts)
	doc.Curves = reps
	if err != nil {
		return a.Fail(asJSON, &doc, &doc.JSONResult, err)
	}
	if !asJSON {
		for _, r := range reps {
			how := "exact"
			if !r.Exact {
				how = "baked: " + strings.Join(r.Baked, "; ")
			}
			fmt.Fprintf(a.Stdout, "%s: keys=%d extrapolate=%s max error %.3g over %g-%gs (%s)\n", r.File, r.Keys, r.Extrapolate, r.MaxError, r.SampleStart, r.SampleEnd, how)
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
