package climesh

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/denoisenet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	RendererRaster    = "raster"
	RendererPathtrace = "pathtrace"
)

// outputFlags holds the render-output flags shared by kiln render and kiln frames (but not check or inspect).
type OutputFlags struct {
	// seedModel is whether -seed also seeds the sculpt or assembly input (kiln render), so the raster renderer takes it too.
	SeedModel            bool `json:"-" yaml:"-" xml:"-"`
	studioFloor          bool
	paperStr             string
	paper                *color.RGBA
	stage                stage
	Transparent          bool
	Format               string `json:"-" yaml:"-" xml:"-"`
	Shading              string
	Renderer             string `json:"-" yaml:"-" xml:"-"`
	Spp                  int    `json:"-" yaml:"-" xml:"-"`
	Adaptive             float64
	Bounces              int    `json:"-" yaml:"-" xml:"-"`
	Seed                 uint64 `json:"-" yaml:"-" xml:"-"`
	Probes               string
	MotionBlur           int `json:"-" yaml:"-" xml:"-"`
	Shutter              float64
	Panorama             string `json:"-" yaml:"-" xml:"-"`
	motionPath           string
	MotionPathIDs        []string `json:"-" yaml:"-" xml:"-"`
	regionStr            string
	region               image.Rectangle
	depthRangeStr        string
	depthNear            float32
	depthFar             float32
	passesStr            string
	Passes               []string `json:"-" yaml:"-" xml:"-"`
	mistStart            float64
	mistDepth            float64
	mistFalloff          string
	Cavity               bool `json:"-" yaml:"-" xml:"-"`
	cavityStrength       float64
	Freestyle            bool `json:"-" yaml:"-" xml:"-"`
	freestyleColorStr    string
	freestyleColor       color.RGBA
	freestyleWidth       float64
	OnionSkin            int  `json:"-" yaml:"-" xml:"-"`
	Wireframe            bool `json:"-" yaml:"-" xml:"-"`
	wireframeColor       string
	wireframeQuads       bool
	WireColor            color.RGBA `json:"-" yaml:"-" xml:"-"`
	View                 string
	FrameObject          string `json:"-" yaml:"-" xml:"-"`
	ExposureEV           float64
	ExposureSet          bool   `json:"-" yaml:"-" xml:"-"`
	Tonemap              string `json:"-" yaml:"-" xml:"-"`
	Look                 string
	Gamma                float64 `json:"-" yaml:"-" xml:"-"`
	Grid                 bool
	Bounds               bool `json:"-" yaml:"-" xml:"-"`
	Guides               bool
	guideStyleStr        string
	passepartout         float64
	passepartoutSet      bool
	guideOpts            mediacore.GuideOptions
	Stamp                bool `json:"-" yaml:"-" xml:"-"`
	Skeleton             bool `json:"-" yaml:"-" xml:"-"`
	Gizmos               bool
	Colliders            bool `json:"-" yaml:"-" xml:"-"`
	isolateStr           string
	hideStr              string
	holdoutStr           string
	holdoutIDs           []string
	IsolateIDs           []string `json:"-" yaml:"-" xml:"-"`
	HideIDs              []string
	Stereo               string  `json:"-" yaml:"-" xml:"-"`
	Ipd                  float64 `json:"-" yaml:"-" xml:"-"`
	Convergence          float64
	Studio               bool `json:"-" yaml:"-" xml:"-"`
	studioPreset         string
	studioRotate         float64
	hdriPath             string
	hdriRotate           float64
	hdriStrength         float64
	hdriStrengthSet      bool
	sky                  string
	skyPreset            string
	sunElevation         float64
	sunElevationSet      bool
	sunAzimuth           float64
	sunAzimuthSet        bool
	sunAt                SunAtFlags
	sunPos               *scenelighting.SolarPosition
	skySun               bool
	bloom                float64
	bloomThreshold       float64
	bloomThresholdSet    bool
	bloomRadius          float64
	vignette             float64
	liftStr              string
	lift                 [3]float64
	liftSet              bool
	gainStr              string
	gain                 [3]float64
	gainSet              bool
	saturation           float64
	saturationSet        bool
	sharpen              float64
	chromaticAberration  float64
	lutPath              string
	lut                  *rendercore.LUT3D
	orbitStr             string
	OrbitSet             bool `json:"-" yaml:"-" xml:"-"`
	OrbitAz              float32
	OrbitEl              float32 `json:"-" yaml:"-" xml:"-"`
	OrbitDist            float32
	camPosStr            string
	CamPosSet            bool `json:"-" yaml:"-" xml:"-"`
	CamPos               math3d.Vec3
	lookAtStr            string
	LookAtSet            bool `json:"-" yaml:"-" xml:"-"`
	LookAt               math3d.Vec3
	FocalLength          float64 `json:"-" yaml:"-" xml:"-"`
	lens                 lensFlags
	glareIn              glareFlags
	dofIn                DofFlags
	Dof                  *rendercore.DOF `json:"-" yaml:"-" xml:"-"`
	matcap               string
	targetTD             float64
	tdTexSize            int
	denoise              bool
	denoiseSet           bool
	denoiseAlbedo        bool
	denoiseFilter        string
	ClampRadiance        float64 `json:"-" yaml:"-" xml:"-"`
	Caustics             bool    `json:"-" yaml:"-" xml:"-"`
	TransmissiveShadows  bool    `json:"-" yaml:"-" xml:"-"`
	SubsurfaceWalk       bool    `json:"-" yaml:"-" xml:"-"`
	SubsurfaceAnisotropy float64 `json:"-" yaml:"-" xml:"-"`
	ShadowCatcher        bool
	shadowCatcherOpacity float64
	bgColorStr           string
	bgColorSet           bool
	bgColor              color.RGBA
	bgImagePath          string
	bgImg                image.Image
	Fast                 bool `json:"-" yaml:"-" xml:"-"`
	LookdevBalls         bool
	LightGroups          bool `json:"-" yaml:"-" xml:"-"`

	// BouncesGiven is set when -bounces or a batch job chose Bounces.
	BouncesGiven bool `json:"-" yaml:"-" xml:"-"`
}

func AddOutputFlags(fs *flag.FlagSet) *OutputFlags {
	o := &OutputFlags{
		Format:               rendercore.FormatPNG,
		Shading:              rendercore.ShadingLit,
		Renderer:             RendererRaster,
		Spp:                  64,
		Bounces:              3,
		Seed:                 1,
		Probes:               "auto",
		MotionBlur:           1,
		Shutter:              renderanime.DefaultShutter,
		WireColor:            renderlookdev.DefaultWireframeColor,
		cavityStrength:       float64(renderpasses.DefaultCavityStrength),
		freestyleColor:       renderpasses.DefaultFreestyleColor,
		freestyleWidth:       float64(renderpasses.DefaultFreestyleWidth),
		Ipd:                  renderlookdev.DefaultIPD,
		hdriStrength:         1.0,
		sunElevation:         renderpasses.DefaultNishitaOptions().SunElevationDeg,
		sunAzimuth:           renderpasses.DefaultNishitaOptions().SunAzimuthDeg,
		skySun:               true,
		bloomThreshold:       rendercore.DefaultBloomThreshold,
		bloomRadius:          rendercore.DefaultBloomRadius,
		saturation:           1.0,
		passepartout:         mediacore.DefaultPassepartoutOpacity,
		shadowCatcherOpacity: renderlookdev.DefaultShadowCatcherOpacity,
		denoiseAlbedo:        true,
		targetTD:             float64(rendercore.DefaultTargetTexelDensity),
		tdTexSize:            rendercore.DefaultTexelDensityTexSize,
	}
	fs.BoolVar(&o.Transparent, "transparent", false, "write the background as alpha 0 while preserving lighting; pathtrace renders two passes and requires PNG and a solid sky or inactive sky IBL")
	fs.BoolVar(&o.ShadowCatcher, "shadow-catcher", false, "composite an invisible ground plane at the scene's bottom that catches directional and contact shadows as dark alpha over transparent backgrounds (needs -transparent, -bg-color or -bg-image)")
	fs.Float64Var(&o.shadowCatcherOpacity, "shadow-catcher-opacity", renderlookdev.DefaultShadowCatcherOpacity, "maximum shadow alpha in (0, 1] for -shadow-catcher (default 0.65; needs -shadow-catcher)")
	fs.StringVar(&o.bgColorStr, "bg-color", "", "composite the render (with sky IBL preserved) over a solid `#rrggbb` backdrop colour; excludes -transparent and -bg-image")
	fs.StringVar(&o.bgImagePath, "bg-image", "", "composite the render (with sky IBL preserved) over a resized PNG/JPEG backplate `file`; excludes -transparent and -bg-color")
	fs.StringVar(&o.Format, "format", rendercore.FormatPNG, "output image `format`: png (8-bit sRGB), png16 (16-bit tone-mapped PNG), hdr (linear Radiance .hdr) or exr (linear half-float OpenEXR .exr)")
	fs.StringVar(&o.Shading, "shading", rendercore.ShadingLit, "shading `mode`: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv (UV checker), matcap, ao, weights (skin weights, a colour per joint), texel-density (px/m heatmap) or overdraw (per-pixel triangle coverage heatmap)")
	fs.StringVar(&o.matcap, "matcap", "", "MatCap `preset` (clay, pearl, chrome, normal) or PNG/JPEG sphere-map image file for -shading matcap")
	fs.Float64Var(&o.targetTD, "target-td", float64(rendercore.DefaultTargetTexelDensity), "target texel density in `px/m` for -shading texel-density (default 512; needs -shading texel-density)")
	fs.IntVar(&o.tdTexSize, "td-tex-size", rendercore.DefaultTexelDensityTexSize, "fallback texture size in `px` for untextured materials in -shading texel-density (default 1024; needs -shading texel-density)")
	fs.BoolVar(&o.Fast, "fast", false, "use the multi-core CPU fast high-poly preview rasterizer instead of the full software GPU pipeline (supports lit, anime, clay, matcap, normal, silhouette, unlit and depth shading)")
	fs.StringVar(&o.Renderer, "renderer", RendererRaster, "renderer `backend`: raster (software GPU) or pathtrace (offline path tracer, on a GPU with ray queries unless -device is cpu or the scene needs something the GPU path tracer lacks, which deviceFallback then names)")
	fs.Float64Var(&o.Adaptive, "adaptive", 0, AdaptiveHelp)
	fs.IntVar(&o.Spp, "spp", 64, fmt.Sprintf("path tracer samples per pixel `N` (1-%d; needs -renderer pathtrace)", lightbake.MaxCameraSamples))
	fs.IntVar(&o.Bounces, "bounces", 3, fmt.Sprintf("path tracer indirect bounces `N` (0-%d; needs -renderer pathtrace); %d unless given where something transmits light, which takes a bounce at each face of glass", lightbake.MaxCameraBounces, glassBounces))
	fs.Uint64Var(&o.Seed, "seed", 1, "path tracer deterministic random `seed` (positive; needs -renderer pathtrace)")
	fs.BoolVar(&o.denoise, "denoise", false, "remove the noise of a path-traced picture (needs -renderer pathtrace; on by default for a model file under kiln's studio lights): on the GPU under -device gpu, or auto where there is one, and deterministically on the CPU under -device cpu")
	fs.BoolVar(&o.denoiseAlbedo, "denoise-albedo", true, "demodulate surface albedo before denoising and remodulate afterward to preserve crisp texture detail (default true; needs -denoise-filter regression or atrous)")
	fs.StringVar(&o.denoiseFilter, "denoise-filter", string(renderlookdev.DenoiseFilterNetwork), "denoise `filter`: network (a small neural network trained on kiln's own renders, which keeps textures, shadows and reflections sharpest), regression (fits lighting gradients to position and normal, keeping soft shadows and falloff) or atrous (edge-stopping A-Trous wavelet, blurrier); needs -denoise")
	fs.Float64Var(&o.ClampRadiance, "clamp-radiance", 0, "clamp linear HDR path-traced pixel luminance to `max` before denoising and tone-mapping to suppress fireflies (0 disables; needs -renderer pathtrace)")
	fs.BoolVar(&o.Caustics, "caustics", false, "path-trace caustics: photons from point, spot and directional lights focused by glass and smooth mirrors onto diffuse surfaces, the same on every run for one -seed; turns on -transmissive-shadows unless it is set (needs -renderer pathtrace)")
	fs.BoolVar(&o.TransmissiveShadows, "transmissive-shadows", false, "let shadow rays through glass and other transmissive surfaces, tinted by their colour and Fresnel reflection, so their shadows take their colour instead of going black (needs -renderer pathtrace; on with -caustics)")
	fs.BoolVar(&o.SubsurfaceWalk, "subsurface-walk", false, "path-trace subsurface scattering as a random walk inside closed meshes whose material has a subsurface amount and radius, so light passes through thin parts such as ears and leaves, instead of the rasterizer's wrapped lighting (needs -renderer pathtrace)")
	fs.Float64Var(&o.SubsurfaceAnisotropy, "subsurface-anisotropy", 0, "Henyey-Greenstein phase `g` of -subsurface-walk in (-1, 1): positive scatters light onward, as skin and wax do, negative back, 0 evenly (needs -subsurface-walk)")
	fs.StringVar(&o.Probes, "probes", "auto", "unbaked reflectionProbe and lightProbeGrid `mode`: auto (bake at authored pose, cached by scene hash) or off")
	fs.IntVar(&o.MotionBlur, "motion-blur", 1, fmt.Sprintf("sub-frame motion-blur samples `N` per frame (1-%d, 1 disables motion blur; needs -anim). CPU time grows linearly with N; small frames render up to 4 sub-frames in parallel, so their wall-clock time grows more slowly", renderanime.MaxMotionBlurSamples))
	fs.Float64Var(&o.Shutter, "shutter", renderanime.DefaultShutter, "shutter open fraction `F` of one frame interval (0 < F <= 1; needs -anim)")
	fs.StringVar(&o.Panorama, "panorama", "", "panoramic projection `mode`: equirect renders a 360x180 equirectangular image from 6 cube faces of ceil(W/pi) px (needs 2:1 -size)")
	fs.StringVar(&o.motionPath, "motion-path", "", "comma-separated object `ids` whose animated world-space path is drawn over the rendered image (needs -anim)")
	fs.StringVar(&o.regionStr, "region", "", "crop render to sub-rectangle `X,Y,W,H` in output pixels (0 <= X,Y; W,H > 0; inside -size), matching full-frame projection and shadows")
	fs.StringVar(&o.depthRangeStr, "depth-range", "", "linear view-depth range `near,far` (0 < near < far) in metres for -shading depth and -passes depth, near white and far black, or the reverse with -renderer pathtrace (default fitted to what the camera sees, once for a whole clip, and recorded as depthRange in the -json document or the frames manifest; -panorama takes the camera's near and far planes)")
	fs.StringVar(&o.passesStr, "passes", "", "comma-separated AOV `passes` to write in one run (beauty, unlit, depth, normal, id, ao, position, uv, material-id, mist, roughness, metallic, emission, albedo, diffuse, specular, velocity/motion, cryptomatte, variance, or all); writes <out>.<pass>.png or packs all passes as named channels into one file when -format exr, and records idMap/materialIDMap/cryptomatteManifest when id/material-id/cryptomatte are included")
	fs.Float64Var(&o.mistStart, "mist-start", 0, "camera distance in `metres` where the mist AOV pass starts (0 auto-fits to scene bounds)")
	fs.Float64Var(&o.mistDepth, "mist-depth", 0, "depth range in `metres` over which the mist AOV pass ramps from 0 to 1 (0 auto-fits to camera/scene bounds)")
	fs.StringVar(&o.mistFalloff, "mist-falloff", rendercore.MistFalloffQuadratic, "mist AOV pass falloff `curve`: quadratic (default) or linear")
	fs.BoolVar(&o.Cavity, "cavity", false, "enable Blender Workbench screen-space cavity shading (brightens convex ridges, darkens concave valleys; applies to lit, clay and matcap shading)")
	fs.Float64Var(&o.cavityStrength, "cavity-strength", float64(renderpasses.DefaultCavityStrength), "screen-space cavity shading intensity `factor` (positive; needs -cavity)")
	fs.BoolVar(&o.Freestyle, "freestyle", false, "composite Blender Freestyle-style edge-detected ink lines (silhouettes, object/material boundaries, and surface creases) over the render")
	fs.StringVar(&o.freestyleColorStr, "freestyle-color", "", "hex `#rrggbb` ink colour for -freestyle lines (default #12141a; needs -freestyle)")
	fs.Float64Var(&o.freestyleWidth, "freestyle-width", float64(renderpasses.DefaultFreestyleWidth), "anti-aliased ink line width in `pixels` for -freestyle (default 1.5; needs -freestyle)")
	fs.IntVar(&o.OnionSkin, "onion-skin", 0, "composite `N` previous frames (blue-cyan) and N next frames (green-orange) behind the current frame with exponential opacity falloff (0 disables; needs -anim)")
	fs.BoolVar(&o.Wireframe, "wireframe", false, "overlay depth-tested 1 px triangle edges on top of the output image (independent of -ss)")
	fs.StringVar(&o.wireframeColor, "wireframe-color", "", "hex `#rrggbb` colour for -wireframe edges (default #141820; needs -wireframe)")
	fs.BoolVar(&o.wireframeQuads, "wireframe-quads", false, "hide paired interior diagonals of coplanar/low-dihedral quads in -wireframe overlay (like Blender Optimal Display; needs -wireframe)")
	fs.BoolVar(&o.Grid, "grid", false, "overlay a depth-tested 1 m floor grid on y=0 with RGB world origin axes (X red, Y green, Z blue)")
	fs.BoolVar(&o.Bounds, "bounds", false, "overlay world-space AABB wireframes around every visible drawable object")
	fs.BoolVar(&o.Guides, "guides", false, "overlay composition guides: rule-of-thirds lines, center crosshair, and action/title safe frames")
	fs.StringVar(&o.guideStyleStr, "guide-style", "", "comma-separated composition guide `styles`: thirds, golden, diagonals, center, safe, passepartout or all (implies -guides)")
	fs.Float64Var(&o.passepartout, "passepartout", mediacore.DefaultPassepartoutOpacity, "dimmed outer border `opacity` in [0, 1] outside the action-safe frame (default 0.5 when passepartout is enabled; implies -guides)")
	fs.BoolVar(&o.Stamp, "stamp", false, "burn a metadata strip (scene, size, frame/time, camera, shading) into the bottom of the frame")
	fs.BoolVar(&o.LookdevBalls, "lookdev-balls", false, "composite Blender-style lookdev calibration spheres (chrome mirror and 18% middle-grey matte) and a 6-chip Color Checker strip into the bottom-right corner")
	fs.BoolVar(&o.LightGroups, "light-groups", false, "split direct lighting (diffuse and GGX specular) into separate per-light output images (<stem>_light_<name>.png or .exr) and record lightGroups in -json")
	fs.BoolVar(&o.Skeleton, "skeleton", false, "overlay X-ray armature bones and joint diamonds for skinned rigs (or parent-child rig links)")
	fs.BoolVar(&o.Gizmos, "gizmos", false, "overlay wireframe gizmos for scene lights (sun/point/spot/area) and non-active cameras")
	fs.BoolVar(&o.Colliders, "colliders", false, "overlay the colliders NSGo Game builds from the models' collision nodes (-col, -colonly, -boxcolonly and the like, as kiln mesh -collision writes), green for solid ones and amber for triggers, darker where the model hides them")
	fs.StringVar(&o.View, "view", "", "standard Blender-style viewpoint `preset` auto-framed to the scene (or -frame-object): front, back, right, left, top, bottom, isometric (true isometric, 35.264 degrees down) and dimetric (2:1 pixel-art dimetric, 30 degrees down), all orthographic, or iso (3/4 perspective); excludes -camera")
	fs.StringVar(&o.FrameObject, "frame-object", "", "auto-frame the camera tightly around object `id` and its descendants (like Blender Numpad .)")
	fs.Float64Var(&o.ExposureEV, "exposure", 0, "color management exposure compensation in stops `EV` (overrides scene exposure; 0 EV = 1.0x, +1 EV = 2.0x)")
	fs.StringVar(&o.Tonemap, "tonemap", "", "color management view transform `curve`: none, reinhard, aces, neutral, agx or falsecolor (exposure heatmap)")
	fs.StringVar(&o.Look, "look", "", "color management contrast `look`: none, punchy, high-contrast, medium-high or low-contrast")
	fs.Float64Var(&o.Gamma, "gamma", 0, "display `gamma` override (positive, e.g. 2.2; 0 uses exact sRGB OETF or scene value)")
	fs.StringVar(&o.isolateStr, "isolate", "", "comma-separated object `ids` to isolate (render only these objects and descendants, keeping lights and cameras)")
	fs.StringVar(&o.hideStr, "hide", "", "comma-separated object `ids` (and descendants) to hide from rendering")
	fs.StringVar(&o.holdoutStr, "holdout", "", "comma-separated object `ids` (and descendants) rendered as Blender-style holdout mattes: they still occlude what is behind them but cut an anti-aliased hole in the beauty image and its alpha (needs -transparent, -bg-color or -bg-image)")
	fs.StringVar(&o.Stereo, "stereo", "", "stereoscopic 3D `mode`: sbs (side-by-side 2WxH), tb (top-bottom Wx2H) or anaglyph (red-cyan WxH)")
	fs.Float64Var(&o.Ipd, "ipd", renderlookdev.DefaultIPD, "interocular distance in `metres` between left and right stereo cameras (default 0.065; needs -stereo)")
	fs.Float64Var(&o.Convergence, "convergence", 0, "stereo convergence distance in `metres` (0 keeps parallel eyes; needs -stereo)")
	fs.BoolVar(&o.Studio, "studio", false, "override scene lighting with a calibrated 3-point studio lookdev rig (warm key, cool fill, back rim) and neutral backdrop")
	fs.StringVar(&o.studioPreset, "studio-preset", "", "studio lighting `preset`: 3-point, rembrandt, rim, product, outdoor, dramatic or flat (implies -studio)")
	fs.BoolVar(&o.studioFloor, "studio-floor", true, StudioFloorHelp)
	fs.StringVar(&o.paperStr, "paper", "", PaperHelp)
	fs.Float64Var(&o.studioRotate, "studio-rotate", 0, "rotate the studio lighting rig around world Y in `degrees` (needs -studio or -studio-preset)")
	fs.StringVar(&o.hdriPath, "hdri", "", "override the scene sky and IBL with an equirectangular .hdr or .exr `file`")
	fs.Float64Var(&o.hdriRotate, "hdri-rotate", 0, "rotate the -hdri sky and IBL around world Y in `degrees` (needs -hdri)")
	fs.Float64Var(&o.hdriStrength, "hdri-strength", 1.0, "IBL intensity multiplier for -hdri (non-negative, default 1; needs -hdri)")
	fs.StringVar(&o.sky, "sky", "", "override the scene sky and IBL with a procedural physical sky `model`: nishita (Cycles Rayleigh + Mie + ozone atmosphere); excludes -hdri")
	fs.StringVar(&o.skyPreset, "sky-preset", "", "Nishita physical sky `preset`: noon, golden-hour, sunset, overcast or twilight (implies -sky nishita)")
	fs.Float64Var(&o.sunElevation, "sun-elevation", renderpasses.DefaultNishitaOptions().SunElevationDeg, "sun elevation angle in `degrees` (-5..90, default 25; needs -sky nishita or -sky-preset)")
	fs.Float64Var(&o.sunAzimuth, "sun-azimuth", renderpasses.DefaultNishitaOptions().SunAzimuthDeg, "sun azimuth angle in `degrees` (0..360, default 135; needs -sky nishita or -sky-preset)")
	o.sunAt.Define(fs)
	fs.BoolVar(&o.skySun, "sky-sun", true, "add a matching directional sun light for -sky nishita (default true; needs -sky nishita or -sky-preset)")
	fs.Float64Var(&o.bloom, "bloom", 0, "fog-glow bloom `intensity` on bright highlights (non-negative; 0 disables)")
	fs.Float64Var(&o.bloomThreshold, "bloom-threshold", rendercore.DefaultBloomThreshold, "linear luminance `threshold` for -bloom (non-negative, default 0.8; needs -bloom)")
	fs.Float64Var(&o.bloomRadius, "bloom-radius", rendercore.DefaultBloomRadius, "Gaussian blur `radius` in pixels for -bloom (positive, default 12; needs -bloom)")
	fs.Float64Var(&o.vignette, "vignette", 0, "smooth radial edge darkening `amount` in [0, 1] (0 disables)")
	fs.StringVar(&o.liftStr, "lift", "", "Blender Color Balance shadow lift RGB `r,g,b` (default 1,1,1; >1 lifts shadows, <1 deepens)")
	fs.StringVar(&o.gainStr, "gain", "", "Blender Color Balance highlight gain RGB `r,g,b` (default 1,1,1)")
	fs.Float64Var(&o.saturation, "saturation", 1.0, "color saturation `multiplier` (non-negative, default 1; 0 grayscale, >1 more vivid)")
	fs.Float64Var(&o.sharpen, "sharpen", 0, "unsharp-mask sharpen `strength` in [0, 1] (0 disables)")
	fs.Float64Var(&o.chromaticAberration, "chromatic-aberration", 0, "radial red/blue chromatic aberration shift in `px` at frame corners (non-negative; 0 disables)")
	fs.StringVar(&o.lutPath, "lut", "", "apply a 3D .cube LUT `file` with trilinear interpolation")
	fs.StringVar(&o.orbitStr, "orbit", "", "free orbit camera `az,el[,dist]` in degrees (azimuth 0=+Z, elevation -89..89, optional radius metres) circling -look-at, else the centre of the scene or -frame-object, with the scene camera's field of view (40 degrees without one) unless -focal-length; excludes -camera and -view")
	fs.StringVar(&o.camPosStr, "cam-pos", "", "free camera world position `x,y,z` in metres aimed at -look-at or the scene center, with the scene camera's field of view (40 degrees without one) unless -focal-length; excludes -camera, -view and -orbit")
	fs.StringVar(&o.lookAtStr, "look-at", "", "aim the camera at world point `x,y,z` in metres; -orbit circles it")
	fs.Float64Var(&o.FocalLength, "focal-length", 0, "override perspective camera lens focal length in `mm` (35mm full-frame equivalent, e.g. 24 wide, 50 standard, 85 portrait)")
	o.lens.define(fs)
	o.glareIn.define(fs)
	o.dofIn.Define(fs)
	return o
}

