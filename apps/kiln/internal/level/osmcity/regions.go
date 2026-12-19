package osmcity

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/osm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/pathexport"
)

// Heights of the flat layers above the ground, so the ones drawn later sit on the ones under them: land use, then parks, then water, then railway ballast, with the roads' carriageway above them all. Steps of a few centimetres z-fight with the ground in a view of the whole map, so each layer sits 5 cm above the one under it.
const (
	liftLanduse = 0.05
	liftPark    = 0.10
	liftWater   = 0.15
	liftBallast = 0.20
	liftRoad    = 0.25
)

// parkClass returns the leisure value that makes an area a park, or "".
func parkClass(tags map[string]string) string {
	switch v := tags["leisure"]; v {
	case "park", "garden", "pitch", "playground", "common", "dog_park", "golf_course", "nature_reserve", "recreation_ground":
		return v
	}
	return ""
}

// landuseMaterial returns the material a land use or natural cover area draws with, or nil when it draws none.
func landuseMaterial(tags map[string]string) *material {
	pick := func(m material) *material { return &m }
	switch tags["landuse"] {
	case "grass", "meadow", "village_green", "recreation_ground", "greenfield", "flowerbed":
		return pick(matGrass)
	case "forest":
		return pick(matForest)
	case "farmland", "farmyard", "orchard", "vineyard", "allotments", "plant_nursery", "greenhouse_horticulture":
		return pick(matFarmland)
	case "residential", "commercial", "retail", "civic", "education", "institutional", "religious", "garages", "railway", "construction", "brownfield":
		return pick(matUrban)
	case "industrial", "port", "depot", "quarry", "landfill", "military":
		return pick(matIndustry)
	case "cemetery":
		return pick(matCemetery)
	}
	switch tags["natural"] {
	case "wood":
		return pick(matForest)
	case "grassland", "fell":
		return pick(matGrass)
	case "scrub", "heath", "wetland":
		return pick(matScrubland)
	case "beach", "sand", "bare_rock", "scree", "shingle":
		return pick(matSand)
	}
	if tags["amenity"] == "grave_yard" {
		return pick(matCemetery)
	}
	return nil
}

// regions draws water, parks and land use as flat areas on the ground. Water lies level at the lowest ground under its shore; parks and land use follow the ground, cut finer than the terrain's cells so they do not sink into it.
func (b *builder) regions(feats []*feature) {
	water, land := b.layer("water"), b.layer("landuse")
	for _, f := range feats {
		var m material
		var lift float64
		l := land
		switch f.cat {
		case CatWater:
			m, lift, l = matWater, liftWater, water
		case CatPark:
			m, lift = matPark, liftPark
			if f.tags["leisure"] == "garden" || f.tags["leisure"] == "pitch" {
				m = matGrass
			}
		case CatLanduse:
			m, lift = *landuseMaterial(f.tags), liftLanduse
		default:
			continue
		}
		n := l.add(fmt.Sprintf("%s_%s%d", f.cat, f.kind[:1], f.id))
		buf := n.buf(m)
		var err error
		for i, p := range f.polys {
			if f.cat == CatWater {
				err = addCap(buf, p, f.levels[i]+lift, true)
			} else {
				err = b.drape(buf, p, lift)
			}
			if err != nil {
				break
			}
		}
		if err != nil {
			b.skip(f.kind, f.id, f.cat, err.Error())
			n.parts, n.mats = nil, nil
			continue
		}
		switch f.cat {
		case CatWater:
			b.rep.Counts.Water++
		case CatPark:
			b.rep.Counts.Parks++
		default:
			b.rep.Counts.Landuse++
		}
	}
}

// basinDepth is how far basins sinks the ground under water below the water's surface.
const basinDepth = 0.5

