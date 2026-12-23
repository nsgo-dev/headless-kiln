package modelview

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

const liveDepthFormat = gpu.FormatDepth24Plus

var opaqueFallbackClearColor = core.RGB(0x282c34)

// renderPassEncoder abstracts gpu.Frame (onscreen) and gpu.Encoder (offscreen).
type renderPassEncoder interface {
	BeginRenderPass(desc gpu.RenderPassDesc) *gpu.RenderPass
}

// gpuFrameOptions captures the per-frame state consumed by gpuRenderer.
type gpuFrameOptions struct {
	Shading       Shading
	ShowGrid      bool
	ShowWireframe bool
	ShowBounds    bool
	ShowSkeleton  bool
	ShowColliders bool
	ShowSky       bool
	Background    core.Color
	LightingRev   uint64
	AnimRev       uint64
}

func (o gpuFrameOptions) transparent() bool {
	return !o.ShowSky && o.Background == 0
}

// shadowCacheKey captures the inputs that determine non-camera-dependent shadow
// map contents so orbiting a static scene can reuse already-rendered shadow maps.
type shadowCacheKey struct {
	renderer    *scenemodel.Renderer
	built       *scenemodel.Built
	lightingRev uint64
	animRev     uint64
	shading     Shading
	info        scenemodel.ShadowInfo
}

// gpuRenderer draws a built scenemodel onto a gpu.Device using scenemodel.Renderer,
// supporting transparent compositing (matching kiln.Session Transparent: true),
// Lit/Clay/Wireframe/Normal shading, ground grid, and lighting rebuilds.
type gpuRenderer struct {
	dev         *gpu.Device
	sampleCount int
	built       *scenemodel.Built
	scene       *scenemodel.Renderer
	clayScene   *scenemodel.Renderer
	lines       *gpuLineOverlay

	ssrRT  *gpu.RenderTarget
	ssrRTW int
	ssrRTH int

	lightingRev       uint64
	hasDrawn          bool
	lastRev           uint64
	lastW             int
	lastH             int
	shadowValid       bool
	shadowKey         shadowCacheKey
	shadowRecordCount uint64
}

func newGPURenderer(dev *gpu.Device, built *scenemodel.Built, sampleCount int) (*gpuRenderer, error) {
	if dev == nil {
		return nil, errors.New("modelview: nil gpu device")
	}
	if built == nil {
		return nil, errors.New("modelview: nil built scene")
	}
	if sampleCount <= 0 {
		sampleCount = 1
	}
	sr, err := scenemodel.NewRenderer(nil, dev, built, scenemodel.RendererOptions{
		Label:       "kiln.modelview",
		DepthFormat: liveDepthFormat,
		SampleCount: sampleCount,
	})
	if err != nil {
		return nil, fmt.Errorf("modelview: create scene renderer: %w", err)
	}
	if resolved := sr.SampleCount(); resolved > 0 {
		sampleCount = resolved
	}
	bounds, hasBounds := built.WorldBounds()
	lines, err := newGPULineOverlay(dev, bounds, hasBounds, sampleCount)
	if err != nil {
		_ = sr.Close()
		return nil, err
	}
	return &gpuRenderer{
		dev:         dev,
		sampleCount: sampleCount,
		built:       built,
		scene:       sr,
		lines:       lines,
		lightingRev: 1,
	}, nil
}

