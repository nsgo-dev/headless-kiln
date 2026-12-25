// Package tilemap3d turns a 2D tile map, a Tiled map (.tmx or .tmj) or an LDtk level (.ldtk) read by NSGo Game's tilemap loader, into a 3D game level by a mapping file (package mapspec): tiles extruded into textured blocks, ramps, cross and billboard sprites and modular kit pieces, merged per atlas into chunked .glb models with box or mesh colliders, and the map's objects and entities as scene nodes, all written as an NSGo Game scene.
package tilemap3d

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d/mapspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/wfc"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// Directions of a cell's four neighbours, as bits of an autotile mask: north (-Z, up the map), east (+X), south (+Z) and west (-X).
const (
	north = iota
	east
	south
	west
)

var dirStep = [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

// tileRef is one tile of the map's tileset ts, with the Tiled flip flags it is drawn with.
type tileRef struct {
	ts, id int
	flags  uint32
}

// block is a cell extruded from bottom to top; a flat tile has top == bottom.
type block struct {
	x, y        int
	bottom, top float64
	topTile     tileRef
	sideTile    tileRef
	collide     bool
}

func (b *block) flat() bool { return b.top-b.bottom < eps }

// ramp is a slope cell rising by rise from its base toward its dir side.
type ramp struct {
	x, y       int
	base, rise float64
	dir        int
	topTile    tileRef
	sideTile   tileRef
	collide    bool
	fixedRise  float64
}

// sprite is a cell's tile stood upright on base: two crossed quads, or a billboard.
type sprite struct {
	x, y      int
	base      float64
	height    float64
	tile      tileRef
	billboard bool
}

// kitPiece is one modular kit piece in a cell, turned by rot degrees about +Y after mirroring along its own X when mirror is set.
type kitPiece struct {
	x, y    int
	base    float64
	kit     *wfc.Kit
	kitPath string
	piece   string
	rot     int
	mirror  bool
	collide bool
	// auto is the autotile the piece is picked by, and layer and rule what neighbours must match to join it.
	auto        *mapspec.Autotile
	layer, rule int
}

const eps = 1e-9

// level is the map resolved into content, before it is meshed.
type level struct {
	src      *Source
	file     *mapspec.File
	w, h     int
	terrain  []float64
	blocks   []block
	ramps    []ramp
	sprites  []sprite
	kits     []kitPiece
	solid    [][]int // per cell, indices of blocks with height
	colTop   []float64
	report   *Report
	unmapped map[unmappedKey]int
}

type unmappedKey struct {
	layer   string
	tileset string
	tile    int
	intgrid int
}

// cellRule matches a cell of a layer to the first rule that fits it.
func (lv *level) cellRule(li int, l *SourceLayer, gid uint32, value int) int {
	f := lv.file
	var ts *gametilemap.Tileset
	local := -1
	if gid != 0 {
		var id uint32
		ts, id = lv.src.Map.TilesetForGID(gid)
		local = int(id)
	}
	for ri := range f.Rules {
		r := &f.Rules[ri]
		if r.Layer != "" && r.Layer != l.Name {
			continue
		}
		if len(r.IntGrid) > 0 && !slices.Contains(r.IntGrid, value) {
			continue
		}
		if len(r.Tiles) > 0 {
			if ts == nil || ts != lv.src.tileset(r.Tileset) || !slices.Contains(r.Tiles, local) {
				continue
			}
		}
		if r.Class != "" && (gid == 0 || !slices.Contains(lv.src.Classes(gid), r.Class)) {
			continue
		}
		if r.Property != "" {
			if gid == 0 {
				continue
			}
			name, want, hasValue := r.PropertyMatch()
			p, ok := lv.src.Map.TileProperties(gid & gametilemap.TileIDMask)[name]
			if !ok || hasValue && fmt.Sprint(p.Value) != want {
				continue
			}
		}
		return ri
	}
	return -1
}

// resolve walks the map's layers bottom first and turns each cell into blocks, ramps, sprites and kit pieces.
func (lv *level) resolve(o Options) error {
	src, f := lv.src, lv.file
	m := src.Map
	lv.w, lv.h = m.Width, m.Height
	n := lv.w * lv.h
	lv.terrain = make([]float64, n)
	lv.colTop = make([]float64, n)
	for i := range lv.colTop {
		lv.colTop[i] = math.Inf(-1)
	}
	lv.solid = make([][]int, n)
	lv.unmapped = map[unmappedKey]int{}
	cfgs := map[string]mapspec.Layer{}
	for _, l := range f.Layers {
		cfgs[l.Name] = l
	}
	if t := f.Terrain; t != nil {
		i := slices.IndexFunc(src.Layers, func(l SourceLayer) bool { return l.Name == t.Layer })
		if i < 0 {
			return fmt.Errorf("terrain.layer %q: the map has no such tile or IntGrid layer", t.Layer)
		}
		tl := &src.Layers[i]
		for c := range n {
			v := 0.0
			switch {
			case tl.IntGrid != nil:
				v = float64(tl.IntGrid[c])
			case tl.GIDs[c] != 0:
				v, _ = m.TileProperties(tl.GIDs[c] & gametilemap.TileIDMask).Float(t.Property)
			}
			lv.terrain[c] = v * t.Step
		}
	}
	for _, l := range f.Layers {
		if !slices.ContainsFunc(src.Layers, func(sl SourceLayer) bool { return sl.Name == l.Name }) {
			return fmt.Errorf("layers: the map has no tile or IntGrid layer %q", l.Name)
		}
	}
	for ri, r := range f.Rules {
		if r.Tileset != "" && src.tileset(r.Tileset) == nil {
			return fmt.Errorf("rules[%d].tileset %q: the map has no such tileset", ri, r.Tileset)
		}
	}
	kits := map[string]*wfc.Kit{}
	for li := range src.Layers {
		l := &src.Layers[li]
		cfg := cfgs[l.Name]
		if cfg.Skip || f.Terrain != nil && l.Name == f.Terrain.Layer {
			continue
		}
		lr := LayerReport{Name: l.Name}
		for c := range n {
			var gid uint32
			value := 0
			if l.GIDs != nil {
				gid = l.GIDs[c]
			}
			if l.IntGrid != nil {
				value = l.IntGrid[c]
			}
			if gid == 0 && value == 0 {
				continue
			}
			lr.Tiles++
			x, y := c%lv.w, c/lv.w
			ri := lv.cellRule(li, l, gid, value)
			if ri < 0 {
				k := unmappedKey{layer: l.Name, tile: -1}
				if gid != 0 {
					ts, id := m.TilesetForGID(gid)
					k.tile = int(id)
					if ts != nil {
						k.tileset = ts.Name
					}
				} else {
					k.intgrid = value
				}
				lv.unmapped[k]++
				continue
			}
			lr.Mapped++
			r := &f.Rules[ri]
			base := cfg.Elevation + lv.terrain[c]
			top := lv.colTop[c]
			if cfg.Stack && top > base {
				base = top
			}
			surface := math.Max(base, top)
			cell, hasCell := tileRef{}, false
			if gid != 0 {
				ts, id := m.TilesetForGID(gid)
				if ts != nil {
					cell, hasCell = tileRef{ts: src.tilesetIndex(ts), id: int(id), flags: gid & gametilemap.FlipMask}, true
				}
			}
			ruleTS := src.tilesetIndex(src.tileset(r.Tileset))
			pick := func(p *int, fallback tileRef, ok bool, key string) (tileRef, error) {
				if p != nil {
					return tileRef{ts: ruleTS, id: *p}, nil
				}
				if !ok {
					return tileRef{}, fmt.Errorf("%s matches cell %d,%d of layer %q, which has no tile; give the rule's %s", r.Label(ri), x, y, l.Name, key)
				}
				return fallback, nil
			}
			collide := func(def bool) bool {
				if r.Collide != nil {
					return *r.Collide
				}
				return def
			}
			switch {
			case r.Extrude != nil:
				e := r.Extrude
				h := cfg.Height
				if e.Height != nil {
					h = *e.Height
				}
				topT, err := pick(e.Top, cell, hasCell, "extrude.top")
				if err != nil {
					return err
				}
				side := topT
				side.flags = 0
				if e.Side != nil {
					side = tileRef{ts: ruleTS, id: *e.Side}
				}
				b := block{x: x, y: y, bottom: base, top: base + h, topTile: topT, sideTile: side, collide: collide(true)}
				if math.IsInf(lv.colTop[c], -1) && lv.terrain[c] > 0 {
					// The first block of a cell the terrain raises reaches down to where the layer stands without it, so a raised cell is a solid column.
					b.bottom -= lv.terrain[c]
				}
				if !b.flat() {
					lv.solid[c] = append(lv.solid[c], len(lv.blocks))
				}
				lv.blocks = append(lv.blocks, b)
				lv.colTop[c] = math.Max(lv.colTop[c], b.top)
			case r.Slope != nil:
				s := r.Slope
				topT, err := pick(s.Top, cell, hasCell, "slope.top")
				if err != nil {
					return err
				}
				side := topT
				side.flags = 0
				if s.Side != nil {
					side = tileRef{ts: ruleTS, id: *s.Side}
				}
				lv.ramps = append(lv.ramps, ramp{x: x, y: y, base: base, topTile: topT, sideTile: side, collide: collide(true), fixedRise: s.Rise})
			case r.Cross != nil, r.Billboard != nil:
				s, bill := r.Cross, false
				if s == nil {
					s, bill = r.Billboard, true
				}
				t, err := pick(s.Tile, cell, hasCell, "tile")
				if err != nil {
					return err
				}
				t.flags &= gametilemap.FlipHorizontal
				hgt := s.Height
				if hgt == 0 {
					hgt = f.TileSize
				}
				lv.sprites = append(lv.sprites, sprite{x: x, y: y, base: surface, height: hgt, tile: t, billboard: bill})
			case r.Kit != nil:
				kp := filepath.Join(o.MappingDir, filepath.FromSlash(r.Kit.Kit))
				kit, ok := kits[kp]
				if !ok {
					var err error
					if kit, err = wfc.LoadKit(kp); err != nil {
						return fmt.Errorf("%s: %w", r.Label(ri), err)
					}
					kits[kp] = kit
				}
				p := kitPiece{x: x, y: y, base: surface, kit: kit, kitPath: kp, piece: r.Kit.Piece, collide: collide(true), auto: r.Kit.Autotile, layer: li, rule: ri}
				if p.auto == nil && r.Kit.Rotate == mapspec.RotateFlags {
					p.rot, p.mirror = flagTurn(gid & gametilemap.FlipMask)
				}
				lv.kits = append(lv.kits, p)
			}
		}
		lv.report.Layers = append(lv.report.Layers, lr)
	}
	lv.resolveRamps()
	for _, b := range lv.blocks {
		if n := (b.top - b.bottom) / f.TileSize; !(n <= maxCellHeight) {
			return fmt.Errorf("cell %d,%d is %.0f tiles high: want at most %d", b.x, b.y, n, maxCellHeight)
		}
	}
	return lv.resolveAutotiles()
}

// maxCellHeight is how many tiles high a cell's block may stand, whose sides take a face per tile: as many as a map may have cells along a side.
const maxCellHeight = 4096

// cellTop is the top of the highest block in cell x, y, or -Inf outside the map or for an empty cell.
func (lv *level) cellTop(x, y int) float64 {
	if x < 0 || y < 0 || x >= lv.w || y >= lv.h {
		return math.Inf(-1)
	}
	return lv.colTop[y*lv.w+x]
}

// resolveRamps turns each ramp toward its lowest neighbour that stands above it, the step a walker climbs, rather than a wall beside it; north, east, south and west win ties in that order. The ramp rises to that neighbour's top unless the rule fixes its rise.
func (lv *level) resolveRamps() {
	for i := range lv.ramps {
		r := &lv.ramps[i]
		best, dir := math.Inf(1), -1
		for d, st := range dirStep {
			if t := lv.cellTop(r.x+st[0], r.y+st[1]); t > r.base+eps && t < best-eps {
				best, dir = t, d
			}
		}
		switch {
		case dir < 0:
			r.dir, r.rise = north, r.fixedRise
		case r.fixedRise > 0:
			r.dir, r.rise = dir, r.fixedRise
		default:
			r.dir, r.rise = dir, best-r.base
		}
	}
}

// shapeMasks are the neighbours each autotile piece joins unturned, in the order of Autotile.pieces, as bits 1 << direction.
var shapeMasks = [6]int{0, 1 << east, 1<<east | 1<<west, 1<<east | 1<<south, 1<<east | 1<<south | 1<<west, 15}

// turnMask turns a neighbour mask by quarter quarter turns about +Y, as rotY does: each turn sends east to north, north to west, west to south and south to east.
func turnMask(mask, quarter int) int {
	for range ((quarter % 4) + 4) % 4 {
		out := 0
		for d := range 4 {
			if mask&(1<<d) != 0 {
				out |= 1 << ((d + 3) % 4)
			}
		}
		mask = out
	}
	return mask
}

// AutotilePick is the piece and quarter turn an autotile places for a cell whose matched neighbours are mask, or false when it names no piece of that shape.
func AutotilePick(a *mapspec.Autotile, mask int) (string, int, bool) {
	for i, piece := range a.Pieces() {
		if piece == "" {
			continue
		}
		for q := range 4 {
			if turnMask(shapeMasks[i], q) == mask {
				return piece, q * 90, true
			}
		}
	}
	return "", 0, false
}

func (lv *level) resolveAutotiles() error {
	type key struct{ x, y, layer, rule int }
	at := map[key]bool{}
	for _, p := range lv.kits {
		if p.auto != nil {
			at[key{p.x, p.y, p.layer, p.rule}] = true
		}
	}
	kept := lv.kits[:0]
	for _, p := range lv.kits {
		if p.auto != nil {
			mask := 0
			for d, st := range dirStep {
				if at[key{p.x + st[0], p.y + st[1], p.layer, p.rule}] {
					mask |= 1 << d
				}
			}
			piece, rot, ok := AutotilePick(p.auto, mask)
			if !ok {
				lv.report.AutotileMisses++
				continue
			}
			p.piece, p.rot = piece, rot
		}
		kept = append(kept, p)
	}
	lv.kits = kept
	for _, p := range lv.kits {
		if !kitHas(p.kit, p.piece) {
			return fmt.Errorf("kit %s has no piece %q", p.kitPath, p.piece)
		}
	}
	return nil
}

func kitHas(k *wfc.Kit, piece string) bool {
	for _, p := range k.Manifest.Pieces {
		if p.Piece == piece {
			return true
		}
	}
	return false
}

// flagTurn is the quarter turn about +Y, in degrees, and the mirror along the piece's own X that together lay a piece as Tiled's flip flags lay its tile: across the diagonal first, then horizontally, then vertically. Map x runs along +X and map y along +Z.
func flagTurn(flags uint32) (rot int, mirror bool) {
	// m maps a tile's axes (x right, y down) to the cell's: columns are where +x and +y go.
	m := [2][2]int{{1, 0}, {0, 1}}
	mul := func(a, b [2][2]int) [2][2]int {
		return [2][2]int{
			{a[0][0]*b[0][0] + a[0][1]*b[1][0], a[0][0]*b[0][1] + a[0][1]*b[1][1]},
			{a[1][0]*b[0][0] + a[1][1]*b[1][0], a[1][0]*b[0][1] + a[1][1]*b[1][1]},
		}
	}
	if flags&gametilemap.FlipDiagonal != 0 {
		m = mul([2][2]int{{0, 1}, {1, 0}}, m)
	}
	if flags&gametilemap.FlipHorizontal != 0 {
		m = mul([2][2]int{{-1, 0}, {0, 1}}, m)
	}
	if flags&gametilemap.FlipVertical != 0 {
		m = mul([2][2]int{{1, 0}, {0, -1}}, m)
	}
	det := m[0][0]*m[1][1] - m[0][1]*m[1][0]
	if det < 0 {
		// m = R * diag(-1, 1): R's first column is m's negated.
		m[0][0], m[1][0] = -m[0][0], -m[1][0]
		mirror = true
	}
	// rotY by θ sends +X to (cos θ, -sin θ) in (X, Z).
	deg := int(math.Round(math.Atan2(float64(-m[1][0]), float64(m[0][0])) * 180 / math.Pi))
	return ((deg % 360) + 360) % 360, mirror
}

// unmappedList is the cells no rule matched, sorted by layer, tileset, tile and IntGrid value.
func (lv *level) unmappedList() []Unmapped {
	out := make([]Unmapped, 0, len(lv.unmapped))
	for k, n := range lv.unmapped {
		u := Unmapped{Layer: k.layer, Tileset: k.tileset, Count: n}
		if k.tile >= 0 {
			t := k.tile
			u.Tile = &t
		} else {
			v := k.intgrid
			u.IntGrid = &v
		}
		out = append(out, u)
	}
	slices.SortFunc(out, func(a, b Unmapped) int {
		ka := a.Layer + "\x00" + a.Tileset + "\x00" + pad(a.Tile) + pad(a.IntGrid)
		kb := b.Layer + "\x00" + b.Tileset + "\x00" + pad(b.Tile) + pad(b.IntGrid)
		switch {
		case ka < kb:
			return -1
		case ka > kb:
			return 1
		}
		return 0
	})
	return out
}

func pad(p *int) string {
	if p == nil {
		return "-"
	}
	s := strconv.Itoa(*p)
	for len(s) < 10 {
		s = "0" + s
	}
	return s
}
