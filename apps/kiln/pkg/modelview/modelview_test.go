package modelview

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

const testCADYAML = `version: 1
name: widget_box
units: m
parts:
  - name: body
    primitive: box
    size: [1.0, 0.7, 0.8]
`

const testSculptYAML = `version: 1
name: pebble
resolution: 20
materials:
  - name: blue
    color: "#4d8ee6"
    roughness: 0.4
primitives:
  - shape: sphere
    pos: [0, 0.5, 0]
    radius: 0.48
    material: blue
`

const testAssemblyPartCAD = `version: 1
name: base
units: m
parts:
  - name: slab
    primitive: box
    size: [1.0, 0.3, 1.0]
`

const testAssemblyYAML = `version: 1
name: pedestal
parts:
  - id: base_part
    cad: base.cad.yaml
`

const testOBJ = `
v -0.5 0.0 -0.5
v  0.5 0.0 -0.5
v  0.5 1.0 -0.5
v -0.5 1.0 -0.5
v -0.5 0.0  0.5
v  0.5 0.0  0.5
v  0.5 1.0  0.5
v -0.5 1.0  0.5
f 1 2 3 4
f 5 8 7 6
f 1 5 6 2
f 2 6 7 3
f 3 7 8 4
f 4 8 5 1
`

func writeTestSources(t *testing.T) (dir, cadPath, sculptPath, assemblyPath, objPath string) {
	t.Helper()
	dir = t.TempDir()
	cadPath = filepath.Join(dir, "box.cad.yaml")
	sculptPath = filepath.Join(dir, "pebble.sculpt.yaml")
	partPath := filepath.Join(dir, "base.cad.yaml")
	assemblyPath = filepath.Join(dir, "pedestal.assembly.yaml")
	objPath = filepath.Join(dir, "cube.obj")

	for path, data := range map[string]string{
		cadPath:      testCADYAML,
		sculptPath:   testSculptYAML,
		partPath:     testAssemblyPartCAD,
		assemblyPath: testAssemblyYAML,
		objPath:      testOBJ,
	} {
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	return dir, cadPath, sculptPath, assemblyPath, objPath
}

func TestOrbitCameraFramingAndAngles(t *testing.T) {
	a := (Angle{Azimuth: 545, Elevation: 120}).Normalized()
	if a.Azimuth != -175 {
		t.Fatalf("normalized azimuth = %v, want -175", a.Azimuth)
	}
	if a.Elevation != MaxElevation {
		t.Fatalf("normalized elevation = %v, want %v", a.Elevation, MaxElevation)
	}

	bounds := kiln.AABB{
		Min: kiln.Vec3{X: -1, Y: 0, Z: -1},
		Max: kiln.Vec3{X: 1, Y: 2, Z: 1},
	}
	cam := FrameBounds(bounds, Angle{Azimuth: 35, Elevation: 15})
	if cam.Target != [3]float32{0, 1, 0} {
		t.Fatalf("Target = %v, want [0 1 0]", cam.Target)
	}
	if cam.Distance <= 0 {
		t.Fatalf("expected positive framing distance, got %v", cam.Distance)
	}

	before := cam
	cam.OrbitPixels(40, -20)
	if cam.Azimuth == before.Azimuth || cam.Elevation == before.Elevation {
		t.Fatalf("OrbitPixels did not move camera: %+v -> %+v", before, cam)
	}
	cam.PanPixels(20, 10, 400)
	if cam.Target == before.Target {
		t.Fatalf("PanPixels did not shift target: %+v", cam.Target)
	}
	distBefore := cam.Distance
	cam.ZoomWheel(-100)
	if cam.Distance >= distBefore {
		t.Fatalf("ZoomWheel negative delta did not zoom in: %v -> %v", distBefore, cam.Distance)
	}
}

func TestRenderStillFormatsFSAndCache(t *testing.T) {
	_, cadPath, sculptPath, assemblyPath, objPath := writeTestSources(t)
	cacheDir := t.TempDir()

	// Check CAD, sculpt, assembly, and mesh on disk with transparent background.
	for _, tc := range []struct {
		name string
		path string
		kind kiln.AssetKind
	}{
		{"cad", cadPath, kiln.AssetCAD},
		{"sculpt", sculptPath, kiln.AssetSculpt},
		{"assembly", assemblyPath, kiln.AssetAssembly},
		{"obj", objPath, kiln.AssetModel},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := RenderStill(context.Background(), StillOptions{
				Source:   tc.path,
				Width:    64,
				Height:   64,
				Angle:    &Angle{Azimuth: 35, Elevation: 20},
				CacheDir: cacheDir,
				Device:   kiln.DeviceCPU,
			})
			if err != nil {
				t.Fatalf("RenderStill(%s): %v", tc.name, err)
			}
			if res.Kind != tc.kind {
				t.Fatalf("Kind = %q, want %q", res.Kind, tc.kind)
			}
			if res.Image == nil || res.Image.Bounds().Dx() != 64 || res.Image.Bounds().Dy() != 64 {
				t.Fatalf("unexpected image bounds: %v", res.Image)
			}
			if len(res.Dependencies) == 0 {
				t.Fatalf("expected non-empty Dependencies for %s", tc.name)
			}
			// Corner pixels must be fully transparent (no opaque box behind model).
			for _, pt := range [][2]int{{0, 0}, {63, 0}, {0, 63}, {63, 63}} {
				off := res.Image.PixOffset(pt[0], pt[1])
				if got := res.Image.Pix[off+3]; got != 0 {
					t.Fatalf("corner (%d,%d) alpha = %d, want 0 (transparent background)", pt[0], pt[1], got)
				}
			}
			// Center region must contain opaque model pixels.
			opaque := countOpaquePixels(res.Image)
			if opaque < 50 {
				t.Fatalf("expected visible model pixels, got only %d opaque pixels", opaque)
			}
		})
	}

	// Second build of CAD with the same CacheDir must hit the build cache.
	res2, err := RenderStill(context.Background(), StillOptions{
		Source:   cadPath,
		Width:    48,
		Height:   48,
		CacheDir: cacheDir,
		Device:   kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("cached RenderStill: %v", err)
	}
	if !res2.CacheHit {
		t.Fatal("expected second RenderStill with same CacheDir to be a cache hit")
	}

	// fs.FS confined build and render.
	memFS := fstest.MapFS{
		"models/pedestal.assembly.yaml": {Data: []byte(testAssemblyYAML)},
		"models/base.cad.yaml":          {Data: []byte(testAssemblyPartCAD)},
	}
	fsRes, err := RenderStill(context.Background(), StillOptions{
		FS:     memFS,
		Source: "models/pedestal.assembly.yaml",
		Width:  64,
		Height: 64,
		Device: kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("RenderStill(fs.FS): %v", err)
	}
	if countOpaquePixels(fsRes.Image) < 50 {
		t.Fatal("expected visible model from fs.FS RenderStill")
	}
	if len(fsRes.Dependencies) < 2 {
		t.Fatalf("expected assembly + part dependencies, got %v", fsRes.Dependencies)
	}

	// Cancelled context must fail promptly with context.Canceled.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RenderStill(ctx, StillOptions{
		Source: cadPath,
		Width:  32,
		Height: 32,
		Device: kiln.DeviceCPU,
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled RenderStill err = %v, want context.Canceled", err)
	}
}

// TestStillMatchesLiveGPURender verifies that RenderSceneStill (used at rest)
// and gpuRenderer (used when spinning or dragging) both produce antialiased
// partial-alpha edges at 4x MSAA and match in framing, scale, alpha, and colors
// with no visible jump on transition.
func TestStillMatchesLiveGPURender(t *testing.T) {
	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("kiln.Build: %v", err)
	}
	restore := applyLighting(res.Scene, LightingAuto, res.Kind)
	defer restore()

	bounds, hasBounds, err := res.Scene.Bounds("")
	if err != nil || !hasBounds {
		t.Fatalf("scene bounds: has=%v err=%v", hasBounds, err)
	}
	const w, h = 64, 64
	cam := FrameBounds(bounds, Angle{Azimuth: 35, Elevation: 20})

	// 1. Render via still pipeline with 4x MSAA (CPU software GPU for CI parity).
	stillImg, _, err := RenderSceneStill(res.Scene, StillOptions{
		Width:  w,
		Height: h,
		Camera: &cam,
		Device: kiln.DeviceCPU,
		MSAA:   4,
	})
	if err != nil {
		t.Fatalf("RenderSceneStill: %v", err)
	}

	// 2. Render via live gpuRenderer with 4x MSAA on an NSGo software GPU device.
	sw := gpu.NewSoftwareRendererWithConfig(w, h, gpu.FormatUndefined, liveDepthFormat, 4)
	defer sw.Close()
	dev := sw.Device()

	gr, err := newGPURenderer(dev, res.Scene.Built(), 4)
	if err != nil {
		t.Fatalf("newGPURenderer: %v", err)
	}
	defer func() { _ = gr.Close() }()

	enc := dev.BeginEncoder()
	drew, err := gr.Render(enc, cam.SceneCamera(w, h), 1, w, h, gpuFrameOptions{})
	if err != nil || !drew {
		t.Fatalf("gpuRenderer.Render: drew=%v err=%v", drew, err)
	}
	dev.Submit(enc.Finish())
	sw.WaitIdle()
	liveImg := sw.Image()
	if liveImg == nil {
		t.Fatal("nil live surface image")
	}

	// Both still and live renders must have partly transparent antialiased edges.
	stillPartial := countPartialAlphaPixels(stillImg)
	livePartial := countPartialAlphaPixels(liveImg)
	if stillPartial == 0 {
		t.Fatal("expected partly transparent MSAA edge pixels in still render, got 0")
	}
	if livePartial == 0 {
		t.Fatal("expected partly transparent MSAA edge pixels in live render, got 0")
	}
	assertPremultipliedRGBA(t, "still", stillImg)
	assertPremultipliedRGBA(t, "live", liveImg)

	// Compare pixel-for-pixel: framing, size, alpha, and color must match closely.
	assertImagesClose(t, "still vs live", stillImg, liveImg, 3, (w*h)/200)
}

