package kiln

import (
	"errors"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"io/fs"
	"time"
)

// DefaultFPS is the default cutscene frame rate when CutsceneOptions.FPS is zero.
const DefaultFPS = animcore.DefaultFPS

// CutsceneOptions configures LoadCutscene and LoadCutsceneFS.
type CutsceneOptions struct {
	// FPS is the frame rate used by Frames and FrameTime. Zero means DefaultFPS (12).
	FPS int
	// Loop records whether the cutscene is intended to repeat seamlessly.
	Loop bool
	// Aspect is the viewport width/height used by cutscene camera tracks. Zero means 16/9.
	Aspect float32
}

// Cutscene is a timeline cutscene (*.cutscene.yaml) bound to a built Scene for deterministic seeking.
type Cutscene struct {
	clip *animimport.Clip
}

// LoadCutscene reads a *.cutscene.yaml file from disk and binds it to sc.
// If any diagnostic has SeverityError, the returned Cutscene is nil while err may still be nil (non-nil err indicates an I/O or invalid-argument failure).
func LoadCutscene(cutscenePath string, sc *Scene, opts CutsceneOptions) (*Cutscene, []Diagnostic, error) {
	if sc == nil || sc.inner == nil || sc.inner.Built == nil {
		return nil, nil, ErrNotBuilt
	}
	clip, ds, err := animimport.Load(cutscenePath, sc.inner, animimport.Options{
		FPS:    opts.FPS,
		Loop:   opts.Loop,
		Aspect: opts.Aspect,
	})
	if err != nil {
		return nil, fromInternalDiags(ds), err
	}
	if clip == nil {
		return nil, fromInternalDiags(ds), nil
	}
	return &Cutscene{clip: clip}, fromInternalDiags(ds), nil
}

// LoadCutsceneFS reads a *.cutscene.yaml file and its referenced *.animation.yaml files from fsys and binds them to sc.
func LoadCutsceneFS(fsys fs.FS, cutscenePath string, sc *Scene, opts CutsceneOptions) (*Cutscene, []Diagnostic, error) {
	if fsys == nil {
		return nil, nil, errors.New("kiln: nil filesystem")
	}
	if sc == nil || sc.inner == nil || sc.inner.Built == nil {
		return nil, nil, ErrNotBuilt
	}
	clip, ds, err := animimport.LoadFS(fsys, cutscenePath, sc.inner, animimport.Options{
		FPS:    opts.FPS,
		Loop:   opts.Loop,
		Aspect: opts.Aspect,
		FS:     fsys,
	})
	if err != nil {
		return nil, fromInternalDiags(ds), err
	}
	if clip == nil {
		return nil, fromInternalDiags(ds), nil
	}
	return &Cutscene{clip: clip}, fromInternalDiags(ds), nil
}

// Seek deterministically poses the bound scene at time t (clamped to [0, Length()]).
// It may be called repeatedly and in any order (forward, backward, or random access).
func (c *Cutscene) Seek(t time.Duration) {
	if c == nil || c.clip == nil {
		return
	}
	c.clip.Pose(t)
}

// Reset restores the bound scene to the rest pose it had before LoadCutscene.
func (c *Cutscene) Reset() {
	if c == nil || c.clip == nil {
		return
	}
	c.clip.Reset()
}

// Length returns the total duration of the cutscene.
func (c *Cutscene) Length() time.Duration {
	if c == nil || c.clip == nil {
		return 0
	}
	return c.clip.Length()
}

// Loop reports whether the cutscene was loaded with Loop enabled.
func (c *Cutscene) Loop() bool {
	if c == nil || c.clip == nil {
		return false
	}
	return c.clip.Loop
}

// FPS returns the resolved frame rate of the cutscene.
func (c *Cutscene) FPS() int {
	if c == nil || c.clip == nil {
		return 0
	}
	return c.clip.FPS
}

// Frames returns round(Length * FPS), the discrete frame count at FPS.
func (c *Cutscene) Frames() int {
	if c == nil || c.clip == nil {
		return 0
	}
	return c.clip.Frames
}

// FramesExact reports whether Length is a whole number of frames at FPS, within the float32 rounding of a glTF clip's length.
func (c *Cutscene) FramesExact() bool {
	if c == nil || c.clip == nil {
		return false
	}
	return c.clip.FramesExact()
}

// FrameTime returns the exact timestamp for 1-based frame n, (n-1)/FPS.
func (c *Cutscene) FrameTime(n int) time.Duration {
	if c == nil || c.clip == nil {
		return 0
	}
	return c.clip.Time(n)
}

// Camera returns the cutscene camera holding the view at time t, or (nil, false) when the scene's active camera should be used instead.
// Call after Seek(t).
func (c *Cutscene) Camera(t time.Duration) (*Camera, bool) {
	if c == nil || c.clip == nil {
		return nil, false
	}
	return c.clip.Camera(t)
}

// CameraTrack returns the label of the camera track holding the view at time t, or "" when the scene's active camera does.
func (c *Cutscene) CameraTrack(t time.Duration) string {
	if c == nil || c.clip == nil {
		return ""
	}
	return c.clip.CameraTrack(t)
}

// AnimatedBy returns the track kinds animating objectID, or nil if none do.
func (c *Cutscene) AnimatedBy(objectID string) []string {
	if c == nil || c.clip == nil {
		return nil
	}
	return c.clip.AnimatedBy(objectID)
}
