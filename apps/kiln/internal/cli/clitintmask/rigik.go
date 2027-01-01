package clitintmask

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

var RigikCommand = &cliassemble2.Command{
	Name:    "rigik",
	Args:    "<model.glb>",
	Summary: "Stop a humanoid clip's feet sliding or sinking into the floor and aim its head at a point, with two-bone leg IK and look-at IK; to make a limb reach a target use kiln ikchain",
	Define:  defineRigIK,
}

type RigikResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	Output   string   `json:"output,omitempty"`
	Clip     string   `json:"clip,omitempty"`
	Replaced []string `json:"replaced,omitempty"`
	*animbvh.RigIKReport
}

func defineRigIK(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		clipName     string
		outName      string
		fps          int
		lockFeet     bool
		heightThresh float64
		speedThresh  float64
		floorY       float64
		blendFrames  int
		clampFloor   bool
		lookAtStr    string
		lookWeight   float64
		asJSON       bool
	)
	fs.StringVar(&out, "o", "", "output `file` (.glb) preserving meshes, skins, UVs and materials (default <stem>.rigik.glb)")
	fs.StringVar(&clipName, "clip", "", "animation clip `name` or 0-based index to post-process (the only clip when omitted; required when the model has several)")
	fs.StringVar(&outName, "name", "", "output clip `name`, replacing any clip with that name (default the source clip's name)")
	fs.IntVar(&fps, "fps", 30, fmt.Sprintf("sample rate in frames per second `N` (1-%d)", animcore.MaxFPS))
	fs.BoolVar(&lockFeet, "lock-feet", true, "detect stance contact windows and pin feet with analytical two-bone leg IK to eliminate foot sliding")
	fs.Float64Var(&heightThresh, "height-thresh", 0.04, "how far above its standing height a foot joint may be, in `metres`, and still count as planted: an ankle stands at its height in the rest pose, or its lowest in the clip when that is lower, never under -floor-y")
	fs.Float64Var(&speedThresh, "speed-thresh", 0.35, "maximum foot speed in `m/s` to detect stance contact")
	fs.Float64Var(&floorY, "floor-y", 0.0, "floor plane Y coordinate in `metres`")
	fs.IntVar(&blendFrames, "blend-frames", 3, "Hermite ease-in/out blend width in `frames` around each foot-lock window")
	fs.BoolVar(&clampFloor, "clamp-floor", true, "clamp both feet at or above -floor-y on every frame")
	fs.StringVar(&lookAtStr, "look-at", "", "world-space `x,y,z` target point for head (70%) and neck/chest (30%) aim-IK within ±65 deg yaw and ±40 deg pitch, then the eye joints (LeftEye, RightEye, as kiln rig -face-bones eyes adds) within ±30 deg yaw and ±25 deg pitch")
	fs.Float64Var(&lookWeight, "look-weight", 0.8, "look-at aim-IK blend weight in `0..1`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("rigik takes one animated humanoid .glb file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return clicore.Usagef("rigik input %q must end with .glb", inPath)
		}
		if out == "" {
			out = strings.TrimSuffix(inPath, filepath.Ext(inPath)) + ".rigik.glb"
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if fps < 1 || fps > animcore.MaxFPS {
			return clicore.Usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, fps)
		}
		if math.IsNaN(heightThresh) || math.IsInf(heightThresh, 0) || heightThresh < 0 {
			return clicore.Usagef("-height-thresh must be finite and nonnegative, got %g", heightThresh)
		}
		if math.IsNaN(speedThresh) || math.IsInf(speedThresh, 0) || speedThresh < 0 {
			return clicore.Usagef("-speed-thresh must be finite and nonnegative, got %g", speedThresh)
		}
		if math.IsNaN(floorY) || math.IsInf(floorY, 0) {
			return clicore.Usagef("-floor-y must be finite, got %g", floorY)
		}
		if blendFrames < 0 {
			return clicore.Usagef("-blend-frames must be nonnegative, got %d", blendFrames)
		}
		if math.IsNaN(lookWeight) || math.IsInf(lookWeight, 0) || lookWeight < 0 || lookWeight > 1 {
			return clicore.Usagef("-look-weight must be in [0, 1], got %g", lookWeight)
		}
		var lookAt *[3]float64
		if strings.TrimSpace(lookAtStr) != "" {
			v, err := parseRigIKVec3(lookAtStr)
			if err != nil {
				return clicore.Usagef("-look-at: %v", err)
			}
			lookAt = &v
		}

		doc := RigikResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "rigik"},
			Input:      inPath,
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}

		glbBytes, err := os.ReadFile(inPath)
		if err != nil {
			return fail(err)
		}
		model, err := modelfile.Load(glbBytes, nil)
		if err != nil {
			return fail(fmt.Errorf("load %s: %w", inPath, err))
		}

		an, rep, err := animbvh.ApplyRigIK(model, animbvh.RigIKOptions{
			Clip:         clipName,
			FPS:          fps,
			LockFeet:     lockFeet,
			HeightThresh: heightThresh,
			SpeedThresh:  speedThresh,
			FloorY:       floorY,
			BlendFrames:  blendFrames,
			ClampFloor:   clampFloor,
			LookAt:       lookAt,
			LookWeight:   lookWeight,
		})
		if err != nil {
			return fail(err)
		}
		if outName != "" {
			an.Name = outName
		}

		outBytes, replaced, err := scenecore6.AppendGLBAnimations(glbBytes, []scenecore4.GLBNodeAnimation{an})
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}

		doc.Output = out
		doc.Clip = an.Name
		doc.Replaced = replaced
		doc.RigIKReport = &rep

		// -look-at alone only asks for the head to be turned, so feet that never land are no fault then.
		feet := lookAt == nil
		fs.Visit(func(f *flag.Flag) {
			feet = feet || f.Name == "lock-feet" || f.Name == "height-thresh" || f.Name == "speed-thresh"
		})
		if rep.NoContact != "" && feet {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeNoFootContact, Stage: diag.StageAnim, File: inPath,
				Message: fmt.Sprintf("clip %q plants no foot, so -lock-feet changed nothing: %s", rep.Source, rep.NoContact),
				Fix:     "raise -height-thresh or -speed-thresh past those values; for a clip that walks in place, whose feet run back with the ground, give it its travel first with kiln rootmotion -mode bake -velocity; for one whose feet do not touch the ground, pass -lock-feet=false"})
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s: %d frames, lock windows L=%d R=%d, slide %.4g m -> %.4g m (%.1f%% reduction), floor fixes %d)\n",
				out, an.Name, rep.FramesProcessed, len(rep.LeftLockWindows), len(rep.RightLockWindows),
				rep.FootSlideBeforeMeters, rep.FootSlideAfterMeters, rep.SlideReductionPercent, rep.FloorPenetrationsFixed)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func parseRigIKVec3(s string) ([3]float64, error) {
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
