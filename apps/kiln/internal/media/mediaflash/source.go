package mediaflash

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/a11y/flash"
)

// MaxGridEdge is the most analysis cells along a frame's longer side: larger frames are box-averaged down in linear light, as PEAT analyses a reduced frame. Averaging also blends patterns finer than a cell, which the WCAG thresholds exempt as fine, balanced patterns.
const MaxGridEdge = flash.DefaultGrid

// MaxFrames bounds a sequence, four minutes at 30 frames per second.
const MaxFrames = 7200

// MaxDimension bounds a frame's width and height in pixels.
const MaxDimension = 8192

// Sources a Sequence comes from.
const (
	SourcePNG   = "png"
	SourceGIF   = "gif"
	SourceSheet = "sheet"
	SourceScene = "scene"
)

// Sequence is animated content to analyse: its frames, with how long each shows. Frames read from PNG files stay on disk and a GIF stays encoded until Analyze reads them, so long sequences need not fit in memory.
type Sequence struct {
	// Width and Height are the frames' size in pixels; GridW and GridH the analysis grid's in cells.
	Width, Height int
	GridW, GridH  int
	// Durations are the seconds each frame shows.
	Durations []float64
	// Loop says the source repeats, as a GIF with a loop count does.
	Loop bool
	// Source is where the frames came from: SourcePNG, SourceGIF, SourceSheet or SourceScene.
	Source string
	bg     color.NRGBA
	// frames hold each frame, as an image or the PNG file to decode; gif replaces them for a GIF, composited frame by frame as it is read.
	frames []frameSource
	gif    *gif.GIF
}

// frameSource is one frame: img, or the PNG file at path.
type frameSource struct {
	img  image.Image
	path string
}

// linearToSRGB8 encodes a linear value as an 8-bit sRGB value.
func linearToSRGB8(c float64) uint8 {
	c = min(max(c, 0), 1)
	var u float64
	if c <= 0.0031308 {
		u = 12.92 * c
	} else {
		u = 1.055*math.Pow(c, 1/2.4) - 0.055
	}
	return uint8(math.Round(u * 255))
}

// NewSequence returns an empty sequence of w x h frames; bg is the colour transparent pixels show over.
func NewSequence(w, h int, bg color.NRGBA, source string) (*Sequence, error) {
	if w < 1 || h < 1 || w > MaxDimension || h > MaxDimension {
		return nil, fmt.Errorf("frames must be 1 to %d pixels on a side, got %dx%d", MaxDimension, w, h)
	}
	gw, gh := w, h
	if edge := max(w, h); edge > MaxGridEdge {
		s := float64(MaxGridEdge) / float64(edge)
		gw = max(1, int(math.Round(float64(w)*s)))
		gh = max(1, int(math.Round(float64(h)*s)))
	}
	bg.A = 255
	return &Sequence{Width: w, Height: h, GridW: gw, GridH: gh, Source: source, bg: bg}, nil
}

// Len returns the number of frames.
func (s *Sequence) Len() int { return len(s.Durations) }

// Duration returns the seconds one play of the sequence lasts.
func (s *Sequence) Duration() float64 {
	t := 0.0
	for _, d := range s.Durations {
		t += d
	}
	return t
}

// Add appends a copy of img, which shows for dur seconds, as the next frame; transparent pixels are composited over the background in 8-bit sRGB, as a display shows them.
func (s *Sequence) Add(img image.Image, dur float64) error {
	if err := s.check(img.Bounds().Dx(), img.Bounds().Dy(), dur); err != nil {
		return err
	}
	s.frames = append(s.frames, frameSource{img: toNRGBA(img)})
	s.Durations = append(s.Durations, dur)
	return nil
}

// check reports why a w x h frame showing for dur seconds cannot be the next frame.
func (s *Sequence) check(w, h int, dur float64) error {
	if w != s.Width || h != s.Height {
		return fmt.Errorf("frame %d is %dx%d, the first is %dx%d", s.Len()+1, w, h, s.Width, s.Height)
	}
	if !(dur > 0) || math.IsInf(dur, 0) {
		return fmt.Errorf("frame %d has a duration of %g s; it must be positive", s.Len()+1, dur)
	}
	if s.Len() >= MaxFrames {
		return fmt.Errorf("more than %d frames", MaxFrames)
	}
	return nil
}

