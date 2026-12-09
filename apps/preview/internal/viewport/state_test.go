package viewport

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln"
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

	// Hot-reload scene swap on GPU device.
	reloaded := loadTestCube(t)
	st.ApplyReload(reloaded)
	c2, r2, o2 := st.RenderSnapshot(64, 48)
	if err := gr.SetBuilt(o2.Scene.Built(), o2.LightingRev); err != nil {
		t.Fatalf("GPURenderer.SetBuilt: %v", err)
	}
	e2 := dev.BeginEncoder()
	if ok, rerr := gr.Render(e2, c2, r2, 64, 48, o2); rerr != nil || !ok {
		t.Fatalf("GPURenderer after SetBuilt: ok=%v err=%v", ok, rerr)
	}
	dev.Submit(e2.Finish())
}

func loadTestCADBox(t *testing.T, width float64) *loader.Asset {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "box.cad.yaml")
	dim := "1.0"
	if width == 3.0 {
		dim = "3.0"
	}
	yaml := "version: 1\nname: box\nunits: m\nparts:\n  - name: body\n    primitive: box\n    size: [" + dim + ", 0.5, 0.5]\n"
	if err := os.WriteFile(p, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	asset, err := loader.Load(p, "")
	if err != nil {
		t.Fatalf("loadTestCADBox(%v): %v", width, err)
	}
	return asset
}

func TestStateHotReloadPreservesCameraAndToggles(t *testing.T) {
	initial := loadTestCADBox(t, 1.0)
	st := NewState(initial)

	// Customize camera pose, projection, shading, grid, and studio lighting.
	st.OrbitPixels(55, -25)
	st.PanPixels(20, -10)
	st.ZoomWheel(-120)
	st.SetOrthographic(true)
	st.SetShading(ShadingClay)
	st.SetShowGrid(false)
	st.SetStudioLighting(false)

	wantCam, revBefore, _ := st.Snapshot()
	_, _, optsBefore, _ := st.UISnapshot()

	// Reload a larger model; camera and UI toggles must remain intact.
	updated := loadTestCADBox(t, 3.0)
	if !st.ApplyReload(updated) {
		t.Fatal("ApplyReload returned false")
	}

	gotCam, revAfter, _ := st.Snapshot()
	if revAfter <= revBefore {
		t.Fatalf("expected revision to increment on reload: %d -> %d", revBefore, revAfter)
	}
	if gotCam != wantCam {
		t.Fatalf("camera changed across reload:\ngot  %+v\nwant %+v", gotCam, wantCam)
	}
	_, orthoAfter, optsAfter, _ := st.UISnapshot()
	if !orthoAfter {
		t.Fatal("expected Orthographic mode to be preserved across reload")
	}
	if optsAfter.Shading != ShadingClay {
		t.Fatalf("Shading = %v, want ShadingClay", optsAfter.Shading)
	}
	if optsAfter.ShowGrid {
		t.Fatal("expected ShowGrid=false to be preserved across reload")
	}
	if optsAfter.StudioLighting {
		t.Fatal("expected StudioLighting=false to be preserved across reload")
	}
	if updated.StudioLighting {
		t.Fatal("expected reloaded Asset.StudioLighting to match preserved toggle (false)")
	}
	if optsAfter.SceneRev <= optsBefore.SceneRev {
		t.Fatalf("expected SceneRev to increment: %d -> %d", optsBefore.SceneRev, optsAfter.SceneRev)
	}
	if optsAfter.Scene != updated.Scene {
		t.Fatal("expected RenderOptions.Scene to point to reloaded scene")
	}

	// SoftwareRenderer.SetScene should swap cleanly and render the updated scene.
	sr := NewSoftwareRenderer(initial.Scene)
	defer func() { _ = sr.Close() }()
	c1, r1, o1 := st.RenderSnapshot(64, 48)
	sr.SetScene(o1.Scene)
	img, _, err := sr.Render(c1, r1, 64, 48, o1)
	if err != nil || img == nil {
		t.Fatalf("SoftwareRenderer after SetScene: img=%v err=%v", img, err)
	}
}

