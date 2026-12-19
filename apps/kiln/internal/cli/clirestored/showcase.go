package clirestored

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenemask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvaudit"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// showcaseCommand renders an ArtStation / Marmoset-style multi-panel game asset presentation and technical spec sheet.
var ShowcaseCommand = &cliassemble2.Command{
	Name:    "showcase",
	Args:    "<scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml | file.glb | file.gltf | file.obj | file.stl>",
	Summary: "Render a multi-panel game asset presentation and technical spec sheet",
	Define:  defineShowcase,
}

const (
	showcaseDefaultW = 1280
	showcaseDefaultH = 720
	showcaseMinW     = 160
	showcaseMinH     = 90
)

var (
	showcaseDefaultBackdrop = color.RGBA{R: 0x1c, G: 0x20, B: 0x28, A: 255}
	showcaseSheetBG         = color.RGBA{R: 0x12, G: 0x15, B: 0x1b, A: 255}
	showcaseStripBG         = color.RGBA{R: 0x0f, G: 0x12, B: 0x18, A: 255}
	showcaseUVPanelBG       = color.RGBA{R: 0x1a, G: 0x1d, B: 0x24, A: 255}
	showcaseLabelFG         = color.RGBA{R: 0xf2, G: 0xf5, B: 0xf9, A: 255}
	showcaseLabelBG         = color.RGBA{R: 0x10, G: 0x12, B: 0x18, A: 230}
	showcaseWireColor       = color.RGBA{R: 0x12, G: 0x16, B: 0x1e, A: 255}
)

type showcaseStats struct {
	Triangles    int                              `json:"triangles"`
	Vertices     int                              `json:"vertices"`
	Materials    int                              `json:"materials"`
	DrawCalls    int                              `json:"drawCalls"`
	Bones        int                              `json:"bones"`
	Morphs       int                              `json:"morphs,omitempty"`
	UVCoverage   float64                          `json:"uvCoverage"`
	ACMR         float64                          `json:"acmr"`
	QuadRatio    float64                          `json:"quadRatio,omitempty"`
	Bounds       *scenecore4.Box                  `json:"bounds,omitempty"`
	BoundsSize   [3]float64                       `json:"boundsSize"`
	TexelDensity *renderlookdev.TexelDensityStats `json:"texelDensity,omitempty"`
	Asset        *scenecore4.AssetStats           `json:"asset,omitempty"`
}

