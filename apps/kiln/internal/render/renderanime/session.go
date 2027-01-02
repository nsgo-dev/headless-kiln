// Package render turns a built scene into pixels on the NSGo software GPU, or on request on NSGo's headless hardware renderer: one Session per scene renders frames one after another on one device, with MSAA, integer supersampling and a guard against frames where nothing was drawn.
package renderanime

import (
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

// Session renders frames of one built scene on one device and scene renderer: every frame, pass and sub-frame of a session renders on the same device. A Session is not safe for concurrent use.
type Session struct {
	terrainCache renderlookdev.TerrainTextureCache
	built        *scenemodel.Built
	opts         rendercore.Options
	info         rendercore.DeviceInfo
	sr           rendercore.RenderTarget
	post         *scenemodel.PostTarget
	hdrRT        *gpu.RenderTarget // offscreen RGBA16Float target for FormatPNG16 / HDR / EXR
	msaaRT       *gpu.RenderTarget // offscreen multisampled RGBA8 target of a hardware session, whose surface is single-sampled
	readScratch  []byte
	glare        []float32 // the last Frame16's glare light at the supersampled size, three floats per pixel; nil without Options.Glare
	r            *scenemodel.Renderer
	auxSR        rendercore.RenderTarget // lazy single-sampled RGBA8 renderer for AOV passes, on the session's device
	auxR         *scenemodel.Renderer
	white        scenecore7.StudioExposure // keeps the shading of a white model under studio lights
	restoreClay  func()
	restoreFur   func()
	restoreColor func()
	depthFormat  gpu.TextureFormat
	lensFrame    int
	closed       bool
}

// NewSession validates o and creates the device and scene renderer for b. The returned Session's Options carry the resolved MSAA, and DeviceInfo the device: with DeviceGPU and no hardware GPU it fails with ErrNoHardwareGPU; with DeviceAuto, and with DeviceGPU for a configuration the hardware renderer cannot draw, it renders on the software GPU and says why in DeviceInfo.Fallback.
func NewSession(b *scenemodel.Built, o rendercore.Options) (*Session, error) {
	if b == nil {
		return nil, errors.New("render: nil scene")
	}
	o, err := o.Normalized()
	if err != nil {
		return nil, err
	}
	if o.DOF != nil {
		if err := o.DOF.Validate(b); err != nil {
			return nil, err
		}
	}
	s := &Session{built: b, opts: o, info: rendercore.CPUDeviceInfo(o.Device, "")}
	if o.Device != rendercore.DeviceCPU {
		if rendercore.CpuRasterShading(o.Shading) {
			s.info = rendercore.CPUDeviceInfo(o.Device, "-shading "+o.Shading+" is drawn by kiln's CPU rasterizer")
		} else {
			s.info = rendercore.DeviceInfo{Requested: o.Device, Device: rendercore.DeviceGPU}
		}
	}
	s.restoreColor = rendercore.ApplyColorManagementOverride(b, o)
	if o.Shading == rendercore.ShadingAnime {
		s.opts.MSAA = 1
		return s, nil
	}
	if rendercore.BareShading(o.Shading) {
		s.restoreFur = furcoat.Undress(b)
	}
	if o.Shading == rendercore.ShadingClay {
		s.restoreClay = renderlookdev.ApplyClayOverride(b)
	}
	if o.Shading == rendercore.ShadingLit && o.ToneMap == "" && !rendercore.IsLinearFormat(o.Format) {
		if o.White != nil {
			s.white = *o.White
		} else {
			s.white = scenecore7.StudioLookOf(b, o.Transparent).Exposure
		}
		defer s.liftBackdrop()()
	}
	if o.FineHair && o.SS == 1 && s.info.Device == rendercore.DeviceGPU && !rendercore.BareShading(o.Shading) && 2*max(o.W, o.H) <= rendercore.MaxInternalEdge && furcoat.Locked(b) {
		s.opts.SS = 2
	}
	msaa, fromScene := o.MSAA, o.MSAA == 0
	if fromScene {
		msaa = 1
		if b.Environment.Antialiasing.IsMSAA() || ofModelFile(b) {
			msaa = 4
		}
	}
	needsSingleSample := len(b.FogVolumes) > 0 || len(b.SmokeDomains) > 0 || b.Environment.HasSSR || s.usesDOF()
	openMSAA := func(msaa int) (int, error) {
		err := s.open(msaa)
		if err != nil && fromScene && msaa > 1 && needsSingleSample {
			msaa = 1
			err = s.open(msaa)
		}
		return msaa, err
	}
	firstMSAA := msaa
	msaa, err = openMSAA(msaa)
	if err != nil && s.info.Device == rendercore.DeviceGPU {
		var noGPU rendercore.NoHardwareGPUError
		switch {
		case errors.As(err, &noGPU) && o.Device == rendercore.DeviceGPU:
			err = fmt.Errorf("%w: %v", rendercore.ErrNoHardwareGPU, noGPU.Err)
		case errors.As(err, &noGPU):
			s.info = rendercore.CPUDeviceInfo(o.Device, "no hardware GPU: "+noGPU.Err.Error())
		default:
			s.info = rendercore.CPUDeviceInfo(o.Device, "the hardware renderer cannot draw this configuration: "+err.Error())
		}
		if s.info.Device == rendercore.DeviceCPU {
			s.opts.SS = o.SS
			fallbackMSAA := firstMSAA
			if o.Device == rendercore.DeviceAuto && fromScene && !ofModelFile(b) {
				fallbackMSAA = 1
			}
			msaa, err = openMSAA(fallbackMSAA)
		}
	}
	if err != nil {
		if s.restoreClay != nil {
			s.restoreClay()
			s.restoreClay = nil
		}
		if s.restoreFur != nil {
			s.restoreFur()
			s.restoreFur = nil
		}
		if s.restoreColor != nil {
			s.restoreColor()
			s.restoreColor = nil
		}
		return nil, err
	}
	s.opts.MSAA = msaa
	if s.info.Device == rendercore.DeviceGPU {
		adapter := s.sr.Device().Adapter()
		s.info.Backend, s.info.Adapter = string(adapter.API), adapter.Description
	}
	if s.opts.FXAA == rendercore.FXAAAuto {
		if (s.opts.Shading == rendercore.ShadingLit || s.opts.Shading == rendercore.ShadingClay || s.opts.Shading == rendercore.ShadingUnlit) && b.Environment.Antialiasing.UsesFXAA() {
			s.opts.FXAA = rendercore.FXAAOn
		} else {
			s.opts.FXAA = rendercore.FXAAOff
		}
	}
	return s, nil
}

// Options returns the session's options with defaults applied.
func (s *Session) Options() rendercore.Options { return s.opts }

// DeviceInfo returns the device the session renders on.
func (s *Session) DeviceInfo() rendercore.DeviceInfo { return s.info }

// ofModelFile is whether b draws a model file on its own, which has no environment to choose an antialiasing.
func ofModelFile(b *scenemodel.Built) bool {
	for _, n := range b.Objects {
		if n != nil && n.HasTag(scenecore8.ModelFileTag) {
			return true
		}
	}
	return false
}

// openTarget makes the session's main renderer with a surface of surfaceDepth and surfaceMSAA and, on a hardware device, checks it can draw the session's frames of w x h with msaa and depth; a failing constructor is returned as noHardwareGPUError.
func (s *Session) openTarget(w, h int, surfaceDepth gpu.TextureFormat, surfaceMSAA, msaa int, depth gpu.TextureFormat) (rendercore.RenderTarget, error) {
	t, err := s.newTarget(w, h, surfaceDepth, surfaceMSAA)
	if err != nil {
		return nil, rendercore.NoHardwareGPUError{Err: err}
	}
	if s.info.Device == rendercore.DeviceGPU {
		if gap := rendercore.HardwareGap(t.Device(), s.opts, w, h, msaa, depth); gap != "" {
			t.Close()
			return nil, errors.New(gap)
		}
	}
	return t, nil
}

// usesDOF reports whether a frame may draw depth of field, which needs a single-sampled renderer and a stored float depth buffer.
func (s *Session) usesDOF() bool { return s.opts.DOF != nil || rendercore.AnyCameraHasDOF(s.built) }

// SetDOF replaces Options.DOF for the frames that follow; nil returns to the scene cameras' authored dof. A non-nil d fails on a session that neither set Options.DOF nor has a camera with dof, whose renderer was built without the depth buffer dof reads.
func (s *Session) SetDOF(d *rendercore.DOF) error {
	if d != nil {
		if !s.usesDOF() {
			return errors.New("render: SetDOF on a session built without depth of field")
		}
		if err := d.Validate(s.built); err != nil {
			return err
		}
	}
	s.opts.DOF = d
	return nil
}

// floatPath is whether the session renders into a linear target and tone-maps on the CPU.
func (s *Session) floatPath() bool { return s.opts.FloatPath() || s.white.Active() }

func (s *Session) outW() int { return s.opts.Region.Dx() }

func (s *Session) outH() int { return s.opts.Region.Dy() }

func (s *Session) regionCamera(cam *scene3d.Camera) *scene3d.Camera {
	if s.opts.Region == image.Rect(0, 0, s.opts.W, s.opts.H) {
		return cam
	}
	regional := *cam
	fw, fh := float32(s.opts.W), float32(s.opts.H)
	regional.Projection.Region = scene3d.ProjectionRegion{
		MinX: float32(s.opts.Region.Min.X) / fw,
		MinY: float32(s.opts.Region.Min.Y) / fh,
		MaxX: float32(s.opts.Region.Max.X) / fw,
		MaxY: float32(s.opts.Region.Max.Y) / fh,
	}
	return &regional
}

func (s *Session) open(msaa int) error {
	w, h := s.outW()*s.opts.SS, s.outH()*s.opts.SS
	hasVolumes := len(s.built.FogVolumes) > 0 || len(s.built.SmokeDomains) > 0
	if s.opts.Transparent && hasVolumes {
		return errors.New("render: -transparent cannot be used with local fog volumes or smoke domains")
	}
	shading, _ := rendercore.ParseShading(s.opts.Shading)
	isLit := shading == scenemodel.ShadingLit
	hasSSR := isLit && s.built.Environment.HasSSR
	hasDOF := isLit && s.usesDOF()
	if hasSSR && msaa > 1 {
		return errors.New("render: environment.ssr requires -msaa 1")
	}
	if hasDOF && msaa > 1 {
		return errors.New("render: depth of field (camera.dof or -dof-*) requires -msaa 1")
	}
	depthFmt := gpu.FormatDepth24Plus
	if hasSSR || hasDOF || (isLit && hasVolumes) {
		depthFmt = gpu.FormatDepth32Float
	}
	s.depthFormat = depthFmt

	if s.floatPath() {
		return s.openPNG16(w, h, msaa, depthFmt)
	}

	usePost := isLit && !s.opts.Transparent && (s.built.Environment.RequiresToneMapPass() || hasVolumes)
	if usePost {
		sr, err := s.openTarget(w, h, gpu.FormatDepth24Plus, 1, msaa, depthFmt)
		if err != nil {
			return err
		}
		dev := sr.Device()
		post, err := scenemodel.NewPostTarget(nil, dev, s.built, scenemodel.PostTargetOptions{
			Label:        "kiln.post",
			Width:        w,
			Height:       h,
			SampleCount:  msaa,
			TargetFormat: gpu.FormatUndefined,
			DepthFormat:  depthFmt,
		})
		if err != nil {
			sr.Close()
			return fmt.Errorf("render: %w", err)
		}
		if got := post.SampleCount(); got != msaa {
			_ = post.Close()
			sr.Close()
			return fmt.Errorf("render: the HDR target resolved msaa %d to %d", msaa, got)
		}
		r, err := scenemodel.NewRenderer(nil, dev, s.built, scenemodel.RendererOptions{
			Label:                  "kiln",
			ColorFormat:            post.ColorFormat(),
			DepthFormat:            post.DepthFormat(),
			SampleCount:            msaa,
			ShadowResolution:       uint32(s.opts.ShadowRes),
			FogVolumeShadowSamples: s.opts.FogShadowSamples,
			LinearOutput:           true,
			OutlinePixelScale:      float32(s.opts.SS),
		})
		if err != nil {
			_ = post.Close()
			sr.Close()
			return fmt.Errorf("render: %w", err)
		}
		if got := r.SampleCount(); got != msaa {
			_ = r.Close()
			_ = post.Close()
			sr.Close()
			return fmt.Errorf("render: the scene renderer resolved msaa %d to %d", msaa, got)
		}
		r.SetViewport(float32(w), float32(h))
		s.sr, s.post, s.r = sr, post, r
		return nil
	}

	// The hardware renderer's surface is single-sampled, so a multisampled hardware frame renders into msaaRT and resolves there.
	surfaceDepth, surfaceMSAA := depthFmt, msaa
	if s.info.Device == rendercore.DeviceGPU && msaa > 1 {
		surfaceDepth, surfaceMSAA = gpu.FormatUndefined, 1
	}
	sr, err := s.openTarget(w, h, surfaceDepth, surfaceMSAA, msaa, depthFmt)
	if err != nil {
		return err
	}
	var msaaRT *gpu.RenderTarget
	if s.info.Device == rendercore.DeviceGPU && msaa > 1 {
		msaaRT, err = sr.Device().CreateRenderTarget(nil, gpu.RenderTargetDesc{
			Label:       "kiln.msaa",
			Width:       uint32(w),
			Height:      uint32(h),
			ColorFormat: sr.Device().SurfaceFormat(),
			DepthFormat: depthFmt,
			SampleCount: msaa,
		})
		if err != nil {
			sr.Close()
			return fmt.Errorf("render: msaa target: %w", err)
		}
	}
	closeAll := func() {
		if msaaRT != nil {
			_ = msaaRT.Close()
		}
		sr.Close()
	}
	r, err := scenemodel.NewRenderer(nil, sr.Device(), s.built, scenemodel.RendererOptions{
		Label:                  "kiln",
		DepthFormat:            depthFmt,
		SampleCount:            msaa,
		ShadowResolution:       uint32(s.opts.ShadowRes),
		FogVolumeShadowSamples: s.opts.FogShadowSamples,
		OutlinePixelScale:      float32(s.opts.SS),
	})
	if err != nil {
		closeAll()
		return fmt.Errorf("render: %w", err)
	}
	if got := r.SampleCount(); got != msaa {
		_ = r.Close()
		closeAll()
		return fmt.Errorf("render: the scene renderer resolved msaa %d to %d", msaa, got)
	}
	r.SetShading(shading)
	if s.opts.DepthFar > 0 {
		r.SetDepthRange(s.opts.DepthNear, s.opts.DepthFar)
	}
	s.sr, s.post, s.msaaRT, s.r = sr, nil, msaaRT, r
	return nil
}

// Camera returns the scene's active camera with the session's aspect ratio. Call it after posing the scene, so an animated camera node is read at its current transform.
func (s *Session) Camera() (*scene3d.Camera, bool) {
	return s.built.ActiveCamera(float32(s.opts.W) / float32(s.opts.H))
}

// Frame renders the scene's current pose from cam and returns the W x H image. It returns ErrEmptyRender, together with the image and stats, when nothing was drawn.
func (s *Session) Frame(cam *scene3d.Camera) (*image.RGBA, renderlookdev.Stats, error) {
	if s.closed {
		return nil, renderlookdev.Stats{}, errors.New("render: Frame on a closed session")
	}
	if cam == nil {
		return nil, renderlookdev.Stats{}, errors.New("render: nil camera")
	}
	if s.opts.Shading == rendercore.ShadingAnime {
		start := time.Now()
		ss := s.opts.SS
		region := s.opts.Region
		region.Min = region.Min.Mul(ss)
		region.Max = region.Max.Mul(ss)
		img, st, err := FastPreview(s.built, cam, renderlookdev.FastPreviewOptions{W: s.opts.W * ss, H: s.opts.H * ss, Region: region, Shading: rendercore.ShadingAnime, TerrainCache: &s.terrainCache, Transparent: s.opts.Transparent, GlassBackdrop: s.opts.GlassBackdrop})
		if img != nil {
			img = rendercore.Downsample(img, ss)
		}
		st.Width, st.Height, st.SS = s.outW(), s.outH(), ss
		st.Device, st.Backend, st.Elapsed = s.info.Device, s.info.Backend, time.Since(start)
		return img, st, err
	}
	switch s.opts.Shading {
	case rendercore.ShadingFaceOrientation, rendercore.ShadingUV, rendercore.ShadingMatcap, rendercore.ShadingAO, rendercore.ShadingWeights, rendercore.ShadingTexelDensity, rendercore.ShadingOverdraw:
		start := time.Now()
		var (
			img     *image.RGBA
			empty   bool
			tdStats *renderlookdev.TexelDensityStats
			odStats *renderlookdev.OverdrawStats
		)
		switch s.opts.Shading {
		case rendercore.ShadingFaceOrientation:
			img, empty = renderlookdev.RenderFaceOrientation(s.built, cam, s.opts.W, s.opts.H, s.opts.Region)
		case rendercore.ShadingUV:
			img, empty = renderlookdev.RenderUVChecker(s.built, cam, s.opts.W, s.opts.H, s.opts.Region)
		case rendercore.ShadingMatcap:
			img, empty = renderlookdev.RenderMatcap(s.built, cam, s.opts.W, s.opts.H, s.opts.Region, s.opts.Matcap)
			if s.opts.Cavity && !empty {
				renderpasses.ApplyCavity(img, s.built, cam, s.opts.W, s.opts.H, s.opts.Region, s.opts.CavityStrength)
			}
		case rendercore.ShadingAO:
			img, empty = renderlookdev.RenderAO(s.built, cam, s.opts.W, s.opts.H, s.opts.Region)
		case rendercore.ShadingWeights:
			img, empty = renderlookdev.RenderSkinWeights(s.built, cam, s.opts.W, s.opts.H, s.opts.Region)
		case rendercore.ShadingTexelDensity:
			var td renderlookdev.TexelDensityStats
			img, td, empty = renderlookdev.RenderTexelDensity(s.built, cam, s.opts.W, s.opts.H, s.opts.Region, s.opts.TargetTexelDensity, s.opts.TexelDensityTexSize)
			tdStats = &td
		case rendercore.ShadingOverdraw:
			var od renderlookdev.OverdrawStats
			img, od, empty = renderlookdev.RenderOverdraw(s.built, cam, s.opts.W, s.opts.H, s.opts.Region)
			odStats = &od
		}
		st := renderlookdev.Stats{Width: s.outW(), Height: s.outH(), SS: 1, MSAA: 1, Elapsed: time.Since(start), Device: s.info.Device, Backend: s.info.Backend, TexelDensity: tdStats, Overdraw: odStats}
		if empty {
			return img, st, rendercore.ErrEmptyRender
		}
		return img, st, nil
	}
	if s.floatPath() {
		// A glared PNG, or one of a white model, is 8-bit output like any other, so it gets the same lens, screen effects and cavity, and FXAA after them as the 8-bit path runs it.
		png8 := (s.opts.Glare.Active() || s.white.Active()) && s.opts.Format == rendercore.FormatPNG
		_, img8, st, err := s.frame16(cam, s.opts.FXAA == rendercore.FXAAOn && !png8)
		if png8 && img8 != nil && (err == nil || errors.Is(err, rendercore.ErrEmptyRender)) {
			var perr error
			if img8, perr = s.finishLDR(img8, nil, cam, errors.Is(err, rendercore.ErrEmptyRender)); perr != nil {
				return nil, renderlookdev.Stats{}, perr
			}
			if s.opts.FXAA == rendercore.FXAAOn {
				img8 = render3d.ApplyFXAA(img8, render3d.DefaultFXAAOptions())
			}
		}
		return img8, st, err
	}
	start := time.Now()
	rcam := s.regionCamera(cam)
	ps, err := s.prepareFresh(s.r, rcam)
	if err != nil {
		return nil, renderlookdev.Stats{}, fmt.Errorf("render: %w", err)
	}
	bg := s.r.ClearColor(rendercore.ClearColor)
	if s.opts.Transparent {
		bg = core.Color(0)
	}
	dev := s.sr.Device()
	enc := dev.BeginEncoder()

	var closers []func() error
	defer func() {
		for _, c := range closers {
			_ = c()
		}
	}()

	var dof render3d.DepthOfFieldConfig
	var hasDOF bool
	if s.opts.Shading == rendercore.ShadingLit || s.opts.Shading == rendercore.ShadingClay {
		dof, hasDOF = rendercore.FrameDOF(s.built, rcam, s.opts.DOF, float32(s.opts.SS))
	}
	switch {
	case s.opts.Transparent:
		closers, err = s.recordTransparent(enc)
	case s.post != nil:
		closers, err = s.recordHDR(enc, bg, dof, hasDOF)
	default:
		closers, err = s.recordDirect(enc, bg, dof, hasDOF)
	}
	if err != nil {
		return nil, renderlookdev.Stats{}, fmt.Errorf("render: %w", err)
	}
	dev.Submit(enc.Finish())
	s.sr.WaitIdle()
	if err := s.sr.LastError(); err != nil {
		return nil, renderlookdev.Stats{}, fmt.Errorf("render: %s gpu: %w", s.deviceLabel(), err)
	}
	var raw *image.RGBA
	if s.msaaRT != nil {
		raw, err = rendercore.ReadRGBA8(s.sr, s.msaaRT.Resolve, s.outW()*s.opts.SS, s.outH()*s.opts.SS)
	} else {
		raw, err = rendercore.SurfaceImage(s.sr)
	}
	if err != nil {
		return nil, renderlookdev.Stats{}, fmt.Errorf("render: %s gpu readback: %w", s.deviceLabel(), err)
	}
	checkBg := bg
	if s.post != nil && s.built.Environment.SkyKind == sceneformat.SkyColor {
		checkBg = s.built.Environment.SkyClearColor
	}
	empty := s.drawsNothing(ps) || rendercore.Uniform(raw, rendercore.Rgba8(checkBg))
	img, err := s.finishLDR(rendercore.Downsample(raw, s.opts.SS), raw, cam, empty)
	if err != nil {
		return nil, renderlookdev.Stats{}, err
	}
	if s.opts.FXAA == rendercore.FXAAOn {
		img = render3d.ApplyFXAA(img, render3d.DefaultFXAAOptions())
	}
	st := renderlookdev.Stats{
		Width: s.outW(), Height: s.outH(), SS: s.opts.SS, MSAA: s.opts.MSAA,
		FXAA: s.opts.FXAA == rendercore.FXAAOn, FogShadowSamples: s.opts.FogShadowSamples,
		TotalItems: ps.TotalItems, VisibleItems: ps.VisibleItems, CulledItems: ps.CulledItems,
		DrawCalls: ps.TotalDrawCalls, Triangles: ps.Triangles, Particles: ps.Particles, Emitters: s.emitters(),
		Elapsed: time.Since(start), Device: s.info.Device, Backend: s.info.Backend,
	}
	if empty {
		return img, st, rendercore.ErrEmptyRender
	}
	return img, st, nil
}

// finishLDR draws the scene's lens chain, screen effects and -cavity over img, the 8-bit W x H output of cam; raw is the device's readback, which img may alias and which is copied rather than drawn over.
func (s *Session) finishLDR(img, raw *image.RGBA, cam *scene3d.Camera, empty bool) (*image.RGBA, error) {
	var err error
	if (s.opts.Shading == rendercore.ShadingLit || s.opts.Shading == rendercore.ShadingClay) && s.built.Environment.HasLens {
		if img, err = s.applyLens(img); err != nil {
			return nil, fmt.Errorf("render: lens: %w", err)
		}
	}
	if (s.opts.Shading == rendercore.ShadingLit || s.opts.Shading == rendercore.ShadingClay) && s.built.Environment.ScreenEffects != nil && s.built.Environment.ScreenEffects.Len() > 0 {
		if img == raw {
			cp := image.NewRGBA(raw.Bounds())
			copy(cp.Pix, raw.Pix)
			img = cp
		}
		if img, err = s.built.ApplyScreenEffects(img); err != nil {
			return nil, fmt.Errorf("render: screen effects: %w", err)
		}
	}
	if s.opts.Cavity && (s.opts.Shading == rendercore.ShadingLit || s.opts.Shading == rendercore.ShadingClay) && !empty {
		if img == raw {
			cp := image.NewRGBA(raw.Bounds())
			copy(cp.Pix, raw.Pix)
			img = cp
		}
		renderpasses.ApplyCavity(img, s.built, cam, s.opts.W, s.opts.H, s.opts.Region, s.opts.CavityStrength)
	}
	return img, nil
}

func (s *Session) recordDirect(enc *gpu.Encoder, bg core.Color, dof render3d.DepthOfFieldConfig, hasDOF bool) (closers []func() error, err error) {
	dev := s.sr.Device()
	w, h := uint32(s.outW()*s.opts.SS), uint32(s.outH()*s.opts.SS)
	if err := s.r.RecordDepthPrepass(enc); err != nil {
		return nil, err
	}
	if !s.r.HasSSR() && !hasDOF {
		s.r.RecordScene(enc, s.mainPassDesc("kiln", bg))
		return nil, nil
	}
	// SSR and DOF read the scene's colour and depth, so the scene draws offscreen in the surface format the renderer was built for, and the last pass writes the surface.
	sceneRT, err := dev.CreateRenderTarget(nil, gpu.RenderTargetDesc{
		Label:       "kiln.scene",
		Width:       w,
		Height:      h,
		ColorFormat: dev.SurfaceFormat(),
		DepthFormat: s.depthFormat,
	})
	if err != nil {
		return closers, err
	}
	closers = append(closers, sceneRT.Close)
	s.r.RecordScene(enc, gpu.RenderPassDesc{
		Label:            "kiln",
		ColorAttachments: []gpu.ColorAttachment{{Texture: sceneRT.Color, LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: bg}},
		DepthStencil:     &gpu.DepthStencilAttachment{Texture: sceneRT.Depth, DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreStore, ClearDepth: 1},
	})
	colorTex := sceneRT.Color
	if s.r.HasSSR() {
		if !hasDOF {
			return closers, s.r.RecordPost(enc, sceneRT.Color, sceneRT.Depth, nil)
		}
		ssrRT, err := dev.CreateRenderTarget(nil, gpu.RenderTargetDesc{
			Label:       "kiln.ssr.out",
			Width:       w,
			Height:      h,
			ColorFormat: dev.SurfaceFormat(),
		})
		if err != nil {
			return closers, err
		}
		closers = append(closers, ssrRT.Close)
		if err := s.r.RecordPost(enc, sceneRT.Color, sceneRT.Depth, ssrRT.Color); err != nil {
			return closers, err
		}
		colorTex = ssrRT.Color
	}
	dofPass, err := render3d.NewDepthOfFieldPass(nil, dev, render3d.DepthOfFieldPassOptions{
		Label:        "kiln.dof",
		Width:        w,
		Height:       h,
		ColorFormat:  gpu.FormatUndefined,
		OutputFormat: gpu.FormatUndefined,
		Config:       dof,
	})
	if err != nil {
		return closers, err
	}
	closers = append(closers, dofPass.Close)
	return closers, dofPass.Apply(dev, enc, colorTex, sceneRT.Depth, nil)
}

// mainPassDesc is the render pass of the main scene draw: the surface, or the offscreen multisampled target of a hardware session.
func (s *Session) mainPassDesc(label string, bg core.Color) gpu.RenderPassDesc {
	desc := gpu.RenderPassDesc{
		Label:            label,
		ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: bg}},
		DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
	}
	if s.msaaRT != nil {
		desc.ColorAttachments[0].Texture = s.msaaRT.Color
		desc.ColorAttachments[0].ResolveTarget = s.msaaRT.Resolve
		desc.DepthStencil.Texture = s.msaaRT.Depth
	}
	return desc
}