// basins sets each water polygon's level to the lowest ground on its shore and sinks the ground vertices inside it to basinDepth under that level, so a lake on sloping ground is not buried by the ground up the slope. A heightmap usually holds a lake level already; on flat ground there is nothing to sink.
func (b *builder) basins(feats []*feature) {
	g := b.ground
	for _, f := range feats {
		if f.cat != CatWater {
			continue
		}
		f.levels = make([]float64, len(f.polys))
		for k, p := range f.polys {
			f.levels[k] = g.minAt(p.outer)
		}
		if g.flat {
			continue
		}
		for k, p := range f.polys {
			bed := f.levels[k] - basinDepth
			lo, hi := bounds(p.outer)
			i0, i1 := g.index(lo[0], g.x0, g.sx, g.nx), g.index(hi[0], g.x0, g.sx, g.nx)
			j0, j1 := g.index(lo[1], g.z0, g.sz, g.nz), g.index(hi[1], g.z0, g.sz, g.nz)
			for j := j0; j <= j1; j++ {
				for i := i0; i <= i1; i++ {
					q := [2]float64{g.x0 + float64(i)*g.sx, g.z0 + float64(j)*g.sz}
					if !p.contains(q) {
						continue
					}
					h := &g.h[j*(g.nx+1)+i]
					*h = math.Min(*h, bed)
				}
			}
		}
	}
}

// maxDrapeDepth bounds how many times drape halves a triangle.
const maxDrapeDepth = 6

// drape adds the polygon lift above the ground, splitting its triangles until no edge is longer than a ground cell.
func (b *builder) drape(m *meshBuf, p poly, lift float64) error {
	if b.ground.flat {
		return addCap(m, p, lift, true)
	}
	tris, pts, err := triangulate(p)
	if err != nil {
		return err
	}
	step := math.Min(b.ground.sx, b.ground.sz)
	up := [3]float64{0, 1, 0}
	var split func(a, c, d [2]float64, depth int)
	split = func(a, c, d [2]float64, depth int) {
		la, lc, ld := dist(c, d), dist(a, d), dist(a, c)
		if depth >= maxDrapeDepth || math.Max(la, math.Max(lc, ld)) <= step {
			var ix [3]uint32
			for k, q := range [3][2]float64{a, c, d} {
				ix[k] = m.vert([3]float64{q[0], b.ground.at(q[0], q[1]) + lift, q[1]}, up, q)
			}
			m.tri(ix[0], ix[1], ix[2], up)
			return
		}
		ac, cd, da := mid(a, c), mid(c, d), mid(d, a)
		split(a, ac, da, depth+1)
		split(ac, c, cd, depth+1)
		split(da, cd, d, depth+1)
		split(ac, cd, da, depth+1)
	}
	for _, t := range tris {
		split(pts[t[0]], pts[t[1]], pts[t[2]], 0)
	}
	return nil
}

func dist(a, c [2]float64) float64 { return math.Hypot(a[0]-c[0], a[1]-c[1]) }

func mid(a, c [2]float64) [2]float64 { return [2]float64{(a[0] + c[0]) / 2, (a[1] + c[1]) / 2} }

// Railway kinds drawn as tracks; others, such as abandoned, platform or construction, are skipped.
var railKinds = map[string]bool{
	"rail": true, "light_rail": true, "subway": true, "tram": true, "narrow_gauge": true, "monorail": true, "funicular": true, "preserved": true, "miniature": true,
}

// Track gauges in metres.
const (
	standardGauge = 1.435
	ballastWidth  = 3.0
)

// railways turns every railway track into an engine spline along its centre line, and draws its ballast as a strip on the ground.
func (b *builder) railways(feats []*feature) pathexport.Set {
	set := pathexport.Set{Source: "osm"}
	l := b.layer("railways")
	for _, f := range feats {
		if f.cat != CatRailway {
			continue
		}
		kind := f.tags["railway"]
		if !railKinds[kind] {
			b.skip(f.kind, f.id, f.cat, fmt.Sprintf("railway=%s is not a track in use", kind))
			continue
		}
		gauge := standardGauge
		if v, ok := osm.ParseLength(f.tags["gauge"]); ok && v > 100 {
			gauge = v / 1000 // gauge is tagged in millimetres
		}
		n := l.add(fmt.Sprintf("railway_w%d", f.id))
		buf := n.buf(matBallast)
		for k, ln := range f.lines {
			pts := b.densify(ln.pts)
			pos := make([][3]float64, len(pts))
			for i, p := range pts {
				pos[i] = [3]float64{round3(p[0]), round3(b.ground.at(p[0], p[1])), round3(p[1])}
			}
			name := fmt.Sprintf("railway_w%d", f.id)
			if len(f.lines) > 1 {
				name = fmt.Sprintf("%s_%d", name, k+1)
			}
			path := pathexport.FromRoad(name, pos, false, gauge)
			path.Attrs = map[string]string{"railway": kind, "osm": f.element()}
			for _, key := range []string{"name", "bridge", "tunnel", "layer", "service", "electrified"} {
				if v := f.tags[key]; v != "" {
					path.Attrs[key] = v
				}
			}
			set.Paths = append(set.Paths, path)
			if !osm.Yes(f.tags["tunnel"]) {
				b.ribbon(buf, pts, ballastWidth, liftBallast)
			}
		}
		b.rep.Counts.Railways++
	}
	return set
}

