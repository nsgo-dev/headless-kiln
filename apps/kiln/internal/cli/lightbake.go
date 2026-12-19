package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneproctex"
)

var lightbakeCommand = &command{
	name:    "lightbake",
	args:    "<input.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Bake direct directional sun shadows and hemisphere sky/ground AO lightmap textures onto UV2",
	define:  defineLightbake,
}

type lightbakeResult struct {
	result
	Input      string `json:"input"`
	File       string `json:"file,omitempty"`
	AOFile     string `json:"aoFile,omitempty"`
	DirectFile string `json:"directFile,omitempty"`
	authormeshbook.LightmapBakeReport
}

func defineLightbake(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		aoOut        string
		directOut    string
		size         int
		autoUV2      bool
		sunDirStr    string
		sunColorStr  string
		sunIntensity float64
		sunAngle     float64
		samples      int
		skyColorStr  string
		groundStr    string
		aoSamples    int
		aoRadius     float64
		dilate       int
		linear       bool
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output lightmap PNG `file` (default out/<name>-lightmap.png)")
	fs.StringVar(&aoOut, "ao", "", "optional standalone grayscale ambient occlusion PNG `file`")
	fs.StringVar(&directOut, "direct", "", "optional standalone direct sun shadow map PNG `file`")
	fs.IntVar(&size, "size", authormeshbook.DefaultLightmapSize, fmt.Sprintf("square lightmap resolution in `pixels` (%d..%d)", authormeshbook.MinLightmapSize, authormeshbook.MaxLightmapSize))
	fs.BoolVar(&autoUV2, "auto-uv2", false, "generate non-overlapping UV2 (TEXCOORD_1) lightmap charts before baking")
	fs.StringVar(&sunDirStr, "sun-dir", "0.4,0.85,0.35", "world-space direction vector pointing toward the sun `x,y,z`")
	fs.StringVar(&sunColorStr, "sun-color", "#fff6e5", "direct sun light sRGB color `#rrggbb`")
	fs.Float64Var(&sunIntensity, "sun-intensity", authormeshbook.DefaultLightmapSunIntensity, "direct directional sun intensity `scale` (>= 0)")
	fs.Float64Var(&sunAngle, "sun-angle", authormeshbook.DefaultLightmapSunAngleDeg, "sun disc angular radius in `degrees` for soft shadow penumbras (0..45)")
	fs.IntVar(&samples, "samples", authormeshbook.DefaultLightmapSamples, "jittered shadow ray samples per texel `N` (1..256)")
	fs.StringVar(&skyColorStr, "sky-color", "#8eb4e6", "upper hemisphere sky sRGB color `#rrggbb`")
	fs.StringVar(&groundStr, "ground-color", "#3b352e", "lower hemisphere ground bounce sRGB color `#rrggbb`")
	fs.IntVar(&aoSamples, "ao-samples", authormeshbook.DefaultLightmapAOSamples, "cosine-weighted hemisphere AO/sky ray samples per texel `N` (0..256; 0 disables AO/hemisphere bounce)")
	fs.Float64Var(&aoRadius, "ao-radius", 0, "maximum AO ray distance in `units` (0 auto-computes 50% of scene bounding-box diagonal)")
	fs.IntVar(&dilate, "dilate", authormeshbook.DefaultLightmapDilate, "UV chart edge dilation radius in `pixels` (0..64)")
	fs.BoolVar(&linear, "linear", false, "write linear HDR-clamped RGB instead of sRGB-encoded PNG")
	fs.Int64Var(&seed, "seed", 1, "deterministic RNG `seed` for shadow and hemisphere sampling")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("lightbake takes one input mesh or scene file, got %d arguments", len(args))
		}
		inPath := args[0]

		if size < authormeshbook.MinLightmapSize || size > authormeshbook.MaxLightmapSize {
			return usagef("-size must be between %d and %d, got %d", authormeshbook.MinLightmapSize, authormeshbook.MaxLightmapSize, size)
		}
		sunDir, err := parseVec3CSV(sunDirStr)
		if err != nil {
			return usagef("-sun-dir: %v", err)
		}
		if sunDir[0]*sunDir[0]+sunDir[1]*sunDir[1]+sunDir[2]*sunDir[2] <= 1e-12 {
			return usagef("-sun-dir must be a non-zero vector")
		}
		sunColorSRGB, err := sceneproctex.ParseHexColorRGB(sunColorStr)
		if err != nil {
			return usagef("-sun-color: %v", err)
		}
		if math.IsNaN(sunIntensity) || math.IsInf(sunIntensity, 0) || sunIntensity < 0 {
			return usagef("-sun-intensity must be non-negative, got %v", sunIntensity)
		}
		if math.IsNaN(sunAngle) || math.IsInf(sunAngle, 0) || sunAngle < 0 || sunAngle > 45 {
			return usagef("-sun-angle must be between 0 and 45 degrees, got %v", sunAngle)
		}
		if samples < 1 || samples > 256 {
			return usagef("-samples must be between 1 and 256, got %d", samples)
		}
		skyColorSRGB, err := sceneproctex.ParseHexColorRGB(skyColorStr)
		if err != nil {
			return usagef("-sky-color: %v", err)
		}
		groundColorSRGB, err := sceneproctex.ParseHexColorRGB(groundStr)
		if err != nil {
			return usagef("-ground-color: %v", err)
		}
		if aoSamples < 0 || aoSamples > 256 {
			return usagef("-ao-samples must be between 0 and 256, got %d", aoSamples)
		}
		if math.IsNaN(aoRadius) || math.IsInf(aoRadius, 0) || aoRadius < 0 {
			return usagef("-ao-radius must be non-negative, got %v", aoRadius)
		}
		if dilate < 0 || dilate > 64 {
			return usagef("-dilate must be between 0 and 64, got %d", dilate)
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-lightmap.png")
		}
		if strings.ToLower(filepath.Ext(out)) != ".png" {
			return usagef("-o %q must end with .png", out)
		}
		if aoOut != "" && strings.ToLower(filepath.Ext(aoOut)) != ".png" {
			return usagef("-ao %q must end with .png", aoOut)
		}
		if directOut != "" && strings.ToLower(filepath.Ext(directOut)) != ".png" {
			return usagef("-direct %q must end with .png", directOut)
		}

		doc := lightbakeResult{
			result: result{Version: jsonVersion, Command: "lightbake"},
			Input:  inPath,
		}

		inScene, ids, err := loadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if diag.HasErrors(ids) || inScene == nil || inScene.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		res, err := authormeshbook.BakeLightmap(inScene.Built, authormeshbook.LightmapBakeOptions{
			Size:            size,
			AutoUV2:         autoUV2,
			SunDir:          sunDir,
			HasSunDir:       true,
			SunColor:        authormeshbook.SRGBToLinearRGB(sunColorSRGB),
			HasSunColor:     true,
			SunIntensity:    sunIntensity,
			HasSunIntensity: true,
			SunAngleDeg:     sunAngle,
			HasSunAngle:     true,
			Samples:         samples,
			SkyColor:        authormeshbook.SRGBToLinearRGB(skyColorSRGB),
			HasSkyColor:     true,
			GroundColor:     authormeshbook.SRGBToLinearRGB(groundColorSRGB),
			HasGroundColor:  true,
			AOSamples:       aoSamples,
			HasAOSamples:    true,
			AORadius:        aoRadius,
			Dilate:          dilate,
			HasDilate:       true,
			Linear:          linear,
			Seed:            seed,
			WantAO:          aoOut != "",
			WantDirect:      directOut != "",
		})
		if err != nil {
			return err
		}

		if err := writePNGFile(out, res.Lightmap); err != nil {
			return err
		}
		doc.File = out

		if aoOut != "" && res.AO != nil {
			if err := writePNGFile(aoOut, res.AO); err != nil {
				return err
			}
			doc.AOFile = aoOut
		}
		if directOut != "" && res.Direct != nil {
			if err := writePNGFile(directOut, res.Direct); err != nil {
				return err
			}
			doc.DirectFile = directOut
		}

		rep := res.Report
		rep.TexelCoveragePct = sig6(rep.TexelCoveragePct)
		rep.MinLuminance = sig6(rep.MinLuminance)
		rep.MeanLuminance = sig6(rep.MeanLuminance)
		rep.MaxLuminance = sig6(rep.MaxLuminance)
		rep.MeanAO = sig6(rep.MeanAO)
		rep.AORadius = sig6(rep.AORadius)
		doc.LightmapBakeReport = rep

		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "%s (%dx%d, %s, %d tris, %.1f%% coverage, %d dilated, %d rays, lum %.3f/%.3f/%.3f)\n",
				doc.File, rep.Size, rep.Size, rep.UVChannel, rep.TriangleCount,
				rep.TexelCoveragePct, rep.DilatedPixels, rep.RayCount,
				rep.MinLuminance, rep.MeanLuminance, rep.MaxLuminance)
			if doc.AOFile != "" {
				fmt.Fprintf(w, "  ao:     %s (mean=%.3f)\n", doc.AOFile, rep.MeanAO)
			}
			if doc.DirectFile != "" {
				fmt.Fprintf(w, "  direct: %s\n", doc.DirectFile)
			}
		})
	}
}
