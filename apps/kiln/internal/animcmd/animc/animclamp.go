package animc

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var AnimclampCommand = &clikit.Command{
	Name:    "animclamp",
	Args:    "<model" + clikit.ModelArgExts + ">",
	Summary: "Clamp glTF/GLB animation translations, bone rotation angles, scales, and morph weights within limits; to stack limits with other curve modifiers or keep them to a frame range use kiln fcurve",
	Define:  aclpDefine,
}

type aclpResult struct {
	clikit.Result
	*animslice.AnimClampReport
}

func aclpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		clip         string
		mask         string
		minX, maxX   float64
		minY, maxY   float64
		minZ, maxZ   float64
		maxRot       float64
		minScale     float64
		maxScale     float64
		clampWeights bool
		out          string
		asJSON       bool
	)
	fs.StringVar(&clip, "clip", "", "target animation clip `name` or 0-based index (all clips when omitted)")
	fs.StringVar(&mask, "joints", "", "comma-separated case-insensitive joint `globs` (* any run, ? one character; an exact name matches itself) naming the target nodes (all nodes when omitted)")
	fs.Float64Var(&minX, "min-x", 0, "minimum translation X `bound`")
	fs.Float64Var(&maxX, "max-x", 0, "maximum translation X `bound`")
	fs.Float64Var(&minY, "min-y", 0, "minimum translation Y `bound` (e.g. 0 to clamp feet above the floor)")
	fs.Float64Var(&maxY, "max-y", 0, "maximum translation Y `bound`")
	fs.Float64Var(&minZ, "min-z", 0, "minimum translation Z `bound`")
	fs.Float64Var(&maxZ, "max-z", 0, "maximum translation Z `bound`")
	fs.Float64Var(&maxRot, "max-rot", 0, "maximum bone rotation angle from identity in `degrees` (> 0)")
	fs.Float64Var(&minScale, "min-scale", 0, "minimum scale component `bound` (> 0)")
	fs.Float64Var(&maxScale, "max-scale", 0, "maximum scale component `bound` (> 0)")
	fs.BoolVar(&clampWeights, "clamp-weights", false, "clamp morph target weights to [0, 1]")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("animclamp takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		src, done, err := a.ModelGLB("animclamp", in)
		if err != nil {
			return err
		}
		defer done()
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("animclamp requires -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o %q must end with .glb", out)
		}

		set := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			set[f.Name] = true
		})

		opts := animslice.AnimClampOptions{
			Clip:         clip,
			Mask:         mask,
			MinX:         minX,
			UseMinX:      set["min-x"],
			MaxX:         maxX,
			UseMaxX:      set["max-x"],
			MinY:         minY,
			UseMinY:      set["min-y"],
			MaxY:         maxY,
			UseMaxY:      set["max-y"],
			MinZ:         minZ,
			UseMinZ:      set["min-z"],
			MaxZ:         maxZ,
			UseMaxZ:      set["max-z"],
			MaxRotDeg:    maxRot,
			UseMaxRot:    set["max-rot"],
			MinScale:     minScale,
			UseMinScale:  set["min-scale"],
			MaxScale:     maxScale,
			UseMaxScale:  set["max-scale"],
			ClampWeights: clampWeights,
		}

		checkFinite := func(name string, v float64) error {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return clikit.Usagef("-%s must be finite, got %v", name, v)
			}
			return nil
		}
		if opts.UseMinX {
			if err := checkFinite("min-x", opts.MinX); err != nil {
				return err
			}
		}
		if opts.UseMaxX {
			if err := checkFinite("max-x", opts.MaxX); err != nil {
				return err
			}
		}
		if opts.UseMinX && opts.UseMaxX && opts.MinX > opts.MaxX {
			return clikit.Usagef("-min-x (%v) must be <= -max-x (%v)", opts.MinX, opts.MaxX)
		}
		if opts.UseMinY {
			if err := checkFinite("min-y", opts.MinY); err != nil {
				return err
			}
		}
		if opts.UseMaxY {
			if err := checkFinite("max-y", opts.MaxY); err != nil {
				return err
			}
		}
		if opts.UseMinY && opts.UseMaxY && opts.MinY > opts.MaxY {
			return clikit.Usagef("-min-y (%v) must be <= -max-y (%v)", opts.MinY, opts.MaxY)
		}
		if opts.UseMinZ {
			if err := checkFinite("min-z", opts.MinZ); err != nil {
				return err
			}
		}
		if opts.UseMaxZ {
			if err := checkFinite("max-z", opts.MaxZ); err != nil {
				return err
			}
		}
		if opts.UseMinZ && opts.UseMaxZ && opts.MinZ > opts.MaxZ {
			return clikit.Usagef("-min-z (%v) must be <= -max-z (%v)", opts.MinZ, opts.MaxZ)
		}
		if opts.UseMaxRot {
			if err := checkFinite("max-rot", opts.MaxRotDeg); err != nil {
				return err
			}
			if opts.MaxRotDeg <= 0 {
				return clikit.Usagef("-max-rot must be > 0, got %v", opts.MaxRotDeg)
			}
		}
		if opts.UseMinScale {
			if err := checkFinite("min-scale", opts.MinScale); err != nil {
				return err
			}
			if opts.MinScale <= 0 {
				return clikit.Usagef("-min-scale must be > 0, got %v", opts.MinScale)
			}
		}
		if opts.UseMaxScale {
			if err := checkFinite("max-scale", opts.MaxScale); err != nil {
				return err
			}
			if opts.MaxScale <= 0 {
				return clikit.Usagef("-max-scale must be > 0, got %v", opts.MaxScale)
			}
		}
		if opts.UseMinScale && opts.UseMaxScale && opts.MinScale > opts.MaxScale {
			return clikit.Usagef("-min-scale (%v) must be <= -max-scale (%v)", opts.MinScale, opts.MaxScale)
		}
		if !opts.UseMinX && !opts.UseMaxX && !opts.UseMinY && !opts.UseMaxY && !opts.UseMinZ && !opts.UseMaxZ &&
			!opts.UseMaxRot && !opts.UseMinScale && !opts.UseMaxScale && !opts.ClampWeights {
			return clikit.Usagef("animclamp requires at least one limit flag (-min-x/-max-x/-min-y/-max-y/-min-z/-max-z, -max-rot, -min-scale/-max-scale, or -clamp-weights)")
		}

		doc := aclpResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "animclamp"},
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.Result, err)
		}

		rep, err := animslice.ClampAnimGLB(src, out, opts)
		if err != nil {
			return fail(err)
		}
		rep.Input = in

		doc.AnimClampReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "animclamp: clips=%d/%d channels=%d clamped=%d (pos=%d rot=%d scale=%d weights=%d) maxCorr=%.4g\n",
				rep.ClipsProcessed, rep.TotalAnimations, rep.ChannelsInspected, rep.KeyframesClamped,
				rep.TranslationsClamped, rep.RotationsClamped, rep.ScalesClamped, rep.WeightsClamped,
				rep.MaxCorrection)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
