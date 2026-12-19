package cadcore

import (
	"fmt"
	"math"
)

// Box builds a centered axis-aligned rectangular solid of size (w, h, d).
func Box(w, h, d float64) (*PolyMesh, error) {
	if w <= 0 || h <= 0 || d <= 0 {
		return nil, fmt.Errorf("box dimensions must be positive, got [%g, %g, %g]", w, h, d)
	}
	hx, hy, hz := 0.5*w, 0.5*h, 0.5*d
	m := NewPolyMesh()
	m.Verts = []Vec3{
		{-hx, -hy, -hz}, // 0
		{+hx, -hy, -hz}, // 1
		{+hx, -hy, +hz}, // 2
		{-hx, -hy, +hz}, // 3
		{-hx, +hy, -hz}, // 4
		{+hx, +hy, -hz}, // 5
		{+hx, +hy, +hz}, // 6
		{-hx, +hy, +hz}, // 7
	}
	m.AddFace([]int{0, 1, 2, 3}, "bottom", false)
	m.AddFace([]int{4, 7, 6, 5}, "top", false)
	m.AddFace([]int{3, 2, 6, 7}, "front", false)
	m.AddFace([]int{1, 0, 4, 5}, "back", false)
	m.AddFace([]int{2, 1, 5, 6}, "right", false)
	m.AddFace([]int{0, 3, 7, 4}, "left", false)
	m.MarkAllEdgesSharp(1.0)
	return m, nil
}

// Cylinder builds a centered Y-up cylinder with radius r, height h, and segs sides.
func Cylinder(r, h float64, segs int) (*PolyMesh, error) {
	if r <= 0 || h <= 0 {
		return nil, fmt.Errorf("cylinder radius and height must be positive, got r=%g h=%g", r, h)
	}
	if segs < 3 {
		return nil, fmt.Errorf("cylinder segments must be >= 3, got %d", segs)
	}
	return Cone(r, r, h, segs)
}

// Cone builds a centered Y-up cone or frustum with bottom radius rBottom, top radius rTop, height h, and segs sides.
// Either rBottom or rTop (but not both) may be 0 to form a pointed cone with an exact apex vertex.
func Cone(rBottom, rTop, h float64, segs int) (*PolyMesh, error) {
	if h <= 0 {
		return nil, fmt.Errorf("cone height must be positive, got %g", h)
	}
	if rBottom < 0 || rTop < 0 || (rBottom == 0 && rTop == 0) {
		return nil, fmt.Errorf("cone radii must be non-negative and not both zero, got bottom=%g top=%g", rBottom, rTop)
	}
	if segs < 3 {
		return nil, fmt.Errorf("cone segments must be >= 3, got %d", segs)
	}

	m := NewPolyMesh()
	hy := 0.5 * h
	side := &Surface{Kind: SurfaceCone, Axis: Vec3{Y: 1}, Ref: Vec3{X: 1}, Radius: 0.5 * (rBottom + rTop), Slope: (rTop - rBottom) / h}
	if rBottom == rTop {
		side.Kind, side.Slope = SurfaceCylinder, 0
	}
	var botRing, topRing []int
	var botApex, topApex int

	if rBottom > 0 {
		botRing = make([]int, segs)
		for i := range segs {
			th := 2 * math.Pi * float64(i) / float64(segs)
			botRing[i] = m.AddVert(Vec3{rBottom * math.Cos(th), -hy, -rBottom * math.Sin(th)})
		}
	} else {
		botApex = m.AddVert(Vec3{0, -hy, 0})
	}

	if rTop > 0 {
		topRing = make([]int, segs)
		for i := range segs {
			th := 2 * math.Pi * float64(i) / float64(segs)
			topRing[i] = m.AddVert(Vec3{rTop * math.Cos(th), +hy, -rTop * math.Sin(th)})
		}
	} else {
		topApex = m.AddVert(Vec3{0, +hy, 0})
	}

	switch {
	case rBottom > 0 && rTop > 0:
		for i := range segs {
			ni := (i + 1) % segs
			fi := m.AddFace([]int{botRing[i], botRing[ni], topRing[ni], topRing[i]}, "sides", true)
			m.Faces[fi].Surface = side
		}
		m.AddFace(topRing, "top", false)
		revBot := make([]int, segs)
		for i := range segs {
			revBot[i] = botRing[segs-1-i]
		}
		m.AddFace(revBot, "bottom", false)
		m.MarkSharpLoop(botRing, 1.0)
		m.MarkSharpLoop(topRing, 1.0)

	case rBottom > 0 && rTop == 0:
		for i := range segs {
			ni := (i + 1) % segs
			fi := m.AddFace([]int{botRing[i], botRing[ni], topApex}, "sides", true)
			m.Faces[fi].Surface = side
		}
		revBot := make([]int, segs)
		for i := range segs {
			revBot[i] = botRing[segs-1-i]
		}
		m.AddFace(revBot, "bottom", false)
		m.MarkSharpLoop(botRing, 1.0)

	case rBottom == 0 && rTop > 0:
		for i := range segs {
			ni := (i + 1) % segs
			fi := m.AddFace([]int{botApex, topRing[ni], topRing[i]}, "sides", true)
			m.Faces[fi].Surface = side
		}
		m.AddFace(topRing, "top", false)
		m.MarkSharpLoop(topRing, 1.0)
	}

	return m, nil
}

