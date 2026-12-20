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
)

// MaxGridEdge is the most analysis cells along a frame's longer side: larger frames are box-averaged down in linear light, as PEAT analyses a reduced frame. Averaging also blends patterns finer than a cell, which the WCAG thresholds exempt as fine, balanced patterns.
const MaxGridEdge = 160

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

// Sequence is animated content sampled for analysis: every frame box-averaged in linear light onto a grid of at most MaxGridEdge cells along its longer side, with how long it shows.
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
	// frames hold each frame's cells as linear R, G and B, scaled to 0..65535.
	frames [][]uint16
	bg     color.NRGBA
	// cellOf maps each source column and row to its grid column and row.
	cellX, cellY []int
	cellArea     []float64
	// patK is the box a pattern sample averages, patK x patK source pixels, and patW x patH the samples; pats are each frame's pattern results, patFirst and patLast the first and last frames' samples for the loop seam.
	patK, patW, patH  int
	patArea           []float32
	pats              []patStat
	patFirst, patLast *patFrame
}

// srgbLUT linearizes an 8-bit sRGB value per WCAG 2.2's relative luminance definition: https://www.w3.org/TR/WCAG22/#dfn-relative-luminance
var srgbLUT = func() (t [256]float64) {
	for i := range t {
		u := float64(i) / 255
		if u <= 0.04045 {
			t[i] = u / 12.92
		} else {
			t[i] = math.Pow((u+0.055)/1.055, 2.4)
		}
	}
	return t
}()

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
	s := &Sequence{Width: w, Height: h, GridW: gw, GridH: gh, Source: source, bg: bg, cellX: make([]int, w), cellY: make([]int, h), cellArea: make([]float64, gw*gh)}
	for x := range w {
		s.cellX[x] = x * gw / w
	}
	for y := range h {
		s.cellY[y] = y * gh / h
	}
	s.patK = (max(w, h) + MaxPatternEdge - 1) / MaxPatternEdge
	s.patW, s.patH = (w+s.patK-1)/s.patK, (h+s.patK-1)/s.patK
	s.patArea = make([]float32, s.patW*s.patH)
	for y := range h {
		for x := range w {
			s.cellArea[s.cellY[y]*gw+s.cellX[x]]++
			s.patArea[(y/s.patK)*s.patW+x/s.patK]++
		}
	}
	return s, nil
}

// Len returns the number of frames.
func (s *Sequence) Len() int { return len(s.frames) }

// Duration returns the seconds one play of the sequence lasts.
func (s *Sequence) Duration() float64 {
	t := 0.0
	for _, d := range s.Durations {
		t += d
	}
	return t
}

// Add samples img, which shows for dur seconds, as the next frame; transparent pixels are composited over the background in 8-bit sRGB, as a display shows them.
func (s *Sequence) Add(img image.Image, dur float64) error {
	b := img.Bounds()
	if b.Dx() != s.Width || b.Dy() != s.Height {
		return fmt.Errorf("frame %d is %dx%d, the first is %dx%d", len(s.frames)+1, b.Dx(), b.Dy(), s.Width, s.Height)
	}
	if !(dur > 0) || math.IsInf(dur, 0) {
		return fmt.Errorf("frame %d has a duration of %g s; it must be positive", len(s.frames)+1, dur)
	}
	if len(s.frames) >= MaxFrames {
		return fmt.Errorf("more than %d frames", MaxFrames)
	}
	n, ok := img.(*image.NRGBA)
	if !ok || n.Rect.Min != (image.Point{}) {
		n = image.NewNRGBA(image.Rect(0, 0, s.Width, s.Height))
		draw.Draw(n, n.Rect, img, b.Min, draw.Src)
	}
	sum := make([]float64, 3*s.GridW*s.GridH)
	lum := make([]float32, s.patW*s.patH)
	bg := [3]uint32{uint32(s.bg.R), uint32(s.bg.G), uint32(s.bg.B)}
	for y := range s.Height {
		row := n.Pix[y*n.Stride:]
		base := s.cellY[y] * s.GridW
		pbase := (y / s.patK) * s.patW
		for x := range s.Width {
			p := row[4*x : 4*x+4]
			c := 3 * (base + s.cellX[x])
			a := uint32(p[3])
			var lin [3]float64
			for k := range 3 {
				v := uint32(p[k])
				if a < 255 {
					v = (a*v + (255-a)*bg[k] + 127) / 255
				}
				lin[k] = srgbLUT[v]
				sum[c+k] += lin[k]
			}
			lum[pbase+x/s.patK] += float32(0.2126*lin[0] + 0.7152*lin[1] + 0.0722*lin[2])
		}
	}
	f := make([]uint16, len(sum))
	for i := range f {
		f[i] = uint16(math.Round(min(max(sum[i]/s.cellArea[i/3], 0), 1) * 65535))
	}
	for i := range lum {
		lum[i] /= s.patArea[i]
	}
	s.addPattern(lum)
	s.frames = append(s.frames, f)
	s.Durations = append(s.Durations, dur)
	return nil
}

// addPattern finds the next frame's stripe patterns in its samples and matches them, tile by tile, against the frame before.
func (s *Sequence) addPattern(lum []float32) {
	cur := &patFrame{lum: lum}
	var st patStat
	var period int
	cur.mask, st.pairs, period = findPatterns(lum, s.patW, s.patH)
	if cur.mask != nil {
		cur.shift = (period+1)/2 - 1
		st.mask = bitset(cur.mask)
	}
	if prev := s.patLast; prev != nil {
		st.in = motionOf(prev.lum, cur, s.patW, s.patH)
		s.pats[len(s.pats)-1].out = reversedAll(motionOf(lum, prev, s.patW, s.patH))
	} else {
		s.patFirst = cur
	}
	s.patLast = cur
	s.pats = append(s.pats, st)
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

// LoadPNGs reads the PNG files at paths, in order, each showing for 1/fps seconds.
func LoadPNGs(paths []string, fps float64, bg color.NRGBA) (*Sequence, error) {
	if len(paths) == 0 {
		return nil, errors.New("no PNG frames")
	}
	var s *Sequence
	for _, p := range paths {
		img, err := decodePNG(p)
		if err != nil {
			return nil, err
		}
		if s == nil {
			if s, err = NewSequence(img.Bounds().Dx(), img.Bounds().Dy(), bg, SourcePNG); err != nil {
				return nil, fmt.Errorf("%s: %w", p, err)
			}
		}
		if err := s.Add(img, 1/fps); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
	}
	return s, nil
}

// DirManifest is what a directory's manifest.json, as kiln frames writes it, says about its frames.
type DirManifest struct {
	FPS  int  `json:"fps"`
	Loop bool `json:"loop"`
}

// ListDir returns the PNG files directly in dir in natural order (frame-2 before frame-10), and the manifest.json beside them when there is one.
func ListDir(dir string) ([]string, *DirManifest, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	var paths []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".png") {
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
		delay := DefaultGIFDelay
		if i < len(g.Delay) && g.Delay[i] >= MinGIFDelay {
			delay = g.Delay[i]
		}
		if err := s.Add(canvas, float64(delay)/100); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, fr.Rect.Intersect(canvas.Rect), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(canvas.Pix, saved.Pix)
		}
	}
	return s, nil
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
