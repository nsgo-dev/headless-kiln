package renderlookdev

import (
	"image/color"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestPreviewBlendModes(t *testing.T) {
	for _, tc := range []struct {
		mode scenemodel.MaterialBlend
		want color.RGBA
	}{
		{scenemodel.MaterialBlendNormal, color.RGBA{R: 186, B: 186, A: 255}},
		{scenemodel.MaterialBlendAdd, color.RGBA{R: 186, B: 255, A: 255}},
		{scenemodel.MaterialBlendMultiply, color.RGBA{A: 128}},
		{scenemodel.MaterialBlendScreen, color.RGBA{R: 255, B: 255, A: 255}},
	} {
		var dst FpComposite
		dst.Over(color.RGBA{B: 255, A: 255}, 1, scenemodel.MaterialBlendNormal)
		dst.Over(color.RGBA{R: 255, A: 255}, .5, tc.mode)
		if c := dst.Rgba(); c != tc.want {
			t.Fatalf("%s: got %v want %v", tc.mode, c, tc.want)
		}
	}
}
