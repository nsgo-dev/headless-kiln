package gngeom

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// meshCone makes a cone from Radius Top at the top, Depth above the origin, to Radius Bottom at the origin.
func meshCone(x *gn.Exec) error {
	n, err := ints(x, "Vertices", "Side Segments")
	if err != nil {
		return err
	}
	fill, err := fillSegments(x)
	if err != nil {
		return err
	}
	r, err := floats(x, "Radius Top", "Radius Bottom", "Depth")
	if err != nil {
		return err
	}
	return cone(x, n[0], n[1], fill, r[0], r[1], r[2], 0)
}

// meshCylinder makes a cylinder of Radius, Depth high and centred on the origin.
func meshCylinder(x *gn.Exec) error {
	n, err := ints(x, "Vertices", "Side Segments")
	if err != nil {
		return err
	}
	fill, err := fillSegments(x)
	if err != nil {
		return err
	}
	r, err := floats(x, "Radius", "Depth")
	if err != nil {
		return err
	}
	return cone(x, n[0], n[1], fill, r[0], r[0], r[1], -r[1]/2)
}

// fillSegments reads Fill Segments, which only filled caps have.
func fillSegments(x *gn.Exec) (int, error) {
	if x.Storage().Int("fill_type") == 0 {
		return 1, nil
	}
	f, err := ints(x, "Fill Segments")
	if err != nil {
		return 0, err
	}
	return f[0], nil
}

