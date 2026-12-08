package viewport

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"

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

func TestSoftwareRendererHeadless(t *testing.T) {
	asset := loadTestCube(t)
	st := NewState(asset)
	sr := NewSoftwareRenderer(asset.Scene)
	defer func() { _ = sr.Close() }()

	cam, rev := st.SceneCamera(64, 48)
	img1, ver1, err := sr.Render(cam, rev, 64, 48)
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
	img2, ver2, err := sr.Render(cam, rev, 64, 48)
	if err != nil {
		t.Fatalf("cached SoftwareRenderer.Render error = %v", err)
	}
	if ver2 != ver1 || img2 != img1 {
		t.Fatalf("expected cached image for unchanged revision (ver %d vs %d)", ver1, ver2)
	}

	// Orbiting increments revision and produces a new frame version.
	st.OrbitPixels(30, 0)
	cam2, rev2 := st.SceneCamera(64, 48)
	_, ver3, err := sr.Render(cam2, rev2, 64, 48)
	if err != nil {
		t.Fatalf("SoftwareRenderer.Render after orbit error = %v", err)
	}
	if ver3 <= ver1 {
		t.Fatalf("expected incremented version after orbit, got %d -> %d", ver1, ver3)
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

	cam, rev := st.SceneCamera(64, 48)
	enc := dev.BeginEncoder()
	drew, err := gr.Render(enc, cam, rev, 64, 48)
	if err != nil {
		t.Fatalf("GPURenderer.Render: %v", err)
	}
	if !drew {
		t.Fatal("expected first frame to draw")
	}
	dev.Submit(enc.Finish())

	// Unchanged revision should skip redundant recording.
	enc2 := dev.BeginEncoder()
	drew2, err := gr.Render(enc2, cam, rev, 64, 48)
	if err != nil {
		t.Fatalf("GPURenderer.Render cached: %v", err)
	}
	if drew2 {
		t.Fatal("expected unchanged frame to skip recording")
	}
}
