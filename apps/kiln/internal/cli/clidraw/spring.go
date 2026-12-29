package clidraw

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var SpringCommand = &cliassemble2.Command{
	Name:    "spring",
	Args:    "<model.glb>",
	Summary: "Bake damped spring-bone secondary motion (hair, tails, capes, chains, ears, antennas) onto an animated .glb; for a rig with VRM springs, as kiln rig -chains writes, use kiln clip springs, which also keeps them out of the body",
	Define:  defineSpring,
}

type SpringResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	*animrootmotion.SpringBakeReport
}

func defineSpring(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		bonesCSV  string
		preset    string
		clipName  string
		stiffness float64
		damping   float64
		gravity   float64
		windStr   string
		maxAngle  float64
		fps       int
		substeps  int
		loop      bool
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb) with baked spring-bone rotation keyframes (default <stem>.spring.glb)")
	fs.StringVar(&bonesCSV, "joints", "", "comma-separated bone `patterns` (names, substrings, or globs like Tail,Hair_*; default auto-detects secondary-motion chains)")
	fs.StringVar(&preset, "preset", "", "physics `preset`: "+strings.Join(animrootmotion.SpringPresetNames(), ", ")+" (explicit flags override preset values)")
	fs.StringVar(&clipName, "clip", "", "animation clip `name` or 0-based index to bake (the only clip when omitted; required when the model has several)")
	fs.Float64Var(&stiffness, "stiffness", 0.35, "spring restoring stiffness in `0..1`")
	fs.Float64Var(&damping, "damping", 0.25, "velocity damping drag in `0..1`")
	fs.Float64Var(&gravity, "gravity", -9.81, "vertical gravity acceleration along world Y in `m/s^2`")
	fs.StringVar(&windStr, "wind", "", "optional constant world-space wind acceleration `x,y,z` in m/s^2")
	fs.Float64Var(&maxAngle, "max-angle", 45, "maximum angular swing deflection from rest direction in `degrees` (0-180)")
	fs.IntVar(&fps, "fps", 30, fmt.Sprintf("bake sample rate in frames per second `N` (1-%d)", animcore.MaxFPS))
	fs.IntVar(&substeps, "substeps", 4, "fixed physics substeps per frame `N` (1-64)")
	fs.BoolVar(&loop, "loop", true, "for a clip that repeats: play it until the swing does too, carrying the bones along with its travel, and turn out the seam that is left, so the last key equals the first; a clip that does not end upright as it starts, such as a fall, is baked once through, with a loop-seam warning when -loop is given")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("spring takes one animated .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("spring input %q must be a .glb file", in)
		}
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".spring.glb"
		} else if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if strings.TrimSpace(preset) != "" {
			norm := strings.ToLower(strings.TrimSpace(preset))
			valid := false
			for _, p := range animrootmotion.SpringPresetNames() {
				if p == norm {
					valid = true
					break
				}
			}
			if !valid {
				return clicore.Usagef("-preset must be one of %s, got %q", strings.Join(animrootmotion.SpringPresetNames(), ", "), preset)
			}
		}

		if visited["stiffness"] && (math.IsNaN(stiffness) || math.IsInf(stiffness, 0) || stiffness < 0 || stiffness > 1) {
			return clicore.Usagef("-stiffness must be in [0, 1], got %g", stiffness)
		}
		if visited["damping"] && (math.IsNaN(damping) || math.IsInf(damping, 0) || damping < 0 || damping > 1) {
			return clicore.Usagef("-damping must be in [0, 1], got %g", damping)
		}
		if visited["gravity"] && (math.IsNaN(gravity) || math.IsInf(gravity, 0)) {
			return clicore.Usagef("-gravity must be finite, got %g", gravity)
		}
		if visited["max-angle"] && (math.IsNaN(maxAngle) || math.IsInf(maxAngle, 0) || maxAngle < 0 || maxAngle > 180) {
			return clicore.Usagef("-max-angle must be in [0, 180], got %g", maxAngle)
		}
		if fps < 1 || fps > animcore.MaxFPS {
			return clicore.Usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, fps)
		}
		if substeps < 1 || substeps > 64 {
			return clicore.Usagef("-substeps must be between 1 and 64, got %d", substeps)
		}

		var wind [3]float64
		if strings.TrimSpace(windStr) != "" {
			v, err := parseSpringVec3(windStr)
			if err != nil {
				return clicore.Usagef("-wind: %v", err)
			}
			wind = v
		}

		var bones []string
		if strings.TrimSpace(bonesCSV) != "" {
			for _, tok := range strings.Split(bonesCSV, ",") {
				if t := strings.TrimSpace(tok); t != "" {
					bones = append(bones, t)
				}
			}
		}

		opts := animrootmotion.SpringBakeOptions{
			Clip:     clipName,
			Bones:    bones,
			Preset:   preset,
			Wind:     wind,
			FPS:      fps,
			Substeps: substeps,
			Loop:     loop,
		}
		if visited["stiffness"] {
			opts.Stiffness = stiffness
			opts.HasStiffness = true
		}
		if visited["damping"] {
			opts.Damping = damping
			opts.HasDamping = true
		}
		if visited["gravity"] {
			opts.Gravity = gravity
			opts.HasGravity = true
		}
		if visited["max-angle"] {
			opts.MaxAngle = maxAngle
			opts.HasMaxAngle = true
		}

		doc := SpringResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "spring"},
			Input:      in,
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		glb, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}

		outGLB, rep, err := animrootmotion.BakeSpringBones(glb, opts)
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outGLB); err != nil {
			return fail(err)
		}

		doc.Output = out
		doc.SpringBakeReport = &rep
		// Looping is only the default for a clip that plays once, so an open seam is a fault where -loop asked for a closed one.
		if rep.LoopProblem != "" && visited["loop"] {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLoopSeam, Stage: diag.StageAnim, File: in,
				Message: fmt.Sprintf("clip %q does not loop: %s, and the baked bones end %.3g degrees from their first keys", rep.Clip, rep.LoopProblem, rep.OpenDeg),
				Fix:     "drop -loop for a clip that plays once, or close it first with kiln animloop"})
		}

		if !asJSON {
			presetPart := ""
			if rep.Preset != "" {
				presetPart = " preset=" + rep.Preset
			}
			fmt.Fprintf(a.Stdout, "spring: clip=%q%s chains=%d bones=%d frames=%d@%dfps maxDeflection=%.2fdeg looped=%t seam=%.2fdeg\n",
				rep.Clip, presetPart, len(rep.Chains), rep.BonesBaked, rep.Frames, rep.FPS, rep.MaxDeflectionDeg, rep.Looped, rep.SeamDeg)
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func parseSpringVec3(s string) ([3]float64, error) {
	var out [3]float64
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return out, fmt.Errorf("want x,y,z, got %q", s)
	}
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return out, fmt.Errorf("invalid coordinate %q in %q", p, s)
		}
		out[i] = v
	}
	return out, nil
}
