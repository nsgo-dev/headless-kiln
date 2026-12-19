package scenerig

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// Skins reports every skin of the built scene, as kiln inspect -skins lists them.
func Skins(s *sceneclothedit1.Scene) []scenecore6.SkinInfo {
	if s == nil || s.Built == nil {
		return nil
	}
	var out []scenecore6.SkinInfo
	for _, r := range scenecore5.SceneSkins(s.Built) {
		out = append(out, s.SkinInfo(r))
	}
	return out
}
