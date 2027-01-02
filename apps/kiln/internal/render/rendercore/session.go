// Package render turns a built scene into pixels on the NSGo software GPU, or on request on NSGo's headless hardware renderer: one Session per scene renders frames one after another on one device, with MSAA, integer supersampling and a guard against frames where nothing was drawn.
package rendercore

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// MaxSS is the largest supersampling factor.
	MaxSS = 3
	// MaxInternalEdge is the largest internal (supersampled) width or height in pixels.
	MaxInternalEdge = 8192
	// FormatPNG writes 8-bit sRGB PNG frames (default).
	FormatPNG = "png"
	// FormatPNG16 writes 16-bit tone-mapped PNG frames from a linear RGBA16Float render.
	FormatPNG16 = "png16"
	// FormatHDR writes unclamped scene-referred Radiance RGBE (.hdr) files from linear HDR radiance.
	FormatHDR = "hdr"
	// FormatEXR writes unclamped scene-referred half-float RGBA OpenEXR (.exr) files from linear HDR radiance.
	FormatEXR = "exr"
	// Shading modes matching scenemodel.Shading plus clay override.
	ShadingLit    = "lit"
	ShadingAnime  = "anime"
	ShadingClay   = "clay"
	ShadingUnlit  = "unlit"
	ShadingDepth  = "depth"
	ShadingNormal = "normal"
	ShadingID     = "id"
)

// ParseShading converts a -shading flag value into a scenemodel.Shading.
func ParseShading(s string) (scenemodel.Shading, error) {
	switch s {
	case "", ShadingLit, ShadingAnime, ShadingClay, ShadingFaceOrientation, ShadingUV, ShadingMatcap, ShadingAO, ShadingWeights, ShadingTexelDensity, ShadingOverdraw:
		return scenemodel.ShadingLit, nil
	case ShadingUnlit:
		return scenemodel.ShadingUnlit, nil
	case ShadingDepth:
		return scenemodel.ShadingDepth, nil
	case ShadingNormal:
		return scenemodel.ShadingNormal, nil
	case ShadingID:
		return scenemodel.ShadingObjectID, nil
	default:
		return scenemodel.ShadingLit, fmt.Errorf("render: shading %q must be lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao, weights, texel-density or overdraw", s)
	}
}

// ClearColor is the color the frame is cleared to before the sky and the scene draw; a scene with a solid-color sky clears to that color instead.
var ClearColor = core.RGB(0x10141c)

// ErrEmptyRender means a frame drew nothing: no drawable survived culling, or every pixel still holds the clear color. A draw the GPU drops, such as a pipeline that does not fit the pass, is reported by the device's LastError instead, so the clear-color check is a last guard for a blank frame with another cause.
var ErrEmptyRender = errors.New("render: nothing was drawn")

// FXAAMode selects whether Session runs the CPU FXAA pass on the downsampled output image.
type FXAAMode int

const (
	// FXAAAuto follows the scene's environment.antialiasing (on for fxaa, off otherwise).
	FXAAAuto FXAAMode = iota
	// FXAAOn forces the FXAA pass on regardless of the scene.
	FXAAOn
	// FXAAOff forces the FXAA pass off regardless of the scene.
	FXAAOff
)

