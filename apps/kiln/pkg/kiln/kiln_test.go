package kiln_test

import (
	"bytes"
	"errors"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

const testSphereSceneYAML = `version: 4
name: TestSphere
environment:
  sky:
    kind: gradient
layers:
  - name: main
    objects:
      - id: cam
        posZ: 3
        camera:
          fov: 40
          current: true
      - id: sun
        rotX: -0.8
        light:
          kind: directional
          intensity: 3
      - id: ball
        mesh: sphere
`

const testAnimatedSceneYAML = `version: 4
name: AnimatedBox
environment:
  sky:
    kind: color
    color: "#182030"
  ambientIntensity: 0.4
layers:
  - name: main
    objects:
      - id: cam
        posZ: 4
        camera:
          fov: 40
          current: true
      - id: sun
        rotX: -0.7
        rotY: 0.5
        light:
          kind: directional
          intensity: 2.5
      - id: mover
        x: -0.8
        mesh: box
`

const testCutsceneYAML = `version: 2
kind: timeline
scene: anim.scene.yaml
length: 1s
tracks:
  - id: move_box
    kind: animation
    target: mover
    clips:
      - start: 0s
        duration: 1s
        animation: slide.animation.yaml
`

const testAnimationYAML = `type: animation
version: 1
name: Slide
length: 1
tracks:
  - property: x
    keys:
      - time: 0
        value: -0.8
      - time: 1
        value: 0.8
`

// minimalCubeOBJ is an off-center, ungrounded 2x4x2 cube spanning X:[1,3], Y:[2,6], Z:[3,5].
const minimalCubeOBJ = `v 1 2 3
v 3 2 3
v 3 6 3
v 1 6 3
v 1 2 5
v 3 2 5
v 3 6 5
v 1 6 5
f 1 2 3 4
f 5 8 7 6
f 1 5 6 2
f 2 6 7 3
f 3 7 8 4
f 4 8 5 1
`

func TestTransparentRender(t *testing.T) {
	fsys := fstest.MapFS{
		"scenes/sphere.scene.yaml": {Data: []byte(testSphereSceneYAML)},
	}
	sc, ds, err := kiln.LoadSceneFS(fsys, "scenes/sphere.scene.yaml", kiln.SceneOptions{})
	if err != nil {
		t.Fatalf("LoadSceneFS failed: %v", err)
	}
	if kiln.HasErrors(ds) {
		t.Fatalf("unexpected error diagnostics: %v", ds)
	}

	sOpaque, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 64, Height: 36, MSAA: 1, Device: kiln.DeviceCPU})
	if err != nil {
		t.Fatalf("NewSession opaque: %v", err)
	}
	defer sOpaque.Close()

	sTrans, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 64, Height: 36, MSAA: 4, Transparent: true, Device: kiln.DeviceCPU})
	if err != nil {
		t.Fatalf("NewSession transparent: %v", err)
	}
	defer sTrans.Close()

	imgOpaque, stO, err := sOpaque.RenderActive()
	if err != nil {
		t.Fatalf("RenderActive opaque: %v", err)
	}
	imgTrans, stT, err := sTrans.RenderActive()
	if err != nil {
		t.Fatalf("RenderActive transparent: %v", err)
	}
	if stO.Width != 64 || stO.Height != 36 || stT.MSAA != 4 || stT.Triangles == 0 {
		t.Fatalf("unexpected stats: opaque=%+v trans=%+v", stO, stT)
	}

	// Background corners must be exact transparent black (0, 0, 0, 0).
	for _, pt := range [][2]int{{0, 0}, {63, 0}, {0, 35}, {63, 35}} {
		if got := imgTrans.RGBAAt(pt[0], pt[1]); got != (color.RGBA{0, 0, 0, 0}) {
			t.Errorf("corner (%d,%d) = %v, want (0,0,0,0)", pt[0], pt[1], got)
		}
	}

	// Sphere center must be opaque and match opaque RGB.
	centerO := imgOpaque.RGBAAt(32, 18)
	centerT := imgTrans.RGBAAt(32, 18)
	if centerT.A != 255 {
		t.Fatalf("center alpha = %d, want 255", centerT.A)
	}
	if centerT != centerO {
		t.Errorf("center transparent=%v != opaque=%v", centerT, centerO)
	}

	// Premultiplied RGBA invariant: R, G, B <= A everywhere, with partial-alpha MSAA edges.
	partial := 0
	for y := range 36 {
		for x := range 64 {
			p := imgTrans.RGBAAt(x, y)
			if p.R > p.A || p.G > p.A || p.B > p.A {
				t.Fatalf("pixel (%d,%d) violates premultiplied invariant: %v", x, y, p)
			}
			if p.A > 0 && p.A < 255 {
				partial++
			}
		}
	}
	if partial == 0 {
		t.Errorf("expected partial-alpha MSAA edge pixels, got 0")
	}

	// Subsequent Render calls must return owned images without mutating previous results.
	savedPix := bytes.Clone(imgTrans.Pix)
	farCam := kiln.FreeCamera(kiln.Vec3{X: 0, Y: 0, Z: 10}, kiln.Vec3{}, 40, 64.0/36.0)
	img2, _, err := sTrans.Render(farCam)
	if err != nil {
		t.Fatalf("second Render: %v", err)
	}
	if bytes.Equal(img2.Pix, savedPix) {
		t.Errorf("expected different image from farther camera")
	}
	if !bytes.Equal(imgTrans.Pix, savedPix) {
		t.Errorf("previous rendered image buffer was mutated by subsequent Render call")
	}
}

