package climatops

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var LightbakeCommand = &cliassemble2.Command{
	Name:    "lightbake",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Bake direct directional sun shadows and hemisphere sky/ground AO lightmap textures onto UV2",
	Note:    "It lights the model with its own -sun-*, -sky-color and -ground-color flags, never with the lights of a scene. To bake a scene's own lights use kiln bake for lightmaps and light probes, or kiln vbake for vertex colors.",
	Define:  defineLightbake,
}

type LightbakeResult struct {
	clicore.JSONResult
	Input      string `json:"input"`
	File       string `json:"file,omitempty"`
	AOFile     string `json:"aoFile,omitempty"`
	DirectFile string `json:"directFile,omitempty"`
	// GLBFile is the -glb model carrying its UV2 set and the lightmap.
	GLBFile string `json:"glbFile,omitempty"`
	// OverlayFile is the -leak-overlay debug image of the leak findings.
	OverlayFile string `json:"overlayFile,omitempty"`
	authormeshbook.LightmapBakeReport
}

func defineLightbake(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		aoOut        string
		directOut    string
		glbOut       string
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
		stitchSeams  bool
		checkLeaks   bool
		fixLeaks     bool
		overlayOut   string
		leakDistance float64
		texelsPerU   float64
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output lightmap PNG `file` (default out/<name>-lightmap.png)")
	fs.StringVar(&aoOut, "ao", "", "optional standalone grayscale ambient occlusion PNG `file`")
	fs.StringVar(&directOut, "direct", "", "optional standalone direct sun shadow map PNG `file`")
	fs.StringVar(&glbOut, "glb", "", "also write the model with its UV2 (TEXCOORD_1) set and the lightmap embedded on every material as MOZ_lightmap to GLB `file`")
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
	fs.BoolVar(&stitchSeams, "stitch-seams", false, "blend the texels along UV seams of smooth surfaces so both sides light alike, then dilate the gutters again")
	fs.BoolVar(&checkLeaks, "leaks", false, "report texels sampling inside geometry, texels straddling occluders, overlapping charts and under-sampled charts")
	fs.BoolVar(&fixLeaks, "fix-leaks", false, "move the samples of texels inside geometry out to the nearest outside face, or fill them from valid neighbours (implies -leaks)")
	fs.StringVar(&overlayOut, "leak-overlay", "", "write the lightmap with each texel's leak finding drawn over it to PNG `file` (implies -leaks)")
	fs.Float64Var(&leakDistance, "leak-distance", 0, "ray length in world `units` within which a back face makes a texel's sample inside geometry (0 picks 10% of the scene diagonal)")
	fs.Float64Var(&texelsPerU, "texels-per-unit", 0, "target lightmap texel density `N` for the under-sampled chart check (0 uses the area-weighted median of the charts)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("lightbake takes one input mesh or scene file, got %d arguments", len(args))
		}
		inPath := args[0]

		if size < authormeshbook.MinLightmapSize || size > authormeshbook.MaxLightmapSize {
			return clicore.Usagef("-size must be between %d and %d, got %d", authormeshbook.MinLightmapSize, authormeshbook.MaxLightmapSize, size)
		}
		sunDir, err := clispatial.ParseVec3CSV(sunDirStr)
		if err != nil {
			return clicore.Usagef("-sun-dir: %v", err)
		}
		if sunDir[0]*sunDir[0]+sunDir[1]*sunDir[1]+sunDir[2]*sunDir[2] <= 1e-12 {
			return clicore.Usagef("-sun-dir must be a non-zero vector")
		}
		sunColorSRGB, err := sceneproctex.ParseHexColorRGB(sunColorStr)
		if err != nil {
			return clicore.Usagef("-sun-color: %v", err)
		}
		if math.IsNaN(sunIntensity) || math.IsInf(sunIntensity, 0) || sunIntensity < 0 {
			return clicore.Usagef("-sun-intensity must be non-negative, got %v", sunIntensity)
		}
		if math.IsNaN(sunAngle) || math.IsInf(sunAngle, 0) || sunAngle < 0 || sunAngle > 45 {
			return clicore.Usagef("-sun-angle must be between 0 and 45 degrees, got %v", sunAngle)
		}
		if samples < 1 || samples > 256 {
			return clicore.Usagef("-samples must be between 1 and 256, got %d", samples)
		}
		skyColorSRGB, err := sceneproctex.ParseHexColorRGB(skyColorStr)
		if err != nil {
			return clicore.Usagef("-sky-color: %v", err)
		}
		groundColorSRGB, err := sceneproctex.ParseHexColorRGB(groundStr)
		if err != nil {
			return clicore.Usagef("-ground-color: %v", err)
		}
		if aoSamples < 0 || aoSamples > 256 {
			return clicore.Usagef("-ao-samples must be between 0 and 256, got %d", aoSamples)
		}
		if math.IsNaN(aoRadius) || math.IsInf(aoRadius, 0) || aoRadius < 0 {
			return clicore.Usagef("-ao-radius must be non-negative, got %v", aoRadius)
		}
		if dilate < 0 || dilate > 64 {
			return clicore.Usagef("-dilate must be between 0 and 64, got %d", dilate)
		}
		if math.IsNaN(leakDistance) || math.IsInf(leakDistance, 0) || leakDistance < 0 {
			return clicore.Usagef("-leak-distance must be non-negative, got %v", leakDistance)
		}
		if math.IsNaN(texelsPerU) || math.IsInf(texelsPerU, 0) || texelsPerU < 0 {
			return clicore.Usagef("-texels-per-unit must be non-negative, got %v", texelsPerU)
		}
		if overlayOut != "" && strings.ToLower(filepath.Ext(overlayOut)) != ".png" {
			return clicore.Usagef("-leak-overlay %q must end with .png", overlayOut)
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-lightmap.png")
		}
		if strings.ToLower(filepath.Ext(out)) != ".png" {
			return clicore.Usagef("-o %q must end with .png", out)
		}
		if aoOut != "" && strings.ToLower(filepath.Ext(aoOut)) != ".png" {
			return clicore.Usagef("-ao %q must end with .png", aoOut)
		}
		if directOut != "" && strings.ToLower(filepath.Ext(directOut)) != ".png" {
			return clicore.Usagef("-direct %q must end with .png", directOut)
		}
		if glbOut != "" && strings.ToLower(filepath.Ext(glbOut)) != ".glb" {
			return clicore.Usagef("-glb %q must end with .glb", glbOut)
		}

		doc := LightbakeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lightbake"},
			Input:      inPath,
		}

		inScene, ids, err := climesh.LoadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if diag.HasErrors(ids) || inScene == nil || inScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if n := len(inScene.Built.Lights); n > 0 {
			ids := make([]string, 0, n)
			for _, l := range inScene.Built.Lights {
				if l.Object != "" && !slices.Contains(ids, l.Object) {
					ids = append(ids, l.Object)
				}
			}
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake, File: inPath,
				Message: fmt.Sprintf("the scene's own lights are not baked (%s): lightbake lights it with the sun and sky of its flags", strings.Join(ids, ", ")),
				Fix:     "bake the scene's lights with kiln bake (lightmaps) or kiln vbake (vertex colors), or set the sun and sky with -sun-dir, -sun-color, -sun-intensity, -sky-color and -ground-color",
			})
		}

		if glbOut != "" && !autoUV2 && !lightbakeHasUV2(inScene.Built) {
			return clicore.Usagef("-glb needs a TEXCOORD_1 (UV2) set on every visible mesh of %s to map the lightmap onto; pass -auto-uv2 to generate one", inPath)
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
			StitchSeams:     stitchSeams,
			CheckLeaks:      checkLeaks,
			FixLeaks:        fixLeaks,
			LeakDistance:    leakDistance,
			TexelsPerUnit:   texelsPerU,
			WantOverlay:     overlayOut != "",
		})
		if err != nil {
			return err
		}

		if err := climesh.WritePNGFile(out, res.Lightmap); err != nil {
			return err
		}
		doc.File = out

		if aoOut != "" && res.AO != nil {
			if err := climesh.WritePNGFile(aoOut, res.AO); err != nil {
				return err
			}
			doc.AOFile = aoOut
		}
		if directOut != "" && res.Direct != nil {
			if err := climesh.WritePNGFile(directOut, res.Direct); err != nil {
				return err
			}
			doc.DirectFile = directOut
		}

		if glbOut != "" {
			if err := writeLightbakeGLB(glbOut, inScene.Built, res, linear); err != nil {
				return err
			}
			doc.GLBFile = glbOut
		}

		if overlayOut != "" && res.Overlay != nil {
			if err := climesh.WritePNGFile(overlayOut, res.Overlay); err != nil {
				return err
			}
			doc.OverlayFile = overlayOut
		}

		rep := res.Report
		if s := rep.Seams; s != nil {
			s.MaxErrorBefore = clispatial.Sig6(s.MaxErrorBefore)
			s.MaxErrorAfter = clispatial.Sig6(s.MaxErrorAfter)
			s.RMSErrorBefore = clispatial.Sig6(s.RMSErrorBefore)
			s.RMSErrorAfter = clispatial.Sig6(s.RMSErrorAfter)
		}
		if l := rep.Leaks; l != nil {
			l.LeakDistance = clispatial.Sig6(l.LeakDistance)
			l.TargetTexelsPerUnit = clispatial.Sig6(l.TargetTexelsPerUnit)
			for mi := range l.Meshes {
				for ci := range l.Meshes[mi].Findings {
					c := &l.Meshes[mi].Findings[ci]
					c.TexelsPerUnit = clispatial.Sig6(c.TexelsPerUnit)
				}
			}
			doc.Diagnostics = append(doc.Diagnostics, authormeshbook.LightmapLeakFindings(inPath, l)...)
		}
		rep.TexelCoveragePct = clispatial.Sig6(rep.TexelCoveragePct)
		rep.MinLuminance = clispatial.Sig6(rep.MinLuminance)
		rep.MeanLuminance = clispatial.Sig6(rep.MeanLuminance)
		rep.MaxLuminance = clispatial.Sig6(rep.MaxLuminance)
		rep.MeanAO = clispatial.Sig6(rep.MeanAO)
		rep.AORadius = clispatial.Sig6(rep.AORadius)
		doc.LightmapBakeReport = rep

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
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
			if doc.GLBFile != "" {
				fmt.Fprintf(w, "  glb:    %s (%s)\n", doc.GLBFile, sceneexportglb.LightmapExtension)
			}
			if s := rep.Seams; s != nil {
				fmt.Fprintf(w, "  seams:  %d edges, %d texels stitched, max error %.4g -> %.4g\n", s.Edges, s.Texels, s.MaxErrorBefore, s.MaxErrorAfter)
			}
			if l := rep.Leaks; l != nil {
				fmt.Fprintf(w, "  leaks:  %d inside (%d pushed, %d filled), %d straddling, %d overlapping, %d under-sampled charts\n",
					l.InsideTexels, l.PushedTexels, l.FilledTexels, l.StraddleTexels, l.OverlapTexels, l.UndersampledCharts)
			}
			if doc.OverlayFile != "" {
				fmt.Fprintf(w, "  overlay: %s\n", doc.OverlayFile)
			}
		})
	}
}