// densify adds points along a polyline so no segment is longer than a ground cell, for lines that follow the ground.
func (b *builder) densify(pts [][2]float64) [][2]float64 {
	if b.ground.flat {
		return pts
	}
	step := math.Min(b.ground.sx, b.ground.sz)
	out := [][2]float64{pts[0]}
	for i := 1; i < len(pts); i++ {
		a, c := pts[i-1], pts[i]
		n := int(math.Ceil(dist(a, c) / step))
		for k := 1; k < n; k++ {
			t := float64(k) / float64(n)
			out = append(out, [2]float64{a[0] + (c[0]-a[0])*t, a[1] + (c[1]-a[1])*t})
		}
		out = append(out, c)
	}
	return out
}

// ribbon draws a flat strip width wide along the polyline, lift above the ground, mitred at its bends.
func (b *builder) ribbon(m *meshBuf, pts [][2]float64, width, lift float64) {
	if len(pts) < 2 {
		return
	}
	hw := width / 2
	up := [3]float64{0, 1, 0}
	dir := func(a, c [2]float64) [2]float64 {
		l := dist(a, c)
		if l < 1e-9 {
			return [2]float64{1, 0}
		}
		return [2]float64{(c[0] - a[0]) / l, (c[1] - a[1]) / l}
	}
	var prevL, prevR uint32
	u := 0.0
	for i, p := range pts {
		var t [2]float64
		switch i {
		case 0:
			t = dir(p, pts[1])
		case len(pts) - 1:
			t = dir(pts[i-1], p)
		default:
			a, c := dir(pts[i-1], p), dir(p, pts[i+1])
			t = dir([2]float64{}, [2]float64{a[0] + c[0], a[1] + c[1]})
		}
		// The mitre lengthens the offset so the strip keeps its width, up to twice it at sharp bends.
		scale := 1.0
		if i > 0 && i < len(pts)-1 {
			a := dir(pts[i-1], p)
			if c := a[0]*t[0] + a[1]*t[1]; c > 0.5 {
				scale = 1 / c
			} else {
				scale = 2
			}
		}
		if i > 0 {
			u += dist(pts[i-1], p)
		}
		nx, nz := -t[1]*hw*scale, t[0]*hw*scale
		lp := [2]float64{p[0] + nx, p[1] + nz}
		rp := [2]float64{p[0] - nx, p[1] - nz}
		li := m.vert([3]float64{lp[0], b.ground.at(lp[0], lp[1]) + lift, lp[1]}, up, [2]float64{0, u})
		ri := m.vert([3]float64{rp[0], b.ground.at(rp[0], rp[1]) + lift, rp[1]}, up, [2]float64{width, u})
		if i > 0 {
			m.tri(prevL, prevR, ri, up)
			m.tri(prevL, ri, li, up)
		}
		prevL, prevR = li, ri
	}
}

// bounds returns the lowest and highest x and z of the points.
func bounds(pts [][2]float64) (lo, hi [2]float64) {
	lo, hi = [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, p := range pts {
		lo = [2]float64{math.Min(lo[0], p[0]), math.Min(lo[1], p[1])}
		hi = [2]float64{math.Max(hi[0], p[0]), math.Max(hi[1], p[1])}
	}
	return lo, hi
}
