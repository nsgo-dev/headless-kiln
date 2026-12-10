package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var spriteCommand = &command{
	name:    "sprite",
	args:    "<scene.yaml>",
	summary: "Bake a 3D scene (static or animated) into a multi-direction transparent spritesheet PNG and engine-ready JSON atlas for 2D/2.5D games",
	define:  defineSprite,
}

type spriteAtlasFrame struct {
	Name      string  `json:"name"`
	Direction string  `json:"direction"`
	DirIndex  int     `json:"dirIndex"`
	AngleDeg  float64 `json:"angleDeg"`
	Frame     int     `json:"frame"`
	X         int     `json:"x"`
	Y         int     `json:"y"`
	W         int     `json:"w"`
	H         int     `json:"h"`
	PivotX    float64 `json:"pivotX"`
	PivotY    float64 `json:"pivotY"`
	Trim      []int   `json:"trim,omitempty"`
}

type spriteAtlas struct {
	Version      int     `json:"version"`
	Image        string  `json:"image"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	CellWidth    int     `json:"cellWidth"`
	CellHeight   int     `json:"cellHeight"`
	Directions   int     `json:"directions"`
	FramesPerDir int     `json:"framesPerDir"`
	FPS          int     `json:"fps,omitempty"`
	Loop         bool    `json:"loop,omitempty"`
	Ortho        bool    `json:"ortho"`
	Elevation    float64 `json:"elevation"`
	// Trimmed says each frame was cropped to its opaque pixels and packed: x, y, w and h are the packed rectangle and trim its place [x, y, w, h] in the cellWidth x cellHeight cell; without it every frame is a whole cell on the dirs x framesPerDir grid.
	Trimmed bool `json:"trimmed,omitempty"`
	// PowerOfTwo says width and height were rounded up to powers of two (-pot).
	PowerOfTwo bool            `json:"pot,omitempty"`
	PixelArt   *spritePixelArt `json:"pixelArt,omitempty"`
	// Fit records the -fit framing: one scale for the whole sheet, with the ground anchor (each frame's pivot) at the same pixel of every cell.
	Fit    *spriteFitInfo     `json:"fit,omitempty"`
	Frames []spriteAtlasFrame `json:"frames"`
}

// spriteFitInfo is the -fit framing in the atlas: the margin in pixels kept clear around the subject in every cell, and the scale, in pixels of a cell per metre, shared by every direction and frame.
type spriteFitInfo struct {
	Margin         int     `json:"margin"`
	PixelsPerMetre float64 `json:"pixelsPerMetre"`
}

// spritePixelArt records the -pixel-art settings in the atlas: the internal oversampling factor, the downsample filter, the palette the opaque pixels were mapped to (#rrggbb, darkest first when computed), whether they were dithered and the outline colour.
type spritePixelArt struct {
	Oversample int      `json:"oversample"`
	Filter     string   `json:"filter"`
	Palette    []string `json:"palette,omitempty"`
	Dither     bool     `json:"dither,omitempty"`
	Outline    string   `json:"outline,omitempty"`
}

type spriteResult struct {
	result
	Scene        string `json:"scene"`
	Anim         string `json:"anim,omitempty"`
	File         string `json:"file,omitempty"`
	Atlas        string `json:"atlas,omitempty"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	CellWidth    int    `json:"cellWidth"`
	CellHeight   int    `json:"cellHeight"`
	Directions   int    `json:"directions"`
	FramesPerDir int    `json:"framesPerDir"`
	deviceDoc
	GOARCH      string `json:"goarch"`
	PixelSHA256 string `json:"pixelSha256,omitempty"`
	// AtlasFormat is the atlas JSON's format: kiln, or texturepacker (JSON Hash with Aseprite frame tags).
	AtlasFormat string `json:"atlasFormat"`
	// ImportSidecar is the NSGo Game import sidecar written beside a -pixel-art sheet.
	ImportSidecar string `json:"importSidecar,omitempty"`
	// Palette is the -pixel-art palette, #rrggbb.
	Palette []string `json:"palette,omitempty"`
	// Workers is how many cells rendered at once, each on its own copy of the scene (1 when the scene's rendering depends on the frames before, or with -workers 1).
	Workers int   `json:"workers,omitempty"`
	MS      int64 `json:"ms"`
}

