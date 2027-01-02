package cliassemble3

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo/core"
)

// turntableCommand orbits a perspective camera 360 degrees around a scene or target object, writing numbered frames, a contact sheet, manifest.json and optional GIF/MP4 without requiring a cutscene.
var TurntableCommand = &cliassemble2.Command{
	Name:    "turntable",
	Args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | model" + clicore.ModelArgExts + ">",
	Summary: "Orbit a camera 360 degrees around the scene (or -target) to numbered frames, sheet, GIF or MP4",
	Define:  defineTurntable,
}

type TurntableResult struct {
	clicore.JSONResult
	Dir    string `json:"dir"`
	Target string `json:"target,omitempty"`
	// Variant is the KHR_materials_variants variant the model was drawn with.
	Variant string `json:"variant,omitempty"`
	// Lights is how the lights moved: world, fixed while the camera orbits, or camera, turning with it.
	Lights   string              `json:"lights"`
	Manifest *mediacore.Manifest `json:"manifest,omitempty"`
}

func defineTurntable(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	assetRoot := fs.String("asset-root", "", clicore.AssetRootUsage)
	sz := clicore.Size{W: 480, H: 270}
	params := clicore.DefineParam(fs)
	noCache := fs.Bool("no-cache", false, clicore.NoCacheUsage)
	variant := fs.String("variant", "", climesh.VariantUsage)
	var (
		out              string
		frameCount       int
		fps              int
		elevation        float64
		fov              float64
		fit              string
		margin           float64
		target           string
		sheet            bool
		gif              bool
		mp4              bool
		ss               int
		msaa             int
		fxaa             string
		fogShadowSamples int
		shadow           int
		shading          string
		wireframe        bool
		wireframeColor   string
		transparent      bool
		format           string
		probes           string
		isolateStr       string
		hideStr          string
		studio           bool
		studioPreset     string
		lightsMode       string
		asJSON           bool
		device           string
		dofIn            climesh.DofFlags
	)
	fs.Var(&sz, "size", "output size `N|WxH`")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", clicore.MaxSS))
	fs.IntVar(&msaa, "msaa", 0, "multisample count `N`, 1 or 4 (0 is 4 for a model file and follows a scene)")
	fs.StringVar(&fxaa, "fxaa", "auto", "FXAA post-process `mode`: auto, on or off")
	fs.IntVar(&fogShadowSamples, "fog-shadow-samples", 4, fmt.Sprintf("directional shadow samples `N` per local fog volume ray (0-%d)", render3d.MaxFogVolumeShadowSamples))
	fs.IntVar(&shadow, "shadow-res", 0, "directional and spot shadow-map resolution in `texels` (0 is 512)")
	fs.StringVar(&out, "o", "", "output `dir` (default out/<scene name>-turntable)")
	fs.IntVar(&frameCount, "frames", 24, "number of evenly spaced 360-degree orbit frames `N` (2-360)")
	fs.IntVar(&fps, "fps", animcore.DefaultFPS, fmt.Sprintf("playback frames per second `N` for GIF/MP4 (1-%d)", animcore.MaxFPS))
	fs.Float64Var(&elevation, "elevation", 20, "camera elevation angle in `degrees` (-85 to 85)")
	fs.Float64Var(&fov, "fov", 40, "camera vertical field of view in `degrees` (10 to 120); the camera moves to keep the framing, so it changes only the perspective")
	fs.StringVar(&fit, "fit", "model", "what the framing keeps in view at every angle: `model`, the model itself, centred in the frame, box, the corners of its bounding box around the middle of the box, or sphere, the bounding sphere, which leaves a tall, flat or long model smaller")
	fs.Float64Var(&margin, "margin", scenecore4.TurntableMargin, "camera distance as a multiple `M` of the distance at which -fit just fits (0.5 to 4): 1 touches the frame edges, below 1 crops")
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to orbit instead of the scene's subject: every visible object except planes, such as a floor, ground, wall or backdrop, unless the scene holds nothing else")
	fs.BoolVar(&sheet, "sheet", true, "write contact.png with every turntable frame labelled by number")
	fs.BoolVar(&gif, "gif", false, "also write a seamlessly looping anim.gif")
	fs.BoolVar(&mp4, "mp4", false, "also write anim.mp4 with ffmpeg, which must be on PATH")
	fs.StringVar(&shading, "shading", rendercore.ShadingLit, "shading `mode`: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao, weights, texel-density or overdraw")
	fs.BoolVar(&wireframe, "wireframe", false, "overlay depth-tested 1 px triangle edges on each frame")
	fs.StringVar(&wireframeColor, "wireframe-color", "", "hex `#rrggbb` colour for -wireframe edges (default #141820; needs -wireframe)")
	fs.BoolVar(&transparent, "transparent", false, "write background as alpha 0 in RGBA PNG (excludes -gif and -mp4)")
	fs.StringVar(&format, "format", rendercore.FormatPNG, "output image `format`: png, png16, hdr or exr")
	fs.StringVar(&probes, "probes", "auto", "unbaked reflectionProbe and lightProbeGrid `mode`: auto or off")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.BoolVar(&studio, "studio", false, "override scene lighting with a calibrated 3-point studio lookdev rig")
	fs.StringVar(&studioPreset, "studio-preset", "", "studio lighting `preset`: 3-point, rembrandt, rim, product, outdoor, dramatic or flat (implies -studio)")
	o := climesh.AddTurnFlags(fs)
	fs.StringVar(&lightsMode, "lights", "auto", "`mode` of the lights while the camera orbits: world keeps them fixed, camera turns them with the camera so every side is lit as the first frame lights the front, auto is camera when the orbited objects have a skinned or toon-shaded part, or for a model file path-traced in the studio, which then turns under lamps, softboxes and a camera that stand still, and world otherwise")
	dofIn.Define(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	clicore.AddDeviceFlag(fs, &device)
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("turntable takes one scene file, got %d arguments", len(args))
		}
		device, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		dof, err := dofIn.Parse(set)
		if err != nil {
			return err
		}
		if ss < 1 || ss > clicore.MaxSS {
			return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, ss)
		}
		if msaa != 0 && msaa != 1 && msaa != 4 {
			return clicore.Usagef("-msaa must be 0, 1 or 4, got %d", msaa)
		}
		if sz.W*ss > clicore.MaxEdge || sz.H*ss > clicore.MaxEdge {
			return clicore.Usagef("-size %s with -ss %d renders at %dx%d, larger than %dx%d", sz.String(), ss, sz.W*ss, sz.H*ss, clicore.MaxEdge, clicore.MaxEdge)
		}
		var fxaaMode rendercore.FXAAMode
		switch strings.ToLower(strings.TrimSpace(fxaa)) {
		case "auto":
			fxaaMode = rendercore.FXAAAuto
		case "on":
			fxaaMode = rendercore.FXAAOn
		case "off":
			fxaaMode = rendercore.FXAAOff
		default:
			return clicore.Usagef("-fxaa must be auto, on or off, got %q", fxaa)
		}
		if fogShadowSamples < 0 || fogShadowSamples > render3d.MaxFogVolumeShadowSamples {
			return clicore.Usagef("-fog-shadow-samples must be between 0 and %d, got %d", render3d.MaxFogVolumeShadowSamples, fogShadowSamples)
		}
		if !rendercore.ValidShadowRes(shadow) {
			return clicore.Usagef("-shadow-res must be a power of two from %d to %d, got %d", render3d.MinShadowResolution, render3d.MaxShadowResolution, shadow)
		}
		if frameCount < 2 || frameCount > 360 {
			return clicore.Usagef("-frames must be between 2 and 360, got %d", frameCount)
		}
		if fps < 1 || fps > animcore.MaxFPS {
			return clicore.Usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, fps)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < -85 || elevation > 85 {
			return clicore.Usagef("-elevation must be between -85 and 85 degrees, got %v", elevation)
		}
		if math.IsNaN(fov) || math.IsInf(fov, 0) || fov < 10 || fov > 120 {
			return clicore.Usagef("-fov must be between 10 and 120 degrees, got %v", fov)
		}
		fit = strings.ToLower(strings.TrimSpace(fit))
		if fit != "model" && fit != "sphere" && fit != "box" {
			return clicore.Usagef("-fit must be model, box or sphere, got %q", fit)
		}
		if math.IsNaN(margin) || margin < 0.5 || margin > 4 {
			return clicore.Usagef("-margin must be between 0.5 and 4, got %v", margin)
		}
		format = strings.ToLower(strings.TrimSpace(format))
		if err := renderpasses.ValidateFormat(format); err != nil {
			return clicore.Usagef("-%s", err.Error())
		}
		if transparent && format == rendercore.FormatHDR {
			return clicore.Usagef("-transparent cannot be used with -format hdr")
		}
		if transparent && (gif || mp4) {
			return clicore.Usagef("-transparent cannot be used with -gif or -mp4")
		}
		if mp4 && rendercore.IsLinearFormat(format) {
			return clicore.Usagef("-mp4 requires PNG frames (-format png or png16), got -format %s", format)
		}
		shading = strings.ToLower(strings.TrimSpace(shading))
		if _, err := rendercore.ParseShading(shading); err != nil {
			return clicore.Usagef("-shading must be lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao, weights, texel-density or overdraw, got %q", shading)
		}
		o.Format, o.Shading, o.Transparent, o.Dof = format, shading, transparent, dof
		c := &clicore.Common{Size: sz, Ss: ss, Msaa: msaa, FxaaMode: fxaaMode, FogShadowSamples: fogShadowSamples, Shadow: shadow, Device: device, Json: asJSON}
		if err := o.ValidateTurn(set, c); err != nil {
			return err
		}
		pathtrace := o.Renderer == climesh.RendererPathtrace
		if pathtrace && wireframe {
			return clicore.Usagef("-wireframe does not apply to -renderer pathtrace")
		}
		lightsMode = strings.ToLower(strings.TrimSpace(lightsMode))
		if lightsMode != "auto" && lightsMode != "world" && lightsMode != "camera" {
			return clicore.Usagef("-lights must be auto, world or camera, got %q", lightsMode)
		}
		probes = strings.ToLower(strings.TrimSpace(probes))
		if probes != "auto" && probes != "off" {
			return clicore.Usagef("-probes must be auto or off, got %q", probes)
		}
		wireCol := renderlookdev.DefaultWireframeColor
		if !wireframe && strings.TrimSpace(wireframeColor) != "" {
			return clicore.Usagef("-wireframe-color needs -wireframe")
		}
		if wireframe && rendercore.IsLinearFormat(format) {
			return clicore.Usagef("-wireframe cannot be used with linear HDR -format %s", format)
		}
		if strings.TrimSpace(wireframeColor) != "" {
			var err error
			if wireCol, err = climesh.ParseHexColor(wireframeColor); err != nil {
				return err
			}
		}

		if studioPreset != "" {
			if studioPreset, err = scenecore6.ParseStudioPreset(studioPreset); err != nil {
				return clicore.Usagef("%v", err)
			}
			studio = true
		}

		scenePath := args[0]
		if err := clibakemaps.RequireModelVars(clicore.ModelVars{Params: *params}, scenePath); err != nil {
			return err
		}
		if err := climesh.CheckVariantInput(*variant, scenePath); err != nil {
			return err
		}
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(scenePath)+"-turntable")
		}
		var (
			sc  *sceneclothedit1.Scene
			ds  []diag.Diagnostic
			use climesh.BuildCacheUse
		)
		if clispatial.IsModelFile(scenePath) {
			if *assetRoot != "" {
				return clicore.Usagef("-asset-root requires a 3D scene")
			}
			// The orbit frames the model itself, so the staged camera's aspect does not matter.
			if sc, ds, use, err = cliassemble2.LoadModelScene(scenePath, "", 1, clicore.ModelVars{Params: *params, NoCache: *noCache, Variant: *variant}); err != nil {
				return err
			}
		} else {
			sc, ds, err = climesh.LoadProjectScene(scenePath, "", *assetRoot)
			if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
				return err
			}
			if err != nil && !diag.HasErrors(ds) {
				return err
			}
		}
		doc := TurntableResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "turntable", BuildCache: use, Diagnostics: ds},
			Dir:        out,
			Target:     target,
			Variant:    *variant,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		if err := climesh.CheckDOFFocus(sc.Built, dof); err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(sc.Built, isoIDs, hideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreVis()
		if studio {
			defer scenecore7.ApplyStudioLightingWith(sc.Built, scenecore3.StudioOptions{Preset: studioPreset, Softbox: true})()
		} else {
			defer scenecore8.PreviewDefaultStudio(sc.Built)()
		}
		blank := clicore.BlankRenders{Lit: clicore.LitShading(shading)}
		doc.Diagnostics = append(doc.Diagnostics, clicore.NoLightsDiags(sc, shading, studio)...)
		if transparent && (len(sc.Built.FogVolumes) > 0 || len(sc.Built.SmokeDomains) > 0) {
			return clicore.Usagef("-transparent cannot be used with a scene that has local fog volumes or smoke domains")
		}
		bounds, ok, err := scenescatter.SubjectBounds(sc.Built, target)
		if err != nil {
			return clicore.Usagef("-target: %v", err)
		}
		if !ok {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, nil, renderlookdev.Stats{}))
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		// The room of softboxes does not turn with the lights, so what is traced in it turns itself.
		turns := pathtrace && clispatial.IsModelFile(scenePath) && scenecore7.StudioRoom(sc.Built) != nil
		if lightsMode == "auto" {
			lightsMode = "world"
			if turns || scenecore5.HasCharacterParts(sc.Built, target) {
				lightsMode = "camera"
			}
		}
		doc.Lights = lightsMode
		turnLights, turnModel := func(float32) {}, func(float32) {}
		if turns = turns && lightsMode == "camera"; turns {
			var restoreModel func()
			turnModel, restoreModel = scenecore2.TurnModel(sc.Built, bounds.Center())
			defer restoreModel()
		} else if lightsMode == "camera" {
			var restoreLights func()
			turnLights, restoreLights = scenecore2.OrbitLights(sc.Built, bounds.Center())
			defer restoreLights()
		}
		if pathtrace {
			doc.Diagnostics = append(doc.Diagnostics, scenetemple.PathtraceDiagnostics(sc, true)...)
			diag.Sort(doc.Diagnostics)
		} else if probes == "auto" {
			var pOpts scenelighting.ProbeBakeOptions
			if a.ProbeBakeOpts != nil {
				pOpts = *a.ProbeBakeOpts
			}
			doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(sc, pOpts)...)
			diag.Sort(doc.Diagnostics)
		}
		if err := o.SetStage(sc, nil, nil, clispatial.IsModelFile(scenePath)); err != nil {
			return err
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}

		isLinear := rendercore.IsLinearFormat(format)
		floor := o.Floor()
		var glassBackdrop core.Color
		if floor != nil {
			glassBackdrop = floor.Paper
		}
		opts := rendercore.Options{
			W:                sz.W,
			H:                sz.H,
			SS:               ss,
			MSAA:             msaa,
			FXAA:             fxaaMode,
			ShadowRes:        shadow,
			FogShadowSamples: fogShadowSamples,
			Shading:          shading,
			Transparent:      transparent || floor != nil,
			GlassBackdrop:    glassBackdrop,
			Format:           format,
			Device:           device,
			DOF:              dof,
		}
		m := mediacore.NewManifest()
		m.Scene, m.SceneSHA256 = scenePath, mediacore.SHA256(sc.Data)
		m.FPS, m.Frames, m.Loop, m.Length = fps, frameCount, true, float64(frameCount)/float64(fps)
		m.Width, m.Height, m.SS = sz.W, sz.H, ss
		m.Format, m.Transparent, m.Wireframe = format, transparent, wireframe
		setDevice := func(info rendercore.DeviceInfo) {
			m.SetDevice(info.Device, info.Backend, info.Adapter, info.Fallback)
			a.WarnDevice(info)
		}
		var sess *renderanime.Session
		if pathtrace {
			m.Renderer, m.SPP, m.Bounces, m.Seed = climesh.RendererPathtrace, o.Spp, o.TracedBounces(sc.Built), o.Seed
			hw, info, err := rendercore.OpenPathTracer(c.SessionDevice())
			if err != nil {
				return err
			}
			c.PathDevice, c.Tracer, c.DeviceChanged, c.HostClock = hw, new(rendercore.Tracer), setDevice, a.HostClock()
			if hw != nil {
				defer hw.Close()
			}
			defer c.Tracer.Close()
			c.PinDevice(info)
			closeDenoiser, err := climesh.OpenDenoiser(c, o.Denoises())
			if err != nil {
				return err
			}
			defer closeDenoiser()
			m.DenoiseDevice = c.DenoiseDevice
			setDevice(info)
		} else {
			if sess, err = renderanime.NewSession(sc.Built, opts); err != nil {
				return err
			}
			// Close is idempotent: this covers the early returns, and the explicit Close after the loop reports its error.
			defer sess.Close()
			m.MSAA = sess.Options().MSAA
			m.FXAA = sess.Options().FXAA == rendercore.FXAAOn
			m.FogShadowSamples = sess.Options().FogShadowSamples
			setDevice(sess.DeviceInfo())
		}
		if shading != rendercore.ShadingLit {
			m.Shading = shading
		}

		aspect := float32(sz.W) / float32(sz.H)
		elevRad := math3d.DegToRad(float32(elevation))
		var first *scene3d.Camera
		if fit == "model" {
			first = scenecore8.FittedTurnCamera(sc.Built, target, bounds, elevRad, float32(fov), aspect, float32(margin))
		} else {
			first = scenecore6.TurntableCameraAt(bounds, 0, elevRad, float32(fov), aspect, scenecore6.TurntableDistance(bounds, elevRad, float32(fov), aspect, float32(margin), fit == "box", frameCount))
		}
		ext := renderpasses.FormatExt(format)
		keep := gif || sheet
		var cast *renderlookdev.GroundShadow
		var imgs []*image.RGBA
		var frameNums []int
		var empty []int
		var emptyStats renderlookdev.Stats

		progress := clikit.NewProgress(a.Stderr, "turntable", frameCount, asJSON)
		for i := range frameCount {
			n := i + 1
			frameNums = append(frameNums, n)
			angle := float32(2*math.Pi*float64(i)) / float32(frameCount)
			cam := first
			if turns {
				turnModel(-angle)
			} else {
				cam = scenecore8.TurnCamera(first, bounds.Center(), angle)
				turnLights(angle)
			}
			sf := &climesh.SampledFrame{Cam: cam}
			var ferr error
			if pathtrace {
				sf, ferr = o.TraceFrame(sc, c, cam)
				m.SPP = max(m.SPP, sf.Stats.SPP)
			} else if isLinear {
				sf.Linear, sf.Preview, sf.Stats, ferr = sess.FrameLinear(cam)
			} else {
				sf.Img, sf.Preview, sf.Stats, ferr = sess.FrameImage(cam)
			}
			switch {
			case errors.Is(ferr, rendercore.ErrEmptyRender):
				empty, emptyStats = append(empty, n), sf.Stats
			case ferr != nil:
				return fmt.Errorf("frame %d: %w", n, ferr)
			default:
				blank.Add(n, "", sf.Preview)
			}
			if floor != nil {
				// The shadow turns with the lights or the model.
				if cast == nil || lightsMode == "camera" {
					cast = floor.Shadow(sc.Built, sz.W, sz.H)
				}
				sf.OwnPixels()
				floor.Draw(sf, sc.Built, cast, sz.W, sz.H, image.Rectangle{})
			}
			if wireframe && !isLinear {
				sf.Img, sf.Preview = climesh.ApplyWireframeOverlay(sf.Img, sf.Preview, sc, cam, sz.W, sz.H, image.Rectangle{}, wireCol)
			}
			name := strings.TrimSuffix(mediaexr.FrameName(n), ".png") + ext
			pixHash, werr := climesh.WriteSampledOutput(filepath.Join(out, name), format, sf)
			if werr != nil {
				return werr
			}
			ms := sf.Stats.Elapsed.Milliseconds()
			m.Rendered = append(m.Rendered, mediacore.ManifestFrame{
				Frame:       n,
				T:           float64(i) / float64(fps),
				File:        name,
				PixelSHA256: pixHash,
				MS:          ms,

				GPUReadbacks:    sf.Stats.GPUReadbacks,
				GPULightSamples: sf.Stats.GPULightSamples,
				SamplesTraced:   sf.Stats.SamplesTraced,
			})
			if keep && sf.Preview != nil {
				cp := image.NewRGBA(sf.Preview.Bounds())
				copy(cp.Pix, sf.Preview.Pix)
				imgs = append(imgs, cp)
			}
			progress.Done(i+1, "%s (%d/%d) %d ms", name, n, frameCount, ms)
		}
		if sess != nil {
			if err := sess.Close(); err != nil {
				return err
			}
		}
		if len(empty) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, empty, emptyStats))
		}
		doc.Diagnostics = append(doc.Diagnostics, blank.Diags(scenePath)...)
		diag.Sort(doc.Diagnostics)
		if sheet {
			cs, err := mediacore.ContactSheet(imgs, frameNums, sheetMaxEdge)
			if err != nil {
				return err
			}
			if err := mediaexr.WritePNG(filepath.Join(out, ContactName), cs); err != nil {
				return err
			}
			m.ContactSheet = ContactName
		}
		if gif {
			if err := mediacore.WriteDitheredGIF(filepath.Join(out, GifName), imgs, mediacore.GIFDelays(len(imgs), fps), true, climesh.ClearRGBA()); err != nil {
				return err
			}
			m.GIF = GifName
		}
		if mp4 {
			lookPath := a.LookPath
			if lookPath == nil {
				lookPath = exec.LookPath
			}
			cmdline, err := mediaexr.EncodeMP4(context.Background(), lookPath, out, 1, fps, filepath.Join(out, Mp4Name))
			m.FFmpeg = cmdline
			if err != nil {
				doc.Error = err.Error()
			} else {
				m.MP4 = Mp4Name
			}
		}
		if err := m.Write(filepath.Join(out, mediacore.ManifestName)); err != nil {
			return err
		}
		doc.Manifest = &m
		if !asJSON {
			fmt.Fprintln(a.Stdout, out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
