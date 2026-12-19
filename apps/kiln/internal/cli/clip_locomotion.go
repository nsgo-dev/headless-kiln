package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
)

// clipLocomotion are the clip operations that generate locomotion transitions.
var clipLocomotion = []string{animcore.GaitTurn, animcore.GaitStart, animcore.GaitStop, animcore.GaitPivot}

func init() {
	// A start, stop or pivot takes the gait's shape flags so it meets the walk or run generated with the same ones.
	shape := []string{"map", "stride", "travel-speed", "cadence", "step-height", "bounce", "arm-swing", "foot-roll", "flat-feet", "sway"}
	clipFlags[animcore.GaitTurn] = []string{"map", "angle", "steps", "from", "sway"}
	clipFlags[animcore.GaitStart] = append([]string{"from", "to"}, shape...)
	clipFlags[animcore.GaitStop] = append([]string{"from", "to"}, shape...)
	clipFlags[animcore.GaitPivot] = append([]string{"gait", "angle", "steps"}, shape...)
}

// locomotionFlags are the flags only the transitions take.
type locomotionFlags struct {
	angle, steps, gait string
}

func (f *locomotionFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.angle, "angle", "90", "turn, pivot: comma-separated `degrees` to turn, positive to the character's left, up to 180 either way, one clip each named by side and angle (turn_l90, turn_r180, pivot_walk_l90)")
	fs.StringVar(&f.steps, "steps", "auto", "turn, pivot: `steps` the turn takes, at least 2, or auto, two for each quarter turn or part of one")
	fs.StringVar(&f.gait, "gait", animcore.GaitWalk, "pivot: the `gait` it changes direction in, walk or run; quadruped: walk, trot, canter, gallop (transverse, as a horse's), rotary_gallop (as a dog's), idle, or auto, the gait for -travel-speed; creature: a serpent's undulate, a hexapod's tripod, a spider's tetrapod, either's wave, a bird's flap, glide or hop, or idle (default the first the body has)")
}

// transitionReport is one transition clip and what generated it.
type transitionReport struct {
	Clip string `json:"clip"`
	animcore.GaitReport
}

// run is clip turn, start, stop and pivot: each clip generated and added to the rig at out.
func (f *locomotionFlags) run(a *app, fs *flag.FlagSet, op, in, out, name, mapFile string, fps int, g animcore.GaitOptions, from, to, springs, springLoop string, asJSON bool) error {
	set := map[string]bool{}
	fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
	if set["expressions"] {
		return usagef("clip %s does not take -expressions", op)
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
		for _, s := range splitClipList(f.angle) {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil || !(math.Abs(v) > 0 && math.Abs(v) <= 180) {
				return usagef("-angle %q: want degrees above 0 and at most 180 either way", s)
			}
			if !slices.Contains(angles, v) {
				angles = append(angles, v)
			}
		}
		if len(angles) == 0 {
			return usagef("-angle needs at least one angle")
		}
		if f.steps != "auto" {
			n, err := strconv.Atoi(f.steps)
			if err != nil || n < 2 || n > 64 {
				return usagef("-steps must be auto or 2 to 64, got %q", f.steps)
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
		return usagef("clip %s: the standing pose must be idle or idle_alt, got %q", op, g.Stand)
	}
	if g.Gait != "" && g.Gait != animcore.GaitWalk && g.Gait != animcore.GaitRun {
		return usagef("clip %s: the gait must be walk or run, got %q", op, g.Gait)
	}
	if name != "" && len(angles) > 1 {
		return usagef("clip %s names each of several -angle clips by its angle, so it does not take -name", op)
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	doc := clipResult{result: result{Version: jsonVersion, Command: "clip"}, Op: op, Input: in}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	bm, d, err := loadBoneMap(mapFile)
	if d != nil {
		doc.Diagnostics = append(doc.Diagnostics, *d)
		return a.finish(asJSON, &doc, &doc.result)
	}
	if err != nil {
		return fail(err)
	}
	g.Map = bm
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := gltf.Load(glb, nil)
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
		if springs != animbvh.SpringsOff {
			// A transition is a one-shot, its springs settling from rest unless -spring-loop yes.
			sp, ds := (*animbvh.SpringReport)(nil), []diag.Diagnostic(nil)
			an, sp, ds, err = bakeClipSprings(model, an, springLoop == "yes", bm, springs, in, false)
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
		doc.Transitions = append(doc.Transitions, transitionReport{Clip: an.Name, GaitReport: rep})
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
		fmt.Fprintf(a.stdout, "%s (%s)\n", out, strings.Join(lines, "; "))
	}
	return a.finish(asJSON, &doc, &doc.result)
}