// Sphere builds a centered watertight UV sphere with radius r, segs longitude divisions, and rings latitude divisions.
func Sphere(r float64, segs, rings int) (*PolyMesh, error) {
	if r <= 0 {
		return nil, fmt.Errorf("sphere radius must be positive, got %g", r)
	}
	if segs < 3 {
		return nil, fmt.Errorf("sphere segments must be >= 3, got %d", segs)
	}
	if rings < 2 {
		return nil, fmt.Errorf("sphere rings must be >= 2, got %d", rings)
	}

	m := NewPolyMesh()
	surf := &Surface{Kind: SurfaceSphere, Axis: Vec3{Y: 1}, Ref: Vec3{X: 1}, Radius: r}
	defer m.setSurface(0, surf)
	north := m.AddVert(Vec3{0, r, 0})

	latRings := make([][]int, rings-1)
	for j := 1; j < rings; j++ {
		phi := math.Pi * float64(j) / float64(rings)
		y := r * math.Cos(phi)
		sr := r * math.Sin(phi)
		ring := make([]int, segs)
		for i := range segs {
			th := 2 * math.Pi * float64(i) / float64(segs)
			ring[i] = m.AddVert(Vec3{sr * math.Cos(th), y, -sr * math.Sin(th)})
		}
		latRings[j-1] = ring
	}
	south := m.AddVert(Vec3{0, -r, 0})

	// Top cap triangles from north pole to first ring.
	first := latRings[0]
	for i := range segs {
		ni := (i + 1) % segs
		m.AddFace([]int{north, first[i], first[ni]}, "sides", true)
	}
	// Middle latitude quad bands.
	for j := 0; j+1 < len(latRings); j++ {
		upper := latRings[j]
		lower := latRings[j+1]
		for i := range segs {
			ni := (i + 1) % segs
			m.AddFace([]int{upper[i], lower[i], lower[ni], upper[ni]}, "sides", true)
		}
	}
	// Bottom cap triangles from last ring to south pole.
	last := latRings[len(latRings)-1]
	for i := range segs {
		ni := (i + 1) % segs
		m.AddFace([]int{last[i], south, last[ni]}, "sides", true)
	}
	return m, nil
}

