package viewport

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/preview/internal/camera"
	"github.com/nsgo-dev/kiln-app/apps/preview/internal/loader"
)

func loadTestCube(t *testing.T) *loader.Asset {
	t.Helper()
	dir := t.TempDir()
	objPath := filepath.Join(dir, "cube.obj")
	objData := `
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
	if err := os.WriteFile(objPath, []byte(objData), 0o644); err != nil {
		t.Fatal(err)
	}
	asset, err := loader.Load(objPath, "")
	if err != nil {
		t.Fatalf("loadTestCube: %v", err)
	}
	return asset
}

func loadPelicanWithAnim(t *testing.T) *loader.Asset {
	t.Helper()
	scenePath := filepath.Join("..", "..", "..", "kiln", "examples", "pelican", "pelican.scene.yaml")
	animPath := filepath.Join("..", "..", "..", "kiln", "examples", "pelican", "pelican.cutscene.yaml")
	asset, err := loader.Load(scenePath, animPath)
	if err != nil {
		t.Fatalf("loadPelicanWithAnim: %v", err)
	}
	return asset
}

func TestStateCameraControlsAndReset(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)
	home, rev0, _ := st.Snapshot()

	st.OrbitPixels(40, -20)
	st.PanPixels(15, 10)
	st.ZoomWheel(-80)
	st.ZoomBy(1.25)

	moved, rev1, _ := st.Snapshot()
	if rev1 <= rev0 {
		t.Fatalf("expected revision to increment, got %d -> %d", rev0, rev1)
	}
	if moved == home {
		t.Fatal("expected camera to change after orbit/pan/zoom")
	}

	st.ResetCamera()
	reset, rev2, _ := st.Snapshot()
	if rev2 <= rev1 {
		t.Fatalf("expected revision to increment on reset, got %d -> %d", rev1, rev2)
	}
	if reset != home {
		t.Fatalf("ResetCamera() = %+v, want home %+v", reset, home)
	}
}

func TestStatePresetViewsAndProjection(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)

	for _, p := range camera.AllPresets {
		_, revBefore, _ := st.Snapshot()
		st.ApplyPreset(p)
		cam, revAfter, _ := st.Snapshot()
		if revAfter <= revBefore {
			t.Fatalf("preset %s did not increment revision", p.Label())
		}
		preset, ortho, _, _ := st.UISnapshot()
		if preset != p {
			t.Fatalf("ActivePreset = %v, want %v", preset, p)
		}
		if ortho {
			t.Fatalf("expected perspective projection by default on preset %s", p.Label())
		}
		wantYaw, wantPitch := p.Angles()
		if cam.Yaw != wantYaw || cam.Pitch != wantPitch {
			t.Fatalf("preset %s yaw/pitch = (%v, %v), want (%v, %v)", p.Label(), cam.Yaw, cam.Pitch, wantYaw, wantPitch)
		}
	}

	if !st.ToggleOrthographic() {
		t.Fatal("ToggleOrthographic() = false, want true")
	}
	st.ApplyPreset(camera.PresetTop)
	_, ortho, _, _ := st.UISnapshot()
	if !ortho {
		t.Fatal("expected ApplyPreset to preserve Orthographic mode")
	}
	if st.ToggleOrthographic() {
		t.Fatal("second ToggleOrthographic() = true, want false")
	}
}

func TestStateShadingGridAndStudioLightingToggles(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)

	// Shading modes.
	for _, m := range AllShadingModes {
		st.SetShading(m)
		_, _, opts, _ := st.UISnapshot()
		if opts.Shading != m {
			t.Fatalf("Shading = %v, want %v", opts.Shading, m)
		}
	}

	// Ground grid toggle.
	_, _, opts0, _ := st.UISnapshot()
	if !opts0.ShowGrid {
		t.Fatal("expected ShowGrid to default to true")
	}
	if st.ToggleGrid() {
		t.Fatal("ToggleGrid() = true, want false")
	}
	if !st.ToggleGrid() {
		t.Fatal("second ToggleGrid() = false, want true")
	}

	// Studio lighting toggle.
	_, _, opts1, _ := st.UISnapshot()
	initStudio := opts1.StudioLighting
	lightRev0 := opts1.LightingRev
	if st.ToggleStudioLighting() == initStudio {
		t.Fatal("ToggleStudioLighting did not flip state")
	}
	_, _, opts2, _ := st.UISnapshot()
	if opts2.LightingRev <= lightRev0 {
		t.Fatalf("expected LightingRev to increment, got %d -> %d", lightRev0, opts2.LightingRev)
	}
	if st.ToggleStudioLighting() != initStudio {
		t.Fatal("second ToggleStudioLighting did not restore initial state")
	}
}

func TestStateAnimationPlaybackStepping(t *testing.T) {
	// Static asset has no animation.
	staticSt := NewState(loadTestCube(t))
	if staticSt.HasAnimation() {
		t.Fatal("static cube should not report HasAnimation()")
	}
	if staticSt.TogglePlayback() {
		t.Fatal("TogglePlayback on static asset should remain false")
	}
	if staticSt.StepAnimation(100 * time.Millisecond) {
		t.Fatal("StepAnimation on static asset should return false")
	}

	// Animated asset supports play/pause, scrubbing, and looping step.
	animSt := NewState(loadPelicanWithAnim(t))
	if !animSt.HasAnimation() {
		t.Fatal("expected pelican with cutscene to report HasAnimation()")
	}
	_, _, _, play0 := animSt.UISnapshot()
	if !play0.Available || play0.Playing || play0.Duration <= 0 {
		t.Fatalf("unexpected initial playback snapshot: %+v", play0)
	}

	// Stepping while paused does nothing.
	if animSt.StepAnimation(100 * time.Millisecond) {
		t.Fatal("StepAnimation while paused should return false")
	}

	// Scrubbing updates time and clamps bounds.
	half := play0.Duration / 2
	animSt.SeekAnimation(half)
	_, _, _, playScrub := animSt.UISnapshot()
	if playScrub.Time != half {
		t.Fatalf("Time after SeekAnimation = %v, want %v", playScrub.Time, half)
	}
	animSt.SeekAnimation(-time.Second)
	_, _, _, playClampLow := animSt.UISnapshot()
	if playClampLow.Time != 0 {
		t.Fatalf("negative seek should clamp to 0, got %v", playClampLow.Time)
	}
	animSt.SeekAnimation(play0.Duration * 2)
	_, _, _, playClampHigh := animSt.UISnapshot()
	if playClampHigh.Time != play0.Duration {
		t.Fatalf("overflow seek should clamp to duration %v, got %v", play0.Duration, playClampHigh.Time)
	}

	// Play and step forward with wrap-around looping.
	animSt.SeekAnimation(0)
	if !animSt.TogglePlayback() {
		t.Fatal("TogglePlayback should start playing")
	}
	step := 250 * time.Millisecond
	if !animSt.StepAnimation(step) {
		t.Fatal("StepAnimation while playing should return true")
	}
	_, _, _, playStepped := animSt.UISnapshot()
	if playStepped.Time != step {
		t.Fatalf("Time after step = %v, want %v", playStepped.Time, step)
	}
	// Advance past duration to verify looping wrap.
	if !animSt.StepAnimation(play0.Duration) {
		t.Fatal("StepAnimation past duration should wrap and return true")
	}
	_, _, _, playWrapped := animSt.UISnapshot()
	if playWrapped.Time != step {
		t.Fatalf("Time after wrap = %v, want %v", playWrapped.Time, step)
	}
}

func TestSoftwareRendererHeadless(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)
	sr := NewSoftwareRenderer(asset.Scene)
	defer func() { _ = sr.Close() }()

	cam, rev, opts := st.RenderSnapshot(64, 48)
	img1, ver1, err := sr.Render(cam, rev, 64, 48, opts)
	if err != nil {
		t.Fatalf("SoftwareRenderer.Render error = %v", err)
	}
	if img1 == nil || img1.Bounds().Dx() != 64 || img1.Bounds().Dy() != 48 {
		t.Fatalf("unexpected image bounds: %v", img1)
	}
	if ver1 == 0 {
		t.Fatal("expected non-zero image version")
	}

	// Same revision and size should return cached image without re-rendering.
	img2, ver2, err := sr.Render(cam, rev, 64, 48, opts)
	if err != nil {
		t.Fatalf("cached SoftwareRenderer.Render error = %v", err)
	}
	if ver2 != ver1 || img2 != img1 {
		t.Fatalf("expected cached image for unchanged revision (ver %d vs %d)", ver1, ver2)
	}

	// All 4 shading modes should render cleanly on software fallback.
	var litPix, normalPix []byte
	for _, m := range AllShadingModes {
		st.SetShading(m)
		c, r, o := st.RenderSnapshot(64, 48)
		img, _, rerr := sr.Render(c, r, 64, 48, o)
		if rerr != nil || img == nil {
			t.Fatalf("SoftwareRenderer shading %s error = %v", m.Label(), rerr)
		}
		if m == ShadingLit {
			litPix = append([]byte(nil), img.Pix...)
		}
		if m == ShadingNormal {
			normalPix = append([]byte(nil), img.Pix...)
		}
	}
	if bytes.Equal(litPix, normalPix) {
		t.Fatal("expected Lit and Normal shading frames to differ")
	}

	// Toggling grid off should change rendered pixels.
	st.SetShading(ShadingLit)
	st.SetShowGrid(true)
	c1, r1, o1 := st.RenderSnapshot(64, 48)
	imgGridOn, _, err := sr.Render(c1, r1, 64, 48, o1)
	if err != nil {
		t.Fatalf("grid on render error = %v", err)
	}
	pixGridOn := append([]byte(nil), imgGridOn.Pix...)
	st.SetShowGrid(false)
	c2, r2, o2 := st.RenderSnapshot(64, 48)
	imgGridOff, _, err := sr.Render(c2, r2, 64, 48, o2)
	if err != nil {
		t.Fatalf("grid off render error = %v", err)
	}
	if bytes.Equal(pixGridOn, imgGridOff.Pix) {
		t.Fatal("expected toggling ground grid to change rendered pixels")
	}
}

func TestGPURendererHeadlessSoftwareDevice(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)

	sw := gpu.NewSoftwareRenderer(64, 48, depthFormat)
	defer sw.Close()
	dev := sw.Device()

	gr, err := NewGPURenderer(dev, asset.Scene.Built())
	if err != nil {
		t.Fatalf("NewGPURenderer: %v", err)
	}
	defer func() { _ = gr.Close() }()

	cam, rev, opts := st.RenderSnapshot(64, 48)
	enc := dev.BeginEncoder()
	drew, err := gr.Render(enc, cam, rev, 64, 48, opts)
	if err != nil {
		t.Fatalf("GPURenderer.Render: %v", err)
	}
	if !drew {
		t.Fatal("expected first frame to draw")
	}
	dev.Submit(enc.Finish())

	// Unchanged revision should skip redundant recording.
	enc2 := dev.BeginEncoder()
	drew2, err := gr.Render(enc2, cam, rev, 64, 48, opts)
	if err != nil {
		t.Fatalf("GPURenderer.Render cached: %v", err)
	}
	if drew2 {
		t.Fatal("expected unchanged frame to skip recording")
	}

	// Exercise all 4 shading modes, grid toggle, and studio lighting toggle on GPU path.
	for _, m := range []ShadingMode{ShadingClay, ShadingWireframe, ShadingNormal, ShadingLit} {
		st.SetShading(m)
		c, r, o := st.RenderSnapshot(64, 48)
		e := dev.BeginEncoder()
		ok, rerr := gr.Render(e, c, r, 64, 48, o)
		if rerr != nil || !ok {
			t.Fatalf("GPURenderer shading %s: ok=%v err=%v", m.Label(), ok, rerr)
		}
		dev.Submit(e.Finish())
	}

	st.ToggleGrid()
	st.ToggleStudioLighting()
	c, r, o := st.RenderSnapshot(64, 48)
	e := dev.BeginEncoder()
	if ok, rerr := gr.Render(e, c, r, 64, 48, o); rerr != nil || !ok {
		t.Fatalf("GPURenderer after grid/lighting toggle: ok=%v err=%v", ok, rerr)
	}
	dev.Submit(e.Finish())
}
