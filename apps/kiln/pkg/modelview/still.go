package modelview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

const (
	maxStillDimGPU = 2048
	maxStillDimCPU = 768
	defaultGPUMSAA = 4
	defaultCPUMSAA = 1
)

// StillOptions configures RenderStill and RenderSceneStill.
type StillOptions struct {
	// Source is the file path on disk (or within FS when FS is non-nil).
	Source string
	// FS, when non-nil, reads Source and its dependencies strictly within FS via kiln.BuildFS.
	FS fs.FS

	// Width and Height are the output image dimensions in pixels (must be positive).
	Width, Height int

	// Angle selects the viewing angle in degrees when Camera is nil.
	// When nil, DefaultAngle (35° azimuth, 20° elevation) is used.
	Angle *Angle
	// Camera, when non-nil, overrides Angle and auto-framing with an explicit orbit camera.
	Camera *OrbitCamera

	// Lighting selects how the model is lit (default LightingAuto).
	Lighting Lighting
	// Shading selects the shading mode (default ShadingLit).
	Shading Shading
	// Matcap selects the MatCap preset (clay, pearl, chrome, normal) when Shading is ShadingMatcap.
	Matcap string
	// ShowGrid draws the Y=0 ground reference grid when true.
	ShowGrid bool
	// ShowWireframe overlays depth-tested triangle edges on top of the active shading mode.
	ShowWireframe bool
	// ShowBounds draws the world-space AABB wireframe box around the scene.
	ShowBounds bool
	// ShowSkeleton draws bone segments and joint markers for rigged models.
	ShowSkeleton bool
	// ShowColliders draws collision proxy wireframes for model, CSG, and node colliders.
	ShowColliders bool
	// ShowSky draws the scene's skybox over Background when true.
	// When false and Background is 0 (the default), background pixels have alpha 0.
	ShowSky bool
	// Background sets a solid backdrop color when non-zero (premultiplied over transparent renders
	// when ShowSky is false, or clear color when ShowSky is true). Zero keeps the background transparent.
	// A still belongs to no view, so resolve a theme token with Scope.ResolveColor first.
	Background core.Color

	// Quality selects kiln.QualityFull (default) or kiln.QualityDraft for RenderStill.
	Quality kiln.BuildQuality
	// CacheDir and CacheMaxBytes enable kiln's bounded build cache for RenderStill.
	CacheDir      string
	CacheMaxBytes int64
	// BuildOptions supplies optional params, seed, visibility, framing, and probe options for RenderStill.
	BuildOptions kiln.BuildOptions

	// Device selects kiln.DeviceAuto (default), kiln.DeviceGPU, or kiln.DeviceCPU.
	Device string
	// MSAA overrides the multisample antialiasing sample count (1 or 4).
	// Zero (the default) uses 4 when rendering on a hardware GPU (falling back to
	// 1 for scenes that require single-sampled rendering such as SSR, depth of
	// field, or fog volumes) and 1 on CPU software rendering.
	MSAA int
}

// StillResult holds the rendered image and build metadata returned by RenderStill.
type StillResult struct {
	Image        *image.RGBA
	Kind         kiln.AssetKind
	Quality      kiln.BuildQuality
	Diagnostics  []kiln.Diagnostic
	Dependencies []string
	CacheKey     string
	CacheHit     bool
	Bounds       kiln.AABB
	HasBounds    bool
	Device       kiln.DeviceInfo
}

