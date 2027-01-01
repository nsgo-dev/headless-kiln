package clitintmask

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var RootmotionCommand = &cliassemble2.Command{
	Name:    "rootmotion",
	Args:    "<model.glb>",
	Summary: "Extract root motion, convert clips to in-place loops, bake a velocity and yaw rate back onto an in-place clip, or write per-frame XZ velocity and yaw-rate curves from an animated .glb",
	Define:  defineRootMotion,
}

type RootmotionResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Curve  string `json:"curve,omitempty"`
	*animrootmotion.RootMotionCurveManifest
	// Clips holds one manifest per clip with -all, in place of the single manifest.
	Clips []animrootmotion.RootMotionCurveManifest `json:"clips,omitempty"`
}

func defineRootMotion(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		mode       string
		clipName   string
		rootBone   string
		targetRoot string
		lockXZ     bool
		lockX      bool
		lockZ      bool
		lockY      bool
		all        bool
		lockYaw    bool
		fps        float64
		velocity   string
		yawRate    float64
		curveOut   string
		match      string
		asJSON     bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb) for inplace, extract and bake modes (default <stem>.inplace.glb, <stem>.rootmotion.glb or <stem>.baked.glb)")
	fs.StringVar(&mode, "mode", animrootmotion.RootMotionExtInPlace, "processing `mode`: inplace (strip travel), extract (transfer to Root bone), bake (add -velocity and -yaw-rate travel back), or curve (read-only analysis)")
	fs.StringVar(&clipName, "clip", "", "animation clip `name` or 0-based index to process (default every clip, as -all)")
	fs.BoolVar(&all, "all", false, "process every clip in the model, one after another, instead of one -clip (the default without -clip)")
	fs.StringVar(&rootBone, "root-bone", "", "source hips or root bone `name` (default auto-detected via rig bone map)")
	fs.StringVar(&targetRoot, "target-root", "Root", "ground-level root bone `name` created or reused in -mode extract; -mode bake moves it when it is an ancestor of the hips, otherwise the hips")
	fs.BoolVar(&lockXZ, "lock-xz", true, "strip or extract horizontal XZ travel")
	fs.BoolVar(&lockX, "lock-x", false, "strip or extract travel along X only; pair it with -lock-xz=false")
	fs.BoolVar(&lockZ, "lock-z", false, "strip or extract travel along Z only; pair it with -lock-xz=false")
	fs.BoolVar(&lockY, "lock-y", false, "strip or extract vertical Y travel (default false preserves natural walk bounce)")
	fs.BoolVar(&lockYaw, "lock-yaw", false, "strip or extract Y-axis yaw heading rotation")
	fs.Float64Var(&fps, "fps", 0, fmt.Sprintf("optional uniform sample rate in `Hz` (0 keeps original keyframes, max %d)", animcore.MaxFPS))
	fs.StringVar(&velocity, "velocity", "", "bake: world travel `x,y,z` in m/s added to the clip, turning with -yaw-rate")
	fs.Float64Var(&yawRate, "yaw-rate", 0, "bake: heading turn in `degrees` per second added around the hips' starting ground point")
	fs.StringVar(&curveOut, "curve", "", "optional output `file` (.json) for the per-frame velocity and yaw-rate curve manifest")
	fs.StringVar(&match, "match-curves", "", "comma-separated distance-matching `curves` the -curve manifest and -json add to each sample, for engines to match a transition by: distance-to-stop (the hips' ground travel before they come to rest, for stops), distance-from-start (their travel so far, for starts) and remaining-turn (the degrees they still turn, for turns and pivots)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("rootmotion takes one animated .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("rootmotion input %q must be a .glb file", in)
		}

		normMode := strings.ToLower(strings.TrimSpace(mode))
		switch normMode {
		case "", animrootmotion.RootMotionExtInPlace, animrootmotion.RootMotionInPlace:
			normMode = animrootmotion.RootMotionExtInPlace
		case animrootmotion.RootMotionExtExtract:
			normMode = animrootmotion.RootMotionExtExtract
		case animrootmotion.RootMotionExtCurve:
			normMode = animrootmotion.RootMotionExtCurve
		case animrootmotion.RootMotionExtBake:
			normMode = animrootmotion.RootMotionExtBake
		default:
			return clicore.Usagef("-mode must be inplace, extract, bake, or curve, got %q", mode)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		var bakeVel [3]float64
		if normMode == animrootmotion.RootMotionExtBake {
			for _, n := range []string{"lock-xz", "lock-x", "lock-z", "lock-y", "lock-yaw"} {
				if set[n] {
					return clicore.Usagef("-%s cannot be used with -mode bake", n)
				}
			}
			if set["velocity"] {
				v, err := clispatial.ParseVec3CSV(velocity)
				if err != nil {
					return clicore.Usagef("-velocity: %v", err)
				}
				bakeVel = v
			}
			if math.IsNaN(yawRate) || math.IsInf(yawRate, 0) {
				return clicore.Usagef("-yaw-rate must be finite, got %v", yawRate)
			}
			if bakeVel == ([3]float64{}) && yawRate == 0 {
				return clicore.Usagef("-mode bake needs a nonzero -velocity or -yaw-rate")
			}
		} else if set["velocity"] || set["yaw-rate"] {
			return clicore.Usagef("-velocity and -yaw-rate need -mode bake")
		}

		if normMode == animrootmotion.RootMotionExtCurve {
			if out != "" {
				return clicore.Usagef("-o cannot be used with -mode curve; use -curve <motion.json> or -json")
			}
		} else {
			if out == "" {
				suffix := ".inplace.glb"
				switch normMode {
				case animrootmotion.RootMotionExtExtract:
					suffix = ".rootmotion.glb"
				case animrootmotion.RootMotionExtBake:
					suffix = ".baked.glb"
				}
				out = strings.TrimSuffix(in, filepath.Ext(in)) + suffix
			} else if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
		}

		if curveOut != "" && !strings.EqualFold(filepath.Ext(curveOut), ".json") {
			return clicore.Usagef("-curve %q must end with .json", curveOut)
		}
		if fps < 0 || math.IsNaN(fps) || math.IsInf(fps, 0) || fps > float64(animcore.MaxFPS) {
			return clicore.Usagef("-fps must be in [0, %d], got %v", animcore.MaxFPS, fps)
		}

		if all && set["clip"] {
			return clicore.Usagef("-all and -clip are mutually exclusive")
		}

		curves := clicore.SplitClipList(match)
		for _, c := range curves {
			if !slices.Contains(animrootmotion.MatchCurveNames, c) {
				return clicore.Usagef("-match-curves %q: want %s", c, strings.Join(animrootmotion.MatchCurveNames, ", "))
			}
		}

		doc := RootmotionResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "rootmotion"},
			Input:      in,
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		glb, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}

		opts := animrootmotion.RootMotionExtOptions{
			Clip:           clipName,
			Mode:           normMode,
			RootBone:       rootBone,
			TargetRootBone: targetRoot,
			LockXZ:         lockXZ,
			LockX:          lockX,
			LockZ:          lockZ,
			LockY:          lockY,
			LockYaw:        lockYaw,
			FPS:            fps,

			BakeVelocity:         bakeVel,
			BakeYawRateDegPerSec: yawRate,
			MatchCurves:          curves,
		}
		clips := 1
		if all || !set["clip"] {
			src, err := modelfile.Load(glb, nil)
			if err != nil {
				return fail(fmt.Errorf("rootmotion: load glb: %w", err))
			}
			// Without -clip, a model of several clips processes them all, as -all does.
			all = all || len(src.Animations) > 1
			if all {
				clips = max(1, len(src.Animations))
			}
		}
		outGLB := glb
		var manifests []animrootmotion.RootMotionCurveManifest
		for i := range clips {
			if all {
				opts.ClipIndex = i
			}
			processed, m, err := animrootmotion.ProcessGLBRootMotion(outGLB, opts)
			if err != nil {
				return fail(err)
			}
			if normMode != animrootmotion.RootMotionExtCurve {
				outGLB = processed
			}
			manifests = append(manifests, m)
		}
		manifest := manifests[0]

		if normMode != animrootmotion.RootMotionExtCurve {
			if err := mediaexr.WriteFile(out, outGLB); err != nil {
				return fail(err)
			}
			doc.Output = out
		}

		if curveOut != "" {
			var curve any = manifest
			if all {
				curve = manifests
			}
			raw, err := json.MarshalIndent(curve, "", "  ")
			if err != nil {
				return fail(err)
			}
			raw = append(raw, '\n')
			if err := mediaexr.WriteFile(curveOut, raw); err != nil {
				return fail(err)
			}
			doc.Curve = curveOut
		}

		if all {
			doc.Clips = manifests
		} else {
			doc.RootMotionCurveManifest = &manifest
		}

		if !asJSON {
			for _, manifest := range manifests {
				fmt.Fprintf(a.Stdout, "rootmotion: clip=%q mode=%s bone=%s frames=%d dur=%.3fs distXZ=%.4gm avg=%.3gm/s peak=%.3gm/s yaw=%.2fdeg cyclic=%t\n",
					manifest.Clip, manifest.Mode, manifest.RootBone, manifest.Frames, manifest.Duration,
					manifest.TotalDistanceXZ, manifest.AvgSpeedXZ, manifest.PeakSpeedXZ, manifest.TotalYawDeg, manifest.IsCyclicLoop)
				if manifest.BakedDisplacement != nil {
					d := *manifest.BakedDisplacement
					fmt.Fprintf(a.Stdout, "baked onto %s: displacement (%.4g, %.4g, %.4g) m, yaw %.4g deg\n", manifest.BakedBone, d[0], d[1], d[2], yawRate*manifest.Duration)
				}
			}
			if doc.Output != "" {
				fmt.Fprintf(a.Stdout, "wrote %s\n", doc.Output)
			}
			if doc.Curve != "" {
				fmt.Fprintf(a.Stdout, "wrote %s\n", doc.Curve)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