// deviceLabel names the session's device in errors.
func (s *Session) deviceLabel() string {
	if s.info.Device == rendercore.DeviceGPU {
		return "hardware"
	}
	return "software"
}

func (s *Session) recordHDR(enc *gpu.Encoder, bg core.Color, dof render3d.DepthOfFieldConfig, hasDOF bool) (closers []func() error, err error) {
	dev := s.sr.Device()
	if err := s.r.RecordDepthPrepass(enc); err != nil {
		return nil, err
	}
	s.r.RecordScene(enc, s.post.RenderPassDesc(bg))
	colorTex := s.post.HDRTarget().ColorTexture()
	w, h := s.post.HDRTarget().Width(), s.post.HDRTarget().Height()
	if s.r.HasSSR() {
		ssrOut, err := dev.CreateRenderTarget(nil, gpu.RenderTargetDesc{Label: "kiln.ssr.out", Width: w, Height: h, ColorFormat: s.post.ColorFormat()})
		if err != nil {
			return closers, err
		}
		closers = append(closers, ssrOut.Close)
		if err := s.r.RecordPost(enc, colorTex, s.post.DepthTexture(), ssrOut.Color); err != nil {
			return closers, err
		}
		colorTex = ssrOut.Color
	}
	if hasDOF {
		dofPass, err := render3d.NewDepthOfFieldPass(nil, dev, render3d.DepthOfFieldPassOptions{
			Label: "kiln.dof", Width: w, Height: h, ColorFormat: s.post.ColorFormat(), OutputFormat: s.post.ColorFormat(), Config: dof,
		})
		if err != nil {
			return closers, err
		}
		closers = append(closers, dofPass.Close)
		blurred, err := dev.CreateRenderTarget(nil, gpu.RenderTargetDesc{Label: "kiln.dof.out", Width: w, Height: h, ColorFormat: s.post.ColorFormat()})
		if err != nil {
			return closers, err
		}
		closers = append(closers, blurred.Close)
		if err := dofPass.Apply(dev, enc, colorTex, s.post.DepthTexture(), blurred.Color); err != nil {
			return closers, err
		}
		colorTex = blurred.Color
	}
	if s.post.HasBloom() {
		colorTex, err = s.post.ApplyBloom(enc, colorTex)
		if err != nil {
			return closers, err
		}
	}
	// Each kiln frame is rendered on its own, so auto exposure converges on it instead of adapting from the frame before; frames then do not depend on render order or on which replica drew them.
	if err := s.post.ConvergeAutoExposure(enc, colorTex); err != nil {
		return closers, err
	}
	pass := enc.BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore}}})
	if pass == nil {
		return closers, errors.New("failed to begin post tonemap pass")
	}
	if err := s.post.ResolveTexture(pass, colorTex); err != nil {
		pass.End()
		return closers, err
	}
	pass.End()
	return closers, nil
}

