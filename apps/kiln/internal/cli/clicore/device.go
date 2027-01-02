package clicore

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

// Why a render that could take -device gpu runs on the cpu.
const (
	ReasonFast = "-fast is kiln's CPU tile rasterizer"
	Reason2D   = "2D scenes render with NSGo Game's CPU canvas rasterizer"
)

// deviceDoc records the device that rendered in render -json, inspect -render and the frames manifest.
type DeviceDoc struct {
	// Device is cpu (NSGo's software GPU, bit-exact per GOARCH) or gpu (the hardware renderer); DeviceBackend is software, metal, direct3d11 or opengl, and DeviceAdapter the GPU's name when its backend reports one.
	Device        string `json:"device,omitempty"`
	DeviceBackend string `json:"deviceBackend,omitempty"`
	DeviceAdapter string `json:"deviceAdapter,omitempty"`
	// DeviceFallback says why a -device gpu or auto render ran on the cpu.
	DeviceFallback string `json:"deviceFallback,omitempty"`
	// DenoiseDevice is where -denoise filtered the path-traced image, cpu or gpu.
	DenoiseDevice string `json:"denoiseDevice,omitempty"`
}

func DeviceDocOf(info rendercore.DeviceInfo) DeviceDoc {
	return DeviceDoc{Device: info.Device, DeviceBackend: info.Backend, DeviceAdapter: info.Adapter, DeviceFallback: info.Fallback}
}

// addDeviceFlag defines -device on fs with auto as its default, which takes the hardware GPU where there is one; only cpu is bit-exact.
func AddDeviceFlag(fs *flag.FlagSet, p *string) {
	fs.StringVar(p, "device", rendercore.DeviceAuto, "render `device`: auto (gpu when there is one, else cpu, recorded as deviceFallback), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; fails where there is none) or cpu (NSGo's software GPU, pixels bit-exact per GOARCH; pass it for reproducible output). Every frame of a run renders on one device")
}

// addAssetDeviceFlag defines -device for commands whose output ships as a game asset (sprite sheets, batch builds). They default to cpu so the same inputs give the same bytes on every machine of a GOARCH, whatever GPU it has.
func AddAssetDeviceFlag(fs *flag.FlagSet, p *string) {
	fs.StringVar(p, "device", rendercore.DeviceCPU, "render `device`: cpu (NSGo's software GPU, pixels bit-exact per GOARCH, so the asset is the same on every machine), gpu (the hardware GPU through NSGo's headless Metal, Direct3D 11 or OpenGL renderer; faster, but pixels vary by GPU and driver; fails where there is none) or auto (gpu when there is one, else cpu, recorded as deviceFallback). Every frame of a run renders on one device")
}

// parseDeviceFlag validates a -device value.
func ParseDeviceFlag(s string) (string, error) {
	d, err := rendercore.ParseDevice(strings.ToLower(strings.TrimSpace(s)))
	if err != nil {
		return "", Usagef("-device must be auto, gpu or cpu, got %q", s)
	}
	return d, nil
}

// sessionDevice is the device sessions open on: -device until pinDevice fixes it to the device the first session chose, so replicas, sub-frames and later jobs of one run never mix devices.
func (c *Common) SessionDevice() string {
	if c.Pinned != nil && c.PathDevice == nil {
		return c.Pinned.Device
	}
	return c.Device
}

// pinDevice records the device the run's first session chose; every later session of the run opens on it.
func (c *Common) PinDevice(info rendercore.DeviceInfo) {
	if c.Pinned == nil {
		c.Pinned = &info
	}
}

// PathFallback records that NSGo Game path-traced a frame on the CPU because its ray-query shader cannot draw the scene, for the reason why. The rest of the run stays on the CPU, so its frames do not change device again.
func (c *Common) PathFallback(why lightbake.CameraFallback) {
	info := rendercore.PathTracerFallback(c.Device, why)
	c.PathDevice, c.Pinned = nil, &info
	if c.DeviceChanged != nil {
		c.DeviceChanged(info)
	}
}

// cpuDevice is the DeviceInfo of a render kiln draws on the CPU without a device, for reason.
func (c *Common) CpuDevice(reason string) rendercore.DeviceInfo {
	return rendercore.CPUDeviceInfo(c.Device, reason)
}

// checkPinned fails when a replica's session opened on another device than the run's first session.
func CheckPinned(want string, sess *renderanime.Session) error {
	if want == "" || sess == nil {
		return nil
	}
	if got := sess.DeviceInfo(); got.Device != want {
		return fmt.Errorf("a session opened on the %s, not the %s every frame of the run renders on: %s", got.Device, want, got.Fallback)
	}
	return nil
}