// glassBounces is how many bounces a path has in a picture with something that transmits light when -bounces is not given: light through a full glass crosses eight faces and more, and where its path ends before that the glass is black.
const glassBounces = 16

// TracedBounces is how many bounces the path tracer gives a picture of b.
func (o *OutputFlags) TracedBounces(b *scenemodel.Built) int {
	if o.BouncesGiven || o.Bounces >= glassBounces || b == nil {
		return o.Bounces
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			if d.Parts[i].Material.Transmission > 0 {
				return glassBounces
			}
		}
	}
	return o.Bounces
}

// validateRenderer checks -renderer and the path tracer's flags; set names the flags that were given.
func (o *OutputFlags) validateRenderer(set map[string]bool, c *clicore.Common) error {
	o.BouncesGiven = set["bounces"]
	switch o.Renderer {
	case RendererRaster:
		for _, name := range []string{"spp", "adaptive", "bounces", "seed", "denoise", "denoise-albedo", "denoise-filter", "clamp-radiance", "caustics", "transmissive-shadows", "subsurface-walk", "subsurface-anisotropy"} {
			if set[name] && (name != "seed" || !o.SeedModel) {
				return clicore.Usagef("-%s needs -renderer pathtrace", name)
			}
		}
	case RendererPathtrace:
		if o.Transparent && o.Format != rendercore.FormatPNG {
			return clicore.Usagef("transparent path tracing requires -format png")
		}
		for _, name := range []string{"msaa", "ss", "fxaa", "shading", "fog-shadow-samples", "bg-color", "bg-image", "panorama", "probes", "depth-range"} {
			if set[name] {
				if name == "depth-range" && strings.TrimSpace(o.passesStr) != "" {
					continue
				}
				return clicore.Usagef("-%s does not apply to -renderer pathtrace", name)
			}
		}
		if o.Format == rendercore.FormatPNG16 {
			return clicore.Usagef("-format png16 does not apply to -renderer pathtrace (use png, hdr or exr)")
		}
		if err := ValidateAdaptive(o.Adaptive); err != nil {
			return err
		}
		if o.Spp < 1 || o.Spp > lightbake.MaxCameraSamples {
			return clicore.Usagef("-spp must be between 1 and %d, got %d", lightbake.MaxCameraSamples, o.Spp)
		}
		if o.Bounces < 0 || o.Bounces > lightbake.MaxCameraBounces {
			return clicore.Usagef("-bounces must be between 0 and %d, got %d", lightbake.MaxCameraBounces, o.Bounces)
		}
		if o.Seed == 0 {
			return clicore.Usagef("-seed must be positive")
		}
		if set["clamp-radiance"] && (math.IsNaN(o.ClampRadiance) || math.IsInf(o.ClampRadiance, 0) || o.ClampRadiance < 0) {
			return clicore.Usagef("-clamp-radiance must be finite and non-negative, got %v", o.ClampRadiance)
		}
		if o.Caustics && !set["transmissive-shadows"] {
			o.TransmissiveShadows = true
		}
		if set["subsurface-anisotropy"] && !o.SubsurfaceWalk {
			return clicore.Usagef("-subsurface-anisotropy needs -subsurface-walk")
		}
		if math.IsNaN(o.SubsurfaceAnisotropy) || o.SubsurfaceAnisotropy <= -1 || o.SubsurfaceAnisotropy >= 1 {
			return clicore.Usagef("-subsurface-anisotropy must be in (-1, 1), got %v", o.SubsurfaceAnisotropy)
		}
		o.denoiseSet = set["denoise"]
		if set["denoise-albedo"] && !o.denoise {
			return clicore.Usagef("-denoise-albedo needs -denoise")
		}
		if set["denoise-filter"] && !o.denoise {
			return clicore.Usagef("-denoise-filter needs -denoise")
		}
		filter, err := renderlookdev.ParseDenoiseFilter(o.denoiseFilter)
		if err != nil {
			return clicore.Usagef("-%v", err)
		}
		o.denoiseFilter = string(filter)
		if set["denoise-albedo"] && filter == renderlookdev.DenoiseFilterNetwork {
			return clicore.Usagef("-denoise-albedo applies to -denoise-filter regression and atrous only")
		}
		if c.Size.W > lightbake.MaxCameraImageSize || c.Size.H > lightbake.MaxCameraImageSize {
			return clicore.Usagef("-size must be at most %dx%d with -renderer pathtrace, got %s", lightbake.MaxCameraImageSize, lightbake.MaxCameraImageSize, c.Size.String())
		}
	default:
		return clicore.Usagef("-renderer must be %q or %q, got %q", RendererRaster, RendererPathtrace, o.Renderer)
	}
	return nil
}

// validatePaper reads -paper, which needs a studio floor to colour.
func (o *OutputFlags) validatePaper(set map[string]bool) error {
	if !set["paper"] {
		return nil
	}
	for _, name := range []string{"transparent", "bg-color", "bg-image", "panorama", "stereo", "onion-skin", "holdout"} {
		if set[name] {
			return clicore.Usagef("-paper colours the studio floor, which -%s leaves out", name)
		}
	}
	if !o.studioFloor {
		return clicore.Usagef("-paper colours the studio floor, which -studio-floor=false leaves out")
	}
	col, err := ParseNamedHexColor("-paper", o.paperStr)
	if err != nil {
		return err
	}
	o.paper = &col
	return nil
}

