package modelview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

const (
	maxSpinStepDelta       = 100 * time.Millisecond
	stillSessionIdle       = 400 * time.Millisecond
	stillSurfaceScale      = float32(1)
	defaultScaleSettleWait = 150 * time.Millisecond
)

// scaleSettleDelay controls how long reactive DisplayScaleFunc changes must
// settle before scheduling a sharper still render; tests may override it.
var scaleSettleDelay = defaultScaleSettleWait

// stillMaxDimCPU bounds off-GPU still dimensions; tests may override it to keep
// clamping tests fast on slow CI runners.
var stillMaxDimCPU = maxStillDimCPU

// testOnStillImage is an optional white-box hook used by package tests to
// observe still images delivered to a mounted View.
var testOnStillImage func(testID string, img *image.RGBA)

// stillSem bounds concurrent offscreen still renders across all mounted models
// so screens displaying dozens of models stay responsive without exhausting
// memory or CPU threads.
var stillSem = make(chan struct{}, max(2, min(4, runtime.NumCPU()/2)))

// Props configures a mounted 3D model view component.
//
// By default the background is transparent so the model composites over
// whatever the host draws underneath. At rest the component displays a still
// image and holds no GPU surface; it attaches a live gpu.View only while
// spinning, being dragged, or driven live by Controller.
type Props struct {
	// Source is the path to any Kiln-supported asset (.glb, .gltf, .obj, .stl,
	// *.scene.yaml, *.sculpt.yaml, *.cad.yaml, or *.assembly.yaml).
	// When SourceFunc is set, SourceFunc takes precedence and is tracked reactively.
	Source     string
	SourceFunc func() string

	// FS, when non-nil, reads Source and all of its dependencies strictly from
	// that filesystem via kiln.BuildFS instead of the local disk.
	FS     fs.FS
	FSFunc func() fs.FS

	// Scene supplies an already-built *kiln.Scene directly, skipping background
	// building. Ignored when Controller owns the scene.
	Scene *kiln.Scene

	// Angle sets the viewing angle in degrees (azimuth, elevation).
	// Nil defaults to DefaultAngle (35°, 20°). When AngleFunc is set, it is
	// tracked reactively and updates the view whenever the caller changes it.
	Angle     *Angle
	AngleFunc func() Angle

	// Spin rotates the model continuously around the vertical axis when a
	// hardware GPU is available. Without a hardware GPU, spinning is disabled so
	// the interface stays responsive.
	Spin     bool
	SpinFunc func() bool
	// SpinSpeed sets the rotation speed in degrees per second (<= 0 defaults to 30°/s).
	SpinSpeed float32

	// Interactive enables pointer-drag orbiting of the model.
	Interactive     bool
	InteractiveFunc func() bool

	// AllowPanZoom enables pan (Shift+left, middle, or right drag) and wheel/pinch
	// zoom in addition to orbit dragging. Leave false for embedded models inside
	// scrollable pages or zoomable canvases so wheel and pinch events pass through.
	AllowPanZoom bool

	// Lighting selects how the model is lit (default LightingAuto).
	Lighting     Lighting
	LightingFunc func() Lighting

	// Shading selects Lit (default), Clay, Wireframe, Normal, Unlit, Matcap, UV, FaceOrientation, AO, or Weights shading.
	Shading     Shading
	ShadingFunc func() Shading

	// Matcap selects the MatCap preset (clay, pearl, chrome, normal) when Shading is ShadingMatcap.
	Matcap string

	// ShowGrid draws a Y=0 ground reference grid when true.
	ShowGrid     bool
	ShowGridFunc func() bool

	// ShowWireframe overlays depth-tested triangle edges on top of the active shading mode.
	ShowWireframe bool
	// ShowBounds draws the world-space AABB wireframe box around the scene.
	ShowBounds bool
	// ShowSkeleton draws bone segments and joint markers for rigged models.
	ShowSkeleton bool
	// ShowColliders draws collision proxy wireframes for model, CSG, and node colliders.
	ShowColliders bool

	// ShowSky draws the scene's skybox over Background when true. Leave false
	// (the default) for transparent compositing over host UI.
	ShowSky     bool
	ShowSkyFunc func() bool

	// Background sets a solid backdrop color when non-zero. Zero (the default)
	// keeps the background transparent (alpha 0).
	Background     core.Color
	BackgroundFunc func() core.Color

	// CacheDir and CacheMaxBytes enable Kiln's bounded on-disk build cache.
	CacheDir      string
	CacheMaxBytes int64

	// BuildOptions configures optional build parameters (Params, Seed,
	// NormalizeSize, NoCenter, NoGround, Floor, Camera, Isolate, Hide, BakeProbes).
	BuildOptions kiln.BuildOptions

	// ReloadFunc, when set, triggers a background rebuild of the current Source
	// whenever its returned revision changes, preserving the current camera angle.
	ReloadFunc func() uint64

	// Device selects kiln.DeviceAuto (default), kiln.DeviceGPU, or kiln.DeviceCPU.
	Device string

	// MSAA sets the multisample antialiasing sample count for both stills and
	// live GPU frames (1 or 4). Zero (the default) uses 4 when a hardware GPU is
	// available (falling back to 1 for scenes that require single-sampled
	// rendering such as SSR, depth of field, or fog volumes) and 1 on CPU
	// fallback.
	MSAA int

	// DisplayScale multiplies the still render resolution beyond layout size
	// times the window pixel ratio when an ancestor scales the view (for example,
	// a zoomable canvas passing 3.0 at 300% zoom). Values <= 0 or non-finite
	// default to 1. When DisplayScaleFunc is set, it takes precedence and is
	// tracked reactively: continuous scale changes keep the existing still on
	// screen and trigger a single re-render once the scale settles, clamped to
	// the maximum still dimensions; zooming out reuses the sharper still without
	// re-rendering.
	DisplayScale     float32
	DisplayScaleFunc func() float32

	// Controller optionally binds an imperative Controller for advanced hosts
	// such as kiln-preview.
	Controller *Controller

	// OnDragEnd runs when a pointer orbit drag finishes, reporting the final
	// normalized viewing angle in degrees.
	OnDragEnd func(Angle)
	// OnCameraChange runs whenever user interaction updates the orbit camera.
	OnCameraChange func(OrbitCamera)
	// OnBuild runs after each draft or full build succeeds, reporting the
	// discovered file dependencies and diagnostics so hosts can watch for edits.
	OnBuild func(BuildEvent)
	// OnError runs when a build, load, or GPU rendering error occurs. On reload
	// failure the last good model remains displayed.
	OnError func(ErrorEvent)

	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	Children  []core.Node
	OnLayout  func(core.Bounds)
	Ref       *core.Ref
	Label     string
	LabelFunc func() string
	TestID    string
}

