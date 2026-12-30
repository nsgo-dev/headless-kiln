package clidraw

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaappicon"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediastoreart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"golang.org/x/image/font/gofont/gobold"
)

// StoreartCommand renders the store capsule art Steam, itch.io and Google Play require, and Steam's Community items, from a scene or model and a logo.
var StoreartCommand = &cliassemble2.Command{
	Name:    "storeart",
	Args:    "<model" + clicore.ModelArgExts + " | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>",
	Summary: "Render store capsule art: Steam's header, small, main and vertical capsules, page background, library capsule, hero and logo, Steam Community trading cards, profile backgrounds, emoticons, badges and icons, itch.io's cover and Google Play's feature graphic, at their exact sizes with the logo inside each safe area, a manifest and store rule warnings",
	Define:  defineStoreart,
}

// StoreartResult is kiln storeart's -json document.
type StoreartResult struct {
	clicore.JSONResult
	Input      string                `json:"input"`
	OutDir     string                `json:"outDir,omitempty"`
	Manifest   string                `json:"manifest,omitempty"`
	Preview    string                `json:"preview,omitempty"`
	Background string                `json:"background"`
	Renders    []mediastoreart.Plan  `json:"renders,omitempty"`
	Assets     []mediastoreart.Entry `json:"assets,omitempty"`
	clicore.DeviceDoc
	GOARCH string `json:"goarch"`
}

// storeartScene is the -bg value that keeps the scene's own environment behind the subject.
const storeartScene = "scene"

