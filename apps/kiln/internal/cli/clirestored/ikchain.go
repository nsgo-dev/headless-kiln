package clirestored

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
)

var IkchainCommand = &cliassemble2.Command{
	Name:    "ikchain",
	Args:    "<input.glb>",
	Summary: "Bake Blender-style Inverse Kinematics constraints on bone chains of any length (tails, tentacles, arms, legs) into a .glb clip; for sliding feet use kiln rigik, to follow a curve kiln splineik, and for other bone constraints kiln clip constrain",
	Define:  ikchainDefine,
}

type ikchainResult struct {
	clicore.JSONResult
	*animrootmotion.IKChainReport
}

func ikchainDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		file    string
		rules   clispatial.ConstraintRuleFlags
		clip    string
		newClip string
		frames  int
		fps     int
		out     string
		asJSON  bool
	)
	fs.StringVar(&file, "iks", "", "YAML or JSON `file` listing IK constraints, solved in order each frame: {name, tip, chain (0 = to the root), useTail, target and pole (a node, [x, y, z] or {path: [{time, point}]}), poleAngle (degrees), iterations, tolerance, weight, rotationWeight, stretch, influence (a number or [{time, value}]), bones: {<bone or *>: {stiffness: {x, y, z}, lock: [x, y, z], limit: {x: [min, max]} (degrees from rest), stretch}}}")
	fs.Var(&rules, "ik", "inline IK `constraint` (repeatable, solved after the -iks file), e.g. 'tip=Hand; chain=3; target=Ball; pole=Elbow; limit=Forearm x:0,150'; useTail=false reaches with the tip's joint and starts the chain at its parent, the default for a tip without a child on a rig whose joints do not point along their bones, as kiln rig fits one, and useTail=true, the default otherwise, with the tip's tail; a target or pole is a node, x,y,z or t:x,y,z|t:x,y,z, influence a number or t:v,t:v")
	fs.StringVar(&clip, "clip", "", "animation `clip` name or 0-based index to sample and write (the only clip when omitted; required when the model has several)")
	fs.StringVar(&newClip, "new-clip", "", "create a clip of this `name` from the rest pose instead, with -frames samples at -fps")
	fs.IntVar(&frames, "frames", 0, "sample `count` of a -new-clip clip")
	fs.IntVar(&fps, "fps", 30, "samples per `second` added to the clip's key times (0 to 240; 0 samples at key times only), also the rate of -new-clip")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("ikchain takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("ikchain input %q must be a .glb file", in)
		}
		if out == "" || !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("ikchain requires -o <output.glb>")
		}
		if fps < 0 || fps > animcore.MaxFPS {
			return clicore.Usagef("-fps must be between 0 and %d, got %d", animcore.MaxFPS, fps)
		}
		if newClip != "" {
			if clip != "" {
				return clicore.Usagef("use -clip or -new-clip, not both")
			}
			if frames < 1 || fps < 1 {
				return clicore.Usagef("-new-clip needs -frames >= 1 and -fps >= 1")
			}
		} else if frames != 0 {
			return clicore.Usagef("-frames applies only to -new-clip")
		}
		if file == "" && len(rules) == 0 {
			return clicore.Usagef("ikchain needs -iks <file> or at least one -ik")
		}
		var cons []animrootmotion.IKConstraint
		if file != "" {
			data, err := os.ReadFile(file)
			if err != nil {
				return clicore.Usagef("-iks: %v", err)
			}
			fromFile, err := animrootmotion.ParseIKChainYAML(data)
			if err != nil {
				return clicore.Usagef("%s: %v", file, err)
			}
			cons = fromFile
		}
		for _, r := range rules {
			c, err := animrootmotion.ParseIKChainRule(r)
			if err != nil {
				return clicore.Usagef("-ik: %v", err)
			}
			cons = append(cons, c)
		}

		doc := ikchainResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "ikchain"}}
		rep, err := animrootmotion.ApplyIKChainsFile(in, out, animrootmotion.IKChainOptions{Clip: clip, NewClip: newClip, Frames: frames, FPS: fps, Constraints: cons})
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.IKChainReport = &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "ikchain: clip=%q constraints=%d frames=%d duration=%.3fs\n", rep.Clip, len(rep.Constraints), rep.Frames, rep.Duration)
			for _, c := range rep.Constraints {
				fmt.Fprintf(a.Stdout, "  %s (%s, %s, %d bones): %d frames solved, max residual %.4g at %.3gs, %d limit hits\n", c.Name, c.Solver, c.Effector, len(c.Bones), c.FramesSolved, c.MaxResidual, c.MaxResidualTime, c.LimitHits)
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
