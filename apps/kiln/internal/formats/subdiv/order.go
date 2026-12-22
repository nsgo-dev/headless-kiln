package subdiv

// layout orders the surface as Blender does at s.opts.Levels and maps the vertices and faces of level depth onto it.
//
// Blender lists the mesh's vertices first, then the points inside each edge, from the edge's first vertex, then each face's inner points: a quad's grid row by row from its first corner, along its first edge then toward its last corner, and any other face's centre followed by, for each corner, the grid of the quad between the corner, its edge points and the centre, laid out the same way along the corner's edge and toward the previous corner. Edges follow: each mesh edge's pieces in order, then each face's inner edges, and last the faces: a quad's inner cells row by row then its outer ring from its first corner, and any other face's cells ring by ring from the inside out.
func (s *Surface) layout(base *level, depth int) {
	N := s.opts.Levels
	R := int32(1) << N
	r := R / 2
	nv, ne, nf := int32(base.nv), int32(len(base.ev)), base.numFaces()
	faceStart := make([]int32, nf+1)
	faceStart[0] = nv + ne*(R-1)
	for f := range nf {
		n := base.fo[f+1] - base.fo[f]
		size := (R - 1) * (R - 1)
		if n != 4 {
			size = 1 + n*(r-1)*r
		}
		faceStart[f+1] = faceStart[f] + size
	}
	s.NumVerts = int(faceStart[nf])
	// point is the vertex k steps along edge e from its end a.
	point := func(e, a, k int32) int32 {
		switch {
		case k == 0:
			return a
		case k == R:
			return base.other(e, int(a))
		}
		if base.ev[e][0] != a {
			k = R - k
		}
		return nv + e*(R-1) + k - 1
	}
	corners := func(f int) ([]int32, []int32) {
		first, last := base.fo[f], base.fo[f+1]
		return base.fv[first:last], base.fe[first:last]
	}
	quad := func(f int, i, j int32) int32 {
		w, e := corners(f)
		switch {
		case j == 0:
			return point(e[0], w[0], i)
		case i == R:
			return point(e[1], w[1], j)
		case j == R:
			return point(e[2], w[3], i)
		case i == 0:
			return point(e[3], w[0], j)
		}
		return faceStart[f] + (j-1)*(R-1) + i - 1
	}
	var gon func(f int, c, i, j int32) int32
	gon = func(f int, c, i, j int32) int32 {
		w, e := corners(f)
		n := int32(len(w))
		switch {
		case i == r && j == r:
			return faceStart[f]
		case j == 0:
			return point(e[c], w[c], i)
		case i == 0:
			return point(e[(c+n-1)%n], w[c], j)
		case j == r:
			return gon(f, (c+n-1)%n, r, i)
		}
		return faceStart[f] + 1 + c*(r-1)*r + (j-1)*r + i - 1
	}
	// A corner's grid runs from the face's centre, x toward the middle of the corner's edge and y toward the middle of the previous corner's edge, to the corner at r, r.
	s.gridVert = func(f int, k, x, y int32) int32 {
		w, _ := corners(f)
		n := int32(len(w))
		if n != 4 {
			return gon(f, k, r-y, r-x)
		}
		c := [4][2]int32{{0, 0}, {R, 0}, {R, R}, {0, R}}
		at := func(i int32) [2]int32 { return c[(i%4+4)%4] }
		next, prev, here := at(k+1), at(k-1), at(k)
		// The centre plus x/r of the way to the middle of the corner's edge and y/r of the way to the middle of the previous edge, both measured from the centre.
		i := r + x*((here[0]+next[0])/2-r)/r + y*((here[0]+prev[0])/2-r)/r
		j := r + x*((here[1]+next[1])/2-r)/r + y*((here[1]+prev[1])/2-r)/r
		return quad(f, i, j)
	}
	for e, p := range base.ev {
		for k := range R {
			s.Edges = append(s.Edges, [2]int32{point(int32(e), p[0], k), point(int32(e), p[0], k+1)})
			s.EdgeSource = append(s.EdgeSource, int32(e))
		}
	}
	cellStart := make([]int32, nf+1)
	var cellFace []int32
	addFace := func(f int, cell int32, vs [4]int32) {
		cellFace[cellStart[f]+cell] = int32(len(s.FaceSource))
		s.FaceSource = append(s.FaceSource, int32(f))
		s.CornerVerts = append(s.CornerVerts, vs[:]...)
		s.FaceOffsets = append(s.FaceOffsets, int32(len(s.CornerVerts)))
	}
	for f := range nf {
		n := base.fo[f+1] - base.fo[f]
		cells := R * R
		if n != 4 {
			cells = n * r * r
		}
		cellStart[f+1] = cellStart[f] + cells
	}
	cellFace = make([]int32, cellStart[nf])
	s.FaceOffsets = []int32{0}
	var inner [][2]int32
	for f := range nf {
		w, _ := corners(f)
		n := int32(len(w))
		inner = inner[:0]
		if n == 4 {
			P := func(i, j int32) int32 { return quad(f, i, j) }
			cell := func(i, j int32) { addFace(f, j*R+i, [4]int32{P(i, j), P(i+1, j), P(i+1, j+1), P(i, j+1)}) }
			for j := int32(1); j < R-1; j++ {
				for i := int32(1); i < R-1; i++ {
					cell(i, j)
				}
			}
			for i := range R {
				cell(i, 0)
			}
			for j := int32(1); j < R; j++ {
				cell(R-1, j)
			}
			for i := R - 2; i >= 0; i-- {
				cell(i, R-1)
			}
			for j := R - 2; j > 0; j-- {
				cell(0, j)
			}
			for j := int32(1); j < R; j++ {
				for i := int32(1); i < R-1; i++ {
					inner = append(inner, [2]int32{P(i, j), P(i+1, j)})
				}
				if j < R-1 {
					for i := int32(1); i < R; i++ {
						inner = append(inner, [2]int32{P(i, j), P(i, j+1)})
					}
				}
			}
			for i := int32(1); i < R; i++ {
				inner = append(inner, [2]int32{P(i, 0), P(i, 1)})
			}
			for j := int32(1); j < R; j++ {
				inner = append(inner, [2]int32{P(R, j), P(R-1, j)})
			}
			for i := R - 1; i > 0; i-- {
				inner = append(inner, [2]int32{P(i, R), P(i, R-1)})
			}
			for j := R - 1; j > 0; j-- {
				inner = append(inner, [2]int32{P(0, j), P(1, j)})
			}
		} else {
			P := func(c, i, j int32) int32 { return gon(f, c, i, j) }
			cell := func(c, i, j int32) {
				addFace(f, c*r*r+j*r+i, [4]int32{P(c, i, j), P(c, i+1, j), P(c, i+1, j+1), P(c, i, j+1)})
			}
			if r == 1 {
				for c := range n {
					cell(c, 0, 0)
				}
			} else {
				for c := range n {
					for j := int32(1); j < r-1; j++ {
						for i := int32(1); i < r; i++ {
							cell(c, i, j)
						}
					}
				}
				for c := range n {
					for i := int32(1); i < r-1; i++ {
						cell((c+1)%n, i, r-1)
					}
				}
				for c := range n {
					cell(c, r-1, r-1)
				}
				for c := range n {
					for i := range r {
						cell(c, i, 0)
					}
					for j := int32(1); j < r; j++ {
						cell(c, 0, j)
					}
				}
			}
			for c := range n {
				for j := int32(1); j < r; j++ {
					for i := int32(1); i < r; i++ {
						inner = append(inner, [2]int32{P(c, i, j), P(c, i+1, j)})
					}
					if j < r-1 {
						for i := int32(1); i <= r; i++ {
							inner = append(inner, [2]int32{P(c, i, j), P(c, i, j+1)})
						}
					}
				}
			}
			for c := range n {
				for i := int32(1); i < r; i++ {
					inner = append(inner, [2]int32{P((c+1)%n, i, r), P((c+1)%n, i, r-1)})
				}
			}
			if r > 1 {
				for c := range n {
					inner = append(inner, [2]int32{faceStart[f], P(c, r, r-1)})
				}
			}
			for c := range n {
				for k := int32(1); k <= r; k++ {
					inner = append(inner, [2]int32{P(c, k, 0), P(c, k, 1)})
				}
				for k := int32(1); k < r; k++ {
					inner = append(inner, [2]int32{P(c, 0, k), P(c, 1, k)})
				}
			}
		}
		for _, e := range inner {
			s.Edges = append(s.Edges, e)
			s.EdgeSource = append(s.EdgeSource, -1)
		}
	}

	// Map the last level onto this order: base vertices keep their indices, points on edges go by their place along the base edge, and points inside faces by their coordinates in the base quad or sub-face.
	last := s.levels[depth]
	step := int32(1) << (depth - N)
	s.vertOut = make([]int32, last.nv)
	for v := range s.vertOut {
		s.vertOut[v] = -1
		if v < base.nv {
			s.vertOut[v] = int32(v)
		}
	}
	for e, b := range last.edgeBase {
		if b < 0 {
			continue
		}
		for end, k := range last.edgeK[e] {
			if k%step == 0 && k/step > 0 && k/step < R {
				s.vertOut[last.ev[e][end]] = nv + b*(R-1) + k/step - 1
			}
		}
	}
	s.cornerOut = make([][2]int32, len(s.CornerVerts))
	for f := range last.numFaces() {
		bf, bc, uv := int(last.faceBase[f]), last.faceCorner[f], last.faceUV[f]
		lo := uv[0]
		for _, p := range uv[1:] {
			lo = [2]int32{min(lo[0], p[0]), min(lo[1], p[1])}
		}
		ci, cj := lo[0]/step, lo[1]/step
		cell := cellStart[bf] + cj*R + ci
		if bc >= 0 {
			cell = cellStart[bf] + bc*r*r + cj*r + ci
		}
		out := cellFace[cell]
		for k, p := range uv {
			if p[0]%step != 0 || p[1]%step != 0 {
				continue
			}
			i, j := p[0]/step, p[1]/step
			vert := last.fv[last.fo[f]+int32(k)]
			if bc < 0 {
				s.vertOut[vert] = quad(bf, i, j)
			} else {
				s.vertOut[vert] = gon(bf, bc, i, j)
			}
			oc := [2][2]int32{{0, 3}, {1, 2}}[i-ci][j-cj]
			s.cornerOut[s.FaceOffsets[out]+oc] = [2]int32{int32(f), int32(k)}
		}
	}
}