func TestViewMSAADefaultsAndOverrides(t *testing.T) {
	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	restore := applyLighting(res.Scene, LightingAuto, res.Kind)
	defer restore()

	// 1. RenderSceneStill defaults: CPU defaults to MSAA 1; explicit MSAA 4 adds partial-alpha edges;
	// DeviceAuto uses MSAA 4 when a hardware GPU is available and MSAA 1 on CPU fallback.
	cpuDefaultImg, cpuInfo, err := RenderSceneStill(res.Scene, StillOptions{
		Width: 64, Height: 64, Device: kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("RenderSceneStill(cpu default): %v", err)
	}
	if cpuInfo.Device != kiln.DeviceCPU {
		t.Fatalf("cpu default Device = %q, want %q", cpuInfo.Device, kiln.DeviceCPU)
	}
	if n := countPartialAlphaPixels(cpuDefaultImg); n != 0 {
		t.Fatalf("expected CPU default still to use MSAA 1 (0 partial-alpha pixels), got %d", n)
	}

	autoImg, autoInfo, err := RenderSceneStill(res.Scene, StillOptions{
		Width: 64, Height: 64,
	})
	if err != nil {
		t.Fatalf("RenderSceneStill(auto): %v", err)
	}
	if autoInfo.Device == kiln.DeviceGPU {
		if n := countPartialAlphaPixels(autoImg); n == 0 {
			t.Fatal("expected GPU auto still to default to 4x MSAA with partial-alpha edge pixels")
		}
	} else {
		if n := countPartialAlphaPixels(autoImg); n != 0 {
			t.Fatalf("expected CPU-fallback auto still to default to MSAA 1, got %d partial-alpha pixels", n)
		}
	}

	// 2. Mounted View on a GPU-capable window: default MSAA 4 in both still and live view,
	// with matching edges across the still -> live -> still transition.
	t.Run("mounted_gpu_default_parity", func(t *testing.T) {
		var (
			mu     sync.Mutex
			images []*image.RGBA
		)
		prevHook := testOnStillImage
		testOnStillImage = func(testID string, img *image.RGBA) {
			if testID != "aa-gpu" {
				return
			}
			mu.Lock()
			images = append(images, cloneRGBA(img))
			mu.Unlock()
		}
		t.Cleanup(func() { testOnStillImage = prevHook })

		ctrl := NewController()
		ctrl.SetScene(res.Scene, true)

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return Props{
				TestID:     "aa-gpu",
				Controller: ctrl,
				Style:      core.Style{Width: core.Pt(64), Height: core.Pt(64)},
			}
		}, nsgotest.Size(96, 96), nsgotest.ManualFrames())

		app.WaitUntil(15*time.Second, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(images) >= 1
		})

		mu.Lock()
		stillImg := images[0]
		mu.Unlock()
		if autoInfo.Device == kiln.DeviceGPU {
			if n := countPartialAlphaPixels(stillImg); n == 0 {
				t.Fatal("expected mounted resting still on GPU window to have partial-alpha MSAA edge pixels")
			}
		} else {
			if n := countPartialAlphaPixels(stillImg); n != 0 {
				t.Fatalf("expected mounted resting still on CPU fallback to use MSAA 1 (0 partial-alpha pixels), got %d", n)
			}
		}

		// Transition to live gpu.View, render a frame, then return to rest so ReadSurface
		// captures the live swapchain back into stillImg.
		ctrl.SetLive(true)
		app.WaitUntil(10*time.Second, func() bool {
			return len(app.QueryMounted("id:aa-gpu-gpu")) == 1
		})
		app.FrameAt(time.Now())
		app.Settle()

		ctrl.SetLive(false)
		app.Settle()
		app.FrameAt(time.Now().Add(16 * time.Millisecond))
		app.Settle()
		app.WaitUntil(15*time.Second, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(app.QueryMounted("id:aa-gpu-gpu")) == 0 && len(images) >= 2
		})

		mu.Lock()
		liveCaptured := images[len(images)-1]
		mu.Unlock()
		if n := countPartialAlphaPixels(liveCaptured); n == 0 {
			t.Fatal("expected mounted live gpu.View frame to have partial-alpha MSAA edge pixels")
		}
		// Compare resting still and live-captured frame when both used MSAA 4 at the same size.
		if autoInfo.Device == kiln.DeviceGPU && stillImg.Bounds() == liveCaptured.Bounds() {
			w, h := stillImg.Bounds().Dx(), stillImg.Bounds().Dy()
			assertImagesClose(t, "mounted still vs live", stillImg, liveCaptured, 3, (w*h)/200)
		}
	})

	// 3. Explicit Props.MSAA: 1 disables MSAA; NoGPU defaults to 1 and honors explicit MSAA: 4.
	t.Run("overrides_and_nogpu_default", func(t *testing.T) {
		var (
			mu   sync.Mutex
			byID = map[string]*image.RGBA{}
		)
		prevHook := testOnStillImage
		testOnStillImage = func(testID string, img *image.RGBA) {
			mu.Lock()
			byID[testID] = cloneRGBA(img)
			mu.Unlock()
		}
		t.Cleanup(func() { testOnStillImage = prevHook })

		appGPU := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return Props{
				TestID: "msaa1",
				Scene:  res.Scene,
				MSAA:   1,
				Style:  core.Style{Width: core.Pt(64), Height: core.Pt(64)},
			}
		}, nsgotest.Size(80, 80))
		appGPU.WaitUntil(15*time.Second, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return byID["msaa1"] != nil
		})
		mu.Lock()
		msaa1Img := byID["msaa1"]
		mu.Unlock()
		if n := countPartialAlphaPixels(msaa1Img); n != 0 {
			t.Fatalf("Props{MSAA: 1} produced %d partial-alpha pixels, want 0", n)
		}

		appNoGPU := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{Direction: core.Row, Width: core.Pt(160), Height: core.Pt(80)},
				Children: []core.Node{
					Props{
						TestID: "nogpu-default",
						Scene:  res.Scene,
						Style:  core.Style{Width: core.Pt(64), Height: core.Pt(64)},
					},
					Props{
						TestID: "nogpu-msaa4",
						Scene:  res.Scene,
						MSAA:   4,
						Style:  core.Style{Width: core.Pt(64), Height: core.Pt(64)},
					},
				},
			}
		}, nsgotest.Size(160, 80), nsgotest.NoGPU())
		appNoGPU.WaitUntil(15*time.Second, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return byID["nogpu-default"] != nil && byID["nogpu-msaa4"] != nil
		})
		mu.Lock()
		nogpuDef := byID["nogpu-default"]
		nogpu4 := byID["nogpu-msaa4"]
		mu.Unlock()
		if n := countPartialAlphaPixels(nogpuDef); n != 0 {
			t.Fatalf("NoGPU default produced %d partial-alpha pixels, want 0 (MSAA 1)", n)
		}
		if n := countPartialAlphaPixels(nogpu4); n == 0 {
			t.Fatal("NoGPU with explicit MSAA: 4 produced 0 partial-alpha pixels, want > 0")
		}
	})
}

func TestComputeStillSize(t *testing.T) {
	// Normal 1x and 3x on GPU with 2x pixel ratio.
	if w, h := computeStillSize(100, 80, 2, 1, true); w != 200 || h != 160 {
		t.Fatalf("GPU 1x = %dx%d, want 200x160", w, h)
	}
	if w, h := computeStillSize(100, 80, 2, 3, true); w != 600 || h != 480 {
		t.Fatalf("GPU 3x = %dx%d, want 600x480", w, h)
	}
	// Clamped to maxStillDimGPU while preserving aspect ratio.
	if w, h := computeStillSize(500, 250, 2, 3, true); w != maxStillDimGPU || h != maxStillDimGPU/2 {
		t.Fatalf("GPU clamped = %dx%d, want %dx%d", w, h, maxStillDimGPU, maxStillDimGPU/2)
	}
	// CPU uses displayScale and clamps to maxStillDimCPU.
	if w, h := computeStillSize(100, 100, 2, 3, false); w != 300 || h != 300 {
		t.Fatalf("CPU 3x = %dx%d, want 300x300", w, h)
	}
	if w, h := computeStillSize(400, 200, 2, 3, false); w != maxStillDimCPU || h != maxStillDimCPU/2 {
		t.Fatalf("CPU clamped = %dx%d, want %dx%d", w, h, maxStillDimCPU, maxStillDimCPU/2)
	}
	// Non-positive or non-finite displayScale defaults to 1.
	for _, bad := range []float32{0, -2, float32(math.NaN()), float32(math.Inf(1))} {
		if w, h := computeStillSize(100, 100, 1, bad, true); w != 100 || h != 100 {
			t.Fatalf("bad scale %v = %dx%d, want 100x100", bad, w, h)
		}
	}
}

