package mediastoreart

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cursorset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// ManifestFile is the manifest's name inside the output directory.
const ManifestFile = "storeart.json"

// ManifestVersion is the manifest's format version.
const ManifestVersion = 1

// Entry is one written asset in the manifest. Rectangles are [x, y, width, height] in the asset's pixels.
type Entry struct {
	Key   string `json:"key"`
	Store string `json:"store"`
	// Field is the asset's name in the store's upload form.
	Field       string   `json:"field"`
	Path        string   `json:"path"`
	Width       int      `json:"width"`
	Height      int      `json:"height"`
	Format      string   `json:"format"`
	Bytes       int      `json:"bytes,omitempty"`
	MaxBytes    int      `json:"maxBytes,omitempty"`
	View        int      `json:"view,omitempty"`
	Aspect      Aspect   `json:"aspect,omitempty"`
	Logo        LogoRule `json:"logo"`
	Transparent bool     `json:"transparent,omitempty"`
	Opaque      bool     `json:"opaque,omitempty"`
	SafeArea    [4]int   `json:"safeArea"`
	SafeSource  string   `json:"safeSource"`
	SubjectRect *[4]int  `json:"subjectRect,omitempty"`
	LogoRect    *[4]int  `json:"logoRect,omitempty"`
	PixelHash   string   `json:"pixelHash,omitempty"`
	Doc         string   `json:"doc"`
}

// Manifest is storeart.json: the renders, every asset and the store rule warnings.
type Manifest struct {
	Version  int               `json:"version"`
	Input    string            `json:"input"`
	Renders  []Plan            `json:"renders"`
	Assets   []Entry           `json:"assets"`
	Warnings []diag.Diagnostic `json:"warnings"`
}

func rect4(r image.Rectangle) [4]int { return [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()} }

func rectPtr(r image.Rectangle) *[4]int {
	if r.Empty() {
		return nil
	}
	v := rect4(r)
	return &v
}

// EntryOf describes as for the manifest, without its pixel hash.
func EntryOf(as Asset) Entry {
	sp := as.Spec
	return Entry{
		Key: sp.Key, Store: sp.Store, Field: sp.Field, Path: sp.File, Width: sp.W, Height: sp.H,
		Format: sp.format(), Bytes: len(as.Data), MaxBytes: sp.MaxBytes, View: sp.View, Aspect: sp.Aspect,
		Logo: sp.LogoRule, Transparent: sp.Transparent, Opaque: sp.Opaque,
		SafeArea: rect4(sp.Safe.Px(sp.W, sp.H)), SafeSource: sp.SafeSource,
		SubjectRect: rectPtr(as.SubjectRect), LogoRect: rectPtr(as.LogoRect), Doc: sp.Doc,
	}
}

func (sp Spec) format() string {
	if sp.Format == "" {
		return FormatPNG
	}
	return sp.Format
}

// ICOSizes are the entries of a shortcut icon's .ico, the spec's size first: Windows picks the nearest for each shortcut view.
var ICOSizes = []int{256, 48, 32, 16}

// jpegQualities are tried in turn until a JPEG fits its spec's MaxBytes; the last is kept even when it does not, and Validate warns.
var jpegQualities = []int{92, 86, 80, 74, 68, 62, 56, 50}

// Encode encodes every asset in its spec's format into Data: a PNG without an alpha channel when opaque, a baseline JPEG at the highest quality that fits MaxBytes, or an .ico of ICOSizes.
func Encode(assets []Asset) error {
	for i := range assets {
		as := &assets[i]
		var buf bytes.Buffer
		switch f := as.Spec.format(); f {
		case FormatPNG:
			if err := mediaexr.EncodePNG(&buf, as.Img); err != nil {
				return err
			}
		case FormatJPG:
			for _, q := range jpegQualities {
				buf.Reset()
				if err := jpeg.Encode(&buf, as.Img, &jpeg.Options{Quality: q}); err != nil {
					return err
				}
				if as.Spec.MaxBytes == 0 || buf.Len() <= as.Spec.MaxBytes {
					break
				}
			}
		case FormatICO:
			var imgs []*image.NRGBA
			for _, s := range ICOSizes {
				img := as.Img
				if s != img.Rect.Dx() || s != img.Rect.Dy() {
					img = mediatexdelight.Resize(img, s, s)
				}
				n := image.NewNRGBA(img.Rect)
				draw.Draw(n, n.Rect, img, img.Rect.Min, draw.Src)
				imgs = append(imgs, n)
			}
			data, err := cursorset.ICO(imgs)
			if err != nil {
				return fmt.Errorf("%s: %w", as.Spec.Key, err)
			}
			buf.Write(data)
		default:
			return fmt.Errorf("%s: unknown format %q", as.Spec.Key, f)
		}
		as.Data = buf.Bytes()
	}
	return nil
}

// WriteAssets writes each asset at its path under dir, encoding those Encode has not.
func WriteAssets(dir string, assets []Asset) error {
	for i := range assets {
		as := &assets[i]
		if as.Data == nil {
			if err := Encode(assets[i : i+1]); err != nil {
				return err
			}
		}
		p := filepath.Join(dir, filepath.FromSlash(as.Spec.File))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFileAtomic(p, func(w io.Writer) error {
			_, err := w.Write(as.Data)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// WriteManifest writes m as indented JSON to path.
func WriteManifest(path string, m Manifest) error {
	if m.Warnings == nil {
		m.Warnings = []diag.Diagnostic{}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
