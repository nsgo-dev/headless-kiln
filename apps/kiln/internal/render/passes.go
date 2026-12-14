package render

import (
	"errors"
	"fmt"
	"image"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// Pass names accepted by -passes.
const (
	PassBeauty = "beauty"
	PassUnlit  = "unlit"
	PassDepth  = "depth"
	PassNormal = "normal"
	PassID     = "id"
	PassAO     = "ao"
)

// AllPasses lists every pass expanded by -passes all, in deterministic order.
var AllPasses = []string{
	PassBeauty, PassUnlit, PassDepth, PassNormal, PassID, PassAO,
	PassPosition, PassUV, PassMaterialID, PassMist,
	PassRoughness, PassMetallic, PassEmission, PassAlbedo,
	PassDiffuse, PassSpecular, PassVelocity,
	PassCryptomatte, PassVariance,
}

// ObjectIDMap returns a map from lowercase "#rrggbb" hex colours (as written by ShadingObjectID) to scene object IDs for every rendered object in b.
func ObjectIDMap(b *scenemodel.Built) map[string]string {
	if b == nil {
		return nil
	}
	out := make(map[string]string)
	add := func(id string) {
		if id == "" {
			return
		}
		c := scenemodel.ObjectIDColor(id)
		hex := fmt.Sprintf("#%02x%02x%02x", uint8(c>>24), uint8(c>>16), uint8(c>>8))
		out[hex] = id
	}
	for _, d := range b.Drawables {
		if d != nil {
			add(d.Object)
		}
	}
	for _, t := range b.TerrainList {
		if t != nil {
			add(t.Object)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// FramePass renders one auxiliary AOV pass ("unlit", "depth", "normal" or "id") at the session's output size (single-sampled, without supersampling, MSAA or FXAA so depth, normal and object ID pixels stay exact).
// It reuses a lazily created auxiliary renderer across passes and frames.
func (s *Session) FramePass(cam *scene3d.Camera, pass string) (*image.RGBA, error) {
	if s.closed {
		return nil, errors.New("render: FramePass on a closed session")
	}
	if cam == nil {
		return nil, errors.New("render: nil camera")
	}
	if pass == PassAO {
		img, _ := RenderAO(s.built, cam, s.opts.W, s.opts.H, s.opts.Region)
		return img, nil
	}
	if IsExtraPass(pass) {
		return RenderPass(s.built, cam, pass, PassOptions{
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
	shading, err := ParseShading(pass)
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
	bg := s.auxR.ClearColor(ClearColor)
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
	raw, err := surfaceImage(s.auxSR)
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
