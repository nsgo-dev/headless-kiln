package clispatial

import (
	"flag"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func init() {
	ClipFlags[animrootmotion.EditSpeedCurve] = []string{"clip", "curve", "hitstop-at", "hitstop-hold", "points", "duration"}
	ClipFlags[animbvh.EditCurve] = append(ClipFlags[animbvh.EditCurve], "fix-flips")
}

type RootMotionFlags struct {
	FixFlips     bool `json:"-" yaml:"-" xml:"-"`
	curve        string
	hitstopAt    float64
	hitstopHold  float64
	points       string
	parsedPoints []animrootmotion.SpeedCurvePoint
}

func (f *RootMotionFlags) Register(fs *flag.FlagSet) {
	fs.BoolVar(&f.FixFlips, "fix-flips", false, "curve: unwrap 180/360-degree quaternion hemisphere flips across consecutive frames")
	fs.StringVar(&f.curve, "curve", "", "speedcurve: time-remapping preset: ease-in, ease-out, ease-in-out, hitstop or custom")
	fs.Float64Var(&f.hitstopAt, "hitstop-at", 0.5, "speedcurve (-curve hitstop): normalized source time in `0..1` where the hitstop hold occurs")
	fs.Float64Var(&f.hitstopHold, "hitstop-hold", 0.15, "speedcurve (-curve hitstop): hitstop freeze duration in `seconds`")
	fs.StringVar(&f.points, "points", "", "speedcurve (-curve custom): comma-separated `u:s` control points from 0 to 1, e.g. 0:0,0.3:0.6,0.5:0.65,1:1")
}

func (f *RootMotionFlags) Validate(op string) error {
	switch op {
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
