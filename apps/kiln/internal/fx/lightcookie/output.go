package lightcookie

import (
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"image"
	"os"
	"path/filepath"
	"strings"
)

// ParseLayout checks a cubemap cookie layout: hcross, vcross, strip or faces, the layouts texcubemap writes.
func ParseLayout(raw string) (string, error) {
	l := strings.ToLower(strings.TrimSpace(raw))
	switch l {
	case mediatexdelight.TexCubemapLayoutHCross, mediatexdelight.TexCubemapLayoutVCross, mediatexdelight.TexCubemapLayoutStrip, mediatexdelight.TexCubemapLayoutFaces:
		return l, nil
	}
	return "", fmt.Errorf("layout must be hcross, vcross, strip or faces, got %q", raw)
}

// WriteFaces writes cubemap faces laid out as layout to path, or, for layout faces, as <prefix>_<face>.png files in the directory path. It returns the files written and the size of each image.
func WriteFaces(faces map[string]*image.NRGBA, path, layout, prefix string) (files []string, w, h int, err error) {
	if layout == mediatexdelight.TexCubemapLayoutFaces {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return nil, 0, 0, err
		}
		for _, name := range mediatexdelight.CubeFaceNames() {
			f := filepath.Join(path, prefix+"_"+name+".png")
			if err := mediaexr.WritePNG(f, faces[name]); err != nil {
				return nil, 0, 0, err
			}
			files = append(files, f)
		}
		b := faces["px"].Bounds()
		return files, b.Dx(), b.Dy(), nil
	}
	img, err := mediatexdelight.AssembleCubemap(faces, layout)
	if err != nil {
		return nil, 0, 0, err
	}
	if err := writePNG(path, img); err != nil {
		return nil, 0, 0, err
	}
	return []string{path}, img.Bounds().Dx(), img.Bounds().Dy(), nil
}

func writePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return mediaexr.WritePNG(path, img)
}

// CookieReport describes a written cookie.
type CookieReport struct {
	Files      []string `json:"files"`
	Preset     string   `json:"preset"`
	Kind       string   `json:"kind"`
	Layout     string   `json:"layout,omitempty"`
	Size       int      `json:"size"`
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	Seed       int64    `json:"seed"`
	Softness   float64  `json:"softness"`
	Border     int      `json:"border,omitempty"`
	Count      int      `json:"count"`
	Rows       int      `json:"rows,omitempty"`
	Color      bool     `json:"color"`
	ColorSpace string   `json:"colorSpace"`
	Mean       float64  `json:"mean"`
	Open       float64  `json:"open"`
}

// WriteCookie generates the cookie opts describes and writes it: a spot cookie to path, a point cookie as WriteFaces does.
func WriteCookie(opts Options, path, layout, prefix string) (CookieReport, error) {
	c, err := Generate(opts)
	if err != nil {
		return CookieReport{}, err
	}
	p, _ := findPreset(opts.Preset)
	rep := CookieReport{
		Preset: p.name, Kind: opts.Kind, Size: opts.Size, Seed: opts.Seed, Softness: opts.Softness,
		Count: c.Count, Color: c.Color, ColorSpace: colorSpace(opts.Linear), Mean: round4(c.Mean), Open: round4(c.Open),
	}
	if p.name == "window" {
		rep.Rows = c.Rows
	}
	if opts.Kind == KindSpot {
		if err := writePNG(path, c.Spot); err != nil {
			return CookieReport{}, err
		}
		rep.Files = []string{path}
		rep.Width, rep.Height = opts.Size, opts.Size
		rep.Border = opts.Border
		return rep, nil
	}
	rep.Layout = layout
	rep.Files, rep.Width, rep.Height, err = WriteFaces(c.Faces, path, layout, prefix)
	if err != nil {
		return CookieReport{}, err
	}
	return rep, nil
}

func colorSpace(linear bool) string {
	if linear {
		return "linear"
	}
	return "srgb"
}

func round4(v float64) float64 {
	return float64(int64(v*10000+0.5)) / 10000
}