func (o *OutputFlags) Validate(fs *flag.FlagSet, c *clicore.Common) error {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

	o.Format = strings.ToLower(strings.TrimSpace(o.Format))
	if err := renderpasses.ValidateFormat(o.Format); err != nil {
		return clicore.Usagef("-%s", err.Error())
	}
	if o.Transparent && o.Format == rendercore.FormatHDR {
		return clicore.Usagef("-transparent cannot be used with -format hdr (Radiance HDR has no alpha channel; use png, png16 or exr)")
	}
	o.Shading = strings.ToLower(strings.TrimSpace(o.Shading))
	if o.Shading == rendercore.ShadingAnime && o.Format != rendercore.FormatPNG {
		return clicore.Usagef("-shading anime requires -format png")
	}
	if o.Fast {
		if err := renderlookdev.ValidateFastShading(o.Shading); err != nil {
			return clicore.Usagef("-shading with -fast must be lit, anime, clay, matcap, normal, silhouette, unlit or depth, got %q", o.Shading)
		}
	} else if _, err := rendercore.ParseShading(o.Shading); err != nil {
		return clicore.Usagef("-shading must be lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao, weights, texel-density or overdraw, got %q", o.Shading)
	}
	if set["target-td"] {
		if o.Shading != rendercore.ShadingTexelDensity {
			return clicore.Usagef("-target-td needs -shading texel-density")
		}
		if math.IsNaN(o.targetTD) || math.IsInf(o.targetTD, 0) || o.targetTD <= 0 {
			return clicore.Usagef("-target-td must be positive, got %v", o.targetTD)
		}
	}
	if set["td-tex-size"] {
		if o.Shading != rendercore.ShadingTexelDensity {
			return clicore.Usagef("-td-tex-size needs -shading texel-density")
		}
		if o.tdTexSize <= 0 {
			return clicore.Usagef("-td-tex-size must be positive, got %d", o.tdTexSize)
		}
	}
	o.matcap = strings.TrimSpace(o.matcap)
	if renderlookdev.IsMatcapPreset(o.matcap) {
		o.matcap = strings.ToLower(o.matcap)
	}
	if o.matcap != "" {
		if o.Shading != rendercore.ShadingMatcap {
			return clicore.Usagef("-matcap needs -shading matcap")
		}
		if err := renderlookdev.ValidateMatcap(o.matcap); err != nil {
			return clicore.Usagef("-%v", err)
		}
	}
	o.Renderer = strings.ToLower(strings.TrimSpace(o.Renderer))
	if o.Fast {
		if o.Renderer == RendererPathtrace {
			return clicore.Usagef("-fast cannot be used with -renderer pathtrace")
		}
		if o.Format != rendercore.FormatPNG {
			return clicore.Usagef("-fast requires -format png, got %q", o.Format)
		}
		for _, name := range []string{"panorama", "stereo"} {
			if set[name] {
				return clicore.Usagef("-%s cannot be used with -fast", name)
			}
		}
		if o.MotionBlur > 1 {
			return clicore.Usagef("-motion-blur cannot be used with -fast")
		}
	}
	if err := o.validateRenderer(set, c); err != nil {
		return err
	}
	o.Probes = strings.ToLower(strings.TrimSpace(o.Probes))
	if o.Probes != "auto" && o.Probes != "off" {
		return clicore.Usagef("-probes must be auto or off, got %q", o.Probes)
	}
	o.Panorama = strings.ToLower(strings.TrimSpace(o.Panorama))
	if o.Panorama != "" && o.Panorama != renderpasses.PanoramaEquirect {
		return clicore.Usagef("-panorama must be %q, got %q", renderpasses.PanoramaEquirect, o.Panorama)
	}
	if o.Panorama == renderpasses.PanoramaEquirect {
		if c.Size.W != 2*c.Size.H {
			return clicore.Usagef("-panorama equirect requires a 2:1 -size (W == 2*H), got %dx%d (for example %dx%d)", c.Size.W, c.Size.H, 2*c.Size.H, c.Size.H)
		}
		face := renderpasses.PanoramaFaceSize(c.Size.W)
		if face*c.Ss > clicore.MaxEdge {
			return clicore.Usagef("-panorama equirect with -size %s and -ss %d needs %dx%d faces, larger than %dx%d", c.Size.String(), c.Ss, face*c.Ss, face*c.Ss, clicore.MaxEdge, clicore.MaxEdge)
		}
	}
	if o.MotionBlur < 1 || o.MotionBlur > renderanime.MaxMotionBlurSamples {
		return clicore.Usagef("-motion-blur must be between 1 and %d, got %d", renderanime.MaxMotionBlurSamples, o.MotionBlur)
	}
	if math.IsNaN(o.Shutter) || math.IsInf(o.Shutter, 0) || o.Shutter <= 0 || o.Shutter > 1 {
		return clicore.Usagef("-shutter must be in (0, 1], got %v", o.Shutter)
	}
	if c.Anim == "" {
		var bad []string
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "motion-blur" || f.Name == "shutter" {
				bad = append(bad, "-"+f.Name)
			}
		})
		if len(bad) == 1 {
			return clicore.Usagef("%s needs -anim, the cutscene it blurs", bad[0])
		}
		if len(bad) == 2 {
			return clicore.Usagef("%s need -anim, the cutscene they blur", strings.Join(bad, " and "))
		}
	}
	ids, err := clicore.ParseIDs(o.motionPath)
	if err != nil {
		return err
	}
	if len(ids) > 0 && c.Anim == "" {
		return clicore.Usagef("-motion-path needs -anim, whose frames it samples")
	}
	if len(ids) > 0 && o.Panorama != "" {
		return clicore.Usagef("-motion-path cannot be used with -panorama")
	}
	if len(ids) > 0 && rendercore.IsLinearFormat(o.Format) {
		return clicore.Usagef("-motion-path cannot be used with linear HDR -format %s", o.Format)
	}
	o.MotionPathIDs = ids
	if strings.TrimSpace(o.regionStr) != "" {
		if o.Panorama != "" {
			return clicore.Usagef("-region cannot be used with -panorama")
		}
		rect, err := parseRegion(o.regionStr, c.Size.W, c.Size.H)
		if err != nil {
			return err
		}
		o.region = rect
	}
	if strings.TrimSpace(o.depthRangeStr) != "" {
		near, far, err := parseDepthRange(o.depthRangeStr)
		if err != nil {
			return err
		}
		o.depthNear, o.depthFar = near, far
	}
	if strings.TrimSpace(o.passesStr) != "" {
		if set["shading"] {
			return clicore.Usagef("-passes and -shading cannot be used together")
		}
		if o.Panorama != "" {
			return clicore.Usagef("-passes cannot be used with -panorama")
		}
		passes, err := ParsePasses(o.passesStr)
		if err != nil {
			return err
		}
		o.Passes = passes
	}
	if set["mist-start"] && (math.IsNaN(o.mistStart) || math.IsInf(o.mistStart, 0) || o.mistStart < 0) {
		return clicore.Usagef("-mist-start must be non-negative, got %v", o.mistStart)
	}
	if set["mist-depth"] && (math.IsNaN(o.mistDepth) || math.IsInf(o.mistDepth, 0) || o.mistDepth <= 0) {
		return clicore.Usagef("-mist-depth must be positive, got %v", o.mistDepth)
	}
	o.mistFalloff = strings.ToLower(strings.TrimSpace(o.mistFalloff))
	if err := rendercore.ValidateMistFalloff(o.mistFalloff); err != nil {
		return clicore.Usagef("-%v", err)
	}
	if o.Cavity {
		if o.Panorama != "" {
			return clicore.Usagef("-cavity cannot be used with -panorama")
		}
		if o.Renderer != RendererPathtrace && o.Shading != rendercore.ShadingLit && o.Shading != rendercore.ShadingClay && o.Shading != rendercore.ShadingMatcap {
			return clicore.Usagef("-cavity requires -shading lit, clay or matcap, got %q", o.Shading)
		}
		if math.IsNaN(o.cavityStrength) || math.IsInf(o.cavityStrength, 0) || o.cavityStrength <= 0 {
			return clicore.Usagef("-cavity-strength must be positive, got %v", o.cavityStrength)
		}
	} else if set["cavity-strength"] {
		return clicore.Usagef("-cavity-strength needs -cavity")
	}
	if o.Freestyle {
		if o.Panorama != "" {
			return clicore.Usagef("-freestyle cannot be used with -panorama")
		}
		if rendercore.IsLinearFormat(o.Format) {
			return clicore.Usagef("-freestyle cannot be used with linear HDR -format %s", o.Format)
		}
		if math.IsNaN(o.freestyleWidth) || math.IsInf(o.freestyleWidth, 0) || o.freestyleWidth <= 0 || o.freestyleWidth > 32 {
			return clicore.Usagef("-freestyle-width must be in (0, 32], got %v", o.freestyleWidth)
		}
	} else {
		if strings.TrimSpace(o.freestyleColorStr) != "" {
			return clicore.Usagef("-freestyle-color needs -freestyle")
		}
		if set["freestyle-width"] {
			return clicore.Usagef("-freestyle-width needs -freestyle")
		}
	}
	if strings.TrimSpace(o.freestyleColorStr) != "" {
		col, err := ParseNamedHexColor("-freestyle-color", o.freestyleColorStr)
		if err != nil {
			return err
		}
		o.freestyleColor = col
	}
	if o.OnionSkin < 0 || o.OnionSkin > 12 {
		return clicore.Usagef("-onion-skin must be between 0 and 12, got %d", o.OnionSkin)
	}
	if o.OnionSkin > 0 {
		if c.Anim == "" {
			return clicore.Usagef("-onion-skin needs -anim, whose frames it ghosts")
		}
		if o.Panorama != "" {
			return clicore.Usagef("-onion-skin cannot be used with -panorama")
		}
		if rendercore.IsLinearFormat(o.Format) {
			return clicore.Usagef("-onion-skin cannot be used with linear HDR -format %s", o.Format)
		}
	}
	if o.Wireframe {
		if o.Panorama != "" {
			return clicore.Usagef("-wireframe cannot be used with -panorama")
		}
		if rendercore.IsLinearFormat(o.Format) {
			return clicore.Usagef("-wireframe cannot be used with linear HDR -format %s", o.Format)
		}
	} else {
		if strings.TrimSpace(o.wireframeColor) != "" {
			return clicore.Usagef("-wireframe-color needs -wireframe")
		}
		if o.wireframeQuads {
			return clicore.Usagef("-wireframe-quads needs -wireframe")
		}
	}
	if strings.TrimSpace(o.wireframeColor) != "" {
		col, err := ParseHexColor(o.wireframeColor)
		if err != nil {
			return err
		}
		o.WireColor = col
	}
	o.View = strings.ToLower(strings.TrimSpace(o.View))
	if o.View != "" {
		if !scenecore6.ValidView(o.View) {
			return clicore.Usagef("-view must be front, back, right, left, top, bottom, iso, isometric or dimetric, or use -orbit az,el for any other angle; got %q", o.View)
		}
		if c.Camera != "" {
			return clicore.Usagef("-view and -camera cannot be used together")
		}
	}
	if strings.TrimSpace(o.orbitStr) != "" {
		if c.Camera != "" {
			return clicore.Usagef("-orbit and -camera cannot be used together")
		}
		if o.View != "" {
			return clicore.Usagef("-orbit and -view cannot be used together")
		}
		az, el, dist, err := ParseOrbit(o.orbitStr)
		if err != nil {
			return err
		}
		o.OrbitSet, o.OrbitAz, o.OrbitEl, o.OrbitDist = true, az, el, dist
	}
	if strings.TrimSpace(o.camPosStr) != "" {
		if c.Camera != "" {
			return clicore.Usagef("-cam-pos and -camera cannot be used together")
		}
		if o.View != "" {
			return clicore.Usagef("-cam-pos and -view cannot be used together")
		}
		if o.OrbitSet {
			return clicore.Usagef("-cam-pos and -orbit cannot be used together")
		}
		v, err := ParseVec3Flag("-cam-pos", o.camPosStr)
		if err != nil {
			return err
		}
		o.CamPosSet, o.CamPos = true, v
	}
	if strings.TrimSpace(o.lookAtStr) != "" {
		v, err := ParseVec3Flag("-look-at", o.lookAtStr)
		if err != nil {
			return err
		}
		o.LookAtSet, o.LookAt = true, v
	}
	if set["focal-length"] && (math.IsNaN(o.FocalLength) || math.IsInf(o.FocalLength, 0) || o.FocalLength < 4 || o.FocalLength > 1000) {
		return clicore.Usagef("-focal-length must be between 4 and 1000 mm, got %v", o.FocalLength)
	}
	o.FrameObject = strings.TrimSpace(o.FrameObject)
	if o.Dof, err = o.dofIn.Parse(set); err != nil {
		return err
	}
	if o.Dof != nil && o.Fast {
		return clicore.Usagef("-dof-focus, -dof-range and -dof-blur need the raster or pathtrace renderer, not -fast")
	}
	o.ExposureSet = set["exposure"]
	if o.ExposureSet && (math.IsNaN(o.ExposureEV) || math.IsInf(o.ExposureEV, 0)) {
		return clicore.Usagef("-exposure must be a finite EV value, got %v", o.ExposureEV)
	}
	o.Tonemap = strings.ToLower(strings.TrimSpace(o.Tonemap))
	if o.Shading == rendercore.ShadingAnime && (o.Tonemap != "" || set["gamma"]) {
		return clicore.Usagef("-shading anime uses its own display transform and cannot be combined with -tonemap or -gamma")
	}
	if o.Tonemap != "" {
		if _, _, err := rendercore.ParseToneMap(o.Tonemap); err != nil {
			return clicore.Usagef("-%v", err)
		}
	}
	if set["gamma"] && (math.IsNaN(o.Gamma) || math.IsInf(o.Gamma, 0) || o.Gamma <= 0) {
		return clicore.Usagef("-gamma must be positive, got %v", o.Gamma)
	}
	if strings.TrimSpace(o.Look) != "" {
		parsedLook, err := rendercore.ParseLook(o.Look)
		if err != nil {
			return clicore.Usagef("-%v", err)
		}
		o.Look = parsedLook
	}
	if strings.TrimSpace(o.studioPreset) != "" {
		preset, err := scenecore6.ParseStudioPreset(o.studioPreset)
		if err != nil {
			return clicore.Usagef("-%v", err)
		}
		o.studioPreset = preset
	}
	if set["studio-rotate"] {
		if !o.studioActive() {
			return clicore.Usagef("-studio-rotate needs -studio or -studio-preset")
		}
		if math.IsNaN(o.studioRotate) || math.IsInf(o.studioRotate, 0) {
			return clicore.Usagef("-studio-rotate must be a finite angle in degrees, got %v", o.studioRotate)
		}
	}
	o.hdriPath = strings.TrimSpace(o.hdriPath)
	o.hdriStrengthSet = set["hdri-strength"]
	if o.hdriPath == "" {
		if set["hdri-rotate"] {
			return clicore.Usagef("-hdri-rotate needs -hdri")
		}
		if set["hdri-strength"] {
			return clicore.Usagef("-hdri-strength needs -hdri")
		}
	} else {
		if set["hdri-rotate"] && (math.IsNaN(o.hdriRotate) || math.IsInf(o.hdriRotate, 0)) {
			return clicore.Usagef("-hdri-rotate must be a finite angle in degrees, got %v", o.hdriRotate)
		}
		if o.hdriStrengthSet && (math.IsNaN(o.hdriStrength) || math.IsInf(o.hdriStrength, 0) || o.hdriStrength < 0) {
			return clicore.Usagef("-hdri-strength must be finite and non-negative, got %v", o.hdriStrength)
		}
	}
	o.sky = strings.ToLower(strings.TrimSpace(o.sky))
	if o.sky != "" && o.sky != "nishita" {
		return clicore.Usagef("-sky must be nishita, got %q", o.sky)
	}
	if strings.TrimSpace(o.skyPreset) != "" {
		p, err := renderpasses.ParseNishitaPreset(o.skyPreset)
		if err != nil {
			return clicore.Usagef("-sky-preset: %v", err)
		}
		o.skyPreset = p
		o.sky = "nishita"
	}
	o.sunElevationSet = set["sun-elevation"]
	o.sunAzimuthSet = set["sun-azimuth"]
	pos, placed, err := o.sunAt.Position(set)
	if err != nil {
		return err
	}
	if placed {
		o.sunPos = &pos
	}
	if !o.skyActive() {
		if o.sunAt.active() {
			return clicore.Usagef("-sun-at needs -sky nishita or -sky-preset")
		}
		if o.sunElevationSet {
			return clicore.Usagef("-sun-elevation needs -sky nishita or -sky-preset")
		}
		if o.sunAzimuthSet {
			return clicore.Usagef("-sun-azimuth needs -sky nishita or -sky-preset")
		}
		if set["sky-sun"] {
			return clicore.Usagef("-sky-sun needs -sky nishita or -sky-preset")
		}
	} else {
		if o.hdriPath != "" {
			return clicore.Usagef("-sky and -hdri cannot be used together")
		}
		opts, err := o.nishitaOptions()
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		if err := opts.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
	}
	if set["bloom"] && (math.IsNaN(o.bloom) || math.IsInf(o.bloom, 0) || o.bloom < 0) {
		return clicore.Usagef("-bloom must be finite and non-negative, got %v", o.bloom)
	}
	o.bloomThresholdSet = set["bloom-threshold"]
	if o.bloom <= 0 {
		if o.bloomThresholdSet {
			return clicore.Usagef("-bloom-threshold needs -bloom")
		}
		if set["bloom-radius"] {
			return clicore.Usagef("-bloom-radius needs -bloom")
		}
	} else {
		if o.bloomThresholdSet && (math.IsNaN(o.bloomThreshold) || math.IsInf(o.bloomThreshold, 0) || o.bloomThreshold < 0) {
			return clicore.Usagef("-bloom-threshold must be finite and non-negative, got %v", o.bloomThreshold)
		}
		if set["bloom-radius"] && (math.IsNaN(o.bloomRadius) || math.IsInf(o.bloomRadius, 0) || o.bloomRadius <= 0) {
			return clicore.Usagef("-bloom-radius must be positive, got %v", o.bloomRadius)
		}
	}
	if set["vignette"] && (math.IsNaN(o.vignette) || math.IsInf(o.vignette, 0) || o.vignette < 0 || o.vignette > 1) {
		return clicore.Usagef("-vignette must be in [0, 1], got %v", o.vignette)
	}
	if strings.TrimSpace(o.liftStr) != "" {
		v, err := ParseRGBTripletFlag("-lift", o.liftStr)
		if err != nil {
			return err
		}
		o.lift, o.liftSet = v, true
	}
	if strings.TrimSpace(o.gainStr) != "" {
		v, err := ParseRGBTripletFlag("-gain", o.gainStr)
		if err != nil {
			return err
		}
		o.gain, o.gainSet = v, true
	}
	o.saturationSet = set["saturation"]
	if o.saturationSet && (math.IsNaN(o.saturation) || math.IsInf(o.saturation, 0) || o.saturation < 0) {
		return clicore.Usagef("-saturation must be finite and non-negative, got %v", o.saturation)
	}
	if set["sharpen"] && (math.IsNaN(o.sharpen) || math.IsInf(o.sharpen, 0) || o.sharpen < 0 || o.sharpen > 1) {
		return clicore.Usagef("-sharpen must be in [0, 1], got %v", o.sharpen)
	}
	if set["chromatic-aberration"] && (math.IsNaN(o.chromaticAberration) || math.IsInf(o.chromaticAberration, 0) || o.chromaticAberration < 0) {
		return clicore.Usagef("-chromatic-aberration must be finite and non-negative, got %v", o.chromaticAberration)
	}
	o.lutPath = strings.TrimSpace(o.lutPath)
	if o.lutPath != "" {
		lut, err := rendercore.LoadCubeLUT(o.lutPath)
		if err != nil {
			return clicore.Usagef("-%v", err)
		}
		o.lut = lut
	}
	if o.compositorOptions().Active() && rendercore.IsLinearFormat(o.Format) {
		return clicore.Usagef("color management -look and compositor post-processing (-bloom, -vignette, -lift, -gain, -saturation, -sharpen, -chromatic-aberration, -lut) cannot be used with linear HDR -format %s", o.Format)
	}
	o.passepartoutSet = set["passepartout"]
	if o.passepartoutSet && (math.IsNaN(o.passepartout) || math.IsInf(o.passepartout, 0) || o.passepartout < 0 || o.passepartout > 1) {
		return clicore.Usagef("-passepartout must be in [0, 1], got %v", o.passepartout)
	}
	if strings.TrimSpace(o.guideStyleStr) != "" {
		gopts, gerr := mediacore.ParseGuideStyles(o.guideStyleStr)
		if gerr != nil {
			return clicore.Usagef("-%v", gerr)
		}
		o.guideOpts = gopts
	} else if o.Guides {
		o.guideOpts = mediacore.DefaultGuideOptions()
	}
	if o.passepartoutSet {
		if o.passepartout > 0 {
			o.guideOpts.Passepartout = true
			o.guideOpts.PassepartoutOpacity = o.passepartout
		} else {
			o.guideOpts.Passepartout = false
			o.guideOpts.PassepartoutOpacity = 0
		}
	}
	if (o.Grid || o.Bounds || o.Skeleton || o.Gizmos || o.Colliders) && o.Panorama != "" {
		return clicore.Usagef("-grid, -bounds, -skeleton, -gizmos and -colliders cannot be used with -panorama")
	}
	if (o.Grid || o.Bounds || o.guidesActive() || o.Stamp || o.Skeleton || o.Gizmos || o.Colliders) && rendercore.IsLinearFormat(o.Format) {
		return clicore.Usagef("viewport overlays (-grid, -bounds, -guides, -guide-style, -passepartout, -stamp, -skeleton, -gizmos, -colliders) cannot be used with linear HDR -format %s", o.Format)
	}
	if o.LookdevBalls && rendercore.IsLinearFormat(o.Format) {
		return clicore.Usagef("-lookdev-balls cannot be used with linear HDR -format %s", o.Format)
	}
	if o.LightGroups && o.Panorama != "" {
		return clicore.Usagef("-light-groups cannot be used with -panorama")
	}
	var verr error
	if o.IsolateIDs, verr = ParseListFlag("-isolate", o.isolateStr); verr != nil {
		return verr
	}
	if o.holdoutIDs, verr = ParseListFlag("-holdout", o.holdoutStr); verr != nil {
		return verr
	}
	if o.HideIDs, verr = ParseListFlag("-hide", o.hideStr); verr != nil {
		return verr
	}
	o.Stereo = strings.ToLower(strings.TrimSpace(o.Stereo))
	if err := renderlookdev.ValidateStereo(o.Stereo); err != nil {
		return clicore.Usagef("-%v", err)
	}
	if o.Stereo == "" {
		if set["ipd"] {
			return clicore.Usagef("-ipd needs -stereo")
		}
		if set["convergence"] {
			return clicore.Usagef("-convergence needs -stereo")
		}
	} else {
		if o.Panorama != "" {
			return clicore.Usagef("-stereo cannot be used with -panorama")
		}
		if !o.region.Empty() {
			return clicore.Usagef("-stereo cannot be used with -region")
		}
		if rendercore.IsLinearFormat(o.Format) {
			return clicore.Usagef("-stereo cannot be used with linear HDR -format %s", o.Format)
		}
		if math.IsNaN(o.Ipd) || math.IsInf(o.Ipd, 0) || o.Ipd <= 0 {
			return clicore.Usagef("-ipd must be positive, got %v", o.Ipd)
		}
		if math.IsNaN(o.Convergence) || math.IsInf(o.Convergence, 0) || o.Convergence < 0 {
			return clicore.Usagef("-convergence must be non-negative, got %v", o.Convergence)
		}
	}
	if err := o.validatePaper(set); err != nil {
		return err
	}
	if strings.TrimSpace(o.bgColorStr) != "" {
		if o.Transparent {
			return clicore.Usagef("-bg-color and -transparent cannot be used together")
		}
		if strings.TrimSpace(o.bgImagePath) != "" {
			return clicore.Usagef("-bg-color and -bg-image cannot be used together")
		}
		if rendercore.IsLinearFormat(o.Format) {
			return clicore.Usagef("-bg-color cannot be used with linear HDR -format %s", o.Format)
		}
		col, err := ParseNamedHexColor("-bg-color", o.bgColorStr)
		if err != nil {
			return err
		}
		o.bgColorSet, o.bgColor = true, col
	}
	if strings.TrimSpace(o.bgImagePath) != "" {
		if o.Transparent {
			return clicore.Usagef("-bg-image and -transparent cannot be used together")
		}
		if rendercore.IsLinearFormat(o.Format) {
			return clicore.Usagef("-bg-image cannot be used with linear HDR -format %s", o.Format)
		}
		bf, err := os.Open(o.bgImagePath)
		if err != nil {
			return clicore.Usagef("-bg-image: %v", err)
		}
		bgIm, _, derr := image.Decode(bf)
		_ = bf.Close()
		if derr != nil {
			return clicore.Usagef("-bg-image %q: %v", o.bgImagePath, derr)
		}
		o.bgImg = bgIm
	}
	if o.ShadowCatcher {
		if !o.Transparent && !o.bgColorSet && o.bgImg == nil {
			return clicore.Usagef("-shadow-catcher needs -transparent, -bg-color or -bg-image")
		}
		if o.Panorama != "" {
			return clicore.Usagef("-shadow-catcher cannot be used with -panorama")
		}
		if rendercore.IsLinearFormat(o.Format) {
			return clicore.Usagef("-shadow-catcher cannot be used with linear HDR -format %s", o.Format)
		}
		if math.IsNaN(o.shadowCatcherOpacity) || math.IsInf(o.shadowCatcherOpacity, 0) || o.shadowCatcherOpacity <= 0 || o.shadowCatcherOpacity > 1 {
			return clicore.Usagef("-shadow-catcher-opacity must be in (0, 1], got %v", o.shadowCatcherOpacity)
		}
	} else if set["shadow-catcher-opacity"] {
		return clicore.Usagef("-shadow-catcher-opacity needs -shadow-catcher")
	}
	if len(o.holdoutIDs) > 0 {
		if !o.Transparent && !o.bgColorSet && o.bgImg == nil {
			return clicore.Usagef("-holdout needs -transparent, -bg-color or -bg-image")
		}
		if o.Panorama != "" {
			return clicore.Usagef("-holdout cannot be used with -panorama")
		}
	}
	if err := o.lens.validate(set, o); err != nil {
		return err
	}
	return o.glareIn.validate(set, o)
}

