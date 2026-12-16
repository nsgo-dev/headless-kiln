package spritesheet

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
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

// Write writes r's sheet to png (along with any companion normal, depth and motion atlases), its atlas in format beside it (AtlasPath) and the sheet's NSGo Game import sidecar, and returns the paths of the atlas and the sidecar ("" when there was nothing to put in one).
func (r *Result) Write(png, format string) (atlas, sidecar string, err error) {
	if err := os.MkdirAll(filepath.Dir(png), 0o755); err != nil {
		return "", "", err
	}
	if err := media.WritePNG(png, r.Sheet); err != nil {
		return "", "", err
	}
	if r.NormalSheet != nil {
		if err := media.WritePNG(NormalAtlasPath(png), r.NormalSheet); err != nil {
			return "", "", err
		}
	}
	if r.DepthSheet != nil {
		if err := media.WritePNG(DepthAtlasPath(png), r.DepthSheet); err != nil {
			return "", "", err
		}
	}
	if r.MotionSheet != nil {
		if err := media.WritePNG(MotionAtlasPath(png), r.MotionSheet); err != nil {
			return "", "", err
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
	if err := media.WriteFile(atlas, append(data, '\n')); err != nil {
		return "", "", err
	}
	return atlas, sidecar, nil
}