func TestCutsceneSeekDeterminism(t *testing.T) {
	fsys := fstest.MapFS{
		"anim.scene.yaml":      {Data: []byte(testAnimatedSceneYAML)},
		"anim.cutscene.yaml":   {Data: []byte(testCutsceneYAML)},
		"slide.animation.yaml": {Data: []byte(testAnimationYAML)},
	}
	sc, ds, err := kiln.LoadSceneFS(fsys, "anim.scene.yaml", kiln.SceneOptions{})
	if err != nil || kiln.HasErrors(ds) {
		t.Fatalf("LoadSceneFS: err=%v ds=%v", err, ds)
	}
	cs, cds, err := kiln.LoadCutsceneFS(fsys, "anim.cutscene.yaml", sc, kiln.CutsceneOptions{
		FPS:    10,
		Loop:   true,
		Aspect: 64.0 / 36.0,
	})
	if err != nil || kiln.HasErrors(cds) || cs == nil {
		t.Fatalf("LoadCutsceneFS: cs=%v err=%v ds=%v", cs, err, cds)
	}

	if cs.Length() != time.Second {
		t.Errorf("Length = %v, want 1s", cs.Length())
	}
	if !cs.Loop() {
		t.Errorf("Loop = false, want true")
	}
	if cs.FPS() != 10 || cs.Frames() != 10 || !cs.FramesExact() {
		t.Errorf("FPS=%d Frames=%d FramesExact=%v", cs.FPS(), cs.Frames(), cs.FramesExact())
	}
	if got := cs.FrameTime(6); got != 500*time.Millisecond {
		t.Errorf("FrameTime(6) = %v, want 500ms", got)
	}
	if by := cs.AnimatedBy("mover"); len(by) == 0 {
		t.Errorf("expected mover to be animated")
	}

	sess, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 64, Height: 36, MSAA: 1, Device: kiln.DeviceCPU})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()

	// Forward seeks.
	f0, _, err := sess.RenderCutscene(cs, 0)
	if err != nil {
		t.Fatalf("RenderCutscene(0): %v", err)
	}
	fMid, _, err := sess.RenderCutscene(cs, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("RenderCutscene(500ms): %v", err)
	}
	fEnd, _, err := sess.RenderCutscene(cs, time.Second)
	if err != nil {
		t.Fatalf("RenderCutscene(1s): %v", err)
	}

	if bytes.Equal(f0.Pix, fMid.Pix) || bytes.Equal(f0.Pix, fEnd.Pix) || bytes.Equal(fMid.Pix, fEnd.Pix) {
		t.Fatalf("expected animated box to produce distinct frames at 0s, 0.5s, and 1s")
	}

	// Out-of-order seeks must produce bit-identical pixels.
	fEnd2, _, err := sess.RenderCutscene(cs, time.Second)
	if err != nil {
		t.Fatalf("RenderCutscene(1s) repeat: %v", err)
	}
	f02, _, err := sess.RenderCutscene(cs, 0)
	if err != nil {
		t.Fatalf("RenderCutscene(0) repeat: %v", err)
	}
	fMid2, _, err := sess.RenderCutscene(cs, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("RenderCutscene(500ms) repeat: %v", err)
	}

	if !bytes.Equal(f0.Pix, f02.Pix) {
		t.Errorf("t=0s frame differed after out-of-order seek")
	}
	if !bytes.Equal(fMid.Pix, fMid2.Pix) {
		t.Errorf("t=0.5s frame differed after out-of-order seek")
	}
	if !bytes.Equal(fEnd.Pix, fEnd2.Pix) {
		t.Errorf("t=1s frame differed after out-of-order seek")
	}

	// Reset restores rest pose (matching t=0).
	cs.Reset()
	fReset, _, err := sess.RenderActive()
	if err != nil {
		t.Fatalf("RenderActive after Reset: %v", err)
	}
	if !bytes.Equal(f0.Pix, fReset.Pix) {
		t.Errorf("frame after Reset differed from rest pose at t=0")
	}
}

