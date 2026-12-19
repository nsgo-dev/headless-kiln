package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"strings"
)

// Why a render that could take -device gpu runs on the cpu.
const (
	reasonFast = "-fast is kiln's CPU tile rasterizer"
	reason2D   = "2D scenes render with NSGo Game's CPU canvas rasterizer"
)

// deviceDoc records the device that rendered in render -json, inspect -render and the frames manifest.
type deviceDoc struct {
	// Device is cpu (NSGo's software GPU, bit-exact per GOARCH) or gpu (the hardware renderer); DeviceBackend is software, metal, direct3d11 or opengl, and DeviceAdapter the GPU's name when its backend reports one.
	Device        string `json:"device,omitempty"`
	DeviceBackend string `json:"deviceBackend,omitempty"`
	DeviceAdapter string `json:"deviceAdapter,omitempty"`
	// DeviceFallback says why a -device gpu or auto render ran on the cpu.
	DeviceFallback string `json:"deviceFallback,omitempty"`
}

func deviceDocOf(info rendercore.DeviceInfo) deviceDoc {
	return deviceDoc{Device: info.Device, DeviceBackend: info.Backend, DeviceAdapter: info.Adapter, DeviceFallback: info.Fallback}
}

// addDeviceFlag defines -device on fs with auto as its default, which takes the hardware GPU where there is one; only cpu is bit-exact.
func addDeviceFlag(fs *flag.FlagSet, p *string) {
	fs.StringVar(p, "device", rendercore.DeviceAuto, "render `device`: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device")
}

// addAssetDeviceFlag defines -device for commands whose output ships as a game asset (sprite sheets, batch builds). They default to cpu so the same inputs give the same bytes on every machine of a GOARCH, whatever GPU it has.
func addAssetDeviceFlag(fs *flag.FlagSet, p *string) {
	fs.StringVar(p, "device", rendercore.DeviceCPU, "render `device`: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device")
}

// parseDeviceFlag validates a -device value.
func parseDeviceFlag(s string) (string, error) {
	d, err := rendercore.ParseDevice(strings.ToLower(strings.TrimSpace(s)))
	if err != nil {
		return "", usagef("-device must be auto, gpu or cpu, got %q", s)
	}
	return d, nil
}

// sessionDevice is the device sessions open on: -device until pinDevice fixes it to the device the first session chose, so replicas, sub-frames and later jobs of one run never mix devices.
func (c *common) sessionDevice() string {
	if c.pinned != nil {
		return c.pinned.Device
	}
	return c.device
}

// pinDevice records the device the run's first session chose; every later session of the run opens on it.
func (c *common) pinDevice(info rendercore.DeviceInfo) {
	if c.pinned == nil {
		c.pinned = &info
	}
}

// cpuDevice is the DeviceInfo of a render kiln draws on the CPU without a device, for reason.
func (c *common) cpuDevice(reason string) rendercore.DeviceInfo {
	return rendercore.CPUDeviceInfo(c.device, reason)
}

// checkPinned fails when a replica's session opened on another device than the run's first session.
func checkPinned(want string, sess *renderanime.Session) error {
	if want == "" || sess == nil {
		return nil
	}
	if got := sess.DeviceInfo(); got.Device != want {
		return fmt.Errorf("a session opened on the %s, not the %s every frame of the run renders on: %s", got.Device, want, got.Fallback)
	}
	return nil
}

// warnDevice tells the user, on stderr, that a -device gpu render runs on the cpu; auto falls back silently and only records why.
func (a *app) warnDevice(info rendercore.DeviceInfo) {
	if info.Requested == rendercore.DeviceGPU && info.Device == rendercore.DeviceCPU {
		fmt.Fprintf(a.stderr, "kiln: -device gpu renders on the cpu: %s\n", info.Fallback)
	}
}