type ShowcaseResult struct {
	clicore.JSONResult
	Scene        string `json:"scene"`
	Target       string `json:"target,omitempty"`
	Title        string `json:"title,omitempty"`
	Output       string `json:"output,omitempty"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	StudioPreset string `json:"studioPreset"`
	Look         string `json:"look,omitempty"`
	Matcap       string `json:"matcap"`
	UVPanel      string `json:"uvPanel"`
	clicore.DeviceDoc
	GOARCH    string        `json:"goarch"`
	PixelHash string        `json:"pixelHash,omitempty"`
	Stats     showcaseStats `json:"stats"`
}

type showcaseLayout struct {
	W, H      int
	Gap       int
	StripH    int
	SpecScale int
	HeroRect  image.Rectangle
	TechRects [4]image.Rectangle
	StripRect image.Rectangle
	SpecLines []string
}

func defineShowcase(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	c := clicore.AddCommon(fs, true, true)
	c.Size = clicore.Size{W: showcaseDefaultW, H: showcaseDefaultH}
	sizeFlag := fs.Lookup("size")
	sizeFlag.Usage = "output showcase sheet size `WxH` (default 1280x720, min 160x90)"
	sizeFlag.DefValue = c.Size.String()
	fs.Var(&c.Vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&c.Vars.NoCache, "no-cache", false, clicore.NoCacheUsage)

	var (
		out           string
		title         string
		target        string
		studioPreset  string
		studioRotate  float64
		look          string
		matcap        string
		uvPanel       string
		targetTD      float64
		shadowOpacity float64
		bgColorStr    string
		probes        string
		isolateStr    string
		hideStr       string
	)
	fs.StringVar(&out, "o", "", "output presentation sheet PNG `file` (default out/<scene name>-showcase.png)")
	fs.StringVar(&title, "title", "", "optional header `title` stamped on the hero panel (defaults to the asset filename)")
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to frame instead of the whole scene")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPreset3Point, "studio lighting `preset`: 3-point, rembrandt, rim, product, outdoor, dramatic or flat")
	fs.Float64Var(&studioRotate, "studio-rotate", 0, "rotate the studio lighting rig around world Y in `degrees`")
	fs.StringVar(&look, "look", rendercore.LookNone, "contrast `look` for the hero panel: none, punchy, high-contrast, medium-high or low-contrast")
	fs.StringVar(&matcap, "matcap", renderlookdev.MatcapPearl, "MatCap `preset` (pearl, clay, chrome, normal) or PNG/JPEG sphere-map file for the lookdev panel")
	fs.StringVar(&uvPanel, "uv-panel", rendercore.ShadingTexelDensity, "UV check panel `mode`: texel-density or uv")
	fs.Float64Var(&targetTD, "target-texel-density", float64(rendercore.DefaultTargetTexelDensity), "target texel density in `px/m` for the texel-density panel")
	fs.Float64Var(&shadowOpacity, "shadow-catcher-opacity", float64(renderlookdev.DefaultShadowCatcherOpacity), "maximum shadow alpha in (0, 1] for the hero ground shadow catcher")
	fs.StringVar(&bgColorStr, "bg-color", "#1c2028", "hex `#rrggbb` studio backdrop colour for the hero and studio panels")
	fs.StringVar(&probes, "probes", "auto", "unbaked reflectionProbe and lightProbeGrid `mode`: auto or off")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")

	return func(args []string) error {
		if err := c.Validate(fs); err != nil {
			return err
		}
		if len(args) != 1 {
			return clicore.Usagef("showcase takes one scene or model file, got %d arguments", len(args))
		}
		if c.TSet && c.Anim == "" {
			return clicore.Usagef("-t needs -anim: without an animation nothing moves")
		}
		if c.Size.W < showcaseMinW || c.Size.H < showcaseMinH {
			return clicore.Usagef("-size must be at least %dx%d for showcase layout, got %s", showcaseMinW, showcaseMinH, c.Size.String())
		}
		preset, err := scenecore6.ParseStudioPreset(studioPreset)
		if err != nil {
			return clicore.Usagef("-studio-preset: %v", err)
		}
		parsedLook, err := rendercore.ParseLook(look)
		if err != nil {
			return clicore.Usagef("-look: %v", err)
		}
		matcap = strings.TrimSpace(matcap)
		if renderlookdev.IsMatcapPreset(matcap) {
			matcap = strings.ToLower(matcap)
		}
		if err := renderlookdev.ValidateMatcap(matcap); err != nil {
			return clicore.Usagef("-%v", err)
		}
		uvPanel = strings.ToLower(strings.TrimSpace(uvPanel))
		if uvPanel != rendercore.ShadingTexelDensity && uvPanel != rendercore.ShadingUV {
			return clicore.Usagef("-uv-panel must be texel-density or uv, got %q", uvPanel)
		}
		if targetTD <= 0 || math.IsNaN(targetTD) || math.IsInf(targetTD, 0) {
			return clicore.Usagef("-target-texel-density must be positive, got %v", targetTD)
		}
		if shadowOpacity <= 0 || shadowOpacity > 1 || math.IsNaN(shadowOpacity) || math.IsInf(shadowOpacity, 0) {
			return clicore.Usagef("-shadow-catcher-opacity must be in (0, 1], got %v", shadowOpacity)
		}
		bgCol := showcaseDefaultBackdrop
		if strings.TrimSpace(bgColorStr) != "" {
			bgCol, err = climesh.ParseHexColor(bgColorStr)
			if err != nil {
				return err
			}
		}
		probes = strings.ToLower(strings.TrimSpace(probes))
		if probes != "auto" && probes != "off" {
			return clicore.Usagef("-probes must be auto or off, got %q", probes)
		}

		scenePath := args[0]
		if err := clibakemaps.RequireModelVars(c.Vars, scenePath); err != nil {
			return err
		}
		if out == "" {
			out = filepath.Join("out", clicore.SceneBase(scenePath)+"-showcase.png")
		}
		heroTitle := strings.TrimSpace(title)
		if heroTitle == "" {
			heroTitle = clicore.SceneBase(scenePath)
		}

		in, err := cliassemble2.LoadRenderInputs(scenePath, c)
		if err != nil {
			return err
		}
		doc := ShowcaseResult{
			JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "showcase", BuildCache: in.BuildCache, Diagnostics: in.Ds},
			Scene:        scenePath,
			Target:       target,
			Title:        heroTitle,
			Width:        c.Size.W,
			Height:       c.Size.H,
			StudioPreset: preset,
			Matcap:       matcap,
			UVPanel:      uvPanel,
			GOARCH:       runtime.GOARCH,
		}
		if parsedLook != rendercore.LookNone {
			doc.Look = parsedLook
		}
		if diag.HasErrors(in.Ds) {
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}

		isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(in.Sc.Built, isoIDs, hideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreVis()

		defer scenecore7.ApplyStudioLightingWith(in.Sc.Built, scenecore3.StudioOptions{
			Preset:    preset,
			RotateDeg: studioRotate,
		})()

		if in.Clip != nil {
			t, err := c.PoseTime(in.Clip)
			if err != nil {
				return err
			}
			in.Clip.Pose(t)
		}

		bounds, ok, err := scenecore8.TargetBounds(in.Sc.Built, target)
		if err != nil {
			return clicore.Usagef("-target: %v", err)
		}
		if !ok {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(scenePath, nil, renderlookdev.Stats{}))
			return a.Finish(c.Json, &doc, &doc.JSONResult)
		}

		if probes == "auto" {
			var pOpts scenelighting.ProbeBakeOptions
			if a.ProbeBakeOpts != nil {
				pOpts = *a.ProbeBakeOpts
			}
			doc.Diagnostics = append(doc.Diagnostics, scenelighting.BakeProbes(in.Sc, pOpts)...)
			diag.Sort(doc.Diagnostics)
		}

		// Compute asset, topology, and bounds metrics up front so the bottom spec strip height is exact.
		assetStats := sceneprop.MeasureAsset(in.Sc)
		topoMap := sceneclothedit2.AnalyzeTopology(in.Sc)
		stats := buildShowcaseStats(assetStats, topoMap, bounds)

		// Compute layout (tentatively with UV coverage placeholder, then format final spec lines after UV render).
		prelimLines := formatShowcaseSpecLines(stats, c.Size.W)
		layout := computeShowcaseLayout(c.Size.W, c.Size.H, prelimLines)

		// Render UV0 layout panel and populate UV coverage.
		cellW, cellH := layout.TechRects[0].Dx(), layout.TechRects[0].Dy()
		uvSize := max(16, min(cellW, cellH))
		uvImg, uvStats, err := scenemask.RenderUVLayoutWithOptions(in.Sc, target, sceneuvaudit.UVLayoutOptions{
			Size:    uvSize,
			Channel: 0,
		})
		if err != nil {
			return fmt.Errorf("uv layout: %w", err)
		}
		stats.UVCoverage = aggregateUVCoverage(uvStats)
		layout.SpecLines = formatShowcaseSpecLines(stats, c.Size.W)

		// Build hero and technical panel cameras (3/4 view, or framing the requested -camera).
		heroW, heroH := layout.HeroRect.Dx(), layout.HeroRect.Dy()
		heroCam, err := showcaseCamera(in.Sc, c.Camera, bounds, float32(heroW)/float32(heroH))
		if err != nil {
			return err
		}
		techCam, err := showcaseCamera(in.Sc, c.Camera, bounds, float32(cellW)/float32(cellH))
		if err != nil {
			return err
		}

		// 1. Left Hero Panel: 3/4 lit beauty render with studio lighting, soft shadow catcher, backdrop & optional look.
		heroOpts := c.RenderOptions()
		heroOpts.W = heroW
		heroOpts.H = heroH
		heroOpts.Shading = rendercore.ShadingLit
		heroOpts.Transparent = true
		heroSess, err := renderanime.NewSession(in.Sc.Built, climesh.WithParticles(heroOpts, in.Clip))
		if err != nil {
			return err
		}
		c.PinDevice(heroSess.DeviceInfo())
		doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		a.WarnDevice(*c.Pinned)

		heroRaw, _, ferr := heroSess.Frame(heroCam)
		if closeErr := heroSess.Close(); closeErr != nil && ferr == nil {
			ferr = closeErr
		}
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			return fmt.Errorf("hero render: %w", ferr)
		}
		heroImg := cloneRGBA(heroRaw)
		renderlookdev.ApplyShadowCatcher(heroImg, in.Sc.Built, heroCam, renderlookdev.ShadowCatcherOptions{
			Opacity: float32(shadowOpacity),
			FullW:   heroW,
			FullH:   heroH,
		})
		mediacore.CompositeOverColor(heroImg, bgCol)
		rendercore.ApplyLookImage(heroImg, parsedLook)

		// 2. Right Panel 1: Clay + Quad Wireframe.
		clayOpts := c.RenderOptions()
		clayOpts.W = cellW
		clayOpts.H = cellH
		clayOpts.Shading = rendercore.ShadingClay
		clayOpts.Transparent = true
		claySess, err := renderanime.NewSession(in.Sc.Built, climesh.WithParticles(clayOpts, in.Clip))
		if err != nil {
			return err
		}
		clayRaw, _, ferr := claySess.Frame(techCam)
		if closeErr := claySess.Close(); closeErr != nil && ferr == nil {
			ferr = closeErr
		}
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			return fmt.Errorf("clay render: %w", ferr)
		}
		clayImg := cloneRGBA(clayRaw)
		mediacore.CompositeOverColor(clayImg, bgCol)
		renderlookdev.DrawWireframe(clayImg, in.Sc.Built, techCam, renderlookdev.WireframeOptions{
			Color: showcaseWireColor,
			Quads: true,
		})

		// 3. Right Panel 2: MatCap Lookdev.
		matcapImg, _ := renderlookdev.RenderMatcap(in.Sc.Built, techCam, cellW, cellH, image.Rectangle{}, matcap)

		// 4. Right Panel 3: Texel Density or UV Checker.
		var uvCheckImg *image.RGBA
		uvCheckLabel := "TEXEL DENSITY"
		if uvPanel == rendercore.ShadingTexelDensity {
			var td renderlookdev.TexelDensityStats
			uvCheckImg, td, _ = renderlookdev.RenderTexelDensity(in.Sc.Built, techCam, cellW, cellH, image.Rectangle{}, float32(targetTD), 0)
			stats.TexelDensity = &td
		} else {
			uvCheckImg, _ = renderlookdev.RenderUVChecker(in.Sc.Built, techCam, cellW, cellH, image.Rectangle{})
			uvCheckLabel = "UV CHECKER"
		}

		// 5. Right Panel 4: UV0 Layout centered inside cellW x cellH.
		uvPanelImg := image.NewRGBA(image.Rect(0, 0, cellW, cellH))
		fillRGBA(uvPanelImg, uvPanelImg.Rect, showcaseUVPanelBG)
		uvOX := (cellW - uvImg.Bounds().Dx()) / 2
		uvOY := (cellH - uvImg.Bounds().Dy()) / 2
		blitRGBA(uvPanelImg, uvImg, uvOX, uvOY)

		// Compose final presentation sheet.
		matcapLabel := "MATCAP"
		if renderlookdev.IsMatcapPreset(matcap) {
			matcapLabel = "MATCAP " + strings.ToUpper(matcap)
		}
		sheet := composeShowcaseSheet(
			layout,
			heroImg,
			[4]*image.RGBA{clayImg, matcapImg, uvCheckImg, uvPanelImg},
			strings.ToUpper(heroTitle),
			[4]string{"CLAY + WIRE", matcapLabel, uvCheckLabel, "UV0 LAYOUT"},
		)

		if err := climesh.WritePNGFile(out, sheet); err != nil {
			return err
		}
		doc.Output = out
		doc.PixelHash = renderanime.PixelHash(sheet)
		doc.Stats = stats
		if !c.Json {
			fmt.Fprintln(a.Stdout, out)
		}
		return a.Finish(c.Json, &doc, &doc.JSONResult)
	}
}

