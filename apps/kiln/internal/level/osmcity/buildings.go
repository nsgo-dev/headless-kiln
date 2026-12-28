package osmcity

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/osm"
)

// roofStyles maps the OSM roof:shape values kiln meshroof builds to its styles; any other shape is drawn flat.
var roofStyles = map[string]string{
	"gabled":    "gable",
	"hipped":    "hip",
	"pyramidal": "hip",
	"skillion":  "shed",
}

// rectangleFill is the share of its bounding rectangle a four-cornered footprint must fill for a pitched roof, which kiln meshroof builds on a rectangle.
const rectangleFill = 0.9

// heights are a building's vertical extent above its ground: walls from base to eaves, the roof from eaves to top.
type heights struct {
	base, eaves, top float64
}

// buildingHeights reads a building's height, min_height, levels and roof height tags as the Simple 3D Buildings scheme defines them: height is the top of the roof, building:levels counts the storeys under it.
func (b *builder) buildingHeights(tags map[string]string, pitched bool, short float64) (heights, string) {
	lh := b.opt.LevelHeight
	roof := 0.0
	if v, ok := osm.ParseLength(tags["roof:height"]); ok {
		roof = v
	} else if n, ok := osm.ParseCount(tags["roof:levels"]); ok {
		roof = float64(n) * lh
	} else if pitched {
		roof = math.Min(math.Max(short*0.35, 1), 6)
	}
	if !pitched {
		roof = 0
	}
	var h heights
	if v, ok := osm.ParseLength(tags["min_height"]); ok {
		h.base = v
	} else if n, ok := osm.ParseCount(tags["building:min_level"]); ok {
		h.base = float64(n) * lh
	}
	if v, ok := osm.ParseLength(tags["height"]); ok {
		h.top = v
		h.eaves = v - roof
	} else {
		levels := b.opt.Levels
		if n, ok := osm.ParseCount(tags["building:levels"]); ok {
			levels = n
		}
		h.eaves = h.base + float64(levels)*lh
		if _, ok := tags["building:min_level"]; ok {
			// building:levels counts every storey from the ground, the ones under the part included.
			h.eaves = float64(levels) * lh
		}
		h.top = h.eaves + roof
	}
	if h.eaves <= h.base+0.1 {
		return h, fmt.Sprintf("its walls would end at %.3g m, not above their base at %.3g m", h.eaves, h.base)
	}
	return h, ""
}

// buildings extrudes every building and building:part footprint, leaving out a building outline that parts inside it draw.
func (b *builder) buildings(feats []*feature) {
	var parts []*feature
	for _, f := range feats {
		if f.cat == CatPart {
			parts = append(parts, f)
		}
	}
	l := b.layer("buildings")
	for _, f := range feats {
		if f.cat != CatBuilding && f.cat != CatPart {
			continue
		}
		if f.cat == CatBuilding && hasPartInside(f, parts) {
			b.rep.Replaced++
			continue
		}
		n := l.add(fmt.Sprintf("%s_%s%d", strings.ReplaceAll(f.cat, ":", "_"), f.kind[:1], f.id))
		if reason := b.building(f, n); reason != "" {
			b.skip(f.kind, f.id, f.cat, reason)
			n.parts, n.mats = nil, nil
			continue
		}
		if f.cat == CatBuilding {
			b.rep.Counts.Buildings++
		} else {
			b.rep.Counts.BuildingParts++
		}
	}
}

// hasPartInside reports whether a building:part lies inside the building's outline, by the centre of its outer ring's bounds.
func hasPartInside(f *feature, parts []*feature) bool {
	for _, pf := range parts {
		for _, pp := range pf.polys {
			c := ringCentre(pp.outer)
			for _, p := range f.polys {
				if pointInRing(c, p.outer) {
					return true
				}
			}
		}
	}
	return false
}

func ringCentre(r [][2]float64) [2]float64 {
	lo, hi := r[0], r[0]
	for _, p := range r {
		lo = [2]float64{math.Min(lo[0], p[0]), math.Min(lo[1], p[1])}
		hi = [2]float64{math.Max(hi[0], p[0]), math.Max(hi[1], p[1])}
	}
	return [2]float64{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2}
}

