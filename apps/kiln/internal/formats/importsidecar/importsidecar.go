// Package importsidecar writes the NSGo Game import settings sidecar beside an asset (hero.png.import.yaml beside hero.png), which game assets, scenemodel and game release read. Kiln writes it through importsettings so the engine's own validation runs on every write, and keeps what a person or another tool already put in it.
package importsidecar

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
)

// Path returns the sidecar path of the asset at the operating-system path asset.
func Path(asset string) string {
	return asset + importsettings.Suffix
}

// Update reads the sidecar of asset when there is one, lets edit change it, and writes it back with importsettings.Encode, which validates it; a new sidecar starts at importsettings.MinVersion. A sidecar that does not parse is an error rather than overwritten, since it may hold settings no one else has. The file is left untouched when edit changes nothing. It returns the sidecar's path.
func Update(asset string, edit func(f *importsettings.File)) (string, error) {
	p := Path(asset)
	f := &importsettings.File{Version: importsettings.MinVersion}
	old, err := os.ReadFile(p)
	switch {
	case err == nil:
		if f, err = importsettings.Parse(old); err != nil {
			return p, fmt.Errorf("%s: %w", p, err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return p, err
	}
	edit(f)
	data, err := importsettings.Encode(f)
	if err != nil {
		return p, fmt.Errorf("%s: %w", p, err)
	}
	if bytes.Equal(data, old) {
		return p, nil
	}
	return p, mediaexr.WriteFile(p, data)
}

// Read returns the sidecar of asset, or nil when there is none.
func Read(asset string) (*importsettings.File, error) {
	p := Path(asset)
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := importsettings.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return f, nil
}
