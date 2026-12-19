package scenegarmentfit

import (
	"image"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// conceptView is one concept view prepared for the fit: its frame on the model, its foreground and its skin at full resolution.
type ConceptView struct {
	Img      image.Image          `json:"-" yaml:"-" xml:"-"`
	W, H     int                  `json:"-" yaml:"-" xml:"-"`
	Fr       scenecore3.ViewFrame `json:"-" yaml:"-" xml:"-"`
	Fg, Skin mediacore.Mask       `json:"-" yaml:"-" xml:"-"`
}
