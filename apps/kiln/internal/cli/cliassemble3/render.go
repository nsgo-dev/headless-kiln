package cliassemble3

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
)

// renderCommand renders one still of a scene, optionally posed by a timeline cutscene.
var RenderCommand = &cliassemble2.Command{
	Name:    "render",
	OutExts: []string{".png", ".hdr", ".exr", ""},
	Args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model" + clicore.ModelArgExts + ">",
	Summary: "Render the scene, posed at -t or -frame when -anim is given, or a model file under studio lights, to one PNG, with -passes also its depth, normal and other AOV passes",
	Define:  defineRender,
}

func defineRender(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	c := clicore.AddCommon(fs, true, true)
	fs.Var(&c.Vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&c.Vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	fs.StringVar(&c.Vars.Variant, "variant", "", climesh.VariantUsage)
	o := climesh.AddOutputFlags(fs)
	fs.Lookup("seed").Usage = "path tracer deterministic random `seed` (positive), and the seed of a *.sculpt.yaml or *.assembly.yaml input's rand, randint and jitter calls; with the raster renderer, only the latter"
	var (
		out        string
		allCameras bool
	)
	fs.StringVar(&out, "o", "", "output PNG `file` (default out/<scene name>.png), or output directory when -all-cameras is set")
	fs.BoolVar(&allCameras, "all-cameras", false, "render every camera in the scene in one pass into directory -o (default out/<scene name>-cameras); excludes -camera and -view")
	return func(args []string) error {
		if err := c.Validate(fs); err != nil {
			return err
		}
		// -seed also seeds a sculpt or assembly input, so it is not only the path tracer's.
		o.SeedModel = len(args) == 1 && (clibakemaps.IsSculptFile(args[0]) || clicore.IsAssemblyFile(args[0])) && clicore.FlagSet(fs, "seed")
		if err := o.Validate(fs, c); err != nil {
			return err
		}
		if allCameras && c.Camera != "" {
			return clicore.Usagef("-all-cameras and -camera cannot be used together")
		}
		if allCameras && (o.View != "" || o.OrbitSet || o.CamPosSet) {
			return clicore.Usagef("-all-cameras cannot be used with -view, -orbit or -cam-pos")
		}
		if len(args) != 1 {
			return clicore.Usagef("render takes one scene file, got %d arguments", len(args))
		}
		if err := checkRenderOut(out, o.Format, allCameras); err != nil {
			return err
		}
		if scenefbx.IsScene2DFile(args[0]) {
			return render2D(a, fs, c, o, out, args[0])
		}
		if c.TSet && c.Anim == "" {
			return cliassemble2.NoAnimError(args[0])
		}
		scenePath := args[0]
		if o.SeedModel {
			c.Vars.Seed = clicore.SeedFlag{V: int64(o.Seed), InternalSet: true}
		}
		if err := clibakemaps.RequireModelVars(c.Vars, scenePath); err != nil {
			return err
		}
		if err := climesh.CheckVariantInput(c.Vars.Variant, scenePath); err != nil {
			return err
		}
		if out == "" {
			if allCameras {
				out = filepath.Join("out", clicore.SceneBase(scenePath)+"-cameras")
			} else {
				out = filepath.Join("out", clicore.SceneBase(scenePath)+renderpasses.FormatExt(o.Format))
			}
		}
		in, err := cliassemble2.LoadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		outW, outH := o.OutputSize(c)
		doc := climesh.RenderResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "render", BuildCache: in.BuildCache, Diagnostics: in.Ds},
			Scene:      scenePath, Variant: c.Vars.Variant, Anim: c.Anim, T: c.T,
			Width: outW, Height: outH, SS: c.Ss,
			Format: o.Format, Transparent: o.Transparent, ShadowCatcher: o.ShadowCatcher, Panorama: o.Panorama,
			MotionPath:   o.MotionPathIDs,
			Region:       o.RegionSlice(),
			DepthRange:   o.DepthRangeSlice(),
			Cavity:       o.Cavity,
			Freestyle:    o.Freestyle,
			OnionSkin:    o.OnionSkin,
			Wireframe:    o.Wireframe,
			LookdevBalls: o.LookdevBalls,
			ToneMap:      o.Tonemap,
			Look:         o.Look,
			Gamma:        o.Gamma,
			Stereo:       o.Stereo,
			Fast:         o.Fast,
			GOARCH:       runtime.GOARCH,
		}
		if o.ExposureSet {
			ev := o.ExposureEV
			doc.ExposureEV = &ev
		}
		if o.Shading != rendercore.ShadingLit {
			doc.Shading = o.Shading
		}
		if o.Renderer == climesh.RendererPathtrace {
			doc.AdaptiveError = o.Adaptive
			doc.Renderer, doc.SPP, doc.Bounces, doc.Seed, doc.ClampRadiance = climesh.RendererPathtrace, o.Spp, o.TracedBounces(in.Sc.Built), o.Seed, o.ClampRadiance
			doc.Caustics, doc.TransmissiveShadows = o.Caustics, o.TransmissiveShadows
			doc.SubsurfaceWalk, doc.SubsurfaceAnisotropy = o.SubsurfaceWalk, o.SubsurfaceAnisotropy
		}
		if o.MotionBlur > 1 {
			doc.MotionBlur, doc.Shutter = o.MotionBlur, o.Shutter
		}
		if diag.HasErrors(in.Ds) {
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}
		if o.Transparent && (len(in.Sc.Built.FogVolumes) > 0 || len(in.Sc.Built.SmokeDomains) > 0) {
			return clicore.Usagef("-transparent cannot be used with a scene that has local fog volumes or smoke domains")
		}
		if o.FrameObject != "" && in.Sc.Built.Objects[o.FrameObject] == nil {
			return clicore.Usagef("-frame-object: unknown object id %q", o.FrameObject)
		}
		if err := o.CheckHoldout(in.Sc.Built); err != nil {
			return err
		}
		if err := climesh.CheckDOFFocus(in.Sc.Built, o.Dof); err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(in.Sc.Built, o.IsolateIDs, o.HideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreVis()
		restoreLight, err := o.ApplyLightingOverrides(in.Sc.Built)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreLight()
		blank := clicore.BlankRenders{Lit: o.WantsBeauty() && clicore.LitShading(o.Shading)}
		if blank.Lit {
			doc.Diagnostics = append(doc.Diagnostics, clicore.NoLightsDiags(in.Sc, o.Shading, o.LightingActive())...)
			diag.Sort(doc.Diagnostics)
		}
		if o.Renderer == climesh.RendererPathtrace {
			doc.Diagnostics = append(doc.Diagnostics, scenetemple.PathtraceDiagnostics(in.Sc, allCameras || in.Clip != nil)...)
			diag.Sort(doc.Diagnostics)
		}
		tracks, err := climesh.PrepareMotionPaths(in.Sc, in.Clip, o.MotionPathIDs)
		if err != nil {
			return err
		}
		t, err := c.PoseTime(in.Clip)
		if err != nil {
			return err
		}
		doc.Frame, doc.T = c.Frame, t.Seconds()
		setStage := func() error {
			return o.SetStage(in.Sc, in.Clip, []time.Duration{t}, clispatial.IsModelFile(scenePath))
		}
		var sess *renderanime.Session
		if o.Renderer == climesh.RendererPathtrace || o.Fast {
			if err := setStage(); err != nil {
				return err
			}
		}
		if o.Renderer != climesh.RendererPathtrace && !o.Fast {
			if o.Probes == "auto" {
				// Bake unbaked probes at the authored pose, before posing the timeline.
				var pOpts scenelighting.ProbeBakeOptions
				if a.ProbeBakeOpts != nil {
					pOpts = *a.ProbeBakeOpts
				}
				doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(in.Sc, pOpts)...)
				diag.Sort(doc.Diagnostics)
			}
			// Posing the timeline comes after baking the probes.
			if err := setStage(); err != nil {
				return err
			}
			o.FitDepthRange(in.Sc, in.Clip, c, []time.Duration{t}, allCameras)
			sess, err = renderanime.NewSession(in.Sc.Built, climesh.WithParticles(o.SessionOptions(c), in.Clip))
			if err != nil {
				return err
			}
			c.PinDevice(sess.DeviceInfo())
			doc.MSAA = sess.Options().MSAA
			doc.FXAA = sess.Options().FXAA == rendercore.FXAAOn
			doc.FogShadowSamples = sess.Options().FogShadowSamples
		} else if o.Fast {
			doc.MSAA = 1
			c.PinDevice(c.CpuDevice(clicore.ReasonFast))
		} else {
			hw, info, openErr := rendercore.OpenPathTracer(c.SessionDevice())
			if openErr != nil {
				return openErr
			}
			c.PathDevice, c.Tracer = hw, new(rendercore.Tracer)
			if hw != nil {
				defer hw.Close()
			}
			defer c.Tracer.Close()
			c.PinDevice(info)
			c.HostClock = a.HostClock()
			c.DeviceChanged = func(info rendercore.DeviceInfo) {
				doc.DeviceDoc = clicore.DeviceDocOf(info)
				doc.DenoiseDevice = c.DenoiseDevice
				a.WarnDevice(info)
			}
			closeDenoiser, err := climesh.OpenDenoiser(c, o.Denoises())
			if err != nil {
				return err
			}
			defer closeDenoiser()
		}
		o.FitDepthRange(in.Sc, in.Clip, c, []time.Duration{t}, allCameras)
		doc.DepthRange = o.DepthRangeSlice()
		doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		doc.DenoiseDevice = c.DenoiseDevice
		a.WarnDevice(*c.Pinned)
		warnedFOV := false
		var (
			sf   *climesh.SampledFrame
			ferr error
		)
		if allCameras {
			if len(in.Sc.Built.Cameras) == 0 {
				doc.Diagnostics = append(doc.Diagnostics, climesh.NoCameraDiag(scenePath))
				if sess != nil {
					if err := sess.Close(); err != nil {
						return err
					}
				}
				return a.Finish(c.Json, &doc, &doc.JSONResult)
			}
			if err := os.MkdirAll(out, 0o755); err != nil {
				if sess != nil {
					_ = sess.Close()
				}
				return err
			}
			if o.WantsIDMap() {
				doc.IDMap = renderpasses.ObjectIDMap(in.Sc.Built)
			}
			if o.WantsMaterialIDMap() {
				doc.MaterialIDMap = renderpasses.MaterialIDMap(in.Sc.Built)
			}
			if o.WantsCryptomatteManifest() {
				doc.CryptomatteManifest = renderpasses.CryptomatteManifest(in.Sc.Built)
			}
			auxList := o.AuxPasses()
			var fps int
			var loop bool
			if in.Clip != nil {
				fps, loop = in.Clip.FPS, in.Clip.Loop
			}
			for idx, scCam := range in.Sc.Built.Cameras {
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
				restoreCam := scenecore4.SetActiveCameraPtr(in.Sc.Built, scCam)
				var sf *climesh.SampledFrame
				var ferr error
				if o.WantsBeauty() {
					// Every camera renders its sub-frames on the main scene: replicas would need the same active camera.
					sf, ferr = climesh.RenderSampledFrame(in.Sc, in.Clip, sess, nil, c, o, t, &warnedFOV)
				} else {
					sf = &climesh.SampledFrame{}
					if in.Clip != nil {
						in.Clip.Pose(t)
					}
					var ok bool
					sf.Cam, sf.Track, ok = climesh.ResolveCamera(in.Sc, in.Clip, sess, t, float32(c.Size.W)/float32(c.Size.H), o)
					sf.NoCam = !ok
				}
				if len(sf.Extra) > 0 {
					doc.Diagnostics = append(doc.Diagnostics, sf.Extra...)
				}
				if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
					restoreCam()
					if sess != nil {
						_ = sess.Close()
					}
					return ferr
				}
				if errors.Is(ferr, rendercore.ErrEmptyRender) {
					doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, nil, sf.Stats))
				} else {
					blank.Add(0, camName, sf.Preview)
				}
				var auxImgs map[string]*image.RGBA
				var auxChans map[string][]renderpasses.PassChannel
				if len(auxList) > 0 {
					if in.Clip != nil {
						in.Clip.Pose(t)
					}
					var perr error
					auxImgs, auxChans, perr = climesh.RenderAuxPasses(in.Sc, in.Clip, t, sess, sf, auxList, c, o)
					if perr != nil {
						restoreCam()
						if sess != nil {
							_ = sess.Close()
						}
						return perr
					}
				}
				restoreCam()

				camOut := filepath.Join(out, clicore.SanitizeFilePart(camName)+renderpasses.FormatExt(o.Format))
				doc.SPP = max(doc.SPP, sf.Stats.SPP)
				doc.SamplesTraced += sf.Stats.SamplesTraced
				doc.GPUReadbacks += sf.Stats.GPUReadbacks
				doc.GPULightSamples += sf.Stats.GPULightSamples
				cr := climesh.CameraRenderResult{GPUReadbacks: sf.Stats.GPUReadbacks, GPULightSamples: sf.Stats.GPULightSamples, SamplesTraced: sf.Stats.SamplesTraced, Camera: camName, File: camOut, TexelDensity: sf.Stats.TexelDensity, Overdraw: sf.Stats.Overdraw, MS: sf.Stats.Elapsed.Milliseconds()}
				if len(o.Passes) > 0 {
					cr.Passes = make(map[string]string, len(o.Passes))
				}
				if o.Format == rendercore.FormatEXR && len(o.Passes) > 0 {
					pixHash, werr := climesh.WriteMultiLayerEXR(camOut, o, sf, auxImgs, auxChans)
					if werr != nil {
						if sess != nil {
							_ = sess.Close()
						}
						return werr
					}
					cr.PixelSHA256 = pixHash
					for _, p := range o.Passes {
						cr.Passes[p] = camOut
					}
					if !c.Json {
						fmt.Fprintln(a.Stdout, camOut)
					}
				} else {
					if o.WantsBeauty() {
						if in.Clip != nil && o.OverlaysNeedPose() {
							in.Clip.Pose(t)
						}
						climesh.ApplyPostOverlays(sf, in.Sc, c, o, tracks, fps, loop, climesh.PoseFrameIndex(c, in.Clip, t), scenePath, t.Seconds())
						pixHash, werr := climesh.WriteSampledOutput(camOut, o.Format, sf)
						if werr != nil {
							if sess != nil {
								_ = sess.Close()
							}
							return werr
						}
						cr.PixelSHA256 = pixHash
						if len(o.Passes) > 0 {
							cr.Passes[renderpasses.PassBeauty] = camOut
						}
						if !c.Json {
							fmt.Fprintln(a.Stdout, camOut)
						}
					}
					for _, p := range auxList {
						pPath := climesh.PassOutputPath(camOut, p)
						if werr := climesh.WritePNGFile(pPath, auxImgs[p]); werr != nil {
							if sess != nil {
								_ = sess.Close()
							}
							return werr
						}
						cr.Passes[p] = pPath
						if !c.Json {
							fmt.Fprintln(a.Stdout, pPath)
						}
					}
				}
				if o.LightGroups {
					if in.Clip != nil {
						in.Clip.Pose(t)
					}
					lgs, lerr := climesh.WriteLightGroupPasses(camOut, in.Sc, sf.Cam, c, o)
					if lerr != nil {
						if sess != nil {
							_ = sess.Close()
						}
						return lerr
					}
					cr.LightGroups = lgs
					if !c.Json {
						for _, lg := range lgs {
							fmt.Fprintln(a.Stdout, lg.Path)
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
			doc.Diagnostics = append(doc.Diagnostics, blank.Diags(scenePath)...)
			diag.Sort(doc.Diagnostics)
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}

		if o.WantsBeauty() {
			pool := climesh.NewSubframePool(replicaBuilder(scenePath, c, o, in.Sc, climesh.SceneOverrides(o)))
			sf, ferr = climesh.RenderSampledFrame(in.Sc, in.Clip, sess, pool, c, o, t, &warnedFOV)
			if err := pool.Close(); err != nil && ferr == nil {
				ferr = err
			}
		} else {
			sf = &climesh.SampledFrame{}
			if in.Clip != nil {
				in.Clip.Pose(t)
			}
			var ok bool
			sf.Cam, sf.Track, ok = climesh.ResolveCamera(in.Sc, in.Clip, sess, t, float32(c.Size.W)/float32(c.Size.H), o)
			sf.NoCam = !ok
		}
		doc.SPP = max(doc.SPP, sf.Stats.SPP)
		doc.SamplesTraced = sf.Stats.SamplesTraced
		doc.GPUReadbacks, doc.GPULightSamples = sf.Stats.GPUReadbacks, sf.Stats.GPULightSamples
		doc.TexelDensity, doc.Overdraw = sf.Stats.TexelDensity, sf.Stats.Overdraw
		doc.CameraTrack = sf.Track
		if sf.DofDropped != "" {
			sf.Extra = append(sf.Extra, climesh.DofDroppedDiag(in.Sc, sf.DofDropped, nil))
		}
		sf.Extra = append(sf.Extra, o.SamplesToSpare(scenePath)...)
		if len(sf.Extra) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, sf.Extra...)
			diag.Sort(doc.Diagnostics)
		}
		if sf.NoCam {
			doc.Diagnostics = append(doc.Diagnostics, climesh.NoCameraDiag(scenePath))
			if sess != nil {
				if err := sess.Close(); err != nil {
					return err
				}
			}
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}
		if diag.HasErrors(sf.Extra) {
			if sess != nil {
				_ = sess.Close()
			}
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			if sess != nil {
				_ = sess.Close()
			}
			return ferr
		}
		if errors.Is(ferr, rendercore.ErrEmptyRender) {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, nil, sf.Stats))
		} else {
			blank.Add(0, "", sf.Preview)
			doc.Diagnostics = append(doc.Diagnostics, blank.Diags(scenePath)...)
		}
		// Apply animation onion-skinning before closing sess so neighbor frames render through the same session.
		if o.WantsBeauty() && o.OnionSkin > 0 && in.Clip != nil {
			if err := climesh.ApplyOnionSkin(sf, in.Sc, in.Clip, sess, c, o, climesh.PoseFrameIndex(c, in.Clip, t), t, &warnedFOV); err != nil {
				if sess != nil {
					_ = sess.Close()
				}
				return err
			}
		}
		// Render any auxiliary AOV passes on the same session before closing it.
		auxList := o.AuxPasses()
		var auxImgs map[string]*image.RGBA
		var auxChans map[string][]renderpasses.PassChannel
		if len(auxList) > 0 {
			if in.Clip != nil {
				in.Clip.Pose(t)
			}
			var perr error
			auxImgs, auxChans, perr = climesh.RenderAuxPasses(in.Sc, in.Clip, t, sess, sf, auxList, c, o)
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
		if o.WantsIDMap() {
			doc.IDMap = renderpasses.ObjectIDMap(in.Sc.Built)
		}
		if o.WantsMaterialIDMap() {
			doc.MaterialIDMap = renderpasses.MaterialIDMap(in.Sc.Built)
		}
		if o.WantsCryptomatteManifest() {
			doc.CryptomatteManifest = renderpasses.CryptomatteManifest(in.Sc.Built)
		}
		if len(o.Passes) > 0 {
			doc.Passes = make(map[string]string, len(o.Passes))
		}
		if o.Format == rendercore.FormatEXR && len(o.Passes) > 0 {
			pixHash, err := climesh.WriteMultiLayerEXR(out, o, sf, auxImgs, auxChans)
			if err != nil {
				return err
			}
			doc.File, doc.PixelSHA256, doc.MS, doc.Render = out, pixHash, sf.Stats.Elapsed.Milliseconds(), climesh.StatsOf(sf.Stats)
			for _, p := range o.Passes {
				doc.Passes[p] = out
			}
			if !c.Json {
				fmt.Fprintln(a.Stdout, out)
			}
		} else {
			if o.WantsBeauty() {
				if in.Clip != nil && o.OverlaysNeedPose() {
					in.Clip.Pose(t)
				}
				var fps int
				var loop bool
				if in.Clip != nil {
					fps, loop = in.Clip.FPS, in.Clip.Loop
				}
				climesh.ApplyPostOverlays(sf, in.Sc, c, o, tracks, fps, loop, climesh.PoseFrameIndex(c, in.Clip, t), scenePath, t.Seconds())
				pixHash, err := climesh.WriteSampledOutput(out, o.Format, sf)
				if err != nil {
					return err
				}
				doc.File, doc.PixelSHA256, doc.MS, doc.Render = out, pixHash, sf.Stats.Elapsed.Milliseconds(), climesh.StatsOf(sf.Stats)
				if len(o.Passes) > 0 {
					doc.Passes[renderpasses.PassBeauty] = out
				}
				if !c.Json {
					fmt.Fprintln(a.Stdout, out)
				}
			}
			for _, p := range auxList {
				pPath := climesh.PassOutputPath(out, p)
				if err := climesh.WritePNGFile(pPath, auxImgs[p]); err != nil {
					return err
				}
				doc.Passes[p] = pPath
				if !c.Json {
					fmt.Fprintln(a.Stdout, pPath)
				}
			}
		}
		if o.LightGroups {
			if in.Clip != nil {
				in.Clip.Pose(t)
			}
			lgs, lerr := climesh.WriteLightGroupPasses(out, in.Sc, sf.Cam, c, o)
			if lerr != nil {
				return lerr
			}
			doc.LightGroups = lgs
			if !c.Json {
				for _, lg := range lgs {
					fmt.Fprintln(a.Stdout, lg.Path)
				}
			}
		}
		return a.Finish(c.Json, &doc, &doc.JSONResult)
	}
}

// checkRenderOut is a usage error when out is not named after what render writes there: a folder with -all-cameras, and otherwise an image of -format.
func checkRenderOut(out, format string, allCameras bool) error {
	if out == "" {
		return nil
	}
	if allCameras {
		return clikit.CheckFolderFlag("o", out)
	}
	want, got := renderpasses.FormatExt(format), strings.ToLower(filepath.Ext(out))
	switch {
	case got == want:
		return nil
	case slices.Contains([]string{".png", ".hdr", ".exr"}, got):
		return clicore.Usagef("-o %q must end with %s, as -format %s writes; pass -format %s for a %s", out, want, format, got[1:], got)
	}
	return clicore.Usagef("-o %q must end with %s", out, want)
}
