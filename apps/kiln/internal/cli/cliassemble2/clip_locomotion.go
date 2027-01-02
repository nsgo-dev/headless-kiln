package cliassemble2

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// locomotionFlags are the flags only the transitions take.
type locomotionFlags struct {
	angle, steps, gait string
}

func (f *locomotionFlags) Register(fs *flag.FlagSet) {
	fs.StringVar(&f.angle, "angle", "90", "turn, pivot: comma-separated `degrees` to turn, positive to the character's left, up to 180 either way, one clip each named by side and angle (turn_l90, turn_r180, pivot_walk_l90)")
	fs.StringVar(&f.steps, "steps", "auto", "turn, pivot: `steps` the turn takes, at least 2, or auto, two for each quarter turn or part of one")
	fs.StringVar(&f.gait, "gait", animcore.GaitWalk, "pivot: the `gait` it changes direction in, walk or run; quadruped: walk, trot, canter, gallop (transverse, as a horse's), rotary_gallop (as a dog's), idle, or auto, the gait for -travel-speed; creature: a serpent's undulate, a hexapod's tripod, a spider's tetrapod, either's wave, a bird's flap, glide or hop, or take-off or land where its flight feathers have bones, or idle (default the first the body has)")
}

// run is clip turn, start, stop and pivot: each clip generated and added to the rig at out.
func (f *locomotionFlags) Run(a *App, fs *flag.FlagSet, op, in, out, name, mapFile string, fps int, g animcore.GaitOptions, from, to, springs, springLoop string, asJSON bool) error {
	set := map[string]bool{}
	fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
	if set["expressions"] {
		return clicore.Usagef("clip %s does not take -expressions", op)
	}
	if !set["from"] {
		from = ""
	}
	if !set["to"] {
		to = ""
	}
	g.Kind, g.Map, g.FPS, g.Cycles, g.Duration = op, nil, fps, 1, 0
	angles := []float64{0}
	switch op {
	case animcore.GaitTurn, animcore.GaitPivot:
		angles = angles[:0]
		for _, s := range clicore.SplitClipList(f.angle) {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil || !(math.Abs(v) > 0 && math.Abs(v) <= 180) {
				return clicore.Usagef("-angle %q: want degrees above 0 and at most 180 either way", s)
			}
			if !slices.Contains(angles, v) {
				angles = append(angles, v)
			}
		}
		if len(angles) == 0 {
			return clicore.Usagef("-angle needs at least one angle")
		}
		if f.steps != "auto" {
			n, err := strconv.Atoi(f.steps)
			if err != nil || n < 2 || n > 64 {
				return clicore.Usagef("-steps must be auto or 2 to 64, got %q", f.steps)
			}
			g.Steps = n
		}
		g.Stand, g.Gait = from, f.gait
	case animcore.GaitStart:
		g.Stand, g.Gait = from, to
	case animcore.GaitStop:
		g.Gait, g.Stand = from, to
	}
	if g.Stand != "" && g.Stand != animcore.GaitIdle && g.Stand != animcore.GaitIdleAlt {
		return clicore.Usagef("clip %s: the standing pose must be idle or idle_alt, got %q", op, g.Stand)
	}
	if g.Gait != "" && g.Gait != animcore.GaitWalk && g.Gait != animcore.GaitRun {
		return clicore.Usagef("clip %s: the gait must be walk or run, got %q", op, g.Gait)
	}
	if name != "" && len(angles) > 1 {
		return clicore.Usagef("clip %s names each of several -angle clips by its angle, so it does not take -name", op)
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	doc := clispatial.ClipResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clip"}, Op: op, Input: in}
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
	g.Map = bm
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := modelfile.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}
	var anims []scenecore4.GLBNodeAnimation
	var lines []string
	for _, angle := range angles {
		g.Angle = angle
		an, rep, err := animbvh.Gait(model, g)
		if err != nil {
			return fail(err)
		}
		an.Name = name
		if an.Name == "" {
			an.Name = animcore.TransitionName(op, g.Gait, angle)
		}
		summary := fmt.Sprintf("%.4g s, %d frames, plant error %.2g m", rep.Duration, rep.Frames, rep.PlantError)
		if rep.Steps > 0 {
			summary += fmt.Sprintf(", %d steps", rep.Steps)
		}
		if rep.Distance > 0 {
			summary += fmt.Sprintf(", %.4g m travelled", rep.Distance)
		}
		summary += rep.Face.Summary()
		if springs != animbvh.SpringsOff {
			// A transition is a one-shot, its springs settling from rest unless -spring-loop yes.
			sp, ds := (*animbvh.SpringReport)(nil), []diag.Diagnostic(nil)
			an, sp, ds, err = clispatial.BakeClipSprings(model, an, springLoop == "yes", bm, springs, in, false)
			if len(anims) == 0 {
				doc.Diagnostics = append(doc.Diagnostics, ds...)
			}
			if err != nil {
				return fail(err)
			}
			if sp != nil {
				doc.Springs = sp
				summary += fmt.Sprintf(", %d spring chains", sp.Chains)
			}
		}
		anims = append(anims, an)
		doc.Transitions = append(doc.Transitions, clispatial.TransitionReport{Clip: an.Name, GaitReport: rep})
		lines = append(lines, fmt.Sprintf("%s: %s", an.Name, summary))
	}
	outBytes, replaced, err := scenecore6.AppendGLBAnimations(glb, anims)
	if err != nil {
		return fail(err)
	}
	if err := mediaexr.WriteFile(out, outBytes); err != nil {
		return fail(err)
	}
	doc.Output, doc.Replaced = out, replaced
	if len(anims) == 1 {
		doc.Clip = anims[0].Name
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%s)\n", out, strings.Join(lines, "; "))
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