func TestViewDisplayScaleZoomSettleAndClamping(t *testing.T) {
	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	restore := applyLighting(res.Scene, LightingAuto, res.Kind)
	defer restore()

	bounds, hasBounds, err := res.Scene.Bounds("")
	if err != nil || !hasBounds {
		t.Fatalf("bounds: has=%v err=%v", hasBounds, err)
	}
	const layoutSize = 32

	var (
		mu       sync.Mutex
		renders  []*image.RGBA
		setScale func(float32)
	)
	prevHook := testOnStillImage
	testOnStillImage = func(testID string, img *image.RGBA) {
		if testID != "zoom-mv" {
			return
		}
		mu.Lock()
		renders = append(renders, cloneRGBA(img))
		mu.Unlock()
	}
	t.Cleanup(func() { testOnStillImage = prevHook })

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scaleSig := core.NewSignal(cx, float32(1.0))
		setScale = func(s float32) {
			cx.Post(func() { scaleSig.Set(s) })
		}
		return Props{
			TestID:           "zoom-mv",
			Scene:            res.Scene,
			Device:           kiln.DeviceCPU,
			DisplayScaleFunc: func() float32 { return scaleSig.Get() },
			Style:            core.Style{Width: core.Pt(layoutSize), Height: core.Pt(layoutSize)},
		}
	}, nsgotest.Size(120, 120))

	// 1. Initial still renders at 1x layout size (32x32).
	app.WaitUntil(15*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(renders) >= 1
	})
	mu.Lock()
	if got := renders[0].Bounds(); got.Dx() != layoutSize || got.Dy() != layoutSize {
		mu.Unlock()
		t.Fatalf("initial still size = %dx%d, want %dx%d", got.Dx(), got.Dy(), layoutSize, layoutSize)
	}
	mu.Unlock()

	// 2. Continuously zoom from 1.0 to 3.0 in rapid steps: must keep the old still
	// and must not queue a render per step while zooming.
	const steps = 12
	for i := 1; i <= steps; i++ {
		s := float32(1.0) + float32(i)*2.0/float32(steps)
		setScale(s)
		app.Settle()
		time.Sleep(15 * time.Millisecond)
	}
	app.Settle()
	mu.Lock()
	midCount := len(renders)
	mu.Unlock()
	if midCount != 1 {
		t.Fatalf("continuous zoom queued %d renders before settling, want 1 (initial only)", midCount)
	}

	// 3. Once the scale settles at 300%, exactly one re-render occurs at 3x size (96x96)
	// matching a direct RenderSceneStill at three times the size.
	app.WaitUntil(15*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(renders) >= 2
	})
	// Wait a bit longer to make sure no extra queued renders arrive.
	time.Sleep(scaleSettleDelay + 80*time.Millisecond)
	app.Settle()

	mu.Lock()
	afterZoomCount := len(renders)
	zoomedImg := renders[len(renders)-1]
	mu.Unlock()
	if afterZoomCount != 2 {
		t.Fatalf("continuous zoom produced %d total renders, want 2 (initial + 1 settled)", afterZoomCount)
	}
	const want3x = layoutSize * 3
	if got := zoomedImg.Bounds(); got.Dx() != want3x || got.Dy() != want3x {
		t.Fatalf("300%% still size = %dx%d, want %dx%d", got.Dx(), got.Dy(), want3x, want3x)
	}

	cam := FrameBounds(bounds, DefaultAngle)
	ref3x, _, err := RenderSceneStill(res.Scene, StillOptions{
		Width:  want3x,
		Height: want3x,
		Camera: &cam,
		Device: kiln.DeviceCPU,
		MSAA:   1,
	})
	if err != nil {
		t.Fatalf("reference 3x RenderSceneStill: %v", err)
	}
	assertImagesClose(t, "300% still vs 3x RenderSceneStill", zoomedImg, ref3x, 0, 0)

	// 4. Zooming out continuously from 3.0 -> 0.5 reuses the sharper 3x still with zero re-renders.
	for _, s := range []float32{2.5, 2.0, 1.5, 1.0, 0.5} {
		setScale(s)
		app.Settle()
		time.Sleep(15 * time.Millisecond)
	}
	time.Sleep(scaleSettleDelay + 120*time.Millisecond)
	app.Settle()
	mu.Lock()
	afterZoomOutCount := len(renders)
	mu.Unlock()
	if afterZoomOutCount != 2 {
		t.Fatalf("zooming out triggered extra renders: got %d total, want 2", afterZoomOutCount)
	}

	// 5. Zooming past the max dimension clamps to stillMaxDimCPU and zooming further does not re-render.
	prevMaxCPU := stillMaxDimCPU
	const testCap = 112
	stillMaxDimCPU = testCap
	t.Cleanup(func() { stillMaxDimCPU = prevMaxCPU })

	setScale(10.0)
	app.Settle()
	app.WaitUntil(15*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(renders) >= 3
	})
	mu.Lock()
	clampedImg := renders[len(renders)-1]
	mu.Unlock()
	if got := clampedImg.Bounds(); got.Dx() != testCap || got.Dy() != testCap {
		t.Fatalf("clamped still size = %dx%d, want %dx%d", got.Dx(), got.Dy(), testCap, testCap)
	}
	setScale(20.0)
	app.Settle()
	time.Sleep(scaleSettleDelay + 120*time.Millisecond)
	app.Settle()
	mu.Lock()
	afterClampCount := len(renders)
	mu.Unlock()
	if afterClampCount != 3 {
		t.Fatalf("zooming past max clamp triggered extra renders: got %d total, want 3", afterClampCount)
	}
}

func TestViewAtRestHoldsNoGPUSurface(t *testing.T) {
	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	const count = 20
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cards := make([]core.Node, 0, count)
		for i := range count {
			cards = append(cards, Props{
				TestID:       fmt.Sprintf("model-%d", i),
				Scene:        res.Scene,
				DisplayScale: 1.5,
				Style:        core.Style{Width: core.Pt(64), Height: core.Pt(64)},
			})
		}
		return core.View{
			Style:    core.Style{Direction: core.Row, Wrap: core.Wrap, Width: core.Pt(400), Height: core.Pt(400)},
			Children: cards,
		}
	}, nsgotest.Size(400, 400))

	app.Settle()

	// All 20 resting models must mount zero GPU surfaces.
	for i := range count {
		if vs := app.QueryMounted(fmt.Sprintf("id:model-%d-gpu", i)); len(vs) != 0 {
			t.Fatalf("resting model-%d mounted a GPU surface unexpectedly", i)
		}
		if vs := app.QueryMounted(fmt.Sprintf("id:model-%d-still", i)); len(vs) != 1 {
			t.Fatalf("resting model-%d missing still canvas (got %d)", i, len(vs))
		}
	}
}

func TestViewDragLiveTransitionAndOnDragEnd(t *testing.T) {
	prevCooldown := liveIdleCooldown
	liveIdleCooldown = 0
	t.Cleanup(func() { liveIdleCooldown = prevCooldown })

	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	var (
		mu         sync.Mutex
		dragAngles []Angle
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Props{
			TestID:      "mv",
			Scene:       res.Scene,
			Interactive: true,
			Angle:       &Angle{Azimuth: 35, Elevation: 20},
			Style:       core.Style{Width: core.Pt(120), Height: core.Pt(120)},
			OnDragEnd: func(a Angle) {
				mu.Lock()
				dragAngles = append(dragAngles, a)
				mu.Unlock()
			},
		}
	}, nsgotest.Size(160, 160), nsgotest.ManualFrames())

	app.Settle()

	// At rest: no GPU surface mounted.
	if len(app.QueryMounted("id:mv-gpu")) != 0 {
		t.Fatal("expected no GPU surface while at rest")
	}

	// Start dragging across the model: GPU surface mounts for live interaction.
	app.MouseDownAt("id:mv-input", core.Point{X: 30, Y: 60}, core.MouseButtonLeft)
	app.HoverAt("id:mv-input", core.Point{X: 70, Y: 50})
	app.Settle()

	if vs := app.QueryMounted("id:mv-gpu"); len(vs) != 1 || vs[0].Kind != nsgotest.KindGPU {
		t.Fatalf("expected live gpu.View to mount while dragging, got %d views", len(vs))
	}

	// Render at least one live frame while dragging.
	app.FrameAt(time.Now())
	app.Settle()

	// Release drag: OnDragEnd fires with updated angle and GPU surface unmounts back to still.
	app.MouseUpAt("id:mv-input", core.Point{X: 70, Y: 50}, core.MouseButtonLeft)
	app.FrameAt(time.Now().Add(16 * time.Millisecond))
	app.Settle()

	app.WaitUntil(2*time.Second, func() bool {
		return len(app.QueryMounted("id:mv-gpu")) == 0
	})

	mu.Lock()
	defer mu.Unlock()
	if len(dragAngles) != 1 {
		t.Fatalf("OnDragEnd called %d times, want 1", len(dragAngles))
	}
	if math.Abs(float64(dragAngles[0].Azimuth-35)) < 1 {
		t.Fatalf("expected azimuth to change after horizontal drag, got %+v", dragAngles[0])
	}
}

