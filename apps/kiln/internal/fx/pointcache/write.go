package pointcache

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Format is the file kind a cache is written as.
type Format string

const (
	// PCache is Unity VFX Graph's point cache.
	PCache Format = "pcache"
	// EXR is float32 RGBA point textures.
	EXR Format = "exr"
	// PNG is 16-bit RGBA point textures quantized over each attribute's range.
	PNG Format = "png"
)

// Formats lists the formats in the order kiln pcache documents them.
var Formats = []Format{PCache, EXR, PNG}

// WritePCache writes c's attrs to path as a .pcache, ascii or binary.
func WritePCache(path string, c *Cloud, attrs []Attr, binaryFormat bool, comments []string) error {
	return mediaexr.WriteFileAtomic(path, func(w io.Writer) error { return EncodePCache(w, c, attrs, binaryFormat, comments) })
}

// TexturePaths returns the file of each attribute's point texture and the sidecar for a position texture at path: the position texture is path itself, and <stem>.<attribute><ext> and <stem>.json sit beside it.
func TexturePaths(path string, attrs []Attr) (files map[Attr]string, sidecar string) {
	ext := filepath.Ext(path)
	stem := strings.TrimSuffix(path, ext)
	files = map[Attr]string{}
	for _, a := range attrs {
		if a == Position {
			files[a] = path
		} else {
			files[a] = stem + "." + string(a) + ext
		}
	}
	return files, stem + ".json"
}

// WriteTextures writes one point texture per attribute of attrs and the sidecar describing them, as TexturePaths names them, and returns the sidecar. meta supplies the sidecar's mode, seed and uniform fields; the rest comes from c.
func WriteTextures(path string, c *Cloud, attrs []Attr, format Format, meta Sidecar) (Sidecar, error) {
	files, sidecarPath := TexturePaths(path, attrs)
	w, h := Layout(c.Len())
	sc := meta
	sc.Version, sc.Count, sc.Width, sc.Height, sc.Order = SidecarVersion, c.Len(), w, h, PointOrder
	sc.Bounds = SidecarBound{Min: c.Min, Max: c.Max}
	sc.Textures = nil
	for _, a := range attrs {
		var t SidecarTexture
		var err error
		switch format {
		case EXR:
			var img *mediaexr.LinearImage
			img, t = FloatTexture(c, a)
			err = mediaexr.WriteLinearEXR(files[a], img, true)
		case PNG:
			img, tt := UnormTexture(c, a)
			t = tt
			err = mediaexr.WritePNG(files[a], img)
		default:
			return Sidecar{}, fmt.Errorf("pointcache: %q is not a point texture format", format)
		}
		if err != nil {
			return Sidecar{}, err
		}
		t.File = filepath.Base(files[a])
		sc.Textures = append(sc.Textures, t)
	}
	data, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return Sidecar{}, err
	}
	if err := mediaexr.WriteFile(sidecarPath, append(data, '\n')); err != nil {
		return Sidecar{}, err
	}
	return sc, nil
}
