package cli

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

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
)

// turntableCommand orbits a perspective camera 360 degrees around a scene or target object, writing numbered frames, a contact sheet, manifest.json and optional GIF/MP4 without requiring a cutscene.
var turntableCommand = &command{
	name:    "turntable",
	args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl>",
	summary: "Orbit a camera 360 degrees around the scene (or -target) to numbered frames, sheet, GIF or MP4",
	define:  defineTurntable,
}

type turntableResult struct {
	result
	Dir    string `json:"dir"`
	Target string `json:"target,omitempty"`
	// Variant is the KHR_materials_variants variant the model was drawn with.
	Variant string `json:"variant,omitempty"`
	// Lights is how the lights moved: world, fixed while the camera orbits, or camera, turning with it.
	Lights   string              `json:"lights"`
	Manifest *mediacore.Manifest `json:"manifest,omitempty"`
}

func defineTurntable(a *app, fs *flag.FlagSet) func(args []string) error {
	assetRoot := fs.String("asset-root", "", assetRootUsage)
	sz := size{W: 480, H: 270}
	params := defineParam(fs)
	noCache := fs.Bool("no-cache", false, noCacheUsage)
	variant := fs.String("variant", "", variantUsage)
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
		lightsMode       string
		asJSON           bool
		device           string
		dofIn            dofFlags
	)
	fs.Var(&sz, "size", "output size `WxH`")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", maxSS))
	fs.IntVar(&msaa, "msaa", 0, "multisample count `N`, 1 or 4 (0 follows the scene)")
	fs.StringVar(&fxaa, "fxaa", "auto", "FXAA post-process `mode`: auto, on or off")
	fs.IntVar(&fogShadowSamples, "fog-shadow-samples", 4, fmt.Sprintf("directional shadow samples `N` per local fog volume ray (0-%d)", render3d.MaxFogVolumeShadowSamples))
	fs.IntVar(&shadow, "shadow-res", 0, "directional and spot shadow-map resolution in `texels` (0 is 512)")
	fs.StringVar(&out, "o", "", "output `dir` (default out/<scene name>-turntable)")
	fs.IntVar(&frameCount, "frames", 24, "number of evenly spaced 360-degree orbit frames `N` (2-360)")
	fs.IntVar(&fps, "fps", animcore.DefaultFPS, fmt.Sprintf("playback frames per second `N` for GIF/MP4 (1-%d)", animcore.MaxFPS))
	fs.Float64Var(&elevation, "elevation", 20, "camera elevation angle in `degrees` (-85 to 85)")
	fs.Float64Var(&fov, "fov", 40, "camera vertical field of view in `degrees` (10 to 120); the camera moves to keep the framing, so it changes only the perspective")
	fs.StringVar(&fit, "fit", "sphere", "what the framing keeps in view at every angle: `sphere`, the bounding sphere, or box, the corners of the bounding box, which fills more of the frame with a tall, flat or long model")
	fs.Float64Var(&margin, "margin", scenecore4.TurntableMargin, "camera distance as a multiple `M` of the distance at which -fit just fits (0.5 to 4): 1 touches the frame edges, below 1 crops")
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to orbit instead of the scene's subject: every visible object except planes, such as a floor, ground, wall or backdrop, unless the scene holds nothing else")
	fs.BoolVar(&sheet, "sheet", true, "write contact.png with every turntable frame labelled by number")
	fs.BoolVar(&gif, "gif", false, "also write a seamlessly looping anim.gif")
	fs.BoolVar(&mp4, "mp4", false, "also write anim.mp4 with ffmpeg, which must be on PATH")
	fs.StringVar(&shading, "shading", rendercore.ShadingLit, "shading `mode`: lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao or weights")
	fs.BoolVar(&wireframe, "wireframe", false, "overlay depth-tested 1 px triangle edges on each frame")
	fs.StringVar(&wireframeColor, "wireframe-color", "", "hex `#rrggbb` colour for -wireframe edges (default #141820; needs -wireframe)")
	fs.BoolVar(&transparent, "transparent", false, "write background as alpha 0 in RGBA PNG (excludes -gif and -mp4)")
	fs.StringVar(&format, "format", rendercore.FormatPNG, "output image `format`: png, png16, hdr or exr")
	fs.StringVar(&probes, "probes", "auto", "unbaked reflectionProbe and lightProbeGrid `mode`: auto or off")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.BoolVar(&studio, "studio", false, "override scene lighting with a calibrated 3-point studio lookdev rig")
	fs.StringVar(&lightsMode, "lights", "auto", "`mode` of the lights while the camera orbits: world keeps them fixed, camera turns them with the camera so every side is lit as the first frame lights the front, auto is camera when the orbited objects have a skinned or toon-shaded part and world otherwise")
	dofIn.define(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	addDeviceFlag(fs, &device)
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("turntable takes one scene file, got %d arguments", len(args))
		}
		device, err := parseDeviceFlag(device)
		if err != nil {
			return err
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		dof, err := dofIn.parse(set)
		if err != nil {
			return err
		}
		if ss < 1 || ss > maxSS {
			return usagef("-ss must be between 1 and %d, got %d", maxSS, ss)
		}
		if msaa != 0 && msaa != 1 && msaa != 4 {
			return usagef("-msaa must be 0, 1 or 4, got %d", msaa)
		}
		if sz.W*ss > maxEdge || sz.H*ss > maxEdge {
			return usagef("-size %s with -ss %d renders at %dx%d, larger than %dx%d", sz.String(), ss, sz.W*ss, sz.H*ss, maxEdge, maxEdge)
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
			return usagef("-fxaa must be auto, on or off, got %q", fxaa)
		}
		if fogShadowSamples < 0 || fogShadowSamples > render3d.MaxFogVolumeShadowSamples {
			return usagef("-fog-shadow-samples must be between 0 and %d, got %d", render3d.MaxFogVolumeShadowSamples, fogShadowSamples)
		}
		if !rendercore.ValidShadowRes(shadow) {
			return usagef("-shadow-res must be a power of two from %d to %d, got %d", render3d.MinShadowResolution, render3d.MaxShadowResolution, shadow)
		}
		if frameCount < 2 || frameCount > 360 {
			return usagef("-frames must be between 2 and 360, got %d", frameCount)
		}
		if fps < 1 || fps > animcore.MaxFPS {
			return usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, fps)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < -85 || elevation > 85 {
			return usagef("-elevation must be between -85 and 85 degrees, got %v", elevation)
		}
		if math.IsNaN(fov) || math.IsInf(fov, 0) || fov < 10 || fov > 120 {
			return usagef("-fov must be between 10 and 120 degrees, got %v", fov)
		}
		fit = strings.ToLower(strings.TrimSpace(fit))
		if fit != "sphere" && fit != "box" {
			return usagef("-fit must be sphere or box, got %q", fit)
		}
		if math.IsNaN(margin) || margin < 0.5 || margin > 4 {
			return usagef("-margin must be between 0.5 and 4, got %v", margin)
		}
		format = strings.ToLower(strings.TrimSpace(format))
		if err := renderpasses.ValidateFormat(format); err != nil {
			return usagef("-%s", err.Error())
		}
		if transparent && format == rendercore.FormatHDR {
			return usagef("-transparent cannot be used with -format hdr")
		}
		if transparent && (gif || mp4) {
			return usagef("-transparent cannot be used with -gif or -mp4")
		}
		if mp4 && rendercore.IsLinearFormat(format) {
			return usagef("-mp4 requires PNG frames (-format png or png16), got -format %s", format)
		}
		shading = strings.ToLower(strings.TrimSpace(shading))
		if _, err := rendercore.ParseShading(shading); err != nil {
			return usagef("-shading must be lit, anime, clay, unlit, depth, normal, id, face-orientation, uv, matcap, ao or weights, got %q", shading)
		}
		lightsMode = strings.ToLower(strings.TrimSpace(lightsMode))
		if lightsMode != "auto" && lightsMode != "world" && lightsMode != "camera" {
			return usagef("-lights must be auto, world or camera, got %q", lightsMode)
		}
		probes = strings.ToLower(strings.TrimSpace(probes))
		if probes != "auto" && probes != "off" {
			return usagef("-probes must be auto or off, got %q", probes)
		}
		wireCol := renderlookdev.DefaultWireframeColor
		if !wireframe && strings.TrimSpace(wireframeColor) != "" {
			return usagef("-wireframe-color needs -wireframe")
		}
		if wireframe && rendercore.IsLinearFormat(format) {
			return usagef("-wireframe cannot be used with linear HDR -format %s", format)
		}
		if strings.TrimSpace(wireframeColor) != "" {
			var err error
			if wireCol, err = parseHexColor(wireframeColor); err != nil {
				return err
			}
		}

		scenePath := args[0]
		if err := requireModelVars(modelVars{params: *params}, scenePath); err != nil {
			return err
		}
		if err := checkVariantInput(*variant, scenePath); err != nil {
			return err
		}
		if out == "" {
			out = filepath.Join("out", sceneBase(scenePath)+"-turntable")
		}
		var (
			sc  *sceneclothedit1.Scene
			ds  []diag.Diagnostic
			use buildCacheUse
		)
		if isModelFile(scenePath) {
			if *assetRoot != "" {
				return usagef("-asset-root requires a 3D scene")
			}
			// The orbit frames the model itself, so the staged camera's aspect does not matter.
			if sc, ds, use, err = loadModelScene(scenePath, "", 1, modelVars{params: *params, noCache: *noCache, variant: *variant}); err != nil {
				return err
			}
		} else {
			sc, ds, err = loadProjectScene(scenePath, "", *assetRoot)
			if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
				return err
			}
			if err != nil && !diag.HasErrors(ds) {
				return err
			}
		}
		doc := turntableResult{
			result:  result{Version: jsonVersion, Command: "turntable", BuildCache: use, Diagnostics: ds},
			Dir:     out,
			Target:  target,
			Variant: *variant,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		isoIDs, err := parseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := parseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		if err := checkDOFFocus(sc.Built, dof); err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(sc.Built, isoIDs, hideIDs)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreVis()
		if studio {
			defer scenecore8.ApplyStudioLighting(sc.Built)()
		}
		blank := blankRenders{lit: litShading(shading)}
		doc.Diagnostics = append(doc.Diagnostics, noLightsDiags(sc, shading, studio)...)
		if transparent && (len(sc.Built.FogVolumes) > 0 || len(sc.Built.SmokeDomains) > 0) {
			return usagef("-transparent cannot be used with a scene that has local fog volumes or smoke domains")
		}
		bounds, ok, err := scenescatter.SubjectBounds(sc.Built, target)
		if err != nil {
			return usagef("-target: %v", err)
		}
		if !ok {
			doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(scenePath, nil, renderlookdev.Stats{}))
			return a.finish(asJSON, &doc, &doc.result)
		}
		if lightsMode == "auto" {
			lightsMode = "world"
			if scenecore5.HasCharacterParts(sc.Built, target) {
				lightsMode = "camera"
			}
		}
		doc.Lights = lightsMode
		turnLights := func(float32) {}
		if lightsMode == "camera" {
			var restoreLights func()
			turnLights, restoreLights = scenecore2.OrbitLights(sc.Built, bounds.Center())
			defer restoreLights()
		}
		if probes == "auto" {
			var pOpts scenelighting.ProbeBakeOptions
			if a.probeBakeOpts != nil {
				pOpts = *a.probeBakeOpts
			}
			doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(sc, pOpts)...)
			diag.Sort(doc.Diagnostics)
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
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
			Transparent:      transparent,
			Format:           format,
			Device:           device,
			DOF:              dof,
		}
		sess, err := renderanime.NewSession(sc.Built, opts)
		if err != nil {
			return err
		}
		defer sess.Close()

		m := mediacore.NewManifest()
		m.Scene, m.SceneSHA256 = scenePath, mediacore.SHA256(sc.Data)
		m.FPS, m.Frames, m.Loop, m.Length = fps, frameCount, true, float64(frameCount)/float64(fps)
		m.Width, m.Height, m.SS = sz.W, sz.H, ss
		m.MSAA = sess.Options().MSAA
		m.FXAA = sess.Options().FXAA == rendercore.FXAAOn
		m.FogShadowSamples = sess.Options().FogShadowSamples
		m.Format, m.Transparent, m.Wireframe = format, transparent, wireframe
		info := sess.DeviceInfo()
		m.SetDevice(info.Device, info.Backend, info.Adapter, info.Fallback)
		a.warnDevice(info)
		if shading != rendercore.ShadingLit {
			m.Shading = shading
		}

		aspect := float32(sz.W) / float32(sz.H)
		elevRad := math3d.DegToRad(float32(elevation))
		dist := scenecore6.TurntableDistance(bounds, elevRad, float32(fov), aspect, float32(margin), fit == "box", frameCount)
		ext := renderpasses.FormatExt(format)
		isLinear := rendercore.IsLinearFormat(format)
		keep := gif || sheet
		var imgs []*image.RGBA
		var frameNums []int
		var empty []int
		var emptyStats renderlookdev.Stats

		for i := range frameCount {
			n := i + 1
			frameNums = append(frameNums, n)
			angle := float32(2*math.Pi*float64(i)) / float32(frameCount)
			cam := scenecore6.TurntableCameraAt(bounds, angle, elevRad, float32(fov), aspect, dist)
			turnLights(angle)
			sf := &sampledFrame{cam: cam}
			var ferr error
			if isLinear {
				sf.linear, sf.preview, sf.stats, ferr = sess.FrameLinear(cam)
			} else {
				sf.img, sf.preview, sf.stats, ferr = sess.FrameImage(cam)
			}
			switch {
			case errors.Is(ferr, rendercore.ErrEmptyRender):
				empty, emptyStats = append(empty, n), sf.stats
			case ferr != nil:
				return fmt.Errorf("frame %d: %w", n, ferr)
			default:
				blank.add(n, "", sf.preview)
			}
			if wireframe && !isLinear {
				sf.img, sf.preview = applyWireframeOverlay(sf.img, sf.preview, sc, cam, sz.W, sz.H, image.Rectangle{}, wireCol)
			}
			name := strings.TrimSuffix(mediaexr.FrameName(n), ".png") + ext
			pixHash, werr := writeSampledOutput(filepath.Join(out, name), format, sf)
			if werr != nil {
				return werr
			}
			ms := sf.stats.Elapsed.Milliseconds()
			m.Rendered = append(m.Rendered, mediacore.ManifestFrame{
				Frame:       n,
				T:           float64(i) / float64(fps),
				File:        name,
				PixelSHA256: pixHash,
				MS:          ms,
			})
			if keep && sf.preview != nil {
				cp := image.NewRGBA(sf.preview.Bounds())
				copy(cp.Pix, sf.preview.Pix)
				imgs = append(imgs, cp)
			}
			// Per-frame progress is for people; -json keeps stderr for warnings and errors.
			if !asJSON {
				fmt.Fprintf(a.stderr, "kiln turntable: %s (%d/%d) %d ms\n", name, n, frameCount, ms)
			}
		}
		if err := sess.Close(); err != nil {
			return err
		}
		if len(empty) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(scenePath, empty, emptyStats))
		}
		doc.Diagnostics = append(doc.Diagnostics, blank.diags(scenePath)...)
		diag.Sort(doc.Diagnostics)
		if sheet {
			cs, err := mediacore.ContactSheet(imgs, frameNums, sheetMaxEdge)
			if err != nil {
				return err
			}
			if err := mediaexr.WritePNG(filepath.Join(out, contactName), cs); err != nil {
				return err
			}
			m.ContactSheet = contactName
		}
		if gif {
			if err := mediacore.WriteGIF(filepath.Join(out, gifName), imgs, fps, true, clearRGBA()); err != nil {
				return err
			}
			m.GIF = gifName
		}
		if mp4 {
			lookPath := a.lookPath
			if lookPath == nil {
				lookPath = exec.LookPath
			}
			cmdline, err := mediaexr.EncodeMP4(context.Background(), lookPath, out, 1, fps, filepath.Join(out, mp4Name))
			m.FFmpeg = cmdline
			if err != nil {
				doc.Error = err.Error()
			} else {
				m.MP4 = mp4Name
			}
		}
		if err := m.Write(filepath.Join(out, mediacore.ManifestName)); err != nil {
			return err
		}
		doc.Manifest = &m
		if !asJSON {
			fmt.Fprintln(a.stdout, out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
