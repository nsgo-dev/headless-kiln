package parallax

import (
	"fmt"
	"math"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// NSGoSceneFile is the name of the NSGo Game 2D scene of a layer set.
const NSGoSceneFile = "parallax.scene.yaml"

// nsgoSceneVersion is the NSGo Game scene format version NSGo writes, the first with parallax and repeating layers.
const nsgoSceneVersion = 3

// NSGoFile is one file of the NSGo Game setup, named relative to the output directory.
type NSGoFile struct {
	Name string
	Data []byte
}

// NSGoAtlasName is the atlas name the scene gives layer l's atlas, layer-N.nsgo for layer-N.png: its atlas file, layer-N.nsgo.json, without .json, which NSGo Game's project resolver finds as the nearest atlas of that name to the scene.
func NSGoAtlasName(l Layer) string {
	return strings.TrimSuffix(path.Base(l.File), path.Ext(l.File)) + ".nsgo"
}

// NSGo returns the NSGo Game setup of m: the 2D scene NSGoSceneFile and an atlas per layer, each a TexturePacker JSON over the layer's PNG that NSGo Game's sprite.LoadAtlas reads.
//
// The scene's virtual viewport is one layer, Width x Height, and its camera rests at the world origin, where every layer shows its PNG exactly as it is: NSGo Game scrolls a layer by its parallax factor times the camera's position (pkg/sceneformat/build.go:1906), so at the origin no factor moves any layer, and each layer's picture sits centred on it, from -Width/2, -Height/2. Layers come farthest first, ordered from 0, each with its scroll factor as parallaxX and parallaxY, as parallax.tscn sets scroll_scale on both axes: panning the camera by d moves a layer by its factor times d on screen.
//
// With Tile blend each layer repeats every Width points. NSGo Game repeats a layer by drawing it at whole multiples of repeatWidth over just the periods the camera sees, which covers the view only when the layer's content lies in [0, repeatWidth) (pkg/sceneformat/build.go:2008-2013 and :1968-1976, https://github.com/nsgo-dev/nsgo-game/issues/4240); a picture from -Width/2 would leave the view's right part empty. So a repeating layer shows its picture as two sprites of two frames that cover [0, Width) exactly once: the picture's head, from its left edge, at Width/2, and its tail, the rest, at 0, which is the same periodic picture. For an odd Width the split falls on the nearest whole column, half a point from Width/2, and the edge of the view can miss half a point of a period.
func NSGo(m Manifest) (scene []byte, atlases []NSGoFile, err error) {
	if m.Width < 1 || m.Height < 1 {
		return nil, nil, fmt.Errorf("parallax: nsgo needs a layer size, got %dx%d", m.Width, m.Height)
	}
	w, h := float64(m.Width), float64(m.Height)
	repeat := m.Tile != "none"
	doc := &sceneformat.SceneDoc{
		Version:         nsgoSceneVersion,
		Name:            strings.TrimSuffix(strings.TrimSuffix(m.Source, path.Ext(m.Source)), ".scene") + " parallax",
		VirtualWidth:    float32(m.Width),
		VirtualHeight:   float32(m.Height),
		BackgroundColor: m.HazeColor,
		Camera:          &sceneformat.CameraDoc{Zoom: sceneformat.Float32(1)},
	}
	for i := len(m.Layers) - 1; i >= 0; i-- {
		l := m.Layers[i]
		stem := strings.TrimSuffix(path.Base(l.File), path.Ext(l.File))
		atlas := NSGoAtlasName(l)
		f := float32(l.ScrollFactor)
		ld := sceneformat.LayerDoc{
			Name:      stem,
			Space:     sceneformat.SpaceWorld,
			Order:     len(m.Layers) - 1 - i,
			ParallaxX: &f,
			ParallaxY: &f,
		}
		sheet := &spritephysics.Sheet{Version: 1, Width: m.Width, Height: m.Height}
		piece := func(name string, col, width int, x float64) {
			sheet.Frames = append(sheet.Frames, spritephysics.FrameShapes{Name: name, X: col, W: width, H: m.Height, SourceW: width, SourceH: m.Height})
			ld.Objects = append(ld.Objects, sceneformat.ObjectDoc{
				ID: name, X: float32(x), Y: float32(-h / 2),
				Sprite: &sceneformat.SpriteRef{Atlas: atlas, Frame: name},
			})
		}
		// x is where the picture's left edge goes in the layer, -Width/2 brought into [0, Width) for a repeating layer; k is how many of its columns fall past Width there.
		x := -w / 2
		k := 0
		if repeat {
			x = math.Mod(x, w) + w
			k = int(math.Round(x)) % m.Width
		}
		if k == 0 {
			piece(stem, 0, m.Width, x)
		} else {
			piece(stem+"-head", 0, m.Width-k, x)
			piece(stem+"-tail", m.Width-k, k, x-float64(k))
		}
		if repeat {
			ld.RepeatX = true
			ld.RepeatWidth = float32(m.Width)
		}
		doc.Layers = append(doc.Layers, ld)
		data, err := spritephysics.EncodeNSGoAtlas(sheet, path.Base(l.File))
		if err != nil {
			return nil, nil, err
		}
		atlases = append(atlases, NSGoFile{Name: atlas + ".json", Data: data})
	}
	scene, err = sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, err
	}
	return scene, atlases, nil
}
