package gpu_test

import (
	"errors"
	"runtime"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

const sphereScene = `version: 4
name: Sphere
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

// TestDeviceAutoRendersOnGPU checks that importing the package makes DeviceAuto sessions render on the hardware GPU where the machine has one, and skips on machines without one, such as GPU-less CI runners.
func TestDeviceAutoRendersOnGPU(t *testing.T) {
	r, err := gpu.NewHardwareRenderer(1, 1, gpu.FormatUndefined)
	if err != nil {
		var e gpu.Error
		linked := !errors.As(err, &e) || e.Cause != nil
		switch runtime.GOOS {
		case "darwin", "windows", "linux":
			if !linked && errors.Is(err, gpu.ErrUnsupported) {
				t.Fatalf("importing pkg/kiln/gpu linked no hardware GPU backend on %s: %v", runtime.GOOS, err)
			}
		}
		t.Skipf("no hardware GPU: %v", err)
	}
	// WARP behind a GPU-less Windows machine's Direct3D 11 adapter is no hardware GPU to kiln (https://github.com/nsgo-dev/nsgo/issues/3717).
	software := r.Device().Adapter().Description == "Microsoft Basic Render Driver"
	r.Close()

	sc, ds, err := kiln.LoadSceneFS(fstest.MapFS{"s.scene.yaml": {Data: []byte(sphereScene)}}, "s.scene.yaml", kiln.SceneOptions{})
	if err != nil || kiln.HasErrors(ds) {
		t.Fatalf("LoadSceneFS: %v %v", err, ds)
	}
	sess, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 16, Height: 9})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	defer sess.Close()
	if d := sess.Device(); software && (d.Device != kiln.DeviceCPU || d.Fallback == "") {
		t.Fatalf("DeviceAuto on the Microsoft Basic Render Driver: Device() = %+v, want the cpu with a reason", d)
	} else if !software && (d.Device != kiln.DeviceGPU || d.Fallback != "") {
		t.Fatalf("DeviceAuto with pkg/kiln/gpu imported: Device() = %+v, want the gpu", d)
	}
	img, _, err := sess.RenderActive()
	if err != nil {
		t.Fatalf("RenderActive: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 16 || b.Dy() != 9 {
		t.Errorf("frame is %v, want 16x9", b)
	}
}
