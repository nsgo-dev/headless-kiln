package render

import (
	"image/color"

	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// A rank starts at a glass interface and includes the ordinary alpha layers up to the next interface. Rank zero is the alpha behind all glass.
type glassFragment struct {
	fpLayer
	rank, part int32
	result     color.RGBA
	pixel      uint16
	valid      bool
}

type glassPixel struct {
	first, end int32
	accum      int32
}

type glassTile struct {
	pixels    []glassPixel
	accum     []fpComposite
	fragments []glassFragment
	jobs      [][]int32
}

func (t *glassTile) collect(pixel int, layers []fpLayer, tris []fpTri, parts []fpPartInfo, bg color.RGBA) {
	if t.pixels == nil {
		t.pixels = make([]glassPixel, fastTilePixels)
	}
	p := &t.pixels[pixel]
	p.first = int32(len(t.fragments))
	if len(layers) > 1 {
		t.accum = append(t.accum, fpComposite{})
		p.accum = int32(len(t.accum))
		t.accum[p.accum-1].over(bg, float64(bg.A)/255, scenemodel.MaterialBlendNormal)
	}
	var rank int32
	for _, layer := range layers {
		part := tris[layer.tri].partIdx
		if parts[part].glass != nil {
			rank++
		}
		for len(t.jobs) <= int(rank) {
			t.jobs = append(t.jobs, nil)
		}
		t.jobs[rank] = append(t.jobs[rank], int32(len(t.fragments)))
		t.fragments = append(t.fragments, glassFragment{fpLayer: layer, rank: rank, part: part, pixel: uint16(pixel)})
	}
	p.end = int32(len(t.fragments))
}

// Only read results from completed ranks. Never sample a sloping pane through a neighbouring pixel on that same pane.
func (f *transmissionFrame) behind(x, y int, z float32, exclude int32) (color.RGBA, float32) {
	if f.rank > 0 {
		t := &f.tiles[(y/fastTileSize)*f.columns+x/fastTileSize]
		if t.pixels != nil {
			p := &t.pixels[(y%fastTileSize)*fastTileSize+x%fastTileSize]
			for i := p.end - 1; i >= p.first; i-- {
				frag := &t.fragments[i]
				// A second sheet in the same mesh is still visible behind its front sheet.
				if frag.rank == f.rank && frag.part == exclude {
					exclude = -1
				}
				if frag.rank < f.rank && frag.z > z && frag.part != exclude && frag.valid {
					return frag.result, frag.z
				}
			}
		}
	}
	return f.background.RGBAAt(x, y), f.depth[y*f.background.Rect.Dx()+x]
}

// Each parallelRange joins before the next rank reads its cross-tile samples.
func (f *transmissionFrame) resolve(workers int, apply func(*glassFragment, *fpComposite, int, int)) {
	ranks := 0
	for i := range f.tiles {
		ranks = max(ranks, len(f.tiles[i].jobs))
	}
	for rank := range ranks {
		f.rank = int32(rank)
		parallelRange(len(f.tiles), workers, func(lo, hi int) {
			for ti := lo; ti < hi; ti++ {
				tile := &f.tiles[ti]
				if rank >= len(tile.jobs) {
					continue
				}
				var single fpComposite
				for _, id := range tile.jobs[rank] {
					frag := &tile.fragments[id]
					x := (ti%f.columns)*fastTileSize + int(frag.pixel)%fastTileSize
					y := (ti/f.columns)*fastTileSize + int(frag.pixel)/fastTileSize
					if i := tile.pixels[frag.pixel].accum; i > 0 {
						apply(frag, &tile.accum[i-1], x, y)
					} else {
						bg := f.background.RGBAAt(x, y)
						single = fpComposite{}
						single.over(bg, float64(bg.A)/255, scenemodel.MaterialBlendNormal)
						apply(frag, &single, x, y)
					}
				}
			}
		})
	}
}
