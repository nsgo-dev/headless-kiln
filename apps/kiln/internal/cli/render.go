package cli

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenetemple"
)

// renderCommand renders one still of a scene, optionally posed by a timeline cutscene.
var renderCommand = &command{
	name:    "render",
	args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl>",
	summary: "Render the scene, posed at -t or -frame when -anim is given, or a model file under studio lights, to one PNG",
	define:  defineRender,
}

// renderResult is the JSON document kiln render -json writes.
type renderResult struct {
	AdaptiveError   float64 `json:"adaptiveError,omitempty"`
	GPUReadbacks    int     `json:"gpuReadbacks,omitempty"`
	GPULightSamples uint64  `json:"gpuLightSamples,omitempty"`
	SamplesTraced   uint64  `json:"samplesTraced,omitempty"`

	result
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
	// DepthRange records [near, far] when -depth-range is set.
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
	// Renderer, SPP, Bounces, Seed and ClampRadiance are set when -renderer pathtrace is used.
	Renderer      string  `json:"renderer,omitempty"`
	SPP           int     `json:"spp,omitempty"`
	Bounces       int     `json:"bounces,omitempty"`
	Seed          uint64  `json:"seed,omitempty"`
	ClampRadiance float64 `json:"clampRadiance,omitempty"`
	// deviceDoc records the device the frame rendered on.
	deviceDoc
	// GOARCH is recorded because pixels are exact only within one architecture.
	GOARCH       string                           `json:"goarch"`
	PixelSHA256  string                           `json:"pixelSha256,omitempty"`
	MS           int64                            `json:"ms"`
	Render       *renderStats                     `json:"render,omitempty"`
	TexelDensity *renderlookdev.TexelDensityStats `json:"texelDensity,omitempty"`
	Overdraw     *renderlookdev.OverdrawStats     `json:"overdraw,omitempty"`
	Cameras      []cameraRenderResult             `json:"cameras,omitempty"`
}

