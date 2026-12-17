package scene

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// uvPackTileOffset is the UV origin of UDIM tile (0 meaning 1001), the corner the packer shifts its [0,1]^2 layout to.
func uvPackTileOffset(tile int) (float64, float64, error) {
	if tile == 0 {
		return 0, 0, nil
	}
	if tile < 1001 || tile > 1100 {
		return 0, 0, fmt.Errorf("uv pack: UDIM tile must be between 1001 and 1100, got %d", tile)
	}
	u, v, _ := UDIMTileOffset(tile)
	return float64(u), float64(v), nil
}

// uvPinMatcher decides which parts PackBuiltUVs keeps in place: parts with a listed material, named as kiln parts list names it (its name, its source glTF material's name, else material_<id>, which always matches too), and parts of a listed object or its descendants.
type uvPinMatcher struct {
	materials map[string]bool
	partNames map[*scenemodel.Part]string
	objects   []*scene3d.Node
	ids       []string
	seen      map[string]bool
}

func newUVPinMatcher(b *scenemodel.Built, materials, objects []string) (*uvPinMatcher, error) {
	m := &uvPinMatcher{materials: map[string]bool{}, seen: map[string]bool{}}
	for _, name := range materials {
		m.materials[name] = true
	}
	if len(materials) > 0 {
		m.partNames, _ = resolveGLTFMaterials(b)
	}
	for _, id := range objects {
		n := b.Objects[id]
		if n == nil {
			return nil, fmt.Errorf("uv pack: unknown pinned object id %q", id)
		}
		m.objects = append(m.objects, n)
		m.ids = append(m.ids, id)
	}
	return m, nil
}

// match reports whether part p of d is pinned, recording which listed materials it used.
func (m *uvPinMatcher) match(d *scenemodel.Drawable, p *scenemodel.Part) bool {
	pinned := false
	if len(m.materials) > 0 {
		// A part using a YAML material file matches as material_<id>, not by its file name, until nsgo-game#4038 (https://github.com/nsgo-dev/nsgo-game/issues/4038) exposes the name ExportGLB gives the material.
		for _, name := range [2]string{resolvedPartMaterialName(p, m.partNames), fmt.Sprintf("material_%d", p.MaterialID)} {
			if m.materials[name] {
				m.seen[name] = true
				pinned = true
			}
		}
	}
	for _, n := range m.objects {
		if isDescendantOrSelf(d.Node, n) {
			pinned = true
		}
	}
	return pinned
}

