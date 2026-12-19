package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo/gpu"
)

// The cli test binary links no NSGo GPU backend (only cmd/kiln does), so gpu.NewHardwareRenderer fails here as on a machine without a GPU, and every test below sees that machine on every CI runner. Pixel tests rely on it: the default -device auto renders on the cpu here, and requireNoGPUBackend stops the package if a GPU backend gets linked.

// requireNoGPUBackend exits when the test binary can open a hardware renderer, which would move every test that leaves -device at auto onto the GPU.
func requireNoGPUBackend() {
	if r, err := gpu.NewHardwareRenderer(1, 1, gpu.FormatUndefined); err == nil {
		r.Close()
		fmt.Fprintln(os.Stderr, "the cli test binary links an NSGo GPU backend: tests that leave -device at auto would render on the GPU; pin them to -device cpu or drop the backend")
		os.Exit(1)
	}
}

func TestDeviceFlagDefaults(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    string
	}{
		{"render", rendercore.DeviceAuto},
		{"frames", rendercore.DeviceAuto},
		{"views", rendercore.DeviceAuto},
		{"inspect", rendercore.DeviceAuto},
		{"sprite", rendercore.DeviceCPU},
		{"turntable", rendercore.DeviceAuto},
		{"batch", rendercore.DeviceCPU},
		{"material", rendercore.DeviceAuto},
		{"preview", rendercore.DeviceAuto},
	} {
		cmd := lookup(tc.command)
		if cmd == nil {
			t.Fatalf("no command %q", tc.command)
		}
		fs := flag.NewFlagSet(tc.command, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		cmd.define(&app{}, fs)
		f := fs.Lookup("device")
		if f == nil {
			t.Errorf("kiln %s has no -device", tc.command)
			continue
		}
		if f.DefValue != tc.want {
			t.Errorf("kiln %s -device defaults to %q, want %q", tc.command, f.DefValue, tc.want)
		}
	}
}

func TestDeviceFlagRejectsUnknown(t *testing.T) {
	code, _, stderr := runCapture(t, "render", spinScene, "-device", "vulkan", "-o", filepath.Join(t.TempDir(), "r.png"))
	if code != ExitUsage || !strings.Contains(stderr, "-device must be auto, gpu or cpu") {
		t.Errorf("exit %d, stderr %q; want a usage error for -device vulkan", code, stderr)
	}
}

func TestRenderDeviceGPUFailsWithoutGPU(t *testing.T) {
	code, stdout, _ := runCapture(t, "render", spinScene, "-size", "32x18", "-device", "gpu", "-json", "-o", filepath.Join(t.TempDir(), "r.png"))
	if code != ExitFailed {
		t.Fatalf("exit %d, want %d", code, ExitFailed)
	}
	var doc struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode %q: %v", stdout, err)
	}
	if !strings.Contains(doc.Error, "-device gpu: no hardware GPU is available") {
		t.Errorf("error %q does not say there is no hardware GPU", doc.Error)
	}
}

func TestRenderRecordsDevice(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		device   string
		fallback bool
	}{
		{"default auto without a GPU", nil, rendercore.DeviceCPU, true},
		{"cpu", []string{"-device", "cpu"}, rendercore.DeviceCPU, false},
		{"pathtrace auto without a GPU", []string{"-renderer", "pathtrace", "-spp", "1", "-device", "auto"}, rendercore.DeviceCPU, true},
		{"auto without a GPU", []string{"-device", "auto"}, rendercore.DeviceCPU, true},
		{"gpu with -fast", []string{"-device", "gpu", "-fast"}, rendercore.DeviceCPU, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"render", spinScene, "-size", "32x18", "-json", "-o", filepath.Join(t.TempDir(), "r.png")}, tc.args...)
			code, stdout, stderr := runCapture(t, args...)
			if code != ExitOK {
				t.Fatalf("exit %d: %s %s", code, stdout, stderr)
			}
			var doc renderResult
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
				t.Fatal(err)
			}
			if doc.Device != tc.device || doc.DeviceBackend != rendercore.BackendSoftware || (doc.DeviceFallback != "") != tc.fallback {
				t.Errorf("device %q backend %q fallback %q; want %s, software, fallback %v", doc.Device, doc.DeviceBackend, doc.DeviceFallback, tc.device, tc.fallback)
			}
			// auto falls back silently; an explicit gpu that renders on the cpu says so.
			if warned := strings.Contains(stderr, "-device gpu renders on the cpu"); warned != (tc.args != nil && tc.args[1] == "gpu") {
				t.Errorf("stderr %q", stderr)
			}
		})
	}
}

func TestFramesManifestRecordsDevice(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := runCapture(t, "frames", spinScene, "-anim", spinAnim, "-size", "32x18", "-device", "auto", "-workers", "2", "-o", dir)
	if code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	m, err := mediacore.ReadManifest(filepath.Join(dir, mediacore.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	if m.Device != rendercore.DeviceCPU || m.DeviceBackend != rendercore.BackendSoftware || m.DeviceFallback == "" || m.Renderer != mediacore.Renderer {
		t.Errorf("manifest renderer %q device %q backend %q fallback %q; want nsgo-software on the cpu with a reason", m.Renderer, m.Device, m.DeviceBackend, m.DeviceFallback)
	}
}

func TestPinnedDeviceKeepsRunOnOneDevice(t *testing.T) {
	c := &common{device: rendercore.DeviceAuto}
	if got := c.sessionDevice(); got != rendercore.DeviceAuto {
		t.Fatalf("sessionDevice before pinning = %q, want auto", got)
	}
	c.pinDevice(rendercore.CPUDeviceInfo(rendercore.DeviceAuto, "no hardware GPU"))
	c.pinDevice(rendercore.DeviceInfo{Requested: rendercore.DeviceAuto, Device: rendercore.DeviceGPU})
	if got := c.sessionDevice(); got != rendercore.DeviceCPU {
		t.Errorf("sessionDevice after pinning = %q, want the first pinned device, cpu", got)
	}
	o := &outputFlags{}
	if got := o.sessionOptions(c).Device; got != rendercore.DeviceCPU {
		t.Errorf("replica session device = %q, want cpu", got)
	}
}

func TestGPUFramesUseOneReplica(t *testing.T) {
	in, err := loadRenderInputs(spinScene, &common{size: size{W: 32, H: 18}, ss: 1, fps: 12})
	if err != nil {
		t.Fatal(err)
	}
	o := &outputFlags{renderer: rendererRaster}
	c := &common{size: size{W: 32, H: 18}, ss: 1}
	c.pinDevice(rendercore.DeviceInfo{Requested: rendercore.DeviceGPU, Device: rendercore.DeviceGPU})
	if n := framesWorkers(0, in.sc, c, o, 24); n != 1 {
		t.Errorf("framesWorkers on the gpu = %d, want 1", n)
	}
	if n := framesWorkers(3, in.sc, c, o, 24); n != 3 {
		t.Errorf("framesWorkers on the gpu with -workers 3 = %d, want 3", n)
	}
}

func TestPathtraceRequiresRequestedGPU(t *testing.T) {
	code, stdout, stderr := runCapture(t, "render", spinScene, "-renderer", "pathtrace", "-spp", "1", "-size", "32x18", "-device", "gpu", "-json", "-o", filepath.Join(t.TempDir(), "r.png"))
	if code != ExitFailed || !strings.Contains(stdout, "-device gpu: no hardware GPU is available") {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
}
