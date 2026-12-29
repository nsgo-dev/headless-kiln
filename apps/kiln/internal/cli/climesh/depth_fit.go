package climesh

import (
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// maxDepthFitFrames is the most frames of a clip FitDepthRange measures, spread evenly over it.
const maxDepthFitFrames = 32

// FitDepthRange sets the range of -shading depth and -passes depth to the depths the views show, when -depth-range gives none. It measures the views at the times ts, one range for all of them so that depth does not flicker through a clip, from every camera of the scene when allCameras is set. It leaves a clip posed at the first of ts.
func (o *OutputFlags) FitDepthRange(sc *sceneclothedit1.Scene, clip *animimport.Clip, c *clicore.Common, ts []time.Duration, allCameras bool) {
	if o.depthFar > 0 || o.Panorama != "" || len(ts) == 0 || o.Shading != rendercore.ShadingDepth && !slices.Contains(o.Passes, renderpasses.PassDepth) {
		return
	}
	aspect := float32(c.Size.W) / float32(c.Size.H)
	var fit renderpasses.DepthFit
	for _, t := range ts {
		if clip != nil {
			clip.Pose(t)
		}
		if !allCameras {
			if cam, _, ok := ResolveCamera(sc, clip, nil, t, aspect, o); ok {
				fit.Add(sc.Built, cam, aspect)
			}
			continue
		}
		for _, cam := range sc.Built.Cameras {
			if cam == nil || cam.Node == nil || !cam.Node.EffectiveVisible() || !cam.Node.EffectiveEnabled() {
				continue
			}
			restore := scenecore4.SetActiveCameraPtr(sc.Built, cam)
			if cam, _, ok := ResolveCamera(sc, clip, nil, t, aspect, o); ok {
				fit.Add(sc.Built, cam, aspect)
			}
			restore()
		}
	}
	if clip != nil {
		clip.Pose(ts[0])
	}
	if near, far, ok := fit.Range(); ok {
		o.depthNear, o.depthFar = near, far
	}
}

// DepthFitTimes are the times of a clip's frames FitDepthRange measures. They cover the whole clip whatever frames are rendered, so frames rendered in separate runs share a range.
func DepthFitTimes(clip *animimport.Clip) []time.Duration {
	n := min(clip.Frames, maxDepthFitFrames)
	ts := make([]time.Duration, 0, n)
	for i := range n {
		f := 1
		if n > 1 {
			f += i * (clip.Frames - 1) / (n - 1)
		}
		ts = append(ts, clip.Time(f))
	}
	return ts
}