// Options configures a Session.
type Options struct {
	// W and H are the output size in pixels.
	W, H int
	// SS is the supersampling factor 1..MaxSS: the frame is rendered at W·SS x H·SS and box-averaged down to W x H. Zero means 1.
	SS int
	// FineHair raises an SS of 1 to 2 on the hardware GPU for a scene with locks of hair, whose alpha-tested strands multisampling leaves ragged.
	FineHair bool
	// MSAA is the multisample count, 1 or 4, the software GPU's only counts. Zero means the scene's environment.antialiasing: 4 for msaa2x and msaa4x (the software GPU has no 2x), otherwise 1; when that 4 meets a scene with local fog volumes, SSR or depth of field, which need a single-sampled renderer, it falls back to 1.
	MSAA int
	// FXAA controls the CPU FXAA post pass on the W x H output image: FXAAAuto (default) follows environment.antialiasing, FXAAOn forces it on, FXAAOff forces it off.
	FXAA FXAAMode
	// ShadowRes is the width and height in texels of the directional and spot shadow maps, a power of two in [render3d.MinShadowResolution, render3d.MaxShadowResolution]. Zero means scenemodel.DefaultShadowResolution.
	ShadowRes int
	// FogShadowSamples is how many points along each local fog volume ray sample the directional shadow map for light shafts, in [0, render3d.MaxFogVolumeShadowSamples]; 0 disables shadow sampling.
	FogShadowSamples int
	// Transparent leaves the background (sky and clear color) at alpha 0 while keeping sky IBL lighting on surfaces.
	Transparent bool
	// GlassBackdrop is what glass shows where nothing stands behind it in a Transparent frame, black when zero: the colour the frame is laid over afterwards.
	GlassBackdrop core.Color
	// Format selects "png" (8-bit, default) or "png16" (16-bit tone-mapped PNG from a linear RGBA16Float render).
	Format string
	// Shading selects "lit" (default), "clay", "unlit", "depth", "normal", "id", "face-orientation", "uv", "matcap", "ao", "weights", "texel-density" or "overdraw".
	Shading string
	// Matcap selects the MatCap preset ("clay", "pearl", "chrome", "normal") when Shading == ShadingMatcap.
	Matcap string
	// TargetTexelDensity is the target texel density in px/m for ShadingTexelDensity (0 uses DefaultTargetTexelDensity).
	TargetTexelDensity float32
	// TexelDensityTexSize is the fallback texture dimension in px for untextured materials in ShadingTexelDensity (0 uses DefaultTexelDensityTexSize).
	TexelDensityTexSize int
	// Region optionally crops rendering to a sub-rectangle of the W x H frame (in output pixels), preserving full-frame projection, LOD and shadows. The zero rectangle renders the whole frame.
	Region image.Rectangle
	// DepthNear and DepthFar optionally override the linear depth range of ShadingDepth (both zero means use the camera's near and far planes).
	DepthNear, DepthFar float32
	// MistStart, MistDepth and MistFalloff configure the mist AOV pass (zero MistDepth auto-fits to camera/scene bounds).
	MistStart, MistDepth float32
	MistFalloff          string
	// Cavity enables Blender Workbench screen-space cavity shading (convex ridge brightening and concave valley darkening) for lit, clay and matcap shading.
	Cavity         bool
	CavityStrength float32
	// ExposureSet / ExposureEV, ToneMap ("none", "reinhard", "aces", "neutral", "agx", "falsecolor") and Gamma optionally override scene Color Management without editing the scene file.
	ExposureSet bool
	ExposureEV  float32
	ToneMap     string
	Gamma       float32
	// White, when non-nil, is the exposure a studio gives the white of the model, for a run whose sessions must all show it alike; nil measures it when the session opens.
	White *scenecore7.StudioExposure
	// Device selects the render device: DeviceCPU (the default for ""), DeviceGPU or DeviceAuto. Session.DeviceInfo reports the device it chose.
	Device string
	// DOF, when non-nil, sets depth of field for every camera the session renders through, instead of only a scene camera's authored dof.
	DOF *DOF
	// Particles3D, when non-nil, returns before every frame the particle emitters to draw besides the scene's own, such as a cutscene's control-track particles3d clips (anim.Clip.ActiveParticles3D).
	Particles3D func() []*particles.Emitter3D
	// Glare, when non-nil, adds glare from the pixels above its threshold to the linear HDR frame before tone mapping; the session then renders through its RGBA16Float target whatever its Format.
	Glare *Glare
}

// FloatPath reports whether a session of o renders into a linear RGBA16Float target and tone-maps on the CPU: for png16, hdr and exr output, false colour and glare.
func (o Options) FloatPath() bool {
	return o.Format == FormatPNG16 || IsLinearFormat(o.Format) || o.ToneMap == ToneMapFalseColor || o.Glare.Active()
}

// ValidShadowRes reports whether res is 0 or a shadow-map resolution scenemodel.Renderer accepts: a power of two in [render3d.MinShadowResolution, render3d.MaxShadowResolution].
func ValidShadowRes(res int) bool {
	return res == 0 || (res >= int(render3d.MinShadowResolution) && res <= int(render3d.MaxShadowResolution) && res&(res-1) == 0)
}