// cameraRenderResult records one camera's output when -all-cameras is set.
type cameraRenderResult struct {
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
type renderStats struct {
	TotalItems   int    `json:"totalItems"`
	VisibleItems int    `json:"visibleItems"`
	CulledItems  int    `json:"culledItems"`
	DrawCalls    int    `json:"drawCalls"`
	Triangles    uint64 `json:"triangles"`
	Particles    int    `json:"particles,omitempty"`
}

func statsOf(st renderlookdev.Stats) *renderStats {
	return &renderStats{TotalItems: st.TotalItems, VisibleItems: st.VisibleItems, CulledItems: st.CulledItems, DrawCalls: st.DrawCalls, Triangles: st.Triangles, Particles: st.Particles}
}

// withParticles has the session draw the particles3d emitters of clip's active control-track clips; o is unchanged without a clip.
func withParticles(o rendercore.Options, clip *animimport.Clip) rendercore.Options {
	if clip != nil {
		o.Particles3D = clip.ActiveParticles3D
	}
	return o
}

func defineRender(a *app, fs *flag.FlagSet) func(args []string) error {
	c := addCommon(fs, true, true)
	fs.Var(&c.vars.params, "param", paramUsage)
	fs.BoolVar(&c.vars.noCache, "no-cache", false, noCacheUsage)
	fs.StringVar(&c.vars.variant, "variant", "", variantUsage)
	o := addOutputFlags(fs)
	fs.Lookup("seed").Usage = "path tracer deterministic random `seed` (positive), and the seed of a *.sculpt.yaml or *.assembly.yaml input's rand, randint and jitter calls; with the raster renderer, only the latter"
	var (
		out        string
		allCameras bool
	)
	fs.StringVar(&out, "o", "", "output PNG `file` (default out/<scene name>.png), or output directory when -all-cameras is set")
	fs.BoolVar(&allCameras, "all-cameras", false, "render every camera in the scene in one pass into directory -o (default out/<scene name>-cameras); excludes -camera and -view")
	return func(args []string) error {
		if err := c.validate(fs); err != nil {
			return err
		}
		// -seed also seeds a sculpt or assembly input, so it is not only the path tracer's.
		o.seedModel = len(args) == 1 && (isSculptFile(args[0]) || isAssemblyFile(args[0])) && flagSet(fs, "seed")
		if err := o.validate(fs, c); err != nil {
			return err
		}
		if allCameras && c.camera != "" {
			return usagef("-all-cameras and -camera cannot be used together")
		}
		if allCameras && (o.view != "" || o.orbitSet || o.camPosSet) {
			return usagef("-all-cameras cannot be used with -view, -orbit or -cam-pos")
		}
		if len(args) != 1 {
			return usagef("render takes one scene file, got %d arguments", len(args))
		}
		if scenefbx.IsScene2DFile(args[0]) {
			return render2D(a, fs, c, o, out, args[0])
		}
		if c.tSet && c.anim == "" {
			return usagef("-t needs -anim: without an animation nothing moves")
		}
		scenePath := args[0]
		if o.seedModel {
			c.vars.seed = seedFlag{v: int64(o.seed), set: true}
		}
		if err := requireModelVars(c.vars, scenePath); err != nil {
			return err
		}
		if err := checkVariantInput(c.vars.variant, scenePath); err != nil {
			return err
		}
		if out == "" {
			if allCameras {
				out = filepath.Join("out", sceneBase(scenePath)+"-cameras")
			} else {
				out = filepath.Join("out", sceneBase(scenePath)+renderpasses.FormatExt(o.format))
			}
		}
		in, err := loadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		outW, outH := o.outputSize(c)
		doc := renderResult{
			result: result{Version: jsonVersion, Command: "render", BuildCache: in.buildCache, Diagnostics: in.ds},
			Scene:  scenePath, Variant: c.vars.variant, Anim: c.anim, T: c.t,
			Width: outW, Height: outH, SS: c.ss,
			Format: o.format, Transparent: o.transparent, ShadowCatcher: o.shadowCatcher, Panorama: o.panorama,
			MotionPath:   o.motionPathIDs,
			Region:       o.regionSlice(),
			DepthRange:   o.depthRangeSlice(),
			Cavity:       o.cavity,
			Freestyle:    o.freestyle,
			OnionSkin:    o.onionSkin,
			Wireframe:    o.wireframe,
			LookdevBalls: o.lookdevBalls,
			ToneMap:      o.tonemap,
			Look:         o.look,
			Gamma:        o.gamma,
			Stereo:       o.stereo,
			Fast:         o.fast,
			GOARCH:       runtime.GOARCH,
		}
		if o.exposureSet {
			ev := o.exposureEV
			doc.ExposureEV = &ev
		}
		if o.shading != rendercore.ShadingLit {
			doc.Shading = o.shading
		}
		if o.renderer == rendererPathtrace {
			doc.AdaptiveError = o.adaptive
			doc.Renderer, doc.SPP, doc.Bounces, doc.Seed, doc.ClampRadiance = rendererPathtrace, o.spp, o.bounces, o.seed, o.clampRadiance
		}
		if o.motionBlur > 1 {
			doc.MotionBlur, doc.Shutter = o.motionBlur, o.shutter
		}
		if diag.HasErrors(in.ds) {
			return a.finish(c.json, &doc, &doc.result)
		}
		if o.transparent && (len(in.sc.Built.FogVolumes) > 0 || len(in.sc.Built.SmokeDomains) > 0) {
			return usagef("-transparent cannot be used with a scene that has local fog volumes or smoke domains")
		}
		if o.frameObject != "" && in.sc.Built.Objects[o.frameObject] == nil {
			return usagef("-frame-object: unknown object id %q", o.frameObject)
		}
		if err := o.checkHoldout(in.sc.Built); err != nil {
			return err
		}
		if err := checkDOFFocus(in.sc.Built, o.dof); err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(in.sc.Built, o.isolateIDs, o.hideIDs)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreVis()
		restoreLight, err := o.applyLightingOverrides(in.sc.Built)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreLight()
		blank := blankRenders{lit: o.wantsBeauty() && litShading(o.shading)}
		if blank.lit {
			doc.Diagnostics = append(doc.Diagnostics, noLightsDiags(in.sc, o.shading, o.lightingActive())...)
			diag.Sort(doc.Diagnostics)
		}
		if o.renderer == rendererPathtrace {
			doc.Diagnostics = append(doc.Diagnostics, scenetemple.PathtraceDiagnostics(in.sc, allCameras || in.clip != nil)...)
			diag.Sort(doc.Diagnostics)
		}
		tracks, err := prepareMotionPaths(in.sc, in.clip, o.motionPathIDs)
		if err != nil {
			return err
		}
		t, err := c.poseTime(in.clip)
		if err != nil {
			return err
		}
		doc.Frame, doc.T = c.frame, t.Seconds()
		var sess *renderanime.Session
		if o.renderer != rendererPathtrace && !o.fast {
			if o.probes == "auto" {
				// Bake unbaked probes at the authored pose, before posing the timeline.
				var pOpts scenelighting.ProbeBakeOptions
				if a.probeBakeOpts != nil {
					pOpts = *a.probeBakeOpts
				}
				doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(in.sc, pOpts)...)
				diag.Sort(doc.Diagnostics)
			}
			sess, err = renderanime.NewSession(in.sc.Built, withParticles(o.sessionOptions(c), in.clip))
			if err != nil {
				return err
			}
			c.pinDevice(sess.DeviceInfo())
			doc.MSAA = sess.Options().MSAA
			doc.FXAA = sess.Options().FXAA == rendercore.FXAAOn
			doc.FogShadowSamples = sess.Options().FogShadowSamples
		} else if o.fast {
			doc.MSAA = 1
			c.pinDevice(c.cpuDevice(reasonFast))
		} else {
			hw, info, openErr := rendercore.OpenPathDevice(c.sessionDevice())
			if openErr != nil {
				return openErr
			}
			c.pathDevice = hw
			if hw != nil {
				defer hw.Close()
			}
			c.pinDevice(info)
		}
		doc.deviceDoc = deviceDocOf(*c.pinned)
		a.warnDevice(*c.pinned)
		warnedFOV := false
		var (
			sf   *sampledFrame
			ferr error
		)
		if allCameras {
			if len(in.sc.Built.Cameras) == 0 {
				doc.Diagnostics = append(doc.Diagnostics, noCameraDiag(scenePath))
				if sess != nil {
					if err := sess.Close(); err != nil {
						return err
					}
				}
				return a.finish(c.json, &doc, &doc.result)
			}
			if err := os.MkdirAll(out, 0o755); err != nil {
				if sess != nil {
					_ = sess.Close()
				}
				return err
			}
			if o.wantsIDMap() {
				doc.IDMap = renderpasses.ObjectIDMap(in.sc.Built)
			}
			if o.wantsMaterialIDMap() {
				doc.MaterialIDMap = renderpasses.MaterialIDMap(in.sc.Built)
			}
			if o.wantsCryptomatteManifest() {
				doc.CryptomatteManifest = renderpasses.CryptomatteManifest(in.sc.Built)
			}
			auxList := o.auxPasses()
			var fps int
			var loop bool
			if in.clip != nil {
				fps, loop = in.clip.FPS, in.clip.Loop
			}
			for idx, scCam := range in.sc.Built.Cameras {
				if scCam == nil || scCam.Node == nil || !scCam.Node.EffectiveVisible() || !scCam.Node.EffectiveEnabled() {
					continue
				}
				camName := scCam.Object
				if scCam.ModelNode != "" {
					if camName != "" {
						camName += "-" + scCam.ModelNode
					} else {
						camName = scCam.ModelNode
					}
				}
				if camName == "" {
					camName = fmt.Sprintf("camera-%d", idx+1)
				}
				restoreCam := scenecore4.SetActiveCameraPtr(in.sc.Built, scCam)
				var sf *sampledFrame
				var ferr error
				if o.wantsBeauty() {
					// Every camera renders its sub-frames on the main scene: replicas would need the same active camera.
					sf, ferr = renderSampledFrame(in.sc, in.clip, sess, nil, c, o, t, &warnedFOV)
				} else {
					sf = &sampledFrame{}
					if in.clip != nil {
						in.clip.Pose(t)
					}
					var ok bool
					sf.cam, sf.track, ok = resolveCamera(in.sc, in.clip, sess, t, float32(c.size.W)/float32(c.size.H), o)
					sf.noCam = !ok
				}
				if len(sf.extra) > 0 {
					doc.Diagnostics = append(doc.Diagnostics, sf.extra...)
				}
				if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
					restoreCam()
					if sess != nil {
						_ = sess.Close()
					}
					return ferr
				}
				if errors.Is(ferr, rendercore.ErrEmptyRender) {
					doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(scenePath, nil, sf.stats))
				} else {
					blank.add(0, camName, sf.preview)
				}
				var auxImgs map[string]*image.RGBA
				var auxChans map[string][]renderpasses.PassChannel
				if len(auxList) > 0 {
					if in.clip != nil {
						in.clip.Pose(t)
					}
					var perr error
					auxImgs, auxChans, perr = renderAuxPasses(in.sc, in.clip, t, sess, sf, auxList, c, o)
					if perr != nil {
						restoreCam()
						if sess != nil {
							_ = sess.Close()
						}
						return perr
					}
				}
				restoreCam()

				camOut := filepath.Join(out, sanitizeFilePart(camName)+renderpasses.FormatExt(o.format))
				doc.SamplesTraced += sf.stats.SamplesTraced
				doc.GPUReadbacks += sf.stats.GPUReadbacks
				doc.GPULightSamples += sf.stats.GPULightSamples
				cr := cameraRenderResult{GPUReadbacks: sf.stats.GPUReadbacks, GPULightSamples: sf.stats.GPULightSamples, SamplesTraced: sf.stats.SamplesTraced, Camera: camName, File: camOut, TexelDensity: sf.stats.TexelDensity, Overdraw: sf.stats.Overdraw, MS: sf.stats.Elapsed.Milliseconds()}
				if len(o.passes) > 0 {
					cr.Passes = make(map[string]string, len(o.passes))
				}
				if o.format == rendercore.FormatEXR && len(o.passes) > 0 {
					pixHash, werr := writeMultiLayerEXR(camOut, o, sf, auxImgs, auxChans)
					if werr != nil {
						if sess != nil {
							_ = sess.Close()
						}
						return werr
					}
					cr.PixelSHA256 = pixHash
					for _, p := range o.passes {
						cr.Passes[p] = camOut
					}
					if !c.json {
						fmt.Fprintln(a.stdout, camOut)
					}
				} else {
					if o.wantsBeauty() {
						if in.clip != nil && (o.shadowCatcher || o.freestyle || o.grid || o.bounds || o.wireframe || o.skeleton || o.gizmos || o.colliders || o.lookdevBalls) {
							in.clip.Pose(t)
						}
						applyPostOverlays(sf, in.sc, c, o, tracks, fps, loop, poseFrameIndex(c, in.clip, t), scenePath, t.Seconds())
						pixHash, werr := writeSampledOutput(camOut, o.format, sf)
						if werr != nil {
							if sess != nil {
								_ = sess.Close()
							}
							return werr
						}
						cr.PixelSHA256 = pixHash
						if len(o.passes) > 0 {
							cr.Passes[renderpasses.PassBeauty] = camOut
						}
						if !c.json {
							fmt.Fprintln(a.stdout, camOut)
						}
					}
					for _, p := range auxList {
						pPath := passOutputPath(camOut, p)
						if werr := writePNGFile(pPath, auxImgs[p]); werr != nil {
							if sess != nil {
								_ = sess.Close()
							}
							return werr
						}
						cr.Passes[p] = pPath
						if !c.json {
							fmt.Fprintln(a.stdout, pPath)
						}
					}
				}
				if o.lightGroups {
					if in.clip != nil {
						in.clip.Pose(t)
					}
					lgs, lerr := writeLightGroupPasses(camOut, in.sc, sf.cam, c, o)
					if lerr != nil {
						if sess != nil {
							_ = sess.Close()
						}
						return lerr
					}
					cr.LightGroups = lgs
					if !c.json {
						for _, lg := range lgs {
							fmt.Fprintln(a.stdout, lg.Path)
						}
					}
				}
				doc.Cameras = append(doc.Cameras, cr)
				doc.MS += cr.MS
			}
			if sess != nil {
				if err := sess.Close(); err != nil {
					return err
				}
			}
			doc.Diagnostics = append(doc.Diagnostics, blank.diags(scenePath)...)
			diag.Sort(doc.Diagnostics)
			return a.finish(c.json, &doc, &doc.result)
		}

		if o.wantsBeauty() {
			pool := newSubframePool(replicaBuilder(scenePath, c, o, in.sc, sceneOverrides(o)))
			sf, ferr = renderSampledFrame(in.sc, in.clip, sess, pool, c, o, t, &warnedFOV)
			if err := pool.Close(); err != nil && ferr == nil {
				ferr = err
			}
		} else {
			sf = &sampledFrame{}
			if in.clip != nil {
				in.clip.Pose(t)
			}
			var ok bool
			sf.cam, sf.track, ok = resolveCamera(in.sc, in.clip, sess, t, float32(c.size.W)/float32(c.size.H), o)
			sf.noCam = !ok
		}
		doc.SamplesTraced = sf.stats.SamplesTraced
		doc.GPUReadbacks, doc.GPULightSamples = sf.stats.GPUReadbacks, sf.stats.GPULightSamples
		doc.TexelDensity, doc.Overdraw = sf.stats.TexelDensity, sf.stats.Overdraw
		doc.CameraTrack = sf.track
		if sf.dofDropped != "" {
			sf.extra = append(sf.extra, dofDroppedDiag(in.sc, sf.dofDropped, nil))
		}
		if len(sf.extra) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, sf.extra...)
			diag.Sort(doc.Diagnostics)
		}
		if sf.noCam {
			doc.Diagnostics = append(doc.Diagnostics, noCameraDiag(scenePath))
			if sess != nil {
				if err := sess.Close(); err != nil {
					return err
				}
			}
			return a.finish(c.json, &doc, &doc.result)
		}
		if diag.HasErrors(sf.extra) {
			if sess != nil {
				_ = sess.Close()
			}
			return a.finish(c.json, &doc, &doc.result)
		}
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			if sess != nil {
				_ = sess.Close()
			}
			return ferr
		}
		if errors.Is(ferr, rendercore.ErrEmptyRender) {
			doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(scenePath, nil, sf.stats))
		} else {
			blank.add(0, "", sf.preview)
			doc.Diagnostics = append(doc.Diagnostics, blank.diags(scenePath)...)
		}
		// Apply animation onion-skinning before closing sess so neighbor frames render through the same session.
		if o.wantsBeauty() && o.onionSkin > 0 && in.clip != nil {
			if err := applyOnionSkin(sf, in.sc, in.clip, sess, c, o, poseFrameIndex(c, in.clip, t), t, &warnedFOV); err != nil {
				if sess != nil {
					_ = sess.Close()
				}
				return err
			}
		}
		// Render any auxiliary AOV passes on the same session before closing it.
		auxList := o.auxPasses()
		var auxImgs map[string]*image.RGBA
		var auxChans map[string][]renderpasses.PassChannel
		if len(auxList) > 0 {
			if in.clip != nil {
				in.clip.Pose(t)
			}
			var perr error
			auxImgs, auxChans, perr = renderAuxPasses(in.sc, in.clip, t, sess, sf, auxList, c, o)
			if perr != nil {
				if sess != nil {
					_ = sess.Close()
				}
				return perr
			}
		}
		if sess != nil {
			if err := sess.Close(); err != nil {
				return err
			}
		}
		if o.wantsIDMap() {
			doc.IDMap = renderpasses.ObjectIDMap(in.sc.Built)
		}
		if o.wantsMaterialIDMap() {
			doc.MaterialIDMap = renderpasses.MaterialIDMap(in.sc.Built)
		}
		if o.wantsCryptomatteManifest() {
			doc.CryptomatteManifest = renderpasses.CryptomatteManifest(in.sc.Built)
		}
		if len(o.passes) > 0 {
			doc.Passes = make(map[string]string, len(o.passes))
		}
		if o.format == rendercore.FormatEXR && len(o.passes) > 0 {
			pixHash, err := writeMultiLayerEXR(out, o, sf, auxImgs, auxChans)
			if err != nil {
				return err
			}
			doc.File, doc.PixelSHA256, doc.MS, doc.Render = out, pixHash, sf.stats.Elapsed.Milliseconds(), statsOf(sf.stats)
			for _, p := range o.passes {
				doc.Passes[p] = out
			}
			if !c.json {
				fmt.Fprintln(a.stdout, out)
			}
		} else {
			if o.wantsBeauty() {
				if in.clip != nil && (o.shadowCatcher || o.freestyle || o.grid || o.bounds || o.wireframe || o.skeleton || o.gizmos || o.colliders || o.lookdevBalls) {
					in.clip.Pose(t)
				}
				var fps int
				var loop bool
				if in.clip != nil {
					fps, loop = in.clip.FPS, in.clip.Loop
				}
				applyPostOverlays(sf, in.sc, c, o, tracks, fps, loop, poseFrameIndex(c, in.clip, t), scenePath, t.Seconds())
				pixHash, err := writeSampledOutput(out, o.format, sf)
				if err != nil {
					return err
				}
				doc.File, doc.PixelSHA256, doc.MS, doc.Render = out, pixHash, sf.stats.Elapsed.Milliseconds(), statsOf(sf.stats)
				if len(o.passes) > 0 {
					doc.Passes[renderpasses.PassBeauty] = out
				}
				if !c.json {
					fmt.Fprintln(a.stdout, out)
				}
			}
			for _, p := range auxList {
				pPath := passOutputPath(out, p)
				if err := writePNGFile(pPath, auxImgs[p]); err != nil {
					return err
				}
				doc.Passes[p] = pPath
				if !c.json {
					fmt.Fprintln(a.stdout, pPath)
				}
			}
		}
		if o.lightGroups {
			if in.clip != nil {
				in.clip.Pose(t)
			}
			lgs, lerr := writeLightGroupPasses(out, in.sc, sf.cam, c, o)
			if lerr != nil {
				return lerr
			}
			doc.LightGroups = lgs
			if !c.json {
				for _, lg := range lgs {
					fmt.Fprintln(a.stdout, lg.Path)
				}
			}
		}
		return a.finish(c.json, &doc, &doc.result)
	}
}