func defineStoreart(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir       string
		logoPath     string
		title        string
		fontPath     string
		titleColor   string
		titleOutline string
		preview      string
		bgSpec       string
		stores       string
		cards        int
		scale        float64
		yaw          float64
		pitch        float64
		fov          float64
		studioPreset string
		studioRotate float64
		ss           int
		msaa         int
		device       string
		target       string
		isolateStr   string
		hideStr      string
		assetRoot    string
		vars         clicore.ModelVars
		jsonOut      bool
	)
	fs.StringVar(&outDir, "o", "", "output `directory` (default out/<name>-storeart)")
	fs.StringVar(&logoPath, "logo", "", "the game's logo, a PNG with a transparent background (or a JPEG), trimmed to its visible pixels")
	fs.StringVar(&title, "title", "", "draw the logo from this `text` when there is no -logo")
	fs.StringVar(&fontPath, "font", "", "TrueType or OpenType `file` for -title (default Go Bold)")
	fs.StringVar(&titleColor, "title-color", "#ffffff", "hex `#rrggbb` fill of the -title letters")
	fs.StringVar(&titleOutline, "title-outline", "#14181f", "hex `#rrggbb` edge around the -title letters")
	fs.StringVar(&preview, "preview", "", "also write a PNG `sheet` of every asset with its safe area outlined")
	fs.StringVar(&bgSpec, "bg", storeartScene, "background `spec`: scene (the scene's own environment, rendered from each framing camera), a #rrggbb colour, #top,#bottom for a vertical gradient, or a PNG or JPEG image cropped to cover, behind the subject lit by -studio-preset")
	fs.StringVar(&stores, "stores", mediastoreart.DefaultStores, "comma-separated `stores` to render: steam, steam-community (Steam's trading cards, profile backgrounds, emoticons, badges and app and shortcut icons), itch and play")
	fs.IntVar(&cards, "cards", mediastoreart.DefaultCards, fmt.Sprintf("trading cards `N` (%d-%d) for -stores steam-community, each from a camera turned further around the subject", mediastoreart.MinCards, mediastoreart.MaxCards))
	fs.Float64Var(&scale, "scale", 1, "key art render resolution as a `fraction` (0.05-1) of what the largest asset needs; outputs keep their exact sizes")
	fs.Float64Var(&yaw, "yaw", 30, "camera azimuth angle in `degrees` around world Y")
	fs.Float64Var(&pitch, "pitch", 12, "camera elevation angle in `degrees` (-89 to 89)")
	fs.Float64Var(&fov, "fov", 35, "vertical field of view in `degrees` (10-90)")
	fs.StringVar(&studioPreset, "studio-preset", "", "studio lighting `preset` (product, 3-point, rembrandt, rim, outdoor, dramatic or flat); default product with a colour or image -bg, and the scene's own lights with -bg scene")
	fs.Float64Var(&studioRotate, "studio-rotate", 0, "rotate the studio lighting rig around world Y in `degrees`")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", clicore.MaxSS))
	fs.IntVar(&msaa, "msaa", 0, "multisample count `N`, 0 (4 for a model file, the scene's own for a scene), 1 or 4")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.StringVar(&target, "target", "", "object `id` (and descendants) to frame as the subject instead of the whole scene; a scene with a ground or sky needs it")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.StringVar(&assetRoot, "asset-root", "", clicore.AssetRootUsage)
	fs.Var(&vars.Params, "param", clicore.ParamUsage)
	fs.BoolVar(&vars.NoCache, "no-cache", false, clicore.NoCacheUsage)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("storeart takes one model or scene file, got %d arguments", len(args))
		}
		for _, f := range []struct {
			name   string
			v      float64
			lo, hi float64
		}{{"-yaw", yaw, math.Inf(-1), math.Inf(1)}, {"-studio-rotate", studioRotate, math.Inf(-1), math.Inf(1)}, {"-pitch", pitch, -89, 89}, {"-fov", fov, 10, 90}, {"-scale", scale, 0.05, 1}} {
			if math.IsNaN(f.v) || math.IsInf(f.v, 0) || f.v < f.lo || f.v > f.hi {
				return clicore.Usagef("%s must be finite and between %v and %v, got %v", f.name, f.lo, f.hi, f.v)
			}
		}
		if ss < 1 || ss > clicore.MaxSS {
			return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, ss)
		}
		if msaa != 0 && msaa != 1 && msaa != 4 {
			return clicore.Usagef("-msaa must be 0, 1 or 4, got %d", msaa)
		}
		if cards < mediastoreart.MinCards || cards > mediastoreart.MaxCards {
			return clicore.Usagef("-cards must be between %d and %d, as Steam requires, got %d", mediastoreart.MinCards, mediastoreart.MaxCards, cards)
		}
		specs, err := mediastoreart.ParseStores(stores, cards)
		if err != nil {
			return clicore.Usagef("-stores: %v", err)
		}
		sceneBG := strings.EqualFold(strings.TrimSpace(bgSpec), storeartScene)
		var bg mediaappicon.Background
		if !sceneBG {
			if bg, err = mediaappicon.ParseBackground(bgSpec); err != nil {
				return clicore.Usagef("-bg: %v", err)
			}
			if bg.Kind == mediaappicon.None {
				return clicore.Usagef("-bg: store art is opaque: use scene, a colour, a gradient or an image")
			}
		}
		preset := studioPreset
		if preset != "" || !sceneBG {
			if preset == "" {
				preset = scenecore3.StudioPresetProduct
			}
			if preset, err = scenecore6.ParseStudioPreset(preset); err != nil {
				return clicore.Usagef("-studio-preset: %v", err)
			}
		}
		if logoPath != "" && title != "" {
			return clicore.Usagef("-logo and -title both draw the logo: pass one")
		}
		fill, err := climesh.ParseNamedHexColor("-title-color", titleColor)
		if err != nil {
			return err
		}
		edge, err := climesh.ParseNamedHexColor("-title-outline", titleOutline)
		if err != nil {
			return err
		}
		logo, err := storeartLogo(logoPath, title, fontPath, fill, edge)
		if err != nil {
			return err
		}
		parsedDevice, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		inputPath := args[0]
		if err := clibakemaps.RequireModelVars(vars, inputPath); err != nil {
			return err
		}
		if outDir == "" {
			outDir = filepath.Join("out", clicore.SceneBase(inputPath)+"-storeart")
		}
		plans := mediastoreart.PlanRenders(specs, scale, mediastoreart.DefaultMaxPixels)

		c := &clicore.Common{
			AssetRoot: assetRoot,
			Size:      clicore.Size{W: plans[0].W, H: plans[0].H},
			Ss:        ss,
			Msaa:      msaa,
			Fxaa:      "auto",
			FxaaMode:  rendercore.FXAAAuto,
			Device:    parsedDevice,
			Json:      jsonOut,
			Renders:   true,
			Vars:      vars,
		}
		background := storeartScene
		if !sceneBG {
			background = string(bg.Kind)
		}
		doc := StoreartResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "storeart", Diagnostics: []diag.Diagnostic{}},
			Input:      inputPath,
			Background: background,
			GOARCH:     runtime.GOARCH,
		}
		finish := func() error {
			diag.Sort(doc.Diagnostics)
			if c.Pinned != nil {
				doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
			}
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}
		for _, p := range plans {
			if p.W*ss > clicore.MaxEdge || p.H*ss > clicore.MaxEdge {
				return clicore.Usagef("the view %d %s key art renders at %dx%d with -ss %d, larger than %dx%d: lower -ss or -scale", p.View, p.Aspect, p.W*ss, p.H*ss, ss, clicore.MaxEdge, clicore.MaxEdge)
			}
		}

		art, ds, err := renderStoreart(a, inputPath, c, plans, storeartView{target: target, iso: isoIDs, hide: hideIDs, preset: preset, studioRotate: studioRotate, yaw: yaw, pitch: pitch, fov: fov, scene: sceneBG, views: mediastoreart.Views(specs)})
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) {
			return finish()
		}
		assets, err := mediastoreart.Build(mediastoreart.Inputs{Art: art, Background: bg, Logo: logo, LogoShadow: true}, specs)
		if errors.Is(err, mediastoreart.ErrEmpty) {
			doc.Diagnostics = append(doc.Diagnostics, climesh.EmptyRenderDiag(inputPath, nil, renderlookdev.Stats{}))
			return finish()
		}
		if err != nil {
			return err
		}
		if err := mediastoreart.Encode(assets); err != nil {
			return err
		}
		warnings := mediastoreart.Validate(assets)
		doc.Diagnostics = append(doc.Diagnostics, warnings...)
		if err := mediastoreart.WriteAssets(outDir, assets); err != nil {
			return err
		}
		for _, as := range assets {
			e := mediastoreart.EntryOf(as)
			e.PixelHash = renderanime.PixelHash(as.Img)
			doc.Assets = append(doc.Assets, e)
		}
		doc.OutDir = outDir
		doc.Renders = plans
		doc.Manifest = filepath.Join(outDir, mediastoreart.ManifestFile)
		diag.Sort(warnings)
		if err := mediastoreart.WriteManifest(doc.Manifest, mediastoreart.Manifest{
			Version: mediastoreart.ManifestVersion, Input: filepath.ToSlash(inputPath), Renders: plans, Assets: doc.Assets, Warnings: warnings,
		}); err != nil {
			return err
		}
		if preview != "" {
			if err := climesh.WritePNGFile(preview, mediastoreart.PreviewSheet(assets)); err != nil {
				return err
			}
			doc.Preview = preview
		}
		if !jsonOut {
			fmt.Fprintln(a.Stdout, doc.Manifest)
		}
		return finish()
	}
}

