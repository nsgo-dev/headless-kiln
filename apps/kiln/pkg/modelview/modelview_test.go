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

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln"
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
// and gpuRenderer (used when spinning or dragging) produce matching framing,
// scale, alpha, and colors with no visible jump on transition.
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

	// 1. Render via still pipeline (CPU software GPU).
	stillImg, _, err := RenderSceneStill(res.Scene, StillOptions{
		Width:  w,
		Height: h,
		Camera: &cam,
		Device: kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("RenderSceneStill: %v", err)
	}

	// 2. Render via live gpuRenderer on an NSGo software GPU device.
	sw := gpu.NewSoftwareRenderer(w, h, liveDepthFormat)
	defer sw.Close()
	dev := sw.Device()

	gr, err := newGPURenderer(dev, res.Scene.Built(), 1)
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

	// Compare pixel-for-pixel: framing, size, alpha, and color must match closely.
	var diffPixels int
	var maxDiff int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			so := stillImg.PixOffset(x, y)
			lo := liveImg.PixOffset(x, y)
			pixDiff := 0
			for c := 0; c < 4; c++ {
				d := int(stillImg.Pix[so+c]) - int(liveImg.Pix[lo+c])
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
			if pixDiff > 3 {
				diffPixels++
			}
		}
	}
	if diffPixels > (w*h)/200 {
		t.Fatalf("still vs live render mismatch: %d/%d pixels differ by >3 (maxDiff=%d)", diffPixels, w*h, maxDiff)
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
				TestID: fmt.Sprintf("model-%d", i),
				Scene:  res.Scene,
				Device: kiln.DeviceCPU,
				Style:  core.Style{Width: core.Pt(64), Height: core.Pt(64)},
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
