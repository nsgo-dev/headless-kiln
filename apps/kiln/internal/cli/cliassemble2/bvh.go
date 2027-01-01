package cliassemble2

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

var BvhCommand = &Command{
	Name:    "bvh",
	Args:    "<model" + clicore.ModelArgExts + ">",
	Summary: "Export a skinned model's clip as Blender-style BVH motion capture for mocap and retargeting tools",
	Define:  defineBVH,
}

type BvhResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	*animbvh.BVHExportReport
}

func defineBVH(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		o      animbvh.BVHExportOptions
		out    string
		asJSON bool
	)
	fs.StringVar(&o.Clip, "clip", "", "animation clip `name` or index to write (default the model's only clip)")
	fs.StringVar(&o.Root, "root", "", "skin joint `name` the hierarchy starts at (default the skin's skeleton root)")
	fs.StringVar(&o.RotateMode, "rotate-mode", "ZXY", "rotation channel `order` as the CHANNELS lines list it: native (Blender's ZYX for quaternion bones), XYZ, XZY, YXZ, YZX, ZXY or ZYX")
	fs.BoolVar(&o.RootTransformOnly, "root-transform-only", false, "give position channels to the root only, so the other joints keep their rest offsets")
	fs.StringVar(&o.Unit, "unit", "m", "length `unit` of offsets and positions: m, cm, mm or in")
	fs.Float64Var(&o.Scale, "scale", 1, "global `factor` on every length, on top of -unit")
	fs.Float64Var(&o.FPS, "fps", 30, "sampling `rate` in frames per second (1-240)")
	fs.Float64Var(&o.Start, "start", 0, "first frame's time in `seconds`")
	fs.Float64Var(&o.End, "end", 0, "last frame's time in `seconds` (default the clip's end)")
	fs.StringVar(&out, "o", "", "output `file` (.bvh, default out/<name>-<clip>.bvh)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("bvh takes one model file, got %d arguments", len(args))
		}
		in := args[0]
		if !clicore.IsMeshModel(in) {
			return clicore.Usagef("bvh input %q must be a model file (%s)", in, clicore.ModelArgExts)
		}
		if !slices.Contains(animbvh.BVHRotateModes, o.RotateMode) {
			return clicore.Usagef("-rotate-mode must be one of %s, got %q", strings.Join(animbvh.BVHRotateModes, ", "), o.RotateMode)
		}
		if _, ok := animbvh.BVHUnits[o.Unit]; !ok {
			return clicore.Usagef("-unit must be m, cm, mm or in, got %q", o.Unit)
		}
		if !(o.Scale > 0) || math.IsInf(o.Scale, 0) {
			return clicore.Usagef("-scale must be positive, got %v", o.Scale)
		}
		if !(o.FPS >= 1 && o.FPS <= 240) {
			return clicore.Usagef("-fps must be 1 to 240, got %v", o.FPS)
		}
		if !(o.Start >= 0) || math.IsInf(o.Start, 0) {
			return clicore.Usagef("-start must be non-negative, got %v", o.Start)
		}
		if !(o.End >= 0) || math.IsInf(o.End, 0) || (o.End > 0 && o.End < o.Start) {
			return clicore.Usagef("-end must be 0 (the clip's end) or at least -start, got %v", o.End)
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".bvh") {
			return clicore.Usagef("-o %q must end with .bvh", out)
		}

		doc := BvhResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "bvh"}, Input: in}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		var model *gltf.Document
		glb, converted, err := climesh.ImportGLB(in)
		switch {
		case err != nil:
		case converted:
			model, err = modelfile.Load(glb, nil)
		default:
			model, err = modelfile.LoadFS(os.DirFS(filepath.Dir(in)), filepath.Base(in))
		}
		if err != nil {
			return fail(fmt.Errorf("load %s: %w", in, err))
		}
		data, rep, err := animbvh.ExportBVH(model, o)
		if errors.Is(err, animbvh.ErrBVHExportInput) {
			return clicore.Usagef("%s: %v", in, strings.TrimPrefix(err.Error(), animbvh.ErrBVHExportInput.Error()+": "))
		}
		if err != nil {
			return fail(err)
		}
		if out == "" {
			stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
			clip := strings.Map(func(r rune) rune {
				if r == '-' || r == '.' || r == '_' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
					return r
				}
				return '_'
			}, rep.Clip)
			out = filepath.Join("out", stem+"-"+clip+".bvh")
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return fail(err)
		}
		doc.Output, doc.Bytes, doc.BVHExportReport = out, len(data), &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (clip %s, root %s, %d joints, %d end sites, %d frames at %g fps, %s rotations, %d bytes)\n",
				out, rep.Clip, rep.Root, len(rep.Joints), rep.EndSites, rep.Frames, rep.FPS, rep.RotateMode, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