// checkHoldout reports the first -holdout id that is not an object of b.
func (o *OutputFlags) CheckHoldout(b *scenemodel.Built) error {
	for _, id := range o.holdoutIDs {
		if b.Objects[id] == nil {
			return clicore.Usagef("-holdout: unknown object id %q", id)
		}
	}
	return nil
}

// holdoutNodes resolves -holdout against sc, which may be a worker's own copy of the scene.
func (o *OutputFlags) holdoutNodes(sc *sceneclothedit1.Scene) []*scene3d.Node {
	nodes := make([]*scene3d.Node, 0, len(o.holdoutIDs))
	for _, id := range o.holdoutIDs {
		if n := sc.Built.Objects[id]; n != nil {
			nodes = append(nodes, n)
		}
	}
	return nodes
}

// dofFlags holds -dof-focus, -dof-range and -dof-blur for every command that renders through a free camera.
type DofFlags struct {
	focus string
	rng   float64
	blur  float64
}

func (d *DofFlags) Define(fs *flag.FlagSet) {
	fs.StringVar(&d.focus, "dof-focus", "", "depth-of-field focus for any camera, including a free one: an object `id` tracked every frame, or a view distance in metres; any -dof flag keeps the active scene camera's other dof values, else focus 5, range 2, blur 6")
	fs.Float64Var(&d.rng, "dof-range", 0, "depth of field half-width `metres` either side of the focus over which the blur ramps to its maximum (positive)")
	fs.Float64Var(&d.blur, "dof-blur", 0, "depth of field maximum blur radius in output `px` (positive)")
}

// parse reads the flags set into a render.DOF, nil when none is set. A -dof-focus that parses as a number is a distance, anything else an object id, which checkDOFFocus checks against the scene.
func (d *DofFlags) Parse(set map[string]bool) (*rendercore.DOF, error) {
	if !set["dof-focus"] && !set["dof-range"] && !set["dof-blur"] {
		return nil, nil
	}
	dof := &rendercore.DOF{}
	if set["dof-focus"] {
		v := strings.TrimSpace(d.focus)
		if v == "" {
			return nil, clicore.Usagef("-dof-focus expects an object id or a distance in metres")
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			if math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
				return nil, clicore.Usagef("-dof-focus distance must be positive and finite, got %v", f)
			}
			dof.FocusDistance = float32(f)
		} else {
			dof.FocusObject = v
		}
	}
	for _, f := range []struct {
		name string
		v    float64
		dst  *float32
	}{{"dof-range", d.rng, &dof.FocusRange}, {"dof-blur", d.blur, &dof.MaxBlur}} {
		if !set[f.name] {
			continue
		}
		if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v <= 0 {
			return nil, clicore.Usagef("-%s must be positive and finite, got %v", f.name, f.v)
		}
		*f.dst = float32(f.v)
	}
	return dof, nil
}

// checkDOFFocus rejects a -dof-focus object id that names no object of the built scene.
func CheckDOFFocus(b *scenemodel.Built, d *rendercore.DOF) error {
	if d != nil && d.FocusObject != "" && b.Objects[d.FocusObject] == nil {
		return clicore.Usagef("-dof-focus: unknown object id %q", d.FocusObject)
	}
	return nil
}

func ParseListFlag(flagName, s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	var ids []string
	for part := range strings.SplitSeq(s, ",") {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, clicore.Usagef("%s %q names no object", flagName, s)
	}
	return ids, nil
}

// buildStampText constructs a compact uppercase metadata burn-in string for -stamp.
func buildStampText(scenePath string, w, h, frame int, tSec float64, camName, shading string) string {
	parts := []string{
		clicore.SceneBase(scenePath),
		fmt.Sprintf("%dX%d", w, h),
	}
	if frame > 0 {
		parts = append(parts, fmt.Sprintf("F:%d T:%.2fS", frame, tSec))
	} else if tSec > 0 {
		parts = append(parts, fmt.Sprintf("T:%.2fS", tSec))
	}
	if camName != "" {
		parts = append(parts, "CAM:"+camName)
	}
	if shading != "" && shading != rendercore.ShadingLit {
		parts = append(parts, shading)
	}
	return strings.ToUpper(strings.Join(parts, " | "))
}

func ParseRGBTripletFlag(flagName, s string) ([3]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]float64{}, clicore.Usagef("%s expects r,g,b, got %q", flagName, s)
	}
	var out [3]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return [3]float64{}, clicore.Usagef("%s expects three finite non-negative numbers r,g,b, got %q", flagName, s)
		}
		out[i] = v
	}
	return out, nil
}

func (o *OutputFlags) studioActive() bool {
	return o.Studio || o.studioPreset != ""
}

func (o *OutputFlags) guidesActive() bool {
	return o.effectiveGuideOptions().Active()
}

func (o *OutputFlags) effectiveGuideOptions() mediacore.GuideOptions {
	if o.guideOpts.Active() {
		return o.guideOpts
	}
	if o.Guides {
		return mediacore.DefaultGuideOptions()
	}
	return mediacore.GuideOptions{}
}

func (o *OutputFlags) skyActive() bool {
	return o.sky != "" || o.skyPreset != ""
}

func (o *OutputFlags) nishitaOptions() (renderpasses.NishitaOptions, error) {
	opts := renderpasses.DefaultNishitaOptions()
	if o.skyPreset != "" {
		var err error
		opts, err = renderpasses.NishitaPresetOptions(o.skyPreset)
		if err != nil {
			return renderpasses.NishitaOptions{}, err
		}
	}
	if o.sunElevationSet {
		opts.SunElevationDeg = o.sunElevation
	}
	if o.sunAzimuthSet {
		opts.SunAzimuthDeg = o.sunAzimuth
	}
	if o.sunPos != nil {
		if err := ApplySunAt(&opts, *o.sunPos); err != nil {
			return renderpasses.NishitaOptions{}, err
		}
	}
	return opts, nil
}

func (o *OutputFlags) LightingActive() bool {
	return o.studioActive() || o.hdriPath != "" || o.skyActive()
}

// applyLightingOverrides applies -studio / -studio-preset / -studio-rotate, -hdri, and -sky nishita overrides to b, returning a single restore closure.
func (o *OutputFlags) ApplyLightingOverrides(b *scenemodel.Built) (func(), error) {
	var restores []func()
	rollback := func() {
		for i := len(restores) - 1; i >= 0; i-- {
			restores[i]()
		}
	}
	if o.studioActive() {
		restores = append(restores, scenecore7.ApplyStudioLightingWith(b, scenecore3.StudioOptions{
			Preset:    o.studioPreset,
			RotateDeg: o.studioRotate,
			Softbox:   true,
		}))
	} else if o.hdriPath == "" && !o.skyActive() {
		restores = append(restores, scenecore8.PreviewDefaultStudio(b))
	}
	if o.hdriPath != "" {
		r, err := scenecore5.ApplyHDRIOverride(b, scenecore3.HDRIOptions{
			Path:        o.hdriPath,
			RotateDeg:   o.hdriRotate,
			Strength:    float32(o.hdriStrength),
			StrengthSet: o.hdriStrengthSet,
		})
		if err != nil {
			rollback()
			return nil, err
		}
		restores = append(restores, r)
	}
	if o.skyActive() {
		r, err := o.applyNishitaSky(b)
		if err != nil {
			rollback()
			return nil, err
		}
		restores = append(restores, r)
	}
	return rollback, nil
}

func (o *OutputFlags) applyNishitaSky(b *scenemodel.Built) (func(), error) {
	opts, err := o.nishitaOptions()
	if err != nil {
		return nil, err
	}
	res, err := renderpasses.GenerateNishitaSky(opts, 512, 256)
	if err != nil {
		return nil, err
	}
	var hdrBuf bytes.Buffer
	if err := renderpasses.EncodeHDR(&hdrBuf, res.Image); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "kiln-nishita-*.hdr")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(hdrBuf.Bytes()); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	restoreHDRI, err := scenecore5.ApplyHDRIOverride(b, scenecore3.HDRIOptions{
		Path: tmpPath,
	})
	if err != nil {
		return nil, err
	}
	origLights := b.Lights
	if o.skySun && res.SunIntensity > 0 {
		lightDir := math3d.Vec3{
			X: res.LightDirection[0],
			Y: res.LightDirection[1],
			Z: res.LightDirection[2],
		}.Norm()
		up := math3d.Vec3Up()
		if math.Abs(float64(lightDir.Y)) > 0.999 {
			up = math3d.Vec3{Z: 1}
		}
		n := scene3d.NewNode("_nishita_sun")
		n.SetRotation(math3d.LookRotation(lightDir, up))
		intensity := res.SunIntensity
		sunLight := &scenemodel.Light{
			Node:   n,
			Object: "_nishita_sun",
			Doc: sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     linearRGBToHex(res.SunColor),
				Intensity: &intensity,
				Shadows:   true,
			},
		}
		lights := make([]*scenemodel.Light, len(origLights)+1)
		copy(lights, origLights)
		lights[len(origLights)] = sunLight
		b.Lights = lights
	}
	return func() {
		b.Lights = origLights
		restoreHDRI()
	}, nil
}

func linearRGBToHex(rgb [3]float32) string {
	toByte := func(v float32) uint8 {
		c := float64(v)
		if c <= 0 {
			return 0
		}
		if c >= 1 {
			return 255
		}
		var s float64
		if c <= 0.0031308 {
			s = 12.92 * c
		} else {
			s = 1.055*math.Pow(c, 1.0/2.4) - 0.055
		}
		return uint8(math.Round(s * 255.0))
	}
	return fmt.Sprintf("#%02x%02x%02x", toByte(rgb[0]), toByte(rgb[1]), toByte(rgb[2]))
}

func (o *OutputFlags) compositorOptions() rendercore.CompositorOptions {
	return rendercore.CompositorOptions{
		Look:                o.Look,
		Bloom:               o.bloom,
		BloomThreshold:      o.bloomThreshold,
		BloomThresholdSet:   o.bloomThresholdSet,
		BloomRadius:         o.bloomRadius,
		Vignette:            o.vignette,
		Lift:                o.lift,
		LiftSet:             o.liftSet,
		Gain:                o.gain,
		GainSet:             o.gainSet,
		Saturation:          o.saturation,
		SaturationSet:       o.saturationSet,
		Sharpen:             o.sharpen,
		ChromaticAberration: o.chromaticAberration,
		LUT:                 o.lut,
	}
}

// OwnPixels gives sf writable copies of its images, which may be the surface of the session that rendered them.
func (sf *SampledFrame) OwnPixels() {
	switch im := sf.Img.(type) {
	case *image.RGBA:
		cp := image.NewRGBA(im.Bounds())
		copy(cp.Pix, im.Pix)
		sf.Img, sf.Preview = cp, cp
	case *image.RGBA64:
		cp := image.NewRGBA64(im.Bounds())
		copy(cp.Pix, im.Pix)
		sf.Img = cp
		if sf.Preview != nil {
			prev := image.NewRGBA(sf.Preview.Bounds())
			copy(prev.Pix, sf.Preview.Pix)
			sf.Preview = prev
		}
	}
}

