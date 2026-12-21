package uiscreens

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/gameui/gamewidget"
	"github.com/nsgo-dev/nsgo-game/pkg/softraster"
	"github.com/nsgo-dev/nsgo/core"
)

// PreviewLongSide is the preview's longer side in pixels.
const PreviewLongSide = 1280

// previewGround stands in for the game under the HUD and the pause menu's dimmed backdrop.
var previewGround = color.RGBA{R: 0x6b, G: 0x76, B: 0x80, A: 0xff}

// Build builds a screen with the theme as a game does, its text from strings (nil shows the keys), on a display of w x h points with safe-area insets.
func Build(doc *gamewidget.ScreenDoc, t *Theme, strings map[string]string, w, h float32, safe core.Edges) (*gamewidget.BuiltScreen, error) {
	opts := gamewidget.ScreenBuildOptions{
		SafeArea:       safe,
		ViewportWidth:  w,
		ViewportHeight: h,
		Themes:         t.Themes,
		Sprites:        t.Sprites,
		SpriteInsets:   t.SpriteInsets,
	}
	if strings != nil {
		opts.Text = func(key string) string {
			if v, ok := strings[key]; ok {
				return v
			}
			return key
		}
	}
	s, err := gamewidget.BuildScreen(doc, opts)
	if err != nil {
		return nil, fmt.Errorf("uiscreens: build %s: %w", doc.Name, err)
	}
	s.Layout(core.Bounds{Size: core.Size{Width: core.Points(w), Height: core.Points(h)}})
	return s, nil
}

// Preview draws a screen at its design size, scaled so its longer side is PreviewLongSide pixels, with NSGo Game's own gameui widgets and its software rasterizer, which draws text in a 5x7 bitmap font whatever the font size, over a grey that stands in for the game. The first focusable control is focused, so its focus ring shows, and sample values fill the HUD's bound bars and score.
func Preview(doc *gamewidget.ScreenDoc, t *Theme, strings map[string]string) (*image.RGBA, error) {
	return renderAt(doc, t, strings, PreviewLongSide/max(doc.DesignWidth, doc.DesignHeight))
}

func renderAt(doc *gamewidget.ScreenDoc, t *Theme, strings map[string]string, scale float32) (*image.RGBA, error) {
	s, err := Build(doc, t, strings, doc.DesignWidth, doc.DesignHeight, core.Edges{})
	if err != nil {
		return nil, err
	}
	if v, ok := s.Nodes["score_value"].(*gamewidget.Label); ok && strings["hud.score"] != "" {
		v.Text = "12500"
	}
	for id, v := range map[string]float32{"health": 72, "energy": 45} {
		if p, ok := s.Nodes[id].(*gamewidget.ProgressBar); ok {
			p.Value = v
		}
	}
	if len(s.FocusOrder) > 0 {
		s.Root.SetFocus(s.FocusOrder[0])
	}
	pw := int(math.Round(float64(doc.DesignWidth * scale)))
	ph := int(math.Round(float64(doc.DesignHeight * scale)))
	// Draw at the design size under our own scale rather than letting the root's Viewport fit the design into pw x ph: Viewport.Rect computes its centring offset as (window - virtual*scale)/2, which arm64 fuses into one FMA, so a design that fits exactly gets a -5e-7 offset there and 0 on amd64, and the software rasterizer then fills an extra pixel row along edges that land on whole pixels (https://github.com/nsgo-dev/nsgo-game/issues/4320). At the design size the scale is 1 and the offset is exactly 0 on every architecture.
	d := &core.Drawing{}
	d.Scale(float32(pw)/doc.DesignWidth, float32(ph)/doc.DesignHeight)
	s.Root.Draw(d, core.Bounds{Size: core.Size{Width: core.Points(doc.DesignWidth), Height: core.Points(doc.DesignHeight)}})
	return softraster.RenderOps(pw, ph, d, softraster.Options{Background: previewGround}), nil
}