// building draws one feature's polygons into n, returning why it could not.
func (b *builder) building(f *feature, n *node) string {
	shape := strings.TrimSpace(f.tags["roof:shape"])
	style := roofStyles[shape]
	notRect := false
	for _, p := range f.polys {
		var rect *orientedRect
		if style != "" {
			rect = fitRectangle(p)
		}
		pitched := rect != nil
		notRect = notRect || (style != "" && !pitched)
		short := 0.0
		if rect != nil {
			short = math.Min(rect.w, rect.d)
		}
		h, reason := b.buildingHeights(f.tags, pitched, short)
		if reason != "" {
			return reason
		}
		ground := b.ground.minAt(p.outer)
		h.base += ground
		h.eaves += ground
		h.top += ground
		walls := n.buf(matWall)
		for _, r := range append([][][2]float64{p.outer}, p.holes...) {
			addWalls(walls, r, h.base, h.eaves)
		}
		if err := addCap(n.buf(matWall), p, h.base, false); err != nil {
			return err.Error()
		}
		if !pitched {
			if err := addCap(n.buf(matRoofFlat), p, h.eaves, true); err != nil {
				return err.Error()
			}
			continue
		}
		if err := b.pitchedRoof(n.buf(matRoof), rect, style, f.tags["roof:orientation"] == "across", h); err != nil {
			return err.Error()
		}
	}
	switch {
	case notRect:
		b.flatRoof(shape + " (footprint not a rectangle)")
	case style == "" && shape != "" && shape != "flat":
		b.flatRoof(shape)
	}
	return ""
}

func (b *builder) flatRoof(shape string) {
	if b.rep.FlatRoofs == nil {
		b.rep.FlatRoofs = map[string]int{}
	}
	b.rep.FlatRoofs[shape]++
}

// addWalls adds the wall quads of a ring from y0 to y1, facing out of the solid: rings run anticlockwise round the outside and clockwise round holes, so out is to the right of every edge.
func addWalls(m *meshBuf, ring [][2]float64, y0, y1 float64) {
	u := 0.0
	for i := range ring {
		p, q := ring[i], ring[(i+1)%len(ring)]
		dx, dz := q[0]-p[0], q[1]-p[1]
		l := math.Hypot(dx, dz)
		if l < 1e-6 {
			continue
		}
		nrm := [3]float64{dz / l, 0, -dx / l}
		m.quad([4][3]float64{{p[0], y0, p[1]}, {q[0], y0, q[1]}, {q[0], y1, q[1]}, {p[0], y1, p[1]}}, nrm,
			[4][2]float64{{-u, -y0}, {-u - l, -y0}, {-u - l, -y1}, {-u, -y1}}) // seen from outside q is on the left, and V runs down in an image
		u += l
	}
}

// addCap triangulates the polygon flat at y, facing up or down.
func addCap(m *meshBuf, p poly, y float64, up bool) error {
	tris, pts, err := triangulate(p)
	if err != nil {
		return err
	}
	nrm := [3]float64{0, -1, 0}
	if up {
		nrm[1] = 1
	}
	base := make([]uint32, len(pts))
	for i, q := range pts {
		uv := q
		if !up {
			uv[0] = -uv[0] // the underside is seen the other way round
		}
		base[i] = m.vert([3]float64{q[0], y, q[1]}, nrm, uv)
	}
	for _, t := range tris {
		m.tri(base[t[0]], base[t[1]], base[t[2]], nrm)
	}
	return nil
}

// triangulate cuts the polygon into triangles indexing its outer ring's points and then each hole's.
func triangulate(p poly) ([][3]int, [][2]float64, error) {
	conv := func(r [][2]float64) []cadcore.Vec2 {
		out := make([]cadcore.Vec2, len(r))
		for i, q := range r {
			out[i] = cadcore.Vec2{X: q[0], Y: q[1]}
		}
		return out
	}
	pts := append([][2]float64{}, p.outer...)
	holes := make([][]cadcore.Vec2, len(p.holes))
	for i, h := range p.holes {
		holes[i] = conv(h)
		pts = append(pts, h...)
	}
	tris, err := cadcore.TriangulatePolygon2D(conv(p.outer), holes)
	if err != nil || len(tris) == 0 {
		return nil, nil, fmt.Errorf("footprint does not triangulate (it may cross itself)")
	}
	return tris, pts, nil
}

