package render

import (
	"errors"
	"fmt"
	"image"
	"runtime"

	"github.com/nsgo-dev/nsgo/gpu"
)

// Render device names accepted by Options.Device and the -device flag.
const (
	// DeviceCPU renders on NSGo's software GPU, bit-exact within one GOARCH.
	DeviceCPU = "cpu"
	// DeviceGPU renders on NSGo's headless hardware renderer (Metal, Direct3D 11 or OpenGL) and fails with ErrNoHardwareGPU where there is none.
	DeviceGPU = "gpu"
	// DeviceAuto renders on the hardware renderer when there is one and on the software GPU otherwise, recording why in DeviceInfo.Fallback.
	DeviceAuto = "auto"
)

// Backend names recorded in DeviceInfo.Backend.
const (
	BackendSoftware = "software"
	BackendMetal    = "metal"
	BackendD3D11    = "direct3d11"
	BackendOpenGL   = "opengl"
)

// ErrNoHardwareGPU means Options.Device was DeviceGPU and the machine, or the program, has no hardware GPU renderer.
var ErrNoHardwareGPU = errors.New("render: -device gpu: no hardware GPU is available")

// newHardwareRenderer makes the hardware renderer; tests replace it to simulate a machine without a GPU.
var newHardwareRenderer = gpu.NewHardwareRenderer

// ParseDevice validates a -device value, returning DeviceCPU for "".
func ParseDevice(s string) (string, error) {
	switch s {
	case "", DeviceCPU:
		return DeviceCPU, nil
	case DeviceGPU, DeviceAuto:
		return s, nil
	default:
		return "", fmt.Errorf("render: device %q must be auto, gpu or cpu", s)
	}
}

// DeviceInfo records which device rendered a session's frames.
type DeviceInfo struct {
	// Requested is the device asked for: cpu, gpu or auto.
	Requested string
	// Device is the device that renders: cpu or gpu. It never changes during a session.
	Device string
	// Backend is the graphics API behind Device: software, metal, direct3d11 or opengl.
	Backend string
	// Adapter describes the hardware GPU, when its backend reports one.
	Adapter string
	// Fallback says why a gpu or auto request renders on the cpu; empty otherwise.
	Fallback string
}

// CPUDeviceInfo returns the DeviceInfo of a render that runs on the CPU for reason (empty when the CPU was asked for).
func CPUDeviceInfo(requested, reason string) DeviceInfo {
	if requested == "" {
		requested = DeviceCPU
	}
	if requested == DeviceCPU {
		reason = ""
	}
	return DeviceInfo{Requested: requested, Device: DeviceCPU, Backend: BackendSoftware, Fallback: reason}
}

// hardwareBackend names the API NSGo's hardware renderer uses on this operating system; gpu.AdapterInfo does not report it.
func hardwareBackend() string {
	switch runtime.GOOS {
	case "darwin", "ios":
		return BackendMetal
	case "windows":
		return BackendD3D11
	default:
		return BackendOpenGL
	}
}

// renderTarget is what Session needs from NSGo's software and hardware renderers.
type renderTarget interface {
	Device() *gpu.Device
	WaitIdle()
	LastError() error
	Close()
}

// cpuRasterShading reports whether shading is drawn by one of kiln's own CPU rasterizers rather than the GPU device.
func cpuRasterShading(shading string) bool {
	switch shading {
	case ShadingFaceOrientation, ShadingUV, ShadingMatcap, ShadingAO:
		return true
	}
	return false
}

// newTarget makes a renderer of w x h on the session's device. The hardware renderer's surface is always single-sampled; open renders multisampled frames there into an offscreen target instead.
func (s *Session) newTarget(w, h int, depth gpu.TextureFormat, msaa int) (renderTarget, error) {
	if s.info.Device != DeviceGPU {
		return gpu.NewSoftwareRendererWithConfig(w, h, gpu.FormatUndefined, depth, msaa), nil
	}
	r, err := newHardwareRenderer(w, h, depth)
	if err != nil {
		return nil, err
	}
	return r, nil
}

// surfaceImage reads t's surface. The software renderer returns its own buffer, as Session always did; the hardware renderer reads it back into a new image.
func surfaceImage(t renderTarget) (*image.RGBA, error) {
	switch r := t.(type) {
	case *gpu.SoftwareRenderer:
		return r.Image(), nil
	case *gpu.HardwareRenderer:
		return r.Image()
	}
	return nil, fmt.Errorf("render: unknown renderer %T", t)
}

// readRGBA8 reads the w x h RGBA8 texture tex on t's device.
func readRGBA8(t renderTarget, tex *gpu.Texture, w, h int) (*image.RGBA, error) {
	var (
		pix     []byte
		readErr error
	)
	t.Device().ReadTexture(tex, gpu.TextureRegion{Width: uint32(w), Height: uint32(h)}, func(raw []byte, err error) {
		readErr = err
		pix = append([]byte(nil), raw...)
	})
	t.WaitIdle()
	if readErr != nil {
		return nil, readErr
	}
	if len(pix) < w*h*4 {
		return nil, fmt.Errorf("render: readback returned %d bytes, want %d", len(pix), w*h*4)
	}
	return &image.RGBA{Pix: pix[:w*h*4], Stride: w * 4, Rect: image.Rect(0, 0, w, h)}, nil
}

// hardwareGap returns why the hardware device dev cannot render a session of o at w x h with msaa and depth, or "" when it can.
func hardwareGap(dev *gpu.Device, o Options, w, h, msaa int, depth gpu.TextureFormat) string {
	caps := dev.Capabilities()
	if max := int(caps.Limits.MaxTextureDimension2D); max > 0 && (w > max || h > max) {
		return fmt.Sprintf("the hardware GPU's largest texture is %d pixels, smaller than the %dx%d frame", max, w, h)
	}
	if msaa > 1 && !caps.Features.MSAA4x {
		return "the hardware GPU has no 4x MSAA"
	}
	if depth == gpu.FormatDepth32Float && !caps.Features.Depth32Float {
		return "the hardware GPU has no Depth32Float target, which SSR, depth of field and fog volumes need"
	}
	// NSGo's hardware backends read back only 8-bit textures (Metal refuses others; OpenGL reads 4 bytes a pixel), so the linear RGBA16Float frame of png16, hdr, exr and falsecolor stays on the software GPU.
	if o.Format == FormatPNG16 || IsLinearFormat(o.Format) {
		return "NSGo's hardware renderer reads back only 8-bit textures, and -format " + o.Format + " reads a linear RGBA16Float frame"
	}
	if o.ToneMap == ToneMapFalseColor {
		return "NSGo's hardware renderer reads back only 8-bit textures, and -tonemap falsecolor reads a linear RGBA16Float frame"
	}
	return ""
}
