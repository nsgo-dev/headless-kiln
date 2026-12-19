package clispatial

import (
	"flag"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func init() {
	ClipFlags[animrootmotion.EditRootMotion] = []string{"clip", "map", "mode", "bake-yaw", "root-bone", "fix-flips"}
	ClipFlags[animrootmotion.EditSpeedCurve] = []string{"clip", "curve", "hitstop-at", "hitstop-hold", "points", "duration"}
	ClipFlags[animbvh.EditCurve] = append(ClipFlags[animbvh.EditCurve], "fix-flips")
}

type RootMotionFlags struct {
	bakeYaw      bool
	rootBone     string
	FixFlips     bool `json:"-" yaml:"-" xml:"-"`
	curve        string
	hitstopAt    float64
	hitstopHold  float64
	points       string
	parsedPoints []animrootmotion.SpeedCurvePoint
}

func (f *RootMotionFlags) Register(fs *flag.FlagSet) {
	fs.BoolVar(&f.bakeYaw, "bake-yaw", false, "rootmotion: strip or extract Y-axis yaw rotation along with horizontal XZ translation")
	fs.StringVar(&f.rootBone, "root-bone", "Root", "rootmotion (-mode extract): target skeleton root bone `name` (created above hips if absent)")
	fs.BoolVar(&f.FixFlips, "fix-flips", false, "curve, rootmotion: unwrap 180/360-degree quaternion hemisphere flips across consecutive frames")
	fs.StringVar(&f.curve, "curve", "", "speedcurve: time-remapping preset: ease-in, ease-out, ease-in-out, hitstop or custom")
	fs.Float64Var(&f.hitstopAt, "hitstop-at", 0.5, "speedcurve (-curve hitstop): normalized source time in `0..1` where the hitstop hold occurs")
	fs.Float64Var(&f.hitstopHold, "hitstop-hold", 0.15, "speedcurve (-curve hitstop): hitstop freeze duration in `seconds`")
	fs.StringVar(&f.points, "points", "", "speedcurve (-curve custom): comma-separated `u:s` control points from 0 to 1, e.g. 0:0,0.3:0.6,0.5:0.65,1:1")
}

func (f *RootMotionFlags) Validate(op, mode string, modeSet bool) error {
	switch op {
	case animrootmotion.EditRootMotion:
		if modeSet && mode != animrootmotion.RootMotionInPlace && mode != animrootmotion.RootMotionExtract {
			return clicore.Usagef("clip rootmotion: -mode must be in-place or extract, got %q", mode)
		}
	case animrootmotion.EditSpeedCurve:
		switch f.curve {
		case animrootmotion.SpeedCurveEaseIn, animrootmotion.SpeedCurveEaseOut, animrootmotion.SpeedCurveEaseInOut:
		case animrootmotion.SpeedCurveHitstop:
			if f.hitstopAt <= 0 || f.hitstopAt >= 1 || math.IsNaN(f.hitstopAt) || math.IsInf(f.hitstopAt, 0) {
				return clicore.Usagef("-hitstop-at must be strictly between 0 and 1, got %g", f.hitstopAt)
			}
			if f.hitstopHold < 0 || math.IsNaN(f.hitstopHold) || math.IsInf(f.hitstopHold, 0) {
				return clicore.Usagef("-hitstop-hold must be finite and nonnegative, got %g", f.hitstopHold)
			}
		case animrootmotion.SpeedCurveCustom:
			pts, err := animrootmotion.ParseSpeedCurvePoints(f.points)
			if err != nil {
				return clicore.Usagef("clip speedcurve: %v", err)
			}
			f.parsedPoints = pts
		default:
			return clicore.Usagef("clip speedcurve: -curve must be ease-in, ease-out, ease-in-out, hitstop or custom, got %q", f.curve)
		}
	}
	return nil
}

func (f *RootMotionFlags) RunRootMotion(glb []byte, model *gltf.Document, src, mode string, modeSet bool, bm *anim3d.BoneMap, fps int, doc *ClipResult) ([]byte, *gltf.Document, scenecore4.GLBNodeAnimation, string, error) {
	if !modeSet {
		mode = animrootmotion.RootMotionInPlace
	}
	var rootCreated bool
	if mode == animrootmotion.RootMotionExtract {
		hipsNode, _, err := animrootmotion.FindHipsNode(model, bm)
		if err != nil {
			return glb, model, scenecore4.GLBNodeAnimation{}, "", err
		}
		var newGLB []byte
		newGLB, _, rootCreated, err = animrootmotion.EnsureGLBRootBone(glb, f.rootBone, hipsNode)
		if err != nil {
			return glb, model, scenecore4.GLBNodeAnimation{}, "", err
		}
		if rootCreated {
			reloaded, err := gltf.Load(newGLB, nil)
			if err != nil {
				return glb, model, scenecore4.GLBNodeAnimation{}, "", fmt.Errorf("reload glb with root bone: %w", err)
			}
			glb, model = newGLB, reloaded
		}
	}
	an, rep, err := animrootmotion.ExtractRootMotion(model, animrootmotion.RootMotionOptions{
		Clip:     src,
		Mode:     mode,
		BakeYaw:  f.bakeYaw,
		RootBone: f.rootBone,
		FixFlips: f.FixFlips,
		Map:      bm,
		FPS:      fps,
	})
	if err != nil {
		return glb, model, scenecore4.GLBNodeAnimation{}, "", err
	}
	rep.RootCreated = rootCreated
	doc.RootMotion = &rep
	summary := fmt.Sprintf("rootmotion %s of %s (disp [%.3g, %.3g, %.3g] m, avg %.3g m/s, peak %.3g m/s), %.4g s, %d frames",
		rep.Mode, rep.Source, rep.Displacement[0], rep.Displacement[1], rep.Displacement[2], rep.AvgSpeed, rep.PeakHorizSpeed, rep.Duration, rep.Frames)
	for _, ev := range rep.Events {
		summary += fmt.Sprintf(", %s at %.4g s", ev.Name, ev.Time)
	}
	return glb, model, an, summary, nil
}

func (f *RootMotionFlags) RunSpeedCurve(model *gltf.Document, src string, dur float64, durSet bool, fps int, doc *ClipResult) (scenecore4.GLBNodeAnimation, string, error) {
	if !durSet {
		dur = 0
	}
	an, rep, err := animrootmotion.ApplySpeedCurve(model, animrootmotion.SpeedCurveOptions{
		Clip:        src,
		Curve:       f.curve,
		HitstopAt:   f.hitstopAt,
		HitstopHold: f.hitstopHold,
		Points:      f.parsedPoints,
		Duration:    dur,
		FPS:         fps,
	})
	if err != nil {
		return scenecore4.GLBNodeAnimation{}, "", err
	}
	doc.SpeedCurve = &rep
	summary := fmt.Sprintf("speedcurve %s of %s, %.4g s -> %.4g s, %d frames", rep.Curve, rep.Source, rep.SourceDuration, rep.Duration, rep.Frames)
	for _, ev := range rep.Events {
		summary += fmt.Sprintf(", %s at %.4g s", ev.Name, ev.Time)
	}
	return an, summary, nil
}