// IsLinearFormat reports whether f is a floating-point linear HDR format ("hdr" or "exr").
func IsLinearFormat(f string) bool {
	return f == FormatHDR || f == FormatEXR
}

func (o Options) Normalized() (Options, error) {
	if o.SS == 0 {
		o.SS = 1
	}
	dev, err := ParseDevice(o.Device)
	if err != nil {
		return o, err
	}
	o.Device = dev
	if o.MSAA != 0 && o.MSAA != 1 && o.MSAA != 4 {
		return o, fmt.Errorf("render: msaa %d is not 1 or 4", o.MSAA)
	}
	if o.FXAA != FXAAAuto && o.FXAA != FXAAOn && o.FXAA != FXAAOff {
		return o, fmt.Errorf("render: fxaa mode %d is invalid", o.FXAA)
	}
	if !ValidShadowRes(o.ShadowRes) {
		return o, fmt.Errorf("render: shadow resolution %d is not a power of two in [%d, %d]", o.ShadowRes, render3d.MinShadowResolution, render3d.MaxShadowResolution)
	}
	if o.FogShadowSamples < 0 || o.FogShadowSamples > render3d.MaxFogVolumeShadowSamples {
		return o, fmt.Errorf("render: fog shadow samples %d is outside 0..%d", o.FogShadowSamples, render3d.MaxFogVolumeShadowSamples)
	}
	if o.Format == "" {
		o.Format = FormatPNG
	}
	if o.Format != FormatPNG && o.Format != FormatPNG16 && o.Format != FormatHDR && o.Format != FormatEXR {
		return o, fmt.Errorf("render: format %q must be %q, %q, %q or %q", o.Format, FormatPNG, FormatPNG16, FormatHDR, FormatEXR)
	}
	if o.Transparent && o.Format == FormatHDR {
		return o, errors.New("render: -transparent cannot be used with -format hdr (Radiance HDR has no alpha channel; use -format png, png16 or exr)")
	}
	if o.Shading == "" {
		o.Shading = ShadingLit
	}
	if o.Shading == ShadingAnime && (o.Format != FormatPNG || o.ToneMap != "" || o.Gamma != 0) {
		return o, errors.New("render: anime shading requires PNG output with its built-in display transform")
	}
	if _, err := ParseShading(o.Shading); err != nil {
		return o, err
	}
	if o.W <= 0 || o.H <= 0 {
		return o, fmt.Errorf("render: size %dx%d must be positive", o.W, o.H)
	}
	frame := image.Rect(0, 0, o.W, o.H)
	if o.Region == (image.Rectangle{}) {
		o.Region = frame
	} else if o.Region.Empty() || !o.Region.In(frame) {
		return o, fmt.Errorf("render: region %v must be non-empty and inside %dx%d", o.Region, o.W, o.H)
	}
	if o.DepthNear != 0 || o.DepthFar != 0 {
		if o.DepthNear <= 0 || o.DepthFar <= o.DepthNear {
			return o, fmt.Errorf("render: depth range [%g, %g] must satisfy 0 < near < far", o.DepthNear, o.DepthFar)
		}
	}
	if err := ValidateMistFalloff(o.MistFalloff); err != nil {
		return o, fmt.Errorf("render: %w", err)
	}
	if o.CavityStrength < 0 || math.IsNaN(float64(o.CavityStrength)) || math.IsInf(float64(o.CavityStrength), 0) {
		return o, fmt.Errorf("render: cavity strength %g must be non-negative", o.CavityStrength)
	}
	if o.TargetTexelDensity < 0 || math.IsNaN(float64(o.TargetTexelDensity)) || math.IsInf(float64(o.TargetTexelDensity), 0) {
		return o, fmt.Errorf("render: target texel density %g must be non-negative", o.TargetTexelDensity)
	}
	if o.TexelDensityTexSize < 0 {
		return o, fmt.Errorf("render: texel density texture size %d must be non-negative", o.TexelDensityTexSize)
	}
	if o.ToneMap != "" {
		if _, _, err := ParseToneMap(o.ToneMap); err != nil {
			return o, fmt.Errorf("render: %w", err)
		}
	}
	if o.Gamma < 0 || math.IsNaN(float64(o.Gamma)) || math.IsInf(float64(o.Gamma), 0) {
		return o, fmt.Errorf("render: gamma %g must be positive", o.Gamma)
	}
	if o.Glare.Active() {
		if err := o.Glare.Validate(); err != nil {
			return o, fmt.Errorf("render: %w", err)
		}
		if o.Shading != ShadingLit && o.Shading != ShadingClay && o.Shading != ShadingUnlit {
			return o, fmt.Errorf("render: glare needs lit, clay or unlit shading, not %s", o.Shading)
		}
	}
	if o.SS < 1 || o.SS > MaxSS {
		return o, fmt.Errorf("render: supersampling %d is outside 1..%d", o.SS, MaxSS)
	}
	if o.Region.Dx()*o.SS > MaxInternalEdge || o.Region.Dy()*o.SS > MaxInternalEdge {
		return o, fmt.Errorf("render: internal size %dx%d exceeds %d pixels per edge", o.Region.Dx()*o.SS, o.Region.Dy()*o.SS, MaxInternalEdge)
	}
	return o, nil
}