// SetBuilt swaps the uploaded scene geometry and ground grid on r's device.
// If uploading the replacement fails, the previous scene remains intact.
func (r *gpuRenderer) SetBuilt(built *scenemodel.Built, lightingRev uint64) error {
	if r == nil || r.dev == nil {
		return errors.New("modelview: nil gpu renderer")
	}
	if built == nil {
		return errors.New("modelview: nil built scene")
	}
	sr, err := scenemodel.NewRenderer(nil, r.dev, built, scenemodel.RendererOptions{
		Label:       "kiln.modelview",
		DepthFormat: liveDepthFormat,
		SampleCount: r.sampleCount,
	})
	if err != nil {
		return fmt.Errorf("modelview: reload scene renderer: %w", err)
	}
	bounds, hasBounds := built.WorldBounds()
	lines, err := newGPULineOverlay(r.dev, bounds, hasBounds, r.sampleCount)
	if err != nil {
		_ = sr.Close()
		return err
	}
	if r.clayScene != nil {
		_ = r.clayScene.Close()
		r.clayScene = nil
	}
	if r.scene != nil {
		_ = r.scene.Close()
	}
	if r.lines != nil {
		_ = r.lines.Close()
	}
	r.built = built
	r.scene = sr
	r.lines = lines
	if lightingRev != 0 {
		r.lightingRev = lightingRev
	}
	r.hasDrawn = false
	r.shadowValid = false
	return nil
}

func (r *gpuRenderer) rebuildForLighting(rev uint64) error {
	if r.clayScene != nil {
		_ = r.clayScene.Close()
		r.clayScene = nil
	}
	if r.scene != nil {
		_ = r.scene.Close()
		r.scene = nil
	}
	sr, err := scenemodel.NewRenderer(nil, r.dev, r.built, scenemodel.RendererOptions{
		Label:       "kiln.modelview",
		DepthFormat: liveDepthFormat,
		SampleCount: r.sampleCount,
	})
	if err != nil {
		return fmt.Errorf("modelview: rebuild scene renderer: %w", err)
	}
	r.scene = sr
	r.lightingRev = rev
	r.hasDrawn = false
	r.shadowValid = false
	return nil
}

func (r *gpuRenderer) ensureClayScene() (*scenemodel.Renderer, error) {
	if r.clayScene != nil {
		return r.clayScene, nil
	}
	restore := applyClayOverride(r.built)
	sr, err := scenemodel.NewRenderer(nil, r.dev, r.built, scenemodel.RendererOptions{
		Label:       "kiln.modelview.clay",
		DepthFormat: liveDepthFormat,
		SampleCount: r.sampleCount,
	})
	restore()
	if err != nil {
		return nil, fmt.Errorf("modelview: create clay renderer: %w", err)
	}
	r.clayScene = sr
	return sr, nil
}

