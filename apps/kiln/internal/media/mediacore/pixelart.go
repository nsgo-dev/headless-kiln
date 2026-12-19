package mediacore

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Pixel-art post-processing for sprites: every step is integer arithmetic on 8-bit pixels, so its result depends only on its input.

// MaxPalette is the largest palette Quantize and ReadPalette accept.
const MaxPalette = 256

// Downsample shrinks src, whose size is a multiple of factor, by factor: nearest takes the pixel at the centre of each factor x factor block, otherwise each output pixel is the rounded mean of its block (area filtering). A factor of 1 returns a copy.
func Downsample(src *image.RGBA, factor int, nearest bool) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx()/factor, b.Dy()/factor))
	if !nearest {
		boxDownscale(dst, image.Point{}, src, factor)
		return dst
	}
	half := factor / 2
	for y := range dst.Rect.Dy() {
		for x := range dst.Rect.Dx() {
			s := src.PixOffset(b.Min.X+x*factor+half, b.Min.Y+y*factor+half)
			copy(dst.Pix[dst.PixOffset(x, y):dst.PixOffset(x, y)+4], src.Pix[s:s+4])
		}
	}
	return dst
}

// HardAlpha makes every pixel of img in r fully opaque or fully transparent: a pixel whose alpha is at least half becomes opaque with its colour un-premultiplied, the rest become transparent black. Pixel art then has no semi-transparent edges.
func HardAlpha(img *image.RGBA, r image.Rectangle) {
	r = r.Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p := img.Pix[img.PixOffset(x, y):][:4]
			a := uint32(p[3])
			if a < 128 {
				p[0], p[1], p[2], p[3] = 0, 0, 0, 0
				continue
			}
			for c := range 3 {
				p[c] = uint8(min(255, (uint32(p[c])*255+a/2)/a))
			}
			p[3] = 255
		}
	}
}

// colorCount is a colour of the opaque pixels and how many pixels have it.
type colorCount struct {
	c [3]uint8
	n int
}

// MedianCut returns a palette of at most n colours for the opaque pixels of img, by median cut: starting from one box holding every colour, it splits the box with the widest channel range at the pixel-weighted median of that channel until there are n boxes or no box holds two colours, and each box gives the pixel-weighted mean of its colours. Ties go to the earlier box and the lower channel (red, green, blue), so the result depends only on img's pixels. The palette is sorted darkest first.
func MedianCut(img *image.RGBA, n int) []color.RGBA {
	counts := map[[3]uint8]int{}
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] == 255 {
			counts[[3]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2]}]++
		}
	}
	if len(counts) == 0 || n < 1 {
		return nil
	}
	all := make([]colorCount, 0, len(counts))
	for c, k := range counts {
		all = append(all, colorCount{c, k})
	}
	slices.SortFunc(all, func(a, b colorCount) int { return cmp.Compare(pack(a.c), pack(b.c)) })
	boxes := [][]colorCount{all}
	for len(boxes) < n {
		bi, ch, best := -1, 0, 0
		for i, box := range boxes {
			if len(box) < 2 {
				continue
			}
			for c := range 3 {
				lo, hi := box[0].c[c], box[0].c[c]
				for _, e := range box {
					lo, hi = min(lo, e.c[c]), max(hi, e.c[c])
				}
				if r := int(hi - lo); r > best || bi < 0 {
					bi, ch, best = i, c, r
				}
			}
		}
		if bi < 0 {
			break
		}
		box := boxes[bi]
		slices.SortFunc(box, func(a, b colorCount) int {
			return cmp.Or(cmp.Compare(a.c[ch], b.c[ch]), cmp.Compare(pack(a.c), pack(b.c)))
		})
		total := 0
		for _, e := range box {
			total += e.n
		}
		cut, cum := 1, 0
		for i, e := range box {
			cum += e.n
			if 2*cum >= total {
				cut = i + 1
				break
			}
		}
		cut = min(max(cut, 1), len(box)-1)
		boxes = slices.Insert(slices.Delete(boxes, bi, bi+1), bi, box[:cut:cut], box[cut:])
	}
	pal := make([]color.RGBA, 0, len(boxes))
	for _, box := range boxes {
		var sum [3]int
		total := 0
		for _, e := range box {
			for c := range 3 {
				sum[c] += int(e.c[c]) * e.n
			}
			total += e.n
		}
		pal = append(pal, color.RGBA{R: uint8((sum[0] + total/2) / total), G: uint8((sum[1] + total/2) / total), B: uint8((sum[2] + total/2) / total), A: 255})
	}
	pal = SortPalette(pal)
	return pal
}