func showcaseCamera(sc *sceneclothedit1.Scene, camFlag string, bounds math3d.AABB, aspect float32) (*scene3d.Camera, error) {
	if camFlag != "" && sc != nil && sc.Built != nil {
		if cam, ok := sc.Built.ActiveCamera(aspect); ok && cam != nil {
			return scenecore8.FrameCameraOn(cam, bounds, aspect), nil
		}
	}
	return scenecore7.ViewCamera(bounds, scenecore4.ViewIso, aspect)
}

func buildShowcaseStats(asset *scenecore4.AssetStats, topo map[string]scenetopology.TopologyInfo, bounds math3d.AABB) showcaseStats {
	sz := bounds.Size()
	st := showcaseStats{
		Bounds: &scenecore4.Box{
			Min: scenecore2.Vec{round4f64(float64(bounds.Min.X)), round4f64(float64(bounds.Min.Y)), round4f64(float64(bounds.Min.Z))},
			Max: scenecore2.Vec{round4f64(float64(bounds.Max.X)), round4f64(float64(bounds.Max.Y)), round4f64(float64(bounds.Max.Z))},
		},
		BoundsSize: [3]float64{round4f64(float64(sz.X)), round4f64(float64(sz.Y)), round4f64(float64(sz.Z))},
		Asset:      asset,
	}
	if asset != nil {
		st.Triangles = asset.Triangles
		st.Vertices = asset.Vertices
		st.Materials = asset.Materials
		st.DrawCalls = asset.DrawCalls
		st.Bones = asset.Bones
		st.Morphs = asset.Morphs
	}
	if len(topo) > 0 {
		keys := make([]string, 0, len(topo))
		for k := range topo {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		var (
			totalTris int
			acmrSum   float64
			quadSum   float64
		)
		for _, k := range keys {
			ti := topo[k]
			if ti.GameTopology == nil || ti.Triangles <= 0 {
				continue
			}
			totalTris += ti.Triangles
			acmrSum += ti.GameTopology.ACMR * float64(ti.Triangles)
			quadSum += ti.GameTopology.QuadRatio * float64(ti.Triangles)
		}
		if totalTris > 0 {
			st.ACMR = round4f64(acmrSum / float64(totalTris))
			st.QuadRatio = round4f64(quadSum / float64(totalTris))
		}
	}
	return st
}

func aggregateUVCoverage(uvStats map[string]sceneuvaudit.UVObjectStats) float64 {
	if len(uvStats) == 0 {
		return 0
	}
	keys := make([]string, 0, len(uvStats))
	for k := range uvStats {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var (
		totalTris int
		covSum    float64
	)
	for _, k := range keys {
		u := uvStats[k]
		if !u.HasUV || u.Triangles <= 0 {
			continue
		}
		totalTris += u.Triangles
		covSum += u.Coverage * float64(u.Triangles)
	}
	if totalTris == 0 {
		return 0
	}
	cov := covSum / float64(totalTris)
	if cov > 1 {
		cov = 1
	}
	return round4f64(cov)
}

func formatShowcaseSpecLines(st showcaseStats, width int) []string {
	boundsStr := fmt.Sprintf("%.2fX%.2fX%.2fM", st.BoundsSize[0], st.BoundsSize[1], st.BoundsSize[2])
	partA := fmt.Sprintf("TRIS:%d | VERTS:%d | MATS:%d | DRAWS:%d", st.Triangles, st.Vertices, st.Materials, st.DrawCalls)
	partB := fmt.Sprintf("UV:%.1f%% | ACMR:%.2f | BONES:%d | BOUNDS:%s", st.UVCoverage*100, st.ACMR, st.Bones, boundsStr)
	full := partA + " | " + partB
	scale := showcaseSpecScale(width)
	// 3x5 font with 1px gap = 4*scale px per character, plus padding.
	if len(full)*4*scale+16 <= width {
		return []string{full}
	}
	return []string{partA, partB}
}

func showcaseSpecScale(width int) int {
	if width >= 1000 {
		return 2
	}
	return 1
}

func computeShowcaseLayout(w, h int, specLines []string) showcaseLayout {
	gap := 2
	if w >= 640 {
		gap = 4
	}
	specScale := showcaseSpecScale(w)
	lineH := 5*specScale + max(2, specScale*2)*2
	nLines := max(1, len(specLines))
	stripH := nLines*lineH + 4
	if stripH > h/3 {
		stripH = h / 3
	}

	usableH := h - stripH - 2*gap
	cellH := max(16, (usableH-gap)/2)
	heroH := 2*cellH + gap
	// Absorb any 1px rounding remainder into the bottom spec strip so panels align flush.
	stripH = h - heroH - 2*gap

	usableW := w - 3*gap
	rightTarget := usableW * 40 / 100
	cellW := max(16, (rightTarget-gap)/2)
	rightW := 2*cellW + gap
	heroW := usableW - rightW

	heroRect := image.Rect(gap, gap, gap+heroW, gap+heroH)
	rightX := heroRect.Max.X + gap
	topY := gap
	botY := topY + cellH + gap
	techRects := [4]image.Rectangle{
		image.Rect(rightX, topY, rightX+cellW, topY+cellH),
		image.Rect(rightX+cellW+gap, topY, rightX+2*cellW+gap, topY+cellH),
		image.Rect(rightX, botY, rightX+cellW, botY+cellH),
		image.Rect(rightX+cellW+gap, botY, rightX+2*cellW+gap, botY+cellH),
	}
	stripRect := image.Rect(0, h-stripH, w, h)

	return showcaseLayout{
		W:         w,
		H:         h,
		Gap:       gap,
		StripH:    stripH,
		SpecScale: specScale,
		HeroRect:  heroRect,
		TechRects: techRects,
		StripRect: stripRect,
		SpecLines: specLines,
	}
}

func composeShowcaseSheet(layout showcaseLayout, hero *image.RGBA, tech [4]*image.RGBA, heroTitle string, techLabels [4]string) *image.RGBA {
	sheet := image.NewRGBA(image.Rect(0, 0, layout.W, layout.H))
	fillRGBA(sheet, sheet.Rect, showcaseSheetBG)

	// Blit hero panel.
	blitRGBA(sheet, hero, layout.HeroRect.Min.X, layout.HeroRect.Min.Y)
	heroScale := max(1, min(layout.HeroRect.Dx()/260, layout.HeroRect.Dy()/180))
	if heroTitle != "" {
		mediacore.DrawLabel(sheet, image.Pt(layout.HeroRect.Min.X+6, layout.HeroRect.Min.Y+6), heroTitle, heroScale, showcaseLabelFG, showcaseLabelBG)
	}

	// Blit 2x2 technical panels and stamp labels.
	cellScale := max(1, min(layout.TechRects[0].Dx()/160, layout.TechRects[0].Dy()/120))
	for i := range 4 {
		r := layout.TechRects[i]
		blitRGBA(sheet, tech[i], r.Min.X, r.Min.Y)
		if techLabels[i] != "" {
			mediacore.DrawLabel(sheet, image.Pt(r.Min.X+4, r.Min.Y+4), techLabels[i], cellScale, showcaseLabelFG, showcaseLabelBG)
		}
	}

	// Bottom spec strip with crisp bitmap-font technical readout.
	fillRGBA(sheet, layout.StripRect, showcaseStripBG)
	// Subtle 1px top divider line along the spec strip.
	fillRGBA(sheet, image.Rect(0, layout.StripRect.Min.Y, layout.W, layout.StripRect.Min.Y+1), color.RGBA{R: 0x2c, G: 0x33, B: 0x42, A: 255})
	lineH := 5*layout.SpecScale + max(2, layout.SpecScale*2)*2
	totalTextH := len(layout.SpecLines) * lineH
	startY := layout.StripRect.Min.Y + max(1, (layout.StripRect.Dy()-totalTextH)/2)
	for i, line := range layout.SpecLines {
		mediacore.DrawLabel(sheet, image.Pt(layout.Gap+2, startY+i*lineH), line, layout.SpecScale, showcaseLabelFG, showcaseStripBG)
	}

	return sheet
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	if src == nil {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	cp := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	b := src.Bounds()
	for y := range b.Dy() {
		srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
		dstOff := cp.PixOffset(0, y)
		copy(cp.Pix[dstOff:dstOff+b.Dx()*4], src.Pix[srcOff:srcOff+b.Dx()*4])
	}
	return cp
}

func fillRGBA(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		off := dst.PixOffset(r.Min.X, y)
		for x := 0; x < r.Dx(); x++ {
			dst.Pix[off+4*x+0] = c.R
			dst.Pix[off+4*x+1] = c.G
			dst.Pix[off+4*x+2] = c.B
			dst.Pix[off+4*x+3] = c.A
		}
	}
}

func blitRGBA(dst, src *image.RGBA, ox, oy int) {
	if dst == nil || src == nil {
		return
	}
	sb := src.Bounds()
	dr := image.Rect(ox, oy, ox+sb.Dx(), oy+sb.Dy()).Intersect(dst.Rect)
	if dr.Empty() {
		return
	}
	for y := dr.Min.Y; y < dr.Max.Y; y++ {
		sy := sb.Min.Y + (y - oy)
		sx := sb.Min.X + (dr.Min.X - ox)
		srcOff := src.PixOffset(sx, sy)
		dstOff := dst.PixOffset(dr.Min.X, y)
		copy(dst.Pix[dstOff:dstOff+dr.Dx()*4], src.Pix[srcOff:srcOff+dr.Dx()*4])
	}
}

func round4f64(v float64) float64 {
	return math.Round(v*1e4) / 1e4
}