// Visible reports whether any part of the scene object objectID survived culling in the most recent frame.
func (s *Session) Visible(objectID string) bool {
	return s.r != nil && s.r.Visible(objectID)
}

// liftBackdrop gives the backdrop the colour that the exposure of a white model turns back into its own, since the renderer draws it into the linear target with the model, until the function it returns is called. It holds only while a session opens or draws: other sessions on the same model would lift it again.
func (s *Session) liftBackdrop() (restore func()) {
	sky := s.built.Environment.SkyColor
	if s.white.Active() && !s.opts.Transparent {
		s.built.Environment.SkyColor = s.white.Behind(sky)
	}
	return func() { s.built.Environment.SkyColor = sky }
}

// prepareFresh prepares r to draw the scene's current pose, with the emitters of Options.Particles3D, through cam after clearing what r kept from its earlier frames: the level each object drew at, which LOD hysteresis holds inside its deadband, and the visibility and visibility-range hysteresis history. A frame so depends only on the pose, the camera and the session options, never on the frames before it, so frames render the same alone, in any order, or on separate replicas of the scene.
// emitters counts the particles3d emitters a frame draws from: the scene's and those Options.Particles3D returns.
func (s *Session) emitters() int {
	n := len(s.built.Emitters3D)
	if s.opts.Particles3D != nil {
		n += len(s.opts.Particles3D())
	}
	return n
}