// applyPostOverlays applies compositor post-processing and all requested viewport overlays (grid, bounds, wireframe, skeleton, gizmos, colliders, motion-path, guides, stamp) in deterministic order onto sf.img and sf.preview.
func ApplyPostOverlays(sf *SampledFrame, sc *sceneclothedit1.Scene, c *clicore.Common, o *OutputFlags, tracks map[string][][3]float32, fps int, loop bool, currentFrame int, scenePath string, tSec float64) {
	if sf == nil || sf.Img == nil {
		return
	}
	compOpts := o.compositorOptions()
	needCopy := compOpts.Active() || len(o.holdoutIDs) > 0 || o.ShadowCatcher || o.bgColorSet || o.bgImg != nil || o.stage.floor != nil || o.Freestyle || o.Grid || o.Bounds || o.Wireframe || o.Skeleton || o.Gizmos || o.Colliders || len(o.MotionPathIDs) > 0 || o.guidesActive() || o.LookdevBalls || o.Stamp
	if !needCopy {
		return
	}
	sf.OwnPixels()
	drawBoth := func(fn func(image.Image)) {
		fn(sf.Img)
		if sf.Preview != nil && sf.Preview != sf.Img {
			fn(sf.Preview)
		}
	}
	if o.ShadowCatcher {
		drawBoth(func(dst image.Image) {
			renderlookdev.ApplyShadowCatcher(dst, sc.Built, sf.Cam, renderlookdev.ShadowCatcherOptions{
				Opacity: float32(o.shadowCatcherOpacity),
				FullW:   c.Size.W,
				FullH:   c.Size.H,
				Region:  o.region,
			})
		})
	}
	if len(o.holdoutIDs) > 0 {
		cov := renderpasses.HoldoutCoverage(sc.Built, sf.Cam, c.Size.W, c.Size.H, o.region, o.holdoutNodes(sc))
		drawBoth(func(dst image.Image) { renderpasses.ApplyHoldout(dst, cov) })
		if sf.Linear != nil {
			renderpasses.ApplyHoldout(sf.Linear, cov)
		}
	}
	if f := o.stage.floor; f != nil {
		f.Draw(sf, sc.Built, f.Shadow(sc.Built, c.Size.W, c.Size.H), c.Size.W, c.Size.H, o.region)
	}
	if o.bgColorSet {
		drawBoth(func(dst image.Image) {
			mediacore.CompositeOverColor(dst, o.bgColor)
		})
	} else if o.bgImg != nil {
		drawBoth(func(dst image.Image) {
			mediacore.CompositeOverImage(dst, o.bgImg)
		})
	}
	if compOpts.Active() {
		drawBoth(func(dst image.Image) {
			rendercore.ApplyCompositor(dst, compOpts)
		})
	}
	if o.Freestyle {
		drawBoth(func(dst image.Image) {
			renderpasses.DrawFreestyle(dst, sc.Built, sf.Cam, renderpasses.FreestyleOptions{
				Color:  o.freestyleColor,
				Width:  float32(o.freestyleWidth),
				FullW:  c.Size.W,
				FullH:  c.Size.H,
				Region: o.region,
			})
		})
	}
	if o.Grid || o.Bounds {
		drawBoth(func(dst image.Image) {
			renderlookdev.DrawDebugOverlays(dst, sc.Built, sf.Cam, c.Size.W, c.Size.H, o.region, o.Grid, o.Bounds)
		})
	}
	if o.Wireframe {
		drawBoth(func(dst image.Image) {
			renderlookdev.DrawWireframe(dst, sc.Built, sf.Cam, renderlookdev.WireframeOptions{
				Color:  o.WireColor,
				FullW:  c.Size.W,
				FullH:  c.Size.H,
				Region: o.region,
				Quads:  o.wireframeQuads,
			})
		})
	}
	if o.Skeleton || o.Gizmos {
		drawBoth(func(dst image.Image) {
			renderlookdev.DrawRigAndSceneGizmos(dst, sc.Built, sf.Cam, c.Size.W, c.Size.H, o.region, o.Skeleton, o.Gizmos)
		})
	}
	if o.Colliders {
		segs := clicore.ColliderSegments(sc)
		drawBoth(func(dst image.Image) {
			renderlookdev.DrawSegments(dst, sc.Built, sf.Cam, c.Size.W, c.Size.H, o.region, segs)
		})
	}
	if len(o.MotionPathIDs) > 0 && sf.Cam != nil {
		paths := projectMotionPaths(sf.Cam, c.Size.W, c.Size.H, o.MotionPathIDs, tracks)
		if !o.region.Empty() {
			for pi := range paths {
				for k := range paths[pi].Points {
					paths[pi].Points[k].X -= o.region.Min.X
					paths[pi].Points[k].Y -= o.region.Min.Y
				}
			}
		}
		mopts := mediacore.MotionPathOptions{FPS: fps, Loop: loop, CurrentFrame: currentFrame}
		drawBoth(func(dst image.Image) {
			mediacore.DrawMotionPaths(dst, paths, mopts)
		})
	}
	if gopts := o.effectiveGuideOptions(); gopts.Active() {
		drawBoth(func(dst image.Image) {
			mediacore.DrawGuidesWith(dst, gopts)
		})
	}
	if o.LookdevBalls {
		tm := renderlookdev.EffectiveToneMap(sc.Built, o.SessionOptions(c))
		lbOpts := renderlookdev.LookdevBallsOptions{
			ToneMap:    &tm,
			FalseColor: o.Tonemap == rendercore.ToneMapFalseColor,
			Look:       o.Look,
		}
		drawBoth(func(dst image.Image) {
			renderpasses.DrawLookdevBalls(dst, sc.Built, sf.Cam, lbOpts)
		})
	}
	if o.Stamp {
		camName := sf.Track
		if camName == "" {
			if o.View != "" {
				camName = o.View
			} else if cObj, ok := sc.Built.ActiveCameraObject(); ok {
				camName = cObj.Object
			}
		}
		outW, outH := o.OutputSize(c)
		txt := buildStampText(scenePath, outW, outH, currentFrame, tSec, camName, o.Shading)
		drawBoth(func(dst image.Image) {
			mediacore.DrawStamp(dst, txt)
		})
	}
}

func ParseHexColor(s string) (color.RGBA, error) {
	return ParseNamedHexColor("-wireframe-color", s)
}

func ParseNamedHexColor(flagName, s string) (color.RGBA, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return color.RGBA{}, clicore.Usagef("%s must be #rrggbb, got %q", flagName, s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return color.RGBA{}, clicore.Usagef("%s must be #rrggbb, got %q", flagName, s)
	}
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, nil
}

// applyWireframeOverlay draws depth-tested wireframe edges onto img (and preview when distinct).
func ApplyWireframeOverlay(img image.Image, preview *image.RGBA, sc *sceneclothedit1.Scene, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, col color.RGBA) (image.Image, *image.RGBA) {
	if sc == nil || sc.Built == nil || cam == nil || img == nil {
		return img, preview
	}
	opts := renderlookdev.WireframeOptions{Color: col, FullW: fullW, FullH: fullH, Region: region}
	switch im := img.(type) {
	case *image.RGBA:
		cp := image.NewRGBA(im.Bounds())
		copy(cp.Pix, im.Pix)
		renderlookdev.DrawWireframe(cp, sc.Built, cam, opts)
		return cp, cp
	case *image.RGBA64:
		cp := image.NewRGBA64(im.Bounds())
		copy(cp.Pix, im.Pix)
		renderlookdev.DrawWireframe(cp, sc.Built, cam, opts)
		prev := preview
		if preview != nil {
			prev = image.NewRGBA(preview.Bounds())
			copy(prev.Pix, preview.Pix)
			renderlookdev.DrawWireframe(prev, sc.Built, cam, opts)
		}
		return cp, prev
	default:
		return img, preview
	}
}

func ParsePasses(s string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, raw := range strings.Split(s, ",") {
		p := strings.ToLower(strings.TrimSpace(raw))
		if p == "" {
			return nil, clicore.Usagef("-passes has an empty entry in %q", s)
		}
		if p == "all" {
			for _, ap := range renderpasses.AllPasses {
				if !seen[ap] {
					seen[ap] = true
					out = append(out, ap)
				}
			}
			continue
		}
		p = renderpasses.NormalizePassName(p)
		if !slices.Contains(renderpasses.AllPasses, p) {
			return nil, clicore.Usagef("-passes: unknown pass %q (want beauty, unlit, depth, normal, id, ao, position, uv, material-id, mist, roughness, metallic, emission, albedo, diffuse, specular, velocity/motion, cryptomatte, variance or all)", p)
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, nil
}

func (o *OutputFlags) WantsBeauty() bool {
	return len(o.Passes) == 0 || slices.Contains(o.Passes, renderpasses.PassBeauty)
}

func (o *OutputFlags) AuxPasses() []string {
	var out []string
	for _, p := range o.Passes {
		if p != renderpasses.PassBeauty {
			out = append(out, p)
		}
	}
	return out
}

func (o *OutputFlags) WantsIDMap() bool {
	return o.Shading == rendercore.ShadingID || slices.Contains(o.Passes, renderpasses.PassID)
}

func (o *OutputFlags) WantsMaterialIDMap() bool {
	return slices.Contains(o.Passes, renderpasses.PassMaterialID)
}

func (o *OutputFlags) WantsCryptomatteManifest() bool {
	return slices.Contains(o.Passes, renderpasses.PassCryptomatte)
}

func (o *OutputFlags) wantsVariance() bool {
	return slices.Contains(o.Passes, renderpasses.PassVariance)
}

func (o *OutputFlags) passOptions(c *clicore.Common) renderpasses.PassOptions {
	return renderpasses.PassOptions{
		W:           c.Size.W,
		H:           c.Size.H,
		Region:      o.region,
		DepthNear:   o.depthNear,
		DepthFar:    o.depthFar,
		MistStart:   float32(o.mistStart),
		MistDepth:   float32(o.mistDepth),
		MistFalloff: o.mistFalloff,
	}
}

// captureFrameVelocity samples the scene and camera at an adjacent animation frame (t+dt, or t-dt at the end of a non-looping clip) and restores the pose at t.
func captureFrameVelocity(sc *sceneclothedit1.Scene, clip *animimport.Clip, sess *renderanime.Session, c *clicore.Common, o *OutputFlags, t time.Duration) *renderpasses.VelocitySnapshot {
	if sc == nil || sc.Built == nil || clip == nil {
		return nil
	}
	fps := clip.FPS
	if fps <= 0 {
		fps = 24
	}
	dt := time.Second / time.Duration(fps)
	if dt <= 0 {
		dt = time.Second / 24
	}
	tSample := t + dt
	backward := false
	clipLen := clip.Length()
	if clip.Loop && clipLen > 0 {
		tSample = tSample % clipLen
	} else if clipLen > 0 && tSample > clipLen+time.Microsecond {
		// A glTF clip's length is a float32 of seconds, so the step that ends on it may land just past it; Pose holds the end there.
		if t >= dt {
			tSample = t - dt
			backward = true
		} else {
			tSample = clipLen
		}
	}
	clip.Pose(tSample)
	aspect := float32(c.Size.W) / float32(c.Size.H)
	camSample, _, _ := ResolveCamera(sc, clip, sess, tSample, aspect, o)
	snap := renderpasses.CaptureVelocitySnapshot(sc.Built, camSample, backward)
	clip.Pose(t)
	return snap
}

// renderAuxPasses renders all auxiliary AOV passes in auxList, using sess.FramePass for GPU passes when sess is non-nil and deterministic software G-buffer passes for extended passes or whenever sess is nil (-fast / -renderer pathtrace).
func RenderAuxPasses(sc *sceneclothedit1.Scene, clip *animimport.Clip, t time.Duration, sess *renderanime.Session, sf *SampledFrame, auxList []string, c *clicore.Common, o *OutputFlags) (map[string]*image.RGBA, map[string][]renderpasses.PassChannel, error) {
	if len(auxList) == 0 {
		return nil, nil, nil
	}
	var cam *scene3d.Camera
	if sf != nil {
		cam = sf.Cam
	}
	auxImgs := make(map[string]*image.RGBA, len(auxList))
	var auxChans map[string][]renderpasses.PassChannel
	var softList []string
	for _, p := range auxList {
		if sess == nil || renderpasses.IsExtraPass(p) || p == renderpasses.PassAO {
			softList = append(softList, p)
			continue
		}
		img, err := sess.FramePass(cam, p)
		if err != nil {
			return nil, nil, err
		}
		auxImgs[p] = img
	}
	if len(softList) > 0 {
		popts := o.passOptions(c)
		if clip != nil && slices.Contains(softList, renderpasses.PassVelocity) {
			popts.Velocity = captureFrameVelocity(sc, clip, sess, c, o, t)
		}
		if sf != nil && slices.Contains(softList, renderpasses.PassVariance) {
			if sf.Linear != nil {
				popts.BeautyLinear = sf.Linear
			} else if sf.Preview != nil {
				popts.BeautyImage = sf.Preview
			} else if sf.Img != nil {
				popts.BeautyImage = sf.Img
			}
		}
		sImgs, sChans, err := renderpasses.RenderSoftwarePasses(sc.Built, cam, softList, popts)
		if err != nil {
			return nil, nil, err
		}
		for p, img := range sImgs {
			auxImgs[p] = img
		}
		auxChans = sChans
	}
	return auxImgs, auxChans, nil
}

// applyOnionSkin renders N previous and N next animation frames and composites tinted ghosts behind sf.
func ApplyOnionSkin(sf *SampledFrame, sc *sceneclothedit1.Scene, clip *animimport.Clip, sess *renderanime.Session, c *clicore.Common, o *OutputFlags, curFrame int, curT time.Duration, warnedFOV *bool) error {
	if o.OnionSkin <= 0 || clip == nil || sf == nil || sf.Preview == nil || curFrame <= 0 {
		return nil
	}
	// Copy current frame pixels before rendering neighbor frames (which may reuse sess's surface buffer).
	curCopy := image.NewRGBA(sf.Preview.Bounds())
	copy(curCopy.Pix, sf.Preview.Pix)

	var prevImgs, nextImgs []*image.RGBA
	renderGhost := func(frameIdx int) (*image.RGBA, error) {
		gsf, err := RenderSampledFrame(sc, clip, sess, nil, c, o, clip.Time(frameIdx), warnedFOV)
		if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
			return nil, err
		}
		if gsf == nil || gsf.Preview == nil {
			return nil, nil
		}
		cp := image.NewRGBA(gsf.Preview.Bounds())
		copy(cp.Pix, gsf.Preview.Pix)
		return cp, nil
	}

	for k := 1; k <= o.OnionSkin; k++ {
		f := curFrame - k
		if f < 1 {
			if clip.Loop && clip.Frames > 0 {
				f = ((f-1)%clip.Frames+clip.Frames)%clip.Frames + 1
			} else {
				continue
			}
		}
		img, err := renderGhost(f)
		if err != nil {
			return err
		}
		prevImgs = append(prevImgs, img)
	}
	for k := 1; k <= o.OnionSkin; k++ {
		f := curFrame + k
		if f > clip.Frames {
			if clip.Loop && clip.Frames > 0 {
				f = ((f - 1) % clip.Frames) + 1
			} else {
				continue
			}
		}
		img, err := renderGhost(f)
		if err != nil {
			return err
		}
		nextImgs = append(nextImgs, img)
	}
	// Restore scene pose to the current frame so subsequent overlays and AOV passes see the current pose.
	clip.Pose(curT)

	composed := mediasprite.ComposeOnionSkin(curCopy, prevImgs, nextImgs, mediasprite.DefaultOnionSkinOptions())
	sf.Img = composed
	sf.Preview = composed
	return nil
}

// passOutputPath derives "<dir>/<stem>.<pass>.png" from basePath (for example "out/scene.png" -> "out/scene.depth.png").
func PassOutputPath(basePath, pass string) string {
	ext := filepath.Ext(basePath)
	stem := strings.TrimSuffix(basePath, ext)
	return stem + "." + pass + ".png"
}

// lightGroupOutputPath derives "<dir>/<stem>_light_<name>.<ext>" from basePath and output format.
func lightGroupOutputPath(basePath, name, format string) string {
	ext := filepath.Ext(basePath)
	stem := strings.TrimSuffix(basePath, ext)
	outExt := ".png"
	switch format {
	case rendercore.FormatEXR:
		outExt = ".exr"
	case rendercore.FormatHDR:
		outExt = ".hdr"
	}
	return stem + "_light_" + name + outExt
}

// writeLightGroupPasses renders and writes per-light direct-lighting passes for -light-groups.
func WriteLightGroupPasses(outPath string, sc *sceneclothedit1.Scene, cam *scene3d.Camera, c *clicore.Common, o *OutputFlags) ([]lightGroupResult, error) {
	groups, err := renderpasses.RenderLightGroups(sc.Built, cam, o.passOptions(c))
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, nil
	}
	results := make([]lightGroupResult, 0, len(groups))
	for _, lg := range groups {
		lgPath := lightGroupOutputPath(outPath, lg.Name, o.Format)
		if err := os.MkdirAll(filepath.Dir(lgPath), 0o755); err != nil {
			return nil, err
		}
		switch o.Format {
		case rendercore.FormatEXR:
			exrImg := &mediaexr.LinearImage{Width: lg.Linear.Width, Height: lg.Linear.Height, Pix: lg.Linear.Pix}
			if err := mediaexr.WriteEXR(lgPath, exrImg); err != nil {
				return nil, err
			}
		case rendercore.FormatHDR:
			var buf bytes.Buffer
			if err := renderpasses.EncodeHDR(&buf, lg.Linear); err != nil {
				return nil, err
			}
			if err := mediaexr.WriteFile(lgPath, buf.Bytes()); err != nil {
				return nil, err
			}
		default:
			if err := WritePNGFile(lgPath, lg.Image); err != nil {
				return nil, err
			}
		}
		results = append(results, lightGroupResult{
			Name: lg.Name,
			Type: lg.Type,
			Path: lgPath,
		})
	}
	return results, nil
}

