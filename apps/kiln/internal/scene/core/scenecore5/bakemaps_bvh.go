package scenecore5

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func NewBakeTex(tex *scenemodel.Texture) (*scenecore4.BakeTex, error) {
	t, err := texsample.New(tex)
	return (*scenecore4.BakeTex)(t), err
}
