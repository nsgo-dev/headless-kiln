package spriteextrude

// gpt is a pixel-corner grid point: x and y in pixels from the image's top left, y down, and z 0 on the back face and 1 on the front.
type gpt struct{ x, y, z int }

// gridFace is one flat face of the pixel style: its corners in order around it, the axis its normal runs along (0 x, 1 y, 2 z, in image coordinates), the outward normal in metres before the axis turn, and its texture coordinate at a corner.
type gridFace struct {
	corners []gpt
	axis    int
	normal  [3]float64
	uv      func(p gpt) [2]float64
}

// pixelMesh builds the pixel style: the solid pixels merged into rectangles on the front and back, and a wall along every run of boundary pixel edges facing the same way. Every corner of one face that lies on an edge of another is added to that edge, so the faces meet edge to edge and the mesh is closed, then each face is cut into triangles without new vertices.
func pixelMesh(s *sprite, o Options, mb *meshBuilder, rep *Report) {
	w, h := s.w, s.h
	fw, fh := float64(w), float64(h)
	capUV := func(p gpt) [2]float64 { return [2]float64{float64(p.x) / fw, float64(p.y) / fh} }
	var faces []gridFace

	used := make([]bool, w*h)
	for y := range h {
		for x := range w {
			if used[y*w+x] || !s.solid(x, y) {
				continue
			}
			rw := 1
			for x+rw < w && !used[y*w+x+rw] && s.solid(x+rw, y) {
				rw++
			}
			rh := 1
		grow:
			for y+rh < h {
				for dx := range rw {
					if used[(y+rh)*w+x+dx] || !s.solid(x+dx, y+rh) {
						break grow
					}
				}
				rh++
			}
			for dy := range rh {
				for dx := range rw {
					used[(y+dy)*w+x+dx] = true
				}
			}
			for z, nz := range [2]float64{-1, 1} {
				faces = append(faces, gridFace{
					corners: []gpt{{x, y, z}, {x + rw, y, z}, {x + rw, y + rh, z}, {x, y + rh, z}},
					axis:    2, normal: [3]float64{0, 0, nz}, uv: capUV,
				})
			}
			rep.Rects++
		}
	}

	// Walls along horizontal pixel edges: the solid pixel's row gives the colour, sampled at its centre across the depth.
	for yl := 0; yl <= h; yl++ {
		for x := 0; x < w; {
			above, below := s.solid(x, yl-1), s.solid(x, yl)
			if above == below {
				x++
				continue
			}
			x0 := x
			for x < w && s.solid(x, yl-1) == above && s.solid(x, yl) == below {
				x++
			}
			row, ny := yl-1, -1.0
			if below {
				row, ny = yl, 1
			}
			v := (float64(row) + 0.5) / fh
			faces = append(faces, gridFace{
				corners: []gpt{{x0, yl, 0}, {x, yl, 0}, {x, yl, 1}, {x0, yl, 1}},
				axis:    1, normal: [3]float64{0, ny, 0},
				uv: func(p gpt) [2]float64 { return [2]float64{float64(p.x) / fw, v} },
			})
			rep.Walls++
		}
	}
	// Walls along vertical pixel edges, coloured by the solid pixel's column.
	for xl := 0; xl <= w; xl++ {
		for y := 0; y < h; {
			left, right := s.solid(xl-1, y), s.solid(xl, y)
			if left == right {
				y++
				continue
			}
			y0 := y
			for y < h && s.solid(xl-1, y) == left && s.solid(xl, y) == right {
				y++
			}
			col, nx := xl-1, 1.0
			if right {
				col, nx = xl, -1
			}
			u := (float64(col) + 0.5) / fw
			faces = append(faces, gridFace{
				corners: []gpt{{xl, y0, 0}, {xl, y, 0}, {xl, y, 1}, {xl, y0, 1}},
				axis:    0, normal: [3]float64{nx, 0, 0},
				uv: func(p gpt) [2]float64 { return [2]float64{u, float64(p.y) / fh} },
			})
			rep.Walls++
		}
	}

	corners := map[gpt]bool{}
	for _, f := range faces {
		for _, c := range f.corners {
			corners[c] = true
		}
	}
	half := o.Depth / 2
	for _, f := range faces {
		ring := insertCorners(f.corners, corners)
		pts := make([][2]int64, len(ring))
		for i, p := range ring {
			c := [3]int{p.x, p.y, p.z}
			switch f.axis {
			case 0:
				pts[i] = [2]int64{int64(c[1]), int64(c[2])}
			case 1:
				pts[i] = [2]int64{int64(c[0]), int64(c[2])}
			default:
				pts[i] = [2]int64{int64(c[0]), int64(c[1])}
			}
		}
		if area2(pts) < 0 {
			for i, j := 0, len(ring)-1; i < j; i, j = i+1, j-1 {
				ring[i], ring[j] = ring[j], ring[i]
				pts[i], pts[j] = pts[j], pts[i]
			}
		}
		verts := make([]vertex, len(ring))
		for i, p := range ring {
			verts[i] = vertex{pos: mb.toWorld(float64(p.x), float64(p.y), float64(2*p.z-1)*half), n: f.normal, uv: f.uv(p)}
		}
		mb.face(verts, triangulateConvex(pts), f.normal)
	}
}

