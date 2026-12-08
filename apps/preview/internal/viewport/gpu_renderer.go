package viewport

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

const depthFormat = gpu.FormatDepth24Plus

var defaultClearColor = core.RGB(0x282c34)

// renderPassEncoder abstracts gpu.Frame (onscreen) and gpu.Encoder (offscreen).
type renderPassEncoder interface {
	BeginRenderPass(desc gpu.RenderPassDesc) *gpu.RenderPass
}

// GPURenderer draws a built scenemodel onto a gpu.Device using scenemodel.Renderer.
type GPURenderer struct {
	dev   *gpu.Device
	built *scenemodel.Built
	scene *scenemodel.Renderer

	ssrRT  *gpu.RenderTarget
	ssrRTW int
	ssrRTH int

	hasDrawn bool
	lastRev  uint64
	lastW    int
	lastH    int
}

// NewGPURenderer uploads built to dev and prepares it for real-time rendering.
func NewGPURenderer(dev *gpu.Device, built *scenemodel.Built) (*GPURenderer, error) {
	if dev == nil {
		return nil, errors.New("viewport: nil gpu device")
	}
	if built == nil {
		return nil, errors.New("viewport: nil built scene")
	}
	sr, err := scenemodel.NewRenderer(nil, dev, built, scenemodel.RendererOptions{
		Label:       "kiln.preview",
		DepthFormat: depthFormat,
	})
	if err != nil {
		return nil, fmt.Errorf("viewport: create scene renderer: %w", err)
	}
	return &GPURenderer{
		dev:   dev,
		built: built,
		scene: sr,
	}, nil
}

// Render records a frame into enc when rev or viewport dimensions have changed.
func (r *GPURenderer) Render(enc renderPassEncoder, cam *scene3d.Camera, rev uint64, w, h int) (bool, error) {
	if r == nil || r.scene == nil || enc == nil || cam == nil || w <= 0 || h <= 0 {
		return false, nil
	}
	if r.hasDrawn && rev == r.lastRev && w == r.lastW && h == r.lastH {
		return false, nil
	}

	if err := r.scene.SetShading(scenemodel.ShadingLit); err != nil {
		return false, err
	}
	r.scene.SetViewport(float32(w), float32(h))

	useSceneLighting := r.built != nil && r.built.HasSceneLighting()
	if useSceneLighting {
		if _, err := r.scene.PrepareScene(cam); err != nil {
			return false, err
		}
		r.scene.RecordShadows(enc)
	} else {
		if _, err := r.scene.Prepare(cam, fallbackLights()); err != nil {
			return false, err
		}
	}

	clearColor := defaultClearColor
	if useSceneLighting {
		clearColor = r.scene.ClearColor(clearColor)
	}

	var drawSky func(*gpu.RenderPass)
	if !useSceneLighting {
		drawSky = noSky
	}
	if err := r.scene.RecordTransmissionBackground(enc, clearColor, drawSky); err != nil {
		return false, err
	}

	if useSceneLighting && r.scene.HasSSR() {
		if err := r.ensureSSRTarget(w, h); err != nil {
			return false, err
		}
		pass := enc.BeginRenderPass(gpu.RenderPassDesc{
			Label:            "kiln.preview.ssr.scene",
			ColorAttachments: []gpu.ColorAttachment{{Texture: r.ssrRT.Color, LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: clearColor}},
			DepthStencil:     &gpu.DepthStencilAttachment{Texture: r.ssrRT.Depth, DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreStore, ClearDepth: 1},
		})
		if pass == nil {
			return false, errors.New("viewport: failed to begin SSR scene pass")
		}
		r.scene.DrawSky(pass)
		r.scene.Draw(pass)
		pass.End()
		if err := r.scene.RecordPost(enc, r.ssrRT.Color, r.ssrRT.Depth, nil); err != nil {
			return false, err
		}
	} else {
		pass := enc.BeginRenderPass(gpu.RenderPassDesc{
			Label:            "kiln.preview",
			ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: clearColor}},
			DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
		})
		if pass == nil {
			return false, errors.New("viewport: failed to begin render pass")
		}
		if useSceneLighting {
			r.scene.DrawSky(pass)
		}
		r.scene.Draw(pass)
		pass.End()
	}

	r.hasDrawn = true
	r.lastRev, r.lastW, r.lastH = rev, w, h
	return true, nil
}

func (r *GPURenderer) ensureSSRTarget(w, h int) error {
	if r.ssrRT != nil && r.ssrRT.Color.Valid() && r.ssrRT.Depth.Valid() && r.ssrRTW == w && r.ssrRTH == h {
		return nil
	}
	colorFmt := r.dev.SurfaceFormat()
	if colorFmt == gpu.FormatUndefined {
		colorFmt = gpu.FormatRGBA8Unorm
	}
	rt, err := r.dev.CreateRenderTarget(nil, gpu.RenderTargetDesc{
		Label:       "kiln.preview.ssr",
		Width:       uint32(w),
		Height:      uint32(h),
		ColorFormat: colorFmt,
		DepthFormat: depthFormat,
	})
	if err != nil {
		return fmt.Errorf("viewport: ssr target: %w", err)
	}
	if r.ssrRT != nil {
		_ = r.ssrRT.Close()
	}
	r.ssrRT, r.ssrRTW, r.ssrRTH = rt, w, h
	return nil
}

// Close releases all GPU resources held by r.
func (r *GPURenderer) Close() error {
	if r == nil {
		return nil
	}
	var err error
	if r.ssrRT != nil {
		err = errors.Join(err, r.ssrRT.Close())
		r.ssrRT, r.ssrRTW, r.ssrRTH = nil, 0, 0
	}
	if r.scene != nil {
		err = errors.Join(err, r.scene.Close())
		r.scene = nil
	}
	r.hasDrawn = false
	return err
}

func noSky(*gpu.RenderPass) {}

func fallbackLights() render3d.LightRig {
	return render3d.LightRig{
		Ambient: render3d.AmbientLight{Color: math3d.Vec3{X: 0.35, Y: 0.38, Z: 0.44}, Intensity: 1},
		Directional: []render3d.DirectionalLight{
			{
				Direction: math3d.Vec3{X: -0.45, Y: -0.8, Z: -0.4},
				Color:     math3d.Vec3{X: 1, Y: 0.95, Z: 0.88},
				Intensity: 2.8,
			},
			{
				Direction: math3d.Vec3{X: 0.65, Y: -0.35, Z: 0.5},
				Color:     math3d.Vec3{X: 0.78, Y: 0.86, Z: 1.0},
				Intensity: 0.9,
			},
		},
	}
}
