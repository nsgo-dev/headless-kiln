package climesh

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// renderResult is the JSON document kiln render -json writes.
type RenderResult struct {
	AdaptiveError   float64 `json:"adaptiveError,omitempty"`
	GPUReadbacks    int     `json:"gpuReadbacks,omitempty"`
	GPULightSamples uint64  `json:"gpuLightSamples,omitempty"`
	SamplesTraced   uint64  `json:"samplesTraced,omitempty"`

	clicore.JSONResult
	Scene string `json:"scene"`
	// Variant is the KHR_materials_variants variant the model was drawn with.
	Variant string `json:"variant,omitempty"`
	Anim    string `json:"anim,omitempty"`
	// T is the pose time in seconds; Frame is the 1-based frame it came from when -frame was given.
	T     float64 `json:"t"`
	Frame int     `json:"frame,omitempty"`
	// CameraTrack names the cutscene camera track the frame was rendered through; empty when it was the scene's camera.
	CameraTrack string `json:"cameraTrack,omitempty"`
	// File is the PNG written, empty when nothing was rendered.
	File   string `json:"file,omitempty"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	SS     int    `json:"ss"`
	// MSAA is the multisample count the frame was rendered with, after -msaa 0 resolved it from the scene; 0 when nothing was rendered.
	MSAA int `json:"msaa"`
	// FXAA reports whether the CPU FXAA pass ran on the rendered frame.
	FXAA bool `json:"fxaa"`
	// FogShadowSamples is the directional shadow sample count per local fog volume ray.
	FogShadowSamples int `json:"fogShadowSamples"`
	// Format is "png" (8-bit) or "png16" (16-bit).
	Format string `json:"format,omitempty"`
	// Transparent is true when the background was left at alpha 0.
	Transparent bool `json:"transparent,omitempty"`
	// ShadowCatcher is true when -shadow-catcher composited a ground shadow plane.
	ShadowCatcher bool `json:"shadowCatcher,omitempty"`
	// Shading is "unlit", "depth", "normal" or "id" when not the default "lit".
	Shading string `json:"shading,omitempty"`
	// Panorama is "equirect" for a 360x180 equirectangular render.
	Panorama string `json:"panorama,omitempty"`
	// MotionBlur and Shutter record motion-blur settings when -motion-blur > 1.
	MotionBlur int     `json:"motionBlur,omitempty"`
	Shutter    float64 `json:"shutter,omitempty"`
	// MotionPath lists the object ids drawn by -motion-path.
	MotionPath []string `json:"motionPath,omitempty"`
	// Region records [x, y, w, h] when -region crops the render.
	Region []int `json:"region,omitempty"`
	// DepthRange is the [near, far] view depths a depth picture spreads its levels over: those of -depth-range, or fitted to the view.
	DepthRange []float32 `json:"depthRange,omitempty"`
	// Passes maps each written pass name (beauty, unlit, depth, normal, id) to its output file when -passes is set.
	Passes map[string]string `json:"passes,omitempty"`
	// IDMap maps "#rrggbb" hex colours to scene object IDs when the id pass is rendered.
	IDMap map[string]string `json:"idMap,omitempty"`
	// MaterialIDMap maps "#rrggbb" hex colours to material labels when the material-id pass is rendered.
	MaterialIDMap map[string]string `json:"materialIDMap,omitempty"`
	// CryptomatteManifest maps scene object names to 8-char hex MurmurHash3-32 float32 IDs when the cryptomatte pass is rendered.
	CryptomatteManifest map[string]string `json:"cryptomatteManifest,omitempty"`
	// Cavity is true when -cavity screen-space cavity shading was applied.
	Cavity bool `json:"cavity,omitempty"`
	// Freestyle is true when -freestyle edge-detected ink lines were composited.
	Freestyle bool `json:"freestyle,omitempty"`
	// OnionSkin records the number of previous/next ghost frames composited when -onion-skin > 0.
	OnionSkin int `json:"onionSkin,omitempty"`
	// Wireframe is true when -wireframe edges were drawn over the frame.
	Wireframe bool `json:"wireframe,omitempty"`
	// LookdevBalls is true when -lookdev-balls composited lookdev calibration spheres.
	LookdevBalls bool `json:"lookdevBalls,omitempty"`
	// LightGroups records per-light direct-lighting passes when -light-groups is set.
	LightGroups []lightGroupResult `json:"lightGroups,omitempty"`
	// Color management overrides when explicitly set.
	ToneMap    string   `json:"tonemap,omitempty"`
	Look       string   `json:"look,omitempty"`
	ExposureEV *float64 `json:"exposureEv,omitempty"`
	Gamma      float64  `json:"gamma,omitempty"`
	Stereo     string   `json:"stereo,omitempty"`
	// Fast is true when -fast used the pure-Go multi-core preview rasterizer.
	Fast bool `json:"fast,omitempty"`
	// Renderer, SPP, Bounces, Seed, ClampRadiance, Caustics, TransmissiveShadows, SubsurfaceWalk and SubsurfaceAnisotropy are set when -renderer pathtrace is used.
	Renderer             string  `json:"renderer,omitempty"`
	SPP                  int     `json:"spp,omitempty"`
	Bounces              int     `json:"bounces,omitempty"`
	Seed                 uint64  `json:"seed,omitempty"`
	ClampRadiance        float64 `json:"clampRadiance,omitempty"`
	Caustics             bool    `json:"caustics,omitempty"`
	TransmissiveShadows  bool    `json:"transmissiveShadows,omitempty"`
	SubsurfaceWalk       bool    `json:"subsurfaceWalk,omitempty"`
	SubsurfaceAnisotropy float64 `json:"subsurfaceAnisotropy,omitempty"`
	// deviceDoc records the device the frame rendered on.
	clicore.DeviceDoc
	// GOARCH is recorded because pixels are exact only within one architecture.
	GOARCH       string                           `json:"goarch"`
	PixelSHA256  string                           `json:"pixelSha256,omitempty"`
	MS           int64                            `json:"ms"`
	Render       *RenderStats                     `json:"render,omitempty"`
	TexelDensity *renderlookdev.TexelDensityStats `json:"texelDensity,omitempty"`
	Overdraw     *renderlookdev.OverdrawStats     `json:"overdraw,omitempty"`
	Cameras      []CameraRenderResult             `json:"cameras,omitempty"`
}

// cameraRenderResult records one camera's output when -all-cameras is set.
type CameraRenderResult struct {
	GPUReadbacks    int    `json:"gpuReadbacks,omitempty"`
	GPULightSamples uint64 `json:"gpuLightSamples,omitempty"`
	SamplesTraced   uint64 `json:"samplesTraced,omitempty"`

	Camera       string                           `json:"camera"`
	File         string                           `json:"file"`
	PixelSHA256  string                           `json:"pixelSha256,omitempty"`
	Passes       map[string]string                `json:"passes,omitempty"`
	LightGroups  []lightGroupResult               `json:"lightGroups,omitempty"`
	TexelDensity *renderlookdev.TexelDensityStats `json:"texelDensity,omitempty"`
	Overdraw     *renderlookdev.OverdrawStats     `json:"overdraw,omitempty"`
	MS           int64                            `json:"ms"`
}

// lightGroupResult records one per-light direct-lighting output written by -light-groups.
type lightGroupResult struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Path string `json:"path"`
}

// renderStats is what the renderer reports about one frame.
type RenderStats struct {
	TotalItems   int    `json:"totalItems"`
	VisibleItems int    `json:"visibleItems"`
	CulledItems  int    `json:"culledItems"`
	DrawCalls    int    `json:"drawCalls"`
	Triangles    uint64 `json:"triangles"`
	Particles    int    `json:"particles,omitempty"`
}

func StatsOf(st renderlookdev.Stats) *RenderStats {
	return &RenderStats{TotalItems: st.TotalItems, VisibleItems: st.VisibleItems, CulledItems: st.CulledItems, DrawCalls: st.DrawCalls, Triangles: st.Triangles, Particles: st.Particles}
}

// withParticles has the session draw the particles3d emitters of clip's active control-track clips; o is unchanged without a clip.
func WithParticles(o rendercore.Options, clip *animimport.Clip) rendercore.Options {
	if clip != nil {
		o.Particles3D = clip.ActiveParticles3D
	}
	return o
}

// renderInputs is a loaded scene and, when an animation was given, the cutscene bound to it.
type RenderInputs struct {
	Sc   *sceneclothedit1.Scene `json:"-" yaml:"-" xml:"-"`
	Clip *animimport.Clip       `json:"-" yaml:"-" xml:"-"` // nil without -anim, when nothing was built, or when the cutscene has errors
	Ds   []diag.Diagnostic      `json:"-" yaml:"-" xml:"-"`
	// animFailed is set when -anim was given but the cutscene or an animation file it plays did not load cleanly against the scene, so the scene cannot be posed as the animation means.
	AnimFailed bool `json:"-" yaml:"-" xml:"-"`
	// buildCache is how building a model file argument used the build cache.
	BuildCache BuildCacheUse `json:"-" yaml:"-" xml:"-"`
}

// poseFindings drops from ds, the findings of scene.Inspect, the framing findings that depend on where the parts are, when the animation that poses them failed: measured at rest they would be a cascade of the cutscene error, with fixes that damage the scene, such as moving a foot that IK puts on a pedal.
func (in *RenderInputs) PoseFindings(ds []diag.Diagnostic) []diag.Diagnostic {
	if !in.AnimFailed {
		return ds
	}
	return slices.DeleteFunc(ds, func(d diag.Diagnostic) bool {
		switch d.Code {
		case diag.CodeFloatingPart, diag.CodeOutsideView, diag.CodeBehindCamera, diag.CodeTooSmall, diag.CodeCameraInside:
			return true
		}
		return false
	})
}

func LoadProjectScene(path, camera, root string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	opts := scenecore2.LoadOptions{Camera: camera}
	if root != "" {
		info, err := os.Stat(root)
		if err != nil {
			return nil, nil, clicore.Usagef("-asset-root: %v", err)
		}
		if !info.IsDir() {
			return nil, nil, clicore.Usagef("-asset-root %q must be a directory", root)
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			return nil, nil, err
		}
		absPath, err := filepath.Abs(path)
		if err != nil {
			return nil, nil, err
		}
		rel, err := filepath.Rel(absRoot, absPath)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, nil, clicore.Usagef("scene %q must be inside -asset-root %q", path, root)
		}
		opts.AssetRoot = root
		opts.ProjectPath = filepath.ToSlash(rel)
	}
	return sceneclothedit1.Load(path, opts)
}

// frameCamera returns the camera a frame posed at t renders through: the cutscene's once one of its camera clips has started (see anim.Clip.Camera), else the scene's current camera, which -camera may have chosen. track names the cutscene camera track, empty for the scene's camera.
func FrameCamera(clip *animimport.Clip, t time.Duration, sess *renderanime.Session) (cam *scene3d.Camera, track string, ok bool) {
	if clip != nil {
		if cam, ok := clip.Camera(t); ok {
			return cam, clip.CameraTrack(t), true
		}
	}
	cam, ok = sess.Camera()
	return cam, "", ok
}

// noCameraDiag reports that the scene has no camera to render through.
func NoCameraDiag(file string) diag.Diagnostic {
	return diag.Diagnostic{
		Severity: diag.Error, Code: diag.CodeNoCamera, Stage: diag.StageScene, File: file,
		Message: "the scene has no camera to render through",
		Fix:     "add an object with a camera and current: true",
	}
}

// emptyRenderDiag reports a frame, or the frames listed, in which nothing was drawn; st is the last such frame's stats.
func EmptyRenderDiag(file string, frames []int, st renderlookdev.Stats) diag.Diagnostic {
	msg := fmt.Sprintf("nothing was drawn: %d of %d draw items survived culling", st.VisibleItems, st.TotalItems)
	fix := "aim the camera at the scene; kiln inspect reports which objects are outside the view"
	switch {
	case st.VisibleItems > 0:
		msg = "nothing was drawn: every pixel is the clear color although some items survived culling"
	case st.TotalItems == 0 && st.Emitters > 0 && st.Particles == 0:
		msg = fmt.Sprintf("nothing was drawn: the scene draws only %d particles3d emitter(s), which hold no particles at this pose", st.Emitters)
		fix = "pose a time after the emitters start, with -anim and -t (an emitter is empty at t = 0), and give the scene's emitters autostart: true"
	}
	return diag.Diagnostic{
		Severity: diag.Error, Code: diag.CodeEmptyRender, Stage: diag.StageRender, File: file,
		Frames:  diag.Ranges(frames),
		Message: msg,
		Fix:     fix,
	}
}

// writePNGFile writes img to path as a PNG, creating the directories it needs.
func WritePNGFile(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WritePNG(path, img)
}

// clearRGBA is render.ClearColor (0xRRGGBBAA) as the 8-bit pixel the renderer writes, which the GIF palette keeps exact.
func ClearRGBA() color.RGBA {
	c := rendercore.ClearColor
	return color.RGBA{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8), A: uint8(c)}
}