func TestViewStillHiddenWhileLiveAndRestoredAtLastAngle(t *testing.T) {
	// Use an asymmetric model so rotating changes the silhouette unmistakably.
	const asymmetricCAD = `version: 1
name: asymmetric_l
units: m
parts:
  - name: pillar
    primitive: box
    size: [0.35, 1.2, 0.35]
    pos: [-0.35, 0.6, 0]
  - name: arm
    primitive: box
    size: [1.1, 0.35, 0.35]
    pos: [0.15, 0.25, 0.25]
`
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "asymmetric.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(asymmetricCAD), 0o644); err != nil {
		t.Fatalf("write asymmetric CAD: %v", err)
	}
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	restore := applyLighting(res.Scene, LightingAuto, res.Kind)
	defer restore()

	stillOps := func(app *nsgotest.App, testID string) (int, *image.RGBA) {
		t.Helper()
		v := app.Find("id:" + testID + "-still")
		if v == nil || v.Drawing == nil {
			return 0, nil
		}
		var pix *image.RGBA
		for i := range v.Drawing.Ops {
			if src := v.Drawing.Image(&v.Drawing.Ops[i]); src != nil && src.Pixels != nil {
				pix = src.Pixels
				break
			}
		}
		return len(v.Drawing.Ops), pix
	}

	t.Run("spin", func(t *testing.T) {
		var (
			mu      sync.Mutex
			images  []*image.RGBA
			setSpin func(bool)
		)
		prevHook := testOnStillImage
		testOnStillImage = func(testID string, img *image.RGBA) {
			if testID != "spin-hide" {
				return
			}
			mu.Lock()
			images = append(images, cloneRGBA(img))
			mu.Unlock()
		}
		t.Cleanup(func() { testOnStillImage = prevHook })

		ctrl := NewController()
		ctrl.SetScene(res.Scene, true)
		startCam := ctrl.Camera()
		startCam.Azimuth = 20
		startCam.Elevation = 15
		ctrl.SetCamera(startCam)
		startAngle := startCam.Angle()

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			spinSig := core.NewSignal(cx, false)
			setSpin = func(on bool) {
				cx.Post(func() { spinSig.Set(on) })
			}
			return Props{
				TestID:     "spin-hide",
				Controller: ctrl,
				SpinFunc:   func() bool { return spinSig.Get() },
				SpinSpeed:  180,
				Style:      core.Style{Width: core.Pt(64), Height: core.Pt(64)},
			}
		}, nsgotest.Size(96, 96), nsgotest.ManualFrames())

		// 1. At rest: still renders and draws; no GPU surface is mounted.
		app.WaitUntil(15*time.Second, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(images) >= 1
		})
		app.Settle()

		if len(app.QueryMounted("id:spin-hide-gpu")) != 0 {
			t.Fatal("expected no GPU view while at rest")
		}
		ops, restImg := stillOps(app, "spin-hide")
		if ops == 0 || restImg == nil {
			t.Fatalf("expected still canvas to draw image at rest, ops=%d img=%v", ops, restImg)
		}
		initialStill := cloneRGBA(restImg)

		// 2. Start spinning: GPU mounts, and before the first live frame is drawn
		// the still stays visible so going live shows no empty frame.
		setSpin(true)
		app.WaitUntil(10*time.Second, func() bool {
			return len(app.QueryMounted("id:spin-hide-gpu")) == 1
		})
		app.Settle()
		if preOps, _ := stillOps(app, "spin-hide"); preOps == 0 {
			t.Fatal("still canvas cleared before live view drew its first frame (empty frame)")
		}

		// 3. Draw the first live frame: still must now draw nothing.
		t0 := time.Now()
		app.FrameAt(t0)
		app.Settle()
		if liveOps, _ := stillOps(app, "spin-hide"); liveOps != 0 {
			t.Fatalf("expected still canvas to draw nothing after first live frame, got %d ops", liveOps)
		}

		// 4. Spin through several frames so the model turns ~90 degrees; still stays hidden.
		for i := 1; i <= 5; i++ {
			app.FrameAt(t0.Add(time.Duration(i) * 100 * time.Millisecond))
			app.Settle()
			if liveOps, _ := stillOps(app, "spin-hide"); liveOps != 0 {
				t.Fatalf("frame %d: expected still canvas to draw nothing while spinning, got %d ops", i, liveOps)
			}
		}
		endCam := ctrl.Camera()
		if math.Abs(float64(endCam.Azimuth-startAngle.Azimuth)) < 30 {
			t.Fatalf("expected spin to rotate camera noticeably, start=%v end=%v", startAngle.Azimuth, endCam.Azimuth)
		}
		lastLiveImg, err := app.GPUReadPixels("id:spin-hide-gpu")
		if err != nil {
			t.Fatalf("GPUReadPixels: %v", err)
		}

		// 5. Stop spinning: still must show again at the last live angle as gpu.View unmounts.
		setSpin(false)
		app.Settle()
		app.FrameAt(t0.Add(600 * time.Millisecond))
		app.Settle()
		app.WaitUntil(10*time.Second, func() bool {
			return len(app.QueryMounted("id:spin-hide-gpu")) == 0
		})
		app.Settle()

		afterOps, afterImg := stillOps(app, "spin-hide")
		if afterOps == 0 || afterImg == nil {
			t.Fatalf("expected still canvas to draw again after spin stops, ops=%d img=%v", afterOps, afterImg)
		}
		assertImagesClose(t, "still after spin vs last live frame", afterImg, lastLiveImg, 3, (64*64)/200)
		if imagesMostlyEqual(initialStill, afterImg, 8, (64*64)/50) {
			t.Fatal("still after spin still matches initial angle instead of last spun angle")
		}
	})

	t.Run("drag", func(t *testing.T) {
		prevCooldown := liveIdleCooldown
		liveIdleCooldown = 0
		t.Cleanup(func() { liveIdleCooldown = prevCooldown })

		var (
			mu         sync.Mutex
			images     []*image.RGBA
			dragAngles []Angle
		)
		prevHook := testOnStillImage
		testOnStillImage = func(testID string, img *image.RGBA) {
			if testID != "drag-hide" {
				return
			}
			mu.Lock()
			images = append(images, cloneRGBA(img))
			mu.Unlock()
		}
		t.Cleanup(func() { testOnStillImage = prevHook })

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return Props{
				TestID:      "drag-hide",
				Scene:       res.Scene,
				Interactive: true,
				Angle:       &Angle{Azimuth: 20, Elevation: 15},
				Style:       core.Style{Width: core.Pt(64), Height: core.Pt(64)},
				OnDragEnd: func(a Angle) {
					mu.Lock()
					dragAngles = append(dragAngles, a)
					mu.Unlock()
				},
			}
		}, nsgotest.Size(96, 96), nsgotest.ManualFrames())

		// 1. Wait for resting still.
		app.WaitUntil(15*time.Second, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(images) >= 1
		})
		app.Settle()
		ops, restImg := stillOps(app, "drag-hide")
		if ops == 0 || restImg == nil {
			t.Fatalf("expected still canvas to draw image at rest, ops=%d img=%v", ops, restImg)
		}
		initialStill := cloneRGBA(restImg)

		// 2. Begin drag: GPU mounts, still remains visible until first live frame draws.
		app.MouseDownAt("id:drag-hide-input", core.Point{X: 10, Y: 32}, core.MouseButtonLeft)
		app.HoverAt("id:drag-hide-input", core.Point{X: 32, Y: 32})
		app.Settle()
		app.WaitUntil(10*time.Second, func() bool {
			return len(app.QueryMounted("id:drag-hide-gpu")) == 1
		})
		if preOps, _ := stillOps(app, "drag-hide"); preOps == 0 {
			t.Fatal("still canvas cleared before live drag view drew its first frame")
		}

		// 3. Draw live frames while dragging further: still draws nothing.
		t0 := time.Now()
		app.FrameAt(t0)
		app.Settle()
		if liveOps, _ := stillOps(app, "drag-hide"); liveOps != 0 {
			t.Fatalf("expected still canvas to draw nothing after first live drag frame, got %d ops", liveOps)
		}
		app.HoverAt("id:drag-hide-input", core.Point{X: 60, Y: 20})
		app.Settle()
		app.FrameAt(t0.Add(16 * time.Millisecond))
		app.Settle()
		if liveOps, _ := stillOps(app, "drag-hide"); liveOps != 0 {
			t.Fatalf("expected still canvas to stay hidden while dragging, got %d ops", liveOps)
		}
		lastLiveImg, err := app.GPUReadPixels("id:drag-hide-gpu")
		if err != nil {
			t.Fatalf("GPUReadPixels: %v", err)
		}

		// 4. End drag: GPU unmounts and still shows again at the last dragged angle.
		app.MouseUpAt("id:drag-hide-input", core.Point{X: 60, Y: 20}, core.MouseButtonLeft)
		app.Settle()
		app.FrameAt(t0.Add(32 * time.Millisecond))
		app.Settle()
		app.WaitUntil(10*time.Second, func() bool {
			return len(app.QueryMounted("id:drag-hide-gpu")) == 0
		})
		app.Settle()

		afterOps, afterImg := stillOps(app, "drag-hide")
		if afterOps == 0 || afterImg == nil {
			t.Fatalf("expected still canvas to draw again after drag ends, ops=%d img=%v", afterOps, afterImg)
		}
		assertImagesClose(t, "still after drag vs last live frame", afterImg, lastLiveImg, 3, (64*64)/200)
		// The captured frame is the still now: no later one of fewer samples takes its place.
		mu.Lock()
		captured := len(images)
		mu.Unlock()
		for range 50 {
			time.Sleep(10 * time.Millisecond)
			app.Settle()
		}
		mu.Lock()
		if n := len(images) - captured; n != 0 {
			t.Errorf("%d stills replaced the captured live frame, want none", n)
		}
		mu.Unlock()
		if imagesMostlyEqual(initialStill, afterImg, 8, (64*64)/50) {
			t.Fatal("still after drag still matches initial angle instead of last dragged angle")
		}
		mu.Lock()
		defer mu.Unlock()
		if len(dragAngles) != 1 {
			t.Fatalf("OnDragEnd called %d times, want 1", len(dragAngles))
		}
	})

	t.Run("cached_source_then_spin", func(t *testing.T) {
		cacheDir := t.TempDir()
		// Prime the build cache before mounting, mirroring a cached source that
		// renders a still immediately before spinning begins.
		if _, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{CacheDir: cacheDir}); err != nil {
			t.Fatalf("prime cache: %v", err)
		}

		var (
			mu      sync.Mutex
			images  []*image.RGBA
			setSpin func(bool)
		)
		prevHook := testOnStillImage
		testOnStillImage = func(testID string, img *image.RGBA) {
			if testID != "cached-spin" {
				return
			}
			mu.Lock()
			images = append(images, cloneRGBA(img))
			mu.Unlock()
		}
		t.Cleanup(func() { testOnStillImage = prevHook })

		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			spinSig := core.NewSignal(cx, false)
			setSpin = func(on bool) {
				cx.Post(func() { spinSig.Set(on) })
			}
			return Props{
				TestID:    "cached-spin",
				Source:    cadPath,
				CacheDir:  cacheDir,
				Angle:     &Angle{Azimuth: 20, Elevation: 15},
				SpinFunc:  func() bool { return spinSig.Get() },
				SpinSpeed: 180,
				Style:     core.Style{Width: core.Pt(64), Height: core.Pt(64)},
			}
		}, nsgotest.Size(96, 96), nsgotest.ManualFrames())

		app.WaitUntil(15*time.Second, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return len(images) >= 1
		})
		app.Settle()

		ops, restImg := stillOps(app, "cached-spin")
		if ops == 0 || restImg == nil {
			t.Fatalf("expected resting still before spin, ops=%d img=%v", ops, restImg)
		}
		initialStill := cloneRGBA(restImg)

		setSpin(true)
		app.WaitUntil(10*time.Second, func() bool {
			return len(app.QueryMounted("id:cached-spin-gpu")) == 1
		})
		app.Settle()
		if preOps, _ := stillOps(app, "cached-spin"); preOps == 0 {
			t.Fatal("still cleared before first live frame drew")
		}

		t0 := time.Now()
		for i := range 6 {
			app.FrameAt(t0.Add(time.Duration(i) * 100 * time.Millisecond))
			app.Settle()
			if liveOps, _ := stillOps(app, "cached-spin"); liveOps != 0 {
				t.Fatalf("frame %d: expected still to draw nothing while spinning, got %d ops", i, liveOps)
			}
		}
		lastLiveImg, err := app.GPUReadPixels("id:cached-spin-gpu")
		if err != nil {
			t.Fatalf("GPUReadPixels: %v", err)
		}

		setSpin(false)
		app.Settle()
		app.FrameAt(t0.Add(600 * time.Millisecond))
		app.Settle()
		app.WaitUntil(10*time.Second, func() bool {
			return len(app.QueryMounted("id:cached-spin-gpu")) == 0
		})
		app.Settle()

		afterOps, afterImg := stillOps(app, "cached-spin")
		if afterOps == 0 || afterImg == nil {
			t.Fatalf("expected still to show again after spin stops, ops=%d img=%v", afterOps, afterImg)
		}
		assertImagesClose(t, "cached still after spin vs last live frame", afterImg, lastLiveImg, 3, (64*64)/200)
		if imagesMostlyEqual(initialStill, afterImg, 8, (64*64)/50) {
			t.Fatal("cached still after spin still matches initial angle")
		}
	})
}

