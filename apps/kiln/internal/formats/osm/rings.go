package osm

import (
	"fmt"
	"math"
	"slices"
)

// Polygon is an area: one outer ring and the inner rings (holes, such as a courtyard) inside it, each a closed list of node IDs that repeats its first node at the end.
type Polygon struct {
	Outer  []int64
	Inners [][]int64
}

// IsArea reports whether a relation describes an area: a multipolygon, or a boundary, whose members are its rings.
func IsArea(r *Relation) bool {
	t := r.Tags["type"]
	return t == "multipolygon" || t == "boundary"
}

// Multipolygon assembles a multipolygon relation's way members into polygons. Ways join end to end into closed rings by shared node IDs, in either direction, so a lake may be drawn as three ways; role inner makes a hole and outer, or no role, an outer ring. Each inner ring goes to the smallest outer ring holding it. It fails when a member way is missing from the file, as at the edge of a clipped extract, or a ring does not close.
func (d *Data) Multipolygon(r *Relation) ([]Polygon, error) {
	var outers, inners [][]int64
	for _, m := range r.Members {
		if m.Type != "way" {
			continue
		}
		w := d.ways[m.Ref]
		if w == nil {
			return nil, fmt.Errorf("member way %d is not in the file", m.Ref)
		}
		if len(w.Nodes) < 2 {
			continue
		}
		switch m.Role {
		case "inner":
			inners = append(inners, w.Nodes)
		case "outer", "":
			outers = append(outers, w.Nodes)
		default:
			return nil, fmt.Errorf("member way %d has role %q, not outer or inner", m.Ref, m.Role)
		}
	}
	outerRings, err := AssembleRings(outers)
	if err != nil {
		return nil, fmt.Errorf("outer: %w", err)
	}
	if len(outerRings) == 0 {
		return nil, fmt.Errorf("no outer ring")
	}
	innerRings, err := AssembleRings(inners)
	if err != nil {
		return nil, fmt.Errorf("inner: %w", err)
	}
	polys := make([]Polygon, len(outerRings))
	area := make([]float64, len(outerRings))
	for i, o := range outerRings {
		polys[i].Outer = o
		pts, err := d.lonLat(o)
		if err != nil {
			return nil, err
		}
		area[i] = math.Abs(signedArea(pts))
	}
	for _, in := range innerRings {
		pts, err := d.lonLat(in)
		if err != nil {
			return nil, err
		}
		best := -1
		for i, o := range outerRings {
			opts, _ := d.lonLat(o)
			if pointInRing(pts[0], opts) && (best < 0 || area[i] < area[best]) {
				best = i
			}
		}
		if best < 0 {
			return nil, fmt.Errorf("inner ring at node %d lies in no outer ring", in[0])
		}
		polys[best].Inners = append(polys[best].Inners, in)
	}
	return polys, nil
}

// AssembleRings joins open and closed node lists end to end into closed rings, reversing a list where that makes it join, and returns them in the order their first list appears. It fails when a ring cannot close.
func AssembleRings(parts [][]int64) ([][]int64, error) {
	left := make([][]int64, 0, len(parts))
	for _, p := range parts {
		if len(p) >= 2 {
			left = append(left, p)
		}
	}
	var rings [][]int64
	for len(left) > 0 {
		ring := slices.Clone(left[0])
		left = left[1:]
		for ring[0] != ring[len(ring)-1] {
			end := ring[len(ring)-1]
			found := -1
			for i, s := range left {
				switch end {
				case s[0]:
					ring = append(ring, s[1:]...)
					found = i
				case s[len(s)-1]:
					for k := len(s) - 2; k >= 0; k-- {
						ring = append(ring, s[k])
					}
					found = i
				}
				if found >= 0 {
					break
				}
			}
			if found < 0 {
				return nil, fmt.Errorf("ring from node %d stops open at node %d", ring[0], end)
			}
			left = slices.Delete(left, found, found+1)
		}
		if len(ring) < 4 {
			return nil, fmt.Errorf("ring at node %d has fewer than three nodes", ring[0])
		}
		rings = append(rings, ring)
	}
	return rings, nil
}

// lonLat returns the ring's nodes as longitude, latitude pairs.
func (d *Data) lonLat(ids []int64) ([][2]float64, error) {
	pts := make([][2]float64, len(ids))
	for i, id := range ids {
		n := d.Nodes[id]
		if n == nil {
			return nil, fmt.Errorf("node %d is not in the file", id)
		}
		pts[i] = [2]float64{n.Lon, n.Lat}
	}
	return pts, nil
}

// signedArea is the shoelace area of a closed ring, positive when it runs anticlockwise.
func signedArea(pts [][2]float64) float64 {
	a := 0.0
	for i := 0; i+1 < len(pts); i++ {
		a += pts[i][0]*pts[i+1][1] - pts[i+1][0]*pts[i][1]
	}
	return a / 2
}

// pointInRing reports whether p lies inside the closed ring, by ray crossing.
func pointInRing(p [2]float64, ring [][2]float64) bool {
	in := false
	for i := 0; i+1 < len(ring); i++ {
		a, b := ring[i], ring[i+1]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}
