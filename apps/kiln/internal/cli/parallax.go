package cli

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/parallax"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
)

var parallaxCommand = &command{
	name:    "parallax",
	args:    "[<file.glb | scene.yaml | file.cad.yaml | file.sculpt.yaml | file.assembly.yaml>]",
	summary: "Build 2D parallax background layers for side-scrollers from a 3D scene's depth bands or a painted backdrop and a depth image, with scroll factors, haze, wrapping tiles, Godot, Unity and Unreal setups and a scrolling preview",
	define:  defineParallax,
}

const (
	parallaxSplitObject = "object"
	parallaxSplitDepth  = "depth"
	parallaxTileBlend   = "blend"
	parallaxTileNone    = "none"
)

type parallaxResult struct {
	result
	Input    string           `json:"input"`
	Mode     string           `json:"mode"`
	OutDir   string           `json:"outDir"`
	Manifest string           `json:"manifest"`
	Layers   []parallax.Layer `json:"layers"`
	Files    []string         `json:"files"`
	deviceDoc
	GOARCH string `json:"goarch"`
	MS     int64  `json:"ms"`
}

// parallaxLayerImage is one layer before haze and export: its pixels (overlap columns still on for scene renders) and depth facts.
type parallaxLayerImage struct {
	img       *image.RGBA
	band      parallax.Band
	meanDepth float64
	objects   []string
}