// SortPalette sorts pal darkest first by integer luma (2R+5G+B), then by colour, and drops repeated colours.
func SortPalette(pal []color.RGBA) []color.RGBA {
	luma := func(c color.RGBA) int { return 2*int(c.R) + 5*int(c.G) + int(c.B) }
	slices.SortFunc(pal, func(a, b color.RGBA) int {
		return cmp.Or(cmp.Compare(luma(a), luma(b)), cmp.Compare(pack([3]uint8{a.R, a.G, a.B}), pack([3]uint8{b.R, b.G, b.B})))
	})
	return slices.Compact(pal)
}

func pack(c [3]uint8) uint32 { return uint32(c[0])<<16 | uint32(c[1])<<8 | uint32(c[2]) }

// bayer4 is the 4x4 ordered-dither threshold matrix.
var bayer4 = [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

// Quantize maps every opaque pixel of img to the nearest colour of pal by squared RGB distance, the earlier colour on a tie. With dither it first offsets each channel by a 4x4 ordered (Bayer) threshold whose spread is 255 / (cube root of the palette size, rounded down, + 1), so flat gradients become a regular pattern of neighbouring palette colours. Transparent pixels are left alone.
func Quantize(img *image.RGBA, pal []color.RGBA, dither bool) {
	if len(pal) == 0 {
		return
	}
	spread := 0
	if dither {
		k := 1
		for (k+1)*(k+1)*(k+1) <= len(pal) {
			k++
		}
		spread = 255 / (k + 1)
	}
	cache := map[[3]int]color.RGBA{}
	b := img.Rect
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			p := img.Pix[img.PixOffset(x, y):][:4]
			if p[3] != 255 {
				continue
			}
			off := 0
			if dither {
				off = (2*bayer4[(y-b.Min.Y)&3][(x-b.Min.X)&3]+1)*spread/32 - spread/2
			}
			key := [3]int{int(p[0]) + off, int(p[1]) + off, int(p[2]) + off}
			c, ok := cache[key]
			if !ok {
				c = nearestColor(key, pal)
				cache[key] = c
			}
			p[0], p[1], p[2] = c.R, c.G, c.B
		}
	}
}

func nearestColor(v [3]int, pal []color.RGBA) color.RGBA {
	best, bestD := pal[0], -1
	for _, c := range pal {
		dr, dg, db := v[0]-int(c.R), v[1]-int(c.G), v[2]-int(c.B)
		if d := dr*dr + dg*dg + db*db; bestD < 0 || d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

// Outline draws a 1-pixel outline of col around the opaque pixels of img inside cell: every transparent pixel of the cell with an opaque pixel left, right, above or below it in the cell becomes col. Pixels outside the cell are neither read nor written.
func Outline(img *image.RGBA, cell image.Rectangle, col color.RGBA) {
	cell = cell.Intersect(img.Rect)
	opaque := func(x, y int) bool {
		return image.Pt(x, y).In(cell) && img.Pix[img.PixOffset(x, y)+3] == 255
	}
	var edge []image.Point
	for y := cell.Min.Y; y < cell.Max.Y; y++ {
		for x := cell.Min.X; x < cell.Max.X; x++ {
			if img.Pix[img.PixOffset(x, y)+3] == 0 && (opaque(x-1, y) || opaque(x+1, y) || opaque(x, y-1) || opaque(x, y+1)) {
				edge = append(edge, image.Pt(x, y))
			}
		}
	}
	for _, p := range edge {
		img.SetRGBA(p.X, p.Y, color.RGBA{R: col.R, G: col.G, B: col.B, A: 255})
	}
}

// ReadPalette reads a fixed palette: a .hex file, one RRGGBB colour per line as Lospec exports it (a leading # and blank lines are allowed), a GIMP .gpl or JASC .pal file, or a .png whose distinct opaque colours, in reading order, are the palette. It refuses an empty palette and one of more than MaxPalette colours.
func ReadPalette(path string) ([]color.RGBA, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pal []color.RGBA
	switch strings.ToLower(filepath.Ext(path)) {
	case ".hex":
		sc := bufio.NewScanner(bytes.NewReader(data))
		for line := 1; sc.Scan(); line++ {
			s := strings.TrimPrefix(strings.TrimSpace(sc.Text()), "#")
			if s == "" {
				continue
			}
			v, err := strconv.ParseUint(s, 16, 32)
			if len(s) != 6 || err != nil {
				return nil, fmt.Errorf("%s:%d: %q is not a colour RRGGBB", path, line, sc.Text())
			}
			pal = append(pal, color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255})
		}
	case ".gpl":
		if pal, err = readGPL(path, data); err != nil {
			return nil, err
		}
	case ".pal":
		if pal, err = readJASC(path, data); err != nil {
			return nil, err
		}
	case ".png":
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		seen := map[color.RGBA]bool{}
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y && len(pal) <= MaxPalette; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				n := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
				c := color.RGBA{R: n.R, G: n.G, B: n.B, A: 255}
				if n.A == 255 && !seen[c] {
					seen[c] = true
					pal = append(pal, c)
				}
			}
		}
	default:
		return nil, fmt.Errorf("%s: a palette is a .hex file (one RRGGBB per line), a GIMP .gpl or JASC .pal file, or a .png of its colours", path)
	}
	switch {
	case len(pal) == 0:
		return nil, fmt.Errorf("%s holds no colours", path)
	case len(pal) > MaxPalette:
		return nil, fmt.Errorf("%s holds %d colours, more than %d", path, len(pal), MaxPalette)
	}
	return pal, nil
}