// unmatched fails for a pinned material no packed part uses, which is most likely a misspelling.
func (m *uvPinMatcher) unmatched() error {
	var missing []string
	for name := range m.materials {
		if !m.seen[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	slices.Sort(missing)
	return fmt.Errorf("uv pack: no packed part uses pinned material %s", strings.Join(missing, ", "))
}

// uvRect is a rectangle of texels in the packer's cell space: [x, x+w) x [y, y+h).
type uvRect struct{ x, y, w, h int }

// splitPinnedCharts removes the charts of pinned meshes from charts, and returns, for each that lies (partly) in the target tile, the cell-space rectangle a packed chart must stay out of: its UV bounding box in texels, grown by margin on its lower sides so packed content keeps margin texels from it the way neighbouring cells do.
func splitPinnedCharts(meshes []*render3d.Mesh, charts []uvPackChart, pinned []bool, channel, size, margin int, tileU, tileV float64) ([]uvPackChart, []uvRect, int) {
	if !slices.Contains(pinned, true) {
		return charts, nil, 0
	}
	inner := size - margin
	fs := float64(size)
	var (
		free      []uvPackChart
		obstacles []uvRect
		n         int
	)
	for _, c := range charts {
		// A chart merged by MergeOverlapping spans parts; it stays in place when any of them is pinned, keeping its stacked islands together.
		isPinned := false
		for k := range c.verts {
			if p := c.partOf(k); p < len(pinned) && pinned[p] {
				isPinned = true
				break
			}
		}
		if !isPinned {
			free = append(free, c)
			continue
		}
		n++
		u0, u1, v0, v1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for k, v := range c.verts {
			uvs := meshes[c.partOf(k)].UVs
			if channel == 1 {
				uvs = meshes[c.partOf(k)].UV2s
			}
			uv := uvs[v]
			u0, u1 = min(u0, float64(uv.X)), max(u1, float64(uv.X))
			v0, v1 = min(v0, float64(uv.Y)), max(v1, float64(uv.Y))
		}
		x0 := max(int(math.Floor((u0-tileU)*fs))-margin, 0)
		y0 := max(int(math.Floor((v0-tileV)*fs))-margin, 0)
		x1 := min(int(math.Ceil((u1-tileU)*fs)), inner)
		y1 := min(int(math.Ceil((v1-tileV)*fs)), inner)
		if x1 > x0 && y1 > y0 {
			obstacles = append(obstacles, uvRect{x0, y0, x1 - x0, y1 - y0})
		}
	}
	return free, obstacles, n
}

// maxRectsPackOpts is skylinePackOpts around obstacles: the same cells in the same three orders, placed by a maximal-rectangles packer (the free space as every largest empty rectangle) at the free position whose top is lowest, then leftmost. A skyline cannot leave the holes beside and below pinned islands free, so this packer takes over whenever there are any.
func maxRectsPackOpts(charts []uvPackChart, density float64, size, padding int, allowRotate bool, obstacles []uvRect) ([]uvPlacement, bool) {
	for order := range 3 {
		if pl, ok := maxRectsPackOrdered(charts, density, size, padding, allowRotate, obstacles, order); ok {
			return pl, true
		}
	}
	return nil, false
}

func maxRectsPackOrdered(charts []uvPackChart, density float64, size, padding int, allowRotate bool, obstacles []uvRect, order int) ([]uvPlacement, bool) {
	inner := size - padding
	if inner <= 0 {
		return nil, false
	}
	type cell struct {
		i, w, h int
	}
	cells := make([]cell, len(charts))
	for i, c := range charts {
		cells[i] = cell{i, max(int(math.Ceil(c.w*density)), 1) + padding, max(int(math.Ceil(c.h*density)), 1) + padding}
	}
	slices.SortStableFunc(cells, func(a, b cell) int {
		ka := [3]int{max(a.w, a.h), min(a.w, a.h), a.w * a.h}
		kb := [3]int{max(b.w, b.h), min(b.w, b.h), b.w * b.h}
		for k := range 3 {
			if c := cmp.Compare(kb[(order+k)%3], ka[(order+k)%3]); c != 0 {
				return c
			}
		}
		return 0
	})
	free := []uvRect{{0, 0, inner, inner}}
	for _, o := range obstacles {
		free = carveFreeRects(free, o)
	}
	out := make([]uvPlacement, len(charts))
	for _, c := range cells {
		best, bestTop, bestX, turned := -1, math.MaxInt, math.MaxInt, false
		for o := range 2 {
			w, h := c.w, c.h
			if o == 1 {
				if !allowRotate || w == h {
					break
				}
				w, h = h, w
			}
			for fi, f := range free {
				if w > f.w || h > f.h {
					continue
				}
				if top := f.y + h; top < bestTop || (top == bestTop && f.x < bestX) {
					best, bestTop, bestX, turned = fi, top, f.x, o == 1
				}
			}
		}
		if best < 0 {
			return nil, false
		}
		w, h := c.w, c.h
		if turned {
			w, h = h, w
		}
		f := free[best]
		out[c.i] = uvPlacement{x: float64(f.x + padding), y: float64(f.y + padding), turned: turned}
		free = carveFreeRects(free, uvRect{f.x, f.y, w, h})
	}
	return out, true
}

// carveFreeRects removes r from the maximal free rectangles free: each one r overlaps splits into the up to four maximal rectangles beside, above and below r, and rectangles inside another are dropped (the earlier of two equal ones stays), so the list stays in a fixed order.
func carveFreeRects(free []uvRect, r uvRect) []uvRect {
	var out []uvRect
	for _, f := range free {
		if r.x >= f.x+f.w || r.x+r.w <= f.x || r.y >= f.y+f.h || r.y+r.h <= f.y {
			out = append(out, f)
			continue
		}
		if r.x > f.x {
			out = append(out, uvRect{f.x, f.y, r.x - f.x, f.h})
		}
		if e := r.x + r.w; e < f.x+f.w {
			out = append(out, uvRect{e, f.y, f.x + f.w - e, f.h})
		}
		if r.y > f.y {
			out = append(out, uvRect{f.x, f.y, f.w, r.y - f.y})
		}
		if e := r.y + r.h; e < f.y+f.h {
			out = append(out, uvRect{f.x, e, f.w, f.y + f.h - e})
		}
	}
	inside := func(a, b uvRect) bool {
		return a.x >= b.x && a.y >= b.y && a.x+a.w <= b.x+b.w && a.y+a.h <= b.y+b.h
	}
	var kept []uvRect
	for i, a := range out {
		drop := false
		for j, b := range out {
			if i != j && inside(a, b) && (a != b || j < i) {
				drop = true
				break
			}
		}
		if !drop {
			kept = append(kept, a)
		}
	}
	return kept
}