// storeartLogo loads -logo or draws -title; neither is no logo.
func storeartLogo(logoPath, title, fontPath string, fill, edge color.RGBA) (*image.RGBA, error) {
	switch {
	case logoPath != "":
		f, err := os.Open(logoPath)
		if err != nil {
			return nil, clicore.Usagef("-logo: %v", err)
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil {
			return nil, clicore.Usagef("-logo %s: %v", logoPath, err)
		}
		logo, err := mediastoreart.PrepareLogo(img)
		if err != nil {
			return nil, clicore.Usagef("-logo %s: %v", logoPath, err)
		}
		return logo, nil
	case strings.TrimSpace(title) != "":
		font := gobold.TTF
		if fontPath != "" {
			data, err := os.ReadFile(fontPath)
			if err != nil {
				return nil, clicore.Usagef("-font: %v", err)
			}
			font = data
		}
		logo, err := mediastoreart.TitleLogo(title, font, fill, edge)
		if err != nil {
			return nil, clicore.Usagef("-title: %v", err)
		}
		return logo, nil
	}
	return nil, nil
}

// storeartView is how the key art is framed and lit.
type storeartView struct {
	target          string
	iso, hide       []string
	preset          string
	studioRotate    float64
	yaw, pitch, fov float64
	// scene renders the whole scene behind the subject.
	scene bool
	// views is how many camera views turn evenly around the subject from yaw.
	views int
}

// renderStoreart renders each plan's key art: the subject alone on transparency, and with -bg scene the whole scene, both from the plan's view's camera, which frames the subject's bounding sphere at the plan's diameter in the middle of the frame.
func renderStoreart(a *cliassemble2.App, srcPath string, c *clicore.Common, plans []mediastoreart.Plan, v storeartView) (map[mediastoreart.ArtKey]*mediastoreart.KeyArt, []diag.Diagnostic, error) {
	in, err := cliassemble2.LoadRenderInputs(srcPath, c)
	if err != nil {
		return nil, nil, err
	}
	if diag.HasErrors(in.Ds) {
		return nil, in.Ds, nil
	}
	b := in.Sc.Built
	restoreVis, err := scenecore6.ApplyVisibility(b, v.iso, v.hide)
	if err != nil {
		return nil, nil, clicore.Usagef("%v", err)
	}
	defer restoreVis()
	if v.preset != "" {
		defer scenecore7.ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: v.preset, RotateDeg: v.studioRotate})()
	}
	bounds, ok, err := scenecore8.TargetBounds(b, v.target)
	if err != nil {
		return nil, nil, clicore.Usagef("-target: %v", err)
	}
	if !ok {
		return nil, append(in.Ds, climesh.EmptyRenderDiag(srcPath, nil, renderlookdev.Stats{})), nil
	}
	radius := float64(scenecore5.FrameRadius(bounds.Size()))
	// Further views turn the lights with the camera, so every card shows its side of the subject lit as the first shows the front.
	turnLights := func(float32) {}
	if v.views > 1 {
		var restoreLights func()
		turnLights, restoreLights = scenecore2.OrbitLights(b, bounds.Center())
		defer restoreLights()
	}

	frame := func(p mediastoreart.Plan, transparent bool) (*image.RGBA, error) {
		// The sphere of the subject's bounds spans p.Diameter of the frame's p.H pixels.
		tanA := p.Diameter / float64(p.H) * math.Tan(fov2rad(v.fov)/2)
		dist := radius / math.Sin(math.Atan(tanA))
		cam := scenecore7.OrbitCamera(bounds, float32(mediastoreart.ViewYaw(v.yaw, p.View, v.views)), float32(v.pitch), float32(dist), float32(v.fov), float32(p.W)/float32(p.H))
		opts := c.RenderOptions()
		opts.W, opts.H = p.W, p.H
		opts.Shading = rendercore.ShadingLit
		opts.Transparent = transparent
		sess, err := renderanime.NewSession(b, opts)
		if err != nil {
			return nil, err
		}
		wasUnpinned := c.Pinned == nil
		c.PinDevice(sess.DeviceInfo())
		if wasUnpinned {
			a.WarnDevice(*c.Pinned)
		}
		img, _, ferr := sess.Frame(cam)
		if closeErr := sess.Close(); closeErr != nil && ferr == nil {
			ferr = closeErr
		}
		if ferr != nil && !errors.Is(ferr, rendercore.ErrEmptyRender) {
			return nil, fmt.Errorf("storeart render %s: %w", srcPath, ferr)
		}
		if img == nil {
			img = image.NewRGBA(image.Rect(0, 0, p.W, p.H))
		}
		return img, nil
	}

	art := map[mediastoreart.ArtKey]*mediastoreart.KeyArt{}
	for _, p := range plans {
		turnLights(float32(fov2rad(mediastoreart.ViewYaw(v.yaw, p.View, v.views) - v.yaw)))
		ka := &mediastoreart.KeyArt{Plan: p}
		if v.scene {
			if ka.Scene, err = frame(p, false); err != nil {
				return nil, nil, err
			}
		}
		var subjectIso []string
		if v.target != "" {
			subjectIso = []string{v.target}
		}
		restore, err := scenecore6.ApplyVisibility(b, subjectIso, nil)
		if err != nil {
			return nil, nil, clicore.Usagef("-target: %v", err)
		}
		ka.Subject, err = frame(p, true)
		restore()
		if err != nil {
			return nil, nil, err
		}
		art[p.Key()] = ka
	}
	return art, in.Ds, nil
}

func fov2rad(deg float64) float64 { return deg * math.Pi / 180 }
