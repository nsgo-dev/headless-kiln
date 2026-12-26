package mediacore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	// ManifestVersion is the version of the manifest.json format Manifest writes.
	ManifestVersion = 1
	// ManifestName is the file name of the manifest in a frames directory.
	ManifestName = "manifest.json"
	// Renderer names NSGo's software GPU, the renderer of every manifest that does not name another.
	Renderer = "nsgo-software"
	// RendererHardware names NSGo's headless hardware renderer, which renders a -device gpu run.
	RendererHardware = "nsgo-hardware"
)

// Manifest is manifest.json in a frames directory: what was rendered, from which inputs, on which architecture, and where each output is.
//
// Pixels are exact only within one GOARCH, because the software GPU's floating point differs between architectures (arm64 fuses multiply-adds), so two manifests can be compared pixel hash by pixel hash only when their GOARCH and Device match, and for gpu their DeviceAdapter too.
type Manifest struct {
	Version int `json:"version"`
	// Scene and Anim are the input files as given on the command line: the scene and the timeline cutscene; Anim is empty without an animation. AnimFiles are the animation files the cutscene plays, as paths from the working directory. Every SHA-256 sum is of the file bytes.
	Scene       string      `json:"scene"`
	SceneSHA256 string      `json:"sceneSha256"`
	Anim        string      `json:"anim,omitempty"`
	AnimSHA256  string      `json:"animSha256,omitempty"`
	AnimFiles   []InputFile `json:"animFiles,omitempty"`
	// Clip is the scene file's own clip the frames play without a cutscene, when it is a model.
	Clip string `json:"clip,omitempty"`
	// FPS and Frames are the frame rate (-fps) and the number of frames, round(Length × FPS), so frame n is at t=(n-1)/FPS; Length is the cutscene's length in seconds, and Loop says the clip repeats (-loop), so frame 1 follows the last frame. All are zero for a still.
	FPS    int     `json:"fps"`
	Frames int     `json:"frames"`
	Length float64 `json:"length"`
	Loop   bool    `json:"loop"`
	// Width and Height are the output size; SS is the supersampling factor the frames were rendered at before the box downsample, MSAA the multisample count, FXAA whether the FXAA pass ran, FogShadowSamples the directional shadow samples per fog-volume ray, Format the PNG format ("png" or "png16"), and Transparent whether the background was left at alpha 0.
	Width               int               `json:"width"`
	Height              int               `json:"height"`
	SS                  int               `json:"ss"`
	MSAA                int               `json:"msaa"`
	FXAA                bool              `json:"fxaa"`
	FogShadowSamples    int               `json:"fogShadowSamples"`
	Format              string            `json:"format,omitempty"`
	Transparent         bool              `json:"transparent,omitempty"`
	Shading             string            `json:"shading,omitempty"`
	Panorama            string            `json:"panorama,omitempty"`
	MotionBlur          int               `json:"motionBlur,omitempty"`
	Shutter             float64           `json:"shutter,omitempty"`
	MotionPath          []string          `json:"motionPath,omitempty"`
	Region              []int             `json:"region,omitempty"`
	DepthRange          []float32         `json:"depthRange,omitempty"`
	Passes              []string          `json:"passes,omitempty"`
	IDMap               map[string]string `json:"idMap,omitempty"`
	MaterialIDMap       map[string]string `json:"materialIDMap,omitempty"`
	CryptomatteManifest map[string]string `json:"cryptomatteManifest,omitempty"`
	Cavity              bool              `json:"cavity,omitempty"`
	Freestyle           bool              `json:"freestyle,omitempty"`
	OnionSkin           int               `json:"onionSkin,omitempty"`
	Wireframe           bool              `json:"wireframe,omitempty"`
	ToneMap             string            `json:"tonemap,omitempty"`
	ExposureEV          *float64          `json:"exposureEv,omitempty"`
	Gamma               float64           `json:"gamma,omitempty"`
	Stereo              string            `json:"stereo,omitempty"`
	AdaptiveError       float64           `json:"adaptiveError,omitempty"`
	SPP                 int               `json:"spp,omitempty"`
	Bounces             int               `json:"bounces,omitempty"`
	Seed                uint64            `json:"seed,omitempty"`
	Caustics            bool              `json:"caustics,omitempty"`
	TransmissiveShadows bool              `json:"transmissiveShadows,omitempty"`
	// SubsurfaceWalk and SubsurfaceAnisotropy record -subsurface-walk and its phase.
	SubsurfaceWalk       bool    `json:"subsurfaceWalk,omitempty"`
	SubsurfaceAnisotropy float64 `json:"subsurfaceAnisotropy,omitempty"`
	// Renderer, Device, GOARCH and GoVersion identify what produced the pixels. Device is cpu (NSGo's software GPU, or a CPU renderer Renderer names) or gpu (NSGo's hardware renderer); DeviceBackend is software, metal, direct3d11 or opengl, DeviceAdapter the GPU's name when its backend reports one, and DeviceFallback why a -device gpu or auto run rendered on the cpu. Every frame of a manifest renders on one device.
	Renderer       string `json:"renderer"`
	Device         string `json:"device"`
	DeviceBackend  string `json:"deviceBackend,omitempty"`
	DeviceAdapter  string `json:"deviceAdapter,omitempty"`
	DeviceFallback string `json:"deviceFallback,omitempty"`
	GOARCH         string `json:"goarch"`
	GoVersion      string `json:"goVersion"`
	// DenoiseDevice is where -denoise filtered each path-traced frame, cpu or gpu.
	DenoiseDevice string `json:"denoiseDevice,omitempty"`
	// Rendered lists the frames actually rendered, in frame order; with -range or -only it is a subset of 1..Frames.
	Rendered []ManifestFrame `json:"rendered"`
	// GIF, ContactSheet and MP4 are the file names of those outputs in the frames directory, empty when not written.
	GIF          string `json:"gif,omitempty"`
	ContactSheet string `json:"contactSheet,omitempty"`
	MP4          string `json:"mp4,omitempty"`
	// FFmpeg is the exact ffmpeg command line that made, or would make, the MP4.
	FFmpeg string `json:"ffmpeg,omitempty"`
}