// Torus builds a centered Y-axis torus lying in the XZ plane with major radius majorR and tube radius minorR.
func Torus(majorR, minorR float64, majorSegs, minorSegs int) (*PolyMesh, error) {
	if majorR <= 0 || minorR <= 0 {
		return nil, fmt.Errorf("torus radii must be positive, got major=%g minor=%g", majorR, minorR)
	}
	if minorR >= majorR {
		return nil, fmt.Errorf("torus minorRadius (%g) must be less than majorRadius (%g) to stay manifold", minorR, majorR)
	}
	if majorSegs < 3 || minorSegs < 3 {
		return nil, fmt.Errorf("torus segments must be >= 3, got major=%d minor=%d", majorSegs, minorSegs)
	}

	m := NewPolyMesh()
	defer m.setSurface(0, &Surface{Kind: SurfaceTorus, Axis: Vec3{Y: 1}, Ref: Vec3{X: 1}, Radius: majorR, Minor: minorR})
	grid := make([][]int, majorSegs)
	for i := range majorSegs {
		u := 2 * math.Pi * float64(i) / float64(majorSegs)
		cu, su := math.Cos(u), math.Sin(u)
		ring := make([]int, minorSegs)
		for j := range minorSegs {
			v := 2 * math.Pi * float64(j) / float64(minorSegs)
			r := majorR + minorR*math.Cos(v)
			y := minorR * math.Sin(v)
			ring[j] = m.AddVert(Vec3{r * cu, y, -r * su})
		}
		grid[i] = ring
	}

	for i := range majorSegs {
		ni := (i + 1) % majorSegs
		for j := range minorSegs {
			nj := (j + 1) % minorSegs
			m.AddFace([]int{grid[i][j], grid[ni][j], grid[ni][nj], grid[i][nj]}, "sides", true)
		}
	}
	return m, nil
}

// Pipe builds a centered Y-up hollow cylindrical tube with outer radius outerR, inner radius innerR, height h, and segs sides.
func Pipe(outerR, innerR, h float64, segs int) (*PolyMesh, error) {
	if outerR <= 0 || innerR <= 0 || h <= 0 {
		return nil, fmt.Errorf("pipe dimensions must be positive, got outer=%g inner=%g h=%g", outerR, innerR, h)
	}
	if innerR >= outerR {
		return nil, fmt.Errorf("pipe innerRadius (%g) must be less than outerRadius (%g)", innerR, outerR)
	}
	if segs < 3 {
		return nil, fmt.Errorf("pipe segments must be >= 3, got %d", segs)
	}

	m := NewPolyMesh()
	hy := 0.5 * h
	outer := &Surface{Kind: SurfaceCylinder, Axis: Vec3{Y: 1}, Ref: Vec3{X: 1}, Radius: outerR}
	inner := &Surface{Kind: SurfaceCylinder, Axis: Vec3{Y: 1}, Ref: Vec3{X: 1}, Radius: innerR}
	outBot := make([]int, segs)
	outTop := make([]int, segs)
	inBot := make([]int, segs)
	inTop := make([]int, segs)

	for i := range segs {
		th := 2 * math.Pi * float64(i) / float64(segs)
		c, s := math.Cos(th), math.Sin(th)
		outBot[i] = m.AddVert(Vec3{outerR * c, -hy, -outerR * s})
		outTop[i] = m.AddVert(Vec3{outerR * c, +hy, -outerR * s})
		inBot[i] = m.AddVert(Vec3{innerR * c, -hy, -innerR * s})
		inTop[i] = m.AddVert(Vec3{innerR * c, +hy, -innerR * s})
	}

	for i := range segs {
		ni := (i + 1) % segs
		// Outer wall (outward normal).
		fi := m.AddFace([]int{outBot[i], outBot[ni], outTop[ni], outTop[i]}, "outer", true)
		m.Faces[fi].Surface = outer
		// Inner wall (inward normal toward axis).
		fi = m.AddFace([]int{inBot[ni], inBot[i], inTop[i], inTop[ni]}, "inner", true)
		m.Faces[fi].Surface = inner
		// Top annular rim (+Y normal).
		m.AddFace([]int{outTop[i], outTop[ni], inTop[ni], inTop[i]}, "top", false)
		// Bottom annular rim (-Y normal).
		m.AddFace([]int{inBot[i], inBot[ni], outBot[ni], outBot[i]}, "bottom", false)
	}

	m.MarkSharpLoop(outBot, 1.0)
	m.MarkSharpLoop(outTop, 1.0)
	m.MarkSharpLoop(inBot, 1.0)
	m.MarkSharpLoop(inTop, 1.0)
	return m, nil
}