func TestViewWheelZoomsInsteadOfScrollingThePage(t *testing.T) {
	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	ctrl := NewController()
	ctrl.SetScene(res.Scene, true)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.Scroll{
			TestID: "page",
			Style:  core.Style{Width: core.Pt(120), Height: core.Pt(120)},
			Children: []core.Node{
				Props{
					TestID:       "wheel",
					Controller:   ctrl,
					AllowPanZoom: true,
					Style:        core.Style{Width: core.Pt(80), Height: core.Pt(80)},
				},
				core.View{Style: core.Style{Height: core.Pt(800)}},
			},
		}
	}, nsgotest.Size(120, 120), nsgotest.NoGPU(), nsgotest.ManualFrames())
	app.Settle()

	before := ctrl.Camera().Distance
	app.Wheel("id:wheel-input", core.Point{Y: -40}, core.Modifiers{})
	if got := ctrl.Camera().Distance; got == before {
		t.Fatalf("wheel did not zoom the model: distance stayed %v", got)
	}
	if off := app.Find("id:page").Offset; off.Y != 0 {
		t.Fatalf("wheel over the model also scrolled the page to %v", off)
	}
}

func TestViewNoGPUStaysResponsiveAndDoesNotSpin(t *testing.T) {
	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	ctrl := NewController()
	ctrl.SetScene(res.Scene, true)
	initCam := ctrl.Camera()

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Props{
			TestID:     "nogpu",
			Controller: ctrl,
			Spin:       true,
			Style:      core.Style{Width: core.Pt(80), Height: core.Pt(80)},
		}
	}, nsgotest.Size(120, 120), nsgotest.NoGPU(), nsgotest.ManualFrames())

	app.Settle()
	now := time.Now()
	for i := range 5 {
		app.FrameAt(now.Add(time.Duration(i+1) * 33 * time.Millisecond))
	}
	app.Settle()

	if len(app.QueryMounted("id:nogpu-gpu")) != 0 {
		t.Fatal("NoGPU target must never mount a gpu.View")
	}
	if got := ctrl.Camera(); got.Azimuth != initCam.Azimuth {
		t.Fatalf("NoGPU target must not spin: azimuth changed %v -> %v", initCam.Azimuth, got.Azimuth)
	}
}

func TestViewDraftToFullAndKeepLastGoodOnReloadError(t *testing.T) {
	_, _, sculptPath, _, _ := writeTestSources(t)
	cacheDir := t.TempDir()

	var (
		mu       sync.Mutex
		builds   []BuildEvent
		errEvs   []ErrorEvent
		reloadFn func()
	)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		reloadSig := core.NewSignal(cx, uint64(0))
		reloadFn = func() {
			cx.Post(func() {
				reloadSig.Set(reloadSig.GetUntracked() + 1)
			})
		}
		return Props{
			TestID:     "sculpt",
			Source:     sculptPath,
			CacheDir:   cacheDir,
			Device:     kiln.DeviceCPU,
			ReloadFunc: func() uint64 { return reloadSig.Get() },
			Style:      core.Style{Width: core.Pt(64), Height: core.Pt(64)},
			OnBuild: func(ev BuildEvent) {
				mu.Lock()
				builds = append(builds, ev)
				mu.Unlock()
			},
			OnError: func(ev ErrorEvent) {
				mu.Lock()
				errEvs = append(errEvs, ev)
				mu.Unlock()
			},
		}
	}, nsgotest.Size(100, 100))

	app.WaitUntil(10*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(builds) >= 2
	})

	mu.Lock()
	if builds[0].Quality != kiln.QualityDraft || builds[1].Quality != kiln.QualityFull {
		t.Fatalf("expected [draft, full] build sequence, got [%s, %s]", builds[0].Quality, builds[1].Quality)
	}
	if len(builds[1].Dependencies) == 0 {
		t.Fatal("expected OnBuild to report Dependencies")
	}
	mu.Unlock()

	// Corrupt the source file and trigger a reload: must report diagnostics and keep the last good model.
	if err := os.WriteFile(sculptPath, []byte("version: 1\nprimitives:\n  - shape: not_a_real_shape\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reloadFn()

	app.WaitUntil(5*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(errEvs) >= 1
	})

	mu.Lock()
	if errEvs[0].Err == nil && len(errEvs[0].Diagnostics) == 0 {
		t.Fatalf("expected error or diagnostics on broken reload, got %+v", errEvs[0])
	}
	if len(errEvs[0].Dependencies) == 0 {
		t.Fatal("expected failed reload to still report Dependencies")
	}
	mu.Unlock()
	if len(app.QueryMounted("id:sculpt-still")) != 1 {
		t.Fatal("expected last good still view to remain mounted after failed reload")
	}
}

