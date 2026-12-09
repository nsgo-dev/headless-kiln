package render

import (
	"errors"
	"image"
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"

	// The root nsgo package links NSGo's headless hardware GPU backend, as cmd/kiln does, so gpu.NewHardwareRenderer finds a GPU where the machine has one.
	_ "github.com/nsgo-dev/nsgo"
)

// requireHardwareGPU skips t on a machine, such as a CI runner, with no hardware GPU.
func requireHardwareGPU(t *testing.T) {
	t.Helper()
	r, err := gpu.NewHardwareRenderer(1, 1, gpu.FormatUndefined)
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
	old := newHardwareRenderer
	newHardwareRenderer = func(int, int, gpu.TextureFormat) (*gpu.HardwareRenderer, error) {
		return nil, gpu.Error{Code: gpu.ErrUnsupported, Message: "no hardware GPU device: simulated"}
	}
	t.Cleanup(func() { newHardwareRenderer = old })
}

func TestParseDevice(t *testing.T) {
	for in, want := range map[string]string{"": DeviceCPU, "cpu": DeviceCPU, "gpu": DeviceGPU, "auto": DeviceAuto} {
		if got, err := ParseDevice(in); err != nil || got != want {
			t.Errorf("ParseDevice(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseDevice("metal"); err == nil {
		t.Error("ParseDevice(metal) succeeded, want an error")
	}
	if _, err := NewSession(loadBasic(t), Options{W: 8, H: 8, Device: "vulkan"}); err == nil {
		t.Error("NewSession with Device vulkan succeeded, want an error")
	}
}

func TestDeviceDefaultsToCPU(t *testing.T) {
	s := newSession(t, loadBasic(t), Options{W: 16, H: 9})
	want := DeviceInfo{Requested: DeviceCPU, Device: DeviceCPU, Backend: BackendSoftware}
	if got := s.DeviceInfo(); got != want {
		t.Errorf("DeviceInfo = %+v, want %+v", got, want)
	}
	cam, _ := s.Camera()
	_, st, err := s.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	if st.Device != DeviceCPU || st.Backend != BackendSoftware {
		t.Errorf("Stats device = %q/%q, want cpu/software", st.Device, st.Backend)
	}
}

func TestDeviceGPUFailsWithoutHardware(t *testing.T) {
	withoutHardwareGPU(t)
	_, err := NewSession(loadBasic(t), Options{W: 16, H: 9, Device: DeviceGPU})
	if !errors.Is(err, ErrNoHardwareGPU) {
		t.Fatalf("NewSession(-device gpu) without a GPU = %v, want ErrNoHardwareGPU", err)
	}
}

func TestDeviceAutoFallsBackToCPU(t *testing.T) {
	withoutHardwareGPU(t)
	b := loadBasic(t)
	s := newSession(t, b, Options{W: 16, H: 9, Device: DeviceAuto, MSAA: 4})
	info := s.DeviceInfo()
	if info.Requested != DeviceAuto || info.Device != DeviceCPU || info.Backend != BackendSoftware || info.Fallback == "" {
		t.Fatalf("DeviceInfo = %+v, want auto falling back to cpu with a reason", info)
	}
	cam, _ := s.Camera()
	got, _, err := s.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	cpu := newSession(t, b, Options{W: 16, H: 9, MSAA: 4})
	cam, _ = cpu.Camera()
	want, _, err := cpu.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Pix) != string(want.Pix) {
		t.Error("auto falling back to cpu drew other pixels than cpu")
	}
}

// TestHardwareLinearFormatsFallBack keeps -format png16 and exr on the software GPU, as the hardware renderer reads back only 8-bit textures.
func TestHardwareLinearFormatsFallBack(t *testing.T) {
	requireHardwareGPU(t)
	for _, f := range []string{FormatPNG16, FormatEXR} {
		s := newSession(t, loadBasic(t), Options{W: 16, H: 9, Format: f, Device: DeviceGPU})
		if info := s.DeviceInfo(); info.Device != DeviceCPU || info.Fallback == "" {
			t.Errorf("-format %s DeviceInfo = %+v, want cpu with a reason", f, info)
		}
	}
}

func TestDeviceCPUShadingRecordsReason(t *testing.T) {
	s := newSession(t, loadBasic(t), Options{W: 16, H: 9, Device: DeviceGPU, Shading: ShadingMatcap})
	if info := s.DeviceInfo(); info.Device != DeviceCPU || info.Fallback == "" {
		t.Errorf("DeviceInfo = %+v, want cpu with a reason for -shading matcap", info)
	}
}

// TestHardwareMatchesSoftware renders the basic scene on both devices in each configuration kiln uses and holds the hardware frame close to the software one.
func TestHardwareMatchesSoftware(t *testing.T) {
	requireHardwareGPU(t)
	b := loadBasic(t)
	for _, tc := range []struct {
		name string
		o    Options
	}{
		{"png", Options{W: 64, H: 36, MSAA: 1}},
		{"msaa4", Options{W: 64, H: 36, MSAA: 4}},
		{"ss2", Options{W: 64, H: 36, SS: 2, MSAA: 1}},
		{"transparent-msaa4", Options{W: 64, H: 36, MSAA: 4, Transparent: true}},
		{"normal", Options{W: 64, H: 36, Shading: ShadingNormal}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hw := tc.o
			hw.Device = DeviceGPU
			hs := newSession(t, b, hw)
			if info := hs.DeviceInfo(); info.Device != DeviceGPU || info.Backend == BackendSoftware || info.Fallback != "" {
				t.Fatalf("DeviceInfo = %+v, want the hardware GPU", info)
			}
			ss := newSession(t, b, tc.o)
			hcam, _ := hs.Camera()
			himg, hst, err := hs.Frame(hcam)
			if err != nil {
				t.Fatalf("hardware Frame: %v", err)
			}
			if hst.Device != DeviceGPU {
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
			if _, err := hs.FramePass(hcam, PassDepth); err != nil {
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