// paletteRGB reads the first three whitespace-separated fields of a .gpl or .pal colour line as 0-255 channels; GIMP allows a colour name after them.
func paletteRGB(path string, line int, text string, fields []string) (color.RGBA, error) {
	if len(fields) < 3 {
		return color.RGBA{}, fmt.Errorf("%s:%d: %q is not a colour R G B", path, line, text)
	}
	var c [3]uint8
	for i := range c {
		v, err := strconv.ParseUint(fields[i], 10, 8)
		if err != nil {
			return color.RGBA{}, fmt.Errorf("%s:%d: %q is not a colour R G B of 0-255 each", path, line, text)
		}
		c[i] = uint8(v)
	}
	return color.RGBA{R: c[0], G: c[1], B: c[2], A: 255}, nil
}

// readGPL reads a GIMP palette: a "GIMP Palette" line, optional Name: and Columns: lines, # comments, and one "R G B [name]" line per colour.
func readGPL(path string, data []byte) ([]color.RGBA, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	var pal []color.RGBA
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if line == 1 {
			if text != "GIMP Palette" {
				return nil, fmt.Errorf("%s:1: a .gpl palette starts with \"GIMP Palette\", got %q", path, text)
			}
			continue
		}
		if text == "" || strings.HasPrefix(text, "#") || strings.HasPrefix(text, "Name:") || strings.HasPrefix(text, "Columns:") {
			continue
		}
		c, err := paletteRGB(path, line, text, strings.Fields(text))
		if err != nil {
			return nil, err
		}
		pal = append(pal, c)
	}
	return pal, sc.Err()
}

// readJASC reads a JASC (Paint Shop Pro) palette, as Lospec and Aseprite write .pal files: "JASC-PAL", the version 0100, the colour count, and one "R G B" line per colour.
func readJASC(path string, data []byte) ([]color.RGBA, error) {
	if bytes.HasPrefix(data, []byte("RIFF")) {
		return nil, fmt.Errorf("%s: a binary RIFF .pal palette is not supported; export it as JASC-PAL", path)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	var pal []color.RGBA
	count := -1
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		switch {
		case line == 1:
			if text != "JASC-PAL" {
				return nil, fmt.Errorf("%s:1: a .pal palette starts with JASC-PAL, got %q", path, text)
			}
			continue
		case line == 2:
			continue // the format version, 0100
		case line == 3:
			n, err := strconv.Atoi(text)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("%s:3: %q is not a colour count", path, text)
			}
			count = n
			continue
		case text == "":
			continue
		}
		c, err := paletteRGB(path, line, text, strings.Fields(text))
		if err != nil {
			return nil, err
		}
		pal = append(pal, c)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if count >= 0 && count != len(pal) {
		return nil, fmt.Errorf("%s: says %d colours but lists %d", path, count, len(pal))
	}
	return pal, nil
}

// HexColor writes c as #rrggbb.
func HexColor(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
