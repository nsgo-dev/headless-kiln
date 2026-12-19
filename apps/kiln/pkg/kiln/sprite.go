package kiln

import (
	"errors"
	"fmt"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// Atlas formats BakeSprite writes.
const (
	// SpriteAtlasTexturePacker is TexturePacker's JSON Hash with Aseprite frame tags and slices, which NSGo Game's sprite.LoadAtlas reads.
	SpriteAtlasTexturePacker = spritesheet.FormatTexturePacker
	// SpriteAtlasKiln is Kiln's own JSON, which lists every frame with its subject, clip, direction, points and boxes.
	SpriteAtlasKiln = spritesheet.FormatKiln
)

// SpriteSubject is one subject of a multi-subject sheet: the asset at Scene, or only its object Object and that object's descendants, named ID in frame names (Object, or the file name without extensions, when empty).
type SpriteSubject struct {
	ID     string
	Scene  string
	Object string
}

// SpriteClip is one animation of the sheet: the timeline cutscene Cutscene, named Name in frame and tag names (empty only when it is the one clip), looping when Loop is set and otherwise playing once.
type SpriteClip struct {
	Name     string
	Cutscene string
	Loop     bool
}

// SpritePixelArt turns the sheet into pixel art, as kiln sprite -pixel-art does.
type SpritePixelArt struct {
	// Oversample is the internal render factor, 1 to 8 (0 means 4).
	Oversample int
	// Filter shrinks each cell: "area" (the default) or "nearest".
	Filter string
	// Colors maps the opaque pixels to that many colours chosen by median cut, or PaletteFile (.hex, GIMP .gpl, JASC .pal or .png) to a fixed palette, Dithered when set.
	Colors      int
	PaletteFile string
	Dither      bool
	// Outline, as #rrggbb, draws a 1px outline around each sprite.
	Outline string
}

// SpriteOptions configures BakeSprite. Its fields match kiln sprite's flags; a zero value means the flag's default except where noted.
type SpriteOptions struct {
	// Scene is the asset to bake (any format LoadAsset reads). Subjects, when set, bakes each of them instead, Scene naming the asset of subjects without one.
	Scene    string
	Subjects []SpriteSubject
	// Clips bakes every frame of each cutscene per direction; none bakes a static sprite.
	Clips []SpriteClip
	// Output is the spritesheet PNG; the atlas JSON is written beside it with the extension .json, and the NSGo Game import sidecar as Output + ".import.yaml".
	Output string
	// Width and Height are the cell size (0 means 64).
	Width, Height int
	// FPS is the clips' frame rate (0 means 12).
	FPS int
	// Directions is 1, 2, 4, 8 or 16 (0 means 8).
	Directions int
	// Elevation is the camera elevation in degrees; unlike kiln sprite's 30, 0 looks level. StartAngle is the azimuth of the first direction (0 looks at the front, +Z).
	Elevation, StartAngle float64
	// Perspective uses perspective cameras of vertical field of view FOV degrees (0 means 35) instead of orthographic ones.
	Perspective bool
	FOV         float64
	// SS is the supersampling factor (0 means 1) and MSAA the multisample count, 1 or 4 (0 means 4).
	SS, MSAA int
	// Opaque keeps the background instead of making it transparent.
	Opaque         bool
	StudioLighting bool
	// Shading is a shading mode (empty means ShadingLit).
	Shading string
	// Target frames one object of a single-subject sheet; Isolate and Hide restrict what is drawn.
	Target        string
	Isolate, Hide []string
	PixelArt      *SpritePixelArt
	Trim          bool
	PowerOfTwo    bool
	// NoFit frames each subject's bounding sphere instead of fitting its posed vertices tightly into the cell, Margin pixels from every edge (0 means none, unlike kiln sprite's 1).
	NoFit  bool
	Margin int
	// PixelsPerMetre fixes the fitted scale of every subject; SharedScale uses the largest at which every subject fits.
	PixelsPerMetre float64
	SharedScale    bool
	// Points are object ids or bones projected into every frame as named points; Hitboxes are object ids whose projected bounding boxes every frame records.
	Points, Hitboxes []string
	// Mirror renders only the directions left of the front and records the others as flipX frames reusing the mirrored pixels.
	Mirror bool
	// Device is DeviceAuto (when empty), DeviceGPU or DeviceCPU.
	Device string
	// Workers is how many cells render at once (0 means automatic).
	Workers int
	// AtlasFormat is SpriteAtlasTexturePacker (when empty) or SpriteAtlasKiln.
	AtlasFormat string
}

// SpriteResult is what BakeSprite wrote.
type SpriteResult struct {
	// Image, Atlas and ImportSidecar are the files written (ImportSidecar empty when the sheet needed none).
	Image, Atlas, ImportSidecar string
	Width, Height               int
	// Frames is how many frames the atlas lists, mirrored ones included.
	Frames int
	// Palette is the pixel-art palette, #rrggbb.
	Palette     []string
	Device      DeviceInfo
	PixelSHA256 string
}

// BakeSprite bakes a spritesheet and its atlas as kiln sprite does. A scene that fails to load returns its diagnostics and a nil result; a sheet with nothing visible to frame returns an error that IsEmptyRender reports.
func BakeSprite(opts SpriteOptions) (*SpriteResult, []Diagnostic, error) {
	if opts.Output == "" {
		return nil, nil, errors.New("kiln: BakeSprite needs an Output PNG path")
	}
	def := func(v *int, d int) {
		if *v == 0 {
			*v = d
		}
	}
	def(&opts.Width, 64)
	def(&opts.Height, 64)
	def(&opts.FPS, 12)
	def(&opts.Directions, 8)
	def(&opts.SS, 1)
	def(&opts.MSAA, 4)
	if opts.FOV == 0 {
		opts.FOV = 35
	}
	if opts.Shading == "" {
		opts.Shading = ShadingLit
	}
	if opts.Device == "" {
		opts.Device = DeviceAuto
	}
	if opts.AtlasFormat == "" {
		opts.AtlasFormat = SpriteAtlasTexturePacker
	}
	if opts.AtlasFormat != SpriteAtlasTexturePacker && opts.AtlasFormat != SpriteAtlasKiln {
		return nil, nil, fmt.Errorf("kiln: sprite atlas format must be %q or %q, got %q", SpriteAtlasTexturePacker, SpriteAtlasKiln, opts.AtlasFormat)
	}
	var subjects []spritesheet.Subject
	for _, s := range opts.Subjects {
		sub := spritesheet.Subject{ID: s.ID, Scene: s.Scene, Object: s.Object}
		if sub.Scene == "" {
			sub.Scene = opts.Scene
		}
		if sub.ID == "" {
			sub.ID = s.Object
		}
		if sub.ID == "" {
			sub.ID, _, _ = strings.Cut(filepath.Base(sub.Scene), ".")
		}
		subjects = append(subjects, sub)
	}
	if len(subjects) == 0 {
		subjects = []spritesheet.Subject{{Scene: opts.Scene}}
	}
	clips := make([]spritesheet.Clip, len(opts.Clips))
	for i, c := range opts.Clips {
		clips[i] = spritesheet.Clip{Name: c.Name, File: c.Cutscene, Loop: c.Loop}
	}
	var pa *spritesheet.PixelArtOptions
	if p := opts.PixelArt; p != nil {
		pa = &spritesheet.PixelArtOptions{Oversample: p.Oversample, Filter: p.Filter, Colors: p.Colors, Dither: p.Dither}
		if pa.Oversample == 0 {
			pa.Oversample = 4
		}
		if pa.Filter == "" {
			pa.Filter = "area"
		}
		if p.PaletteFile != "" {
			pal, err := mediacore.ReadPalette(p.PaletteFile)
			if err != nil {
				return nil, nil, err
			}
			pa.Palette = pal
		}
		if p.Outline != "" {
			raw := strings.TrimPrefix(p.Outline, "#")
			v, err := strconv.ParseUint(raw, 16, 32)
			if err != nil || len(raw) != 6 {
				return nil, nil, fmt.Errorf("kiln: sprite outline must be #rrggbb, got %q", p.Outline)
			}
			pa.Outline = &color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
		}
	}
	res, err := spritesheet.Bake(spritesheet.Options{
		Subjects:    subjects,
		Clips:       clips,
		W:           opts.Width,
		H:           opts.Height,
		FPS:         opts.FPS,
		Dirs:        opts.Directions,
		Elevation:   opts.Elevation,
		StartAngle:  opts.StartAngle,
		Ortho:       !opts.Perspective,
		FOV:         opts.FOV,
		SS:          opts.SS,
		MSAA:        opts.MSAA,
		Transparent: !opts.Opaque,
		Studio:      opts.StudioLighting,
		Shading:     opts.Shading,
		Target:      opts.Target,
		Isolate:     opts.Isolate,
		Hide:        opts.Hide,
		PixelArt:    pa,
		Trim:        opts.Trim,
		POT:         opts.PowerOfTwo,
		Fit:         !opts.NoFit && !opts.Perspective,
		Margin:      opts.Margin,
		PPM:         opts.PixelsPerMetre,
		SharedScale: opts.SharedScale,
		Points:      opts.Points,
		Hitboxes:    opts.Hitboxes,
		Mirror:      opts.Mirror,
		Device:      opts.Device,
		Workers:     opts.Workers,
		Image:       filepath.Base(opts.Output),
		Load: func(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
			sc, ds, err := LoadAsset(path, AssetOptions{})
			var in []diag.Diagnostic
			for _, d := range ds {
				in = append(in, toInternalDiag(d))
			}
			if sc == nil {
				return nil, in, err
			}
			return sc.inner, in, err
		},
	})
	var ds []Diagnostic
	if res != nil {
		ds = fromInternalDiags(res.Diagnostics)
	}
	if err != nil {
		return nil, ds, err
	}
	if res.Empty {
		return nil, ds, fmt.Errorf("%w: the sprite has nothing visible to frame", rendercore.ErrEmptyRender)
	}
	if res.Sheet == nil {
		return nil, ds, nil
	}
	out := &SpriteResult{
		Image:       opts.Output,
		Width:       res.Atlas.Width,
		Height:      res.Atlas.Height,
		Frames:      len(res.Atlas.Frames),
		Device:      DeviceInfo{Device: res.Device.Device, Backend: res.Device.Backend, Adapter: res.Device.Adapter, Fallback: res.Device.Fallback},
		PixelSHA256: renderanime.PixelHash(res.Sheet),
	}
	if res.Atlas.PixelArt != nil {
		out.Palette = res.Atlas.PixelArt.Palette
	}
	if out.Atlas, out.ImportSidecar, err = res.Write(opts.Output, opts.AtlasFormat); err != nil {
		return nil, ds, err
	}
	return out, ds, nil
}
