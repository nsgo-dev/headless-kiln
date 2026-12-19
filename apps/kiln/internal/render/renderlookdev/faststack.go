package renderlookdev

import (
	"image/color"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// A rank starts at a glass interface and includes the ordinary alpha layers up to the next interface. Rank zero is the alpha behind all glass.
type GlassFragment struct {
	FpLayer
	rank, Part int32 `json:"-" yaml:"-" xml:"-"`
	Result     color.RGBA
	pixel      uint16
	Valid      bool `json:"-" yaml:"-" xml:"-"`
}

type glassPixel struct {
	first, end int32
	accum      int32
}

type GlassTile struct {
	pixels    []glassPixel
	accum     []FpComposite
	fragments []GlassFragment
	jobs      [][]int32
}

func (t *GlassTile) Collect(pixel int, layers []FpLayer, tris []FpTri, parts []FpPartInfo, bg color.RGBA) {
	if t.pixels == nil {
		t.pixels = make([]glassPixel, FastTilePixels)
	}
	p := &t.pixels[pixel]
	p.first = int32(len(t.fragments))
	if len(layers) > 1 {
		t.accum = append(t.accum, FpComposite{})
		p.accum = int32(len(t.accum))
		t.accum[p.accum-1].Over(bg, float64(bg.A)/255, scenemodel.MaterialBlendNormal)
	}
	var rank int32
	for _, layer := range layers {
		part := tris[layer.Tri].PartIdx
		if parts[part].Glass != nil {
			rank++
		}
		for len(t.jobs) <= int(rank) {
			t.jobs = append(t.jobs, nil)
		}
		t.jobs[rank] = append(t.jobs[rank], int32(len(t.fragments)))
		t.fragments = append(t.fragments, GlassFragment{FpLayer: layer, rank: rank, Part: part, pixel: uint16(pixel)})
	}
	p.end = int32(len(t.fragments))
}

// Only read results from completed ranks. Never sample a sloping pane through a neighbouring pixel on that same pane.
func (f *TransmissionFrame) behind(x, y int, z float32, exclude int32) (color.RGBA, float32) {
	if f.rank > 0 {
		t := &f.Tiles[(y/FastTileSize)*f.Columns+x/FastTileSize]
		if t.pixels != nil {
			p := &t.pixels[(y%FastTileSize)*FastTileSize+x%FastTileSize]
			for i := p.end - 1; i >= p.first; i-- {
				frag := &t.fragments[i]
				// A second sheet in the same mesh is still visible behind its front sheet.
				if frag.rank == f.rank && frag.Part == exclude {
					exclude = -1
				}
				if frag.rank < f.rank && frag.Z > z && frag.Part != exclude && frag.Valid {
					return frag.Result, frag.Z
				}
			}
		}
	}
	return f.Background.RGBAAt(x, y), f.Depth[y*f.Background.Rect.Dx()+x]
}

// Each parallelRange joins before the next rank reads its cross-tile samples.
func (f *TransmissionFrame) Resolve(workers int, apply func(*GlassFragment, *FpComposite, int, int)) {
	ranks := 0
	for i := range f.Tiles {
		ranks = max(ranks, len(f.Tiles[i].jobs))
	}
	for rank := range ranks {
		f.rank = int32(rank)
		ParallelRange(len(f.Tiles), workers, func(lo, hi int) {
			for ti := lo; ti < hi; ti++ {
				tile := &f.Tiles[ti]
				if rank >= len(tile.jobs) {
					continue
				}
				var single FpComposite
				for _, id := range tile.jobs[rank] {
					frag := &tile.fragments[id]
					x := (ti%f.Columns)*FastTileSize + int(frag.pixel)%FastTileSize
					y := (ti/f.Columns)*FastTileSize + int(frag.pixel)/FastTileSize
					if i := tile.pixels[frag.pixel].accum; i > 0 {
						apply(frag, &tile.accum[i-1], x, y)
					} else {
						bg := f.Background.RGBAAt(x, y)
						single = FpComposite{}
						single.Over(bg, float64(bg.A)/255, scenemodel.MaterialBlendNormal)
						apply(frag, &single, x, y)
					}
				}
			}
		})
	}
}
