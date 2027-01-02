package cliassemble3

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/denoisenet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

var MaterialCommand = &cliassemble2.Command{
	Name:    "material",
	Args:    "[file.material.yaml | -engine engines model.glb]",
	Summary: "Render a standalone Blender-style shader ball preview of a *.material.yaml file or procedural PBR preset under calibrated 3-point studio lighting, or export a model's materials as engine-native assets",
	Define:  defineMaterial,
}

func defineMaterial(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	sz := clicore.Size{W: 480, H: 480}
	var (
		out          string
		shape        string
		rootDir      string
		presetStr    string
		texSize      string
		seed         int64
		scale        float64
		colorHex     string
		edgeWear     float64
		creviceGrime float64
		ss           int
		msaa         int
		exposureEV   float64
		tonemap      string
		renderer     string
		spp          int
		adaptive     float64
		bounces      int
		denoise      bool
		asJSON       bool
		device       string
		exportStr    string
		outDir       string
		mtlxShader   string
		shadingMap   string
		unity        clikit.UnityPackage
		toon         bool
		toonPack     string
		heightMap    string
		heightDepth  float64
	)
	clicore.AddDeviceFlag(fs, &device)
	fs.Var(&sz, "size", "output preview size `N|WxH`")
	fs.StringVar(&out, "o", "", "output PNG `file` (default out/<material name>-preview.png)")
	fs.StringVar(&shape, "shape", "sphere", "preview geometry `shape`: sphere, box, torus, cylinder, capsule or plane")
	fs.StringVar(&rootDir, "root", "", "project root `dir` for resolving textures inside the material file (default auto-detected)")
	fs.StringVar(&presetStr, "preset", "", "procedural PBR surface `preset` to synthesize and preview instead of a *.material.yaml file ("+strings.Join(sceneproctex.ProcTexPresets(), ", ")+")")
	fs.StringVar(&texSize, "tex-size", "512", "procedural texture size `N|WxH` in texels, each side a power of two in 64..4096 (needs -preset)")
	fs.Int64Var(&seed, "seed", 0, "procedural texture random `seed` (needs -preset)")
	fs.Float64Var(&scale, "scale", 1.0, "procedural pattern frequency `multiplier` (> 0; needs -preset)")
	fs.StringVar(&colorHex, "color", "", "optional hex base color override `#rrggbb` (needs -preset)")
	fs.Float64Var(&edgeWear, "edge-wear", -1, "optional intensity in [0, 1] of edge wear on the ridges of the texture's height (needs -preset)")
	fs.Float64Var(&creviceGrime, "crevice-grime", -1, "optional intensity in [0, 1] of grime in the hollows of the texture's height (needs -preset)")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", clicore.MaxSS))
	fs.IntVar(&msaa, "msaa", 4, "multisample count `N`, 1 or 4")
	fs.Float64Var(&exposureEV, "exposure", 0, "color management exposure compensation in stops `EV`")
	fs.StringVar(&tonemap, "tonemap", "", "color management view transform `curve`: none, reinhard, aces, neutral, agx or falsecolor")
	fs.StringVar(&renderer, "renderer", climesh.RendererRaster, "renderer `backend`: raster or pathtrace (offline path tracer, on a GPU with ray queries unless -device is cpu or the scene needs something the GPU path tracer lacks, which deviceFallback then names)")
	fs.Float64Var(&adaptive, "adaptive", 0, climesh.AdaptiveHelp)
	fs.IntVar(&spp, "spp", 64, fmt.Sprintf("path tracer samples per pixel `N` (1-%d; needs -renderer pathtrace)", lightbake.MaxCameraSamples))
	fs.IntVar(&bounces, "bounces", 3, fmt.Sprintf("path tracer indirect bounces `N` (0-%d; needs -renderer pathtrace)", lightbake.MaxCameraBounces))
	fs.BoolVar(&denoise, "denoise", false, "remove the noise of the path-traced picture (needs -renderer pathtrace)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&exportStr, "engine", "", "export the materials of a .glb as native assets for the `engines` "+strings.Join(authornormal.MaterialExportTargets, ", ")+" (comma-separated) instead of rendering a preview")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -engine: textures/, one directory per engine and materials.json (default out/<model>-materials)")
	fs.StringVar(&shadingMap, "shading-map", "", "-engine: character shading roles by material name, `glob=role` pairs such as 'Body*=skin,Eye*=eye,Lash*=hair,Teeth=none' (roles skin, eye, hair or none; ahead of extras.kiln_shading and the roles names imply)")
	unity.Define(fs, "-engine unity-urp or unity-hdrp: also pack the Unity materials and the textures they sample, each with its .meta, into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in, keeping their textures/ and unity-* subfolders (default Assets/Kiln/<model>)")
	fs.BoolVar(&toon, "toon", false, "-engine: write toon materials of kiln's engine toon shaders (as kiln gen tex shader -engine writes them) for "+strings.Join(authornormal.ToonExportTargets, ", ")+", binding each material's base colour, texture and toon look, instead of the engines' lit materials")
	fs.StringVar(&toonPack, "toon-pack", "", "-engine -toon: kiln gen tex shader -type pack output `dir` whose toon ramp, rim LUT and parameters the toon materials use (default: the default pack's)")
	fs.StringVar(&heightMap, "height-map", "", "-engine nsgo: parallax height maps by material name, `glob=file` pairs such as 'Brick*=bricks_height.png' (PNG or JPEG, red white at the surface and black deepest, as kiln's tex* commands write them), written as the NSGo Game materials' heightMap")
	fs.Float64Var(&heightDepth, "height-depth", authornormal.DefaultHeightDepth, "-engine nsgo -height-map: relief depth in `metres`, black to white, which each material's heightMap.scale converts to texture repeats by the material's texel scale on the model")
	fs.StringVar(&mtlxShader, "mtlx-shader", sceneexportmtlx.MtlxOpenPBR, "MaterialX surface `shader` of -engine mtlx: "+strings.Join(sceneexportmtlx.MtlxShaders, " or "))
	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["engine"] || set["out-dir"] || set["mtlx-shader"] || set["shading-map"] || set["unitypackage"] || set["unity-root"] || set["toon"] || set["toon-pack"] || set["height-map"] || set["height-depth"] {
			return runMaterialExport(a, set, materialExportFlags{exportStr, outDir, mtlxShader, shadingMap, heightMap, &unity, toon || set["toon-pack"], toonPack, heightDepth}, asJSON, args)
		}
		if presetStr != "" {
			if len(args) != 0 {
				return clicore.Usagef("material with -preset takes no positional file argument, got %d", len(args))
			}
		} else {
			if len(args) != 1 {
				return clicore.Usagef("material takes one *.material.yaml file (or -preset <name>), got %d arguments", len(args))
			}
			for _, f := range []string{"tex-size", "seed", "scale", "color", "edge-wear", "crevice-grime"} {
				if set[f] {
					return clicore.Usagef("-%s needs -preset", f)
				}
			}
		}
		shape = strings.ToLower(strings.TrimSpace(shape))
		switch shape {
		case "sphere", "box", "torus", "cylinder", "capsule", "plane":
		default:
			return clicore.Usagef("-shape must be sphere, box, torus, cylinder, capsule or plane, got %q", shape)
		}
		if ss < 1 || ss > clicore.MaxSS {
			return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, ss)
		}
		device, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		if msaa != 1 && msaa != 4 {
			return clicore.Usagef("-msaa must be 1 or 4, got %d", msaa)
		}
		if sz.W*ss > clicore.MaxEdge || sz.H*ss > clicore.MaxEdge {
			return clicore.Usagef("-size %s with -ss %d exceeds %dx%d", sz.String(), ss, clicore.MaxEdge, clicore.MaxEdge)
		}
		tonemap = strings.ToLower(strings.TrimSpace(tonemap))
		if tonemap != "" {
			if _, _, err := rendercore.ParseToneMap(tonemap); err != nil {
				return clicore.Usagef("-%v", err)
			}
		}
		if set["exposure"] && (math.IsNaN(exposureEV) || math.IsInf(exposureEV, 0)) {
			return clicore.Usagef("-exposure must be finite, got %v", exposureEV)
		}
		renderer = strings.ToLower(strings.TrimSpace(renderer))
		if renderer != climesh.RendererRaster && renderer != climesh.RendererPathtrace {
			return clicore.Usagef("-renderer must be raster or pathtrace, got %q", renderer)
		}
		if err := climesh.ValidateAdaptive(adaptive); err != nil {
			return err
		}
		if renderer == climesh.RendererRaster {
			for _, f := range []string{"spp", "adaptive", "bounces", "denoise"} {
				if set[f] {
					return clicore.Usagef("-%s needs -renderer pathtrace", f)
				}
			}
		}

		var (
			matLabel string
			procRes  *sceneproctex.ProcTexResult
			sc       *sceneclothedit1.Scene
			ds       []diag.Diagnostic
		)
		if presetStr != "" {
			preset, perr := sceneproctex.ParseProcTexPreset(presetStr)
			if perr != nil {
				return clicore.Usagef("%v", perr)
			}
			texW, texH, zerr := sceneproctex.ParseTextureSize(texSize)
			if zerr != nil {
				return clicore.Usagef("-tex-%v", zerr)
			}
			if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
				return clicore.Usagef("-scale must be positive, got %v", scale)
			}
			opts := sceneassembly.ProcTexOptions{
				Preset: preset,
				Size:   texW,
				Height: texH,
				Seed:   seed,
				Scale:  scale,
			}
			if colorHex != "" {
				c, cerr := sceneproctex.ParseHexColorRGB(colorHex)
				if cerr != nil {
					return clicore.Usagef("-color: %v", cerr)
				}
				opts.BaseColor = &c
			}
			if set["edge-wear"] {
				if math.IsNaN(edgeWear) || math.IsInf(edgeWear, 0) || edgeWear < 0 || edgeWear > 1 {
					return clicore.Usagef("-edge-wear must be in [0, 1], got %v", edgeWear)
				}
				opts.EdgeWear = &edgeWear
			}
			if set["crevice-grime"] {
				if math.IsNaN(creviceGrime) || math.IsInf(creviceGrime, 0) || creviceGrime < 0 || creviceGrime > 1 {
					return clicore.Usagef("-crevice-grime must be in [0, 1], got %v", creviceGrime)
				}
				opts.CreviceGrime = &creviceGrime
			}
			opts.OwnRelief = set["edge-wear"] || set["crevice-grime"]
			var serr error
			procRes, serr = sceneterraingen.SynthesizeProcTex(opts)
			if serr != nil {
				return serr
			}
			matLabel = string(preset)
			if out == "" {
				out = filepath.Join("out", string(preset)+"-preview.png")
			}
			stageYAML := climesh.BuildMaterialStageYAML(shape, "")
			var lerr error
			sc, ds, lerr = sceneclothedit1.LoadBytes("_kiln_material_preview.scene.yaml", []byte(stageYAML), scenecore2.LoadOptions{})
			if lerr != nil && sc == nil {
				return lerr
			}
			if sc != nil && sc.Built != nil {
				climesh.ApplyProcTexToSpecimen(sc.Built, procRes, string(preset))
			}
		} else {
			matPath := args[0]
			matLabel = matPath
			absMat, err := filepath.Abs(matPath)
			if err != nil {
				return err
			}
			if _, err := os.Stat(absMat); err != nil {
				return err
			}
			baseDir := rootDir
			if baseDir == "" {
				matDir := filepath.Dir(absMat)
				if strings.EqualFold(filepath.Base(matDir), "materials") {
					baseDir = filepath.Dir(matDir)
				} else {
					baseDir = matDir
				}
			} else {
				baseDir, err = filepath.Abs(baseDir)
				if err != nil {
					return err
				}
			}
			relMat, err := filepath.Rel(baseDir, absMat)
			if err != nil || strings.HasPrefix(relMat, "..") {
				baseDir = filepath.Dir(absMat)
				relMat = filepath.Base(absMat)
			}
			relMat = filepath.ToSlash(relMat)

			if out == "" {
				stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(matPath), ".yaml"), ".yml")
				stem = strings.TrimSuffix(stem, ".material")
				out = filepath.Join("out", stem+"-preview.png")
			}

			stageYAML := climesh.BuildMaterialStageYAML(shape, relMat)
			logicalPath := filepath.Join(baseDir, "_kiln_material_preview.scene.yaml")
			var lerr error
			sc, ds, lerr = sceneclothedit1.LoadBytes(logicalPath, []byte(stageYAML), scenecore2.LoadOptions{FS: os.DirFS(baseDir)})
			ds = scenecore4.WrappedModelDiagnostics(logicalPath, matPath, ds)
			if lerr != nil && sc == nil {
				return lerr
			}
		}
		doc := climesh.MaterialResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "material", Diagnostics: ds},
			Material:   matLabel,
			Preset:     presetStr,
			Shape:      shape,
			Width:      sz.W,
			Height:     sz.H,
			GOARCH:     runtime.GOARCH,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		// Apply calibrated 3-point studio lookdev lighting.
		defer scenecore8.ApplyStudioLighting(sc.Built)()
		if renderer == climesh.RendererPathtrace {
			// The stage's only surface is the specimen, so the findings are the material's.
			for _, d := range scenetemple.PathtraceDiagnostics(sc, false) {
				d.File, d.Object = "", ""
				if presetStr == "" {
					d.File = matLabel
				}
				d.Message = strings.Replace(d.Message, `: "specimen"`, "", 1)
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
		}

		aspect := float32(sz.W) / float32(sz.H)
		cam, ok := sc.Built.ActiveCamera(aspect)
		if !ok {
			return fmt.Errorf("material preview stage missing camera")
		}
		t0 := time.Now()
		rOpts := rendercore.Options{
			W:           sz.W,
			H:           sz.H,
			SS:          ss,
			MSAA:        msaa,
			ExposureSet: set["exposure"],
			ExposureEV:  float32(exposureEV),
			ToneMap:     tonemap,
			Device:      device,
		}
		var info rendercore.DeviceInfo
		var denoiseDevice string
		if renderer == climesh.RendererPathtrace {
			hw, selected, openErr := rendercore.OpenPathTracer(device)
			if openErr != nil {
				return openErr
			}
			if hw != nil {
				defer hw.Close()
			}
			info = selected
			restoreColor := rendercore.ApplyColorManagementOverride(sc.Built, rOpts)
			defer restoreColor()
			var passes lightbake.CameraPasses
			if denoise {
				passes = lightbake.PassDenoise
			}
			clock := a.HostClock()
			ci, perr := lightbake.RenderCamera(sc.Built, cam, lightbake.CameraRenderOptions{
				Passes:              passes,
				Hardware:            hw,
				HardwareRayQuery:    hw != nil,
				HardwareWholePaths:  hw != nil,
				Width:               sz.W,
				Height:              sz.H,
				Samples:             spp,
				AdaptiveError:       adaptive,
				Bounces:             bounces,
				DirectOnly:          bounces == 0,
				Seed:                1,
				Sampler:             lightbake.CameraSamplerSobol,
				EnvironmentSampling: true,
				OnHost: func(p lightbake.CameraHostProgress) {
					if p.Fallback.Reason != "" && !info.LeftGPU {
						info = rendercore.PathTracerFallback(device, p.Fallback)
						a.WarnDevice(info)
					}
					clock.Hear(p)
				},
			})
			if perr != nil {
				return perr
			}
			doc.AdaptiveError = adaptive
			doc.SamplesTraced = climesh.SampleTotal(ci.SamplePlan)
			doc.GPUReadbacks, doc.GPULightSamples = ci.HardwareReadbacks, ci.HardwareLightSamples
			if denoise {
				dc := &clicore.Common{Device: device, PathDevice: hw}
				closeDenoiser, derr := climesh.OpenDenoiser(dc, renderlookdev.DenoiseFilterNetwork)
				if derr != nil {
					return derr
				}
				defer closeDenoiser()
				denoiseDevice = dc.DenoiseDevice
				if ci, perr = denoisenet.DenoiseImage(dc.DenoiseNet, ci, 0); perr != nil {
					return perr
				}
			}
			var img = ci.ToneMap(sc.Built.Environment.ToneMap)
			if tonemap == rendercore.ToneMapFalseColor {
				img = renderpasses.FalseColorImage(renderpasses.LinearFromCameraImage(ci), sc.Built.Environment.ToneMap.Exposure)
			}
			if err := climesh.WritePNGFile(out, img); err != nil {
				return err
			}
			doc.File = out
			doc.PixelSHA256 = renderanime.PixelHash(img)
		} else {
			sess, serr := renderanime.NewSession(sc.Built, rOpts)
			if serr != nil {
				return serr
			}
			defer sess.Close()
			info = sess.DeviceInfo()
			img, _, ferr := sess.Frame(cam)
			if ferr != nil {
				return ferr
			}
			if err := climesh.WritePNGFile(out, img); err != nil {
				return err
			}
			doc.File = out
			doc.PixelSHA256 = renderanime.PixelHash(img)
		}
		doc.DeviceDoc = clicore.DeviceDocOf(info)
		doc.DenoiseDevice = denoiseDevice
		if !info.LeftGPU {
			a.WarnDevice(info)
		}
		doc.MS = time.Since(t0).Milliseconds()
		if !asJSON {
			fmt.Fprintln(a.Stdout, out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// materialExportFlags are the flags of material -engine.
type materialExportFlags struct {
	export, outDir, mtlxShader, shadingMap, heightMap string
	unity                                             *clikit.UnityPackage
	// toon is -toon, or -toon-pack, which implies it.
	toon        bool
	toonPack    string
	heightDepth float64
}

// runMaterialExport is material -engine: it writes the materials of one .glb as engine-native assets.
func runMaterialExport(a *cliassemble2.App, set map[string]bool, f materialExportFlags, asJSON bool, args []string) error {
	exportStr, outDir, mtlxShader, shadingMapStr := f.export, f.outDir, f.mtlxShader, f.shadingMap
	if exportStr == "" {
		for _, name := range []string{"out-dir", "shading-map", "unitypackage", "unity-root", "toon", "toon-pack", "height-map", "height-depth"} {
			if set[name] {
				return clicore.Usagef("-%s needs -engine", name)
			}
		}
		return clicore.Usagef("-mtlx-shader needs -engine mtlx")
	}
	for name := range set {
		if !slices.Contains([]string{"engine", "out-dir", "mtlx-shader", "shading-map", "unitypackage", "unity-root", "toon", "toon-pack", "height-map", "height-depth", "json"}, name) {
			return clicore.Usagef("-%s does not apply to -engine", name)
		}
	}
	if len(args) != 1 || !strings.EqualFold(filepath.Ext(args[0]), ".glb") {
		return clicore.Usagef("material -engine takes one .glb model, got %d arguments", len(args))
	}
	var targets []string
	for e := range strings.SplitSeq(exportStr, ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e == "" {
			continue
		}
		if !slices.Contains(authornormal.MaterialExportTargets, e) {
			return clicore.Usagef("-engine %q: want one of %s", e, strings.Join(authornormal.MaterialExportTargets, ", "))
		}
		targets = append(targets, e)
	}
	if len(targets) == 0 {
		return clicore.Usagef("-engine names no engines")
	}
	var toon *authornormal.ToonExportOptions
	if f.toon {
		for _, t := range targets {
			if !slices.Contains(authornormal.ToonExportTargets, t) {
				return clicore.Usagef("-toon writes %s materials, not %s", strings.Join(authornormal.ToonExportTargets, ", "), t)
			}
		}
		toon = &authornormal.ToonExportOptions{Pack: f.toonPack}
	}
	if !slices.Contains(sceneexportmtlx.MtlxShaders, mtlxShader) {
		return clicore.Usagef("-mtlx-shader must be %s, got %q", strings.Join(sceneexportmtlx.MtlxShaders, " or "), mtlxShader)
	}
	if set["mtlx-shader"] && !slices.Contains(targets, authornormal.MatExportMtlx) {
		return clicore.Usagef("-mtlx-shader needs mtlx among the -engine targets")
	}
	modelName := clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0])))
	if outDir == "" {
		outDir = filepath.Join("out", modelName+"-materials")
	}
	if err := f.unity.Check(slices.Contains(targets, authornormal.MatExportUnityURP) || slices.Contains(targets, authornormal.MatExportUnityHDRP), "unity-urp or unity-hdrp among the -engine targets", "Assets/Kiln/"+modelName); err != nil {
		return err
	}
	var shadingMap []authornormal.ShadingMapRule
	if set["shading-map"] {
		var err error
		if shadingMap, err = authornormal.ParseShadingMap(shadingMapStr); err != nil {
			return clicore.Usagef("-shading-map: %v", err)
		}
	}
	var heightMap []authornormal.HeightMapRule
	switch {
	case set["height-map"]:
		if !slices.Contains(targets, authornormal.MatExportNSGo) {
			return clicore.Usagef("-height-map needs nsgo among the -engine targets")
		}
		if !(f.heightDepth > 0) || math.IsInf(f.heightDepth, 0) {
			return clicore.Usagef("-height-depth must be a positive number of metres, got %g", f.heightDepth)
		}
		var err error
		if heightMap, err = authornormal.ParseHeightMap(f.heightMap); err != nil {
			return clicore.Usagef("-height-map: %v", err)
		}
	case set["height-depth"]:
		return clicore.Usagef("-height-depth needs -height-map")
	}
	rep, err := authornormal.ExportMaterials(args[0], authornormal.MaterialExportOptions{Targets: targets, OutDir: outDir, MtlxShader: mtlxShader, ShadingMap: shadingMap, Toon: toon, HeightMap: heightMap, HeightDepth: f.heightDepth})
	if err != nil {
		return err
	}
	doc := climesh.MaterialExportResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "material"}, MaterialExportReport: &rep}
	if f.unity.File != "" {
		// The Unity targets' directories, materials and any diffusion profiles, and the textures their materials sample, whose .meta the materials reference by guid.
		var files []string
		for _, w := range rep.Written {
			if strings.HasPrefix(w, authornormal.MatExportUnityURP+"/") || strings.HasPrefix(w, authornormal.MatExportUnityHDRP+"/") {
				files = append(files, w)
			}
		}
		for _, m := range rep.Materials {
			for _, as := range m.Assets {
				if as.Target == authornormal.MatExportUnityURP || as.Target == authornormal.MatExportUnityHDRP {
					for _, t := range as.Textures {
						files = append(files, t.File)
					}
				}
			}
		}
		if err := f.unity.Pack(outDir, files); err != nil {
			return fmt.Errorf("material -engine: %w", err)
		}
		doc.UnityPackage = f.unity.File
	}
	if !asJSON {
		for _, m := range rep.Materials {
			for _, as := range m.Assets {
				fmt.Fprintf(a.Stdout, "%s\t%s\t%s\n", m.Name, as.Target, filepath.Join(outDir, filepath.FromSlash(as.File)))
			}
		}
		for _, n := range rep.Notes {
			fmt.Fprintf(a.Stdout, "note: %s\n", n)
		}
		fmt.Fprintf(a.Stdout, "material export: %d material(s) for %s, wrote %d file(s) to %s\n", len(rep.Materials), strings.Join(rep.Targets, ", "), len(rep.Written), outDir)
		if doc.UnityPackage != "" {
			fmt.Fprintf(a.Stdout, "unitypackage: %s\n", doc.UnityPackage)
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}