// Render records a frame into enc when rev or viewport dimensions have changed.
func (r *gpuRenderer) Render(enc renderPassEncoder, cam *scene3d.Camera, rev uint64, w, h int, opts gpuFrameOptions) (bool, error) {
	if r == nil || enc == nil || cam == nil || w <= 0 || h <= 0 {
		return false, nil
	}
	if r.hasDrawn && rev == r.lastRev && w == r.lastW && h == r.lastH {
		return false, nil
	}
	if opts.LightingRev != 0 && opts.LightingRev != r.lightingRev {
		if err := r.rebuildForLighting(opts.LightingRev); err != nil {
			return false, err
		}
	}
	if r.scene == nil {
		return false, nil
	}

	shading := normalizeShading(opts.Shading)
	activeScene := r.scene
	sceneShading := scenemodel.ShadingLit
	switch shading {
	case ShadingNormal:
		sceneShading = scenemodel.ShadingNormal
	case ShadingUnlit:
		sceneShading = scenemodel.ShadingUnlit
	case ShadingClay, ShadingWireframe:
		cs, err := r.ensureClayScene()
		if err != nil {
			return false, err
		}
		activeScene = cs
		sceneShading = scenemodel.ShadingLit
	}

	if err := activeScene.SetShading(sceneShading); err != nil {
		return false, err
	}
	activeScene.SetViewport(float32(w), float32(h))
	if !r.hasDrawn {
		activeScene.ResetLODHistory()
		activeScene.ResetVisibility()
	}

	useSceneLighting := r.built != nil && r.built.HasSceneLighting()
	if useSceneLighting {
		if _, err := activeScene.PrepareScene(cam); err != nil {
			return false, err
		}
	} else {
		if _, err := activeScene.Prepare(cam, fallbackLights()); err != nil {
			return false, err
		}
	}

	// Record depth prepass and shadow maps, matching kiln.Session's pipeline so
	// still and live renders agree in shading, shadows, and framing. Skip
	// re-recording shadow maps when scene, lighting, pose, and shading are
	// unchanged and active shadows do not depend on the camera frustum or eye.
	if err := activeScene.RecordDepthPrepass(enc); err != nil {
		return false, err
	}
	if useSceneLighting && sceneShading == scenemodel.ShadingLit {
		info := activeScene.ShadowInfo()
		key := shadowCacheKey{
			renderer:    activeScene,
			built:       r.built,
			lightingRev: r.lightingRev,
			animRev:     opts.AnimRev,
			shading:     shading,
			info:        info,
		}
		if !r.shadowValid || r.shadowKey != key || shadowsDependOnCamera(r.built, info) {
			activeScene.RecordShadows(enc)
			r.shadowRecordCount++
			r.shadowKey = key
			r.shadowValid = true
		}
	}

	wantWire := shading == ShadingWireframe || opts.ShowWireframe
	if r.lines != nil && (opts.ShowGrid || wantWire || opts.ShowBounds || opts.ShowSkeleton || opts.ShowColliders) {
		r.lines.updateCamera(cam)
		if wantWire {
			if err := r.lines.ensureWireframe(r.built, opts.AnimRev); err != nil {
				return false, err
			}
		}
		if opts.ShowBounds {
			if err := r.lines.ensureBounds(r.built, opts.AnimRev); err != nil {
				return false, err
			}
		}
		if opts.ShowSkeleton {
			if err := r.lines.ensureSkeleton(r.built, opts.AnimRev); err != nil {
				return false, err
			}
		}
		if opts.ShowColliders {
			if err := r.lines.ensureColliders(r.built, opts.AnimRev); err != nil {
				return false, err
			}
		}
	}

	transparent := opts.transparent()
	clearColor := opts.Background
	if transparent {
		clearColor = core.Color(0)
	} else if sceneShading == scenemodel.ShadingNormal {
		clearColor = core.RGB(0x808080)
	} else {
		if clearColor == 0 {
			clearColor = opaqueFallbackClearColor
		}
		if opts.ShowSky && useSceneLighting {
			clearColor = activeScene.ClearColor(clearColor)
		}
	}

	drawSky := noSky
	if !transparent && opts.ShowSky && useSceneLighting && sceneShading != scenemodel.ShadingNormal {
		drawSky = nil
	}
	if activeScene.HasTransmission() {
		if err := activeScene.RecordTransmissionBackground(enc, clearColor, drawSky); err != nil {
			return false, err
		}
	}

	drawOverlays := func(pass *gpu.RenderPass) {
		if r.lines == nil {
			return
		}
		if opts.ShowGrid {
			r.lines.drawGrid(pass)
		}
		if wantWire {
			r.lines.drawWireframe(pass)
		}
		if opts.ShowBounds {
			r.lines.drawBounds(pass)
		}
		if opts.ShowSkeleton {
			r.lines.drawSkeleton(pass)
		}
		if opts.ShowColliders {
			r.lines.drawColliders(pass)
		}
	}

	if !transparent && opts.ShowSky && useSceneLighting && sceneShading == scenemodel.ShadingLit && activeScene.HasSSR() && r.sampleCount == 1 {
		if err := r.ensureSSRTarget(w, h); err != nil {
			return false, err
		}
		pass := enc.BeginRenderPass(gpu.RenderPassDesc{
			Label:            "kiln.modelview.ssr.scene",
			ColorAttachments: []gpu.ColorAttachment{{Texture: r.ssrRT.Color, LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: clearColor}},
			DepthStencil:     &gpu.DepthStencilAttachment{Texture: r.ssrRT.Depth, DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreStore, ClearDepth: 1},
		})
		if pass == nil {
			return false, errors.New("modelview: failed to begin SSR scene pass")
		}
		activeScene.DrawSky(pass)
		activeScene.Draw(pass)
		drawOverlays(pass)
		pass.End()
		if err := activeScene.RecordPost(enc, r.ssrRT.Color, r.ssrRT.Depth, nil); err != nil {
			return false, err
		}
	} else {
		pass := enc.BeginRenderPass(gpu.RenderPassDesc{
			Label:            "kiln.modelview",
			ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: clearColor}},
			DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
		})
		if pass == nil {
			return false, errors.New("modelview: failed to begin render pass")
		}
		if !transparent && opts.ShowSky && useSceneLighting && sceneShading != scenemodel.ShadingNormal {
			activeScene.DrawSky(pass)
		}
		activeScene.Draw(pass)
		drawOverlays(pass)
		pass.End()
	}

	r.hasDrawn = true
	r.lastRev, r.lastW, r.lastH = rev, w, h
	return true, nil
}