func (s *Session) prepareFresh(r *scenemodel.Renderer, cam *scene3d.Camera) (render3d.RenderStats, error) {
	if s.opts.Particles3D != nil {
		r.SetParticles3D(s.opts.Particles3D()...)
	}
	r.ResetLODHistory()
	r.ResetVisibility()
	return r.PrepareScene(cam)
}

// recordTransparent draws the scene over transparent black without the skybox so background pixels stay alpha 0 while sky IBL still lights surfaces.
func (s *Session) recordTransparent(enc *gpu.Encoder) (closers []func() error, err error) {
	if err := s.r.RecordDepthPrepass(enc); err != nil {
		return nil, err
	}
	s.r.RecordShadows(enc)
	if s.r.HasTransmission() {
		if err := s.r.RecordTransmissionBackground(enc, s.opts.GlassBackdrop, func(*gpu.RenderPass) {}); err != nil {
			return nil, err
		}
	}
	pass := enc.BeginRenderPass(s.mainPassDesc("kiln.transparent", core.Color(0)))
	if pass == nil {
		return nil, errors.New("failed to begin transparent render pass")
	}
	s.r.Draw(pass)
	pass.End()
	return nil, nil
}

// Close releases the scene renderer, post target, offscreen targets, then the device. It is safe to call more than once.
func (s *Session) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	s.terrainCache = renderlookdev.TerrainTextureCache{}
	var err error
	if s.r != nil {
		err = errors.Join(err, s.r.Close())
	}
	if s.auxR != nil {
		err = errors.Join(err, s.auxR.Close())
	}
	if s.post != nil {
		err = errors.Join(err, s.post.Close())
	}
	if s.hdrRT != nil {
		err = errors.Join(err, s.hdrRT.Close())
	}
	if s.msaaRT != nil {
		err = errors.Join(err, s.msaaRT.Close())
	}
	if s.sr != nil {
		s.sr.Close()
	}
	if s.auxSR != nil {
		s.auxSR.Close()
	}
	if s.restoreClay != nil {
		s.restoreClay()
		s.restoreClay = nil
	}
	if s.restoreFur != nil {
		s.restoreFur()
		s.restoreFur = nil
	}
	if s.restoreColor != nil {
		s.restoreColor()
		s.restoreColor = nil
	}
	s.r, s.auxR, s.post, s.hdrRT, s.msaaRT, s.sr, s.auxSR = nil, nil, nil, nil, nil, nil, nil
	return err
}

// drawsNothing reports whether a frame prepared with stats ps drew no mesh, particle, sprite3d, label3d, terrain, point cloud or line: the renderer's stats count no billboards, terrain chunks, foliage, points or lines, so a scene of only sprites, labels, a terrain or points would otherwise read as empty however it fills the frame; the clear-color check still catches such a frame that draws nothing.
func (s *Session) drawsNothing(ps render3d.RenderStats) bool {
	return ps.VisibleItems == 0 && ps.Particles == 0 && len(s.built.Sprites3D) == 0 && len(s.built.Labels3D) == 0 && len(s.built.TerrainList) == 0 && len(s.built.PointClouds) == 0 && len(s.built.Lines) == 0
}
