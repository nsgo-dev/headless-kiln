// Package anim plays a kiln animation, an NSGo Game timeline cutscene (*.cutscene.yaml), on a scene kiln built. Load checks the cutscene and the animation files it names against the scene and reports every problem as a located diagnostic; the Clip it returns poses the scene at any time through cutscene.TimelinePlayer.Seek, a pure function of time; Sweep poses every frame for the IK, seam and pivot checks.
package animcore

import (
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// Frame rates kiln accepts.
const (
	DefaultFPS = 12  // the frame rate when -fps is not given
	MaxFPS     = 240 // the highest -fps
)

// AnimFile is one *.animation.yaml file a cutscene plays.
type AnimFile struct {
	Path string // as the cutscene names it, cleaned, relative to Clip.Root
	File string // the path on disk, for diagnostics
	Data []byte
	Anim *resource.Animation
}
