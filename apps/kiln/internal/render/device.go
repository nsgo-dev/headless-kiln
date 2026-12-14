package render

import (
	"errors"
	"fmt"
	"image"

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

// BackendSoftware is DeviceInfo.Backend of a render on the CPU; on the hardware GPU it is the device's gpu.AdapterInfo.API.
const BackendSoftware = string(gpu.APISoftware)

// ErrNoHardwareGPU means Options.Device was DeviceGPU and the machine, or the program, has no hardware GPU renderer.
var ErrNoHardwareGPU = errors.New("render: -device gpu: no hardware GPU is available")

// newHardwareRenderer makes the hardware renderer; tests replace it to simulate a machine without a GPU.
var newHardwareRenderer = hardwareRenderer

// softwareAdapter is what Direct3D 11 names WARP, Windows' software rasterizer, when a machine with no GPU, such as a CI runner, offers it as its hardware adapter.
const softwareAdapter = "Microsoft Basic Render Driver"

// hardwareRenderer is gpu.NewHardwareRenderer refusing a software adapter, as NSGo's OpenGL backend already refuses llvmpipe. NSGo's Direct3D 11 backend takes the Microsoft Basic Render Driver as a hardware GPU, where compiling the scene renderer's HLSL takes over a minute per renderer (https://github.com/nsgo-dev/nsgo/issues/3718) while the software GPU draws the frame in a fraction of a second. Remove this once https://github.com/nsgo-dev/nsgo/issues/3717 is fixed.
func hardwareRenderer(w, h int, depth gpu.TextureFormat) (*gpu.HardwareRenderer, error) {
	r, err := gpu.NewHardwareRenderer(w, h, depth)
	if err != nil {
		return nil, err
	}
	if a := r.Device().Adapter(); a.API == gpu.APIDirect3D11 && a.Description == softwareAdapter {
		r.Close()
		return nil, gpu.Error{Code: gpu.ErrUnsupported, Message: "no hardware GPU device: only " + softwareAdapter + ", a software rasterizer, draws Direct3D 11"}
	}
	return r, nil
}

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
	// Backend is the graphics API behind Device: software, or the hardware GPU's gpu.AdapterInfo.API (metal, direct3d11, opengl, ...).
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
	case ShadingAnime, ShadingFaceOrientation, ShadingUV, ShadingMatcap, ShadingAO, ShadingWeights, ShadingTexelDensity, ShadingOverdraw:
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
	if (o.Format == FormatPNG16 || IsLinearFormat(o.Format) || o.ToneMap == ToneMapFalseColor) && !dev.SupportsFormat(gpu.FormatRGBA16Float) {
		return "the hardware GPU has no RGBA16Float target, which -format png16, hdr and exr and -tonemap falsecolor render into"
	}
	return ""
}

// OpenPathDevice keeps one renderer for the entire shot. The path tracer owns its transient hit buffers and the caller closes the renderer.
func OpenPathDevice(request string) (*gpu.HardwareRenderer, DeviceInfo, error) {
	if request == DeviceCPU || request == "" {
		return nil, CPUDeviceInfo(request, ""), nil
	}
	hw, err := newHardwareRenderer(1, 1, gpu.FormatUndefined)
	if err == nil && !hw.Device().Features().StorageBuffers {
		hw.Close()
		err = errors.New("path traversal requires fragment storage buffers")
	}
	if err != nil {
		if request == DeviceGPU {
			return nil, DeviceInfo{}, fmt.Errorf("%w: %v", ErrNoHardwareGPU, err)
		}
		return nil, CPUDeviceInfo(request, err.Error()), nil
	}
	a := hw.Device().Adapter()
	return hw, DeviceInfo{Requested: request, Device: DeviceGPU, Backend: string(a.API), Adapter: a.Description}, nil
}
