package pixellint

import (
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaflash"
)

// Image is one PNG to check and the sprites on it.
type Image struct {
	// File is the PNG's path.
	File  string
	Image *image.NRGBA
	// Sprites are the frames on it, in order; a lone image is one sprite.
	Sprites []Sprite
}

// Sprite is one sprite on an image: its name, "" for a whole image, and its rectangle.
type Sprite struct {
	Name string
	Rect image.Rectangle
}

// atlas is what pixellint reads of a sprite sheet's JSON: kiln sprite's atlas, kiln rotsprite's -angles sheet, and any file of the same shape.
type atlas struct {
	Image  string `json:"image"`
	Frames []struct {
		Name  string `json:"name"`
		X     int    `json:"x"`
		Y     int    `json:"y"`
		W     int    `json:"w"`
		H     int    `json:"h"`
		FlipX bool   `json:"flipX"`
	} `json:"frames"`
}

// Load reads what path names: a PNG, a sprite sheet's atlas JSON whose image it checks frame by frame, or a directory whose PNGs, at any depth and in lexical order, it checks each, without the contact sheet and passes of a kiln frames directory. A cell of non-zero size splits every PNG into a grid of cells of that size instead, leaving out the clear ones.
func Load(path string, cell image.Point) ([]Image, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		var out []Image
		skip := map[string]map[string]bool{}
		err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && p != path && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if d.IsDir() {
				skip[p] = mediaflash.NotFrames(p)
				return nil
			}
			if !strings.EqualFold(filepath.Ext(p), ".png") || skip[filepath.Dir(p)][d.Name()] {
				return nil
			}
			im, err := loadPNG(p, cell)
			if err != nil {
				return err
			}
			out = append(out, im)
			return nil
		})
		if err != nil {
			return nil, err
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("%s holds no .png files", path)
		}
		return out, nil
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		im, err := loadPNG(path, cell)
		if err != nil {
			return nil, err
		}
		return []Image{im}, nil
	case ".json":
		im, err := loadAtlas(path)
		if err != nil {
			return nil, err
		}
		return []Image{im}, nil
	}
	return nil, diag.Usagef("%s: pixellint reads a .png, a sprite sheet's .json atlas or a directory of .png files", path)
}

func readPNG(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if n, ok := src.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n, nil
	}
	b := src.Bounds()
	img := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(img, img.Rect, src, b.Min, draw.Src)
	return img, nil
}

func loadPNG(path string, cell image.Point) (Image, error) {
	img, err := readPNG(path)
	if err != nil {
		return Image{}, err
	}
	im := Image{File: path, Image: img}
	if cell.X <= 0 || cell.Y <= 0 {
		im.Sprites = []Sprite{{Rect: img.Rect}}
		return im, nil
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w%cell.X != 0 || h%cell.Y != 0 {
		return Image{}, diag.Usagef("%s is %dx%d, not a whole number of %dx%d cells", path, w, h, cell.X, cell.Y)
	}
	for y := 0; y < h; y += cell.Y {
		for x := 0; x < w; x += cell.X {
			r := image.Rect(x, y, x+cell.X, y+cell.Y)
			if !isClear(img, r) {
				im.Sprites = append(im.Sprites, Sprite{Name: fmt.Sprintf("cell %d,%d", x/cell.X, y/cell.Y), Rect: r})
			}
		}
	}
	return im, nil
}

// isClear reports whether every pixel of r is fully transparent.
func isClear(img *image.NRGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if img.Pix[img.PixOffset(x, y)+3] != 0 {
				return false
			}
		}
	}
	return true
}

func loadAtlas(path string) (Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Image{}, err
	}
	var a atlas
	if err := json.Unmarshal(data, &a); err != nil {
		return Image{}, fmt.Errorf("%s: %w", path, err)
	}
	if a.Image == "" || len(a.Frames) == 0 {
		return Image{}, fmt.Errorf("%s is not a sprite sheet atlas: it needs an image and frames with x, y, w and h", path)
	}
	file := filepath.Join(filepath.Dir(path), filepath.FromSlash(a.Image))
	img, err := readPNG(file)
	if err != nil {
		return Image{}, err
	}
	im := Image{File: file, Image: img}
	for i, f := range a.Frames {
		if f.FlipX {
			continue // drawn by mirroring another frame
		}
		r := image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H)
		if f.W <= 0 || f.H <= 0 || !r.In(img.Rect) {
			return Image{}, fmt.Errorf("%s: frame %d (%d,%d %dx%d) is not inside the %dx%d image", path, i, f.X, f.Y, f.W, f.H, img.Rect.Dx(), img.Rect.Dy())
		}
		name := f.Name
		if name == "" {
			name = fmt.Sprintf("frame %d", i)
		}
		im.Sprites = append(im.Sprites, Sprite{Name: name, Rect: r})
	}
	return im, nil
}
