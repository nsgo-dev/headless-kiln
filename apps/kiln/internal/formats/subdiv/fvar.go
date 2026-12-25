package subdiv

import "slices"

// fvarLevels builds the levels face-varying data subdivides on and the data at its base vertices. The base level has a vertex per region of corners around a mesh vertex holding equal values (and, for data of two components, a UV map, in faces wound the same way round in it, one without area counting as wound positively), its edges are infinitely sharp where the regions' values differ across them and as sharp as the mesh's elsewhere, and its vertices are sharpened by mode as OpenSubdiv's FVarLevel tags them; the levels below follow the mesh's faces exactly.
func (s *Surface) fvarLevels(in []float64, dim int, mode FVarMode) ([]*level, []float64) {
	mesh := s.levels[0]
	l := &level{fo: mesh.fo, fv: make([]int32, len(mesh.fv))}
	owner := []int32{}
	var data []float64
	values := make([][]int32, mesh.nv)
	// Blender gives the corners of a UV map's faces wound negatively in UV space values of their own; a face without UV area, such as those Solidify makes along its rim, joins the positive ones.
	wound := make([]bool, len(mesh.fv))
	var valueWound []bool
	if dim == 2 {
		for f := range mesh.numFaces() {
			first, last := int(mesh.fo[f]), int(mesh.fo[f+1])
			area := 0.0
			for c := first; c < last; c++ {
				d := c + 1
				if d == last {
					d = first
				}
				area += in[2*c]*in[2*d+1] - in[2*d]*in[2*c+1]
			}
			for c := first; c < last; c++ {
				wound[c] = area >= 0
			}
		}
	}
	for c, v := range mesh.fv {
		val := in[c*dim : (c+1)*dim]
		i := slices.IndexFunc(values[v], func(u int32) bool {
			return valueWound[u] == wound[c] && slices.Equal(data[int(u)*dim:int(u+1)*dim], val)
		})
		if i < 0 {
			values[v] = append(values[v], int32(len(owner)))
			owner = append(owner, v)
			data = append(data, val...)
			valueWound = append(valueWound, wound[c])
			i = len(values[v]) - 1
		}
		l.fv[c] = values[v][i]
	}
	l.nv = len(owner)
	index := map[[2]int32]int32{}
	l.fe = make([]int32, len(l.fv))
	meshEdge := []int32{}
	for f := range l.numFaces() {
		first, n := l.fo[f], l.fo[f+1]-l.fo[f]
		for k := range n {
			a, b := l.fv[first+k], l.fv[first+(k+1)%n]
			key := [2]int32{min(a, b), max(a, b)}
			e, ok := index[key]
			if !ok {
				e = int32(len(l.ev))
				index[key] = e
				l.ev = append(l.ev, [2]int32{a, b})
				meshEdge = append(meshEdge, mesh.fe[first+k])
			}
			l.fe[first+k] = e
		}
	}
	l.adjacency()
	l.es = make([]float64, len(l.ev))
	for e := range l.ev {
		l.es[e] = mesh.es[meshEdge[e]]
		if len(l.edgeFaces(e)) != 2 {
			l.es[e] = Infinite
		}
	}
	l.vs = make([]float64, l.nv)
	for u, v := range owner {
		l.vs[u] = mesh.vs[v]
	}
	if mode != FVarLinear {
		s.sharpenValues(l, values, mode)
	}
	l.edgeBase = make([]int32, len(l.ev))
	l.edgeK = make([][2]int32, len(l.ev))
	levels := []*level{l}
	for len(levels) < len(s.levels) {
		levels = append(levels, levels[len(levels)-1].child())
	}
	return levels, data
}

// sharpenValues makes infinitely sharp the face-varying values OpenSubdiv's options keep in place: those of a vertex whose values or boundary make it differ from the mesh, when the boundaries are linear, a junction of three or more values (or of two when one region has an infinitely sharp edge inside it or, keeping concave corners, a single face), a region of a single face but when smoothing everything, a region with an infinitely sharp edge inside it, and every value of a non-manifold vertex, one with more than two boundary edges or with an edge of no faces or of more than two.
func (s *Surface) sharpenValues(l *level, values [][]int32, mode FVarMode) {
	mesh := s.levels[0]
	junctions := mode == FVarCornersJunctions || mode == FVarCornersJunctionsConcave
	// innerSharp tells whether value u has an infinitely sharp edge inside its region, one with faces on both sides.
	innerSharp := func(u int32) bool {
		for _, e := range l.vertEdges(int(u)) {
			if l.es[e] >= Infinite && len(l.edgeFaces(int(e))) == 2 {
				return true
			}
		}
		return false
	}
	for v, vals := range values {
		if len(vals) == 0 {
			continue
		}
		faces := mesh.vertFaces(v)
		boundary, nonManifold, open := false, false, 0
		for _, e := range mesh.vertEdges(v) {
			switch n := len(mesh.edgeFaces(int(e))); {
			case n == 1:
				open++
				boundary = true
			case n != 2:
				boundary, nonManifold = true, true
			}
		}
		nonManifold = nonManifold || open > 2
		seam := len(vals) > 1
		for _, u := range vals {
			for _, e := range l.vertEdges(int(u)) {
				if len(l.edgeFaces(int(e))) == 1 && !boundary {
					seam = true
				}
			}
		}
		if !seam && !(boundary && (mode == FVarBoundaries || len(faces) == 1 && !s.opts.SharpCorners && mode != FVarSmooth)) {
			continue
		}
		all := mode == FVarBoundaries || mesh.vs[v] >= Infinite || junctions && len(vals) > 2 || nonManifold
		if junctions && len(vals) == 2 {
			for _, u := range vals {
				all = all || innerSharp(u) || mode == FVarCornersJunctionsConcave && len(l.vertFaces(int(u))) == 1
			}
		}
		// A seam ending inside the mesh leaves one value whose region wraps around to meet itself; OpenSubdiv treats it as sharp.
		if len(vals) == 1 && !boundary {
			all = true
		}
		for _, u := range vals {
			if all || innerSharp(u) || len(l.vertFaces(int(u))) == 1 && mode != FVarSmooth {
				l.vs[u] = Infinite
			}
		}
	}
}
