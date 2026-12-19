package climatops

import (
	"flag"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

var FcurveCommand = &cliassemble2.Command{
	Name:    "fcurve",
	Args:    "<input.glb>",
	Summary: "Stack Blender Graph Editor F-curve modifiers (stepped, noise, cycles, generator) on glTF animation channels and bake them",
	Define:  fcurveDefine,
}

type fcurveResult struct {
	clicore.JSONResult
	*animrootmotion.FCurveStackReport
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
		mods   fcurveMods
		clip   string
		node   string
		paths  string
		fps    float64
		end    float64
		seed   int64
		out    string
		asJSON bool
	)
	fs.Var(&mods, "mod", "modifier `spec` kind[:key=value,...], repeatable and applied top to bottom: stepped:step=2,offset=0; noise:scale=1,strength=1,phase=1,offset=0,depth=0; cycles:mode=repeat|offset|mirror (or before=,after= with none),count=0; generator:c0=0,c1=1,...,c9,additive=false,index (frame-number polynomial; coefficients given replace the default y=frame); every kind also takes influence=1 and a start=,end= frame range with blendin=,blendout=")
	fs.StringVar(&clip, "clip", "", "animation clip `name` to modify (all clips when omitted)")
	fs.StringVar(&node, "node", "*", "node name `glob` selecting the channels to modify")
	fs.StringVar(&paths, "path", "all", "comma-separated channel `paths`: translation, rotation, scale, weights or all")
	fs.Float64Var(&fps, "fps", 0, "bake `rate` in frames per second, which also sets the frame unit of step, scale and offset (0 infers it from the clip's keys, else 30)")
	fs.Float64Var(&end, "end", 0, "extend the bake to this time in `seconds` so cycles repeat past the clip's end")
	fs.Int64Var(&seed, "seed", 0, "noise `seed`")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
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
		if _, err := path.Match(node, ""); err != nil {
			return clicore.Usagef("-node %q is not a valid glob: %v", node, err)
		}
		if _, err := animrootmotion.ParseFCurvePaths(paths); err != nil {
			return clicore.Usagef("-path: %v", err)
		}
		if fps != 0 && (math.IsNaN(fps) || fps < 1 || fps > 240) {
			return clicore.Usagef("-fps must be 0 or between 1 and 240, got %v", fps)
		}
		if math.IsNaN(end) || math.IsInf(end, 0) || end < 0 {
			return clicore.Usagef("-end must be a time >= 0, got %v", end)
		}

		doc := fcurveResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "fcurve"}}
		rep, err := animrootmotion.ApplyFCurveStackGLB(in, out, animrootmotion.FCurveStackOptions{
			Clip:      clip,
			Node:      node,
			Paths:     paths,
			FPS:       fps,
			End:       end,
			Seed:      seed,
			Modifiers: parsed,
		})
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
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