// spriteWorker is one copy of the scene kiln sprite renders cells on: its cutscene (nil for a static sprite), which poses that copy, and its session.
type spriteWorker struct {
	clip *anim.Clip
	sess *render.Session
}

func spriteDirectionName(index, total int) string {
	switch total {
	case 1:
		return "front"
	case 2:
		return []string{"front", "back"}[index]
	case 4:
		return []string{"S", "W", "N", "E"}[index]
	case 8:
		return []string{"S", "SW", "W", "NW", "N", "NE", "E", "SE"}[index]
	default:
		return fmt.Sprintf("dir_%02d", index)
	}
}

func defineSprite(a *app, fs *flag.FlagSet) func(args []string) error {
	sz := size{W: 64, H: 64}
	var (
		out         string
		animFile    string
		fps         int
		loop        bool
		dirs        int
		elevation   float64
		startAngle  float64
		ortho       bool
		fov         float64
		ss          int
		msaa        int
		transparent bool
		studio      bool
		shading     string
		target      string
		isolateStr  string
		hideStr     string
		asJSON      bool
		pixelArt    bool
		oversample  int
		filter      string
		paletteArg  string
		dither      bool
		outlineArg  string
		trim        bool
		pot         bool
		atlasFormat string
		fit         bool
		margin      int
		workers     int
		device      string
	)
	fs.Var(&sz, "size", "per-frame sprite cell size `WxH`")
	fs.StringVar(&out, "o", "", "output spritesheet PNG `file` (default out/<scene name>-sprite.png); writes sibling .json atlas")
	fs.StringVar(&animFile, "anim", "", "optional timeline cutscene `file` (*.cutscene.yaml) to bake every frame per direction")
	fs.IntVar(&fps, "fps", anim.DefaultFPS, fmt.Sprintf("frames per second `N` of -anim (1-%d)", anim.MaxFPS))
	fs.BoolVar(&loop, "loop", false, "mark the sprite animation as looping in the atlas JSON")
	fs.IntVar(&dirs, "dirs", 8, "number of evenly spaced azimuth directions `N` (1, 2, 4, 8 or 16)")
	fs.Float64Var(&elevation, "elevation", 30, "camera elevation angle in `degrees` (-85 to 89)")
	fs.Float64Var(&startAngle, "start-angle", 0, "azimuth angle in `degrees` of direction 0 (0 = +Z front)")
	fs.BoolVar(&ortho, "ortho", true, "use orthographic projection for uniform isometric/top-down sprite scale (false uses perspective -fov)")
	fs.Float64Var(&fov, "fov", 35, "perspective camera vertical FOV in `degrees` (used when -ortho=false)")
	fs.IntVar(&ss, "ss", 1, fmt.Sprintf("supersampling factor `N` (1-%d)", maxSS))
	fs.IntVar(&msaa, "msaa", 4, "multisample count `N`, 1 or 4")
	fs.BoolVar(&transparent, "transparent", true, "write background as alpha 0 in the spritesheet PNG")
	fs.BoolVar(&studio, "studio", false, "override scene lighting with a calibrated 3-point studio lookdev rig")
	fs.StringVar(&shading, "shading", render.ShadingLit, "shading `mode`: lit, clay, unlit, depth, normal, id, face-orientation, uv, matcap or ao")
	fs.StringVar(&target, "target", "", "optional object `id` (and descendants) to frame instead of the whole scene")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.BoolVar(&pixelArt, "pixel-art", false, "pixel-art sprites: render each cell -oversample times larger, shrink it with -filter, and make every pixel fully opaque or fully transparent; enables -palette, -dither and -outline")
	fs.IntVar(&oversample, "oversample", 4, "internal render factor `N` (1-8) of -pixel-art")
	fs.StringVar(&filter, "filter", "area", "-pixel-art downsample `filter`: area (mean of each NxN block) or nearest (its centre pixel)")
	fs.StringVar(&paletteArg, "palette", "", "-pixel-art palette: a colour count `N` (2-256) chosen by median cut over the whole sheet, or a fixed palette file (.hex, one RRGGBB per line, or .png of its colours)")
	fs.BoolVar(&dither, "dither", false, "ordered (4x4 Bayer) dithering when mapping to -palette")
	fs.StringVar(&outlineArg, "outline", "", "-pixel-art 1px outline colour `#rrggbb` drawn around each sprite's opaque pixels")
	fs.BoolVar(&trim, "trim", false, "crop each frame to its opaque pixels and pack the frames in rows; the atlas gives each frame's place in its cell as trim")
	fs.BoolVar(&pot, "pot", false, "round the sheet's width and height up to powers of two")
	fs.BoolVar(&fit, "fit", true, "frame the subject tightly: one scale for every direction and frame, the largest at which its posed vertices fit each cell less -margin, with the ground anchor at the same pixel of every cell (orthographic only; -fit=false frames its bounding sphere)")
	fs.IntVar(&margin, "margin", 1, "-fit: pixels `N` kept clear around the subject on every side of a cell")
	addDeviceFlag(fs, &device)
	fs.IntVar(&workers, "workers", 0, fmt.Sprintf("cells rendered at once `N`, each on its own copy of the scene in memory (0 = GOMAXPROCS, at most %d; 1 renders them one after another); the sheet is the same for every N", maxRenderReplicas))
	fs.StringVar(&atlasFormat, "atlas-format", "kiln", "atlas JSON `format`: kiln, or texturepacker (TexturePacker JSON Hash, with Aseprite meta.frameTags per direction when animated), which NSGo Game's sprite.LoadAtlas and most engines read")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("sprite takes one scene file, got %d arguments", len(args))
		}
		pa, err := parsePixelArt(fs, pixelArt, oversample, filter, paletteArg, dither, outlineArg)
		if err != nil {
			return err
		}
		if pixelArt && ss != 1 {
			return usagef("-ss cannot be combined with -pixel-art: -oversample sets its internal size")
		}
		switch atlasFormat {
		case "kiln", "texturepacker":
		default:
			return usagef("-atlas-format must be kiln or texturepacker, got %q", atlasFormat)
		}
		switch dirs {
		case 1, 2, 4, 8, 16:
		default:
			return usagef("-dirs must be 1, 2, 4, 8 or 16, got %d", dirs)
		}
		if fps < 1 || fps > anim.MaxFPS {
			return usagef("-fps must be between 1 and %d, got %d", anim.MaxFPS, fps)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < -85 || elevation > 89 {
			return usagef("-elevation must be between -85 and 89 degrees, got %v", elevation)
		}
		if math.IsNaN(startAngle) || math.IsInf(startAngle, 0) {
			return usagef("-start-angle must be finite, got %v", startAngle)
		}
		if !ortho && (math.IsNaN(fov) || math.IsInf(fov, 0) || fov < 10 || fov > 120) {
			return usagef("-fov must be between 10 and 120 degrees, got %v", fov)
		}
		if ss < 1 || ss > maxSS {
			return usagef("-ss must be between 1 and %d, got %d", maxSS, ss)
		}
		if msaa != 1 && msaa != 4 {
			return usagef("-msaa must be 1 or 4, got %d", msaa)
		}
		fitSet := false
		fs.Visit(func(f *flag.Flag) { fitSet = fitSet || f.Name == "fit" || f.Name == "margin" })
		if !ortho && fit && fitSet {
			return usagef("-fit and -margin apply to orthographic sprites; with -ortho=false the camera frames the bounding sphere")
		}
		fit = fit && ortho
		if workers < 0 {
			return usagef("-workers must be 0 (automatic) or more, got %d", workers)
		}
		if device, err = parseDeviceFlag(device); err != nil {
			return err
		}
		if margin < 0 || 2*margin >= min(sz.W, sz.H) {
			return usagef("-margin must be at least 0 and leave room in the %dx%d cell, got %d", sz.W, sz.H, margin)
		}
		shading = strings.ToLower(strings.TrimSpace(shading))
		if _, err := render.ParseShading(shading); err != nil {
			return usagef("-shading: %v", err)
		}

		scenePath := args[0]
		if out == "" {
			out = filepath.Join("out", sceneBase(scenePath)+"-sprite.png")
		}
		atlasPath := strings.TrimSuffix(out, filepath.Ext(out)) + ".json"

		cLoad := &common{size: sz, ss: ss, msaa: msaa, anim: animFile, fps: fps, loop: loop}
		in, err := loadRenderInputs(scenePath, cLoad)
		if err != nil {
			return err
		}
		doc := spriteResult{
			result:     result{Version: jsonVersion, Command: "sprite", Diagnostics: in.ds},
			Scene:      scenePath,
			Anim:       animFile,
			CellWidth:  sz.W,
			CellHeight: sz.H,
			Directions: dirs,
			GOARCH:     runtime.GOARCH,
		}
		if diag.HasErrors(in.ds) || in.sc == nil || in.sc.Built == nil {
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
		restoreVis, err := scene.ApplyVisibility(in.sc.Built, isoIDs, hideIDs)
		if err != nil {
			return usagef("%v", err)
		}
		defer restoreVis()
		if studio {
			defer scene.ApplyStudioLighting(in.sc.Built)()
		}

		// Compute unified world AABB across all animation frames so the character never rescales or jitters across frames.
		framesPerDir := 1
		if in.clip != nil && in.clip.Frames > 0 {
			framesPerDir = in.clip.Frames
		}
		var unionBounds math3d.AABB
		haveBounds := false
		for fn := 1; fn <= framesPerDir; fn++ {
			if in.clip != nil {
				in.clip.Pose(in.clip.Time(fn))
			}
			fb, ok, berr := scene.TargetBounds(in.sc.Built, target)
			if berr != nil {
				return usagef("-target: %v", berr)
			}
			if ok {
				if !haveBounds {
					unionBounds, haveBounds = fb, true
				} else {
					unionBounds = unionBounds.Union(fb)
				}
			}
		}
		if in.clip != nil {
			in.clip.Reset()
		}
		if !haveBounds {
			doc.Diagnostics = append(doc.Diagnostics, emptyRenderDiag(scenePath, nil, render.Stats{}))
			return a.finish(asJSON, &doc, &doc.result)
		}

		// Ground anchor point (center X/Z, bottom Y) projected into each cell to report exact sprite pivot.
		anchor := math3d.Vec3{
			X: (unionBounds.Min.X + unionBounds.Max.X) * 0.5,
			Y: unionBounds.Min.Y,
			Z: (unionBounds.Min.Z + unionBounds.Max.Z) * 0.5,
		}

		t0 := time.Now()
		scale := 1
		if pa != nil {
			scale = pa.oversample
		}
		rOpts := render.Options{
			W:           sz.W * scale,
			H:           sz.H * scale,
			SS:          ss,
			MSAA:        msaa,
			Transparent: transparent,
			Shading:     shading,
			Device:      device,
		}
		sess, err := render.NewSession(in.sc.Built, withParticles(rOpts, in.clip))
		if err != nil {
			return err
		}
		defer sess.Close()
		// Replicas open on the device the first session chose, so every cell renders on it.
		info := sess.DeviceInfo()
		rOpts.Device = info.Device
		doc.deviceDoc = deviceDocOf(info)
		a.warnDevice(info)

		// Every cell is rendered onto a dirs x framesPerDir grid first; the pixel-art passes and the layout work on that grid.
		grid := image.NewRGBA(image.Rect(0, 0, framesPerDir*sz.W, dirs*sz.H))
		atlas := spriteAtlas{
			Version:      jsonVersion,
			Image:        filepath.Base(out),
			CellWidth:    sz.W,
			CellHeight:   sz.H,
			Directions:   dirs,
			FramesPerDir: framesPerDir,
			Ortho:        ortho,
			Elevation:    elevation,
			Trimmed:      trim,
			PowerOfTwo:   pot,
			Frames:       make([]spriteAtlasFrame, 0, dirs*framesPerDir),
		}
		if in.clip != nil {
			atlas.FPS = in.clip.FPS
			atlas.Loop = in.clip.Loop
		}

		aspect := float32(sz.W) / float32(sz.H)
		stepDeg := 360.0 / float64(dirs)
		azimuths := make([]float64, dirs)
		cams := make([]*scene3d.Camera, dirs)
		for d := range dirs {
			azDeg := math.Mod(startAngle+float64(d)*stepDeg, 360.0)
			if azDeg < 0 {
				azDeg += 360.0
			}
			azimuths[d] = azDeg
			if ortho {
				cams[d] = scene.OrbitOrthoCamera(unionBounds, float32(azDeg), float32(elevation), aspect)
			} else {
				cams[d] = scene.OrbitCamera(unionBounds, float32(azDeg), float32(elevation), 0, float32(fov), aspect)
			}
		}
		if fit {
			sf, ok, ferr := fitSprite(in.sc.Built, target, in.clip, framesPerDir, cams, anchor, sz.W, sz.H, margin)
			if ferr != nil {
				return usagef("-target: %v", ferr)
			}
			// A subject with no extent on screen keeps the bounding-sphere framing.
			if ok {
				for d := range cams {
					cams[d] = sf.place(cams[d], anchor, sz.W, sz.H)
				}
				atlas.Fit = &spriteFitInfo{Margin: margin, PixelsPerMetre: round4(float32(sf.pxPerMetre))}
			}
		}
		for d := range dirs {
			dirName := spriteDirectionName(d, dirs)
			pivotX, pivotY := projectAnchorPivot(cams[d], anchor, sz.W, sz.H)
			for f := 1; f <= framesPerDir; f++ {
				atlas.Frames = append(atlas.Frames, spriteAtlasFrame{
					Name:      fmt.Sprintf("%s_%04d", dirName, f),
					Direction: dirName,
					DirIndex:  d,
					AngleDeg:  round4(float32(azimuths[d])),
					Frame:     f,
					X:         (f - 1) * sz.W,
					Y:         d * sz.H,
					W:         sz.W,
					H:         sz.H,
					PivotX:    pivotX,
					PivotY:    pivotY,
				})
			}
		}

		// The cells are independent, so they render side by side on replicas of the scene, each posing its own copy, and land on the grid in order.
		cells := len(atlas.Frames)
		nw := 1
		// On the hardware GPU cells render on one replica unless -workers sets more, as kiln frames' do (see framesWorkers).
		if historyFree(in.sc.Built) && (workers > 0 || info.Device != render.DeviceGPU) {
			nw = renderWorkers(workers, cells)
		}
		ws, err := buildReplicas(spriteWorker{in.clip, sess}, nw, func() (spriteWorker, error) {
			rin, err := loadRenderInputs(scenePath, cLoad)
			if err != nil {
				return spriteWorker{}, err
			}
			if diag.HasErrors(rin.ds) || rin.sc == nil || rin.sc.Built == nil || (animFile != "") != (rin.clip != nil) {
				return spriteWorker{}, errors.New("sprite replica: the scene or cutscene did not load as it did the first time")
			}
			if _, err := scene.ApplyVisibility(rin.sc.Built, isoIDs, hideIDs); err != nil {
				return spriteWorker{}, err
			}
			if studio {
				scene.ApplyStudioLighting(rin.sc.Built)
			}
			rs, err := render.NewSession(rin.sc.Built, withParticles(rOpts, rin.clip))
			if err != nil {
				return spriteWorker{}, err
			}
			if err := checkPinned(info.Device, rs); err != nil {
				_ = rs.Close()
				return spriteWorker{}, err
			}
			return spriteWorker{rin.clip, rs}, nil
		}, func(w spriteWorker) { _ = w.sess.Close() })
		if err != nil {
			return err
		}
		defer func() {
			for _, w := range ws[1:] {
				_ = w.sess.Close()
			}
		}()
		type cellResult struct {
			img *image.RGBA
			err error
		}
		var renderErr error
		orderedJobs(ws, cells, func(w spriteWorker, k int) cellResult {
			fr := atlas.Frames[k]
			if w.clip != nil {
				w.clip.Pose(w.clip.Time(fr.Frame))
			}
			cam := *cams[fr.DirIndex]
			cell, _, ferr := w.sess.Frame(&cam)
			if ferr != nil && !errors.Is(ferr, render.ErrEmptyRender) {
				return cellResult{err: fmt.Errorf("dir %s frame %d: %w", fr.Direction, fr.Frame, ferr)}
			}
			if pa != nil {
				cell = media.Downsample(cell, scale, pa.filter == "nearest")
				media.HardAlpha(cell, cell.Rect)
			}
			return cellResult{img: cell}
		}, func(k int, r cellResult) bool {
			if r.err != nil {
				renderErr = r.err
				return false
			}
			blitRGBA(grid, atlas.Frames[k].X, atlas.Frames[k].Y, r.img)
			return true
		})
		if renderErr != nil {
			return renderErr
		}
		doc.Workers = nw
		if pa != nil {
			atlas.PixelArt = pa.apply(grid, sz)
			doc.Palette = atlas.PixelArt.Palette
		}
		sheet := layoutSprites(grid, &atlas, trim, pot)

		if err := writePNGFile(out, sheet); err != nil {
			return err
		}
		if pa != nil {
			if doc.ImportSidecar, err = writePixelArtSidecar(out, &atlas); err != nil {
				return err
			}
		}
		var atlasBytes []byte
		if atlasFormat == "texturepacker" {
			atlasBytes, err = texturePackerAtlas(&atlas)
		} else {
			atlasBytes, err = json.MarshalIndent(atlas, "", "  ")
		}
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(atlasPath), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(atlasPath, append(atlasBytes, '\n')); err != nil {
			return err
		}

		doc.File = out
		doc.Atlas = atlasPath
		doc.AtlasFormat = atlasFormat
		doc.Width = atlas.Width
		doc.Height = atlas.Height
		doc.FramesPerDir = framesPerDir
		doc.PixelSHA256 = render.PixelHash(sheet)
		doc.MS = time.Since(t0).Milliseconds()
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, %d dirs x %d frames)\n%s\n", out, atlas.Width, atlas.Height, dirs, framesPerDir, atlasPath)
			if doc.ImportSidecar != "" {
				fmt.Fprintln(a.stdout, doc.ImportSidecar)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func projectAnchorPivot(cam *scene3d.Camera, anchor math3d.Vec3, w, h int) (float64, float64) {
	if cam == nil || w <= 0 || h <= 0 {
		return 0.5, 0.5
	}
	cp := cam.ViewProj().MulVec4(anchor.Vec4(1))
	if math.Abs(float64(cp.W)) < 1e-6 {
		return 0.5, 0.5
	}
	u := (float64(cp.X/cp.W) + 1.0) * 0.5
	v := (1.0 - float64(cp.Y/cp.W)) * 0.5
	return round4(float32(u)), round4(float32(v))
}

func blitRGBA(dst *image.RGBA, dstX, dstY int, src *image.RGBA) {
	if src == nil {
		return
	}
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	for y := range h {
		srcRow := src.Pix[y*src.Stride : y*src.Stride+w*4]
		dstOff := dst.PixOffset(dstX, dstY+y)
		copy(dst.Pix[dstOff:dstOff+w*4], srcRow)
	}
}

func alphaTrimRect(img *image.RGBA) []int {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	minX, minY := w, h
	maxX, maxY := -1, -1
	for y := range h {
		row := y * img.Stride
		for x := range w {
			if img.Pix[row+x*4+3] > 0 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return nil
	}
	return []int{minX, minY, maxX - minX + 1, maxY - minY + 1}
}