func TestProgrammaticCamerasAndOrbit(t *testing.T) {
	sc, ds, err := kiln.LoadSceneBytes("box.scene.yaml", []byte(testAnimatedSceneYAML), nil, kiln.SceneOptions{
		StudioLighting: true,
	})
	if err != nil || kiln.HasErrors(ds) {
		t.Fatalf("LoadSceneBytes: err=%v ds=%v", err, ds)
	}

	bounds, ok, err := sc.Bounds("")
	if err != nil || !ok {
		t.Fatalf("Bounds: ok=%v err=%v", ok, err)
	}

	const aspect = float32(64) / float32(36)
	sess, err := kiln.NewSession(sc, kiln.SessionOptions{
		Width:       64,
		Height:      36,
		MSAA:        1,
		Transparent: true,
		Device:      kiln.DeviceCPU,
	})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()

	// Programmatic orbit rendering at different azimuths.
	cam0 := kiln.OrbitCamera(bounds, 0, 20, 0, 40, aspect)
	cam90 := kiln.OrbitCamera(bounds, 90, 20, 0, 40, aspect)
	img0, _, err := sess.Render(cam0)
	if err != nil {
		t.Fatalf("Render orbit 0: %v", err)
	}
	img90, _, err := sess.Render(cam90)
	if err != nil {
		t.Fatalf("Render orbit 90: %v", err)
	}
	if bytes.Equal(img0.Pix, img90.Pix) {
		t.Errorf("expected orbit 0 deg and 90 deg renders to differ")
	}
	// Repeating orbit 0 must be deterministic.
	img0Again, _, err := sess.Render(cam0)
	if err != nil {
		t.Fatalf("Render orbit 0 again: %v", err)
	}
	if !bytes.Equal(img0.Pix, img0Again.Pix) {
		t.Errorf("orbit 0 deg render was not deterministic")
	}

	// Verify turntable, standard view, frame-on, free camera, look-at, focal length, and ortho orbit helpers.
	center := bounds.Center()
	helpers := []struct {
		name string
		cam  *kiln.Camera
	}{
		{"turntable", kiln.TurntableCamera(bounds, math.Pi/4, 0.3, 40, aspect)},
		{"view_iso", mustViewCamera(t, bounds, kiln.ViewIso, aspect)},
		{"view_front", mustViewCamera(t, bounds, kiln.ViewFront, aspect)},
		{"frame_on", kiln.FrameCameraOn(cam0, bounds, aspect)},
		{"free_focal", kiln.ApplyFocalLength(kiln.AimCameraAt(kiln.FreeCamera(kiln.Vec3{X: 2, Y: 1.5, Z: 3}, kiln.Vec3{}, 40, aspect), center), 50)},
		{"ortho_orbit", kiln.OrbitOrthoCamera(bounds, 45, 30, aspect)},
	}
	for _, h := range helpers {
		t.Run(h.name, func(t *testing.T) {
			if _, _, err := sess.Render(h.cam); err != nil {
				t.Fatalf("Render %s failed: %v", h.name, err)
			}
		})
	}
	if fov := kiln.FocalLengthToFOVDeg(50); fov <= 20 || fov >= 35 {
		t.Errorf("FocalLengthToFOVDeg(50) = %v, expected ~26.99 deg", fov)
	}
	if !kiln.ValidView(kiln.ViewIso) || kiln.ValidView("invalid") {
		t.Errorf("ValidView unexpected result")
	}
}

