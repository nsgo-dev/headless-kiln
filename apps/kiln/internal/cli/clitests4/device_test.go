package clitests4

import (
	"encoding/json"
	"flag"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo/gpu"
)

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
		cmd := cliassetgraph.Lookup(tc.command)
		if cmd == nil {
			t.Fatalf("no command %q", tc.command)
		}
		fs := flag.NewFlagSet(tc.command, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		cmd.Define(&cliassemble2.App{}, fs)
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
	code, _, stderr := clitest1.RunCapture(t, "render", clitest1.SpinScene, "-device", "vulkan", "-o", filepath.Join(t.TempDir(), "r.png"))
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-device must be auto, gpu or cpu") {
		t.Errorf("exit %d, stderr %q; want a usage error for -device vulkan", code, stderr)
	}
}

func TestRenderDeviceGPUFailsWithoutGPU(t *testing.T) {
	code, stdout, _ := clitest1.RunCapture(t, "render", clitest1.SpinScene, "-size", "32x18", "-device", "gpu", "-json", "-o", filepath.Join(t.TempDir(), "r.png"))
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d, want %d", code, clicore.ExitFailed)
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
			args := append([]string{"render", clitest1.SpinScene, "-size", "32x18", "-json", "-o", filepath.Join(t.TempDir(), "r.png")}, tc.args...)
			code, stdout, stderr := clitest1.RunCapture(t, args...)
			if code != clicore.ExitOK {
				t.Fatalf("exit %d: %s %s", code, stdout, stderr)
			}
			var doc climesh.RenderResult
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
	code, stdout, stderr := clitest1.RunCapture(t, "frames", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-size", "32x18", "-device", "auto", "-workers", "2", "-o", dir)
	if code != clicore.ExitOK {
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
	c := &clicore.Common{Device: rendercore.DeviceAuto}
	if got := c.SessionDevice(); got != rendercore.DeviceAuto {
		t.Fatalf("sessionDevice before pinning = %q, want auto", got)
	}
	c.PinDevice(rendercore.CPUDeviceInfo(rendercore.DeviceAuto, "no hardware GPU"))
	c.PinDevice(rendercore.DeviceInfo{Requested: rendercore.DeviceAuto, Device: rendercore.DeviceGPU})
	if got := c.SessionDevice(); got != rendercore.DeviceCPU {
		t.Errorf("sessionDevice after pinning = %q, want the first pinned device, cpu", got)
	}
	o := &climesh.OutputFlags{}
	if got := o.SessionOptions(c).Device; got != rendercore.DeviceCPU {
		t.Errorf("replica session device = %q, want cpu", got)
	}
}

func TestGPUFramesUseOneReplica(t *testing.T) {
	in, err := cliassemble2.LoadRenderInputs(clitest1.SpinScene, &clicore.Common{Size: clicore.Size{W: 32, H: 18}, Ss: 1, Fps: 12})
	if err != nil {
		t.Fatal(err)
	}
	o := &climesh.OutputFlags{Renderer: climesh.RendererRaster}
	c := &clicore.Common{Size: clicore.Size{W: 32, H: 18}, Ss: 1}
	c.PinDevice(rendercore.DeviceInfo{Requested: rendercore.DeviceGPU, Device: rendercore.DeviceGPU})
	if n := clidraw.FramesWorkers(0, in.Sc, c, o, 24); n != 1 {
		t.Errorf("framesWorkers on the gpu = %d, want 1", n)
	}
	if n := clidraw.FramesWorkers(3, in.Sc, c, o, 24); n != 3 {
		t.Errorf("framesWorkers on the gpu with -workers 3 = %d, want 3", n)
	}
}

// TestPathFallbackKeepsRunOnCPU checks that once NSGo Game path-traces a frame on the CPU instead of the GPU the run opened, the rest of it stays there and records why.
func TestPathFallbackKeepsRunOnCPU(t *testing.T) {
	c := &clicore.Common{Device: rendercore.DeviceGPU, PathDevice: &gpu.HardwareRenderer{}}
	opened := rendercore.DeviceInfo{Requested: rendercore.DeviceGPU, Device: rendercore.DeviceGPU}
	c.PinDevice(opened)
	var heard rendercore.DeviceInfo
	c.DeviceChanged = func(info rendercore.DeviceInfo) { heard = info }
	why := lightbake.CameraFallback{Reason: "fog", Feature: "fog"}
	c.PathFallback(why)
	want := rendercore.PathTracerFallback(rendercore.DeviceGPU, why)
	if c.PathDevice != nil || *c.Pinned != want || heard != want || c.SessionDevice() != rendercore.DeviceCPU {
		t.Errorf("after the fallback: path device %v, pinned %+v, heard %+v, sessions on %q", c.PathDevice, *c.Pinned, heard, c.SessionDevice())
	}
	if opened.Device != rendercore.DeviceGPU {
		t.Error("the fallback changed the DeviceInfo the run was pinned with")
	}
}

func TestPathtraceRequiresRequestedGPU(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "render", clitest1.SpinScene, "-renderer", "pathtrace", "-spp", "1", "-size", "32x18", "-device", "gpu", "-json", "-o", filepath.Join(t.TempDir(), "r.png"))
	if code != clicore.ExitFailed || !strings.Contains(stdout, "-device gpu: no hardware GPU is available") {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
}
