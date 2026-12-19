package clitest3

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

// loadAtlas loads a TexturePacker atlas with NSGo Game's sprite.LoadAtlas.
func LoadAtlas(t *testing.T, png, data []byte) *sprite.Atlas {
	t.Helper()
	a, err := sprite.LoadAtlas(core.ImageSource{Data: png}, data)
	if err != nil {
		t.Fatalf("sprite.LoadAtlas: %v", err)
	}
	return a
}