// Render implements core.Node so Props can be placed directly in a view tree
// or mounted via View(cx, props).
func (p Props) Render(cx *core.Scope) core.Node {
	return View(cx, p)
}

type dragKind uint8

const (
	dragNone dragKind = iota
	dragOrbit
	dragPan
)

type pointerGesture struct {
	kind         dragKind
	button       core.MouseButton
	lastPagePos  core.Point
	lastLocalPos core.Point
	pinchLast    float32
	moved        bool
}

type stillJob struct {
	scene       *kiln.Scene
	cam         OrbitCamera
	w           int
	h           int
	cfg         stillRenderConfig
	sceneRev    uint64
	renderRev   uint64
	expectEmpty bool
}

type stillWorker struct {
	mu      sync.Mutex
	pending *stillJob
	closed  bool
	started bool
	wake    chan struct{}
	done    chan struct{}
	onImage func(img *image.RGBA, sceneRev, renderRev uint64, msaa int)
}

func newStillWorker(onImage func(img *image.RGBA, sceneRev, renderRev uint64, msaa int)) *stillWorker {
	return &stillWorker{
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
		onImage: onImage,
	}
}

func (w *stillWorker) Schedule(job stillJob) {
	if w == nil || job.scene == nil || job.w <= 0 || job.h <= 0 {
		return
	}
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.pending = &job
	if !w.started {
		w.started = true
		go w.loop()
	}
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *stillWorker) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	w.pending = nil
	started := w.started
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
	if started {
		// Let the worker finish or exit cleanly in the background; we do not
		// block the UI engine goroutine on a slow CPU render.
	}
}

func (w *stillWorker) loop() {
	defer close(w.done)
	var sess stillSession
	defer func() { _ = sess.Close() }()

	idleTimer := time.NewTimer(stillSessionIdle)
	if !idleTimer.Stop() {
		select {
		case <-idleTimer.C:
		default:
		}
	}
	defer idleTimer.Stop()
	idleActive := false

	for {
		w.mu.Lock()
		if w.closed {
			w.mu.Unlock()
			return
		}
		job := w.pending
		w.pending = nil
		w.mu.Unlock()

		if job == nil {
			if idleActive {
				select {
				case <-w.wake:
					if !idleTimer.Stop() {
						select {
						case <-idleTimer.C:
						default:
						}
					}
					idleActive = false
				case <-idleTimer.C:
					// Release the offscreen kiln.Session once idle so resting
					// models hold only their rendered *image.RGBA.
					_ = sess.Close()
					idleActive = false
				}
			} else {
				<-w.wake
			}
			continue
		}

		// Acquire a bounded still-render slot while checking for closure.
		stillSem <- struct{}{}
		w.mu.Lock()
		closed := w.closed
		w.mu.Unlock()
		if closed {
			<-stillSem
			return
		}

		sess.SetScene(job.scene)
		sceneCam := job.cam.SceneCamera(float32(job.w), float32(job.h))
		img, _, err := sess.render(sceneCam, job.w, job.h, job.cfg)
		<-stillSem

		w.mu.Lock()
		closed = w.closed
		morePending := w.pending != nil
		w.mu.Unlock()
		if closed {
			return
		}
		if err == nil && img != nil && w.onImage != nil {
			w.onImage(img, job.sceneRev, job.renderRev, job.cfg.MSAA)
		}
		if !morePending {
			idleTimer.Reset(stillSessionIdle)
			idleActive = true
		}
	}
}

