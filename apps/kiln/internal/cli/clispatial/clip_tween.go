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
	ClipFlags[animbvh.EditTween] = []string{"spec", "map", "sheet"}
}

type TweenFlags struct {
	spec string
}

func (f *TweenFlags) Register(fs *flag.FlagSet) {
	fs.StringVar(&f.spec, "spec", "", "tween: declarative keyframe YAML `file` listing timed poses, inline bone transforms, morph weights, Blender easing curves and clip events")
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