func defineParallax(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		layers       int
		bandsStr     string
		spacing      string
		split        string
		view         string
		projection   string
		fov          float64
		distance     float64
		plane        float64
		sz           = size{W: 1024, H: 512}
		tile         string
		overlap      float64
		haze         float64
		hazeColor    string
		previewSteps int
		resPath      string
		ppu          float64
		imagePath    string
		depthPath    string
		invertDepth  bool
		near, far    float64
		bleed        int
		ss, msaa     int
		device       string
		assetRoot    string
		vars         modelVars
		asJSON       bool
	)
	fs.StringVar(&out, "o", "", "output `directory` (default out/<name>-parallax)")
	fs.IntVar(&layers, "layers", 4, "`N` depth bands, one layer each (1-16)")
	fs.StringVar(&bandsStr, "bands", "", "comma-separated camera `distances` between bands, nearest first, instead of -layers and -spacing; the outer edges stay the nearest and farthest depth")
	fs.StringVar(&spacing, "spacing", parallax.SpacingInverse, "band `spacing`: inverse (even steps of scroll factor) or linear (even steps of depth)")
	fs.StringVar(&split, "split", parallaxSplitObject, "how scene geometry joins a band, by `mode`: object (each object whole, in the band of its bounds' centre) or depth (the camera's clip planes cut geometry at band edges, for terrain and other meshes that span bands)")
	fs.StringVar(&view, "view", "front", "`side` the camera looks from: front, back, left or right")
	fs.StringVar(&projection, "projection", "perspective", "camera `projection`: perspective or ortho; scroll factors assume a panning perspective camera at the same place either way")
	fs.Float64Var(&fov, "fov", 30, "vertical field of view in `degrees` for -projection perspective")
	fs.Float64Var(&distance, "distance", 0, "camera `distance` from the scene's centre (0 fits every object's height at its own distance)")
	fs.Float64Var(&plane, "plane", 0, "camera `distance` of the gameplay plane, which scrolls at factor 1 (0 is the nearest geometry, or for -image the nearest pixel)")
	fs.Var(&sz, "size", "layer size `WxH` in pixels")
	fs.StringVar(&tile, "tile", parallaxTileBlend, "horizontal wrap `mode`: blend (crossfade an overlap strip across the seam so each layer repeats every W pixels) or none")
	fs.Float64Var(&overlap, "overlap", 0.125, "-tile blend overlap as a `fraction` of the width in (0, 0.45]")
	fs.Float64Var(&haze, "haze", 0.5, "atmospheric tint `amount` of the farthest layer in [0, 1]; nearer layers get less, by exponential extinction")
	fs.StringVar(&hazeColor, "haze-color", "#b4c8dc", "haze and preview background `colour` as #rrggbb")
	fs.IntVar(&previewSteps, "preview-steps", 4, "`count` of camera positions in preview.png, panning one layer width (0 skips it)")
	fs.StringVar(&resPath, "res-path", "", "Godot `directory` holding the layer PNGs, as parallax.tscn references them (default res://<output directory name>)")
	fs.Float64Var(&ppu, "ppu", 100, "Unity pixels per `unit` for parallax-unity.json")
	fs.StringVar(&imagePath, "image", "", "painted backdrop `PNG` to slice instead of rendering a scene; needs -depth")
	fs.StringVar(&depthPath, "depth", "", "depth or layer mask `image` for -image, brighter nearer, resampled to the backdrop's size")
	fs.BoolVar(&invertDepth, "invert-depth", false, "read -depth as brighter farther")
	fs.Float64Var(&near, "near", 10, "camera `distance` -depth white maps to")
	fs.Float64Var(&far, "far", 100, "camera `distance` -depth black maps to")
	fs.IntVar(&bleed, "bleed", 16, "for -image, `pixels` each layer extends its colours under nearer layers, so scrolling uncovers no holes; the farthest layer fills them all")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", maxSS))
	fs.IntVar(&msaa, "msaa", 4, "multisample count `N`, 1 or 4")
	addAssetDeviceFlag(fs, &device)
	fs.StringVar(&assetRoot, "asset-root", "", assetRootUsage)
	fs.Var(&vars.params, "param", paramUsage)
	fs.BoolVar(&vars.noCache, "no-cache", false, noCacheUsage)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		imageMode := imagePath != ""
		switch {
		case imageMode && len(args) != 0:
			return usagef("parallax takes a scene or -image, not both")
		case imageMode && depthPath == "":
			return usagef("-image needs -depth")
		case !imageMode && len(args) != 1:
			return usagef("parallax takes one scene or model file, or -image and -depth, got %d arguments", len(args))
		case !imageMode && depthPath != "":
			return usagef("-depth is only used with -image")
		}
		if sz.W < 16 || sz.H < 16 || sz.W > maxEdge || sz.H > maxEdge {
			return usagef("-size must be between 16 and %d on each side, got %s", maxEdge, sz.String())
		}
		if layers < 1 || layers > 16 {
			return usagef("-layers must be between 1 and 16, got %d", layers)
		}
		var innerEdges []float64
		if strings.TrimSpace(bandsStr) != "" {
			if set["layers"] || set["spacing"] {
				return usagef("-bands replaces -layers and -spacing")
			}
			for _, f := range strings.Split(bandsStr, ",") {
				v, err := strconv.ParseFloat(strings.TrimSpace(f), 64)
				if err != nil || !(v > 0) || math.IsInf(v, 0) {
					return usagef("-bands takes positive distances, got %q", f)
				}
				innerEdges = append(innerEdges, v)
			}
			if !slices.IsSorted(innerEdges) || len(slices.Compact(slices.Clone(innerEdges))) != len(innerEdges) || len(innerEdges) > 15 {
				return usagef("-bands must be at most 15 increasing distances, got %q", bandsStr)
			}
		}
		spacing = strings.ToLower(strings.TrimSpace(spacing))
		if spacing != parallax.SpacingInverse && spacing != parallax.SpacingLinear {
			return usagef("-spacing must be inverse or linear, got %q", spacing)
		}
		split = strings.ToLower(strings.TrimSpace(split))
		if split != parallaxSplitObject && split != parallaxSplitDepth {
			return usagef("-split must be object or depth, got %q", split)
		}
		tile = strings.ToLower(strings.TrimSpace(tile))
		if tile != parallaxTileBlend && tile != parallaxTileNone {
			return usagef("-tile must be blend or none, got %q", tile)
		}
		if math.IsNaN(overlap) || overlap <= 0 || overlap > 0.45 {
			return usagef("-overlap must be in (0, 0.45], got %v", overlap)
		}
		if math.IsNaN(haze) || haze < 0 || haze > 1 {
			return usagef("-haze must be between 0 and 1, got %v", haze)
		}
		hazeRGB, err := parseNamedHexColor("-haze-color", hazeColor)
		if err != nil {
			return err
		}
		if previewSteps < 0 || previewSteps > 16 {
			return usagef("-preview-steps must be between 0 and 16, got %d", previewSteps)
		}
		if math.IsNaN(plane) || plane < 0 || math.IsInf(plane, 0) {
			return usagef("-plane must be a distance of at least 0, got %v", plane)
		}
		if math.IsNaN(ppu) || ppu <= 0 || math.IsInf(ppu, 0) {
			return usagef("-ppu must be above 0, got %v", ppu)
		}
		if bleed < 0 {
			return usagef("-bleed must be at least 0, got %d", bleed)
		}

		t0 := time.Now()
		input := imagePath
		if !imageMode {
			input = args[0]
		}
		stem := sceneBase(input)
		if imageMode {
			stem = strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
		}
		if out == "" {
			out = filepath.Join("out", stem+"-parallax")
		}
		if resPath == "" {
			resPath = "res://" + filepath.Base(filepath.Clean(out))
		}
		mode := "scene"
		if imageMode {
			mode = "image"
		}
		doc := parallaxResult{
			result: result{Version: jsonVersion, Command: "parallax", Diagnostics: []diag.Diagnostic{}},
			Input:  input,
			Mode:   mode,
			OutDir: out,
			GOARCH: runtime.GOARCH,
		}
		manifest := parallax.Manifest{
			Version:       parallax.ManifestVersion,
			Source:        filepath.Base(input),
			Mode:          mode,
			Spacing:       spacing,
			Tile:          tile,
			HazeColor:     fmt.Sprintf("#%02x%02x%02x", hazeRGB.R, hazeRGB.G, hazeRGB.B),
			HazeMax:       haze,
			ScrollFormula: parallax.ScrollFormula,
		}
		if len(innerEdges) > 0 {
			manifest.Spacing = "explicit"
			layers = len(innerEdges) + 1
		}
		// Scene layers render overlap columns wider and fold them back; an image gives up overlap columns of its own width.
		overlapPx := 0
		if tile == parallaxTileBlend {
			overlapPx = max(1, int(math.Round(overlap*float64(sz.W))))
		}

		var lays []parallaxLayerImage
		var planeDepth float64
		if imageMode {
			if set["size"] || set["split"] || set["view"] || set["projection"] || set["fov"] || set["distance"] {
				return usagef("-image takes its size from the backdrop and has no camera: drop -size, -split, -view, -projection, -fov and -distance")
			}
			if math.IsNaN(near) || math.IsNaN(far) || !(near > 0) || !(far > near) || math.IsInf(far, 0) {
				return usagef("-near and -far must satisfy 0 < near < far, got %v and %v", near, far)
			}
			lays, planeDepth, err = sliceParallaxImage(imagePath, depthPath, invertDepth, near, far, layers, spacing, innerEdges, bleed)
			if err != nil {
				return err
			}
			sz = size{W: lays[0].img.Rect.Dx(), H: lays[0].img.Rect.Dy()}
			if overlapPx > 0 {
				overlapPx = max(1, int(math.Round(overlap*float64(sz.W))))
				sz.W -= overlapPx
			}
		} else {
			if set["image"] || set["invert-depth"] || set["near"] || set["far"] || set["bleed"] {
				return usagef("-invert-depth, -near, -far and -bleed are only used with -image")
			}
			if ss < 1 || ss > maxSS {
				return usagef("-ss must be between 1 and %d, got %d", maxSS, ss)
			}
			if msaa != 1 && msaa != 4 {
				return usagef("-msaa must be 1 or 4, got %d", msaa)
			}
			if math.IsNaN(fov) || fov < 1 || fov > 120 {
				return usagef("-fov must be between 1 and 120 degrees, got %v", fov)
			}
			if math.IsNaN(distance) || distance < 0 || math.IsInf(distance, 0) {
				return usagef("-distance must be at least 0, got %v", distance)
			}
			projection = strings.ToLower(strings.TrimSpace(projection))
			if projection == "orthographic" {
				projection = "ortho"
			}
			if projection != "perspective" && projection != "ortho" {
				return usagef("-projection must be perspective or ortho, got %q", projection)
			}
			dir, ok := parallaxViewDir(view)
			if !ok {
				return usagef("-view must be front, back, left or right, got %q", view)
			}
			parsedDevice, err := parseDeviceFlag(device)
			if err != nil {
				return err
			}
			if err := requireModelVars(vars, input); err != nil {
				return err
			}
			c := &common{
				assetRoot: assetRoot,
				size:      size{W: sz.W + overlapPx, H: sz.H},
				ss:        ss,
				msaa:      msaa,
				fxaa:      "off",
				fxaaMode:  rendercore.FXAAOff,
				device:    parsedDevice,
				json:      asJSON,
				renders:   true,
				vars:      vars,
			}
			in, err := loadRenderInputs(input, c)
			if err != nil {
				return err
			}
			doc.BuildCache = in.buildCache
			doc.Diagnostics = append(doc.Diagnostics, in.ds...)
			if diag.HasErrors(doc.Diagnostics) {
				diag.Sort(doc.Diagnostics)
				return a.finish(asJSON, &doc, &doc.result)
			}
			rig, ok := parallaxCamera(in.sc.Built, dir, projection == "ortho", float32(fov), float32(distance), sz.W, c.size.W, sz.H)
			if !ok {
				doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(input, nil, renderlookdev.Stats{}))
				diag.Sort(doc.Diagnostics)
				return a.finish(asJSON, &doc, &doc.result)
			}
			bands, err := parallaxBands(rig.near, rig.far, layers, spacing, innerEdges)
			if err != nil {
				return usagef("%v", err)
			}
			lays, err = a.renderParallaxBands(in.sc.Built, rig, bands, split, c)
			if err != nil {
				return err
			}
			if c.pinned != nil {
				doc.deviceDoc = deviceDocOf(*c.pinned)
			}
			planeDepth = rig.near
			manifest.Projection = projection
			manifest.View = view
			manifest.Split = split
		}
		if plane > 0 {
			planeDepth = plane
		}

		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		manifest.Width, manifest.Height = sz.W, sz.H
		manifest.PlaneDepth = parallax.Round6(planeDepth)
		manifest.Overlap = overlapPx
		nearMean, farMean := lays[0].meanDepth, lays[len(lays)-1].meanDepth
		finals := make([]*image.RGBA, len(lays))
		factors := make([]float64, len(lays))
		for i, l := range lays {
			t := 0.0
			if farMean > nearMean {
				t = (l.meanDepth - nearMean) / (farMean - nearMean)
			}
			amount := parallax.HazeAmount(haze, t)
			img := l.img
			parallax.ApplyHaze(img, hazeRGB, amount)
			ml := parallax.Layer{
				Index:        i,
				File:         fmt.Sprintf("layer-%d.png", i),
				Near:         parallax.Round6(l.band.Near),
				Far:          parallax.Round6(l.band.Far),
				MeanDepth:    parallax.Round6(l.meanDepth),
				ScrollFactor: parallax.Round6(parallax.ScrollFactor(planeDepth, l.meanDepth)),
				Haze:         parallax.Round6(amount),
				Objects:      l.objects,
			}
			if overlapPx > 0 {
				if img, err = parallax.CrossfadeWrap(img, overlapPx); err != nil {
					return err
				}
				seam := parallax.Round6(parallax.SeamError(img))
				ml.SeamError = &seam
			}
			ml.Coverage = parallax.Round6(parallax.Coverage(img))
			if err := mediaexr.WritePNG(filepath.Join(out, ml.File), img); err != nil {
				return err
			}
			doc.Files = append(doc.Files, filepath.Join(out, ml.File))
			finals[i] = img
			factors[i] = ml.ScrollFactor
			manifest.Layers = append(manifest.Layers, ml)
		}

		if previewSteps > 0 {
			strip, err := parallax.Preview(finals, factors, overlapPx > 0, parallax.PreviewOptions{
				Steps:      previewSteps,
				Travel:     sz.W,
				Background: color.RGBA{hazeRGB.R, hazeRGB.G, hazeRGB.B, 255},
				Marker:     color.RGBA{220, 40, 40, 255},
				Gap:        2,
			})
			if err != nil {
				return err
			}
			manifest.Preview = "preview.png"
			if err := mediaexr.WritePNG(filepath.Join(out, manifest.Preview), strip); err != nil {
				return err
			}
		}
		manifest.Godot, manifest.Unity, manifest.Unreal = "parallax.tscn", "parallax-unity.json", "parallax-unreal.md"
		unity, err := parallax.Unity(manifest, ppu)
		if err != nil {
			return err
		}
		mj, err := manifest.JSON()
		if err != nil {
			return err
		}
		for _, f := range []struct {
			name string
			data []byte
		}{
			{manifest.Godot, parallax.GodotScene(manifest, resPath)},
			{manifest.Unity, unity},
			{"KilnParallax.cs", []byte(parallax.UnityScript)},
			{manifest.Unreal, parallax.UnrealNotes(manifest)},
			{"parallax.json", mj},
		} {
			p := filepath.Join(out, f.name)
			if err := mediaexr.WriteFile(p, f.data); err != nil {
				return err
			}
			doc.Files = append(doc.Files, p)
		}
		if manifest.Preview != "" {
			doc.Files = append(doc.Files, filepath.Join(out, manifest.Preview))
		}
		doc.Manifest = filepath.Join(out, "parallax.json")
		doc.Layers = manifest.Layers
		doc.MS = time.Since(t0).Milliseconds()
		diag.Sort(doc.Diagnostics)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%d parallax layers %dx%d -> %s\n", len(manifest.Layers), sz.W, sz.H, out)
			for _, l := range manifest.Layers {
				fmt.Fprintf(a.stdout, "  %s  depth %.3g-%.3g  mean %.3g  scroll %.4g  haze %.2f  coverage %.1f%%\n",
					l.File, l.Near, l.Far, l.MeanDepth, l.ScrollFactor, l.Haze, l.Coverage*100)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func parallaxBands(near, far float64, n int, spacing string, inner []float64) ([]parallax.Band, error) {
	if len(inner) == 0 {
		return parallax.Bands(near, far, n, spacing)
	}
	if inner[0] <= near || inner[len(inner)-1] >= far {
		return nil, fmt.Errorf("-bands distances must lie inside the depth range %.4g-%.4g", near, far)
	}
	return parallax.BandsFromEdges(append(append([]float64{near}, inner...), far))
}

// parallaxViewDir is the direction from the scene to the camera for a side view, the same as kiln views'.
func parallaxViewDir(view string) (math3d.Vec3, bool) {
	switch strings.ToLower(strings.TrimSpace(view)) {
	case "front":
		return math3d.Vec3{Z: 1}, true
	case "back":
		return math3d.Vec3{Z: -1}, true
	case "right":
		return math3d.Vec3{X: 1}, true
	case "left":
		return math3d.Vec3{X: -1}, true
	}
	return math3d.Vec3{}, false
}

// parallaxRig is the side camera and the camera-distance range of the scene's geometry.
type parallaxRig struct {
	cam       *scene3d.Camera
	fwd       math3d.Vec3
	near, far float64
}

// parallaxCamera frames the visible geometry from dir for a side-scroller: every object fits the frame's height at its own distance, and the width runs wherever the aspect takes it, since the layers wrap. renderW adds the wrap overlap to the right of the same projection.
func parallaxCamera(b *scenemodel.Built, dir math3d.Vec3, ortho bool, fovDeg, distance float32, outW, renderW, h int) (parallaxRig, bool) {
	objs := parallaxObjectBounds(b)
	var box math3d.AABB
	have := false
	for _, bb := range objs {
		if have {
			box = box.Union(bb)
		} else {
			box, have = bb, true
		}
	}
	if !have {
		return parallaxRig{}, false
	}
	up := math3d.Vec3{Y: 1}
	center := box.Center()
	extent := func(bb math3d.AABB) (vert, toward float32) {
		toward = float32(math.Inf(-1))
		for i := range 8 {
			p := bb.Min
			if i&1 != 0 {
				p.X = bb.Max.X
			}
			if i&2 != 0 {
				p.Y = bb.Max.Y
			}
			if i&4 != 0 {
				p.Z = bb.Max.Z
			}
			d := p.Sub(center)
			vert = max(vert, float32(math.Abs(float64(d.Dot(up)))))
			toward = max(toward, d.Dot(dir))
		}
		return vert, toward
	}
	hh, hd := extent(box)
	hh = max(hh, 1e-3)
	tanHalf := float32(math.Tan(float64(fovDeg) * math.Pi / 360))
	if distance <= 0 {
		// The nearest point of an object is toward closer than the centre, so it fits vertically once distance-toward >= vert/tanHalf.
		for _, bb := range objs {
			vert, toward := extent(bb)
			distance = max(distance, (vert*1.05)/tanHalf+toward)
		}
	}
	if distance-hd <= 1e-3 {
		distance = hd + 1e-3 + 0.05*hh
	}
	renderAspect := float32(renderW) / float32(h)
	// The output is the left outW columns of the render: shift the frame so the scene's centre sits in the output's centre.
	shift := (float32(renderW) - float32(outW)) / 2 / float32(max(renderW, h))
	pos := center.Add(dir.Scale(distance))
	zNear := max(1e-3, (distance-hd)*0.5)
	zFar := distance + hd*2 + 1
	var cam *scene3d.Camera
	if ortho {
		cam = scene3d.NewOrthographicCamera(pos, 2*hh*1.05, renderAspect, zNear, zFar)
	} else {
		cam = scene3d.NewPerspectiveCamera(pos, fovDeg*math.Pi/180, renderAspect, zNear, zFar)
	}
	cam.Projection.ShiftX = shift
	cam.LookAt(center, up)
	return parallaxRig{cam: cam, fwd: dir.Scale(-1), near: float64(distance - hd), far: float64(distance + hd)}, true
}

// parallaxObjectBounds is the world bounds of every visible object with geometry: drawables merged by object ID, and terrains.
func parallaxObjectBounds(b *scenemodel.Built) map[string]math3d.AABB {
	out := map[string]math3d.AABB{}
	add := func(id string, bb math3d.AABB) {
		if bb.Empty() || !bb.IsFinite() {
			return
		}
		if cur, ok := out[id]; ok {
			out[id] = cur.Union(bb)
		} else {
			out[id] = bb
		}
	}
	for i, d := range b.Drawables {
		if d == nil || d.Node == nil || !parallaxVisible(d.Node) {
			continue
		}
		id := d.Object
		if id == "" {
			id = fmt.Sprintf("#drawable%d", i)
		}
		add(id, d.Node.WorldBounds())
	}
	for i, t := range b.TerrainList {
		if t == nil || t.Node == nil || !parallaxVisible(t.Node) {
			continue
		}
		id := t.Object
		if id == "" {
			id = fmt.Sprintf("#terrain%d", i)
		}
		add(id, t.Node.WorldBounds())
	}
	return out
}

func parallaxVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

// renderParallaxBands renders one transparent image per band. With split object each object draws, whole, in the band holding its bounds' centre; with split depth every object draws and the camera's near and far planes cut it to the band. Each band opens its own session so the renderer sees only its drawables.
func (a *app) renderParallaxBands(b *scenemodel.Built, rig parallaxRig, bands []parallax.Band, split string, c *common) ([]parallaxLayerImage, error) {
	origDrawables, origTerrains := b.Drawables, b.TerrainList
	defer func() { b.Drawables, b.TerrainList = origDrawables, origTerrains }()

	band := map[string]int{}
	if split == parallaxSplitObject {
		for id, bb := range parallaxObjectBounds(b) {
			band[id] = parallax.BandIndex(bands, float64(bb.Center().Sub(rig.cam.Pos).Dot(rig.fwd)))
		}
	}
	out := make([]parallaxLayerImage, len(bands))
	for k, bd := range bands {
		cam := *rig.cam
		var objects []string
		if split == parallaxSplitObject {
			b.Drawables, b.TerrainList = nil, nil
			for i, d := range origDrawables {
				id := ""
				if d != nil {
					id = d.Object
					if id == "" {
						id = fmt.Sprintf("#drawable%d", i)
					}
				}
				if bi, ok := band[id]; ok && bi == k {
					b.Drawables = append(b.Drawables, d)
				}
			}
			for i, t := range origTerrains {
				id := ""
				if t != nil {
					id = t.Object
					if id == "" {
						id = fmt.Sprintf("#terrain%d", i)
					}
				}
				if bi, ok := band[id]; ok && bi == k {
					b.TerrainList = append(b.TerrainList, t)
				}
			}
			for id, bi := range band {
				if bi == k && !strings.HasPrefix(id, "#") {
					objects = append(objects, id)
				}
			}
			slices.Sort(objects)
		} else {
			cam.Projection.Near = float32(bd.Near)
			cam.Projection.Far = float32(bd.Far)
			if k == 0 {
				cam.Projection.Near = rig.cam.Projection.Near
			}
			if k == len(bands)-1 {
				cam.Projection.Far = rig.cam.Projection.Far
			}
		}
		img, err := a.renderParallaxBand(b, &cam, c)
		if err != nil {
			return nil, fmt.Errorf("parallax band %d: %w", k, err)
		}
		out[k] = parallaxLayerImage{img: img, band: bd, objects: objects}
		out[k].meanDepth = parallaxMeanDepth(b, &cam, img, bd, split == parallaxSplitDepth)
	}
	return out, nil
}

func (a *app) renderParallaxBand(b *scenemodel.Built, cam *scene3d.Camera, c *common) (*image.RGBA, error) {
	w, h := c.size.W, c.size.H
	if len(b.Drawables) == 0 && len(b.TerrainList) == 0 {
		return image.NewRGBA(image.Rect(0, 0, w, h)), nil
	}
	opts := c.renderOptions()
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true
	sess, err := renderanime.NewSession(b, opts)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	if c.pinned == nil {
		c.pinDevice(sess.DeviceInfo())
		a.warnDevice(*c.pinned)
	}
	img, _, err := sess.Frame(cam)
	if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
		return nil, err
	}
	if img == nil || errors.Is(err, rendercore.ErrEmptyRender) {
		return image.NewRGBA(image.Rect(0, 0, w, h)), nil
	}
	if img.Rect.Min != (image.Point{}) {
		cp := image.NewRGBA(image.Rect(0, 0, img.Rect.Dx(), img.Rect.Dy()))
		draw.Draw(cp, cp.Rect, img, img.Rect.Min, draw.Src)
		img = cp
	}
	return img, nil
}