// renderInputs is a loaded scene and, when an animation was given, the cutscene bound to it.
type renderInputs struct {
	sc   *sceneclothedit1.Scene
	clip *animimport.Clip // nil without -anim, when nothing was built, or when the cutscene has errors
	ds   []diag.Diagnostic
	// animFailed is set when -anim was given but the cutscene or an animation file it plays did not load cleanly against the scene, so the scene cannot be posed as the animation means.
	animFailed bool
	// buildCache is how building a model file argument used the build cache.
	buildCache buildCacheUse
}

// poseFindings drops from ds, the findings of scene.Inspect, the framing findings that depend on where the parts are, when the animation that poses them failed: measured at rest they would be a cascade of the cutscene error, with fixes that damage the scene, such as moving a foot that IK puts on a pedal.
func (in *renderInputs) poseFindings(ds []diag.Diagnostic) []diag.Diagnostic {
	if !in.animFailed {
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

func loadProjectScene(path, camera, root string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	opts := scenecore2.LoadOptions{Camera: camera}
	if root != "" {
		info, err := os.Stat(root)
		if err != nil {
			return nil, nil, usagef("-asset-root: %v", err)
		}
		if !info.IsDir() {
			return nil, nil, usagef("-asset-root %q must be a directory", root)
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
			return nil, nil, usagef("scene %q must be inside -asset-root %q", path, root)
		}
		opts.AssetRoot = root
		opts.ProjectPath = filepath.ToSlash(rel)
	}
	return sceneclothedit1.Load(path, opts)
}

// loadRenderInputs loads the scene at scenePath through -camera, or stages a model file as loadModelScene does, and, with -anim, loads the cutscene and binds it to the built scene at -fps, with -loop. Problems in the files are diagnostics; the error is non-nil only when a file cannot be read, nothing explains why the scene was not built, or the cutscene's length does not fit the frame rate (a usage error).
func loadRenderInputs(scenePath string, c *common) (*renderInputs, error) {
	// kiln's other YAML files would only fail the scene schema with every top-level key unknown, which hides the mistake.
	for _, f := range []struct{ suffix, what, fix string }{
		{".cutscene.yaml", "a cutscene", "pass it with -anim and the scene its scene field names as the argument"},
		{".animation.yaml", "an animation clip", "play it from an animation track of a cutscene passed with -anim, and pass the scene as the argument"},
		{".material.yaml", "a material", "name it in an object's material: in a scene and pass the scene"},
	} {
		if strings.HasSuffix(strings.ToLower(scenePath), f.suffix) {
			return nil, usagef("%q is %s, not a scene: %s", scenePath, f.what, f.fix)
		}
	}
	if scenefbx.IsScene2DFile(scenePath) {
		return nil, usagef("%s is a 2D scene; kiln render, frames, inspect and check take 2D scenes, and the other commands 3D ones", scenePath)
	}
	var (
		sc  *sceneclothedit1.Scene
		ds  []diag.Diagnostic
		use buildCacheUse
		err error
	)
	if isModelFile(scenePath) {
		if c.assetRoot != "" {
			return nil, usagef("-asset-root requires a 3D scene")
		}
		if sc, ds, use, err = loadModelScene(scenePath, c.camera, float32(c.size.W)/float32(c.size.H), c.vars); err != nil {
			return nil, err
		}
	} else {
		sc, ds, err = loadProjectScene(scenePath, c.camera, c.assetRoot)
		if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
			return nil, err
		}
		if err != nil && !diag.HasErrors(ds) {
			return nil, err
		}
	}
	in := &renderInputs{sc: sc, ds: ds, buildCache: use}
	if c.anim == "" || sc == nil {
		return in, nil
	}
	clip, ads, err := animimport.Load(c.anim, sc, animimport.Options{FPS: c.fps, Loop: c.loop, Aspect: float32(c.size.W) / float32(c.size.H)})
	if err != nil {
		return nil, err
	}
	in.clip = clip
	in.animFailed = diag.HasErrors(ads)
	in.ds = append(in.ds, ads...)
	diag.Sort(in.ds)
	if clip != nil {
		length := clip.Length()
		switch {
		case clip.Frames < 1:
			return nil, usagef("%s is %v long, less than one frame at -fps %d", c.anim, length, c.fps)
		case c.loop && !clip.FramesExact():
			return nil, usagef("-loop needs a length that is a whole number of frames: %s is %v long, %.4g frames at -fps %d; change its length or -fps", c.anim, length, length.Seconds()*float64(c.fps), c.fps)
		}
	}
	return in, nil
}

// poseTime returns the time -t or -frame asks for in clip: 0 when neither is given or there is no clip.
func (c *common) poseTime(clip *animimport.Clip) (time.Duration, error) {
	if clip == nil {
		return 0, nil
	}
	switch {
	case c.frame > 0:
		if c.frame > clip.Frames {
			return 0, usagef("-frame %d is past the last frame of %s, which has %d at -fps %d", c.frame, c.anim, clip.Frames, c.fps)
		}
		return clip.Time(c.frame), nil
	case c.tSet:
		// Compare in seconds before converting: a -t beyond the range of time.Duration would overflow the conversion, whose result Go leaves to the architecture.
		if c.t > clip.Length().Seconds() {
			return 0, usagef("-t %v is past the end of %s, which is %v long", c.t, c.anim, clip.Length())
		}
		return min(time.Duration(math.Round(c.t*float64(time.Second))), clip.Length()), nil
	}
	return 0, nil
}

// frameCamera returns the camera a frame posed at t renders through: the cutscene's once one of its camera clips has started (see anim.Clip.Camera), else the scene's current camera, which -camera may have chosen. track names the cutscene camera track, empty for the scene's camera.
func frameCamera(clip *animimport.Clip, t time.Duration, sess *renderanime.Session) (cam *scene3d.Camera, track string, ok bool) {
	if clip != nil {
		if cam, ok := clip.Camera(t); ok {
			return cam, clip.CameraTrack(t), true
		}
	}
	cam, ok = sess.Camera()
	return cam, "", ok
}

// finish ends a command that writes a document: it sets r.OK, then with -json writes doc, whose embedded result is r, to stdout, and without it writes the warnings and errors to stderr, one line each; r.Error goes to stderr either way. It returns errReported when any diagnostic is an error or r.Error is set.
func (a *app) finish(asJSON bool, doc any, r *result) error {
	return a.kitIO().Finish(asJSON, doc, r)
}

// noCameraDiag reports that the scene has no camera to render through.
func noCameraDiag(file string) diag.Diagnostic {
	return diag.Diagnostic{
		Severity: diag.Error, Code: diag.CodeNoCamera, Stage: diag.StageScene, File: file,
		Message: "the scene has no camera to render through",
		Fix:     "add an object with a camera and current: true",
	}
}

// emptyRenderDiag reports a frame, or the frames listed, in which nothing was drawn; st is the last such frame's stats.
func emptyRenderDiag(file string, frames []int, st renderlookdev.Stats) diag.Diagnostic {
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
func writePNGFile(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WritePNG(path, img)
}

// sceneBase is the scene or model file's name without its .yaml (or .yml) and .scene, .cad, .sculpt or .assembly extensions, or a model's .glb, .gltf, .obj or .stl, which names default outputs: pelican.scene.yaml gives pelican, bracket.cad.yaml bracket.
func sceneBase(path string) string {
	b := filepath.Base(path)
	if isStandaloneModelPath(b) {
		return strings.TrimSuffix(b, filepath.Ext(b))
	}
	for _, ext := range []string{".yaml", ".yml"} {
		if s, ok := strings.CutSuffix(b, ext); ok {
			b = s
			break
		}
	}
	for _, kind := range []string{".scene", ".cad", ".sculpt", ".assembly"} {
		if s, ok := strings.CutSuffix(b, kind); ok && s != "" {
			return s
		}
	}
	return b
}

// clearRGBA is render.ClearColor (0xRRGGBBAA) as the 8-bit pixel the renderer writes, which the GIF palette keeps exact.
func clearRGBA() color.RGBA {
	c := rendercore.ClearColor
	return color.RGBA{R: uint8(c >> 24), G: uint8(c >> 16), B: uint8(c >> 8), A: uint8(c)}
}

// renderOptions returns the render.Options the shared flags ask for.
func (c *common) renderOptions() rendercore.Options {
	return rendercore.Options{W: c.size.W, H: c.size.H, SS: c.ss, MSAA: c.msaa, FXAA: c.fxaaMode, ShadowRes: c.shadow, FogShadowSamples: c.fogShadowSamples, Device: c.sessionDevice()}
}

func sanitizeFilePart(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "camera"
	}
	return b.String()
}
