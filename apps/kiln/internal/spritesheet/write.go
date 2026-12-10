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

// Write writes r's sheet to png, its atlas in format beside it (AtlasPath) and the sheet's NSGo Game import sidecar, and returns the paths of the atlas and the sidecar ("" when there was nothing to put in one).
func (r *Result) Write(png, format string) (atlas, sidecar string, err error) {
	if err := os.MkdirAll(filepath.Dir(png), 0o755); err != nil {
		return "", "", err
	}
	if err := media.WritePNG(png, r.Sheet); err != nil {
		return "", "", err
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
