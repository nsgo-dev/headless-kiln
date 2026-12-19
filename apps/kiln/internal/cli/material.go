package cli

import (
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/render3d/lightbake"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
)

var materialCommand = &command{
	name:    "material",
	args:    "[file.material.yaml | -export engines model.glb]",
	summary: "Render a standalone Blender-style shader ball preview of a *.material.yaml file or procedural PBR preset under calibrated 3-point studio lighting, or export a model's materials as engine-native assets",
	define:  defineMaterial,
}

type materialResult struct {
	AdaptiveError   float64 `json:"adaptiveError,omitempty"`
	GPUReadbacks    int     `json:"gpuReadbacks,omitempty"`
	GPULightSamples uint64  `json:"gpuLightSamples,omitempty"`
	SamplesTraced   uint64  `json:"samplesTraced,omitempty"`

	result
	Material string `json:"material"`
	Preset   string `json:"preset,omitempty"`
	Shape    string `json:"shape"`
	File     string `json:"file,omitempty"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	deviceDoc
	GOARCH      string `json:"goarch"`
	PixelSHA256 string `json:"pixelSha256,omitempty"`
	MS          int64  `json:"ms"`
}

func defineMaterial(a *app, fs *flag.FlagSet) func(args []string) error {
	sz := size{W: 480, H: 480}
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
	)
	addDeviceFlag(fs, &device)
	fs.Var(&sz, "size", "output preview size `WxH`")
	fs.StringVar(&out, "o", "", "output PNG `file` (default out/<material name>-preview.png)")
	fs.StringVar(&shape, "shape", "sphere", "preview geometry `shape`: sphere, box, torus, cylinder, capsule or plane")
	fs.StringVar(&rootDir, "root", "", "project root `dir` for resolving textures inside the material file (default auto-detected)")
	fs.StringVar(&presetStr, "preset", "", "procedural PBR surface `preset` to synthesize and preview instead of a *.material.yaml file ("+strings.Join(sceneproctex.ProcTexPresets(), ", ")+")")
	fs.StringVar(&texSize, "tex-size", "512", "procedural texture size `N|WxH` in texels, each side a power of two in 64..4096 (needs -preset)")
	fs.Int64Var(&seed, "seed", 0, "procedural texture random `seed` (needs -preset)")
	fs.Float64Var(&scale, "scale", 1.0, "procedural pattern frequency `multiplier` (> 0; needs -preset)")
	fs.StringVar(&colorHex, "color", "", "optional hex base color override `#rrggbb` (needs -preset)")
	fs.Float64Var(&edgeWear, "edge-wear", -1, "optional edge wear intensity in [0, 1] (needs -preset)")
	fs.Float64Var(&creviceGrime, "crevice-grime", -1, "optional crevice grime intensity in [0, 1] (needs -preset)")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", maxSS))
	fs.IntVar(&msaa, "msaa", 4, "multisample count `N`, 1 or 4")
	fs.Float64Var(&exposureEV, "exposure", 0, "color management exposure compensation in stops `EV`")
	fs.StringVar(&tonemap, "tonemap", "", "color management view transform `curve`: none, reinhard, aces, neutral, agx or falsecolor")
	fs.StringVar(&renderer, "renderer", rendererRaster, "renderer `backend`: raster or pathtrace (offline path tracer with optional GPU traversal. Explicit -device gpu also batches supported direct lighting and shadows on hardware)")
	fs.Float64Var(&adaptive, "adaptive", 0, adaptiveHelp)
	fs.IntVar(&spp, "spp", 64, fmt.Sprintf("path tracer samples per pixel `N` (1-%d; needs -renderer pathtrace)", lightbake.MaxCameraSamples))
	fs.IntVar(&bounces, "bounces", 3, fmt.Sprintf("path tracer indirect bounces `N` (0-%d; needs -renderer pathtrace)", lightbake.MaxCameraBounces))
	fs.BoolVar(&denoise, "denoise", false, "apply edge-stopping denoiser (needs -renderer pathtrace)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&exportStr, "export", "", "export the materials of a .glb as native assets for the `engines` "+strings.Join(authornormal.MaterialExportTargets, ", ")+" (comma-separated) instead of rendering a preview")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for -export: textures/, one directory per engine and materials.json (default out/<model>-materials)")
	fs.StringVar(&shadingMap, "shading-map", "", "-export: character shading roles by material name, `glob=role` pairs such as 'Body*=skin,Eye*=eye,Lash*=hair,Teeth=none' (roles skin, eye, hair or none; ahead of extras.kiln_shading and the roles names imply)")
	fs.StringVar(&mtlxShader, "mtlx-shader", sceneexportmtlx.MtlxOpenPBR, "MaterialX surface `shader` of -export mtlx: "+strings.Join(sceneexportmtlx.MtlxShaders, " or "))
	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["export"] || set["out-dir"] || set["mtlx-shader"] || set["shading-map"] {
			return runMaterialExport(a, set, exportStr, outDir, mtlxShader, shadingMap, asJSON, args)
		}
		if presetStr != "" {
			if len(args) != 0 {
				return usagef("material with -preset takes no positional file argument, got %d", len(args))
			}
		} else {
			if len(args) != 1 {
				return usagef("material takes one *.material.yaml file (or -preset <name>), got %d arguments", len(args))
			}
			for _, f := range []string{"tex-size", "seed", "scale", "color", "edge-wear", "crevice-grime"} {
				if set[f] {
					return usagef("-%s needs -preset", f)
				}
			}
		}
		shape = strings.ToLower(strings.TrimSpace(shape))
		switch shape {
		case "sphere", "box", "torus", "cylinder", "capsule", "plane":
		default:
			return usagef("-shape must be sphere, box, torus, cylinder, capsule or plane, got %q", shape)
		}
		if ss < 1 || ss > maxSS {
			return usagef("-ss must be between 1 and %d, got %d", maxSS, ss)
		}
		device, err := parseDeviceFlag(device)
		if err != nil {
			return err
		}
		if msaa != 1 && msaa != 4 {
			return usagef("-msaa must be 1 or 4, got %d", msaa)
		}
		if sz.W*ss > maxEdge || sz.H*ss > maxEdge {
			return usagef("-size %s with -ss %d exceeds %dx%d", sz.String(), ss, maxEdge, maxEdge)
		}
		tonemap = strings.ToLower(strings.TrimSpace(tonemap))
		if tonemap != "" {
			if _, _, err := rendercore.ParseToneMap(tonemap); err != nil {
				return usagef("-%v", err)
			}
		}
		if set["exposure"] && (math.IsNaN(exposureEV) || math.IsInf(exposureEV, 0)) {
			return usagef("-exposure must be finite, got %v", exposureEV)
		}
		renderer = strings.ToLower(strings.TrimSpace(renderer))
		if renderer != rendererRaster && renderer != rendererPathtrace {
			return usagef("-renderer must be raster or pathtrace, got %q", renderer)
		}
		if err := validateAdaptive(adaptive); err != nil {
			return err
		}
		if renderer == rendererRaster {
			for _, f := range []string{"spp", "adaptive", "bounces", "denoise"} {
				if set[f] {
					return usagef("-%s needs -renderer pathtrace", f)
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
				return usagef("%v", perr)
			}
			texW, texH, zerr := sceneproctex.ParseTextureSize(texSize)
			if zerr != nil {
				return usagef("-tex-%v", zerr)
			}
			if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
				return usagef("-scale must be positive, got %v", scale)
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
					return usagef("-color: %v", cerr)
				}
				opts.BaseColor = &c
			}
			if set["edge-wear"] {
				if math.IsNaN(edgeWear) || math.IsInf(edgeWear, 0) || edgeWear < 0 || edgeWear > 1 {
					return usagef("-edge-wear must be in [0, 1], got %v", edgeWear)
				}
				opts.EdgeWear = &edgeWear
			}
			if set["crevice-grime"] {
				if math.IsNaN(creviceGrime) || math.IsInf(creviceGrime, 0) || creviceGrime < 0 || creviceGrime > 1 {
					return usagef("-crevice-grime must be in [0, 1], got %v", creviceGrime)
				}
				opts.CreviceGrime = &creviceGrime
			}
			var serr error
			procRes, serr = sceneterraingen.SynthesizeProcTex(opts)
			if serr != nil {
				return serr
			}
			matLabel = string(preset)
			if out == "" {
				out = filepath.Join("out", string(preset)+"-preview.png")
			}
			stageYAML := buildMaterialStageYAML(shape, "")
			var lerr error
			sc, ds, lerr = sceneclothedit1.LoadBytes("_kiln_material_preview.scene.yaml", []byte(stageYAML), scenecore2.LoadOptions{})
			if lerr != nil && sc == nil {
				return lerr
			}
			if sc != nil && sc.Built != nil {
				applyProcTexToSpecimen(sc.Built, procRes, string(preset))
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

			stageYAML := buildMaterialStageYAML(shape, relMat)
			logicalPath := filepath.Join(baseDir, "_kiln_material_preview.scene.yaml")
			var lerr error
			sc, ds, lerr = sceneclothedit1.LoadBytes(logicalPath, []byte(stageYAML), scenecore2.LoadOptions{FS: os.DirFS(baseDir)})
			if lerr != nil && sc == nil {
				return lerr
			}
		}
		doc := materialResult{
			result:   result{Version: jsonVersion, Command: "material", Diagnostics: ds},
			Material: matLabel,
			Preset:   presetStr,
			Shape:    shape,
			Width:    sz.W,
			Height:   sz.H,
			GOARCH:   runtime.GOARCH,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		// Apply calibrated 3-point studio lookdev lighting.
		defer scenecore8.ApplyStudioLighting(sc.Built)()
		if renderer == rendererPathtrace {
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
		if renderer == rendererPathtrace {
			hw, selected, openErr := rendercore.OpenPathDevice(device)
			if openErr != nil {
				return openErr
			}
			if hw != nil {
				defer hw.Close()
			}
			info = selected
			restoreColor := rendercore.ApplyColorManagementOverride(sc.Built, rOpts)
			defer restoreColor()
			ci, perr := lightbake.RenderCamera(sc.Built, cam, lightbake.CameraRenderOptions{
				Hardware:        hw,
				HardwareShadows: device == rendercore.DeviceGPU,
				HardwareShading: device == rendercore.DeviceGPU,
				Width:           sz.W,
				Height:          sz.H,
				Samples:         spp,
				AdaptiveError:   adaptive,
				Bounces:         bounces,
				DirectOnly:      bounces == 0,
				Seed:            1,
			})
			if perr != nil {
				return perr
			}
			doc.AdaptiveError = adaptive
			doc.SamplesTraced = sampleTotal(ci.SamplePlan)
			doc.GPUReadbacks, doc.GPULightSamples = ci.HardwareReadbacks, ci.HardwareLightSamples
			if denoise {
				ci = renderlookdev.DenoiseCameraImage(sc.Built, cam, sz.W, sz.H, image.Rect(0, 0, sz.W, sz.H), ci)
			}
			var img = ci.ToneMap(sc.Built.Environment.ToneMap)
			if tonemap == rendercore.ToneMapFalseColor {
				img = renderpasses.FalseColorImage(renderpasses.LinearFromCameraImage(ci), sc.Built.Environment.ToneMap.Exposure)
			}
			if err := writePNGFile(out, img); err != nil {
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
			if err := writePNGFile(out, img); err != nil {
				return err
			}
			doc.File = out
			doc.PixelSHA256 = renderanime.PixelHash(img)
		}
		doc.deviceDoc = deviceDocOf(info)
		a.warnDevice(info)
		doc.MS = time.Since(t0).Milliseconds()
		if !asJSON {
			fmt.Fprintln(a.stdout, out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

type materialExportResult struct {
	result
	*authornormal.MaterialExportReport
}

// runMaterialExport is material -export: it writes the materials of one .glb as engine-native assets.
func runMaterialExport(a *app, set map[string]bool, exportStr, outDir, mtlxShader, shadingMapStr string, asJSON bool, args []string) error {
	if exportStr == "" {
		if set["out-dir"] {
			return usagef("-out-dir needs -export")
		}
		if set["shading-map"] {
			return usagef("-shading-map needs -export")
		}
		return usagef("-mtlx-shader needs -export mtlx")
	}
	for name := range set {
		if name != "export" && name != "out-dir" && name != "mtlx-shader" && name != "shading-map" && name != "json" {
			return usagef("-%s does not apply to -export", name)
		}
	}
	if len(args) != 1 || !strings.EqualFold(filepath.Ext(args[0]), ".glb") {
		return usagef("material -export takes one .glb model, got %d arguments", len(args))
	}
	var targets []string
	for e := range strings.SplitSeq(exportStr, ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e == "" {
			continue
		}
		if !slices.Contains(authornormal.MaterialExportTargets, e) {
			return usagef("-export %q: want one of %s", e, strings.Join(authornormal.MaterialExportTargets, ", "))
		}
		targets = append(targets, e)
	}
	if len(targets) == 0 {
		return usagef("-export names no engines")
	}
	if !slices.Contains(sceneexportmtlx.MtlxShaders, mtlxShader) {
		return usagef("-mtlx-shader must be %s, got %q", strings.Join(sceneexportmtlx.MtlxShaders, " or "), mtlxShader)
	}
	if set["mtlx-shader"] && !slices.Contains(targets, authornormal.MatExportMtlx) {
		return usagef("-mtlx-shader needs mtlx among the -export targets")
	}
	if outDir == "" {
		outDir = filepath.Join("out", sanitizeFilePart(strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0])))+"-materials")
	}
	var shadingMap []authornormal.ShadingMapRule
	if set["shading-map"] {
		var err error
		if shadingMap, err = authornormal.ParseShadingMap(shadingMapStr); err != nil {
			return usagef("-shading-map: %v", err)
		}
	}
	rep, err := authornormal.ExportMaterials(args[0], authornormal.MaterialExportOptions{Targets: targets, OutDir: outDir, MtlxShader: mtlxShader, ShadingMap: shadingMap})
	if err != nil {
		return err
	}
	doc := materialExportResult{result: result{Version: jsonVersion, Command: "material"}, MaterialExportReport: &rep}
	if !asJSON {
		for _, m := range rep.Materials {
			for _, as := range m.Assets {
				fmt.Fprintf(a.stdout, "%s\t%s\t%s\n", m.Name, as.Target, filepath.Join(outDir, filepath.FromSlash(as.File)))
			}
		}
		for _, n := range rep.Notes {
			fmt.Fprintf(a.stdout, "note: %s\n", n)
		}
		fmt.Fprintf(a.stdout, "material export: %d material(s) for %s, wrote %d file(s) to %s\n", len(rep.Materials), strings.Join(rep.Targets, ", "), len(rep.Written), outDir)
	}
	return a.finish(asJSON, &doc, &doc.result)
}

func buildMaterialStageYAML(shape, relMat string) string {
	matLine := ""
	if relMat != "" {
		matLine = fmt.Sprintf("\n        material: %q", relMat)
	}
	var objSpec string
	switch shape {
	case "box":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.5
        rotY: 0.55
        mesh: box%s`, matLine)
	case "torus":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.52
        rotX: 0.55
        rotY: 0.35%s
        csg:
          shape: torus
          radius: 0.36
          tubeRadius: 0.16
          segments: 48
          rings: 24`, matLine)
	case "cylinder":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.5%s
        csg:
          shape: cylinder
          radius: 0.44
          height: 1.0
          segments: 48`, matLine)
	case "capsule":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.55
        rotZ: 0.25
        scaleX: 0.65
        scaleY: 0.65
        scaleZ: 0.65
        mesh: capsule%s`, matLine)
	case "plane":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.55
        rotX: 0.85
        scaleX: 1.15
        scaleZ: 1.15
        mesh: plane%s`, matLine)
	default: // sphere
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.5%s
        csg:
          shape: sphere
          radius: 0.5
          segments: 48
          rings: 32`, matLine)
	}
	return fmt.Sprintf(`version: 4
name: MaterialPreview
environment:
  sky:
    kind: gradient
  ambientIntensity: 0.3
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.15
        posZ: 2.35
        rotX: -0.28
        camera:
          fov: 35
          current: true
      - id: plinth
        scaleX: 4
        scaleZ: 4
        mesh: plane
%s
`, objSpec)
}
