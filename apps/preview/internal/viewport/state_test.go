package viewport

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/modelview"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/camera"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/loader"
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

func TestSharedModelViewRenderingHeadless(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)
	mvCam := st.ToModelViewCamera()

	// All 4 shading modes render cleanly through shared modelview.RenderSceneStill.
	var litPix, normalPix []byte
	for _, m := range AllShadingModes {
		st.SetShading(m)
		img, _, err := modelview.RenderSceneStill(asset.Scene, modelview.StillOptions{
			Width:      64,
			Height:     48,
			Camera:     &mvCam,
			Shading:    toModelViewShading(m),
			ShowGrid:   true,
			ShowSky:    true,
			Background: defaultClearColor,
			Device:     kiln.DeviceCPU,
		})
		if err != nil || img == nil {
			t.Fatalf("modelview.RenderSceneStill shading %s error = %v", m.Label(), err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 {
			t.Fatalf("unexpected image bounds: %v", img.Bounds())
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
	imgGridOn, _, err := modelview.RenderSceneStill(asset.Scene, modelview.StillOptions{
		Width:      64,
		Height:     48,
		Camera:     &mvCam,
		ShowGrid:   true,
		ShowSky:    true,
		Background: defaultClearColor,
		Device:     kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("grid on render error = %v", err)
	}
	imgGridOff, _, err := modelview.RenderSceneStill(asset.Scene, modelview.StillOptions{
		Width:      64,
		Height:     48,
		Camera:     &mvCam,
		ShowGrid:   false,
		ShowSky:    true,
		Background: defaultClearColor,
		Device:     kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("grid off render error = %v", err)
	}
	if bytes.Equal(imgGridOn.Pix, imgGridOff.Pix) {
		t.Fatal("expected toggling ground grid to change rendered pixels")
	}
}

func TestViewMountsSharedModelViewComponent(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)
	st.Device = DeviceCPU

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View(cx, st)
	}, nsgotest.Size(640, 480))
	app.Settle()

	if len(app.QueryMounted("id:kiln-preview-viewport")) != 1 {
		t.Fatal("expected shared modelview viewport to be mounted")
	}
	if len(app.QueryMounted("id:kiln-preview-viewport-still")) != 1 {
		t.Fatal("expected shared modelview still canvas to be mounted")
	}
	if len(app.QueryMounted("id:kiln-preview-toolbar")) != 1 {
		t.Fatal("expected kiln-preview toolbar to be mounted")
	}
	// Resting CPU mode holds zero GPU surfaces.
	if len(app.QueryMounted("id:kiln-preview-viewport-gpu")) != 0 {
		t.Fatal("expected zero GPU surfaces at rest")
	}

	// Exercise reload on mounted shared view.
	reloaded := loadTestCube(t)
	st.ApplyReload(reloaded)
	app.Settle()
	if len(app.QueryMounted("id:kiln-preview-viewport-still")) != 1 {
		t.Fatal("shared modelview still canvas disappeared after reload")
	}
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

	// Shared modelview still renderer should render the reloaded scene cleanly.
	mvCam := st.ToModelViewCamera()
	img, _, err := modelview.RenderSceneStill(optsAfter.Scene, modelview.StillOptions{
		Width:      64,
		Height:     48,
		Camera:     &mvCam,
		Shading:    toModelViewShading(optsAfter.Shading),
		ShowGrid:   optsAfter.ShowGrid,
		ShowSky:    true,
		Background: defaultClearColor,
		Device:     kiln.DeviceCPU,
	})
	if err != nil || img == nil {
		t.Fatalf("modelview.RenderSceneStill after reload: img=%v err=%v", img, err)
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

func loadMultiClipGLTF(t *testing.T) *loader.Asset {
	t.Helper()
	dir := t.TempDir()
	// Build a minimal valid glTF 2.0 with one triangle and two named animation clips ("idle", "walk").
	var bin bytes.Buffer
	writeFloats := func(vals ...float32) (off, length int) {
		off = bin.Len()
		for _, v := range vals {
			_ = binary.Write(&bin, binary.LittleEndian, v)
		}
		return off, bin.Len() - off
	}
	// 0: positions (3 vec3)
	posOff, posLen := writeFloats(
		0, 0, 0,
		1, 0, 0,
		0, 1, 0,
	)
	// 1: idle times (2 scalars: 0, 1.0)
	t0Off, t0Len := writeFloats(0, 1.0)
	// 2: idle translations (2 vec3)
	v0Off, v0Len := writeFloats(
		0, 0, 0,
		0, 0.5, 0,
	)
	// 3: walk times (2 scalars: 0, 2.0)
	t1Off, t1Len := writeFloats(0, 2.0)
	// 4: walk translations (2 vec3)
	v1Off, v1Len := writeFloats(
		0, 0, 0,
		1.0, 0, 0,
	)
	b64 := base64.StdEncoding.EncodeToString(bin.Bytes())
	gltfJSON := fmt.Sprintf(`{
  "asset": {"version": "2.0"},
  "scene": 0,
  "scenes": [{"nodes": [0]}],
  "nodes": [{"name": "hero", "mesh": 0}],
  "meshes": [{"primitives": [{"attributes": {"POSITION": 0}}]}],
  "buffers": [{"uri": "data:application/octet-stream;base64,%s", "byteLength": %d}],
  "bufferViews": [
    {"buffer": 0, "byteOffset": %d, "byteLength": %d},
    {"buffer": 0, "byteOffset": %d, "byteLength": %d},
    {"buffer": 0, "byteOffset": %d, "byteLength": %d},
    {"buffer": 0, "byteOffset": %d, "byteLength": %d},
    {"buffer": 0, "byteOffset": %d, "byteLength": %d}
  ],
  "accessors": [
    {"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": [0,0,0], "max": [1,1,0]},
    {"bufferView": 1, "componentType": 5126, "count": 2, "type": "SCALAR", "min": [0], "max": [1]},
    {"bufferView": 2, "componentType": 5126, "count": 2, "type": "VEC3"},
    {"bufferView": 3, "componentType": 5126, "count": 2, "type": "SCALAR", "min": [0], "max": [2]},
    {"bufferView": 4, "componentType": 5126, "count": 2, "type": "VEC3"}
  ],
  "animations": [
    {
      "name": "idle",
      "channels": [{"sampler": 0, "target": {"node": 0, "path": "translation"}}],
      "samplers": [{"input": 1, "output": 2, "interpolation": "LINEAR"}]
    },
    {
      "name": "walk",
      "channels": [{"sampler": 0, "target": {"node": 0, "path": "translation"}}],
      "samplers": [{"input": 3, "output": 4, "interpolation": "LINEAR"}]
    }
  ]
}`, b64, bin.Len(), posOff, posLen, t0Off, t0Len, v0Off, v0Len, t1Off, t1Len, v1Off, v1Len)

	p := filepath.Join(dir, "hero.gltf")
	if err := os.WriteFile(p, []byte(gltfJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	asset, err := loader.Load(p, "")
	if err != nil {
		t.Fatalf("loadMultiClipGLTF: %v", err)
	}
	return asset
}

func TestStateExpandedShadingAndMatCapCycling(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)

	// CycleShading walks through every mode in AllShadingModes and wraps.
	seen := make([]ShadingMode, 0, len(AllShadingModes))
	for range AllShadingModes {
		_, _, opts, _ := st.UISnapshot()
		seen = append(seen, opts.Shading)
		st.CycleShading()
	}
	if len(seen) != len(AllShadingModes) {
		t.Fatalf("seen %d shading modes, want %d", len(seen), len(AllShadingModes))
	}
	for i, want := range AllShadingModes {
		if seen[i] != want {
			t.Fatalf("cycle[%d] = %v, want %v", i, seen[i], want)
		}
	}
	_, _, optsWrapped, _ := st.UISnapshot()
	if optsWrapped.Shading != ShadingLit {
		t.Fatalf("expected CycleShading to wrap back to Lit, got %v", optsWrapped.Shading)
	}

	// SelectOrCycleMatCap switches to MatCap without advancing preset on first call,
	// then cycles clay -> pearl -> chrome -> normal -> clay.
	if got := st.SelectOrCycleMatCap(); got != MatCapClay {
		t.Fatalf("first SelectOrCycleMatCap = %q, want clay", got)
	}
	_, _, optsMC, _ := st.UISnapshot()
	if optsMC.Shading != ShadingMatCap || optsMC.MatCap != MatCapClay {
		t.Fatalf("expected ShadingMatCap/clay, got %v/%v", optsMC.Shading, optsMC.MatCap)
	}
	wantCycle := []MatCapPreset{MatCapPearl, MatCapChrome, MatCapNormal, MatCapClay}
	for _, want := range wantCycle {
		if got := st.SelectOrCycleMatCap(); got != want {
			t.Fatalf("SelectOrCycleMatCap = %q, want %q", got, want)
		}
	}
}

func TestStateOverlaysAndRenderHeadless(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)
	mvCam := st.ToModelViewCamera()

	if !st.ToggleWireframe() || !st.ToggleBounds() || !st.ToggleSkeleton() || !st.ToggleColliders() || !st.ToggleStats() {
		t.Fatal("expected all overlay toggles to turn on")
	}
	_, _, opts, _ := st.UISnapshot()
	if !opts.ShowWireframe || !opts.ShowBounds || !opts.ShowSkeleton || !opts.ShowColliders || !opts.ShowStats {
		t.Fatalf("unexpected overlay flags: %+v", opts)
	}

	// Wireframe-on-shaded and Bounds AABB overlays must visibly change rendered pixels.
	baseImg, _, err := modelview.RenderSceneStill(asset.Scene, modelview.StillOptions{
		Width:      64,
		Height:     48,
		Camera:     &mvCam,
		Shading:    modelview.ShadingLit,
		ShowGrid:   false,
		ShowSky:    true,
		Background: defaultClearColor,
		Device:     kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("base render: %v", err)
	}
	wireImg, _, err := modelview.RenderSceneStill(asset.Scene, modelview.StillOptions{
		Width:         64,
		Height:        48,
		Camera:        &mvCam,
		Shading:       modelview.ShadingLit,
		ShowWireframe: true,
		ShowGrid:      false,
		ShowSky:       true,
		Background:    defaultClearColor,
		Device:        kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("wireframe overlay render: %v", err)
	}
	if bytes.Equal(baseImg.Pix, wireImg.Pix) {
		t.Fatal("expected wireframe-on-shaded overlay to change rendered pixels")
	}
	boundsImg, _, err := modelview.RenderSceneStill(asset.Scene, modelview.StillOptions{
		Width:      64,
		Height:     48,
		Camera:     &mvCam,
		Shading:    modelview.ShadingLit,
		ShowBounds: true,
		ShowGrid:   false,
		ShowSky:    true,
		Background: defaultClearColor,
		Device:     kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("bounds overlay render: %v", err)
	}
	if bytes.Equal(baseImg.Pix, boundsImg.Pix) {
		t.Fatal("expected bounds AABB overlay to change rendered pixels")
	}
}

func TestStateTurntableStepping(t *testing.T) {
	st := NewState(loadTestCube(t))
	cam0, rev0, _ := st.Snapshot()

	// Stepping while disabled does nothing.
	if st.StepTurntable(500 * time.Millisecond) {
		t.Fatal("StepTurntable while off should return false")
	}
	if !st.ToggleTurntable() {
		t.Fatal("ToggleTurntable should enable turntable")
	}
	if !st.StepTurntable(time.Second) {
		t.Fatal("StepTurntable while on should return true")
	}
	cam1, rev1, _ := st.Snapshot()
	if rev1 <= rev0 {
		t.Fatalf("expected revision increment on turntable step, got %d -> %d", rev0, rev1)
	}
	wantYaw := cam0.Yaw + DefaultTurntableSpeed
	if math.Abs(float64(cam1.Yaw-wantYaw)) > 1e-4 {
		t.Fatalf("turntable yaw = %v, want %v", cam1.Yaw, wantYaw)
	}
	if cam1.Pitch != cam0.Pitch {
		t.Fatalf("turntable should only orbit around Y, pitch changed %v -> %v", cam0.Pitch, cam1.Pitch)
	}
	if st.ToggleTurntable() {
		t.Fatal("second ToggleTurntable should disable turntable")
	}
}

func TestStateMultiClipFrameStepAndSpeed(t *testing.T) {
	asset := loadMultiClipGLTF(t)
	st := NewState(asset)

	names := st.ClipNames()
	if len(names) != 2 || names[0] != "idle" || names[1] != "walk" {
		t.Fatalf("ClipNames() = %v, want [idle walk]", names)
	}
	_, _, _, p0 := st.UISnapshot()
	if p0.ClipName != "idle" || p0.ClipIndex != 0 || p0.ClipCount != 2 || p0.Speed != 1 {
		t.Fatalf("unexpected initial multi-clip snapshot: %+v", p0)
	}

	// NextClip / PrevClip switch clips and update duration.
	if !st.NextClip() {
		t.Fatal("NextClip returned false")
	}
	_, _, _, p1 := st.UISnapshot()
	if p1.ClipName != "walk" || p1.ClipIndex != 1 || p1.Duration != 2*time.Second {
		t.Fatalf("after NextClip: %+v", p1)
	}
	if !st.PrevClip() {
		t.Fatal("PrevClip returned false")
	}
	_, _, _, pBack := st.UISnapshot()
	if pBack.ClipName != "idle" || pBack.ClipIndex != 0 || pBack.Duration != time.Second {
		t.Fatalf("after PrevClip: %+v", pBack)
	}

	// Frame stepping works when paused, clamps to [0, Duration], and is ignored while playing.
	if !st.StepFrame(1) {
		t.Fatal("StepFrame(+1) while paused should succeed")
	}
	_, _, _, pStep1 := st.UISnapshot()
	if pStep1.Frame != 1 {
		t.Fatalf("Frame after StepFrame(+1) = %d, want 1", pStep1.Frame)
	}
	if !st.StepFrame(-1) {
		t.Fatal("StepFrame(-1) while paused should succeed")
	}
	_, _, _, pStep0 := st.UISnapshot()
	if pStep0.Frame != 0 || pStep0.Time != 0 {
		t.Fatalf("Frame/Time after StepFrame(-1) = %d/%v, want 0/0", pStep0.Frame, pStep0.Time)
	}

	// Playback speed cycling and scaled StepAnimation.
	wantSpeeds := []float64{2, 0.25, 0.5, 1}
	for _, ws := range wantSpeeds {
		if got := st.CyclePlaybackSpeed(); got != ws {
			t.Fatalf("CyclePlaybackSpeed = %v, want %v", got, ws)
		}
	}
	st.SetPlaybackSpeed(2)
	st.TogglePlayback()
	if st.StepFrame(1) {
		t.Fatal("StepFrame while playing should return false")
	}
	st.StepAnimation(100 * time.Millisecond)
	_, _, _, pFast := st.UISnapshot()
	if pFast.Time != 200*time.Millisecond {
		t.Fatalf("Time after 100ms at 2x speed = %v, want 200ms", pFast.Time)
	}
	// PauseAndStepFrame pauses playback and advances one frame.
	if !st.PauseAndStepFrame(1) {
		t.Fatal("PauseAndStepFrame(+1) returned false")
	}
	_, _, _, pPaused := st.UISnapshot()
	if pPaused.Playing {
		t.Fatal("PauseAndStepFrame should pause playback")
	}
	if pPaused.Frame != pFast.Frame+1 {
		t.Fatalf("Frame after PauseAndStepFrame(+1) = %d, want %d", pPaused.Frame, pFast.Frame+1)
	}
}

func TestStateStatsHUDFormatting(t *testing.T) {
	asset := loadMultiClipGLTF(t)
	st := NewState(asset)
	st.SelectOrCycleMatCap()
	st.CycleMatCap() // pearl
	st.ToggleWireframe()
	st.NextClip() // walk (2/2)
	st.StepFrame(3)
	st.SetPlaybackSpeed(0.5)

	hud := st.Stats().FormatHUD()
	for _, want := range []string{"1 tris", "1 objs", "MatCap (Pearl) +Wire", "Persp 40°", "walk (2/2)", "F3/60", "0.5x"} {
		if !strings.Contains(hud, want) {
			t.Errorf("Stats HUD missing %q:\n%s", want, hud)
		}
	}

	st.ToggleOrthographic()
	hudOrtho := st.Stats().FormatHUD()
	if !strings.Contains(hudOrtho, "Ortho") {
		t.Errorf("Stats HUD missing Ortho:\n%s", hudOrtho)
	}
}

func TestStateCaptureScreenshot(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)
	st.Device = DeviceCPU
	st.SetSize(64, 48)

	outDir := t.TempDir()
	path1, err := st.CaptureScreenshot(outDir)
	if err != nil {
		t.Fatalf("CaptureScreenshot: %v", err)
	}
	f, err := os.Open(path1)
	if err != nil {
		t.Fatalf("open screenshot %s: %v", path1, err)
	}
	img, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatalf("decode screenshot png: %v", err)
	}
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 {
		t.Fatalf("screenshot bounds = %v, want 64x48", img.Bounds())
	}
	if status := st.StatusSnapshot(); !strings.Contains(status, "Saved ") {
		t.Fatalf("StatusSnapshot = %q, want Saved ...", status)
	}

	// Capturing a second screenshot in the same directory does not clobber the first.
	path2, err := st.CaptureScreenshot(outDir)
	if err != nil {
		t.Fatalf("second CaptureScreenshot: %v", err)
	}
	if path2 == path1 {
		t.Fatalf("second screenshot overwrote first: %s", path2)
	}
}

func TestViewKeyboardShortcutsHeadless(t *testing.T) {
	asset := loadMultiClipGLTF(t)
	st := NewState(asset)
	st.Device = DeviceCPU

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View(cx, st)
	}, nsgotest.Size(1080, 720))
	app.Settle()

	// Overlays: w (wireframe), b (bounds), k (skeleton), c (colliders), i (stats HUD).
	app.Key("w")
	app.Key("b")
	app.Key("k")
	app.Key("c")
	app.Key("i")
	app.Settle()

	_, _, opts, _ := st.UISnapshot()
	if !opts.ShowWireframe || !opts.ShowBounds || !opts.ShowSkeleton || !opts.ShowColliders || !opts.ShowStats {
		t.Fatalf("keyboard overlay toggles failed: %+v", opts)
	}
	if len(app.QueryMounted("id:kiln-preview-stats-hud")) != 1 {
		t.Fatal("expected stats HUD overlay to mount after pressing i")
	}

	// Bottom view preset (7), ortho (o), turntable (t).
	app.Key("7")
	app.Key("o")
	app.Key("t")
	app.Settle()
	preset, ortho, optsCam, _ := st.UISnapshot()
	if preset != camera.PresetBottom || !ortho || !optsCam.Turntable {
		t.Fatalf("camera shortcuts failed: preset=%v ortho=%v turntable=%v", preset, ortho, optsCam.Turntable)
	}
	// Stop turntable before testing other shortcuts so RAF stops cleanly.
	app.Key("t")
	app.Settle()

	// Shading shortcuts: m (MatCap -> Pearl), u (UV), v (FaceOrientation), n (Normal), z (cycle).
	app.Key("m")
	app.Key("m")
	app.Settle()
	_, _, optsMC, _ := st.UISnapshot()
	if optsMC.Shading != ShadingMatCap || optsMC.MatCap != MatCapPearl {
		t.Fatalf("m shortcut: shading=%v matcap=%v, want MatCap/Pearl", optsMC.Shading, optsMC.MatCap)
	}
	app.Key("u")
	app.Settle()
	if _, _, o, _ := st.UISnapshot(); o.Shading != ShadingUV {
		t.Fatalf("u shortcut: shading=%v, want UV", o.Shading)
	}
	app.Key("v")
	app.Settle()
	if _, _, o, _ := st.UISnapshot(); o.Shading != ShadingFaceOrientation {
		t.Fatalf("v shortcut: shading=%v, want FaceOrientation", o.Shading)
	}
	app.Key("n")
	app.Settle()
	if _, _, o, _ := st.UISnapshot(); o.Shading != ShadingNormal {
		t.Fatalf("n shortcut: shading=%v, want Normal", o.Shading)
	}

	// Frame stepping (right / left) and clip switching (] / [).
	app.Key("right")
	app.Settle()
	if _, _, _, pl := st.UISnapshot(); pl.Frame != 1 {
		t.Fatalf("right arrow frame = %d, want 1", pl.Frame)
	}
	app.Key("left")
	app.Settle()
	if _, _, _, pl := st.UISnapshot(); pl.Frame != 0 {
		t.Fatalf("left arrow frame = %d, want 0", pl.Frame)
	}
	app.Key("]")
	app.Settle()
	if _, _, _, pl := st.UISnapshot(); pl.ClipName != "walk" {
		t.Fatalf("] shortcut clip = %q, want walk", pl.ClipName)
	}
	app.Key("[")
	app.Settle()
	if _, _, _, pl := st.UISnapshot(); pl.ClipName != "idle" {
		t.Fatalf("[ shortcut clip = %q, want idle", pl.ClipName)
	}
}

func TestViewPersistentLiveGPUAndShadingFallback(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)
	st.Device = DeviceAuto

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View(cx, st)
	}, nsgotest.Size(640, 480), nsgotest.ManualFrames())

	// On a GPU-capable window, kiln-preview stays on a persistent live gpu.View at rest.
	app.WaitUntil(5*time.Second, func() bool {
		return len(app.QueryMounted("id:kiln-preview-viewport-gpu")) == 1
	})
	app.FrameAt(time.Now())
	app.Settle()

	// Switching to CPU-only shading unmounts gpu.View.
	st.SetShading(ShadingMatCap)
	app.Settle()
	app.WaitUntil(5*time.Second, func() bool {
		return len(app.QueryMounted("id:kiln-preview-viewport-gpu")) == 0
	})

	// Switching back to GPU-capable shading remounts gpu.View persistently.
	st.SetShading(ShadingClay)
	app.Settle()
	app.WaitUntil(5*time.Second, func() bool {
		return len(app.QueryMounted("id:kiln-preview-viewport-gpu")) == 1
	})
}