func (r *gpuRenderer) ensureSSRTarget(w, h int) error {
	if r.ssrRT != nil && r.ssrRT.Color.Valid() && r.ssrRT.Depth.Valid() && r.ssrRTW == w && r.ssrRTH == h {
		return nil
	}
	colorFmt := r.dev.SurfaceFormat()
	if colorFmt == gpu.FormatUndefined {
		colorFmt = gpu.FormatRGBA8Unorm
	}
	rt, err := r.dev.CreateRenderTarget(nil, gpu.RenderTargetDesc{
		Label:       "kiln.modelview.ssr",
		Width:       uint32(w),
		Height:      uint32(h),
		ColorFormat: colorFmt,
		DepthFormat: liveDepthFormat,
	})
	if err != nil {
		return fmt.Errorf("modelview: ssr target: %w", err)
	}
	if r.ssrRT != nil {
		_ = r.ssrRT.Close()
	}
	r.ssrRT, r.ssrRTW, r.ssrRTH = rt, w, h
	return nil
}

// Close releases all GPU resources held by r.
func (r *gpuRenderer) Close() error {
	if r == nil {
		return nil
	}
	var err error
	if r.lines != nil {
		err = errors.Join(err, r.lines.Close())
		r.lines = nil
	}
	if r.ssrRT != nil {
		err = errors.Join(err, r.ssrRT.Close())
		r.ssrRT, r.ssrRTW, r.ssrRTH = nil, 0, 0
	}
	if r.clayScene != nil {
		err = errors.Join(err, r.clayScene.Close())
		r.clayScene = nil
	}
	if r.scene != nil {
		err = errors.Join(err, r.scene.Close())
		r.scene = nil
	}
	r.hasDrawn = false
	r.shadowValid = false
	return err
}

// shadowsDependOnCamera reports whether any active shadow pass depends on the
// camera frustum or eye position (such as CSM cascades, directional maxDistance
// clipping, distance-faded local lights, or view-dependent terrain chunks).
func shadowsDependOnCamera(built *scenemodel.Built, info scenemodel.ShadowInfo) bool {
	if !info.Directional.Active && !info.Spot.Active && !info.Point.Active {
		return false
	}
	if info.Directional.Active {
		if info.Directional.TileCount > 1 || info.Directional.Cascades[0].Far > 0 || info.Directional.Cascades[0].TexelSize > 0 {
			return true
		}
	}
	if built == nil {
		return true
	}
	if len(built.TerrainList) > 0 {
		return true
	}
	for _, l := range built.Lights {
		if l == nil || !l.Doc.Shadows {
			continue
		}
		if l.Doc.Kind == sceneformat.LightDirectional && l.Doc.Shadow.MaxDistance > 0 {
			return true
		}
		if l.Doc.Kind == sceneformat.LightPoint || l.Doc.Kind == sceneformat.LightSpot || l.Doc.Kind == sceneformat.LightArea {
			if l.Doc.Fade.Begin > 0 || l.Doc.Fade.Length > 0 || l.Doc.Fade.Shadow > 0 {
				return true
			}
		}
	}
	return false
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