func parseRegion(s string, fullW, fullH int) (image.Rectangle, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 4 {
		return image.Rectangle{}, clicore.Usagef("-region must be X,Y,W,H, got %q", s)
	}
	var vals [4]int
	for i, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return image.Rectangle{}, clicore.Usagef("-region must be integers X,Y,W,H, got %q", s)
		}
		vals[i] = v
	}
	x, y, w, h := vals[0], vals[1], vals[2], vals[3]
	if x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > fullW || y+h > fullH {
		return image.Rectangle{}, clicore.Usagef("-region %d,%d,%d,%d must be non-empty and inside %dx%d", x, y, w, h, fullW, fullH)
	}
	return image.Rect(x, y, x+w, y+h), nil
}

func parseDepthRange(s string) (float32, float32, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 2 {
		return 0, 0, clicore.Usagef("-depth-range must be near,far, got %q", s)
	}
	near, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 32)
	far, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 32)
	if err1 != nil || err2 != nil || math.IsNaN(near) || math.IsNaN(far) || math.IsInf(near, 0) || math.IsInf(far, 0) || near <= 0 || far <= near {
		return 0, 0, clicore.Usagef("-depth-range must satisfy 0 < near < far, got %q", s)
	}
	return float32(near), float32(far), nil
}

func (o *OutputFlags) OutputSize(c *clicore.Common) (int, int) {
	w, h := c.Size.W, c.Size.H
	if !o.region.Empty() {
		w, h = o.region.Dx(), o.region.Dy()
	}
	switch o.Stereo {
	case renderlookdev.StereoSBS:
		return w * 2, h
	case renderlookdev.StereoTB:
		return w, h * 2
	default:
		return w, h
	}
}

func (o *OutputFlags) RegionSlice() []int {
	if o.region.Empty() {
		return nil
	}
	return []int{o.region.Min.X, o.region.Min.Y, o.region.Dx(), o.region.Dy()}
}

func (o *OutputFlags) DepthRangeSlice() []float32 {
	if o.depthFar <= 0 {
		return nil
	}
	return []float32{o.depthNear, o.depthFar}
}

// prepareMotionPaths validates ids against the scene and sweeps the animation once to collect world-space trajectories (restoring the rest pose).
func PrepareMotionPaths(sc *sceneclothedit1.Scene, clip *animimport.Clip, ids []string) (map[string][][3]float32, error) {
	if len(ids) == 0 || clip == nil {
		return nil, nil
	}
	for _, id := range ids {
		if sc.Built.Objects[id] == nil {
			return nil, clicore.Usagef("-motion-path: unknown object id %q", id)
		}
	}
	analysis, _ := animimport.Sweep(clip, ids)
	return analysis.Tracks, nil
}

// projectMotionPaths projects swept world positions through cam into w x h screen coordinates.
func projectMotionPaths(cam *scene3d.Camera, w, h int, ids []string, tracks map[string][][3]float32) []mediacore.MotionPath {
	if cam == nil || len(ids) == 0 || len(tracks) == 0 {
		return nil
	}
	view := cam.ViewMatrix()
	fw, fh := float32(w), float32(h)
	out := make([]mediacore.MotionPath, 0, len(ids))
	for _, id := range ids {
		worldPts := tracks[id]
		pts := make([]mediacore.MotionPathPoint, len(worldPts))
		for i, wp := range worldPts {
			p := math3d.Vec3{X: wp[0], Y: wp[1], Z: wp[2]}
			inFront := view.TransformPoint(p).Z < -1e-6
			if inFront {
				sc, _, _ := cam.WorldToScreen(p, fw, fh)
				pts[i] = mediacore.MotionPathPoint{
					X:       int(math.Round(float64(sc.X))),
					Y:       int(math.Round(float64(sc.Y))),
					InFront: true,
				}
			}
		}
		out = append(out, mediacore.MotionPath{ID: id, Points: pts})
	}
	return out
}

// poseFrameIndex returns the 1-based frame index for kiln render's current pose (-frame if set, else nearest frame to t).
func PoseFrameIndex(c *clicore.Common, clip *animimport.Clip, t time.Duration) int {
	if clip == nil || clip.Frames <= 0 {
		return 0
	}
	if c.Frame > 0 {
		return c.Frame
	}
	n := int(math.Round(t.Seconds()*float64(clip.FPS))) + 1
	if n < 1 {
		return 1
	}
	if n > clip.Frames {
		return clip.Frames
	}
	return n
}

// applyMotionPathOverlay draws projected motion paths onto img (and preview when distinct) at the output resolution (offsetting into region when -region is active).
func applyMotionPathOverlay(img image.Image, preview *image.RGBA, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, ids []string, tracks map[string][][3]float32, fps int, loop bool, currentFrame int) (image.Image, *image.RGBA) {
	if len(ids) == 0 || cam == nil || img == nil {
		return img, preview
	}
	paths := projectMotionPaths(cam, fullW, fullH, ids, tracks)
	if !region.Empty() {
		for pi := range paths {
			for k := range paths[pi].Points {
				paths[pi].Points[k].X -= region.Min.X
				paths[pi].Points[k].Y -= region.Min.Y
			}
		}
	}
	opts := mediacore.MotionPathOptions{FPS: fps, Loop: loop, CurrentFrame: currentFrame}
	switch im := img.(type) {
	case *image.RGBA:
		cp := image.NewRGBA(im.Bounds())
		copy(cp.Pix, im.Pix)
		mediacore.DrawMotionPaths(cp, paths, opts)
		return cp, cp
	case *image.RGBA64:
		cp := image.NewRGBA64(im.Bounds())
		copy(cp.Pix, im.Pix)
		mediacore.DrawMotionPaths(cp, paths, opts)
		prev := preview
		if preview != nil {
			prev = image.NewRGBA(preview.Bounds())
			copy(prev.Pix, preview.Pix)
			mediacore.DrawMotionPaths(prev, paths, opts)
		}
		return cp, prev
	default:
		return img, preview
	}
}

func (o *OutputFlags) SessionOptions(c *clicore.Common) rendercore.Options {
	opts := c.RenderOptions()
	opts.Transparent = o.drawsBare()
	opts.GlassBackdrop = o.stage.backdrop()
	if o.stage.look != nil {
		opts.White = &o.stage.look.Exposure
	}
	opts.Format = o.Format
	opts.Shading = o.Shading
	opts.Matcap = o.matcap
	opts.TargetTexelDensity = float32(o.targetTD)
	opts.TexelDensityTexSize = o.tdTexSize
	opts.Region = o.region
	opts.DepthNear, opts.DepthFar = o.depthNear, o.depthFar
	opts.MistStart, opts.MistDepth, opts.MistFalloff = float32(o.mistStart), float32(o.mistDepth), o.mistFalloff
	opts.Cavity, opts.CavityStrength = o.Cavity, float32(o.cavityStrength)
	opts.ExposureSet, opts.ExposureEV = o.ExposureSet, float32(o.ExposureEV)
	opts.ToneMap = o.Tonemap
	opts.Gamma = float32(o.Gamma)
	opts.DOF = o.Dof
	opts.Glare = o.glareIn.glare
	if o.Panorama == renderpasses.PanoramaEquirect {
		f := renderpasses.PanoramaFaceSize(c.Size.W)
		opts.W, opts.H = f, f
	}
	return opts
}

// panoramaCameraCheck validates the camera for -panorama equirect, returning an optional warning (explicit FOV ignored) or error (orthographic camera).
func panoramaCameraCheck(sc *sceneclothedit1.Scene, cam *scene3d.Camera, track string, warnedFOV *bool) (diag.Diagnostic, bool, bool) {
	if cam.Projection.Kind == scene3d.ProjectionOrthographic {
		d := diag.Diagnostic{
			Severity: diag.Error,
			Code:     diag.CodePanoramaOrtho,
			Stage:    diag.StageScene,
			File:     sc.Path,
			Message:  "-panorama equirect cannot render through an orthographic camera: a panorama needs a single perspective eye point",
			Fix:      "set projection: perspective on the camera, or omit -panorama",
		}
		if track == "" {
			if cObj, ok := sc.Built.ActiveCameraObject(); ok {
				d.Object = cObj.Object
				d.Field, d.Line, d.Column = sc.Locate(cObj.Object, "camera.projection")
			}
		}
		return d, true, true
	}
	if !*warnedFOV && track == "" {
		if cObj, ok := sc.Built.ActiveCameraObject(); ok && cObj.Doc.FOV != nil {
			*warnedFOV = true
			d := diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodePanoramaFOVIgnored,
				Stage:    diag.StageScene,
				File:     sc.Path,
				Object:   cObj.Object,
				Message:  fmt.Sprintf("camera %q sets fov, which -panorama equirect ignores (each cube face uses 90 degrees)", cObj.Object),
				Fix:      "remove fov on the camera, or expect it to have no effect in panoramic renders",
			}
			d.Field, d.Line, d.Column = sc.Locate(cObj.Object, "camera.fov")
			return d, true, false
		}
	}
	return diag.Diagnostic{}, false, false
}

const AdaptiveHelp = "relative RGB standard error target (0 disables, up to 1, earliest stop at 24 samples, -spp sets the cap, needs -renderer pathtrace)"

func ValidateAdaptive(target float64) error {
	if !(target >= 0 && target <= 1) {
		return clicore.Usagef("-adaptive must be finite and between 0 and 1, got %v", target)
	}
	return nil
}

func SampleTotal(plan *lightbake.CameraSamplePlan) uint64 {
	var total uint64
	if plan != nil {
		for _, n := range plan.Counts {
			total += uint64(n)
		}
	}
	return total
}

// sampledFrame is the output of renderSampledFrame for one frame time t.
type SampledFrame struct {
	Img     image.Image `json:"-" yaml:"-" xml:"-"`
	Linear  *renderpasses.LinearImage
	Preview *image.RGBA `json:"-" yaml:"-" xml:"-"`
	Cam     *scene3d.Camera
	Track   string              `json:"-" yaml:"-" xml:"-"`
	Stats   renderlookdev.Stats `json:"-" yaml:"-" xml:"-"`
	Extra   []diag.Diagnostic   `json:"-" yaml:"-" xml:"-"`
	NoCam   bool
	// dofDropped is the scene camera whose dof the frame's free camera renders without (render.DOFDropped).
	DofDropped string `json:"-" yaml:"-" xml:"-"`
}

// writeSampledOutput writes sf to path in format ("png", "png16", "hdr", or "exr") and returns its deterministic pixel hash.
func WriteSampledOutput(path, format string, sf *SampledFrame) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	switch format {
	case rendercore.FormatHDR:
		var buf bytes.Buffer
		if err := renderpasses.EncodeHDR(&buf, sf.Linear); err != nil {
			return "", err
		}
		if err := mediaexr.WriteFile(path, buf.Bytes()); err != nil {
			return "", err
		}
		return renderpasses.PixelHashLinear(sf.Linear), nil
	case rendercore.FormatEXR:
		exrImg := &mediaexr.LinearImage{Width: sf.Linear.Width, Height: sf.Linear.Height, Pix: sf.Linear.Pix}
		if err := mediaexr.WriteEXR(path, exrImg); err != nil {
			return "", err
		}
		return renderpasses.PixelHashLinear(sf.Linear), nil
	default:
		if err := mediaexr.WritePNG(path, sf.Img); err != nil {
			return "", err
		}
		return renderanime.PixelHashImage(sf.Img), nil
	}
}

func srgbByteToLinear(v uint8) float32 {
	x := float64(v) / 255.0
	if x <= 0.04045 {
		return float32(x / 12.92)
	}
	return float32(math.Pow((x+0.055)/1.055, 2.4))
}

// writeMultiLayerEXR packs the beauty linear image (when requested) and all auxiliary AOV passes into a single multi-layer OpenEXR file.
func WriteMultiLayerEXR(path string, o *OutputFlags, sf *SampledFrame, auxImgs map[string]*image.RGBA, auxChans map[string][]renderpasses.PassChannel) (string, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	var w, h int
	var channels []mediaexr.EXRChannel
	var hash string
	if o.WantsBeauty() && sf != nil && sf.Linear != nil {
		w, h = sf.Linear.Width, sf.Linear.Height
		n := w * h
		rCh := make([]float32, n)
		gCh := make([]float32, n)
		bCh := make([]float32, n)
		aCh := make([]float32, n)
		for i := range n {
			rCh[i] = sf.Linear.Pix[i*4]
			gCh[i] = sf.Linear.Pix[i*4+1]
			bCh[i] = sf.Linear.Pix[i*4+2]
			aCh[i] = sf.Linear.Pix[i*4+3]
		}
		channels = append(channels,
			mediaexr.EXRChannel{Name: "R", Data: rCh},
			mediaexr.EXRChannel{Name: "G", Data: gCh},
			mediaexr.EXRChannel{Name: "B", Data: bCh},
			mediaexr.EXRChannel{Name: "A", Data: aCh},
		)
		hash = renderpasses.PixelHashLinear(sf.Linear)
	}
	for _, p := range o.AuxPasses() {
		img := auxImgs[p]
		if img == nil {
			continue
		}
		if w == 0 || h == 0 {
			w, h = img.Bounds().Dx(), img.Bounds().Dy()
		}
		if hash == "" {
			hash = renderanime.PixelHashImage(img)
		}
		if fch := auxChans[p]; len(fch) > 0 {
			for _, ch := range fch {
				channels = append(channels, mediaexr.EXRChannel{Name: ch.Name, Data: ch.Data, Float32: ch.Float32})
			}
			continue
		}
		n := w * h
		switch p {
		case renderpasses.PassDepth:
			zCh := make([]float32, n)
			for i := range n {
				zCh[i] = float32(img.Pix[i*4]) / 255.0
			}
			channels = append(channels, mediaexr.EXRChannel{Name: "depth.Z", Data: zCh})
		case renderpasses.PassNormal:
			xCh := make([]float32, n)
			yCh := make([]float32, n)
			zCh := make([]float32, n)
			for i := range n {
				xCh[i] = float32(img.Pix[i*4])/255.0*2.0 - 1.0
				yCh[i] = float32(img.Pix[i*4+1])/255.0*2.0 - 1.0
				zCh[i] = float32(img.Pix[i*4+2])/255.0*2.0 - 1.0
			}
			channels = append(channels,
				mediaexr.EXRChannel{Name: "normal.X", Data: xCh},
				mediaexr.EXRChannel{Name: "normal.Y", Data: yCh},
				mediaexr.EXRChannel{Name: "normal.Z", Data: zCh},
			)
		case renderpasses.PassUnlit:
			rCh := make([]float32, n)
			gCh := make([]float32, n)
			bCh := make([]float32, n)
			for i := range n {
				rCh[i] = srgbByteToLinear(img.Pix[i*4])
				gCh[i] = srgbByteToLinear(img.Pix[i*4+1])
				bCh[i] = srgbByteToLinear(img.Pix[i*4+2])
			}
			channels = append(channels,
				mediaexr.EXRChannel{Name: "unlit.R", Data: rCh},
				mediaexr.EXRChannel{Name: "unlit.G", Data: gCh},
				mediaexr.EXRChannel{Name: "unlit.B", Data: bCh},
			)
		case renderpasses.PassID:
			rCh := make([]float32, n)
			gCh := make([]float32, n)
			bCh := make([]float32, n)
			for i := range n {
				rCh[i] = float32(img.Pix[i*4]) / 255.0
				gCh[i] = float32(img.Pix[i*4+1]) / 255.0
				bCh[i] = float32(img.Pix[i*4+2]) / 255.0
			}
			channels = append(channels,
				mediaexr.EXRChannel{Name: "id.R", Data: rCh},
				mediaexr.EXRChannel{Name: "id.G", Data: gCh},
				mediaexr.EXRChannel{Name: "id.B", Data: bCh},
			)
		case renderpasses.PassAO:
			yCh := make([]float32, n)
			for i := range n {
				yCh[i] = float32(img.Pix[i*4]) / 255.0
			}
			channels = append(channels, mediaexr.EXRChannel{Name: "ao.Y", Data: yCh})
		case renderpasses.PassMaterialID:
			rCh := make([]float32, n)
			gCh := make([]float32, n)
			bCh := make([]float32, n)
			for i := range n {
				rCh[i] = float32(img.Pix[i*4]) / 255.0
				gCh[i] = float32(img.Pix[i*4+1]) / 255.0
				bCh[i] = float32(img.Pix[i*4+2]) / 255.0
			}
			channels = append(channels,
				mediaexr.EXRChannel{Name: "material-id.R", Data: rCh},
				mediaexr.EXRChannel{Name: "material-id.G", Data: gCh},
				mediaexr.EXRChannel{Name: "material-id.B", Data: bCh},
			)
		case renderpasses.PassPosition:
			xCh := make([]float32, n)
			yCh := make([]float32, n)
			zCh := make([]float32, n)
			for i := range n {
				xCh[i] = float32(img.Pix[i*4]) / 255.0
				yCh[i] = float32(img.Pix[i*4+1]) / 255.0
				zCh[i] = float32(img.Pix[i*4+2]) / 255.0
			}
			channels = append(channels,
				mediaexr.EXRChannel{Name: "position.X", Data: xCh},
				mediaexr.EXRChannel{Name: "position.Y", Data: yCh},
				mediaexr.EXRChannel{Name: "position.Z", Data: zCh},
			)
		case renderpasses.PassUV:
			uCh := make([]float32, n)
			vCh := make([]float32, n)
			for i := range n {
				uCh[i] = float32(img.Pix[i*4]) / 255.0
				vCh[i] = float32(img.Pix[i*4+1]) / 255.0
			}
			channels = append(channels,
				mediaexr.EXRChannel{Name: "uv.U", Data: uCh},
				mediaexr.EXRChannel{Name: "uv.V", Data: vCh},
			)
		case renderpasses.PassMist:
			yCh := make([]float32, n)
			for i := range n {
				yCh[i] = float32(img.Pix[i*4]) / 255.0
			}
			channels = append(channels, mediaexr.EXRChannel{Name: "mist.Y", Data: yCh})
		case renderpasses.PassRoughness:
			yCh := make([]float32, n)
			for i := range n {
				yCh[i] = float32(img.Pix[i*4]) / 255.0
			}
			channels = append(channels, mediaexr.EXRChannel{Name: "roughness.Y", Data: yCh})
		case renderpasses.PassMetallic:
			yCh := make([]float32, n)
			for i := range n {
				yCh[i] = float32(img.Pix[i*4]) / 255.0
			}
			channels = append(channels, mediaexr.EXRChannel{Name: "metallic.Y", Data: yCh})
		case renderpasses.PassEmission, renderpasses.PassAlbedo, renderpasses.PassDiffuse, renderpasses.PassSpecular:
			rCh := make([]float32, n)
			gCh := make([]float32, n)
			bCh := make([]float32, n)
			for i := range n {
				rCh[i] = srgbByteToLinear(img.Pix[i*4])
				gCh[i] = srgbByteToLinear(img.Pix[i*4+1])
				bCh[i] = srgbByteToLinear(img.Pix[i*4+2])
			}
			channels = append(channels,
				mediaexr.EXRChannel{Name: p + ".R", Data: rCh},
				mediaexr.EXRChannel{Name: p + ".G", Data: gCh},
				mediaexr.EXRChannel{Name: p + ".B", Data: bCh},
			)
		case renderpasses.PassVelocity:
			xCh := make([]float32, n)
			yCh := make([]float32, n)
			for i := range n {
				xCh[i] = float32(img.Pix[i*4])/255.0*2.0 - 1.0
				yCh[i] = float32(img.Pix[i*4+1])/255.0*2.0 - 1.0
			}
			channels = append(channels,
				mediaexr.EXRChannel{Name: "velocity.X", Data: xCh},
				mediaexr.EXRChannel{Name: "velocity.Y", Data: yCh},
			)
		}
	}
	if err := mediaexr.WriteMultiLayerEXR(path, w, h, channels); err != nil {
		return "", err
	}
	return hash, nil
}