// cone builds a cone or cylinder of n points around, side segments from top to bottom and fill segments across each cap, its bottom at height z0. Its rings run from the top cap's innermost to the bottom cap's innermost; a zero radius is a single point instead of a ring, and a cone with both radii zero is a line. Caps are n-gons or fans around a centre point, or left open. The UV map puts the top cap on a circle at (0.25, 0.25) and the bottom one at (0.75, 0.25), each 0.225 across, and the side on the strip above them, or across the whole map without caps; a side that narrows to a point is mapped as a circle in place of the cap at that end instead.
func cone(x *gn.Exec, n, side, fill int, rt, rb, depth, z0 float64) error {
	fillType := int(x.Storage().Int("fill_type"))
	if n < 3 || side < 1 || (fillType != 0 && fill < 1) {
		x.Set("Mesh", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	if fillType == 0 {
		fill = 0
	}
	if err := blend.CheckSize("points", n, side+1+2*fill); err != nil {
		return err
	}
	b := &meshBuilder{}
	ztop := z0 + depth
	if rt == 0 && rb == 0 {
		for k := range side + 1 {
			b.vert(vec(0, 0, ztop-depth*float64(k)/float64(side)))
			if k > 0 {
				b.edge(int32(k-1), int32(k))
			}
		}
		output(x, b.mesh(false), gn.NewArray(gn.TVector, 0), map[string][]bool{"Top": {}, "Side": {}, "Bottom": {}})
		return nil
	}
	caps := fillType != 0
	fan := fillType == 2

	// The rings from top to bottom, each with how the UV map places it.
	type ringInfo struct {
		verts []int32
		// uv maps corner i of the ring (i == n for the seam) in each region it borders.
		region string
		f      float64
		k      int
	}
	var rings []ringInfo
	var topPoint, bottomPoint int32 = -1, -1
	if rt == 0 {
		topPoint = b.vert(vec(0, 0, ztop))
	} else if caps {
		if fan {
			topPoint = b.vert(vec(0, 0, ztop))
		}
		for j := 1; j < fill; j++ {
			rings = append(rings, ringInfo{verts: ring(b, n, rt*float64(j)/float64(fill), ztop), region: "top", f: float64(j) / float64(fill)})
		}
	}
	for k := range side + 1 {
		r := rt + (rb-rt)*float64(k)/float64(side)
		if r == 0 {
			continue
		}
		rings = append(rings, ringInfo{verts: ring(b, n, r, ztop-depth*float64(k)/float64(side)), region: "side", k: k})
	}
	if rb == 0 {
		bottomPoint = b.vert(vec(0, 0, z0))
	} else if caps {
		for j := fill - 1; j >= 1; j-- {
			rings = append(rings, ringInfo{verts: ring(b, n, rb*float64(j)/float64(fill), z0), region: "bottom", f: float64(j) / float64(fill)})
		}
		if fan {
			bottomPoint = b.vert(vec(0, 0, z0))
		}
	}

	// UVs.
	angle := func(i int) float64 { return 2 * math.Pi * float64(i) / float64(n) }
	circle := func(cx, f float64, i int) gn.Vec3 {
		return vec(cx+0.225*f*math.Cos(angle(i)), 0.25+0.225*f*math.Sin(angle(i)), 0)
	}
	vb, vs := 0.0, 1.0
	if caps {
		vb, vs = 0.5, 0.5
	}
	// uv is where corner i of ring ri lies in region: the top or bottom cap, or the side.
	uv := func(ri, i int, region string) gn.Vec3 {
		rg := rings[ri]
		switch region {
		case "top":
			if rg.region == "top" {
				return circle(0.25, rg.f, i)
			}
			return circle(0.25, 1, i)
		case "bottom":
			if rg.region == "bottom" {
				return circle(0.75, rg.f, i)
			}
			return circle(0.75, 1, i)
		}
		switch {
		case rt == 0:
			return circle(0.25, float64(rg.k)/float64(side), i)
		case rb == 0:
			return circle(0.75, float64(side-rg.k)/float64(side), i)
		}
		return vec(float64(i)/float64(n), vb+vs*float64(rg.k)/float64(side), 0)
	}
	pointUV := func(region string) gn.Vec3 {
		if region == "top" || (region == "side" && rt == 0) {
			return vec(0.25, 0.25, 0)
		}
		return vec(0.75, 0.25, 0)
	}

	// Edges: from the top point, then each ring and the edges down to the next ring or the bottom point.
	if topPoint >= 0 {
		for _, v := range rings[0].verts {
			b.edge(topPoint, v)
		}
	}
	for ri, rg := range rings {
		for i, v := range rg.verts {
			b.edge(v, rg.verts[(i+1)%n])
		}
		if ri+1 < len(rings) {
			for i, v := range rg.verts {
				b.edge(v, rings[ri+1].verts[i])
			}
		} else if bottomPoint >= 0 {
			for _, v := range rg.verts {
				b.edge(v, bottomPoint)
			}
		}
	}

	var top, sides, bottom []bool
	mark := func(region string) {
		top = append(top, region == "top")
		sides = append(sides, region == "side")
		bottom = append(bottom, region == "bottom")
	}
	// The top cap, or the side's triangles to the top point.
	first, last := 0, len(rings)-1
	switch {
	case rt == 0:
		for i := range n {
			b.face([]int32{rings[first].verts[i], rings[first].verts[(i+1)%n], topPoint}, uv(first, i, "side"), uv(first, i+1, "side"), pointUV("side"))
			mark("side")
		}
	case caps && fan:
		for i := range n {
			b.face([]int32{rings[first].verts[i], rings[first].verts[(i+1)%n], topPoint}, uv(first, i, "top"), uv(first, i+1, "top"), pointUV("top"))
			mark("top")
		}
	case caps:
		corners := make([]gn.Vec3, n)
		for i := range n {
			corners[i] = uv(first, i, "top")
		}
		b.face(rings[first].verts, corners...)
		mark("top")
	}
	for ri := range len(rings) - 1 {
		a, c := rings[ri], rings[ri+1]
		region := "side"
		switch {
		case a.region == "top":
			region = "top"
		case c.region == "bottom":
			region = "bottom"
		}
		for i := range n {
			j := (i + 1) % n
			ui := i + 1
			if region != "side" {
				ui = j
			}
			b.face([]int32{a.verts[i], c.verts[i], c.verts[j], a.verts[j]}, uv(ri, i, region), uv(ri+1, i, region), uv(ri+1, ui, region), uv(ri, ui, region))
			mark(region)
		}
	}
	switch {
	case rb == 0:
		for i := range n {
			b.face([]int32{rings[last].verts[i], bottomPoint, rings[last].verts[(i+1)%n]}, uv(last, i, "side"), pointUV("side"), uv(last, i+1, "side"))
			mark("side")
		}
	case caps && fan:
		for i := range n {
			b.face([]int32{rings[last].verts[i], bottomPoint, rings[last].verts[(i+1)%n]}, uv(last, i, "bottom"), pointUV("bottom"), uv(last, (i+1)%n, "bottom"))
			mark("bottom")
		}
	case caps:
		vs := make([]int32, n)
		corners := make([]gn.Vec3, n)
		for i := range n {
			vs[i] = rings[last].verts[n-1-i]
			corners[i] = uv(last, n-1-i, "bottom")
		}
		b.face(vs, corners...)
		mark("bottom")
	}
	output(x, b.mesh(true), b.uvArray(), map[string][]bool{"Top": top, "Side": sides, "Bottom": bottom})
	return nil
}
