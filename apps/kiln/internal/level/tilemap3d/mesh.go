package tilemap3d

import (
	"image"
	"math"
	"slices"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// face is one flat convex polygon of the level in world metres, with each corner's position on its tile (s right, t down, 0 to 1 before flips).
type face struct {
	cx, cy int
	tile   tileRef
	// decor marks sprite faces, which go in the chunk's cut-out decor model and never collide.
	decor bool
	pos   [][3]float64
	st    [][2]float64
	n     [3]float64
}

func (f *face) tris() int { return len(f.pos) - 2 }

// interval is a span of heights.
type interval struct{ lo, hi float64 }

// subtract is what of [lo, hi] the spans cover leaves, bottom first.
func subtract(lo, hi float64, cover []interval) []interval {
	out := []interval{{lo, hi}}
	for _, c := range cover {
		var next []interval
		for _, s := range out {
			if c.hi <= s.lo+eps || c.lo >= s.hi-eps {
				next = append(next, s)
				continue
			}
			if c.lo > s.lo+eps {
				next = append(next, interval{s.lo, c.lo})
			}
			if c.hi < s.hi-eps {
				next = append(next, interval{c.hi, s.hi})
			}
		}
		out = next
	}
	return out
}

// solidSpans are the spans of the blocks with height in cell x, y, other than block skip.
func (lv *level) solidSpans(x, y, skip int) []interval {
	if x < 0 || y < 0 || x >= lv.w || y >= lv.h {
		return nil
	}
	var out []interval
	for _, bi := range lv.solid[y*lv.w+x] {
		if bi != skip {
			out = append(out, interval{lv.blocks[bi].bottom, lv.blocks[bi].top})
		}
	}
	return out
}

// sideCorners are a cell side's two ends in cell units, left then right as seen from outside, by direction.
var sideCorners = [4][2][2]float64{
	north: {{1, 0}, {0, 0}},
	east:  {{1, 1}, {1, 0}},
	south: {{0, 1}, {1, 1}},
	west:  {{0, 0}, {0, 1}},
}

var dirNormal = [4][3]float64{north: {0, 0, -1}, east: {1, 0, 0}, south: {0, 0, 1}, west: {-1, 0, 0}}

// faces meshes the level: every block's top, its sides where no neighbour's block covers them and its bottom where it floats, every ramp, and every cross sprite.
func (lv *level) faces() []face {
	ts := lv.file.TileSize
	var out []face
	for bi := range lv.blocks {
		b := &lv.blocks[bi]
		x0, z0 := float64(b.x)*ts, float64(b.y)*ts
		x1, z1 := x0+ts, z0+ts
		own := lv.solidSpans(b.x, b.y, bi)
		hidden := func(y float64, up bool) bool {
			for _, s := range own {
				if up && s.lo <= y+eps && y < s.hi-eps || !up && s.lo < y-eps && y <= s.hi+eps {
					return true
				}
			}
			return false
		}
		if !hidden(b.top, true) {
			out = append(out, face{
				cx: b.x, cy: b.y, tile: b.topTile, n: [3]float64{0, 1, 0},
				pos: [][3]float64{{x0, b.top, z0}, {x1, b.top, z0}, {x1, b.top, z1}, {x0, b.top, z1}},
				st:  [][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
			})
		}
		if b.flat() {
			continue
		}
		if b.bottom > eps && !hidden(b.bottom, false) {
			out = append(out, face{
				cx: b.x, cy: b.y, tile: b.sideTile, n: [3]float64{0, -1, 0},
				pos: [][3]float64{{x0, b.bottom, z1}, {x1, b.bottom, z1}, {x1, b.bottom, z0}, {x0, b.bottom, z0}},
				st:  [][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
			})
		}
		for d, st := range dirStep {
			cover := lv.solidSpans(b.x+st[0], b.y+st[1], -1)
			for _, e := range subtract(b.bottom, b.top, cover) {
				out = append(out, lv.sideFaces(b.x, b.y, d, b.top, e, b.sideTile)...)
			}
		}
	}
	for ri := range lv.ramps {
		out = append(out, lv.rampFaces(&lv.ramps[ri])...)
	}
	for _, s := range lv.sprites {
		if s.billboard {
			continue
		}
		cx, cz := (float64(s.x)+0.5)*ts, (float64(s.y)+0.5)*ts
		r := ts / 2
		y0, y1 := s.base, s.base+s.height
		for _, diag := range [2][2][2]float64{{{-r, -r}, {r, r}}, {{-r, r}, {r, -r}}} {
			a, b := diag[0], diag[1]
			n := normalize([3]float64{b[1] - a[1], 0, -(b[0] - a[0])})
			front := face{
				cx: s.x, cy: s.y, tile: s.tile, decor: true, n: n,
				pos: [][3]float64{{cx + a[0], y1, cz + a[1]}, {cx + b[0], y1, cz + b[1]}, {cx + b[0], y0, cz + b[1]}, {cx + a[0], y0, cz + a[1]}},
				st:  [][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
			}
			back := face{
				cx: s.x, cy: s.y, tile: s.tile, decor: true, n: [3]float64{-n[0], 0, -n[2]},
				pos: [][3]float64{{cx + b[0], y1, cz + b[1]}, {cx + a[0], y1, cz + a[1]}, {cx + a[0], y0, cz + a[1]}, {cx + b[0], y0, cz + b[1]}},
				st:  [][2]float64{{1, 0}, {0, 0}, {0, 1}, {1, 1}},
			}
			out = append(out, front, back)
		}
	}
	return out
}

// sideFaces covers the exposed span e of a cell's side in direction d with the side tile, upright and repeated every tileSize down from top, the span's ends cutting the tiles they cross.
func (lv *level) sideFaces(x, y, d int, top float64, e interval, tile tileRef) []face {
	ts := lv.file.TileSize
	c := sideCorners[d]
	l := [2]float64{(float64(x) + c[0][0]) * ts, (float64(y) + c[0][1]) * ts}
	r := [2]float64{(float64(x) + c[1][0]) * ts, (float64(y) + c[1][1]) * ts}
	var out []face
	for k := math.Floor((top - e.hi) / ts); ; k++ {
		segHi, segLo := top-k*ts, top-(k+1)*ts
		hi, lo := math.Min(segHi, e.hi), math.Max(segLo, e.lo)
		if hi <= lo+eps {
			if segHi <= e.lo+eps {
				break
			}
			continue
		}
		t0, t1 := (segHi-hi)/ts, (segHi-lo)/ts
		out = append(out, face{
			cx: x, cy: y, tile: tile, n: dirNormal[d],
			pos: [][3]float64{{l[0], hi, l[1]}, {r[0], hi, r[1]}, {r[0], lo, r[1]}, {l[0], lo, l[1]}},
			st:  [][2]float64{{0, t0}, {1, t0}, {1, t1}, {0, t1}},
		})
	}
	return out
}

// rampFaces are a ramp's sloped top, its two side walls, and its high end where no neighbour covers it.
func (lv *level) rampFaces(r *ramp) []face {
	ts := lv.file.TileSize
	x0, z0 := float64(r.x)*ts, float64(r.y)*ts
	lo, hi := r.base, r.base+r.rise
	if r.rise < eps {
		return []face{{
			cx: r.x, cy: r.y, tile: r.topTile, n: [3]float64{0, 1, 0},
			pos: [][3]float64{{x0, lo, z0}, {x0 + ts, lo, z0}, {x0 + ts, lo, z0 + ts}, {x0, lo, z0 + ts}},
			st:  [][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		}}
	}
	// corner heights of the top, NW, NE, SE, SW
	hgt := [4]float64{lo, lo, lo, lo}
	high := map[int][2]int{north: {0, 1}, east: {1, 2}, south: {2, 3}, west: {3, 0}}[r.dir]
	hgt[high[0]], hgt[high[1]] = hi, hi
	corner := [4][2]float64{{x0, z0}, {x0 + ts, z0}, {x0 + ts, z0 + ts}, {x0, z0 + ts}}
	p := func(i int, y float64) [3]float64 { return [3]float64{corner[i][0], y, corner[i][1]} }
	run, rise := ts, r.rise
	st := dirStep[r.dir]
	n := normalize([3]float64{-float64(st[0]) * rise, run, -float64(st[1]) * rise})
	out := []face{{
		cx: r.x, cy: r.y, tile: r.topTile, n: n,
		pos: [][3]float64{p(0, hgt[0]), p(1, hgt[1]), p(2, hgt[2]), p(3, hgt[3])},
		st:  [][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
	}}
	// The cell's sides by direction, as corner index pairs left then right seen from outside.
	sides := [4][2]int{north: {1, 0}, east: {2, 1}, south: {3, 2}, west: {0, 3}}
	for d, s := range sides {
		a, b := s[0], s[1]
		ha, hb := hgt[a], hgt[b]
		if ha < lo+eps && hb < lo+eps {
			continue
		}
		if d == r.dir {
			cover := lv.solidSpans(r.x+dirStep[d][0], r.y+dirStep[d][1], -1)
			for _, e := range subtract(lo, hi, cover) {
				out = append(out, lv.sideFaces(r.x, r.y, d, hi, e, r.sideTile)...)
			}
			continue
		}
		poly := [][3]float64{p(a, ha), p(b, hb), p(b, lo), p(a, lo)}
		stc := [][2]float64{{0, (hi - ha) / ts}, {1, (hi - hb) / ts}, {1, (hi - lo) / ts}, {0, (hi - lo) / ts}}
		if ha < lo+eps {
			poly, stc = [][3]float64{p(b, hb), p(b, lo), p(a, lo)}, [][2]float64{stc[1], stc[2], stc[3]}
		} else if hb < lo+eps {
			poly, stc = [][3]float64{p(a, ha), p(b, lo), p(a, lo)}, [][2]float64{stc[0], stc[2], stc[3]}
		}
		out = append(out, face{cx: r.x, cy: r.y, tile: r.sideTile, n: dirNormal[d], pos: poly, st: stc})
	}
	return out
}

func normalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l == 0 {
		return v
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

// FlipST is where a cell's point s, t (right and down, 0 to 1) falls on its tile drawn with Tiled's flip flags: the cell shows the tile flipped across its diagonal first, then horizontally, then vertically, so the lookup undoes them in reverse.
func FlipST(st [2]float64, flags uint32) [2]float64 {
	s, t := st[0], st[1]
	if flags&gametilemap.FlipVertical != 0 {
		t = 1 - t
	}
	if flags&gametilemap.FlipHorizontal != 0 {
		s = 1 - s
	}
	if flags&gametilemap.FlipDiagonal != 0 {
		s, t = t, s
	}
	return [2]float64{s, t}
}

// atlas is the tiles one tileset's faces use, repacked in a grid with each tile's edge pixels repeated pad times around it.
type atlas struct {
	ts         *gametilemap.Tileset
	tiles      []int
	cols       int
	tw, th     int
	pad        int
	img        *image.NRGBA
	tileImages map[int]*image.NRGBA
}

// buildAtlas packs the tiles of tileset ts that faces use, in tile order.
func (lv *level) buildAtlas(ts *gametilemap.Tileset, tiles []int) (*atlas, error) {
	pad := lv.file.PadPixels()
	a := &atlas{ts: ts, tiles: tiles, tw: int(ts.TileWidth), th: int(ts.TileHeight), pad: pad, tileImages: map[int]*image.NRGBA{}}
	a.cols = max(1, int(math.Ceil(math.Sqrt(float64(len(tiles))))))
	rows := (len(tiles) + a.cols - 1) / a.cols
	cw, ch := a.tw+2*pad, a.th+2*pad
	a.img = image.NewNRGBA(image.Rect(0, 0, a.cols*cw, rows*ch))
	for i, id := range tiles {
		t, err := lv.src.TileImage(ts, id)
		if err != nil {
			return nil, err
		}
		a.tileImages[id] = t
		ox, oy := i%a.cols*cw, i/a.cols*ch
		for y := -pad; y < a.th+pad; y++ {
			for x := -pad; x < a.tw+pad; x++ {
				sx, sy := min(max(x, 0), a.tw-1), min(max(y, 0), a.th-1)
				a.img.SetNRGBA(ox+pad+x, oy+pad+y, t.NRGBAAt(sx, sy))
			}
		}
	}
	return a, nil
}

// uv is the atlas texture coordinate (0 at the image's top left) of point st on tile id drawn with flags.
func (a *atlas) uv(id int, st [2]float64, flags uint32) [2]float64 {
	i, _ := slices.BinarySearch(a.tiles, id)
	cw, ch := a.tw+2*a.pad, a.th+2*a.pad
	ox, oy := float64(i%a.cols*cw+a.pad), float64(i/a.cols*ch+a.pad)
	p := FlipST(st, flags)
	b := a.img.Bounds()
	return [2]float64{(ox + p[0]*float64(a.tw)) / float64(b.Dx()), (oy + p[1]*float64(a.th)) / float64(b.Dy())}
}

// opaque reports whether every pixel of the tiles is opaque.
func opaque(img *image.NRGBA) bool {
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 255 {
			return false
		}
	}
	return true
}

// spriteImage is tile id of ts mirrored when flags flip it horizontally, for a billboard's texture.
func spriteImage(t *image.NRGBA, flags uint32) *image.NRGBA {
	if flags&gametilemap.FlipHorizontal == 0 {
		return t
	}
	b := t.Bounds()
	out := image.NewNRGBA(b)
	for y := range b.Dy() {
		for x := range b.Dx() {
			out.SetNRGBA(b.Dx()-1-x, y, t.NRGBAAt(x, y))
		}
	}
	return out
}
