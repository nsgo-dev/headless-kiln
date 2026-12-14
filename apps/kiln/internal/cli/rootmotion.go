package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var rootmotionCommand = &command{
	name:    "rootmotion",
	args:    "<model.glb>",
	summary: "Extract root motion, convert clips to in-place loops, or bake per-frame XZ velocity and yaw-rate curves from an animated .glb",
	define:  defineRootMotion,
}

type rootmotionResult struct {
	result
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Curve  string `json:"curve,omitempty"`
	*anim.RootMotionCurveManifest
}

func defineRootMotion(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		mode       string
		clipName   string
		rootBone   string
		targetRoot string
		lockXZ     bool
		lockY      bool
		lockYaw    bool
		fps        float64
		curveOut   string
		asJSON     bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb) for inplace and extract modes (default <stem>.inplace.glb or <stem>.rootmotion.glb)")
	fs.StringVar(&mode, "mode", anim.RootMotionExtInPlace, "processing `mode`: inplace (strip travel), extract (transfer to Root bone), or curve (read-only analysis)")
	fs.StringVar(&clipName, "clip", "", "animation clip `name` to process (default the first clip in the model)")
	fs.StringVar(&rootBone, "root-bone", "", "source hips or root bone `name` (default auto-detected via rig bone map)")
	fs.StringVar(&targetRoot, "target-root", "Root", "ground-level root bone `name` created or reused in -mode extract")
	fs.BoolVar(&lockXZ, "lock-xz", true, "strip or extract horizontal XZ travel")
	fs.BoolVar(&lockY, "lock-y", false, "strip or extract vertical Y travel (default false preserves natural walk bounce)")
	fs.BoolVar(&lockYaw, "lock-yaw", false, "strip or extract Y-axis yaw heading rotation")
	fs.Float64Var(&fps, "fps", 0, fmt.Sprintf("optional uniform sample rate in `Hz` (0 keeps original keyframes, max %d)", anim.MaxFPS))
	fs.StringVar(&curveOut, "curve", "", "optional output `file` (.json) for the per-frame velocity and yaw-rate curve manifest")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("rootmotion takes one animated .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("rootmotion input %q must be a .glb file", in)
		}

		normMode := strings.ToLower(strings.TrimSpace(mode))
		switch normMode {
		case "", anim.RootMotionExtInPlace, anim.RootMotionInPlace:
			normMode = anim.RootMotionExtInPlace
		case anim.RootMotionExtExtract:
			normMode = anim.RootMotionExtExtract
		case anim.RootMotionExtCurve:
			normMode = anim.RootMotionExtCurve
		default:
			return usagef("-mode must be inplace, extract, or curve, got %q", mode)
		}

		if normMode == anim.RootMotionExtCurve {
			if out != "" {
				return usagef("-o cannot be used with -mode curve; use -curve <motion.json> or -json")
			}
		} else {
			if out == "" {
				suffix := ".inplace.glb"
				if normMode == anim.RootMotionExtExtract {
					suffix = ".rootmotion.glb"
				}
				out = strings.TrimSuffix(in, filepath.Ext(in)) + suffix
			} else if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return usagef("-o %q must end with .glb", out)
			}
		}

		if curveOut != "" && !strings.EqualFold(filepath.Ext(curveOut), ".json") {
			return usagef("-curve %q must end with .json", curveOut)
		}
		if fps < 0 || math.IsNaN(fps) || math.IsInf(fps, 0) || fps > float64(anim.MaxFPS) {
			return usagef("-fps must be in [0, %d], got %v", anim.MaxFPS, fps)
		}

		doc := rootmotionResult{
			result: result{Version: jsonVersion, Command: "rootmotion"},
			Input:  in,
		}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}

		glb, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}

		outGLB, manifest, err := anim.ProcessGLBRootMotion(glb, anim.RootMotionExtOptions{
			Clip:           clipName,
			Mode:           normMode,
			RootBone:       rootBone,
			TargetRootBone: targetRoot,
			LockXZ:         lockXZ,
			LockY:          lockY,
			LockYaw:        lockYaw,
			FPS:            fps,
		})
		if err != nil {
			return fail(err)
		}

		if normMode != anim.RootMotionExtCurve {
			if err := media.WriteFile(out, outGLB); err != nil {
				return fail(err)
			}
			doc.Output = out
		}

		if curveOut != "" {
			raw, err := json.MarshalIndent(manifest, "", "  ")
			if err != nil {
				return fail(err)
			}
			raw = append(raw, '\n')
			if err := media.WriteFile(curveOut, raw); err != nil {
				return fail(err)
			}
			doc.Curve = curveOut
		}

		doc.RootMotionCurveManifest = &manifest

		if !asJSON {
			fmt.Fprintf(a.stdout, "rootmotion: clip=%q mode=%s bone=%s frames=%d dur=%.3fs distXZ=%.4gm avg=%.3gm/s peak=%.3gm/s yaw=%.2fdeg cyclic=%t\n",
				manifest.Clip, manifest.Mode, manifest.RootBone, manifest.Frames, manifest.Duration,
				manifest.TotalDistanceXZ, manifest.AvgSpeedXZ, manifest.PeakSpeedXZ, manifest.TotalYawDeg, manifest.IsCyclicLoop)
			if doc.Output != "" {
				fmt.Fprintf(a.stdout, "wrote %s\n", doc.Output)
			}
			if doc.Curve != "" {
				fmt.Fprintf(a.stdout, "wrote %s\n", doc.Curve)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
