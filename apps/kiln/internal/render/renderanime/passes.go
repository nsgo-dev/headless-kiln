package renderanime

import (
	"errors"
	"fmt"
	"image"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// FramePass renders one auxiliary AOV pass ("unlit", "depth", "normal" or "id") at the session's output size (single-sampled, without supersampling, MSAA or FXAA so depth, normal and object ID pixels stay exact).
// It reuses a lazily created auxiliary renderer across passes and frames.
func (s *Session) FramePass(cam *scene3d.Camera, pass string) (*image.RGBA, error) {
	if s.closed {
		return nil, errors.New("render: FramePass on a closed session")
	}
	if cam == nil {
		return nil, errors.New("render: nil camera")
	}
	if pass == renderpasses.PassAO {
		img, _ := renderlookdev.RenderAO(s.built, cam, s.opts.W, s.opts.H, s.opts.Region)
		return img, nil
	}
	if renderpasses.IsExtraPass(pass) {
		return renderpasses.RenderPass(s.built, cam, pass, renderpasses.PassOptions{
			W:           s.opts.W,
			H:           s.opts.H,
			Region:      s.opts.Region,
			DepthNear:   s.opts.DepthNear,
			DepthFar:    s.opts.DepthFar,
			MistStart:   s.opts.MistStart,
			MistDepth:   s.opts.MistDepth,
			MistFalloff: s.opts.MistFalloff,
		})
	}
	shading, err := rendercore.ParseShading(pass)
	if err != nil || shading == scenemodel.ShadingLit {
		return nil, fmt.Errorf("render: FramePass requires an auxiliary pass (unlit, depth, normal, id, ao, position, uv, material-id, mist, roughness, metallic, emission, albedo, diffuse, specular, velocity, cryptomatte, variance), got %q", pass)
	}
	if err := s.ensureAux(); err != nil {
		return nil, err
	}
	if err := s.auxR.SetShading(shading); err != nil {
		return nil, fmt.Errorf("render: pass %s: %w", pass, err)
	}
	if s.opts.DepthFar > 0 {
		s.auxR.SetDepthRange(s.opts.DepthNear, s.opts.DepthFar)
	}
	rcam := s.regionCamera(cam)
	if _, err := s.prepareFresh(s.auxR, rcam); err != nil {
		return nil, fmt.Errorf("render: pass %s: %w", pass, err)
	}
	bg := s.auxR.ClearColor(rendercore.ClearColor)
	dev := s.auxSR.Device()
	enc := dev.BeginEncoder()
	s.auxR.RecordScene(enc, gpu.RenderPassDesc{
		Label:            "kiln.pass." + pass,
		ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: bg}},
		DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
	})
	dev.Submit(enc.Finish())
	s.auxSR.WaitIdle()
	if err := s.auxSR.LastError(); err != nil {
		return nil, fmt.Errorf("render: pass %s %s gpu: %w", pass, s.deviceLabel(), err)
	}
	raw, err := rendercore.SurfaceImage(s.auxSR)
	if err != nil {
		return nil, fmt.Errorf("render: pass %s readback: %w", pass, err)
	}
	cp := image.NewRGBA(raw.Bounds())
	copy(cp.Pix, raw.Pix)
	return cp, nil
}

func (s *Session) ensureAux() error {
	if s.auxR != nil {
		return nil
	}
	w, h := s.outW(), s.outH()
	sr, err := s.newTarget(w, h, gpu.FormatDepth24Plus, 1)
	if err != nil {
		return fmt.Errorf("render: aux renderer: %w", err)
	}
	r, err := scenemodel.NewRenderer(nil, sr.Device(), s.built, scenemodel.RendererOptions{
		Label:       "kiln.aux",
		DepthFormat: gpu.FormatDepth24Plus,
		SampleCount: 1,
	})
	if err != nil {
		sr.Close()
		return fmt.Errorf("render: aux renderer: %w", err)
	}
	r.SetViewport(float32(w), float32(h))
	s.auxSR, s.auxR = sr, r
	return nil
}
