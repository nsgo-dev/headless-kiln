package rendercore

import (
	"errors"
	"fmt"
	"image"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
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

// NewHardwareRenderer makes the hardware renderer; tests replace it to simulate a machine without a GPU. NSGo refuses a software adapter such as Direct3D 11's WARP, so a GPU-less machine falls back to the software GPU.
var NewHardwareRenderer = gpu.NewHardwareRenderer

// NewComputeRenderer makes the renderer that traces ray queries: Metal on macOS, and Vulkan on Windows and Linux, where NewHardwareRenderer's device has none, falling back to that device. Vulkan's draws nothing. Tests replace it as they do NewHardwareRenderer.
var NewComputeRenderer = gpu.NewComputeRenderer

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
	// LeftGPU is whether there is a GPU, which cannot path-trace the scene. The CPU takes many times as long as it would.
	LeftGPU bool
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
type RenderTarget interface {
	Device() *gpu.Device
	WaitIdle()
	LastError() error
	Close()
}

// cpuRasterShading reports whether shading is drawn by one of kiln's own CPU rasterizers rather than the GPU device.
func CpuRasterShading(shading string) bool {
	switch shading {
	case ShadingAnime, ShadingFaceOrientation, ShadingUV, ShadingMatcap, ShadingAO, ShadingWeights, ShadingTexelDensity, ShadingOverdraw:
		return true
	}
	return false
}

// BareShading reports whether shading shows a model's surface rather than its look, and so leaves out a coat of fur, whose shells would stand there as solid skins.
func BareShading(shading string) bool {
	switch shading {
	case ShadingClay, ShadingMatcap, ShadingNormal, ShadingUV, ShadingAO, ShadingWeights, ShadingTexelDensity, ShadingFaceOrientation:
		return true
	}
	return false
}

// surfaceImage reads t's surface. The software renderer returns its own buffer, as Session always did; the hardware renderer reads it back into a new image.
func SurfaceImage(t RenderTarget) (*image.RGBA, error) {
	switch r := t.(type) {
	case *gpu.SoftwareRenderer:
		return r.Image(), nil
	case *gpu.HardwareRenderer:
		return r.Image()
	}
	return nil, fmt.Errorf("render: unknown renderer %T", t)
}

// readRGBA8 reads the w x h RGBA8 texture tex on t's device.
func ReadRGBA8(t RenderTarget, tex *gpu.Texture, w, h int) (*image.RGBA, error) {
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
func HardwareGap(dev *gpu.Device, o Options, w, h, msaa int, depth gpu.TextureFormat) string {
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
	if o.FloatPath() && !dev.SupportsFormat(gpu.FormatRGBA16Float) {
		return "the hardware GPU has no RGBA16Float target, which -format png16, hdr and exr, -tonemap falsecolor and -glare render into"
	}
	return ""
}

// OpenPathDevice keeps one renderer for the entire shot. The path tracer owns its transient hit buffers and the caller closes the renderer.
func OpenPathDevice(request string) (*gpu.HardwareRenderer, DeviceInfo, error) {
	if request == DeviceCPU || request == "" {
		return nil, CPUDeviceInfo(request, ""), nil
	}
	hw, err := NewHardwareRenderer(1, 1, gpu.FormatUndefined)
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

// OpenPathTracer opens the device a path-traced shot renders on: a hardware GPU with ray queries, on which NSGo Game traces whole camera paths in a compute shader (lightbake.CameraRenderOptions.HardwareWholePaths). A GPU without them can only intersect rays for a CPU that shades every one, which is slower than the CPU alone, so the shot then renders on the CPU and DeviceInfo.Fallback says why. gpu fails with ErrNoHardwareGPU only where there is no GPU at all.
func OpenPathTracer(request string) (*gpu.HardwareRenderer, DeviceInfo, error) {
	if request == DeviceCPU || request == "" {
		return nil, CPUDeviceInfo(request, ""), nil
	}
	hw, err := NewComputeRenderer()
	if err != nil {
		if request == DeviceGPU {
			return nil, DeviceInfo{}, fmt.Errorf("%w: %v", ErrNoHardwareGPU, err)
		}
		return nil, CPUDeviceInfo(request, err.Error()), nil
	}
	if !PathRayQuery(hw) {
		hw.Close()
		return nil, CPUDeviceInfo(request, "the hardware GPU has no ray queries, which path tracing on it needs"), nil
	}
	a := hw.Device().Adapter()
	return hw, DeviceInfo{Requested: request, Device: DeviceGPU, Backend: string(a.API), Adapter: a.Description}, nil
}

// PathTracerFallback is the DeviceInfo of a path-traced render that OpenPathTracer's GPU left to the CPU, for the reason lightbake gives.
func PathTracerFallback(request string, why lightbake.CameraFallback) DeviceInfo {
	info := CPUDeviceInfo(request, WhyOnCPU(why))
	info.LeftGPU = true
	return info
}

// PathRayQuery reports whether hw traverses rays through native ray queries (BLAS/TLAS and a compute shader) as well as in the fragment shader.
func PathRayQuery(hw *gpu.HardwareRenderer) bool {
	if hw == nil {
		return false
	}
	d := hw.Device()
	return d.SupportsRayQuery() && d.SupportsCompute()
}

// OpenComputeDevice opens the hardware GPU for work that runs only as compute shaders, such as the path tracer's denoiser. Without such a GPU, auto falls back to the CPU and records why, and gpu fails with ErrNoHardwareGPU.
func OpenComputeDevice(request string) (*gpu.HardwareRenderer, DeviceInfo, error) {
	if request == DeviceCPU || request == "" {
		return nil, CPUDeviceInfo(request, ""), nil
	}
	hw, err := NewHardwareRenderer(1, 1, gpu.FormatUndefined)
	if err == nil && !hw.Device().SupportsCompute() {
		hw.Close()
		err = errors.New("the hardware GPU has no compute shaders")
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

// OpenRayQueryDevice opens the hardware GPU for work that traces only through native ray queries (BLAS/TLAS and a compute shader), such as NSGo Game's lightmap and probe bake, which has no fragment-shader traversal to fall back on. Without such a GPU, auto falls back to the CPU and records why, and gpu fails with ErrNoHardwareGPU.
func OpenRayQueryDevice(request string) (*gpu.HardwareRenderer, DeviceInfo, error) {
	if request == DeviceCPU || request == "" {
		return nil, CPUDeviceInfo(request, ""), nil
	}
	hw, err := NewComputeRenderer()
	if err == nil && !PathRayQuery(hw) {
		hw.Close()
		err = errors.New("the hardware GPU has no ray queries or compute shaders")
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