func TestViewCancelBuildOnSourceChangeAndUnmount(t *testing.T) {
	_, cadPath, sculptPath, _, _ := writeTestSources(t)

	var (
		mu          sync.Mutex
		lastKind    kiln.AssetKind
		postUnmount atomic.Int32
		mounted     atomic.Bool
		setSource   func(string)
		unmount     func()
	)
	mounted.Store(true)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		srcSig := core.NewSignal(cx, sculptPath)
		showSig := core.NewSignal(cx, true)
		setSource = func(s string) {
			cx.Post(func() { srcSig.Set(s) })
		}
		unmount = func() {
			cx.Post(func() {
				mounted.Store(false)
				showSig.Set(false)
			})
		}
		return core.Show{
			When: func() bool { return showSig.Get() },
			Then: func(*core.Scope) core.Node {
				return Props{
					TestID:     "cancel",
					SourceFunc: func() string { return srcSig.Get() },
					Device:     kiln.DeviceCPU,
					Style:      core.Style{Width: core.Pt(64), Height: core.Pt(64)},
					OnBuild: func(ev BuildEvent) {
						if !mounted.Load() {
							postUnmount.Add(1)
							return
						}
						mu.Lock()
						lastKind = ev.Kind
						mu.Unlock()
					},
					OnError: func(ev ErrorEvent) {
						if !mounted.Load() {
							postUnmount.Add(1)
						}
					},
				}
			},
		}
	}, nsgotest.Size(100, 100))

	// Immediately switch source from sculpt to CAD while sculpt build is running.
	setSource(cadPath)
	app.WaitUntil(5*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return lastKind == kiln.AssetCAD
	})

	// Switch back to sculpt and immediately unmount to verify cancellation cleans up.
	setSource(sculptPath)
	unmount()
	app.Settle()
	time.Sleep(150 * time.Millisecond)

	if n := postUnmount.Load(); n != 0 {
		t.Fatalf("received %d callbacks after unmount; cancelled builds must not report after unmount", n)
	}
}

func countOpaquePixels(img *image.RGBA) int {
	if img == nil {
		return 0
	}
	n := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 200 {
			n++
		}
	}
	return n
}

func countPartialAlphaPixels(img *image.RGBA) int {
	if img == nil {
		return 0
	}
	n := 0
	for i := 3; i < len(img.Pix); i += 4 {
		a := img.Pix[i]
		if a > 0 && a < 255 {
			n++
		}
	}
	return n
}

func assertPremultipliedRGBA(t *testing.T, label string, img *image.RGBA) {
	t.Helper()
	if img == nil {
		t.Fatalf("%s: nil image", label)
	}
	for i := 0; i+3 < len(img.Pix); i += 4 {
		r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		if r > a || g > a || b > a {
			t.Fatalf("%s: non-premultiplied pixel at byte %d: (%d,%d,%d,%d)", label, i, r, g, b, a)
		}
	}
}

func assertImagesClose(t *testing.T, label string, a, b *image.RGBA, maxChanDiff, maxDiffPixels int) {
	t.Helper()
	if a == nil || b == nil {
		t.Fatalf("%s: nil image", label)
	}
	if a.Bounds().Dx() != b.Bounds().Dx() || a.Bounds().Dy() != b.Bounds().Dy() {
		t.Fatalf("%s: bounds mismatch %v vs %v", label, a.Bounds(), b.Bounds())
	}
	w, h := a.Bounds().Dx(), a.Bounds().Dy()
	var diffPixels, maxDiff int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			ao := a.PixOffset(a.Bounds().Min.X+x, a.Bounds().Min.Y+y)
			bo := b.PixOffset(b.Bounds().Min.X+x, b.Bounds().Min.Y+y)
			pixDiff := 0
			for c := 0; c < 4; c++ {
				d := int(a.Pix[ao+c]) - int(b.Pix[bo+c])
				if d < 0 {
					d = -d
				}
				if d > pixDiff {
					pixDiff = d
				}
			}
			if pixDiff > maxDiff {
				maxDiff = pixDiff
			}
			if pixDiff > maxChanDiff {
				diffPixels++
			}
		}
	}
	if diffPixels > maxDiffPixels {
		t.Fatalf("%s: %d/%d pixels differ by >%d (maxDiff=%d, allowed=%d)", label, diffPixels, w*h, maxChanDiff, maxDiff, maxDiffPixels)
	}
}

func imagesMostlyEqual(a, b *image.RGBA, maxChanDiff, maxDiffPixels int) bool {
	if a == nil || b == nil || a.Bounds().Dx() != b.Bounds().Dx() || a.Bounds().Dy() != b.Bounds().Dy() {
		return false
	}
	w, h := a.Bounds().Dx(), a.Bounds().Dy()
	diffPixels := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			ao := a.PixOffset(a.Bounds().Min.X+x, a.Bounds().Min.Y+y)
			bo := b.PixOffset(b.Bounds().Min.X+x, b.Bounds().Min.Y+y)
			pixDiff := 0
			for c := 0; c < 4; c++ {
				d := int(a.Pix[ao+c]) - int(b.Pix[bo+c])
				if d < 0 {
					d = -d
				}
				if d > pixDiff {
					pixDiff = d
				}
			}
			if pixDiff > maxChanDiff {
				diffPixels++
				if diffPixels > maxDiffPixels {
					return false
				}
			}
		}
	}
	return true
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	if src == nil {
		return nil
	}
	dst := image.NewRGBA(src.Rect)
	copy(dst.Pix, src.Pix)
	return dst
}

func TestControllerSetCameraEqualityNoOp(t *testing.T) {
	ctrl := NewController()
	var calls int
	unsub := ctrl.subscribe(func() { calls++ })
	defer unsub()

	cam := DefaultCamera()
	cam.Azimuth = 42
	ctrl.SetCamera(cam)
	rev1 := ctrl.snapshot().Revision
	if calls != 1 {
		t.Fatalf("first SetCamera calls = %d, want 1", calls)
	}

	// Setting the exact same camera again must be a no-op.
	ctrl.SetCamera(cam)
	if gotRev := ctrl.snapshot().Revision; gotRev != rev1 {
		t.Fatalf("duplicate SetCamera bumped revision %d -> %d", rev1, gotRev)
	}
	if calls != 1 {
		t.Fatalf("duplicate SetCamera fired subscriber: calls = %d, want 1", calls)
	}

	// Setting a different camera must notify.
	cam.Azimuth = 55
	ctrl.SetCamera(cam)
	if calls != 2 {
		t.Fatalf("changed SetCamera calls = %d, want 2", calls)
	}
}

func TestViewOnDemandIdleZeroFramesAndDecoupledLiveEffect(t *testing.T) {
	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	var (
		gpuFrames   atomic.Int32
		liveEffects atomic.Int32
	)
	prevFrameHook := testOnGPUFrame
	testOnGPUFrame = func(testID string, drew bool) {
		if testID == "ondemand" && drew {
			gpuFrames.Add(1)
		}
	}
	t.Cleanup(func() { testOnGPUFrame = prevFrameHook })

	prevEffectHook := testOnLiveEffect
	testOnLiveEffect = func(testID string) {
		if testID == "ondemand" {
			liveEffects.Add(1)
		}
	}
	t.Cleanup(func() { testOnLiveEffect = prevEffectHook })

	ctrl := NewController()
	ctrl.SetScene(res.Scene, true)
	ctrl.SetLive(true)

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Props{
			TestID:     "ondemand",
			Controller: ctrl,
			Style:      core.Style{Width: core.Pt(64), Height: core.Pt(64)},
		}
	}, nsgotest.Size(96, 96), nsgotest.ManualFrames())

	app.WaitUntil(5*time.Second, func() bool {
		return len(app.QueryMounted("id:ondemand-gpu")) == 1
	})

	t0 := time.Now()
	app.FrameAt(t0)
	app.Settle()
	if got := gpuFrames.Load(); got != 1 {
		t.Fatalf("initial OnDemand frame count = %d, want 1", got)
	}

	// While idle, subsequent display ticks must execute 0 GPU frames.
	for i := 1; i <= 5; i++ {
		app.FrameAt(t0.Add(time.Duration(i) * 16 * time.Millisecond))
		app.Settle()
	}
	if got := gpuFrames.Load(); got != 1 {
		t.Fatalf("idle OnDemand view rendered extra frames: got %d, want 1", got)
	}

	effectsBefore := liveEffects.Load()

	// Camera and pose updates wake the OnDemand view for 1 frame each without
	// re-running the live-mode mount/unmount effect.
	cam := ctrl.Camera()
	cam.Azimuth += 25
	ctrl.SetCamera(cam)
	app.Settle()
	app.FrameAt(t0.Add(100 * time.Millisecond))
	app.Settle()
	if got := gpuFrames.Load(); got != 2 {
		t.Fatalf("after SetCamera, gpuFrames = %d, want 2", got)
	}

	ctrl.NotifyPoseChanged()
	app.Settle()
	app.FrameAt(t0.Add(116 * time.Millisecond))
	app.Settle()
	if got := gpuFrames.Load(); got != 3 {
		t.Fatalf("after NotifyPoseChanged, gpuFrames = %d, want 3", got)
	}

	// Idle again: 0 extra frames.
	app.FrameAt(t0.Add(132 * time.Millisecond))
	app.Settle()
	if got := gpuFrames.Load(); got != 3 {
		t.Fatalf("idle after updates rendered extra frames: got %d, want 3", got)
	}

	if got := liveEffects.Load(); got != effectsBefore {
		t.Fatalf("camera/pose updates re-ran live effect %d times (before=%d, after=%d)", got-effectsBefore, effectsBefore, got)
	}
}

