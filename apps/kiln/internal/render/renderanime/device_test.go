package renderanime

import (
	"bytes"
	"errors"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
	"image"
	imagepng "image/png"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/lightcookie"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// requireHardwareGPU skips t on a machine, such as a CI runner, with no hardware GPU.
func requireHardwareGPU(t *testing.T) {
	t.Helper()
	r, err := rendercore.NewHardwareRenderer(1, 1, gpu.FormatUndefined)
	if errors.Is(err, gpu.ErrUnsupported) {
		t.Skipf("no hardware GPU: %v", err)
	}
	if err != nil {
		t.Fatalf("NewHardwareRenderer: %v", err)
	}
	r.Close()
}

// withoutHardwareGPU makes the hardware renderer's constructor fail as it does on a machine with no GPU.
func withoutHardwareGPU(t *testing.T) {
	t.Helper()
	old := rendercore.NewHardwareRenderer
	rendercore.NewHardwareRenderer = func(int, int, gpu.TextureFormat) (*gpu.HardwareRenderer, error) {
		return nil, gpu.Error{Code: gpu.ErrUnsupported, Message: "no hardware GPU device: simulated"}
	}
	oldCompute := rendercore.NewComputeRenderer
	rendercore.NewComputeRenderer = func() (*gpu.HardwareRenderer, error) {
		return nil, gpu.Error{Code: gpu.ErrUnsupported, Message: "no hardware GPU device: simulated"}
	}
	t.Cleanup(func() { rendercore.NewHardwareRenderer, rendercore.NewComputeRenderer = old, oldCompute })
}

func TestParseDevice(t *testing.T) {
	for in, want := range map[string]string{"": rendercore.DeviceCPU, "cpu": rendercore.DeviceCPU, "gpu": rendercore.DeviceGPU, "auto": rendercore.DeviceAuto} {
		if got, err := rendercore.ParseDevice(in); err != nil || got != want {
			t.Errorf("ParseDevice(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := rendercore.ParseDevice("metal"); err == nil {
		t.Error("ParseDevice(metal) succeeded, want an error")
	}
	if _, err := NewSession(loadBasic(t), rendercore.Options{W: 8, H: 8, Device: "vulkan"}); err == nil {
		t.Error("NewSession with Device vulkan succeeded, want an error")
	}
}

func TestDeviceDefaultsToCPU(t *testing.T) {
	s := newSession(t, loadBasic(t), rendercore.Options{W: 16, H: 9})
	want := rendercore.DeviceInfo{Requested: rendercore.DeviceCPU, Device: rendercore.DeviceCPU, Backend: rendercore.BackendSoftware}
	if got := s.DeviceInfo(); got != want {
		t.Errorf("DeviceInfo = %+v, want %+v", got, want)
	}
	cam, _ := s.Camera()
	_, st, err := s.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	if st.Device != rendercore.DeviceCPU || st.Backend != rendercore.BackendSoftware {
		t.Errorf("Stats device = %q/%q, want cpu/software", st.Device, st.Backend)
	}
}

func TestDeviceGPUFailsWithoutHardware(t *testing.T) {
	withoutHardwareGPU(t)
	_, err := NewSession(loadBasic(t), rendercore.Options{W: 16, H: 9, Device: rendercore.DeviceGPU})
	if !errors.Is(err, rendercore.ErrNoHardwareGPU) {
		t.Fatalf("NewSession(-device gpu) without a GPU = %v, want ErrNoHardwareGPU", err)
	}
}

func TestDeviceAutoFallsBackToCPU(t *testing.T) {
	withoutHardwareGPU(t)
	b := loadBasic(t)
	s := newSession(t, b, rendercore.Options{W: 16, H: 9, Device: rendercore.DeviceAuto, MSAA: 4})
	info := s.DeviceInfo()
	if info.Requested != rendercore.DeviceAuto || info.Device != rendercore.DeviceCPU || info.Backend != rendercore.BackendSoftware || info.Fallback == "" {
		t.Fatalf("DeviceInfo = %+v, want auto falling back to cpu with a reason", info)
	}
	cam, _ := s.Camera()
	got, _, err := s.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	cpu := newSession(t, b, rendercore.Options{W: 16, H: 9, MSAA: 4})
	cam, _ = cpu.Camera()
	want, _, err := cpu.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Pix) != string(want.Pix) {
		t.Error("auto falling back to cpu drew other pixels than cpu")
	}
}

func TestDeviceAutoFallbackDropsAutoMSAAFromScene(t *testing.T) {
	withoutHardwareGPU(t)
	data := `version: 4
name: AutoMSAAFallback
environment:
  antialiasing: msaa4x
layers:
  - name: main
    objects:
      - id: cam
        posZ: 4
        camera:
          fov: 45
          current: true
      - id: sun
        rotX: -0.9
        light:
          kind: directional
          intensity: 3
      - id: box
        csg:
          shape: box
          size: [1, 1, 1]
`
	b := buildScene(t, []byte(data), "auto_msaa.scene.yaml")

	// DeviceAuto with MSAA 0 (auto from scene) drops to MSAA 1 on CPU fallback.
	autoSess := newSession(t, b, rendercore.Options{W: 16, H: 9, Device: rendercore.DeviceAuto})
	if info := autoSess.DeviceInfo(); info.Device != rendercore.DeviceCPU || info.Fallback == "" {
		t.Fatalf("DeviceInfo = %+v, want cpu fallback with reason", info)
	}
	if got := autoSess.Options().MSAA; got != 1 {
		t.Fatalf("DeviceAuto fallback auto MSAA = %d, want 1", got)
	}

	// Explicit DeviceCPU preserves explicit MSAA 4 and scene-authored MSAA 4.
	cpuExplicit := newSession(t, b, rendercore.Options{W: 16, H: 9, Device: rendercore.DeviceCPU, MSAA: 4})
	if got := cpuExplicit.Options().MSAA; got != 4 {
		t.Fatalf("DeviceCPU explicit MSAA = %d, want 4", got)
	}
	cpuFromScene := newSession(t, b, rendercore.Options{W: 16, H: 9, Device: rendercore.DeviceCPU})
	if got := cpuFromScene.Options().MSAA; got != 4 {
		t.Fatalf("DeviceCPU scene MSAA = %d, want 4", got)
	}
}

func TestDeviceCPUShadingRecordsReason(t *testing.T) {
	s := newSession(t, loadBasic(t), rendercore.Options{W: 16, H: 9, Device: rendercore.DeviceGPU, Shading: rendercore.ShadingMatcap})
	if info := s.DeviceInfo(); info.Device != rendercore.DeviceCPU || info.Fallback == "" {
		t.Errorf("DeviceInfo = %+v, want cpu with a reason for -shading matcap", info)
	}
}

// TestHardwareMatchesSoftware renders the basic scene on both devices in each configuration kiln uses and holds the hardware frame close to the software one.
func TestHardwareMatchesSoftware(t *testing.T) {
	requireHardwareGPU(t)
	b := loadBasic(t)
	for _, tc := range []struct {
		name string
		o    rendercore.Options
	}{
		{"png", rendercore.Options{W: 64, H: 36, MSAA: 1}},
		{"msaa4", rendercore.Options{W: 64, H: 36, MSAA: 4}},
		{"ss2", rendercore.Options{W: 64, H: 36, SS: 2, MSAA: 1}},
		{"transparent-msaa4", rendercore.Options{W: 64, H: 36, MSAA: 4, Transparent: true}},
		{"normal", rendercore.Options{W: 64, H: 36, Shading: rendercore.ShadingNormal}},
		{"png16", rendercore.Options{W: 64, H: 36, Format: rendercore.FormatPNG16}},
		{"exr", rendercore.Options{W: 64, H: 36, Format: rendercore.FormatEXR}},
		{"hdr", rendercore.Options{W: 64, H: 36, Format: rendercore.FormatHDR}},
		{"falsecolor", rendercore.Options{W: 64, H: 36, ToneMap: rendercore.ToneMapFalseColor}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hw := tc.o
			hw.Device = rendercore.DeviceGPU
			hs := newSession(t, b, hw)
			if info := hs.DeviceInfo(); info.Device != rendercore.DeviceGPU || info.Backend == "" || info.Backend == rendercore.BackendSoftware || info.Fallback != "" {
				t.Fatalf("DeviceInfo = %+v, want the hardware GPU", info)
			}
			ss := newSession(t, b, tc.o)
			hcam, _ := hs.Camera()
			himg, hst, err := hs.Frame(hcam)
			if err != nil {
				t.Fatalf("hardware Frame: %v", err)
			}
			if hst.Device != rendercore.DeviceGPU {
				t.Errorf("Stats.Device = %q, want gpu", hst.Device)
			}
			scam, _ := ss.Camera()
			simg, _, err := ss.Frame(scam)
			if err != nil {
				t.Fatalf("software Frame: %v", err)
			}
			if ratio := offRatio(himg, simg, 24); ratio > 0.05 {
				t.Errorf("%.1f%% of the hardware pixels differ from the software ones by more than 24", ratio*100)
			}
			if _, err := hs.FramePass(hcam, renderpasses.PassDepth); err != nil {
				t.Errorf("hardware depth pass: %v", err)
			}
		})
	}
}

// offRatio is the fraction of pixels of a and b, the same size, with a channel further apart than tol.
func offRatio(a, b *image.RGBA, tol int) float64 {
	off := 0
	for i := 0; i < len(a.Pix); i += 4 {
		for c := range 4 {
			d := int(a.Pix[i+c]) - int(b.Pix[i+c])
			if d > tol || d < -tol {
				off++
				break
			}
		}
	}
	return float64(off) / float64(len(a.Pix)/4)
}

// projectorScene is a spot light projecting cookies/window.png, when projector is set, onto a floor seen from straight above.
func projectorScene(t *testing.T, projector bool) *scenemodel.Built {
	t.Helper()
	c, err := lightcookie.Generate(lightcookie.Options{Preset: "window", Kind: lightcookie.KindSpot, Size: 64, Border: lightcookie.DefaultBorder})
	if err != nil {
		t.Fatal(err)
	}
	var png bytes.Buffer
	if err := imagepng.Encode(&png, c.Spot); err != nil {
		t.Fatal(err)
	}
	proj := ""
	if projector {
		proj = "\n          projector: cookies/window.png"
	}
	src := `version: 4
layers:
  - name: world
    objects:
      - id: floor
        scaleX: 8
        scaleZ: 8
        mesh: plane
      - id: spot
        "y": 4
        rotX: -1.5707964
        light:
          kind: spot
          intensity: 14
          range: 12
          outerCone: 35` + proj + `
      - id: cam
        "y": 8
        rotX: -1.5707964
        camera:
          projection: orthographic
          orthoHeight: 6
          current: true
`
	doc, err := sceneformat.ParseWith([]byte(src), sceneformat.ParseOptions{File: "projector.scene.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(fstest.MapFS{"cookies/window.png": {Data: png.Bytes()}}))
	if err != nil {
		t.Fatal(err)
	}
	return built
}

// TestHardwareProjectsSpotCookie holds a spot light's projector cookie on the hardware GPU to the software GPU's frame, and requires the cookie to change the frame.
func TestHardwareProjectsSpotCookie(t *testing.T) {
	requireHardwareGPU(t)
	frame := func(b *scenemodel.Built, device string) *image.RGBA {
		t.Helper()
		s := newSession(t, b, rendercore.Options{W: 64, H: 36, MSAA: 1, Device: device})
		if info := s.DeviceInfo(); info.Device != device || info.Fallback != "" {
			t.Fatalf("DeviceInfo = %+v, want %s", info, device)
		}
		cam, _ := s.Camera()
		img, _, err := s.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	lit := projectorScene(t, true)
	hw := frame(lit, rendercore.DeviceGPU)
	if ratio := offRatio(hw, frame(lit, rendercore.DeviceCPU), 24); ratio > 0.05 {
		t.Errorf("%.1f%% of the hardware pixels differ from the software ones by more than 24", ratio*100)
	}
	plain := frame(projectorScene(t, false), rendercore.DeviceGPU)
	if ratio := offRatio(hw, plain, 12); ratio < 0.03 {
		t.Errorf("the cookie changed only %.1f%% of the hardware pixels by more than 12", ratio*100)
	}
}

// TestPathTraceProjectsSpotCookie requires a spot light's projector cookie to shape the light -renderer pathtrace draws, as the rasterizer's does: lightbake masks the cone by the window's frame.
func TestPathTraceProjectsSpotCookie(t *testing.T) {
	render := func(projector bool) []float64 {
		t.Helper()
		b := projectorScene(t, projector)
		ci, err := lightbake.RenderCamera(b, b.Cameras[0].SceneCamera(1), lightbake.CameraRenderOptions{Width: 24, Height: 24, Samples: 4, DirectOnly: true, Seed: 1})
		if err != nil {
			t.Fatal(err)
		}
		out := make([]float64, len(ci.Pix))
		for i, p := range ci.Pix {
			out[i] = float64(p.X + p.Y + p.Z)
		}
		return out
	}
	lit, plain := render(true), render(false)
	darker := 0
	for i := range lit {
		if lit[i] < 0.5*plain[i] {
			darker++
		}
	}
	if darker < len(lit)/20 {
		t.Errorf("the cookie darkened only %d of %d path-traced pixels", darker, len(lit))
	}
}
