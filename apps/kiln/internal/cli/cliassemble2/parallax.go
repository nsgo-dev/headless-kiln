package cliassemble2

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/parallax"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// renderParallaxBands renders one transparent image per band. With split object each object draws, whole, in the band holding its bounds' centre; with split depth every object draws and the camera's near and far planes cut it to the band. Each band opens its own session so the renderer sees only its drawables.
func (a *App) RenderParallaxBands(b *scenemodel.Built, rig clicore.ParallaxRig, bands []parallax.Band, split string, c *clicore.Common) ([]clicore.ParallaxLayerImage, error) {
	origDrawables, origTerrains := b.Drawables, b.TerrainList
	defer func() { b.Drawables, b.TerrainList = origDrawables, origTerrains }()

	band := map[string]int{}
	if split == clicore.ParallaxSplitObject {
		for id, bb := range clicore.ParallaxObjectBounds(b) {
			band[id] = parallax.BandIndex(bands, float64(bb.Center().Sub(rig.Cam.Pos).Dot(rig.Fwd)))
		}
	}
	out := make([]clicore.ParallaxLayerImage, len(bands))
	for k, bd := range bands {
		cam := *rig.Cam
		var objects []string
		if split == clicore.ParallaxSplitObject {
			b.Drawables, b.TerrainList = nil, nil
			for i, d := range origDrawables {
				id := ""
				if d != nil {
					id = d.Object
					if id == "" {
						id = fmt.Sprintf("#drawable%d", i)
					}
				}
				if bi, ok := band[id]; ok && bi == k {
					b.Drawables = append(b.Drawables, d)
				}
			}
			for i, t := range origTerrains {
				id := ""
				if t != nil {
					id = t.Object
					if id == "" {
						id = fmt.Sprintf("#terrain%d", i)
					}
				}
				if bi, ok := band[id]; ok && bi == k {
					b.TerrainList = append(b.TerrainList, t)
				}
			}
			for id, bi := range band {
				if bi == k && !strings.HasPrefix(id, "#") {
					objects = append(objects, id)
				}
			}
			slices.Sort(objects)
		} else {
			cam.Projection.Near = float32(bd.Near)
			cam.Projection.Far = float32(bd.Far)
			if k == 0 {
				cam.Projection.Near = rig.Cam.Projection.Near
			}
			if k == len(bands)-1 {
				cam.Projection.Far = rig.Cam.Projection.Far
			}
		}
		img, err := a.renderParallaxBand(b, &cam, c)
		if err != nil {
			return nil, fmt.Errorf("parallax band %d: %w", k, err)
		}
		out[k] = clicore.ParallaxLayerImage{Img: img, Band: bd, Objects: objects}
		out[k].MeanDepth = clicore.ParallaxMeanDepth(b, &cam, img, bd, split == clicore.ParallaxSplitDepth)
	}
	return out, nil
}

func (a *App) renderParallaxBand(b *scenemodel.Built, cam *scene3d.Camera, c *clicore.Common) (*image.RGBA, error) {
	w, h := c.Size.W, c.Size.H
	if len(b.Drawables) == 0 && len(b.TerrainList) == 0 {
		return image.NewRGBA(image.Rect(0, 0, w, h)), nil
	}
	opts := c.RenderOptions()
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true
	sess, err := renderanime.NewSession(b, opts)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	if c.Pinned == nil {
		c.PinDevice(sess.DeviceInfo())
		a.WarnDevice(*c.Pinned)
	}
	img, _, err := sess.Frame(cam)
	if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
		return nil, err
	}
	if img == nil || errors.Is(err, rendercore.ErrEmptyRender) {
		return image.NewRGBA(image.Rect(0, 0, w, h)), nil
	}
	if img.Rect.Min != (image.Point{}) {
		cp := image.NewRGBA(image.Rect(0, 0, img.Rect.Dx(), img.Rect.Dy()))
		draw.Draw(cp, cp.Rect, img, img.Rect.Min, draw.Src)
		img = cp
	}
	return img, nil
}
