// Package spriteframes is the engine of kiln spriteframes: it turns a run of frames from a video model, a screen capture or a render into a keyed, looped, anchored and scaled flipbook, packed as an atlas with frame timing. Keying, loop selection, anchoring and nearest-neighbour scaling are NSGo Game's pkg/tooling/spriteframes; this package reads the frames, measures what those steps leave behind and writes the outputs.
package spriteframes

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaflash"
)

// Sources of a Sequence.
const (
	SourcePNG = "png"
	SourceGIF = "gif"
)

// Sequence is the frames read from the inputs, all the size of the first.
type Sequence struct {
	Frames []*image.NRGBA
	// Durations are each frame's time in milliseconds as a GIF gives it, nil for PNG frames.
	Durations []int
	// Paths are the files read: one per frame for PNG frames, the GIF otherwise.
	Paths  []string
	Source string
	// FPS is the frame rate the manifest.json of a directory of frames names, 0 without one.
	FPS int
}

// Load reads the frames args name: one animated GIF, or PNG frames given as files, directories of PNG files and glob patterns, played in natural order of their paths (frame-2 before frame-10). APNG files are refused, since only their first frame would be read.
func Load(args []string) (*Sequence, error) {
	if len(args) == 0 {
		return nil, errors.New("no inputs")
	}
	if len(args) == 1 && strings.EqualFold(filepath.Ext(args[0]), ".gif") {
		return LoadGIF(args[0])
	}
	seq := &Sequence{Source: SourcePNG}
	var paths []string
	for _, arg := range args {
		if strings.EqualFold(filepath.Ext(arg), ".gif") {
			return nil, fmt.Errorf("%s: a GIF is read on its own, not with other inputs", arg)
		}
		if strings.ContainsAny(arg, "*?[") {
			matches, err := filepath.Glob(arg)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", arg, err)
			}
			n := 0
			for _, m := range matches {
				if strings.EqualFold(filepath.Ext(m), ".png") {
					paths = append(paths, m)
					n++
				}
			}
			if n == 0 {
				return nil, fmt.Errorf("%s matches no PNG files", arg)
			}
			continue
		}
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if info.IsDir() {
			ps, m, err := mediaflash.ListDir(arg)
			if err != nil {
				return nil, err
			}
			if m != nil && m.FPS > 0 && seq.FPS == 0 {
				seq.FPS = m.FPS
			}
			paths = append(paths, ps...)
			continue
		}
		if !strings.EqualFold(filepath.Ext(arg), ".png") {
			return nil, fmt.Errorf("%s: inputs are PNG frames, directories or globs of them, or one GIF", arg)
		}
		paths = append(paths, arg)
	}
	mediaflash.SortNatural(paths)
	for _, p := range paths {
		img, err := readPNG(p)
		if err != nil {
			return nil, err
		}
		if len(seq.Frames) > 0 && img.Rect.Size() != seq.Frames[0].Rect.Size() {
			return nil, fmt.Errorf("%s is %dx%d, but %s is %dx%d: every frame must have the same size", p, img.Rect.Dx(), img.Rect.Dy(), paths[0], seq.Frames[0].Rect.Dx(), seq.Frames[0].Rect.Dy())
		}
		seq.Frames = append(seq.Frames, img)
	}
	seq.Paths = paths
	return seq, nil
}

// readPNG decodes one PNG frame as NRGBA from the origin.
func readPNG(path string) (*image.NRGBA, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// NSGo decodes only an image's first frame publicly, so animated PNGs are refused until it can decode them frame by frame: https://github.com/nsgo-dev/nsgo/issues/5145
	if isAPNG(data) {
		return nil, fmt.Errorf("%s is an animated PNG, which Kiln cannot decode frame by frame: convert it to PNG frames or a GIF first", path)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return toNRGBA(img), nil
}

// isAPNG reports whether data is a PNG with an acTL chunk before its image data, which marks an animated PNG.
func isAPNG(data []byte) bool {
	const sig = "\x89PNG\r\n\x1a\n"
	if !bytes.HasPrefix(data, []byte(sig)) {
		return false
	}
	for p := len(sig); p+8 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[p:]))
		typ := string(data[p+4 : p+8])
		switch typ {
		case "acTL":
			return true
		case "IDAT", "IEND":
			return false
		}
		if n < 0 || p+12+n > len(data) {
			return false
		}
		p += 12 + n
	}
	return false
}

// LoadGIF reads every frame of an animated GIF composited with its disposal methods onto a transparent canvas, each with its delay; delays below mediaflash.MinGIFDelay show for mediaflash.DefaultGIFDelay, as browsers play them.
func LoadGIF(path string) (*Sequence, error) {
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
	seq := &Sequence{Source: SourceGIF, Paths: []string{path}}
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
		out := image.NewNRGBA(canvas.Rect)
		copy(out.Pix, canvas.Pix)
		seq.Frames = append(seq.Frames, out)
		delay := mediaflash.DefaultGIFDelay
		if i < len(g.Delay) && g.Delay[i] >= mediaflash.MinGIFDelay {
			delay = g.Delay[i]
		}
		seq.Durations = append(seq.Durations, delay*10)
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, fr.Rect.Intersect(canvas.Rect), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(canvas.Pix, saved.Pix)
		}
	}
	return seq, nil
}

// toNRGBA returns img's pixels non-premultiplied from the origin, without copying an image that already is.
func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Rect, img, b.Min, draw.Src)
	return out
}
