package aseprite

import (
	"fmt"
	"image"
	"image/color"
	"slices"
)

// Drawable reports whether layer i holds pixels: an image or tilemap layer that is not a reference layer, which Aseprite never exports.
func (f *File) Drawable(i int) bool {
	l := f.Layers[i]
	return l.Type != LayerGroup && l.Flags&LayerReference == 0
}

// Parents returns each layer's group as an index into Layers, -1 at the top level, from the layers' child levels.
func (f *File) Parents() []int {
	parent := make([]int, len(f.Layers))
	var stack []int // stack[level] is the last layer seen at that level
	for i, l := range f.Layers {
		lvl := min(l.ChildLevel, len(stack))
		stack = append(stack[:lvl], i)
		parent[i] = -1
		if lvl > 0 {
			parent[i] = stack[lvl-1]
		}
	}
	return parent
}

// VisibleLayers returns, for every layer, whether Aseprite draws it: a drawable layer that is visible inside visible groups.
func (f *File) VisibleLayers() []bool {
	parent := f.Parents()
	vis := make([]bool, len(f.Layers))
	for i := range f.Layers {
		v := f.Layers[i].Visible()
		if p := parent[i]; p >= 0 {
			v = v && vis[p]
		}
		vis[i] = v
	}
	for i := range vis {
		vis[i] = vis[i] && f.Drawable(i)
	}
	return vis
}

// Render composites frame from the layers draw selects (indexed as Layers; groups are ignored, nil draws VisibleLayers) as Aseprite does: back to front in layer order adjusted by each cel's z-index, each cel at its layer's blend mode and its own opacity times its layer's, groups first composited on their own when the sprite's FlagGroupBlend is set. Indexed pixels take their palette colour, the transparent index clear outside background layers; grayscale pixels become grey. The result has the canvas's size and non-premultiplied pixels.
func (f *File) Render(frame int, draw []bool) (*image.NRGBA, error) {
	if frame < 0 || frame >= len(f.Frames) {
		return nil, fmt.Errorf("aseprite: frame %d of %d", frame, len(f.Frames))
	}
	if draw == nil {
		draw = f.VisibleLayers()
	}
	if len(draw) != len(f.Layers) {
		return nil, fmt.Errorf("aseprite: %d layer choices for %d layers", len(draw), len(f.Layers))
	}
	parent := f.Parents()
	children := make([][]int, len(f.Layers)+1) // the last holds the top level
	for i, p := range parent {
		if p < 0 {
			p = len(f.Layers)
		}
		children[p] = append(children[p], i)
	}
	r := &renderer{f: f, frame: frame, draw: draw, children: children}
	canvas := image.NewNRGBA(image.Rect(0, 0, f.Width, f.Height))
	if err := r.level(canvas, children[len(f.Layers)]); err != nil {
		return nil, err
	}
	return canvas, nil
}

type renderer struct {
	f        *File
	frame    int
	draw     []bool
	children [][]int
}

// any reports whether layer i or any layer in it is drawn.
func (r *renderer) any(i int) bool {
	if r.f.Layers[i].Type != LayerGroup {
		return r.draw[i] && r.f.Drawable(i)
	}
	return slices.ContainsFunc(r.children[i], r.any)
}

// level draws the layers of one group level onto canvas.
func (r *renderer) level(canvas *image.NRGBA, layers []int) error {
	type item struct{ layer, z int }
	items := make([]item, 0, len(layers))
	for _, i := range layers {
		z := 0
		if c := r.f.cel(i, r.frame); c != nil {
			z = c.ZIndex
		}
		items = append(items, item{i, z})
	}
	// NOTE.5 of the specification: order by layer index plus z-index, then by z-index.
	slices.SortStableFunc(items, func(a, b item) int {
		if d := (a.layer + a.z) - (b.layer + b.z); d != 0 {
			return d
		}
		return a.z - b.z
	})
	for _, it := range items {
		l := &r.f.Layers[it.layer]
		if !r.any(it.layer) {
			continue
		}
		if l.Type == LayerGroup {
			if r.f.Flags&FlagGroupBlend == 0 {
				if err := r.level(canvas, r.children[it.layer]); err != nil {
					return err
				}
				continue
			}
			group := image.NewNRGBA(canvas.Rect)
			if err := r.level(group, r.children[it.layer]); err != nil {
				return err
			}
			composite(canvas, group.Pix, canvas.Rect.Dx(), canvas.Rect.Dy(), 0, 0, l.BlendMode, r.layerOpacity(l), ModeRGBA, nil, 0, true)
			continue
		}
		if err := r.cel(canvas, it.layer); err != nil {
			return err
		}
	}
	return nil
}

func (r *renderer) layerOpacity(l *Layer) int {
	if r.f.Flags&FlagLayerOpacity == 0 {
		return 255
	}
	return int(l.Opacity)
}