// sampleFunc renders one sample of the scene's current pose through cam: the image (nil for linear formats), the linear image (linear formats only), the 8-bit preview and the stats. The images may live in the session's buffers until its next frame.
type sampleFunc func(cam *scene3d.Camera) (image.Image, *renderpasses.LinearImage, *image.RGBA, renderlookdev.Stats, error)

// cameraFunc returns the camera a sample posed at at renders through, the cutscene camera track holding the view, and false when there is none.
type cameraFunc func(at time.Duration) (*scene3d.Camera, string, bool)

// renderSampledFrame renders one output frame at time t, handling -renderer pathtrace, -format hdr|exr|png16|png, -panorama equirect, and -motion-blur N. pool, when non-nil, holds replicas of sc that -motion-blur may render sub-frames on in parallel (see parallelSubframes); nil keeps every sub-frame on sc.
func RenderSampledFrame(
	sc *sceneclothedit1.Scene,
	clip *animimport.Clip,
	sess *renderanime.Session,
	pool *SubframePool,
	c *clicore.Common,
	o *OutputFlags,
	t time.Duration,
	warnedFOV *bool,
) (*SampledFrame, error) {
	isLinear := rendercore.IsLinearFormat(o.Format)
	renderEyeOrStereo, pickCam := sampleRenderer(sc, clip, sess, c, o)
	// Film grain in environment.lens moves with the frame number, the same for every sub-frame of the frame.
	lensFrame := PoseFrameIndex(c, clip, t)
	if sess != nil {
		sess.SetLensFrame(lensFrame)
	}

	sf := &SampledFrame{}
	if o.MotionBlur <= 1 || clip == nil {
		if clip != nil {
			clip.Pose(t)
		}
		cam, trk, ok := pickCam(t)
		if !ok {
			sf.NoCam = true
			return sf, nil
		}
		sf.Cam, sf.Track = cam, trk
		sf.DofDropped = droppedDOF(sc, cam, o)
		if o.Panorama == renderpasses.PanoramaEquirect {
			if d, has, isErr := panoramaCameraCheck(sc, cam, trk, warnedFOV); has {
				sf.Extra = append(sf.Extra, d)
				if isErr {
					return sf, nil
				}
			}
		}
		var err error
		sf.Img, sf.Linear, sf.Preview, sf.Stats, err = renderEyeOrStereo(cam)
		return sf, err
	}

	// Motion blur: evaluate frame-time cameraTrack and frameCam first (for manifest & motion-path overlay), then accumulate N sub-frame samples.
	clip.Pose(t)
	fc, trk, ok := pickCam(t)
	if !ok {
		sf.NoCam = true
		return sf, nil
	}
	fcCopy := *fc
	sf.Cam, sf.Track = &fcCopy, trk
	sf.DofDropped = droppedDOF(sc, fc, o)
	times := renderanime.SubFrameTimes(t, clip.Length(), clip.FPS, o.MotionBlur, o.Shutter, clip.Loop)
	outW, outH := o.OutputSize(c)
	acc := NewSampleAccumulator(outW, outH, o.Format)
	start := time.Now()
	if w := ParallelSubframes(pool, sc, c, o); w >= 2 {
		reps, err := pool.replicas(w)
		if err != nil {
			return sf, err
		}
		for _, r := range reps {
			r.Sess.SetLensFrame(lensFrame)
		}
		failed, err := acc.addParallel(reps, times, c, o)
		// Leave the main scene posed where the serial loop leaves it, so callers see the same state either way.
		clip.Pose(times[len(times)-1])
		if failed {
			if err == nil {
				sf.NoCam = true
			}
			return sf, err
		}
	} else {
		for _, tk := range times {
			clip.Pose(tk)
			cam, sampleTrk, ok := pickCam(tk)
			if !ok {
				sf.NoCam = true
				return sf, nil
			}
			if o.Panorama == renderpasses.PanoramaEquirect {
				if d, has, isErr := panoramaCameraCheck(sc, cam, sampleTrk, warnedFOV); has {
					sf.Extra = append(sf.Extra, d)
					if isErr {
						return sf, nil
					}
				}
			}
			sImg, sLin, sPrev, sst, serr := renderEyeOrStereo(cam)
			if serr != nil && !errors.Is(serr, rendercore.ErrEmptyRender) {
				return sf, serr
			}
			acc.Add(sImg, sLin, sPrev, sst, serr)
		}
	}
	if isLinear {
		sf.Linear, sf.Preview = acc.lin.Resolve()
	} else {
		sf.Img, sf.Preview = acc.acc.Resolve()
	}
	acc.Last.Elapsed = time.Since(start)
	sf.Stats = acc.Last
	if acc.empty == len(times) {
		return sf, rendercore.ErrEmptyRender
	}
	return sf, nil
}

// droppedDOF is the scene camera whose authored dof cam renders without, for a frame drawn by a renderer that draws dof and with no -dof flag to replace it.
func droppedDOF(sc *sceneclothedit1.Scene, cam *scene3d.Camera, o *OutputFlags) string {
	if o.Dof != nil || o.Fast || (o.Shading != rendercore.ShadingLit && o.Shading != rendercore.ShadingClay) {
		return ""
	}
	return rendercore.DOFDropped(sc.Built, cam)
}

// dofDroppedDiag warns that the frames listed (nil for a single render) lost camera's dof to a free camera.
func DofDroppedDiag(sc *sceneclothedit1.Scene, camera string, frames []int) diag.Diagnostic {
	d := diag.Diagnostic{
		Severity: diag.Warning, Code: diag.CodeDOFDropped, Stage: diag.StageRender, File: sc.Path, Object: camera,
		Frames:  diag.Ranges(frames),
		Message: fmt.Sprintf("camera %q sets dof, which the free camera (-orbit, -cam-pos, -view or -frame-object) renders without", camera),
		Fix:     "set depth of field for the free camera with -dof-focus, -dof-range or -dof-blur, or render through the scene camera",
	}
	d.Field, d.Line, d.Column = sc.Locate(camera, "camera.dof")
	return d
}

// denoisedSpp is how many samples are enough for a picture that the network denoises, and spareSpp from how many on they are many more than that. Pictures of 64 and 256 samples came out 0.7 % apart, the first in a quarter of the time.
const (
	denoisedSpp = 64
	spareSpp    = 4 * denoisedSpp
)

// SamplesToSpare returns the samples-to-spare warning on the render of file when it traces far more samples than its denoiser needs.
func (o *OutputFlags) SamplesToSpare(file string) []diag.Diagnostic {
	if o.Spp < spareSpp || o.Denoises() != renderlookdev.DenoiseFilterNetwork {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning, Code: diag.CodeSamplesToSpare, Stage: diag.StageRender, File: file,
		Message: fmt.Sprintf("-spp %d with the denoiser takes %.3g times as long as -spp %d, which looks the same but for grain and sparkles finer than a pixel", o.Spp, float64(o.Spp)/denoisedSpp, denoisedSpp),
		Fix:     fmt.Sprintf("drop -spp for its default of %d; keep %d only where that picture shows speckles", denoisedSpp, o.Spp),
	}}
}

// sampleRenderer returns the functions renderSampledFrame renders one sample with and picks a sample's camera with, bound to one scene, its clip and its session (nil for the path tracer).
// Denoises returns the filter of a run that path-traces and denoises, and nothing for any other.
func (o *OutputFlags) Denoises() renderlookdev.DenoiseFilter {
	if !o.denoise || o.Renderer != RendererPathtrace {
		return ""
	}
	return renderlookdev.DenoiseFilter(o.denoiseFilter)
}

// OpenDenoiser opens the GPU that -denoise filters on when filter is not empty: under -device gpu or auto, the path tracer's own GPU when it has one with compute shaders, and otherwise the hardware GPU opened for the denoiser alone. It sets c.DenoiseNet or, for the filters without a network, c.Denoiser, and c.DenoiseDevice, and returns the function that releases them, which the caller runs after the last frame. -device cpu, and auto without such a GPU, filter on the CPU; gpu without one fails with rendercore.ErrNoHardwareGPU.
func OpenDenoiser(c *clicore.Common, filter renderlookdev.DenoiseFilter) (func(), error) {
	noop := func() {}
	if filter == "" || c.Denoiser != nil || c.DenoiseNet != nil {
		return noop, nil
	}
	c.DenoiseDevice = rendercore.DeviceCPU
	request := c.Device
	if request == "" || request == rendercore.DeviceCPU {
		return noop, nil
	}
	hw, owned := c.PathDevice, false
	if hw == nil || !hw.Device().SupportsCompute() {
		var err error
		if hw, _, err = rendercore.OpenComputeDevice(request); err != nil {
			return noop, err
		}
		owned = hw != nil
	}
	if hw == nil {
		return noop, nil
	}
	var err error
	if filter == renderlookdev.DenoiseFilterNetwork {
		c.DenoiseNet, err = denoisenet.NewGPU(hw)
	} else {
		c.Denoiser, err = renderlookdev.NewDenoiseGPU(hw)
	}
	if err != nil {
		if owned {
			hw.Close()
		}
		if request == rendercore.DeviceGPU {
			return noop, fmt.Errorf("%w: %v", rendercore.ErrNoHardwareGPU, err)
		}
		return noop, nil
	}
	c.DenoiseDevice = rendercore.DeviceGPU
	return func() {
		c.Denoiser.Close()
		c.DenoiseNet.Close()
		if owned {
			hw.Close()
		}
		c.Denoiser, c.DenoiseNet = nil, nil
	}, nil
}

// denoiseGuidesEnv names a file that a path-traced frame writes what the denoiser sees to, for the scripts that train it.
const denoiseGuidesEnv = "KILN_DENOISE_GUIDES"

