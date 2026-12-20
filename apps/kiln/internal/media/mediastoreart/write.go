package mediastoreart

import (
	"encoding/json"
	"image"
	"io"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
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
		Key: sp.Key, Store: sp.Store, Field: sp.Field, Path: sp.File, Width: sp.W, Height: sp.H, Aspect: sp.Aspect,
		Logo: sp.LogoRule, Transparent: sp.Transparent, Opaque: sp.Opaque,
		SafeArea: rect4(sp.Safe.Px(sp.W, sp.H)), SafeSource: sp.SafeSource,
		SubjectRect: rectPtr(as.SubjectRect), LogoRect: rectPtr(as.LogoRect), Doc: sp.Doc,
	}
}

// WriteAssets writes each asset as a PNG at its path under dir; opaque assets are written without an alpha channel.
func WriteAssets(dir string, assets []Asset) error {
	for _, as := range assets {
		p := filepath.Join(dir, filepath.FromSlash(as.Spec.File))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(p, as.Img); err != nil {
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