// insertCorners walks the axis-aligned loop poly and returns it with every point of corners that lies inside one of its edges added in order along that edge.
func insertCorners(poly []gpt, corners map[gpt]bool) []gpt {
	out := make([]gpt, 0, len(poly))
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		out = append(out, a)
		dx, dy, dz := sign(b.x-a.x), sign(b.y-a.y), sign(b.z-a.z)
		for p := (gpt{a.x + dx, a.y + dy, a.z + dz}); p != b; p = (gpt{p.x + dx, p.y + dy, p.z + dz}) {
			if corners[p] {
				out = append(out, p)
			}
		}
	}
	return out
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

func area2(p [][2]int64) int64 {
	var s int64
	for i, a := range p {
		b := p[(i+1)%len(p)]
		s += a[0]*b[1] - b[0]*a[1]
	}
	return s
}

// triangulateConvex cuts a positively oriented, weakly convex loop (a convex polygon whose edges may hold extra collinear vertices) into len(p)-2 triangles of positive area using only its vertices. It clips strictly convex corners, and when only one vertex is left off the line through all the others it fans from that vertex instead, so no triangle is ever degenerate.
func triangulateConvex(p [][2]int64) [][3]int {
	n := len(p)
	cross := func(a, b, c int) int64 {
		return (p[b][0]-p[a][0])*(p[c][1]-p[b][1]) - (p[b][1]-p[a][1])*(p[c][0]-p[b][0])
	}
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	prev, next, convex := make([]int, n), make([]int, n), make([]bool, n)
	k := 0
	for i := range n {
		prev[i], next[i] = (i+n-1)%n, (i+1)%n
	}
	for i := range n {
		convex[i] = cross(prev[i], i, next[i]) > 0
		k += b2i(convex[i])
	}
	if k == 0 {
		return nil
	}
	tris := make([][3]int, 0, n-2)
	cur := 0
	for left := n; left > 3; left-- {
		for !convex[cur] {
			cur = next[cur]
		}
		a, c := prev[cur], next[cur]
		ca, cc := cross(prev[a], a, c) > 0, cross(a, c, next[c]) > 0
		k2 := k - 1 - b2i(convex[a]) - b2i(convex[c]) + b2i(ca) + b2i(cc)
		if k2 == 0 {
			// Every other vertex lies on one line: fan from this one.
			for j := c; j != a; j = next[j] {
				tris = append(tris, [3]int{cur, j, next[j]})
			}
			return tris
		}
		tris = append(tris, [3]int{a, cur, c})
		next[a], prev[c] = c, a
		convex[cur], convex[a], convex[c] = false, ca, cc
		k = k2
		cur = c
	}
	for !convex[cur] {
		cur = next[cur]
	}
	return append(tris, [3]int{prev[cur], cur, next[cur]})
}