// parallaxMeanDepth is the alpha-weighted harmonic mean of the camera distances of the band's visible pixels, from an exact CPU G-buffer of what the band draws, or the band's HarmonicMean when it draws nothing. A G-buffer pixel's depth is the distance along the camera axis, the depth that sets screen motion for a panning camera. With clipped bands only the surfaces inside the band count.
func parallaxMeanDepth(b *scenemodel.Built, cam *scene3d.Camera, img *image.RGBA, bd parallax.Band, clipped bool) float64 {
	if len(b.Drawables) == 0 && len(b.TerrainList) == 0 {
		return bd.HarmonicMean()
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	gb := renderpasses.RenderGBuffer(b, cam, w, h, image.Rect(0, 0, w, h))
	inv, wsum := 0.0, 0.0
	if gb != nil && gb.W == w && gb.H == h {
		for i, hit := range gb.Hit {
			z := float64(gb.ViewZ[i])
			if !hit || !(z > 0) || math.IsInf(z, 0) {
				continue
			}
			if clipped && (z < bd.Near || z >= bd.Far) {
				continue
			}
			a := float64(img.Pix[i*4+3]) / 255
			inv += a / z
			wsum += a
		}
	}
	if wsum == 0 || inv == 0 {
		return bd.HarmonicMean()
	}
	return wsum / inv
}

// sliceParallaxImage cuts a backdrop into layers by a depth image, gray g (1 brightest) mapping to near + (1-g)*(far-near), or near + g*(far-near) with invert, and returns them with the depth of the nearest covered pixel.
func sliceParallaxImage(imagePath, depthPath string, invert bool, near, far float64, n int, spacing string, inner []float64, bleed int) ([]parallaxLayerImage, float64, error) {
	src, err := readParallaxImage(imagePath)
	if err != nil {
		return nil, 0, err
	}
	dimg, err := readParallaxImage(depthPath)
	if err != nil {
		return nil, 0, err
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w < 16 || h < 16 || w > maxEdge || h > maxEdge {
		return nil, 0, usagef("-image must be between 16 and %d pixels on each side, got %dx%d", maxEdge, w, h)
	}
	dw, dh := dimg.Rect.Dx(), dimg.Rect.Dy()
	nearest := far
	depth := parallax.DepthImage{W: w, H: h, Depth: make([]float64, w*h)}
	for y := range h {
		sy := min(dh-1, y*dh/h)
		for x := range w {
			sx := min(dw-1, x*dw/w)
			p := dimg.Pix[sy*dimg.Stride+sx*4:]
			g := (0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2])) / 255
			if p[3] > 0 {
				g = g * 255 / float64(p[3])
			}
			t := 1 - g
			if invert {
				t = g
			}
			d := near + min(max(t, 0), 1)*(far-near)
			depth.Depth[y*w+x] = d
			if src.Pix[y*src.Stride+x*4+3] > 0 {
				nearest = min(nearest, d)
			}
		}
	}
	bands, err := parallaxBands(near, far, n, spacing, inner)
	if err != nil {
		return nil, 0, usagef("%v", err)
	}
	sliced, err := parallax.Slice(src, depth, bands, bleed)
	if err != nil {
		return nil, 0, err
	}
	out := make([]parallaxLayerImage, len(sliced))
	for i, s := range sliced {
		out[i] = parallaxLayerImage{img: s.Image, band: bands[i], meanDepth: s.MeanDepth}
	}
	return out, nearest, nil
}

func readParallaxImage(path string) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	out := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(out, out.Rect, img, img.Bounds().Min, draw.Src)
	return out, nil
}