func mustViewCamera(t *testing.T, bounds kiln.AABB, view string, aspect float32) *kiln.Camera {
	t.Helper()
	cam, err := kiln.ViewCamera(bounds, view, aspect)
	if err != nil {
		t.Fatalf("ViewCamera(%q): %v", view, err)
	}
	return cam
}

func TestLoadModel(t *testing.T) {
	// Test LoadModelFS with an in-memory .obj model.
	fsys := fstest.MapFS{
		"assets/pillar.obj": {Data: []byte(minimalCubeOBJ)},
	}
	sc, ds, err := kiln.LoadModelFS(fsys, "assets/pillar.obj", kiln.ModelOptions{
		NormalizeSize:  2.0,
		StudioLighting: true,
	})
	if err != nil || kiln.HasErrors(ds) {
		t.Fatalf("LoadModelFS: err=%v ds=%v", err, ds)
	}

	bounds, ok, err := sc.Bounds("")
	if err != nil || !ok {
		t.Fatalf("Bounds: ok=%v err=%v", ok, err)
	}
	sz := bounds.Size()
	maxDim := math.Max(float64(sz.X), math.Max(float64(sz.Y), float64(sz.Z)))
	if math.Abs(maxDim-2.0) > 0.02 {
		t.Errorf("normalized max dimension = %v, want ~2.0 (size=%v)", maxDim, sz)
	}
	if math.Abs(float64(bounds.Min.Y)) > 0.02 {
		t.Errorf("grounded Min.Y = %v, want ~0", bounds.Min.Y)
	}
	center := bounds.Center()
	if math.Abs(float64(center.X)) > 0.02 || math.Abs(float64(center.Z)) > 0.02 {
		t.Errorf("centered XZ = (%v, %v), want ~(0, 0)", center.X, center.Z)
	}

	sess, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 64, Height: 48, Transparent: true, MSAA: 1, Device: kiln.DeviceCPU})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()
	img, st, err := sess.RenderActive()
	if err != nil {
		t.Fatalf("RenderActive: %v", err)
	}
	if st.Triangles == 0 || img.RGBAAt(0, 0).A != 0 {
		t.Errorf("unexpected model render result: stats=%+v corner=%v", st, img.RGBAAt(0, 0))
	}

	// Test LoadModel from disk.
	tmp := t.TempDir()
	objPath := filepath.Join(tmp, "disk_pillar.obj")
	if err := os.WriteFile(objPath, []byte(minimalCubeOBJ), 0o644); err != nil {
		t.Fatalf("write temp obj: %v", err)
	}
	scDisk, dsDisk, err := kiln.LoadModel(objPath, kiln.ModelOptions{Floor: true})
	if err != nil || kiln.HasErrors(dsDisk) || scDisk.Built() == nil {
		t.Fatalf("LoadModel disk: err=%v ds=%v", err, dsDisk)
	}
}

