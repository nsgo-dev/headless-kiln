package spritesheet

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"image"
	"os"
	"path/filepath"
	"strings"
)

// AtlasPath is the atlas JSON written beside the sheet at png.
func AtlasPath(png string) string {
	return strings.TrimSuffix(png, filepath.Ext(png)) + ".json"
}

// NormalAtlasPath is the companion normal-map PNG written beside the sheet at png when -normal-map is set.
func NormalAtlasPath(png string) string {
	return strings.TrimSuffix(png, filepath.Ext(png)) + "_normal.png"
}

// DepthAtlasPath is the companion depth-map PNG written beside the sheet at png when -depth-map is set.
func DepthAtlasPath(png string) string {
	return strings.TrimSuffix(png, filepath.Ext(png)) + "_depth.png"
}

// EmissionAtlasPath is the companion emission PNG written beside the sheet at png when -emission-map is set.
func EmissionAtlasPath(png string) string {
	return strings.TrimSuffix(png, filepath.Ext(png)) + "_emission.png"
}

// MaskAtlasPath is the companion mask PNG written beside the sheet at png when -mask-map is set.
func MaskAtlasPath(png string) string {
	return strings.TrimSuffix(png, filepath.Ext(png)) + "_mask.png"
}

// Write writes r's sheet to png (along with any companion normal, depth, emission, mask and motion atlases), its atlas in format beside it (AtlasPath) and the sheet's NSGo Game import sidecar, and returns the paths of the atlas and the sidecar ("" when there was nothing to put in one).
func (r *Result) Write(png, format string) (atlas, sidecar string, err error) {
	if err := os.MkdirAll(filepath.Dir(png), 0o755); err != nil {
		return "", "", err
	}
	if err := mediaexr.WritePNG(png, r.Sheet); err != nil {
		return "", "", err
	}
	if r.NormalSheet != nil {
		if err := mediaexr.WritePNG(NormalAtlasPath(png), r.NormalSheet); err != nil {
			return "", "", err
		}
	}
	if r.DepthSheet != nil {
		if err := mediaexr.WritePNG(DepthAtlasPath(png), r.DepthSheet); err != nil {
			return "", "", err
		}
	}
	for _, c := range [...]struct {
		path  string
		sheet *image.RGBA
	}{{EmissionAtlasPath(png), r.EmissionSheet}, {MaskAtlasPath(png), r.MaskSheet}, {MotionAtlasPath(png), r.MotionSheet}} {
		if c.sheet != nil {
			if err := mediaexr.WritePNG(c.path, c.sheet); err != nil {
				return "", "", err
			}
		}
	}
	if sidecar, err = writeSidecar(png, r.Atlas); err != nil {
		return "", "", err
	}
	data, err := Encode(r.Atlas, format)
	if err != nil {
		return "", "", err
	}
	atlas = AtlasPath(png)
	if err := mediaexr.WriteFile(atlas, append(data, '\n')); err != nil {
		return "", "", err
	}
	return atlas, sidecar, nil
}