// InputFile is an input file and the SHA-256 sum of its bytes.
type InputFile struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

// ManifestFrame is one rendered frame.
type ManifestFrame struct {
	GPUReadbacks    int    `json:"gpuReadbacks,omitempty"`
	GPULightSamples uint64 `json:"gpuLightSamples,omitempty"`
	SamplesTraced   uint64 `json:"samplesTraced,omitempty"`

	// Frame is the 1-based frame number and T its pose time in seconds.
	Frame int     `json:"frame"`
	T     float64 `json:"t"`
	// File is the PNG's name in the frames directory.
	File string `json:"file,omitempty"`
	// Passes maps each auxiliary AOV pass name (unlit, depth, normal, id) to its filename in the frames directory.
	Passes map[string]string `json:"passes,omitempty"`
	// CameraTrack names the cutscene camera track the frame was rendered through; empty when it was the scene's camera.
	CameraTrack string `json:"cameraTrack,omitempty"`
	// PixelSHA256 hashes the RGBA pixel buffer, not the PNG bytes, so it does not depend on the PNG encoder.
	PixelSHA256 string `json:"pixelSha256"`
	// MS is how long the frame took to render, in milliseconds. It is the one field that varies between runs.
	MS int64 `json:"ms"`
}

// NewManifest returns a Manifest with the version and the fields that describe this build of kiln filled in: Renderer, Device (cpu on the software backend), GOARCH and GoVersion.
func NewManifest() Manifest {
	return Manifest{
		Version:       ManifestVersion,
		Renderer:      Renderer,
		Device:        "cpu",
		DeviceBackend: "software",
		GOARCH:        runtime.GOARCH,
		GoVersion:     runtime.Version(),
		Rendered:      []ManifestFrame{},
	}
}

// SetDevice records the device that rendered the manifest's frames; a gpu device also names RendererHardware in place of the software Renderer.
func (m *Manifest) SetDevice(device, backend, adapter, fallback string) {
	m.Device, m.DeviceBackend, m.DeviceAdapter, m.DeviceFallback = device, backend, adapter, fallback
	if device == "gpu" && m.Renderer == Renderer {
		m.Renderer = RendererHardware
	}
}

// Encode writes m to w as indented JSON followed by a newline.
func (m Manifest) Encode(w io.Writer) error {
	if m.Rendered == nil {
		m.Rendered = []ManifestFrame{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(m)
}

// Write writes m to path, replacing path only once the whole file is written.
func (m Manifest) Write(path string) error {
	return mediaexr.WriteFileAtomic(path, m.Encode)
}

// ReadManifest reads a manifest written by Manifest.Write. Unknown fields and a version other than ManifestVersion are errors.
func ReadManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("media: read manifest: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("media: read manifest %s: %w", path, err)
	}
	if m.Version != ManifestVersion {
		return Manifest{}, fmt.Errorf("media: read manifest %s: version %d, want %d", path, m.Version, ManifestVersion)
	}
	return m, nil
}

// SHA256 returns the lowercase hex SHA-256 of data.
func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
