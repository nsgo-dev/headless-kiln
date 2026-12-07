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
	Version      int                `json:"version"`
	Image        string             `json:"image"`
	Width        int                `json:"width"`
	Height       int                `json:"height"`
	CellWidth    int                `json:"cellWidth"`
	CellHeight   int                `json:"cellHeight"`
	Directions   int                `json:"directions"`
	FramesPerDir int                `json:"framesPerDir"`
	FPS          int                `json:"fps,omitempty"`
	Loop         bool               `json:"loop,omitempty"`
	Ortho        bool               `json:"ortho"`
	Elevation    float64            `json:"elevation"`
	Frames       []spriteAtlasFrame `json:"frames"`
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
	GOARCH       string `json:"goarch"`
	PixelSHA256  string `json:"pixelSha256,omitempty"`
	MS           int64  `json:"ms"`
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
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("sprite takes one scene file, got %d arguments", len(args))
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
		rOpts := render.Options{
			W:           sz.W,
			H:           sz.H,
			SS:          ss,
			MSAA:        msaa,
			Transparent: transparent,
			Shading:     shading,
		}
		sess, err := render.NewSession(in.sc.Built, rOpts)
		if err != nil {
			return err
		}
		defer sess.Close()

		sheetW := framesPerDir * sz.W
		sheetH := dirs * sz.H
		sheet := image.NewRGBA(image.Rect(0, 0, sheetW, sheetH))
		atlas := spriteAtlas{
			Version:      jsonVersion,
			Image:        filepath.Base(out),
			Width:        sheetW,
			Height:       sheetH,
			CellWidth:    sz.W,
			CellHeight:   sz.H,
			Directions:   dirs,
			FramesPerDir: framesPerDir,
			Ortho:        ortho,
			Elevation:    elevation,
			Frames:       make([]spriteAtlasFrame, 0, dirs*framesPerDir),
		}
		if in.clip != nil {
			atlas.FPS = in.clip.FPS
			atlas.Loop = in.clip.Loop
		}

		aspect := float32(sz.W) / float32(sz.H)
		stepDeg := 360.0 / float64(dirs)
		for d := range dirs {
			azDeg := math.Mod(startAngle+float64(d)*stepDeg, 360.0)
			if azDeg < 0 {
				azDeg += 360.0
			}
			var cam *scene3d.Camera
			if ortho {
				cam = scene.OrbitOrthoCamera(unionBounds, float32(azDeg), float32(elevation), aspect)
			} else {
				cam = scene.OrbitCamera(unionBounds, float32(azDeg), float32(elevation), 0, float32(fov), aspect)
			}
			dirName := spriteDirectionName(d, dirs)
			pivotX, pivotY := projectAnchorPivot(cam, anchor, sz.W, sz.H)

			for f := 1; f <= framesPerDir; f++ {
				if in.clip != nil {
					in.clip.Pose(in.clip.Time(f))
				}
				cell, _, ferr := sess.Frame(cam)
				if ferr != nil && !errors.Is(ferr, render.ErrEmptyRender) {
					return fmt.Errorf("dir %s frame %d: %w", dirName, f, ferr)
				}
				dstX := (f - 1) * sz.W
				dstY := d * sz.H
				blitRGBA(sheet, dstX, dstY, cell)
				trim := alphaTrimRect(cell)
				atlas.Frames = append(atlas.Frames, spriteAtlasFrame{
					Name:      fmt.Sprintf("%s_%04d", dirName, f),
					Direction: dirName,
					DirIndex:  d,
					AngleDeg:  round4(float32(azDeg)),
					Frame:     f,
					X:         dstX,
					Y:         dstY,
					W:         sz.W,
					H:         sz.H,
					PivotX:    pivotX,
					PivotY:    pivotY,
					Trim:      trim,
				})
			}
		}

		if err := writePNGFile(out, sheet); err != nil {
			return err
		}
		atlasBytes, err := json.MarshalIndent(atlas, "", "  ")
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
		doc.Width = sheetW
		doc.Height = sheetH
		doc.FramesPerDir = framesPerDir
		doc.PixelSHA256 = render.PixelHash(sheet)
		doc.MS = time.Since(t0).Milliseconds()
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%d, %d dirs x %d frames)\n%s\n", out, sheetW, sheetH, dirs, framesPerDir, atlasPath)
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