// orientedRect is a rectangle fitted to a four-cornered footprint: its centre, the unit direction of its d side and its side lengths.
type orientedRect struct {
	cx, cz float64
	ux, uz float64 // along d
	w, d   float64
}

// fitRectangle returns the rectangle along the footprint's longest edge that holds it, when the footprint has four corners, no holes and fills most of it.
func fitRectangle(p poly) *orientedRect {
	if len(p.holes) > 0 || len(p.outer) != 4 {
		return nil
	}
	best, bl := 0, 0.0
	for i := range p.outer {
		q := p.outer[(i+1)%4]
		if l := math.Hypot(q[0]-p.outer[i][0], q[1]-p.outer[i][1]); l > bl {
			best, bl = i, l
		}
	}
	a, c := p.outer[best], p.outer[(best+1)%4]
	ux, uz := (c[0]-a[0])/bl, (c[1]-a[1])/bl
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, q := range p.outer {
		s := q[0]*ux + q[1]*uz  // along
		t := -q[0]*uz + q[1]*ux // across
		lo = [2]float64{math.Min(lo[0], s), math.Min(lo[1], t)}
		hi = [2]float64{math.Max(hi[0], s), math.Max(hi[1], t)}
	}
	d, w := hi[0]-lo[0], hi[1]-lo[1]
	if w*d <= 0 || math.Abs(signedArea(p.outer))/(w*d) < rectangleFill {
		return nil
	}
	ms, mt := (lo[0]+hi[0])/2, (lo[1]+hi[1])/2
	return &orientedRect{cx: ms*ux - mt*uz, cz: ms*uz + mt*ux, ux: ux, uz: uz, w: w, d: d}
}

// pitchedRoof places a kiln meshroof roof on the rectangle at the eaves, its ridge along the longer side (across it with roof:orientation=across), rising to the top.
func (b *builder) pitchedRoof(m *meshBuf, r *orientedRect, style string, across bool, h heights) error {
	ux, uz, w, d := r.ux, r.uz, r.w, r.d
	if d < w {
		ux, uz, w, d = -uz, ux, d, w
	}
	if across {
		ux, uz, w, d = -uz, ux, d, w
	}
	opts := authormeshshrinkwrap.DefaultMeshRoofOptions()
	opts.Style, opts.Width, opts.Depth, opts.Trim = style, w, d, false
	opts.Overhang = 0.2
	opts.Height = math.Max(h.top-h.eaves-opts.Thickness, 0.05)
	built, _, err := authormeshshrinkwrap.BuildMeshRoof(opts)
	if err != nil {
		return fmt.Errorf("roof: %w", err)
	}
	// The roof's ridge runs along its local +Z, which turns onto (ux, uz).
	sin, cos := ux, uz
	place := func(x, y, z float64) [3]float64 {
		return [3]float64{r.cx + x*cos + z*sin, h.eaves + y, r.cz - x*sin + z*cos}
	}
	for _, dr := range built.Drawables {
		for _, part := range dr.Parts {
			mesh := part.Mesh
			first := uint32(len(m.pos))
			for i, p := range mesh.Positions {
				nv := mesh.Normals[i]
				q := place(float64(p.X), float64(p.Y), float64(p.Z))
				nrm := [3]float64{float64(nv.X)*cos + float64(nv.Z)*sin, float64(nv.Y), -float64(nv.X)*sin + float64(nv.Z)*cos}
				uv := [2]float64{}
				if i < len(mesh.UVs) {
					uv = [2]float64{float64(mesh.UVs[i].X), float64(mesh.UVs[i].Y)}
				}
				m.vert(q, nrm, uv)
			}
			// The rotation keeps handedness, so the roof's own winding stands.
			for _, ix := range mesh.Indices {
				m.idx = append(m.idx, first+ix)
			}
		}
	}
	return nil
}
