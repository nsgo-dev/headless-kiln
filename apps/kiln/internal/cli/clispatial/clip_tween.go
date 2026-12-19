package clispatial

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func init() {
	ClipFlags[animbvh.EditTween] = []string{"spec", "map"}
	ClipFlags[animbvh.EditCurve] = append(ClipFlags[animbvh.EditCurve], "cycles", "cycle-count", "envelope")
}

type TweenFlags struct {
	spec       string
	cycleCount int
	envelope   string
}

func (f *TweenFlags) Register(fs *flag.FlagSet) {
	fs.StringVar(&f.spec, "spec", "", "tween: declarative keyframe YAML `file` listing timed poses, inline bone transforms, morph weights, Blender easing curves and clip events")
	fs.IntVar(&f.cycleCount, "cycle-count", 0, "curve (-cycles): total number of cycles to emit (default 2, range 1..100)")
	fs.StringVar(&f.envelope, "envelope", "", "curve: piecewise-linear time envelope `t0:w0,t1:w1,...` scaling pose deltas from rest pose")
}

func (f *TweenFlags) ValidateCurve(fc *animbvh.FCurveOptions, cyclesStr string) error {
	if cyclesStr != "" {
		switch cyclesStr {
		case animbvh.CycleRepeat, animbvh.CycleRepeatOffset, animbvh.CycleMirrored:
			fc.Cycles = cyclesStr
		default:
			return clicore.Usagef("-cycles for curve must be repeat, repeat-offset or mirrored, got %q", cyclesStr)
		}
		if f.cycleCount != 0 && (f.cycleCount < 1 || f.cycleCount > 100) {
			return clicore.Usagef("-cycle-count must be 1 to 100, got %d", f.cycleCount)
		}
		fc.CycleCount = f.cycleCount
	} else if f.cycleCount != 0 {
		return clicore.Usagef("-cycle-count requires -cycles")
	}
	if f.envelope != "" {
		pts, err := animbvh.ParseEnvelope(f.envelope)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		fc.Envelope = pts
	}
	return nil
}

func (f *TweenFlags) ValidateTween() error {
	if f.spec == "" {
		return clicore.Usagef("clip tween needs -spec, the keyframe YAML file")
	}
	return nil
}

func (f *TweenFlags) Run(model *gltf.Document, name string, bm *anim3d.BoneMap, fps int, fpsSet bool, doc *ClipResult) (scenecore4.GLBNodeAnimation, string, string, error) {
	data, err := os.ReadFile(f.spec)
	if err != nil {
		return scenecore4.GLBNodeAnimation{}, "", "", err
	}
	spec, err := animbvh.ParseTweenSpec(data)
	if err != nil {
		return scenecore4.GLBNodeAnimation{}, "", "", fmt.Errorf("%s: %w", f.spec, err)
	}
	overrideFPS := 0
	if fpsSet {
		overrideFPS = fps
	}
	an, rep, err := animbvh.BuildTweenClip(model, animbvh.TweenOptions{
		Spec:    spec,
		BaseDir: filepath.Dir(f.spec),
		Map:     bm,
		FPS:     overrideFPS,
	})
	if err != nil {
		return scenecore4.GLBNodeAnimation{}, "", "", err
	}
	if name == "" {
		if spec.Name != "" {
			name = spec.Name
		} else {
			name = animbvh.EditTween
		}
	}
	doc.Tween = &rep
	summary := fmt.Sprintf("tween (%d keys), %.4g s, %d frames", rep.Keys, rep.Duration, rep.Frames)
	for _, ev := range rep.Events {
		summary += fmt.Sprintf(", %s at %.4g s", ev.Name, ev.Time)
	}
	return an, name, summary, nil
}