func TestViewGestureDoesNotBounceCameraBack(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)
	st.Device = DeviceAuto

	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return View(cx, st)
	}, nsgotest.Size(640, 480), nsgotest.ManualFrames())
	app.WaitUntil(5*time.Second, func() bool {
		return len(app.QueryMounted("id:kiln-preview-viewport-gpu")) == 1
	})
	app.FrameAt(time.Now())
	app.Settle()

	camBefore, revBefore, _ := st.Snapshot()

	// Wheel gesture updates state once and must not bounce back via async cx.Post.
	app.Wheel("id:kiln-preview-viewport-input", core.Point{Y: -60}, core.Modifiers{})
	app.Settle()

	camAfterWheel, revAfterWheel, _ := st.Snapshot()
	if camAfterWheel.Distance >= camBefore.Distance {
		t.Fatalf("wheel did not zoom in: %v -> %v", camBefore.Distance, camAfterWheel.Distance)
	}
	if revAfterWheel != revBefore+1 {
		t.Fatalf("wheel bumped state revision by %d, want 1 (no feedback bounce)", revAfterWheel-revBefore)
	}

	// Non-stateful Settle passes must not change camera or revision.
	app.Settle()
	camSettled, revSettled, _ := st.Snapshot()
	if camSettled != camAfterWheel || revSettled != revAfterWheel {
		t.Fatalf("camera/rev drifted after settle: (%+v, %d) -> (%+v, %d)", camAfterWheel, revAfterWheel, camSettled, revSettled)
	}

	// Host-driven camera change (ResetCamera) still propagates cleanly.
	st.ResetCamera()
	app.Settle()
	camReset, _, _ := st.Snapshot()
	if camReset != st.Home {
		t.Fatalf("ResetCamera did not restore home camera: got %+v, want %+v", camReset, st.Home)
	}
}