func TestViewWheelAndDragIdleCooldown(t *testing.T) {
	prevCooldown := liveIdleCooldown
	liveIdleCooldown = 80 * time.Millisecond
	t.Cleanup(func() { liveIdleCooldown = prevCooldown })

	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	// Shared process-wide pipeline cache must return the same instance.
	c1 := sharedPipelineCache(nil)
	c2 := sharedPipelineCache(nil)
	if c1 == nil || c1 != c2 {
		t.Fatalf("sharedPipelineCache(nil) did not return a shared non-nil cache: %p vs %p", c1, c2)
	}

	var gpuFrames atomic.Int32
	prevFrameHook := testOnGPUFrame
	testOnGPUFrame = func(testID string, drew bool) {
		if testID == "cooldown" && drew {
			gpuFrames.Add(1)
		}
	}
	t.Cleanup(func() { testOnGPUFrame = prevFrameHook })

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Props{
			TestID:       "cooldown",
			Scene:        res.Scene,
			Interactive:  true,
			AllowPanZoom: true,
			Style:        core.Style{Width: core.Pt(80), Height: core.Pt(80)},
		}
	}, nsgotest.Size(120, 120), nsgotest.ManualFrames())
	app.Settle()

	if len(app.QueryMounted("id:cooldown-gpu")) != 0 {
		t.Fatal("expected no GPU view at rest")
	}

	// Wheel temporarily activates live GPU rendering.
	app.Wheel("id:cooldown-input", core.Point{Y: -40}, core.Modifiers{})
	app.Settle()
	app.WaitUntil(5*time.Second, func() bool {
		return len(app.QueryMounted("id:cooldown-gpu")) == 1
	})
	t0 := time.Now()
	app.FrameAt(t0)
	app.Settle()
	if gpuFrames.Load() < 1 {
		t.Fatal("expected wheel live GPU view to render a frame")
	}

	// Another wheel event before cooldown expires reuses the mounted GPU view and wakes a frame.
	framesBefore := gpuFrames.Load()
	app.Wheel("id:cooldown-input", core.Point{Y: -40}, core.Modifiers{})
	app.Settle()
	app.FrameAt(t0.Add(16 * time.Millisecond))
	app.Settle()
	if gpuFrames.Load() != framesBefore+1 {
		t.Fatalf("second wheel expected +1 frame, got %d -> %d", framesBefore, gpuFrames.Load())
	}

	// After cooldown expires with no interaction, gpu.View unmounts cleanly back to still.
	app.WaitUntil(2*time.Second, func() bool {
		return len(app.QueryMounted("id:cooldown-gpu")) == 0
	})

	// Dragging and releasing keeps gpu.View mounted during cooldown, then unmounts after expiry.
	app.MouseDownAt("id:cooldown-input", core.Point{X: 20, Y: 40}, core.MouseButtonLeft)
	app.HoverAt("id:cooldown-input", core.Point{X: 50, Y: 40})
	app.Settle()
	app.WaitUntil(5*time.Second, func() bool {
		return len(app.QueryMounted("id:cooldown-gpu")) == 1
	})
	app.FrameAt(t0.Add(120 * time.Millisecond))
	app.Settle()

	app.MouseUpAt("id:cooldown-input", core.Point{X: 50, Y: 40}, core.MouseButtonLeft)
	app.Settle()
	// Immediately after MouseUp, cooldown keeps gpu.View warm.
	if len(app.QueryMounted("id:cooldown-gpu")) != 1 {
		t.Fatal("expected gpu.View to remain mounted during idle cooldown after MouseUp")
	}
	app.WaitUntil(2*time.Second, func() bool {
		return len(app.QueryMounted("id:cooldown-gpu")) == 0
	})
}

func TestViewInteractiveSoftwareDraftAndSettle(t *testing.T) {
	prevSettle := interactiveSettleDelay
	interactiveSettleDelay = 60 * time.Millisecond
	t.Cleanup(func() { interactiveSettleDelay = prevSettle })

	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	var (
		mu    sync.Mutex
		sizes [][2]int
	)
	prevHook := testOnStillImage
	testOnStillImage = func(testID string, img *image.RGBA) {
		if testID != "cpu-draft" {
			return
		}
		mu.Lock()
		sizes = append(sizes, [2]int{img.Bounds().Dx(), img.Bounds().Dy()})
		mu.Unlock()
	}
	t.Cleanup(func() { testOnStillImage = prevHook })

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Props{
			TestID:       "cpu-draft",
			Scene:        res.Scene,
			Interactive:  true,
			AllowPanZoom: true,
			Device:       kiln.DeviceCPU,
			Style:        core.Style{Width: core.Pt(64), Height: core.Pt(64)},
		}
	}, nsgotest.Size(96, 96), nsgotest.NoGPU())

	// Initial resting still renders at full 64x64.
	app.WaitUntil(10*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(sizes) >= 1
	})
	mu.Lock()
	if sizes[0] != [2]int{64, 64} {
		mu.Unlock()
		t.Fatalf("initial still size = %v, want [64 64]", sizes[0])
	}
	mu.Unlock()

	// Wheel on CPU renders a half-resolution draft (32x32) followed by a sharp 64x64 settle still.
	app.Wheel("id:cpu-draft-input", core.Point{Y: -40}, core.Modifiers{})
	app.WaitUntil(10*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		if len(sizes) < 3 {
			return false
		}
		return sizes[len(sizes)-1] == [2]int{64, 64}
	})

	mu.Lock()
	defer mu.Unlock()
	sawDraft := false
	for _, sz := range sizes[1 : len(sizes)-1] {
		if sz == [2]int{32, 32} {
			sawDraft = true
			break
		}
	}
	if !sawDraft {
		t.Fatalf("expected half-resolution draft [32 32] before sharp settle, got sizes %v", sizes)
	}
}

