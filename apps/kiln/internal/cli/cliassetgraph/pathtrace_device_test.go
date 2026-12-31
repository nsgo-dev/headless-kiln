package cliassetgraph_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// TestPathtraceReportsDevice checks that a path-traced render says which device traced it: the GPU for a scene its shader can draw, and the CPU, with the reason, for glass with -transmissive-shadows, which it cannot.
func TestPathtraceReportsDevice(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, "materials"), os.DirFS("../testdata/materials")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"spin.scene.yaml", "spin.animation.yaml", "spin.cutscene.yaml"} {
		data, err := os.ReadFile(filepath.Join("../testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scenePath := filepath.Join(dir, "spin.scene.yaml")
	render := func(device string, args ...string) (climesh.RenderResult, string) {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"render", scenePath, "-renderer", "pathtrace", "-spp", "2", "-size", "32x18", "-device", device, "-json", "-o", filepath.Join(dir, "r.png")}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("-device %s: exit %d: %s %s", device, code, stdout, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc, stderr
	}
	doc, stderr := render(rendercore.DeviceAuto)
	if doc.Device != rendercore.DeviceGPU {
		t.Skipf("no hardware GPU with ray queries path-traces: %s", doc.DeviceFallback)
	}
	if doc.DeviceFallback != "" || doc.GPUReadbacks == 0 || strings.Contains(stderr, "renders on the cpu") {
		t.Errorf("-device auto: fallback %q after %d readbacks, stderr %q", doc.DeviceFallback, doc.GPUReadbacks, stderr)
	}

	glass := "type: material\nversion: 1\nname: Glass\ntransmission: 1\nroughness: 0\n"
	if err := os.WriteFile(filepath.Join(dir, "materials", "red.material.yaml"), []byte(glass), 0o644); err != nil {
		t.Fatal(err)
	}
	const flag, reason = "-transmissive-shadows", "transmissive shadows"
	for _, device := range []string{rendercore.DeviceAuto, rendercore.DeviceGPU} {
		doc, stderr := render(device, flag)
		if doc.Device != rendercore.DeviceCPU || doc.DeviceBackend != rendercore.BackendSoftware || !strings.Contains(doc.DeviceFallback, reason) || doc.GPUReadbacks != 0 {
			t.Errorf("-device %s %s: device %q, backend %q, fallback %q, %d readbacks; want the cpu and the reason", device, flag, doc.Device, doc.DeviceBackend, doc.DeviceFallback, doc.GPUReadbacks)
		}
		if warned := strings.Contains(stderr, "-device gpu renders on the cpu: "+doc.DeviceFallback); warned != (device == rendercore.DeviceGPU) {
			t.Errorf("-device %s %s: stderr %q", device, flag, stderr)
		}
	}
	frames := filepath.Join(dir, "frames")
	if code, stdout, stderr := clitest1.RunCapture(t, "frames", scenePath, "-anim", filepath.Join(dir, "spin.cutscene.yaml"), "-fps", "8", "-renderer", "pathtrace", "-spp", "1", "-size", "32x18", flag, "-o", frames); code != clicore.ExitOK {
		t.Fatalf("frames: exit %d: %s %s", code, stdout, stderr)
	}
	m, err := mediacore.ReadManifest(filepath.Join(frames, mediacore.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	if m.Device != rendercore.DeviceCPU || !strings.Contains(m.DeviceFallback, reason) {
		t.Errorf("frames manifest: device %q, fallback %q; want the cpu and the reason", m.Device, m.DeviceFallback)
	}
}