func TestSceneOptionsAndErrors(t *testing.T) {
	// Invalid scene YAML returns ErrNotBuilt + error diagnostics.
	_, ds, err := kiln.LoadSceneBytes("bad.scene.yaml", []byte("version: 999\n"), nil, kiln.SceneOptions{})
	if !errors.Is(err, kiln.ErrNotBuilt) {
		t.Errorf("expected ErrNotBuilt, got %v", err)
	}
	if !kiln.HasErrors(ds) {
		t.Errorf("expected error diagnostics, got %v", ds)
	}

	// Hide all geometry -> ErrEmptyRender.
	sc, ds, err := kiln.LoadSceneBytes("sphere.scene.yaml", []byte(testSphereSceneYAML), nil, kiln.SceneOptions{
		Hide: []string{"ball"},
	})
	if err != nil || kiln.HasErrors(ds) {
		t.Fatalf("LoadSceneBytes with Hide: err=%v ds=%v", err, ds)
	}
	sess, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 32, Height: 32, Transparent: true, Device: kiln.DeviceCPU})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()
	_, _, err = sess.RenderActive()
	if !kiln.IsEmptyRender(err) {
		t.Errorf("expected ErrEmptyRender when geometry is hidden, got %v", err)
	}

	// Disk LoadScene + LoadCutscene on the repository's pelican example.
	pelicanScene := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	pelicanCutscene := filepath.Join("..", "..", "examples", "pelican", "pelican.cutscene.yaml")
	psc, pds, err := kiln.LoadScene(pelicanScene, kiln.SceneOptions{})
	if err != nil || kiln.HasErrors(pds) {
		t.Fatalf("LoadScene pelican: err=%v ds=%v", err, pds)
	}
	pcs, pcds, err := kiln.LoadCutscene(pelicanCutscene, psc, kiln.CutsceneOptions{Loop: true})
	if err != nil || kiln.HasErrors(pcds) || pcs == nil {
		t.Fatalf("LoadCutscene pelican: err=%v ds=%v", err, pcds)
	}
	if pcs.Length() <= 0 {
		t.Errorf("expected positive pelican cutscene length, got %v", pcs.Length())
	}
}

// TestSessionDevice checks that sessions default to DeviceAuto and record why it fell back: this test binary links no NSGo GPU backend, so auto renders on the CPU here on every machine.
func TestSessionDevice(t *testing.T) {
	sc, ds, err := kiln.LoadSceneFS(fstest.MapFS{"s.scene.yaml": {Data: []byte(testSphereSceneYAML)}}, "s.scene.yaml", kiln.SceneOptions{})
	if err != nil || kiln.HasErrors(ds) {
		t.Fatalf("LoadSceneFS: %v %v", err, ds)
	}
	for _, tc := range []struct {
		device, want string
		fallback     bool
	}{
		{"", kiln.DeviceAuto, true},
		{kiln.DeviceCPU, kiln.DeviceCPU, false},
	} {
		sess, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 16, Height: 9, Device: tc.device})
		if err != nil {
			t.Fatalf("NewSession(Device %q): %v", tc.device, err)
		}
		if got := sess.Options().Device; got != tc.want {
			t.Errorf("Device %q: Options().Device = %q, want %q", tc.device, got, tc.want)
		}
		// The pkg/kiln test binary does not import pkg/kiln/gpu, so auto falls back to the cpu and says there is no hardware GPU.
		if d := sess.Device(); d.Device != kiln.DeviceCPU || (d.Fallback != "") != tc.fallback || (tc.fallback && !strings.HasPrefix(d.Fallback, "no hardware GPU")) {
			t.Errorf("Device %q: Device() = %+v, want the cpu with fallback %v", tc.device, d, tc.fallback)
		}
		sess.Close()
	}
	if _, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 16, Height: 9, Device: kiln.DeviceGPU}); !errors.Is(err, kiln.ErrNoHardwareGPU) {
		t.Errorf("Device gpu without a backend: err %v, want ErrNoHardwareGPU", err)
	}
}