func TestGPURendererShadowCachingAndCameraDependence(t *testing.T) {
	buildShadowScene := func(extraLight string) *scenemodel.Built {
		t.Helper()
		src := `version: 4
name: ShadowCache
layers:
  - name: main
    objects:
      - id: ground
        scaleX: 6
        scaleZ: 6
        mesh: plane
      - id: box
        "y": 0.5
        csg:
          shape: box
          size: [1, 1, 1]
      - id: sun
        rotX: -0.9
        rotY: 0.4
        light:
          kind: directional
          intensity: 3
          shadows: true` + extraLight + `
`
		doc, err := sceneformat.ParseWith([]byte(src), sceneformat.ParseOptions{File: "shadow.scene.yaml"})
		if err != nil {
			t.Fatalf("parse shadow scene: %v", err)
		}
		built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), nil)
		if err != nil {
			t.Fatalf("build shadow scene: %v", err)
		}
		return built
	}

	const w, h = 64, 64
	built := buildShadowScene("")
	bounds, ok := built.WorldBounds()
	if !ok {
		t.Fatal("missing shadow scene bounds")
	}

	sw := gpu.NewSoftwareRendererWithConfig(w, h, gpu.FormatUndefined, liveDepthFormat, 1)
	defer sw.Close()
	gr, err := newGPURenderer(sw.Device(), built, 1)
	if err != nil {
		t.Fatalf("newGPURenderer: %v", err)
	}
	defer func() { _ = gr.Close() }()

	renderAngle := func(rev uint64, az float32, opts gpuFrameOptions) *image.RGBA {
		cam := FrameBounds(bounds, Angle{Azimuth: az, Elevation: 25})
		enc := sw.Device().BeginEncoder()
		drew, err := gr.Render(enc, cam.SceneCamera(w, h), rev, w, h, opts)
		if err != nil || !drew {
			t.Fatalf("Render rev=%d: drew=%v err=%v", rev, drew, err)
		}
		sw.Device().Submit(enc.Finish())
		sw.WaitIdle()
		return cloneRGBA(sw.Image())
	}

	opts := gpuFrameOptions{LightingRev: 1, AnimRev: 1}
	_ = renderAngle(1, 20, opts)
	_ = renderAngle(2, 65, opts)
	cachedImg := renderAngle(3, 120, opts)
	if gr.shadowRecordCount != 1 {
		t.Fatalf("orbiting static scene recorded shadows %d times, want 1", gr.shadowRecordCount)
	}

	// Pixels rendered with cached shadows must match a fresh renderer recording shadows at angle 120.
	swRef := gpu.NewSoftwareRendererWithConfig(w, h, gpu.FormatUndefined, liveDepthFormat, 1)
	defer swRef.Close()
	grRef, err := newGPURenderer(swRef.Device(), built, 1)
	if err != nil {
		t.Fatalf("newGPURenderer ref: %v", err)
	}
	defer func() { _ = grRef.Close() }()
	cam120 := FrameBounds(bounds, Angle{Azimuth: 120, Elevation: 25})
	encRef := swRef.Device().BeginEncoder()
	if _, err := grRef.Render(encRef, cam120.SceneCamera(w, h), 1, w, h, opts); err != nil {
		t.Fatalf("ref Render: %v", err)
	}
	swRef.Device().Submit(encRef.Finish())
	swRef.WaitIdle()
	assertImagesClose(t, "cached shadow frame vs fresh shadow frame", cachedImg, swRef.Image(), 0, 0)

	// AnimRev, LightingRev, and Shading changes invalidate the shadow cache.
	opts.AnimRev = 2
	_ = renderAngle(4, 120, opts)
	if gr.shadowRecordCount != 2 {
		t.Fatalf("after AnimRev bump, shadowRecordCount = %d, want 2", gr.shadowRecordCount)
	}
	opts.LightingRev = 2
	_ = renderAngle(5, 120, opts)
	if gr.shadowRecordCount != 3 {
		t.Fatalf("after LightingRev bump, shadowRecordCount = %d, want 3", gr.shadowRecordCount)
	}
	opts.Shading = ShadingClay
	_ = renderAngle(6, 120, opts)
	if gr.shadowRecordCount != 4 {
		t.Fatalf("after switching to Clay, shadowRecordCount = %d, want 4", gr.shadowRecordCount)
	}

	// Camera-dependent shadows (directional maxDistance > 0 or CSM cascades) must re-record every frame.
	for _, tc := range []struct {
		name  string
		extra string
	}{
		{"maxDistance", "\n          shadow:\n            maxDistance: 20"},
		{"csm", "\n          shadow:\n            cascades: 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bDep := buildShadowScene(tc.extra)
			swDep := gpu.NewSoftwareRendererWithConfig(w, h, gpu.FormatUndefined, liveDepthFormat, 1)
			defer swDep.Close()
			grDep, err := newGPURenderer(swDep.Device(), bDep, 1)
			if err != nil {
				t.Fatalf("newGPURenderer(%s): %v", tc.name, err)
			}
			defer func() { _ = grDep.Close() }()
			for i, az := range []float32{20, 70} {
				cam := FrameBounds(bounds, Angle{Azimuth: az, Elevation: 25})
				enc := swDep.Device().BeginEncoder()
				if _, err := grDep.Render(enc, cam.SceneCamera(w, h), uint64(i+1), w, h, gpuFrameOptions{LightingRev: 1, AnimRev: 1}); err != nil {
					t.Fatalf("Render(%s, %d): %v", tc.name, i, err)
				}
				swDep.Device().Submit(enc.Finish())
				swDep.WaitIdle()
			}
			if !grDep.scene.ShadowInfo().Directional.Active {
				t.Fatalf("%s directional shadow was not active; adjust test camera/maxDistance", tc.name)
			}
			if grDep.shadowRecordCount != 2 {
				t.Fatalf("%s shadowRecordCount = %d, want 2 (must not cache camera-dependent shadows)", tc.name, grDep.shadowRecordCount)
			}
		})
	}
}

func TestGPULineOverlayBufferReuse(t *testing.T) {
	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	built := res.Scene.Built()
	bounds, hasBounds := built.WorldBounds()

	sw := gpu.NewSoftwareRendererWithConfig(32, 32, gpu.FormatUndefined, liveDepthFormat, 1)
	defer sw.Close()
	overlay, err := newGPULineOverlay(sw.Device(), bounds, hasBounds, 1)
	if err != nil {
		t.Fatalf("newGPULineOverlay: %v", err)
	}
	defer func() { _ = overlay.Close() }()

	for rev := uint64(1); rev <= 5; rev++ {
		if err := overlay.ensureWireframe(built, rev); err != nil {
			t.Fatalf("ensureWireframe rev=%d: %v", rev, err)
		}
		if err := overlay.ensureBounds(built, rev); err != nil {
			t.Fatalf("ensureBounds rev=%d: %v", rev, err)
		}
	}
	if overlay.wire.allocs != 1 {
		t.Fatalf("wireframe buffer allocs across 5 anim frames = %d, want 1", overlay.wire.allocs)
	}
	if overlay.bounds.allocs != 1 {
		t.Fatalf("bounds buffer allocs across 5 anim frames = %d, want 1", overlay.bounds.allocs)
	}

	// Growing vertex count reallocates once; shrinking reuses the grown buffer.
	var slot dynamicLineBuffer
	defer func() {
		if slot.buf != nil {
			_ = slot.buf.Close()
		}
	}()
	makeVerts := func(n int) []lineVertex {
		out := make([]lineVertex, n)
		for i := range out {
			out[i] = lineVertex{Pos: [3]float32{float32(i), 0, 0}, Color: [4]float32{1, 1, 1, 1}}
		}
		return out
	}
	if err := overlay.ensureLineBuffer(&slot, 1, "test.grow", func() []lineVertex { return makeVerts(4) }); err != nil {
		t.Fatal(err)
	}
	if err := overlay.ensureLineBuffer(&slot, 2, "test.grow", func() []lineVertex { return makeVerts(4) }); err != nil {
		t.Fatal(err)
	}
	if slot.allocs != 1 {
		t.Fatalf("same-size update allocs = %d, want 1", slot.allocs)
	}
	if err := overlay.ensureLineBuffer(&slot, 3, "test.grow", func() []lineVertex { return makeVerts(12) }); err != nil {
		t.Fatal(err)
	}
	if slot.allocs != 2 || slot.count != 12 {
		t.Fatalf("grown buffer allocs=%d count=%d, want 2 and 12", slot.allocs, slot.count)
	}
	if err := overlay.ensureLineBuffer(&slot, 4, "test.grow", func() []lineVertex { return makeVerts(6) }); err != nil {
		t.Fatal(err)
	}
	if slot.allocs != 2 || slot.count != 6 {
		t.Fatalf("shrunk update allocs=%d count=%d, want 2 and 6", slot.allocs, slot.count)
	}
}

// TestBackgroundThemeToken draws a theme token as the backdrop, from Background and from a Controller: the still's corner must be the colour the token resolves to, and follow a change of appearance.
func TestBackgroundThemeToken(t *testing.T) {
	_, cadPath, _, _, _ := writeTestSources(t)
	res, err := kiln.Build(context.Background(), cadPath, kiln.BuildOptions{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	for _, viaController := range []bool{false, true} {
		t.Run(fmt.Sprintf("controller=%v", viaController), func(t *testing.T) {
			var mu sync.Mutex
			var last *image.RGBA
			var want core.Color
			var setDark func()
			prevHook := testOnStillImage
			testOnStillImage = func(testID string, img *image.RGBA) {
				if testID != "token-mv" || img == nil {
					return
				}
				mu.Lock()
				last = cloneRGBA(img)
				mu.Unlock()
			}
			t.Cleanup(func() { testOnStillImage = prevHook })

			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				setDark = func() { cx.Post(func() { cx.SetAppearance(core.AppearanceDark) }) }
				cx.Effect(func() {
					c := cx.ResolveColor(core.ColorSurface)
					mu.Lock()
					want = c
					mu.Unlock()
				})
				props := Props{
					TestID: "token-mv",
					Scene:  res.Scene,
					Device: kiln.DeviceCPU,
					Style:  core.Style{Width: core.Pt(32), Height: core.Pt(32)},
				}
				if viaController {
					props.Controller = NewController()
					props.Controller.SetScene(res.Scene, true)
					props.Controller.SetBackground(core.ColorSurface)
				} else {
					props.Background = core.ColorSurface
				}
				return props
			}, nsgotest.Size(120, 120))
			corner := func() core.Color {
				if last == nil {
					return 0
				}
				px := last.RGBAAt(0, 0)
				return core.Color(uint32(px.R)<<24 | uint32(px.G)<<16 | uint32(px.B)<<8 | uint32(px.A))
			}
			drawsToken := func() bool {
				mu.Lock()
				defer mu.Unlock()
				return !want.IsDeferred() && corner() == want
			}
			app.WaitUntil(15*time.Second, drawsToken)
			mu.Lock()
			light := want
			mu.Unlock()
			setDark()
			app.WaitUntil(15*time.Second, func() bool {
				mu.Lock()
				changed := want != light
				mu.Unlock()
				return changed && drawsToken()
			})
		})
	}
}

// TestLineOverlayWGSLCompiles compiles the overlay's shader on machines without a GPU too, since NSGo refuses WGSL only when a shader is created.
func TestLineOverlayWGSLCompiles(t *testing.T) {
	if _, err := gpu.CompileWGSL(lineOverlayWGSL); err != nil {
		t.Fatal(err)
	}
}