func writeDenoiseGuides(path string, ci *lightbake.CameraImage) error {
	g := denoisenet.FromCamera(ci)
	if g == nil {
		return fmt.Errorf("%s: this render has no guides", denoiseGuidesEnv)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	return errors.Join(g.Write(f), f.Close())
}

func sampleRenderer(sc *sceneclothedit1.Scene, clip *animimport.Clip, sess *renderanime.Session, c *clicore.Common, o *OutputFlags) (sampleFunc, cameraFunc) {
	isLinear := rendercore.IsLinearFormat(o.Format)
	var terrainCache renderlookdev.TerrainTextureCache
	// renderOne renders cam, with dof replacing o.dof for the path tracer; the session takes it from its own options.
	renderOne := func(cam *scene3d.Camera, dof *rendercore.DOF) (image.Image, *renderpasses.LinearImage, *image.RGBA, renderlookdev.Stats, error) {
		if o.Fast {
			if o.Shading == rendercore.ShadingAnime && o.ExposureSet {
				restore := rendercore.ApplyColorManagementOverride(sc.Built, o.SessionOptions(c))
				defer restore()
			}
			img, st, err := renderanime.FastPreview(sc.Built, cam, renderlookdev.FastPreviewOptions{
				TerrainCache:  &terrainCache,
				W:             c.Size.W,
				H:             c.Size.H,
				Region:        o.region,
				Shading:       o.Shading,
				Matcap:        o.matcap,
				Transparent:   o.drawsBare(),
				GlassBackdrop: o.stage.backdrop(),
				DepthNear:     o.depthNear,
				DepthFar:      o.depthFar,
			})
			if err == nil && o.Cavity && (o.Shading == rendercore.ShadingLit || o.Shading == rendercore.ShadingClay || o.Shading == rendercore.ShadingMatcap) {
				renderpasses.ApplyCavity(img, sc.Built, cam, c.Size.W, c.Size.H, o.region, float32(o.cavityStrength))
			}
			return img, nil, img, st, err
		}
		if o.Renderer == RendererPathtrace {
			t0 := time.Now()
			restoreColor := rendercore.ApplyColorManagementOverride(sc.Built, o.SessionOptions(c))
			defer restoreColor()
			ptW, ptH := c.Size.W, c.Size.H
			ptCam := cam
			if !o.region.Empty() {
				ptW, ptH = o.region.Dx(), o.region.Dy()
				rcam := *cam
				fw, fh := float32(c.Size.W), float32(c.Size.H)
				rcam.Projection.Region = scene3d.ProjectionRegion{
					MinX: float32(o.region.Min.X) / fw,
					MinY: float32(o.region.Min.Y) / fh,
					MaxX: float32(o.region.Max.X) / fw,
					MaxY: float32(o.region.Max.Y) / fh,
				}
				ptCam = &rcam
			}
			bounces := o.TracedBounces(sc.Built)
			ptOpts := lightbake.CameraRenderOptions{
				Hardware:            c.PathDevice,
				HardwareRayQuery:    c.PathDevice != nil,
				HardwareWholePaths:  c.PathDevice != nil,
				Width:               ptW,
				Height:              ptH,
				Samples:             o.Spp,
				AdaptiveError:       o.Adaptive,
				Bounces:             bounces,
				DirectOnly:          bounces == 0,
				Seed:                o.Seed,
				TransmissiveShadows: o.TransmissiveShadows,
				Sampler:             lightbake.CameraSamplerSobol,
				EnvironmentSampling: true,
				AnyMaterial:         o.stage.gpuOnly,
			}
			if o.Caustics {
				// NSGo Game's default photon budget, gather radius and bounce cap.
				ptOpts.Caustics = &lightbake.CausticsOptions{}
				if ptOpts.Hardware != nil && !o.stage.gpuOnly {
					// Known before the photons are traced, which takes a while.
					c.PathFallback(rendercore.Caustics)
					ptOpts.Hardware, ptOpts.HardwareRayQuery, ptOpts.HardwareWholePaths = nil, false, false
				}
			}
			ptOpts.OnHost = func(p lightbake.CameraHostProgress) {
				if p.Fallback.Reason != "" && c.PathDevice != nil && !o.stage.gpuOnly {
					c.PathFallback(p.Fallback)
				}
				if c.HostClock != nil {
					c.HostClock.Hear(p)
				}
			}
			if o.SubsurfaceWalk {
				// NSGo Game's default cap of scattering steps per walk.
				ptOpts.RandomWalkSubsurface = &lightbake.RandomWalkSubsurfaceOptions{Anisotropy: float32(o.SubsurfaceAnisotropy)}
			}
			if dof, ok := rendercore.FrameDOF(sc.Built, ptCam, dof, 1); ok {
				ptOpts.DepthOfField = &dof
			}
			guidesFile := os.Getenv(denoiseGuidesEnv)
			network := o.Denoises() == renderlookdev.DenoiseFilterNetwork
			var finish rendercore.FinishFunc
			if guidesFile != "" || network {
				ptOpts.Passes = lightbake.PassDenoise
				finish = func(ci *lightbake.CameraImage) (*lightbake.CameraImage, error) {
					if guidesFile != "" {
						if err := writeDenoiseGuides(guidesFile, ci); err != nil {
							return nil, err
						}
					}
					if !network {
						return ci, nil
					}
					return denoisenet.DenoiseImage(c.DenoiseNet, ci, float32(o.ClampRadiance))
				}
			}
			// The denoiser's guides rasterize both sides of every surface, so only the trace needs the materials changed.
			defer rendercore.IgnoreRasterCulling(sc.Built, &ptOpts)()
			var ci *lightbake.CameraImage
			var mask *image.Alpha
			var err error
			traces := 1
			if studio, room, lamps := scenecore7.TracedStudio(sc.Built, ptOpts.Caustics != nil, o.look(), ptCam.Right()); room != nil {
				in := rendercore.Studio{Room: room, Lamps: lamps}
				if ptOpts.Hardware != nil {
					var gap lightbake.CameraFallback
					if !o.stage.traced {
						// The first frame of a run says whether the GPU can draw the scene.
						if gap, err = rendercore.StudioDeviceGap(c.Tracer, studio, ptCam, ptOpts, in); err != nil {
							return nil, nil, nil, renderlookdev.Stats{}, err
						}
						o.stage.traced = gap.Reason == ""
					}
					if gap.Reason != "" {
						if o.stage.gpuOnly {
							return nil, nil, nil, renderlookdev.Stats{}, notOnGPU(gap.Reason)
						}
						c.PathFallback(gap)
						ptOpts.Hardware, ptOpts.HardwareRayQuery, ptOpts.HardwareWholePaths = nil, false, false
					}
				}
				ci, mask, err = rendercore.TraceStudio(c.Tracer, studio, ptCam, ptOpts, in, finish)
				if err == nil && ptOpts.Hardware != nil && ci.FallbackReason != "" {
					if o.stage.gpuOnly {
						return nil, nil, nil, renderlookdev.Stats{}, notOnGPU(ci.FallbackReason)
					}
					// Something came into view that the first frame did not have: the CPU draws this frame its own way too.
					o.stage.traced = false
					ptOpts.Hardware, ptOpts.HardwareRayQuery, ptOpts.HardwareWholePaths = nil, false, false
					ci, mask, err = rendercore.TraceStudio(c.Tracer, studio, ptCam, ptOpts, in, finish)
				}
			} else if o.drawsBare() {
				ci, mask, err = rendercore.TraceTransparent(c.Tracer, sc.Built, ptCam, ptOpts, finish)
				traces = 2
			} else {
				ci, err = c.Tracer.Render(sc.Built, ptCam, ptOpts)
				if err == nil && finish != nil {
					ci, err = finish(ci)
				}
			}
			if err != nil {
				return nil, nil, nil, renderlookdev.Stats{}, err
			}
			readbacks, lightSamples := ci.HardwareReadbacks, ci.HardwareLightSamples
			samples := SampleTotal(ci.SamplePlan) * uint64(traces)
			if o.ClampRadiance > 0 {
				ci = renderlookdev.ClampCameraImage(ci, float32(o.ClampRadiance))
			}
			if o.denoise && !network {
				ci, err = renderpasses.DenoiseCameraImageWithOptions(sc.Built, cam, c.Size.W, c.Size.H, o.region, ci, renderlookdev.DenoiseOptions{
					Filter:             renderlookdev.DenoiseFilter(o.denoiseFilter),
					AlbedoDemodulation: o.denoiseAlbedo,
					GPU:                c.Denoiser,
				})
				if err != nil {
					return nil, nil, nil, renderlookdev.Stats{}, err
				}
			}
			if mask != nil && !o.drawsBare() {
				overBackdrop(ci.Pix, mask.Pix, o.exposure().Behind(sc.Built.Environment.SkyColor))
				mask = nil
			}
			if mask != nil {
				img := o.toneMap(ci, sc.Built.Environment.ToneMap)
				if o.Tonemap == rendercore.ToneMapFalseColor {
					img = renderpasses.FalseColorImage(renderpasses.LinearFromCameraImage(ci), sc.Built.Environment.ToneMap.Exposure)
				}
				draw.DrawMask(img, img.Bounds(), img, image.Point{}, mask, image.Point{}, draw.Src)
				return img, nil, img, renderlookdev.Stats{Width: ptW, Height: ptH, SS: 1, MSAA: 1, SamplesTraced: samples, SPP: ptOpts.Samples, GPUReadbacks: readbacks, GPULightSamples: lightSamples, Elapsed: time.Since(t0)}, nil
			}
			if isLinear || o.Tonemap == rendercore.ToneMapFalseColor {
				lin := renderpasses.LinearFromCameraImage(ci)
				if o.Tonemap == rendercore.ToneMapFalseColor {
					fc := renderpasses.FalseColorImage(lin, sc.Built.Environment.ToneMap.Exposure)
					return fc, nil, fc, renderlookdev.Stats{
						Width: ptW, Height: ptH, SS: 1, MSAA: 1, SamplesTraced: samples, SPP: ptOpts.Samples, GPUReadbacks: readbacks, GPULightSamples: lightSamples,
						Elapsed: time.Since(t0),
					}, nil
				}
				prev := ci.ToneMap(sc.Built.Environment.ToneMap)
				return nil, lin, prev, renderlookdev.Stats{
					Width: ptW, Height: ptH, SS: 1, MSAA: 1, SamplesTraced: samples, SPP: ptOpts.Samples, GPUReadbacks: readbacks, GPULightSamples: lightSamples,
					Elapsed: time.Since(t0),
				}, nil
			}
			ptImg := o.toneMap(ci, sc.Built.Environment.ToneMap)
			return ptImg, nil, ptImg, renderlookdev.Stats{
				Width: ptW, Height: ptH, SS: 1, MSAA: 1, SamplesTraced: samples, SPP: ptOpts.Samples, GPUReadbacks: readbacks, GPULightSamples: lightSamples,
				Elapsed: time.Since(t0),
			}, nil
		}
		if isLinear {
			if o.Panorama == renderpasses.PanoramaEquirect {
				lin, prev, st, err := sess.PanoramaFrameLinear(cam, c.Size.W, c.Size.H)
				return nil, lin, prev, st, err
			}
			lin, prev, st, err := sess.FrameLinear(cam)
			return nil, lin, prev, st, err
		}
		if o.Panorama == renderpasses.PanoramaEquirect {
			img, prev, st, err := sess.PanoramaFrame(cam, c.Size.W, c.Size.H)
			return img, nil, prev, st, err
		}
		img, prev, st, err := sess.FrameImage(cam)
		return img, nil, prev, st, err
	}
	renderEyeOrStereo := func(cam *scene3d.Camera) (image.Image, *renderpasses.LinearImage, *image.RGBA, renderlookdev.Stats, error) {
		if o.Stereo == "" {
			return renderOne(cam, o.Dof)
		}
		// Each eye stands off the scene camera, so both take the dof cam would render with.
		eyeDOF := rendercore.StereoDOF(sc.Built, cam, o.Dof)
		if sess != nil && eyeDOF != o.Dof {
			if err := sess.SetDOF(eyeDOF); err != nil {
				return nil, nil, nil, renderlookdev.Stats{}, err
			}
			defer func() { _ = sess.SetDOF(o.Dof) }()
		}
		lCam, rCam := renderlookdev.StereoCameras(cam, float32(o.Ipd), float32(o.Convergence))
		lImg, _, lPrev, lSt, lErr := renderOne(lCam, eyeDOF)
		if lErr != nil && !errors.Is(lErr, rendercore.ErrEmptyRender) {
			return nil, nil, nil, renderlookdev.Stats{}, lErr
		}
		// Copy left eye immediately so rendering right eye does not overwrite the surface buffer.
		lPrevCopy := image.NewRGBA(lPrev.Bounds())
		copy(lPrevCopy.Pix, lPrev.Pix)
		var l16Copy *image.RGBA64
		if im16, ok := lImg.(*image.RGBA64); ok {
			l16Copy = image.NewRGBA64(im16.Bounds())
			copy(l16Copy.Pix, im16.Pix)
		}
		rImg, _, rPrev, rSt, rErr := renderOne(rCam, eyeDOF)
		if rErr != nil && !errors.Is(rErr, rendercore.ErrEmptyRender) {
			return nil, nil, nil, renderlookdev.Stats{}, rErr
		}
		prev := renderlookdev.ComposeStereoRGBA(lPrevCopy, rPrev, o.Stereo)
		var outImg image.Image = prev
		if l16Copy != nil {
			if r16, ok := rImg.(*image.RGBA64); ok {
				outImg = renderlookdev.ComposeStereoRGBA64(l16Copy, r16, o.Stereo)
			}
		}
		outW, outH := o.OutputSize(c)
		st := lSt
		st.Width, st.Height = outW, outH
		st.SamplesTraced += rSt.SamplesTraced
		st.GPUReadbacks += rSt.GPUReadbacks
		st.GPULightSamples += rSt.GPULightSamples
		st.DrawCalls += rSt.DrawCalls
		st.Triangles += rSt.Triangles
		st.Elapsed += rSt.Elapsed
		if errors.Is(lErr, rendercore.ErrEmptyRender) && errors.Is(rErr, rendercore.ErrEmptyRender) {
			return outImg, nil, prev, st, rendercore.ErrEmptyRender
		}
		return outImg, nil, prev, st, nil
	}
	pickCam := func(at time.Duration) (*scene3d.Camera, string, bool) {
		return ResolveCamera(sc, clip, sess, at, float32(c.Size.W)/float32(c.Size.H), o)
	}
	return renderEyeOrStereo, pickCam
}

func ParseOrbit(s string) (az, el, dist float32, err error) {
	parts := strings.Split(s, ",")
	if len(parts) != 2 && len(parts) != 3 {
		return 0, 0, 0, clicore.Usagef("-orbit expects az,el[,dist] in degrees (optional metres), got %q", s)
	}
	azF, e1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	elF, e2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if e1 != nil || e2 != nil || math.IsNaN(azF) || math.IsInf(azF, 0) || math.IsNaN(elF) || math.IsInf(elF, 0) {
		return 0, 0, 0, clicore.Usagef("-orbit angles must be finite numbers, got %q", s)
	}
	if elF < -89 || elF > 89 {
		return 0, 0, 0, clicore.Usagef("-orbit elevation must be between -89 and 89 degrees, got %v", elF)
	}
	var distF float64
	if len(parts) == 3 {
		var e3 error
		distF, e3 = strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
		if e3 != nil || math.IsNaN(distF) || math.IsInf(distF, 0) || distF <= 0 {
			return 0, 0, 0, clicore.Usagef("-orbit distance must be positive metres, got %q", parts[2])
		}
	}
	return float32(azF), float32(elF), float32(distF), nil
}

func ParseVec3Flag(flagName, s string) (math3d.Vec3, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return math3d.Vec3{}, clicore.Usagef("%s expects x,y,z in metres, got %q", flagName, s)
	}
	var vals [3]float32
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return math3d.Vec3{}, clicore.Usagef("%s expects three finite numbers x,y,z, got %q", flagName, s)
		}
		vals[i] = float32(v)
	}
	return math3d.Vec3{X: vals[0], Y: vals[1], Z: vals[2]}, nil
}

// resolveCamera chooses the effective camera for a frame according to -orbit, -cam-pos, -view, -frame-object, -look-at, -focal-length with -sensor and -sensor-fit, then -ortho-scale and -shift.
func ResolveCamera(sc *sceneclothedit1.Scene, clip *animimport.Clip, sess *renderanime.Session, at time.Duration, aspect float32, o *OutputFlags) (*scene3d.Camera, string, bool) {
	cam, trk, ok := resolveFramedCamera(sc, clip, sess, at, aspect, o)
	if !ok {
		return nil, "", false
	}
	return o.lens.apply(cam, aspect), trk, true
}

// stagedCamera reports whether sc shows the camera that kiln stages a model file with, which is no object of the scene's document, rather than one of its own.
func stagedCamera(sc *sceneclothedit1.Scene) bool {
	return !slices.Contains(sc.Order, ModelCameraID) && slices.ContainsFunc(sc.Built.Cameras, func(c *scenemodel.Camera) bool {
		return c != nil && c.Doc.Current && c.Object == ModelCameraID
	})
}

// resolveFramedCamera is ResolveCamera before -ortho-scale and -shift, which change the projection of whatever camera it frames.
func resolveFramedCamera(sc *sceneclothedit1.Scene, clip *animimport.Clip, sess *renderanime.Session, at time.Duration, aspect float32, o *OutputFlags) (*scene3d.Camera, string, bool) {
	// A clip that travels keeps the looser frame around the bounding sphere, which does not breathe with the motion, and so does a frame with gizmos, whose lights and cameras stand around the model.
	closeUp := (clip == nil || len(o.stage.points) > 0) && !o.Gizmos
	// -orbit and -cam-pos take the scene camera's field of view, so a free camera matches the shot it replaces; -focal-length overrides it, and 40 degrees stands in when the scene has no perspective camera.
	fovDeg := float32(40)
	if o.FocalLength > 0 {
		fovDeg = o.lens.fovDeg(o.FocalLength, aspect)
	} else if sc3, ok := sc.Built.ActiveCamera(aspect); ok && sc3.Projection.Kind == scene3d.ProjectionPerspective {
		fovDeg = math3d.RadToDeg(sc3.Projection.FOVY)
	}
	if o.OrbitSet {
		bounds, ok, err := o.targetBounds(sc.Built, clip)
		if err != nil || !ok {
			return nil, "", false
		}
		if o.LookAtSet {
			return scenecore6.OrbitCameraAround(o.LookAt, bounds, o.OrbitAz, o.OrbitEl, o.OrbitDist, fovDeg, aspect), "", true
		}
		if closeUp && o.OrbitDist <= 0 {
			return o.fitCamera(sc.Built, clip, bounds, scenecore7.OrbitCamera(bounds, o.OrbitAz, o.OrbitEl, 0, fovDeg, aspect), aspect), "", true
		}
		return scenecore7.OrbitCamera(bounds, o.OrbitAz, o.OrbitEl, o.OrbitDist, fovDeg, aspect), "", true
	}
	if o.CamPosSet {
		target := math3d.Vec3{}
		if o.LookAtSet {
			target = o.LookAt
		} else if bounds, ok, err := o.targetBounds(sc.Built, clip); err == nil && ok {
			target = bounds.Center()
		}
		return scenecore5.FreeCamera(o.CamPos, target, fovDeg, aspect), "", true
	}
	if o.View != "" {
		bounds, ok, err := o.targetBounds(sc.Built, clip)
		if err != nil || !ok {
			return nil, "", false
		}
		cam, err := scenecore7.ViewCamera(bounds, o.View, aspect)
		if err != nil {
			return nil, "", false
		}
		if o.FocalLength > 0 {
			cam = o.lens.applyFocal(cam, o.FocalLength, aspect)
			if cam.Projection.Kind == scene3d.ProjectionPerspective {
				cam = scenecore8.FrameCameraOn(cam, bounds, aspect)
			}
		}
		if closeUp && !o.LookAtSet && cam.Projection.Kind == scene3d.ProjectionPerspective {
			cam = o.fitCamera(sc.Built, clip, bounds, cam, aspect)
		}
		if o.LookAtSet {
			cam = scenecore5.AimCameraAt(cam, o.LookAt)
		}
		return cam, "", true
	}
	var cam *scene3d.Camera
	var trk string
	var ok bool
	if sess != nil {
		cam, trk, ok = FrameCamera(clip, at, sess)
	} else {
		if clip != nil {
			if c3d, cok := clip.Camera(at); cok {
				cam, trk, ok = c3d, clip.CameraTrack(at), true
			}
		}
		if !ok {
			cam, ok = sc.Built.ActiveCamera(aspect)
		}
	}
	if !ok {
		return nil, "", false
	}
	if o.FocalLength > 0 {
		cam = o.lens.applyFocal(cam, o.FocalLength, aspect)
	} else if closeUp && trk == "" && o.FrameObject == "" && !o.LookAtSet && stagedCamera(sc) {
		// The camera a model file is staged with stands off far enough for any of its clips; it closes in on what the run shows.
		if bounds, bok, err := o.targetBounds(sc.Built, clip); err == nil && bok {
			cam = o.fitCamera(sc.Built, clip, bounds, cam, aspect)
		}
	}
	if o.FrameObject != "" {
		bounds, bok, err := o.targetBounds(sc.Built, clip)
		if err != nil || !bok {
			return nil, "", false
		}
		if closeUp && !o.LookAtSet {
			cam = o.fitCamera(sc.Built, clip, bounds, cam, aspect)
		} else {
			cam = scenecore8.FrameCameraOn(cam, bounds, aspect)
		}
	}
	if o.LookAtSet {
		cam = scenecore5.AimCameraAt(cam, o.LookAt)
	}
	return cam, trk, true
}