func TestStateReloadErrorFallbackAndAutoClear(t *testing.T) {
	initial := loadTestCube(t)
	st := NewState(initial)

	if lines, visible := st.ReloadErrorSnapshot(); visible || len(lines) != 0 {
		t.Fatalf("expected no initial reload error, got visible=%v lines=%v", visible, lines)
	}

	// Failed reload keeps last valid scene and exposes concise error diagnostics.
	diags := []kiln.Diagnostic{
		{Severity: kiln.SeverityWarning, Code: "W001", Message: "ignored warning"},
		{Severity: kiln.SeverityError, Code: "E001", File: "model.cad.yaml", Line: 4, Message: "unknown primitive"},
		{Severity: kiln.SeverityError, Code: "E002", File: "model.cad.yaml", Line: 9, Message: "invalid size"},
	}
	st.SetReloadError(errors.New("compile failed"), diags)

	_, _, opts, _ := st.UISnapshot()
	if opts.Scene != initial.Scene {
		t.Fatal("failed reload must keep the last valid scene active")
	}
	lines, visible := st.ReloadErrorSnapshot()
	if !visible {
		t.Fatal("expected reload error overlay to be visible")
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 error diagnostic lines, got %d: %v", len(lines), lines)
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "unknown primitive") || !strings.Contains(joined, "invalid size") {
		t.Fatalf("unexpected error overlay text: %q", joined)
	}
	if strings.Contains(joined, "ignored warning") {
		t.Fatalf("expected warnings to be omitted from error overlay: %q", joined)
	}

	// Dismissing hides the overlay until another error arrives.
	st.DismissReloadError()
	if _, vis := st.ReloadErrorSnapshot(); vis {
		t.Fatal("expected DismissReloadError to hide overlay")
	}
	st.SetReloadError(errors.New("yaml syntax error"), nil)
	lines2, vis2 := st.ReloadErrorSnapshot()
	if !vis2 || len(lines2) != 1 || lines2[0] != "yaml syntax error" {
		t.Fatalf("expected fallback error line after second failure, got vis=%v lines=%v", vis2, lines2)
	}

	// Next valid reload automatically clears the error overlay and swaps the scene.
	recovered := loadTestCube(t)
	st.ApplyReload(recovered)
	if lines3, vis3 := st.ReloadErrorSnapshot(); vis3 || len(lines3) != 0 {
		t.Fatalf("expected ApplyReload to clear error overlay, got vis=%v lines=%v", vis3, lines3)
	}
	_, _, optsAfter, _ := st.UISnapshot()
	if optsAfter.Scene != recovered.Scene {
		t.Fatal("expected recovered scene to become active")
	}
}

func TestStateOpenFramesNewAssetAndKeepsViewChoices(t *testing.T) {
	st := NewState(loadTestCADBox(t, 1.0))
	st.OrbitPixels(55, -25)
	st.SetOrthographic(true)
	st.SetShading(ShadingWireframe)
	st.SetShowGrid(false)
	st.SetReloadError(errors.New("boom"), nil)
	_, _, before, _ := st.UISnapshot()

	next := loadPelicanWithAnim(t)
	if !st.Open(next) {
		t.Fatal("Open returned false")
	}
	cam, _, _ := st.Snapshot()
	want := camera.FrameBounds(next.Bounds)
	want.Orthographic = true
	if cam != want {
		t.Fatalf("camera after Open:\ngot  %+v\nwant %+v", cam, want)
	}
	preset, ortho, opts, play := st.UISnapshot()
	if preset != camera.PresetThreeQuarter || !ortho {
		t.Errorf("preset %v ortho %v, want the 3/4 view in orthographic", preset, ortho)
	}
	if opts.Shading != ShadingWireframe || opts.ShowGrid {
		t.Errorf("shading %v grid %v, want the user's wireframe without grid", opts.Shading, opts.ShowGrid)
	}
	if opts.Scene != next.Scene || opts.SceneRev <= before.SceneRev {
		t.Error("Open did not swap in the new scene")
	}
	if !play.Available || play.Playing || play.Time != 0 || play.Duration != next.Animation.Duration() {
		t.Errorf("playback %+v, want the new clip paused at 0", play)
	}
	if _, visible := st.ReloadErrorSnapshot(); visible {
		t.Error("Open left the error banner up")
	}
	if st.Open(nil) {
		t.Error("Open(nil) returned true")
	}
}