// noHardwareGPUError is the hardware renderer's constructor failing: the machine or the program has no hardware GPU.
type NoHardwareGPUError struct {
	Err error `json:"-" yaml:"-" xml:"-"`
}

func (e NoHardwareGPUError) Error() string { return e.Err.Error() }

func AnyCameraHasDOF(b *scenemodel.Built) bool {
	for _, c := range b.Cameras {
		if _, ok := c.DepthOfField(nil, 1); ok {
			return true
		}
	}
	return false
}

// CameraDOF returns the camera's resolved depth-of-field config when cam matches a built camera object that enables DOF.
func CameraDOF(built *scenemodel.Built, cam *scene3d.Camera, scale float32) (render3d.DepthOfFieldConfig, bool) {
	if built == nil || cam == nil {
		return render3d.DepthOfFieldConfig{}, false
	}
	for _, c := range built.Cameras {
		if c == nil || c.Doc.DOF == nil || c.Doc.DOF.MaxBlur <= 0 || c.Node == nil {
			continue
		}
		if c.Node.WorldTransform().Pos == cam.Pos {
			return c.DepthOfField(cam, scale)
		}
	}
	return render3d.DepthOfFieldConfig{}, false
}

// rgba8 converts c (0xRRGGBBAA) to the 8-bit pixel the software device stores when it clears an RGBA8 target with c (nsgo internal/driver/gpu_software.go clearColorBuffer).
func Rgba8(c core.Color) color.RGBA {
	return color.RGBA{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8), A: uint8(c)}
}

// LinearCode is c with its channels in linear light, as a linear target is cleared to it.
func LinearCode(c core.Color) core.Color {
	out := c & 0xff
	for shift := 8; shift <= 24; shift += 8 {
		v := srgbToLinearF64(float64(c>>shift&0xff) / 0xff)
		out |= core.Color(v*0xff+0.5) << shift
	}
	return out
}

// uniform reports whether every pixel of img equals c.
func Uniform(img *image.RGBA, c color.RGBA) bool {
	b := img.Bounds()
	want := [4]uint8{c.R, c.G, c.B, c.A}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y):img.PixOffset(b.Max.X, y)]
		for i := 0; i < len(row); i += 4 {
			if [4]uint8(row[i:i+4]) != want {
				return false
			}
		}
	}
	return true
}

// downsample box-averages each n x n block of src into one pixel, rounding to nearest, so the result is exact integer arithmetic on every architecture. With n == 1 it returns src.
func Downsample(src *image.RGBA, n int) *image.RGBA {
	if n == 1 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx()/n, b.Dy()/n
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	area := uint32(n * n)
	for y := range h {
		for x := range w {
			var sum [4]uint32
			for sy := range n {
				off := src.PixOffset(b.Min.X+x*n, b.Min.Y+y*n+sy)
				for sx := range n {
					p := src.Pix[off+sx*4 : off+sx*4+4]
					sum[0] += uint32(p[0])
					sum[1] += uint32(p[1])
					sum[2] += uint32(p[2])
					sum[3] += uint32(p[3])
				}
			}
			d := dst.Pix[dst.PixOffset(x, y):]
			for c := range 4 {
				d[c] = uint8((sum[c] + area/2) / area)
			}
		}
	}
	return dst
}
