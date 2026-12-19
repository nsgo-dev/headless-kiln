package renderanime

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo/gpu"
)

// newTarget makes a renderer of w x h on the session's device. The hardware renderer's surface is always single-sampled; open renders multisampled frames there into an offscreen target instead.
func (s *Session) newTarget(w, h int, depth gpu.TextureFormat, msaa int) (rendercore.RenderTarget, error) {
	if s.info.Device != rendercore.DeviceGPU {
		return gpu.NewSoftwareRendererWithConfig(w, h, gpu.FormatUndefined, depth, msaa), nil
	}
	r, err := rendercore.NewHardwareRenderer(w, h, depth)
	if err != nil {
		return nil, err
	}
	return r, nil
}