// RenderStill builds opts.Source (from disk or opts.FS) and renders a still
// alpha-premultiplied *image.RGBA without opening a window, using the same
// framing, lighting, and shading pipeline as the interactive component.
func RenderStill(ctx context.Context, opts StillOptions) (*StillResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(opts.Source) == "" {
		return nil, errors.New("modelview: missing source path")
	}
	if opts.Width <= 0 || opts.Height <= 0 {
		return nil, fmt.Errorf("modelview: size %dx%d must be positive", opts.Width, opts.Height)
	}
	bopts := effectiveBuildOptions(opts.BuildOptions, opts.CacheDir, opts.CacheMaxBytes, opts.Quality)
	var (
		res *kiln.BuildResult
		err error
	)
	if opts.FS != nil {
		res, err = kiln.BuildFS(ctx, opts.FS, opts.Source, bopts)
	} else {
		res, err = kiln.Build(ctx, opts.Source, bopts)
	}
	out := &StillResult{}
	if res != nil {
		out.Kind = res.Kind
		out.Quality = res.Quality
		out.Diagnostics = res.Diagnostics
		out.Dependencies = res.Dependencies
		out.CacheKey = res.CacheKey
		out.CacheHit = res.CacheHit
	}
	if err != nil {
		return out, err
	}
	if res == nil || res.Scene == nil || res.Scene.Built() == nil {
		return out, kiln.ErrNotBuilt
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if bounds, ok, berr := res.Scene.Bounds(""); berr == nil && ok {
		out.Bounds = bounds
		out.HasBounds = true
	}
	restore := applyLighting(res.Scene, opts.Lighting, res.Kind)
	defer restore()

	img, devInfo, rerr := renderSceneStillInternal(res.Scene, out.Bounds, out.HasBounds, opts)
	out.Image = img
	out.Device = devInfo
	return out, rerr
}

// RenderSceneStill renders an already built *kiln.Scene into an alpha-premultiplied
// *image.RGBA without opening a window, using the same framing, lighting, and
// shading pipeline as the interactive component.
func RenderSceneStill(sc *kiln.Scene, opts StillOptions) (*image.RGBA, kiln.DeviceInfo, error) {
	if sc == nil || sc.Built() == nil {
		return nil, kiln.DeviceInfo{}, kiln.ErrNotBuilt
	}
	if opts.Width <= 0 || opts.Height <= 0 {
		return nil, kiln.DeviceInfo{}, fmt.Errorf("modelview: size %dx%d must be positive", opts.Width, opts.Height)
	}
	var bounds kiln.AABB
	var hasBounds bool
	if b, ok, err := sc.Bounds(""); err == nil && ok {
		bounds = b
		hasBounds = true
	}
	var restore func()
	if opts.Lighting != "" {
		restore = applyLighting(sc, opts.Lighting, "")
		defer restore()
	}
	return renderSceneStillInternal(sc, bounds, hasBounds, opts)
}

func renderSceneStillInternal(sc *kiln.Scene, bounds kiln.AABB, hasBounds bool, opts StillOptions) (*image.RGBA, kiln.DeviceInfo, error) {
	cam := resolveOrbitCamera(bounds, hasBounds, opts.Angle, opts.Camera)
	sceneCam := cam.SceneCamera(float32(opts.Width), float32(opts.Height))

	sr := &stillSession{scene: sc}
	defer func() { _ = sr.Close() }()
	sr.gridLines = nil
	if opts.ShowGrid {
		sr.gridLines = buildGridVertices(bounds, hasBounds)
	}
	img, devInfo, err := sr.render(sceneCam, opts.Width, opts.Height, stillRenderConfig{
		Shading:       normalizeShading(opts.Shading),
		Matcap:        normalizeMatcap(opts.Matcap),
		ShowGrid:      opts.ShowGrid,
		ShowWireframe: opts.ShowWireframe,
		ShowBounds:    opts.ShowBounds,
		ShowSkeleton:  opts.ShowSkeleton,
		ShowColliders: opts.ShowColliders,
		ShowSky:       opts.ShowSky,
		Background:    opts.Background,
		Device:        opts.Device,
		MSAA:          opts.MSAA,
	})
	return img, devInfo, err
}

func resolveOrbitCamera(bounds kiln.AABB, hasBounds bool, angle *Angle, explicit *OrbitCamera) OrbitCamera {
	if explicit != nil {
		c := *explicit
		if c.Distance <= 0 && hasBounds {
			framed := FrameBounds(bounds, c.Angle())
			c.Target = framed.Target
			c.Distance = framed.Distance
			c.Near = framed.Near
			c.Far = framed.Far
		}
		return c
	}
	a := DefaultAngle
	if angle != nil {
		a = angle.Normalized()
	}
	if hasBounds {
		return FrameBounds(bounds, a)
	}
	cam := DefaultCamera()
	cam.Azimuth = a.Azimuth
	cam.Elevation = a.Elevation
	return cam
}

type stillRenderConfig struct {
	Shading       Shading
	Matcap        string
	ShowGrid      bool
	ShowWireframe bool
	ShowBounds    bool
	ShowSkeleton  bool
	ShowColliders bool
	ShowSky       bool
	Background    core.Color
	LightingRev   uint64
	Device        string
	MSAA          int
}

func (c stillRenderConfig) transparent() bool {
	return !c.ShowSky
}

// stillSession reuses a kiln.Session across still frames for the same scene and size.
// It is not safe for concurrent use; callers confine it to a single worker goroutine.
type stillSession struct {
	scene     *kiln.Scene
	session   *kiln.Session
	gridLines []lineVertex

	sessW       int
	sessH       int
	sessShading string
	sessMatcap  string
	sessTransp  bool
	sessLight   uint64
	sessDevice  string
	sessMSAA    int
}

func (s *stillSession) SetScene(sc *kiln.Scene) {
	if s == nil {
		return
	}
	if s.scene == sc {
		return
	}
	s.closeSession()
	s.scene = sc
	s.gridLines = nil
	if sc != nil && sc.Built() != nil {
		bounds, hasBounds := sc.Built().WorldBounds()
		s.gridLines = buildGridVertices(bounds, hasBounds)
	}
}

func (s *stillSession) closeSession() {
	if s.session != nil {
		_ = s.session.Close()
		s.session = nil
	}
	s.sessW, s.sessH = 0, 0
	s.sessShading = ""
	s.sessMatcap = ""
	s.sessTransp = false
	s.sessLight = 0
	s.sessDevice = ""
	s.sessMSAA = 0
}

func (s *stillSession) render(cam *scene3d.Camera, w, h int, cfg stillRenderConfig) (*image.RGBA, kiln.DeviceInfo, error) {
	if s == nil || s.scene == nil || s.scene.Built() == nil || cam == nil {
		return nil, kiln.DeviceInfo{}, kiln.ErrNotBuilt
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	wantShading := kilnShadingFor(cfg.Shading)
	wantMatcap := ""
	if normalizeShading(cfg.Shading) == ShadingMatcap {
		wantMatcap = normalizeMatcap(cfg.Matcap)
	}
	wantTransp := cfg.transparent()
	wantDevice := cfg.Device
	if wantDevice == "" {
		wantDevice = kiln.DeviceAuto
	}
	wantMSAA := cfg.MSAA
	if wantMSAA < 0 {
		wantMSAA = 0
	}
	if s.session == nil ||
		s.sessW != w ||
		s.sessH != h ||
		s.sessShading != wantShading ||
		s.sessMatcap != wantMatcap ||
		s.sessTransp != wantTransp ||
		s.sessLight != cfg.LightingRev ||
		s.sessDevice != wantDevice ||
		s.sessMSAA != wantMSAA {
		s.closeSession()
		sess, err := s.openSession(w, h, wantShading, wantMatcap, wantTransp, wantDevice, wantMSAA, cfg.Shading)
		if err != nil {
			return nil, kiln.DeviceInfo{}, err
		}
		s.session = sess
		s.sessW, s.sessH = w, h
		s.sessShading = wantShading
		s.sessMatcap = wantMatcap
		s.sessTransp = wantTransp
		s.sessLight = cfg.LightingRev
		s.sessDevice = wantDevice
		s.sessMSAA = wantMSAA
	}

	img, _, err := s.session.Render(cam)
	devInfo := s.session.Device()
	if err != nil && !errors.Is(err, kiln.ErrEmptyRender) {
		return nil, devInfo, err
	}
	if img == nil {
		img = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if cfg.ShowGrid {
		if len(s.gridLines) == 0 && s.scene.Built() != nil {
			bounds, hasBounds := s.scene.Built().WorldBounds()
			s.gridLines = buildGridVertices(bounds, hasBounds)
		}
		if len(s.gridLines) > 0 {
			drawLinesSoftware(img, s.gridLines, cam)
		}
	}
	if (cfg.Shading == ShadingWireframe || cfg.ShowWireframe) && s.scene.Built() != nil {
		drawWireframeSoftware(img, s.scene.Built(), cam)
	}
	if cfg.ShowBounds && s.scene.Built() != nil {
		if verts := buildBoundsVertices(s.scene.Built()); len(verts) > 0 {
			drawLinesSoftware(img, verts, cam)
		}
	}
	if cfg.ShowSkeleton && s.scene.Built() != nil {
		if verts := buildSkeletonVertices(s.scene.Built()); len(verts) > 0 {
			drawLinesSoftware(img, verts, cam)
		}
	}
	if cfg.ShowColliders && s.scene.Built() != nil {
		if verts := buildColliderVertices(s.scene.Built()); len(verts) > 0 {
			drawLinesSoftware(img, verts, cam)
		}
	}
	// When a solid opaque background is requested without drawing the skybox,
	// composite the transparent premultiplied render over Background.
	if wantTransp && cfg.Background != 0 {
		compositeOverSolid(img, cfg.Background)
	}
	return img, devInfo, nil
}

func (s *stillSession) resolvedMSAA(fallback int) int {
	if s != nil && s.session != nil {
		if m := s.session.Options().MSAA; m > 0 {
			return m
		}
	}
	if fallback > 0 {
		return fallback
	}
	return defaultCPUMSAA
}

func (s *stillSession) Close() error {
	if s == nil {
		return nil
	}
	s.closeSession()
	s.scene = nil
	s.gridLines = nil
	return nil
}

func (s *stillSession) openSession(w, h int, wantShading, wantMatcap string, wantTransp bool, wantDevice string, wantMSAA int, shading Shading) (*kiln.Session, error) {
	open := func(dev string, msaa int) (*kiln.Session, error) {
		return kiln.NewSession(s.scene, kiln.SessionOptions{
			Width:       w,
			Height:      h,
			Transparent: wantTransp,
			MSAA:        msaa,
			FXAA:        kiln.FXAAOff,
			Shading:     wantShading,
			Matcap:      wantMatcap,
			Device:      dev,
		})
	}
	if wantMSAA > 0 {
		return open(wantDevice, wantMSAA)
	}
	// Auto MSAA (0): default to 4x on a hardware GPU and 1x on CPU software
	// rendering (where 4x MSAA adds substantial frame time), dropping to 1x for
	// scenes that require single-sampled rendering (SSR, DOF, or fog volumes).
	if wantDevice == kiln.DeviceCPU || sceneRequiresSingleSample(s.scene, shading) {
		return open(wantDevice, defaultCPUMSAA)
	}
	if wantDevice == kiln.DeviceGPU {
		return open(kiln.DeviceGPU, defaultGPUMSAA)
	}
	// DeviceAuto: try the hardware GPU with 4x MSAA first so GPU stills are
	// antialiased by default without paying CPU 4x MSAA cost on fallback.
	sess, err := open(kiln.DeviceGPU, defaultGPUMSAA)
	if err == nil && sess.Device().Device == kiln.DeviceGPU {
		return sess, nil
	}
	if sess != nil {
		_ = sess.Close()
	}
	return open(kiln.DeviceAuto, defaultCPUMSAA)
}

func sceneRequiresSingleSample(sc *kiln.Scene, shading Shading) bool {
	if sc == nil || sc.Built() == nil {
		return false
	}
	if normalizeShading(shading) != ShadingLit {
		return false
	}
	b := sc.Built()
	if b.Environment.HasSSR || len(b.FogVolumes) > 0 || len(b.SmokeDomains) > 0 {
		return true
	}
	for _, c := range b.Cameras {
		if _, ok := c.DepthOfField(nil, 1); ok {
			return true
		}
	}
	return false
}

func resolveViewMSAA(requested int, useGPU bool, sc *kiln.Scene, shading Shading) int {
	if requested > 0 {
		if requested == 1 {
			return 1
		}
		return defaultGPUMSAA
	}
	if !useGPU || sceneRequiresSingleSample(sc, shading) {
		return defaultCPUMSAA
	}
	return defaultGPUMSAA
}

// compositeOverSolid composites premultiplied RGBA pixels in dst over solid color bg.
func compositeOverSolid(dst *image.RGBA, bg core.Color) {
	if dst == nil {
		return
	}
	br := float32((bg >> 24) & 0xff)
	bgc := float32((bg >> 16) & 0xff)
	bb := float32((bg >> 8) & 0xff)
	ba := float32(bg&0xff) / 255.0
	if ba <= 0 {
		return
	}
	br *= ba
	bgc *= ba
	bb *= ba
	pix := dst.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		sa := float32(pix[i+3]) / 255.0
		inv := 1 - sa
		pix[i+0] = uint8(clamp255(float32(pix[i+0]) + br*inv))
		pix[i+1] = uint8(clamp255(float32(pix[i+1]) + bgc*inv))
		pix[i+2] = uint8(clamp255(float32(pix[i+2]) + bb*inv))
		pix[i+3] = uint8(clamp255((sa + ba*inv) * 255))
	}
}

func clampStillSize(w, h int, maxDim int) (int, int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if maxDim <= 0 || (w <= maxDim && h <= maxDim) {
		return w, h
	}
	if w >= h {
		return maxDim, max(1, h*maxDim/w)
	}
	return max(1, w*maxDim/h), maxDim
}