// View mounts an embeddable 3D model component configured by props.
func View(cx *core.Scope, props Props) core.Node {
	deviceMode := props.Device
	if deviceMode == "" {
		deviceMode = kiln.DeviceAuto
	}

	readSource := func() string {
		if props.SourceFunc != nil {
			return props.SourceFunc()
		}
		return props.Source
	}
	readFS := func() fs.FS {
		if props.FSFunc != nil {
			return props.FSFunc()
		}
		return props.FS
	}
	readSpin := func() bool {
		if props.SpinFunc != nil {
			return props.SpinFunc()
		}
		return props.Spin
	}
	readInteractive := func() bool {
		if props.InteractiveFunc != nil {
			return props.InteractiveFunc()
		}
		return props.Interactive
	}
	readLighting := func() Lighting {
		if props.LightingFunc != nil {
			return props.LightingFunc()
		}
		return props.Lighting
	}
	readShading := func() Shading {
		if props.ShadingFunc != nil {
			return props.ShadingFunc()
		}
		return props.Shading
	}
	readShowGrid := func() bool {
		if props.ShowGridFunc != nil {
			return props.ShowGridFunc()
		}
		return props.ShowGrid
	}
	readShowSky := func() bool {
		if props.ShowSkyFunc != nil {
			return props.ShowSkyFunc()
		}
		return props.ShowSky
	}
	readBackground := func() core.Color {
		if props.BackgroundFunc != nil {
			return props.BackgroundFunc()
		}
		return props.Background
	}

	spinSpeed := props.SpinSpeed
	if spinSpeed <= 0 || !isFinite32(spinSpeed) {
		spinSpeed = DefaultSpinSpeed
	}

	noEnvGPU := !cx.Env().SupportsGPU()
	gpuFailedSig := core.NewSignal(cx, deviceMode == kiln.DeviceCPU || (noEnvGPU && deviceMode != kiln.DeviceGPU))
	if noEnvGPU && deviceMode == kiln.DeviceGPU && props.OnError != nil {
		cx.Post(func() {
			if !cx.Disposed() {
				props.OnError(ErrorEvent{Err: errors.New("modelview: -device gpu: this window has no hardware GPU view")})
			}
		})
	}

	canUseGPU := func() bool {
		if deviceMode == kiln.DeviceCPU || noEnvGPU {
			return false
		}
		return !gpuFailedSig.Get()
	}

	// Signals driving UI updates.
	stillVerSig := core.NewSignal(cx, uint64(0))
	liveDrawnSig := core.NewSignal(cx, false)
	draggingSig := core.NewSignal(cx, false)
	gpuMountedSig := core.NewSignal(cx, false)
	gpuNoMSAA4Sig := core.NewSignal(cx, false)
	liveSamplesSig := core.NewSignal(cx, defaultGPUMSAA)
	hasSceneSig := core.NewSignal(cx, false)
	ctrlTickSig := core.NewSignal(cx, uint64(0))

	// Engine-goroutine-confined state.
	var (
		currentAsset *builtAsset
		activeScene  *kiln.Scene
		sceneRev     uint64
		animRev      uint64 = 1
		lightingRev  uint64 = 1
		renderRev    uint64 = 1

		orbitCam        = DefaultCamera()
		hasFramedBounds bool
		lastExtAngle    Angle
		hasExtAngle     bool

		layoutW      float32
		layoutH      float32
		displayScale = normalizeDisplayScale(props.DisplayScale)

		stillImg       *image.RGBA
		stillImgVer    uint64
		stillSceneRev  uint64
		stillRenderRev uint64
		stillW         int
		stillH         int
		stillMSAA      int

		schedSceneRev  uint64
		schedRenderRev uint64
		schedW         int
		schedH         int
		schedMSAA      int

		scaleSettleTimer *time.Timer
		scaleSettleGen   uint64
		hasDisplayScale  bool

		// Live GPU state (only populated while gpuMountedSig is true).
		gpuR         *gpuRenderer
		gpuDev       *gpu.Device
		gpuSceneRev  uint64
		gpuDrawn     bool
		gpuPresented bool
		gpuDraining  bool
		gpuWantExit  bool

		// Build cancellation state.
		buildCancel   context.CancelFunc
		buildGen      atomic.Uint64
		lastBuildSrc  string
		lastBuildFS   fs.FS
		lastReloadRev uint64
		hasBuiltOnce  bool

		gest pointerGesture
	)

	// Initialize angle from static props if provided.
	if props.Angle != nil {
		a := props.Angle.Normalized()
		orbitCam.Azimuth = a.Azimuth
		orbitCam.Elevation = a.Elevation
		lastExtAngle = a
		hasExtAngle = true
	}

	// Initialize static Scene if provided (and no Controller scene overrides it).
	if props.Controller == nil && props.Scene != nil && props.Scene.Built() != nil {
		activeScene = props.Scene
		sceneRev = 1
		hasSceneSig.Set(true)
		if b, ok, err := props.Scene.Bounds(""); err == nil && ok {
			a := DefaultAngle
			if hasExtAngle {
				a = lastExtAngle
			}
			orbitCam = FrameBounds(b, a)
			hasFramedBounds = true
		}
	}

	worker := newStillWorker(func(img *image.RGBA, sRev, rRev uint64, msaa int) {
		cx.Post(func() {
			if cx.Disposed() || img == nil {
				return
			}
			// Ignore stills from a superseded scene or render revision unless we have no image yet.
			if stillImg != nil && (sRev < stillSceneRev || (sRev == stillSceneRev && rRev < stillRenderRev)) {
				return
			}
			stillImg = img
			stillSceneRev = sRev
			stillRenderRev = rRev
			stillW = img.Bounds().Dx()
			stillH = img.Bounds().Dy()
			stillMSAA = msaa
			stillImgVer++
			stillVerSig.Set(stillImgVer)
			if hook := testOnStillImage; hook != nil {
				hook(props.TestID, img)
			}
		})
	})

	type viewRenderOpts struct {
		Shading       Shading
		Matcap        string
		ShowGrid      bool
		ShowWireframe bool
		ShowBounds    bool
		ShowSkeleton  bool
		ShowColliders bool
		ShowSky       bool
		Background    core.Color
	}

	effectiveRenderOpts := func() viewRenderOpts {
		if props.Controller != nil {
			cs := props.Controller.snapshot()
			return viewRenderOpts{
				Shading:       normalizeShading(cs.Shading),
				Matcap:        normalizeMatcap(cs.Matcap),
				ShowGrid:      cs.ShowGrid,
				ShowWireframe: cs.ShowWireframe,
				ShowBounds:    cs.ShowBounds,
				ShowSkeleton:  cs.ShowSkeleton,
				ShowColliders: cs.ShowColliders,
				ShowSky:       cs.ShowSky,
				Background:    cs.Background,
			}
		}
		return viewRenderOpts{
			Shading:       normalizeShading(readShading()),
			Matcap:        normalizeMatcap(props.Matcap),
			ShowGrid:      readShowGrid(),
			ShowWireframe: props.ShowWireframe,
			ShowBounds:    props.ShowBounds,
			ShowSkeleton:  props.ShowSkeleton,
			ShowColliders: props.ShowColliders,
			ShowSky:       readShowSky(),
			Background:    readBackground(),
		}
	}

	effectiveMSAA := func(useGPU bool, sh Shading) int {
		return resolveViewMSAA(props.MSAA, useGPU && !gpuNoMSAA4Sig.GetUntracked(), activeScene, sh)
	}

	currentStillTarget := func() (pw, ph, msaa int, dev string, ro viewRenderOpts) {
		ro = effectiveRenderOpts()
		useGPU := canUseGPU() && !isCPURasterShading(ro.Shading)
		pw, ph = computeStillSize(layoutW, layoutH, cx.Env().PixelRatio(), displayScale, useGPU)
		msaa = effectiveMSAA(useGPU, ro.Shading)
		if useGPU {
			dev = deviceMode
		} else {
			dev = kiln.DeviceCPU
		}
		return pw, ph, msaa, dev, ro
	}

	stillCoversTarget := func(pw, ph, msaa int) bool {
		if stillImg != nil &&
			stillSceneRev == sceneRev &&
			stillRenderRev == renderRev &&
			stillW >= pw && stillH >= ph &&
			stillMSAA == msaa {
			return true
		}
		if schedSceneRev == sceneRev &&
			schedRenderRev == renderRev &&
			schedW >= pw && schedH >= ph &&
			schedMSAA == msaa {
			return true
		}
		return false
	}

	cancelScaleSettle := func() {
		scaleSettleGen++
		if scaleSettleTimer != nil {
			scaleSettleTimer.Stop()
			scaleSettleTimer = nil
		}
	}

	scheduleStill := func() {
		if activeScene == nil || activeScene.Built() == nil {
			return
		}
		cancelScaleSettle()
		pw, ph, msaa, dev, ro := currentStillTarget()
		if pw <= 0 || ph <= 0 {
			return
		}
		schedSceneRev = sceneRev
		schedRenderRev = renderRev
		schedW = pw
		schedH = ph
		schedMSAA = msaa
		worker.Schedule(stillJob{
			scene:     activeScene,
			cam:       orbitCam,
			w:         pw,
			h:         ph,
			sceneRev:  sceneRev,
			renderRev: renderRev,
			cfg: stillRenderConfig{
				Shading:       ro.Shading,
				Matcap:        ro.Matcap,
				ShowGrid:      ro.ShowGrid,
				ShowWireframe: ro.ShowWireframe,
				ShowBounds:    ro.ShowBounds,
				ShowSkeleton:  ro.ShowSkeleton,
				ShowColliders: ro.ShowColliders,
				ShowSky:       ro.ShowSky,
				Background:    ro.Background,
				LightingRev:   lightingRev,
				Device:        dev,
				MSAA:          msaa,
			},
		})
	}

	wantLiveNow := func() bool {
		if !canUseGPU() || !hasSceneSig.Get() {
			return false
		}
		if props.Controller != nil {
			_ = ctrlTickSig.Get()
		}
		if isCPURasterShading(effectiveRenderOpts().Shading) {
			return false
		}
		if draggingSig.Get() {
			return true
		}
		if readSpin() {
			return true
		}
		if props.Controller != nil {
			if props.Controller.snapshot().Live {
				return true
			}
		}
		return false
	}

	finishLiveUnmount := func() {
		gpuDraining = false
		gpuWantExit = false
		gpuPresented = false
		liveDrawnSig.Set(false)
		gpuMountedSig.Set(false)
	}

	// Capture the latest rendered GPU surface into the still image before
	// unmounting gpu.View so transitioning live -> still never flashes or jumps.
	beginLiveExit := func() {
		if !gpuMountedSig.GetUntracked() {
			return
		}
		if gpuDraining {
			return
		}
		if gpuDev == nil || !gpuDrawn {
			finishLiveUnmount()
			scheduleStill()
			return
		}
		gpuDraining = true
		dev := gpuDev
		w, h := dev.SurfaceSize()
		sRev := sceneRev
		rRev := renderRev
		capturedMSAA := liveSamplesSig.GetUntracked()
		if w <= 0 || h <= 0 {
			finishLiveUnmount()
			scheduleStill()
			return
		}
		dev.ReadSurface(func(rgba []byte, err error) {
			if cx.Disposed() {
				return
			}
			if !gpuDraining {
				// Live mode resumed while ReadSurface was in flight.
				return
			}
			if err == nil && len(rgba) >= w*h*4 {
				img := image.NewRGBA(image.Rect(0, 0, w, h))
				copy(img.Pix, rgba[:w*h*4])
				stillImg = img
				stillSceneRev = sRev
				stillRenderRev = rRev
				stillW = w
				stillH = h
				stillMSAA = capturedMSAA
				stillImgVer++
				stillVerSig.Set(stillImgVer)
				if hook := testOnStillImage; hook != nil {
					hook(props.TestID, img)
				}
				finishLiveUnmount()
				// If DisplayScale needs a higher-resolution still than the live
				// surface captured, re-render in the background while keeping this
				// captured frame visible so there is no flash.
				if pw, ph, msaa, _, _ := currentStillTarget(); pw > 0 && ph > 0 && !stillCoversTarget(pw, ph, msaa) {
					scheduleStill()
				}
				return
			}
			finishLiveUnmount()
			scheduleStill()
		})
	}

	syncLiveSamples := func() {
		ro := effectiveRenderOpts()
		want := resolveViewMSAA(props.MSAA, !gpuNoMSAA4Sig.GetUntracked(), activeScene, ro.Shading)
		if liveSamplesSig.GetUntracked() != want {
			liveSamplesSig.Set(want)
		}
	}

	// Subscribe to imperative Controller updates when provided.
	var unsubCtrl func()
	if props.Controller != nil {
		syncFromController := func(initial bool) {
			cs := props.Controller.snapshot()
			if cs.HasScene && cs.Scene != nil && cs.Scene.Built() != nil {
				activeScene = cs.Scene
				sceneRev = cs.SceneRev
				hasSceneSig.Set(true)
			}
			if cs.HasCamera {
				orbitCam = cs.Camera
				hasFramedBounds = true
			}
			animRev = cs.AnimRev
			lightingRev = cs.LightingRev
			renderRev++
			if !initial {
				ctrlTickSig.Set(cs.Revision)
				if gpuMountedSig.GetUntracked() {
					syncLiveSamples()
				} else {
					scheduleStill()
				}
			}
		}
		syncFromController(true)
		unsubCtrl = props.Controller.subscribe(func() {
			if cx.Disposed() {
				return
			}
			cx.Post(func() {
				if cx.Disposed() {
					return
				}
				syncFromController(false)
			})
		})
	}

	// Track live mode transitions: mount gpu.View only when live is needed and
	// release it (after capturing the last frame) when returning to rest.
	cx.Effect(func() {
		live := wantLiveNow()
		noMSAA4 := gpuNoMSAA4Sig.Get()
		if live {
			gpuDraining = false
			gpuWantExit = false
			ro := effectiveRenderOpts()
			wantSamples := resolveViewMSAA(props.MSAA, !noMSAA4, activeScene, ro.Shading)
			if liveSamplesSig.GetUntracked() != wantSamples {
				liveSamplesSig.Set(wantSamples)
			}
			if !gpuMountedSig.GetUntracked() {
				gpuMountedSig.Set(true)
			} else if gpuPresented {
				liveDrawnSig.Set(true)
			}
			return
		}
		if gpuMountedSig.GetUntracked() {
			if isCPURasterShading(effectiveRenderOpts().Shading) {
				finishLiveUnmount()
				scheduleStill()
				return
			}
			// If a frame with the latest renderRev has already been submitted,
			// read it back now; otherwise mark gpuWantExit so OnFrame captures it
			// right after drawing the latest state.
			if gpuR != nil && gpuDrawn && gpuR.lastRev == renderRev {
				beginLiveExit()
			} else {
				gpuWantExit = true
				if gpuDev == nil {
					finishLiveUnmount()
					scheduleStill()
				}
			}
		}
	})

	// Track reactive DisplayScaleFunc changes: keep the current still visible
	// while zooming continuously and trigger one re-render after the scale
	// settles. Zooming out reuses the sharper still without re-rendering.
	if props.DisplayScaleFunc != nil {
		cx.Effect(func() {
			s := normalizeDisplayScale(props.DisplayScaleFunc())
			if !hasDisplayScale {
				hasDisplayScale = true
				displayScale = s
				return
			}
			if s == displayScale {
				return
			}
			displayScale = s
			cancelScaleSettle()
			if activeScene == nil || activeScene.Built() == nil || layoutW <= 0 || layoutH <= 0 || gpuMountedSig.GetUntracked() {
				return
			}
			pw, ph, msaa, _, _ := currentStillTarget()
			if pw <= 0 || ph <= 0 || stillCoversTarget(pw, ph, msaa) {
				return
			}
			gen := scaleSettleGen
			delay := scaleSettleDelay
			if delay <= 0 {
				scheduleStill()
				return
			}
			scaleSettleTimer = time.AfterFunc(delay, func() {
				cx.Post(func() {
					if cx.Disposed() || scaleSettleGen != gen || gpuMountedSig.GetUntracked() {
						return
					}
					pw, ph, msaa, _, _ := currentStillTarget()
					if pw <= 0 || ph <= 0 || stillCoversTarget(pw, ph, msaa) {
						return
					}
					scheduleStill()
				})
			})
		})
	}

	// Track AngleFunc updates from the host when not actively dragging.
	if props.AngleFunc != nil {
		cx.Effect(func() {
			a := props.AngleFunc().Normalized()
			if hasExtAngle && a == lastExtAngle {
				return
			}
			lastExtAngle = a
			hasExtAngle = true
			if draggingSig.GetUntracked() {
				return
			}
			orbitCam.Azimuth = a.Azimuth
			orbitCam.Elevation = a.Elevation
			renderRev++
			if gpuMountedSig.GetUntracked() {
				syncLiveSamples()
			} else {
				scheduleStill()
			}
		})
	}

	// Track lighting/shading/grid/sky/background prop changes when not driven by Controller.
	if props.Controller == nil {
		cx.Effect(func() {
			l := readLighting()
			_ = readShading()
			_ = readShowGrid()
			_ = readShowSky()
			_ = readBackground()
			if currentAsset != nil && currentAsset.Lighting != l {
				currentAsset.setLighting(l)
				lightingRev++
			}
			renderRev++
			if gpuMountedSig.GetUntracked() {
				syncLiveSamples()
			} else {
				scheduleStill()
			}
		})
	}

	// Background build effect: rebuild whenever Source, FS, or ReloadFunc changes.
	if props.Controller == nil && props.Scene == nil {
		cx.Effect(func() {
			src := strings.TrimSpace(readSource())
			fsys := readFS()
			var reloadRev uint64
			if props.ReloadFunc != nil {
				reloadRev = props.ReloadFunc()
			}
			if hasBuiltOnce && src == lastBuildSrc && fsys == lastBuildFS && reloadRev == lastReloadRev {
				return
			}
			sameSource := hasBuiltOnce && src == lastBuildSrc && fsys == lastBuildFS
			hasBuiltOnce = true
			lastBuildSrc = src
			lastBuildFS = fsys
			lastReloadRev = reloadRev

			if buildCancel != nil {
				buildCancel()
				buildCancel = nil
			}
			gen := buildGen.Add(1)
			if src == "" {
				return
			}

			ctx, cancel := context.WithCancel(context.Background())
			buildCancel = cancel
			req := buildRequest{
				Source:        src,
				FS:            fsys,
				CacheDir:      props.CacheDir,
				CacheMaxBytes: props.CacheMaxBytes,
				BuildOptions:  props.BuildOptions,
				Lighting:      readLighting(),
			}

			go runBuildPipeline(ctx, req,
				func(asset *builtAsset) {
					cx.Post(func() {
						if cx.Disposed() || buildGen.Load() != gen {
							return
						}
						prevAsset := currentAsset
						currentAsset = asset
						activeScene = asset.Scene
						sceneRev++
						lightingRev++
						hasSceneSig.Set(true)

						// Frame camera on first load or when switching to a different source;
						// keep the user's current camera across draft->full and reloads.
						if (!sameSource && (prevAsset == nil || prevAsset.Event.Quality != kiln.QualityDraft || asset.Quality != kiln.QualityFull)) || !hasFramedBounds {
							if asset.HasBounds {
								a := DefaultAngle
								if hasExtAngle {
									a = lastExtAngle
								} else if props.AngleFunc != nil {
									a = props.AngleFunc().Normalized()
								}
								orbitCam = FrameBounds(asset.Bounds, a)
								hasFramedBounds = true
							}
						}
						renderRev++
						if gpuMountedSig.GetUntracked() {
							syncLiveSamples()
						} else {
							scheduleStill()
						}
						if props.OnBuild != nil {
							props.OnBuild(asset.Event)
						}
					})
				},
				func(errEv ErrorEvent) {
					cx.Post(func() {
						if cx.Disposed() || buildGen.Load() != gen {
							return
						}
						// Keep the last good model displayed on reload failure.
						if props.OnError != nil {
							props.OnError(errEv)
						}
					})
				},
			)
		})
	}

	// Spin turntable loop: active only when hardware GPU is available, Spin is on,
	// a scene is loaded, and the user is not currently dragging.
	cx.Effect(func() {
		if !canUseGPU() || !readSpin() || !hasSceneSig.Get() || draggingSig.Get() {
			return
		}
		var (
			lastAt  time.Time
			stopRAF func()
			step    func(at time.Time)
		)
		step = func(at time.Time) {
			if cx.Disposed() || !canUseGPU() || !readSpin() || !hasSceneSig.Get() || draggingSig.Get() {
				return
			}
			if !lastAt.IsZero() {
				dt := at.Sub(lastAt)
				if dt > maxSpinStepDelta {
					dt = maxSpinStepDelta
				}
				if dt > 0 {
					orbitCam.Orbit(float32(dt.Seconds())*spinSpeed, 0)
					if props.Controller != nil {
						props.Controller.SetCamera(orbitCam)
					}
					renderRev++
				}
			}
			lastAt = at
			if !cx.Disposed() && canUseGPU() && readSpin() && !draggingSig.Get() {
				stopRAF = cx.RequestAnimationFrame(step)
			}
		}
		stopRAF = cx.RequestAnimationFrame(step)
		cx.Cleanup(func() {
			if stopRAF != nil {
				stopRAF()
				stopRAF = nil
			}
		})
	})

	cx.Cleanup(func() {
		cancelScaleSettle()
		buildGen.Add(1)
		if buildCancel != nil {
			buildCancel()
			buildCancel = nil
		}
		if unsubCtrl != nil {
			unsubCtrl()
			unsubCtrl = nil
		}
		worker.Close()
		_ = gpuR.Close()
		gpuR = nil
		gpuDev = nil
		gpuDrawn = false
		gpuPresented = false
		gpuDraining = false
		gpuWantExit = false
	})

	fillStyle := core.Style{
		Position: core.Absolute,
		Top:      core.Pt(0),
		Right:    core.Pt(0),
		Bottom:   core.Pt(0),
		Left:     core.Pt(0),
	}

	stillCanvas := core.Canvas{
		TestID: childTestID(props.TestID, "still"),
		Label:  props.Label,
		Style:  fillStyle,
		Draw: func(d *core.Drawing, size core.Size) {
			if liveDrawnSig.Get() {
				return
			}
			_ = stillVerSig.Get()
			if stillImg == nil || size.Width <= 0 || size.Height <= 0 {
				return
			}
			d.DrawImageIn(
				core.ImageSource{Pixels: stillImg, Version: stillImgVer},
				0, 0, float32(size.Width), float32(size.Height),
			)
		},
	}

	fallBackGPU := func(reason string) {
		_ = gpuR.Close()
		gpuR = nil
		gpuDev = nil
		gpuDrawn = false
		gpuPresented = false
		gpuDraining = false
		gpuWantExit = false
		liveDrawnSig.Set(false)
		if deviceMode == kiln.DeviceGPU {
			if props.OnError != nil {
				props.OnError(ErrorEvent{Err: fmt.Errorf("modelview: -device gpu: %s", reason)})
			}
			return
		}
		gpuFailedSig.Set(true)
		gpuMountedSig.Set(false)
		scheduleStill()
	}

	makeLiveLayer := func(samples int) core.Node {
		return core.Show{
			When: func() bool { return gpuMountedSig.Get() && liveSamplesSig.Get() == samples },
			Then: func(liveCX *core.Scope) core.Node {
				var (
					localR   *gpuRenderer
					localDev *gpu.Device
				)
				liveCX.Cleanup(func() {
					_ = localR.Close()
					if gpuR == localR {
						gpuR = nil
					}
					if gpuDev == localDev {
						gpuDev = nil
						gpuDrawn = false
						gpuPresented = false
						gpuDraining = false
						gpuWantExit = false
						if !cx.Disposed() {
							liveDrawnSig.Set(false)
						}
					}
					localR = nil
					localDev = nil
				})
				return gpu.View(liveCX, gpu.ViewProps{
					TestID:      childTestID(props.TestID, "gpu"),
					DepthFormat: liveDepthFormat,
					SampleCount: samples,
					Style:       fillStyle,
					OnReady: func(dev *gpu.Device) {
						_ = localR.Close()
						if gpuR == localR {
							gpuR = nil
						}
						localR = nil
						localDev = dev
						gpuDev = dev
						gpuSceneRev = 0
						gpuDrawn = false
						gpuPresented = false
						liveDrawnSig.Set(false)
						if samples > 1 && props.MSAA <= 0 && !dev.Features().MSAA4x {
							gpuNoMSAA4Sig.Set(true)
							return
						}
						if activeScene == nil || activeScene.Built() == nil {
							return
						}
						r, err := newGPURenderer(dev, activeScene.Built(), samples)
						if err != nil {
							fallBackGPU(err.Error())
							return
						}
						localR = r
						gpuR = r
						gpuSceneRev = sceneRev
					},
					OnFrame: func(f *gpu.Frame) {
						if f == nil || gpuDev == nil || gpuDev != localDev {
							return
						}
						if activeScene == nil || activeScene.Built() == nil {
							return
						}
						if localR == nil {
							r, err := newGPURenderer(gpuDev, activeScene.Built(), samples)
							if err != nil {
								fallBackGPU(err.Error())
								return
							}
							localR = r
							gpuR = r
							gpuSceneRev = sceneRev
						} else if sceneRev != gpuSceneRev {
							if err := localR.SetBuilt(activeScene.Built(), lightingRev); err != nil {
								fallBackGPU(err.Error())
								return
							}
							gpuSceneRev = sceneRev
						}
						w, h := f.Size()
						if w <= 0 || h <= 0 {
							return
						}
						ro := effectiveRenderOpts()
						cam := orbitCam.SceneCamera(float32(w), float32(h))
						drew, err := localR.Render(f, cam, renderRev, w, h, gpuFrameOptions{
							Shading:       ro.Shading,
							ShowGrid:      ro.ShowGrid,
							ShowWireframe: ro.ShowWireframe,
							ShowBounds:    ro.ShowBounds,
							ShowSkeleton:  ro.ShowSkeleton,
							ShowColliders: ro.ShowColliders,
							ShowSky:       ro.ShowSky,
							Background:    ro.Background,
							LightingRev:   lightingRev,
							AnimRev:       animRev,
						})
						if err != nil {
							fallBackGPU(err.Error())
							return
						}
						if drew {
							firstLiveFrame := !gpuDrawn
							gpuDrawn = true
							if firstLiveFrame {
								// Submit now so we can wait for the GPU to finish the
								// first frame before hiding the still canvas, avoiding
								// an empty frame while pipelines compile on real GPUs.
								f.Submit()
								fence := f.Fence()
								if fence == nil || fence.Signaled() {
									gpuPresented = true
									if !gpuDraining {
										liveDrawnSig.Set(true)
									}
								} else {
									dev := localDev
									go func() {
										fence.Wait()
										cx.Post(func() {
											if cx.Disposed() || gpuDev != dev || !gpuDrawn || !gpuMountedSig.GetUntracked() {
												return
											}
											gpuPresented = true
											if !gpuDraining {
												liveDrawnSig.Set(true)
											}
										})
									}()
								}
							} else if gpuPresented && !gpuDraining {
								liveDrawnSig.Set(true)
							}
						}
						if gpuWantExit && gpuDrawn && !gpuDraining {
							// Defer exit capture to after EndFrame submits this frame.
							cx.Post(func() {
								if !cx.Disposed() && gpuWantExit && !wantLiveNow() {
									beginLiveExit()
								}
							})
						}
					},
					OnDeviceLost: func(ev gpu.DeviceLostEvent) {
						fallBackGPU(fmt.Sprintf("GPU device lost: %v", ev))
					},
					OnError: func(err gpu.Error) {
						if err.Code == gpu.ErrUnsupported || localR == nil {
							fallBackGPU(err.Error())
						}
					},
				})
			},
		}
	}

	syncCameraAfterGesture := func() {
		if props.Controller != nil {
			props.Controller.SetCamera(orbitCam)
		}
		if props.OnCameraChange != nil {
			props.OnCameraChange(orbitCam)
		}
		renderRev++
		if !gpuMountedSig.GetUntracked() {
			scheduleStill()
		}
	}

	inputLayer := core.View{
		TestID: childTestID(props.TestID, "input"),
		Style:  fillStyle,
		OnMouseDown: func(ev core.MouseButtonEvent) {
			if !readInteractive() && !props.AllowPanZoom {
				return
			}
			switch ev.Button {
			case core.MouseButtonLeft:
				if props.AllowPanZoom && ev.Modifiers.Shift {
					gest.kind = dragPan
				} else if readInteractive() {
					gest.kind = dragOrbit
				} else {
					return
				}
			case core.MouseButtonMiddle, core.MouseButtonRight:
				if !props.AllowPanZoom {
					return
				}
				gest.kind = dragPan
			default:
				return
			}
			gest.button = ev.Button
			gest.lastPagePos = ev.PagePosition
			gest.lastLocalPos = ev.Position
			gest.moved = false
		},
		OnMouseMove: func(ev core.MouseEvent) {
			if gest.kind == dragNone {
				return
			}
			if ev.PressedButton != gest.button {
				wasOrbit := gest.kind == dragOrbit
				moved := gest.moved
				gest.kind = dragNone
				if moved {
					draggingSig.Set(false)
				}
				if wasOrbit && moved && props.OnDragEnd != nil {
					props.OnDragEnd(orbitCam.Angle())
				}
				return
			}
			switch gest.kind {
			case dragOrbit:
				// Use PagePosition deltas so orbit sensitivity stays natural
				// even when an ancestor canvas applies a scale transform.
				dx := float32(ev.PagePosition.X - gest.lastPagePos.X)
				dy := float32(ev.PagePosition.Y - gest.lastPagePos.Y)
				gest.lastPagePos = ev.PagePosition
				if dx == 0 && dy == 0 {
					return
				}
				if !gest.moved {
					gest.moved = true
					draggingSig.Set(true)
				}
				orbitCam.OrbitPixels(dx, dy)
				syncCameraAfterGesture()
			case dragPan:
				dx := float32(ev.Position.X - gest.lastLocalPos.X)
				dy := float32(ev.Position.Y - gest.lastLocalPos.Y)
				gest.lastLocalPos = ev.Position
				if dx == 0 && dy == 0 {
					return
				}
				h := layoutH
				if h <= 0 {
					h = 480
				}
				if !gest.moved {
					gest.moved = true
					draggingSig.Set(true)
				}
				orbitCam.PanPixels(dx, dy, h)
				syncCameraAfterGesture()
			}
		},
		OnMouseUp: func(ev core.MouseButtonEvent) {
			if gest.kind == dragNone || ev.Button != gest.button {
				return
			}
			wasOrbit := gest.kind == dragOrbit
			moved := gest.moved
			gest.kind = dragNone
			if moved {
				draggingSig.Set(false)
			}
			if wasOrbit && moved && props.OnDragEnd != nil {
				props.OnDragEnd(orbitCam.Angle())
			}
		},
	}

	if props.AllowPanZoom {
		inputLayer.OnWheel = func(ev core.WheelEvent) bool {
			if ev.Touchpad {
				if ev.Modifiers.Control || ev.Modifiers.Platform {
					orbitCam.ZoomWheel(float32(ev.Delta.Y))
				} else {
					h := layoutH
					if h <= 0 {
						h = 480
					}
					orbitCam.PanPixels(float32(ev.Delta.X), float32(ev.Delta.Y), h)
				}
				syncCameraAfterGesture()
				return true
			}
			orbitCam.ZoomWheel(float32(ev.Delta.Y))
			syncCameraAfterGesture()
			return true
		}
		inputLayer.OnPinch = func(ev core.GestureEvent) {
			switch ev.Phase {
			case core.GestureBegan:
				gest.pinchLast = ev.Value
			case core.GestureChanged, core.GestureEnded:
				if gest.pinchLast > 0 && ev.Value > 0 {
					orbitCam.ZoomBy(ev.Value / gest.pinchLast)
					syncCameraAfterGesture()
				}
				gest.pinchLast = ev.Value
				if ev.Phase == core.GestureEnded {
					gest.pinchLast = 0
				}
			default:
				gest.pinchLast = 0
			}
		}
	}

	// Only mount the pointer capture overlay when dragging or pan/zoom is enabled,
	// so resting non-interactive models pass clicks and drags straight through to
	// outer canvases or scroll containers.
	interactiveOverlay := core.Show{
		When: func() bool { return readInteractive() || props.AllowPanZoom },
		Then: func(*core.Scope) core.Node { return inputLayer },
	}

	children := make([]core.Node, 0, 4+len(props.Children))
	children = append(children, stillCanvas, makeLiveLayer(defaultGPUMSAA), makeLiveLayer(1), interactiveOverlay)
	children = append(children, props.Children...)

	return core.View{
		Class:     props.Class,
		Style:     props.Style,
		StyleFunc: props.StyleFunc,
		Ref:       props.Ref,
		Label:     props.Label,
		LabelFunc: props.LabelFunc,
		TestID:    props.TestID,
		OnLayout: func(b core.Bounds) {
			w, h := float32(b.Size.Width), float32(b.Size.Height)
			if w > 0 && h > 0 && (w != layoutW || h != layoutH) {
				layoutW, layoutH = w, h
				renderRev++
				if !gpuMountedSig.GetUntracked() {
					scheduleStill()
				}
			}
			if props.OnLayout != nil {
				props.OnLayout(b)
			}
		},
		Children: children,
	}
}

func childTestID(base, suffix string) string {
	if base == "" {
		return ""
	}
	return base + "-" + suffix
}

func normalizeDisplayScale(s float32) float32 {
	if s <= 0 || !isFinite32(s) {
		return 1
	}
	return s
}

func computeStillSize(layoutW, layoutH, pixelRatio, displayScale float32, useGPU bool) (int, int) {
	if layoutW <= 0 || layoutH <= 0 {
		return 0, 0
	}
	ds := normalizeDisplayScale(displayScale)
	if useGPU {
		pr := pixelRatio
		if pr <= 0 || !isFinite32(pr) {
			pr = stillSurfaceScale
		}
		pw := int(math.Round(float64(layoutW) * float64(pr) * float64(ds)))
		ph := int(math.Round(float64(layoutH) * float64(pr) * float64(ds)))
		return clampStillSize(pw, ph, maxStillDimGPU)
	}
	pw := int(math.Round(float64(layoutW) * float64(ds)))
	ph := int(math.Round(float64(layoutH) * float64(ds)))
	return clampStillSize(pw, ph, stillMaxDimCPU)
}