func (r *renderer) cel(canvas *image.NRGBA, layer int) error {
	c := r.f.cel(layer, r.frame)
	if c == nil {
		return nil
	}
	if c.Link >= 0 {
		var err error
		if c, err = r.f.linked(layer, c.Link); err != nil {
			return err
		}
	}
	l := &r.f.Layers[layer]
	pix, w, h := c.Pix, c.W, c.H
	if c.Tilemap != nil {
		var err error
		if pix, w, h, err = r.f.expandTilemap(c, l); err != nil {
			return err
		}
	}
	opacity := mulUN8(int(c.Opacity), r.layerOpacity(l))
	composite(canvas, pix, w, h, c.X, c.Y, l.BlendMode, opacity, r.f.Mode, r.f.Palette, r.f.TransparentIndex, l.Flags&LayerBackground != 0)
	return nil
}

// composite lays a w x h image of pixels in mode at (x, y) on canvas.
func composite(canvas *image.NRGBA, pix []byte, w, h, x, y int, mode BlendMode, opacity int, cm Mode, pal []color.NRGBA, transparent uint8, background bool) {
	if opacity == 0 {
		return
	}
	bpp := cm.bytesPerPixel()
	area := image.Rect(x, y, x+w, y+h).Intersect(canvas.Rect)
	for py := area.Min.Y; py < area.Max.Y; py++ {
		for px := area.Min.X; px < area.Max.X; px++ {
			src := pix[((py-y)*w+(px-x))*bpp:]
			var s rgba
			switch cm {
			case ModeRGBA:
				s = rgba{int(src[0]), int(src[1]), int(src[2]), int(src[3])}
			case ModeGrayscale:
				s = rgba{int(src[0]), int(src[0]), int(src[0]), int(src[1])}
			default:
				idx := src[0]
				if idx == transparent && !background {
					continue
				}
				col := color.NRGBA{A: 255}
				if int(idx) < len(pal) {
					col = pal[idx]
				}
				s = rgba{int(col.R), int(col.G), int(col.B), int(col.A)}
			}
			if s[3] == 0 {
				continue
			}
			o := canvas.PixOffset(px, py)
			d := canvas.Pix[o : o+4]
			out := blend(mode, rgba{int(d[0]), int(d[1]), int(d[2]), int(d[3])}, s, opacity)
			d[0], d[1], d[2], d[3] = uint8(out[0]), uint8(out[1]), uint8(out[2]), uint8(out[3])
		}
	}
}

// expandTilemap draws a tilemap cel's tiles into an image of the sprite's mode.
func (f *File) expandTilemap(c *Cel, l *Layer) (pix []byte, w, h int, err error) {
	ts := f.tileset(l.Tileset)
	if ts == nil {
		return nil, 0, 0, fmt.Errorf("aseprite: tilemap layer %q has no tileset %d", l.Name, l.Tileset)
	}
	if ts.Pix == nil {
		return nil, 0, 0, fmt.Errorf("aseprite: tileset %q keeps its tiles in an external file, which Kiln does not read", ts.Name)
	}
	tm := c.Tilemap
	tw, th := ts.TileW, ts.TileH
	w, h = c.W*tw, c.H*th
	if w*h > maxPixels {
		return nil, 0, 0, formatErr("tilemap of %dx%d pixels", w, h)
	}
	bpp := f.Mode.bytesPerPixel()
	pix = make([]byte, w*h*bpp)
	if f.Mode == ModeIndexed {
		// Empty tiles show nothing, which in an indexed sprite is the transparent index.
		for i := range pix {
			pix[i] = f.TransparentIndex
		}
	}
	for ty := range c.H {
		for tx := range c.W {
			v := tm.Tiles[ty*c.W+tx]
			id := v & tm.IDMask
			if (ts.Flags&TilesetEmptyZero != 0 && id == 0) || v == 0xFFFFFFFF {
				continue
			}
			if int(id) >= ts.Tiles {
				return nil, 0, 0, formatErr("tilemap on layer %q places tile %d of %d", l.Name, id, ts.Tiles)
			}
			xf, yf, df := v&tm.XFlip != 0 && tm.XFlip != 0, v&tm.YFlip != 0 && tm.YFlip != 0, v&tm.DiagFlip != 0 && tm.DiagFlip != 0
			if df && tw != th {
				return nil, 0, 0, formatErr("tilemap on layer %q flips a %dx%d tile diagonally", l.Name, tw, th)
			}
			for y := range th {
				for x := range tw {
					u, vv := x, y
					if xf {
						u = tw - 1 - u
					}
					if yf {
						vv = th - 1 - vv
					}
					if df {
						u, vv = vv, u
					}
					s := ((int(id)*th+vv)*tw + u) * bpp
					d := ((ty*th+y)*w + tx*tw + x) * bpp
					copy(pix[d:d+bpp], ts.Pix[s:s+bpp])
				}
			}
		}
	}
	return pix, w, h, nil
}
