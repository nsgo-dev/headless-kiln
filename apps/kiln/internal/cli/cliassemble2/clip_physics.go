package cliassemble2

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animphysics"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// physicsFlags are the flags of kiln clip physics that no other operation takes.
type physicsFlags struct {
	gravity, mass           float64
	ragdoll, only, strength string
}

func (f *physicsFlags) Register(fs *flag.FlagSet) {
	fs.Float64Var(&f.gravity, "gravity", animphysics.DefaultGravity, "physics: the downward `acceleration` in m/s^2 a flight's centre of mass falls with")
	fs.Float64Var(&f.mass, "mass", 0, "physics: the character's total mass in `kg`, shared among the segments as kiln collision -ragdoll shares it (default 70, or the -ragdoll file's)")
	fs.StringVar(&f.ragdoll, "ragdoll", "", "physics: a *.ragdoll.yaml `file` from kiln collision -ragdoll whose bodies and masses are the segments (default fitted to the rest skin)")
	fs.StringVar(&f.only, "only", "", "physics: comma-separated `corrections` to make, of ballistic, momentum, balance, smooth and contacts (default all)")
	fs.StringVar(&f.strength, "strength", "", "physics: how strongly the corrections apply, one `value` in 0..1 for all or name=value pairs such as balance=0.5,smooth=0 (default 1)")
}

// run is kiln clip physics: it writes in to out with every clip of clips corrected toward physics, and the clips already physical as they were.
func (f *physicsFlags) run(a *App, fs *flag.FlagSet, in, out, mapFile, clips, ground string, blend float64, fps int, asJSON bool) error {
	var wrong []string
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "name" || fl.Name == "springs" || fl.Name == "spring-loop" || fl.Name == "expressions" {
			wrong = append(wrong, "-"+fl.Name)
		}
	})
	if len(wrong) > 0 {
		return clicore.Usagef("clip physics does not take %s: it corrects the clips in place, by name", strings.Join(wrong, ", "))
	}
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return clicore.Usagef("%q must be a .glb rig file", in)
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	if !strings.EqualFold(filepath.Ext(out), ".glb") {
		return clicore.Usagef("-o %q must end with .glb", out)
	}
	o := animphysics.Options{Clips: clicore.SplitClipList(clips), FPS: fps, Gravity: f.gravity, Mass: f.mass, Blend: animphysics.DefaultBlend}
	if ground != "" {
		h, err := strconv.ParseFloat(ground, 64)
		if err != nil || math.IsNaN(h) || math.IsInf(h, 0) {
			return clicore.Usagef("clip physics: -ground must be the ground's height in metres, got %q", ground)
		}
		o.Ground = &h
	}
	if clicore.FlagSet(fs, "blend") {
		if blend < 0 || blend != math.Trunc(blend) || blend > 1000 {
			return clicore.Usagef("clip physics: -blend must be a whole number of frames from 0 to 1000, got %g", blend)
		}
		o.Blend = int(blend)
	}
	s, err := animphysics.ParseStrengths(f.only, f.strength)
	if err != nil {
		return clicore.Usagef("clip physics: %v", err)
	}
	o.Strengths = s
	if err := o.Validate(); err != nil {
		return clicore.Usagef("clip physics: %v", err)
	}
	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: clispatial.ClipPhysics, Input: in}
	fail := func(err error) error {
		return a.Fail(asJSON, &doc, &doc.JSONResult, err)
	}
	bm, d, err := clispatial.LoadBoneMap(mapFile)
	if d != nil {
		doc.Diagnostics = append(doc.Diagnostics, *d)
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	if err != nil {
		return fail(err)
	}
	o.Map = bm
	if f.ragdoll != "" {
		data, err := os.ReadFile(f.ragdoll)
		if err != nil {
			return fail(err)
		}
		if o.Ragdoll, err = clicore.ParseRagdollRig(data); err != nil {
			return fail(fmt.Errorf("-ragdoll %s: %w", f.ragdoll, err))
		}
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := modelfile.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}
	fixed, rep, err := animphysics.Correct(model, o)
	if err != nil {
		return fail(err)
	}
	if len(fixed) > 0 {
		var replaced []string
		if glb, replaced, err = scenecore6.AppendGLBAnimations(glb, fixed); err != nil {
			return fail(err)
		}
		doc.Replaced = replaced
	}
	if err := mediaexr.WriteFile(out, glb); err != nil {
		return fail(err)
	}
	doc.Output, doc.Physics = out, &rep
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (physics: %d of %d clips corrected, %.4g kg)\n", out, len(fixed), len(rep.Clips), rep.Mass)
		for _, c := range rep.Clips {
			flights := 0
			for _, p := range c.Phases {
				if p.Kind == animphysics.PhaseFlight {
					flights++
				}
			}
			fmt.Fprintf(a.Stdout, "  %s: %d flights; COM off its parabola %.4g -> %.4g m, balance outside support %.4g -> %.4g m, momentum drift %.4g -> %.4g kg m^2/s, foot slide %.4g -> %.4g m; root moved up to %.4g m and %.4g deg\n",
				c.Name, flights, c.Before.ComError, c.After.ComError, c.Before.SupportExcursion, c.After.SupportExcursion, c.Before.MomentumDrift, c.After.MomentumDrift, c.Before.FootSlide, c.After.FootSlide, c.MaxRootOffset, c.MaxRootTurn)
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