// toNRGBA returns img as an NRGBA image of its own at the origin, converting it as draw.Src does, so every source composites over the background alike.
func toNRGBA(img image.Image) *image.NRGBA {
	b := img.Bounds()
	n := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(n, n.Rect, img, b.Min, draw.Src)
	return n
}

// each calls fn with every frame in order.
func (s *Sequence) each(fn func(image.Image) error) error {
	if s.gif != nil {
		return composeGIF(s.gif, s.Width, s.Height, func(img *image.NRGBA, _ int) error { return fn(img) })
	}
	for i, f := range s.frames {
		img := f.img
		if img == nil {
			d, err := decodePNG(f.path)
			if err != nil {
				return err
			}
			if b := d.Bounds(); b.Dx() != s.Width || b.Dy() != s.Height {
				return fmt.Errorf("%s: frame %d is %dx%d, the first is %dx%d", f.path, i+1, b.Dx(), b.Dy(), s.Width, s.Height)
			}
			img = d
			if n, ok := d.(*image.NRGBA); !ok || n.Rect.Min != (image.Point{}) {
				img = toNRGBA(d)
			}
		}
		if err := fn(img); err != nil {
			return err
		}
	}
	return nil
}

// decodePNG reads one PNG file.
func decodePNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return img, nil
}

// pngSize reads a PNG file's size from its header.
func pngSize(path string) (int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil {
		return 0, 0, fmt.Errorf("%s: %w", path, err)
	}
	return c.Width, c.Height, nil
}

// LoadPNGs lists the PNG files at paths, in order, each showing for 1/fps seconds; it reads their sizes now and their pixels when the sequence is analysed.
func LoadPNGs(paths []string, fps float64, bg color.NRGBA) (*Sequence, error) {
	if len(paths) == 0 {
		return nil, errors.New("no PNG frames")
	}
	var s *Sequence
	for _, p := range paths {
		w, h, err := pngSize(p)
		if err != nil {
			return nil, err
		}
		if s == nil {
			if s, err = NewSequence(w, h, bg, SourcePNG); err != nil {
				return nil, fmt.Errorf("%s: %w", p, err)
			}
		}
		if err := s.check(w, h, 1/fps); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		s.frames = append(s.frames, frameSource{path: p})
		s.Durations = append(s.Durations, 1/fps)
	}
	return s, nil
}

// DirManifest is what a directory's manifest.json, as kiln frames writes it, says about its frames.
type DirManifest struct {
	FPS  int  `json:"fps"`
	Loop bool `json:"loop"`
}