// lightbakeHasUV2 reports whether every visible mesh part BakeLightmap reads has a TEXCOORD_1 (UV2) set, so the baked lightmap maps onto the model it is written into.
func lightbakeHasUV2(built *scenemodel.Built) bool {
	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !authormeshbook.LbNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			if n := len(d.Parts[pi].Mesh.Positions); n >= 3 && len(d.Parts[pi].Mesh.UV2s) != n {
				return false
			}
		}
	}
	return true
}

// writeLightbakeGLB writes built, with the UV2 set the bake used, to path as a GLB whose materials carry the baked lightmap on texCoord 1 at intensity 1.
func writeLightbakeGLB(path string, built *scenemodel.Built, res authormeshbook.LightmapBakeResult, linear bool) error {
	// glTF numbers texture coordinate sets from 0, so NSGo Game's exporter writes TEXCOORD_1 only beside a TEXCOORD_0; a part with UV2 but no UVs gets the UV2 set as its UVs too, as -auto-uv2 does.
	for _, d := range built.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if n := len(m.Positions); len(m.UV2s) == n && len(m.UVs) != n {
				m.UVs = append(m.UVs[:0:0], m.UV2s...)
			}
		}
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(built, 30)
	for _, c := range clips {
		anims = append(anims, c.Animation)
	}
	glb, _, err := sceneexportglb.ExportGLB(built, anims)
	if err != nil {
		return fmt.Errorf("lightbake -glb: %w", err)
	}
	var pngBuf bytes.Buffer
	if err := mediaexr.EncodePNG(&pngBuf, res.Lightmap); err != nil {
		return fmt.Errorf("lightbake -glb: %w", err)
	}
	encoding := "srgb"
	if linear {
		encoding = "linear"
	}
	if glb, err = sceneexportglb.AttachLightmap(glb, pngBuf.Bytes(), 1, encoding); err != nil {
		return fmt.Errorf("lightbake -glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, glb)
}