// NotFrames returns the names of the pictures in dir that kiln frames and turntable write beside the frames, by the manifest.json they leave there: the contact sheet, and the passes of frames that have a picture of their own. It is empty for any other directory.
func NotFrames(dir string) map[string]bool {
	var m struct {
		Rendered []struct {
			File   string            `json:"file"`
			Passes map[string]string `json:"passes"`
		} `json:"rendered"`
		ContactSheet string `json:"contactSheet"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil || json.Unmarshal(data, &m) != nil || len(m.Rendered) == 0 {
		return nil
	}
	// A run without a contact sheet leaves an earlier run's in place, under the one name it has.
	out := map[string]bool{"contact.png": true}
	if m.ContactSheet != "" {
		out[m.ContactSheet] = true
	}
	for _, f := range m.Rendered {
		if f.File == "" {
			continue
		}
		for _, p := range f.Passes {
			out[p] = true
		}
	}
	return out
}

// ListDir returns the PNG files directly in dir in natural order (frame-2 before frame-10) without those NotFrames names, and the manifest.json beside them when there is one.
func ListDir(dir string) ([]string, *DirManifest, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	var paths []string
	skip := NotFrames(dir)
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".png") && !skip[e.Name()] {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	if len(paths) == 0 {
		return nil, nil, fmt.Errorf("%s holds no PNG files", dir)
	}
	SortNatural(paths)
	var m *DirManifest
	if data, err := os.ReadFile(filepath.Join(dir, "manifest.json")); err == nil {
		m = &DirManifest{}
		if err := json.Unmarshal(data, m); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", filepath.Join(dir, "manifest.json"), err)
		}
	}
	return paths, m, nil
}

// SortNatural sorts paths so runs of digits compare as numbers.
func SortNatural(paths []string) {
	slices.SortStableFunc(paths, func(a, b string) int {
		if c := naturalCompare(a, b); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
}

func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		da, db := digitRun(a), digitRun(b)
		if da > 0 && db > 0 {
			na, nb := strings.TrimLeft(a[:da], "0"), strings.TrimLeft(b[:db], "0")
			if c := cmp.Compare(len(na), len(nb)); c != 0 {
				return c
			}
			if c := strings.Compare(na, nb); c != 0 {
				return c
			}
			a, b = a[da:], b[db:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func digitRun(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i
}

// MinGIFDelay is the shortest GIF frame delay honoured, in hundredths of a second: shorter delays show for DefaultGIFDelay, as browsers play them.
const (
	MinGIFDelay     = 2
	DefaultGIFDelay = 10
)

// LoadGIF reads every frame of a GIF, composited with its disposal methods, each showing for its delay; Loop is set when the GIF repeats.
func LoadGIF(path string, bg color.NRGBA) (*Sequence, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(g.Image) == 0 {
		return nil, fmt.Errorf("%s has no frames", path)
	}
	w, h := g.Config.Width, g.Config.Height
	if w == 0 || h == 0 {
		w, h = g.Image[0].Rect.Max.X, g.Image[0].Rect.Max.Y
	}
	s, err := NewSequence(w, h, bg, SourceGIF)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	s.Loop = g.LoopCount >= 0
	for i := range g.Image {
		delay := DefaultGIFDelay
		if i < len(g.Delay) && g.Delay[i] >= MinGIFDelay {
			delay = g.Delay[i]
		}
		if err := s.check(w, h, float64(delay)/100); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		s.Durations = append(s.Durations, float64(delay)/100)
	}
	s.gif = g
	return s, nil
}

// composeGIF composites g's frames on a w x h canvas with their disposal methods and calls fn with the canvas after each frame is drawn; fn must not keep the canvas.
func composeGIF(g *gif.GIF, w, h int, fn func(*image.NRGBA, int) error) error {
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	var saved *image.NRGBA
	for i, fr := range g.Image {
		disposal := byte(0)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			saved = image.NewNRGBA(canvas.Rect)
			copy(saved.Pix, canvas.Pix)
		}
		draw.Draw(canvas, fr.Rect.Intersect(canvas.Rect), fr, fr.Rect.Min, draw.Over)
		if err := fn(canvas, i); err != nil {
			return err
		}
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, fr.Rect.Intersect(canvas.Rect), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(canvas.Pix, saved.Pix)
		}
	}
	return nil
}

// LoadSheet reads a flipbook sheet of cols x rows equal cells, left to right and top to bottom, using the first count cells (0 for all), each showing for 1/fps seconds.
func LoadSheet(path string, cols, rows, count int, fps float64, bg color.NRGBA) (*Sequence, error) {
	img, err := decodePNG(path)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	if cols < 1 || rows < 1 || b.Dx()%cols != 0 || b.Dy()%rows != 0 {
		return nil, fmt.Errorf("%s is %dx%d pixels, which a %dx%d grid does not divide into equal cells", path, b.Dx(), b.Dy(), cols, rows)
	}
	if count == 0 {
		count = cols * rows
	}
	if count < 1 || count > cols*rows {
		return nil, fmt.Errorf("a %dx%d grid holds 1 to %d frames, got %d", cols, rows, cols*rows, count)
	}
	cw, ch := b.Dx()/cols, b.Dy()/rows
	s, err := NewSequence(cw, ch, bg, SourceSheet)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	cell := image.NewNRGBA(image.Rect(0, 0, cw, ch))
	for i := range count {
		x, y := b.Min.X+(i%cols)*cw, b.Min.Y+(i/cols)*ch
		draw.Draw(cell, cell.Rect, img, image.Pt(x, y), draw.Src)
		if err := s.Add(cell, 1/fps); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return s, nil
}

// ParseBackground reads a background colour as RRGGBB hex, with or without a leading #.
func ParseBackground(s string) (color.NRGBA, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	var v [3]uint8
	if len(h) != 6 {
		return color.NRGBA{}, fmt.Errorf("want a RRGGBB hex colour such as 000000, got %q", s)
	}
	for i := range 3 {
		n, err := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("want a RRGGBB hex colour such as 000000, got %q", s)
		}
		v[i] = uint8(n)
	}
	return color.NRGBA{v[0], v[1], v[2], 255}, nil
}
