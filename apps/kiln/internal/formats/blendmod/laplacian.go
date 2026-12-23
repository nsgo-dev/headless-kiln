package blendmod

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Laplacian Smooth flags.
const (
	laplacianX         = 2
	laplacianY         = 4
	laplacianZ         = 8
	laplacianVolume    = 16
	laplacianNormalize = 32
	laplacianInvert    = 64
)

// LaplacianSmooth is the Laplacian Smooth modifier, implicit smoothing in the manner of Desbrun et al.'s implicit fairing, as Blender's evaluated meshes show it. From the positions it is given it builds one linear system and solves it once per repeat, each solve's result the next one's input. A vertex inside the mesh stays where (1 + λ)·x - λ·Σ w_j x_j / Σ w_j is its previous position, the weights the cotangents of the angles opposite its edges in every face corner's triangle, the corner and its two neighbours, so a quad counts both its diagonals; without normalising λ is divided by four times the area of those triangles around the vertex. A vertex on the boundary (of an edge on one face) is held to its boundary neighbours the same way, with twice the border factor and weights one over the edges' lengths. The vertex group weight scales both factors; disabled axes keep their coordinates, and preserving volume then scales the enabled ones about the mean of the positions until the mesh's volume measured from it is as before.
func LaplacianSmooth(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	axes := [3]bool{flag&laplacianX != 0, flag&laplacianY != 0, flag&laplacianZ != 0}
	repeat := int(v.Int("repeat"))
	if axes == [3]bool{} || repeat <= 0 {
		return m, nil
	}
	ls := laplacianSmooth{
		lambda:    v.Float("lambda"),
		border:    v.Float("lambda_border"),
		normalize: flag&laplacianNormalize != 0,
		weights:   groupWeights(o, m, v.String("defgrp_name"), flag&laplacianInvert != 0),
		m:         m,
	}
	return movedBy(m, func(ps [][3]float32) func(int, [3]float64) [3]float64 {
		in := make([][3]float64, len(ps))
		for i, p := range ps {
			in[i] = f64(p)
		}
		sys := ls.system(in)
		out := slices.Clone(in)
		b := make([]float64, len(in))
		for k := range 3 {
			if !axes[k] {
				continue
			}
			for i := range b {
				b[i] = in[i][k]
			}
			for range repeat {
				b = sys.solve(b)
			}
			for i := range b {
				out[i][k] = b[i]
			}
		}
		if flag&laplacianVolume != 0 {
			var c [3]float64
			for _, p := range in {
				c = add(c, p)
			}
			for k := range 3 {
				c[k] /= float64(max(1, len(in)))
			}
			if r := faceVolume(m, in, c) / faceVolume(m, out, c); r > 0 && !math.IsInf(r, 0) {
				s := math.Cbrt(r)
				for i := range out {
					for k := range 3 {
						if axes[k] {
							out[i][k] = c[k] + s*(out[i][k]-c[k])
						}
					}
				}
			}
		}
		return func(i int, _ [3]float64) [3]float64 { return out[i] }
	}), nil
}

type laplacianSmooth struct {
	lambda, border float64
	normalize      bool
	weights        []float64
	m              *blend.Mesh
}

// system builds the modifier's linear system at the positions ps.
func (ls *laplacianSmooth) system(ps [][3]float64) *sparseSystem {
	m := ls.m
	n := len(ps)
	cot := map[[2]int32]float64{}
	faceCount := map[[2]int32]int{}
	area := make([]float64, n)
	for f := 0; f+1 < len(m.FaceOffsets); f++ {
		corners := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		k := len(corners)
		for i, c := range corners {
			next := corners[(i+1)%k]
			faceCount[[2]int32{min(c, next), max(c, next)}]++
			ear := [3]int32{corners[(i+k-1)%k], c, next}
			a := sqrt3(cross(sub(ps[ear[1]], ps[ear[0]]), sub(ps[ear[2]], ps[ear[0]]))) / 2
			if a == 0 {
				continue
			}
			for j, x := range ear {
				p, q := ear[(j+1)%3], ear[(j+2)%3]
				u, w := sub(ps[p], ps[x]), sub(ps[q], ps[x])
				cot[[2]int32{min(p, q), max(p, q)}] += dot(u, w) / (2 * a)
				area[x] += a
			}
		}
	}
	boundary := make([]bool, n)
	for e, c := range faceCount {
		if c == 1 {
			boundary[e[0]], boundary[e[1]] = true, true
		}
	}
	sys := &sparseSystem{diag: make([]float64, n), rows: make([][]sparseEntry, n)}
	for i := range sys.diag {
		sys.diag[i] = 1
	}
	interior := make([][]sparseEntry, n)
	for e, w := range cot {
		interior[e[0]] = append(interior[e[0]], sparseEntry{e[1], w})
		interior[e[1]] = append(interior[e[1]], sparseEntry{e[0], w})
	}
	edgeNeighbours := make([][]sparseEntry, n)
	for e := range faceCount {
		if boundary[e[0]] && boundary[e[1]] {
			if l := dist(ps[e[0]], ps[e[1]]); l > 0 {
				edgeNeighbours[e[0]] = append(edgeNeighbours[e[0]], sparseEntry{e[1], 1 / l})
				edgeNeighbours[e[1]] = append(edgeNeighbours[e[1]], sparseEntry{e[0], 1 / l})
			}
		}
	}
	for i := range n {
		g := weightAt(ls.weights, i)
		nb, factor := interior[i], g*ls.lambda
		if boundary[i] {
			nb, factor = edgeNeighbours[i], 2*g*ls.border
		} else if !ls.normalize {
			if area[i] == 0 {
				continue
			}
			factor /= 4 * area[i]
		}
		slices.SortFunc(nb, func(a, b sparseEntry) int { return int(a.col - b.col) })
		total := 0.0
		for _, e := range nb {
			total += e.w
		}
		if total == 0 || factor == 0 {
			continue
		}
		sys.diag[i] += factor
		for _, e := range nb {
			sys.rows[i] = append(sys.rows[i], sparseEntry{e.col, -factor * e.w / total})
		}
	}
	return sys
}

// faceVolume is the signed volume of the cones from c to m's faces, each face a fan of triangles from its first corner.
func faceVolume(m *blend.Mesh, ps [][3]float64, c [3]float64) float64 {
	vol := 0.0
	for f := 0; f+1 < len(m.FaceOffsets); f++ {
		corners := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		p0 := sub(ps[corners[0]], c)
		for i := 1; i+1 < len(corners); i++ {
			vol += dot(p0, cross(sub(ps[corners[i]], c), sub(ps[corners[i+1]], c)))
		}
	}
	return vol / 6
}

type sparseEntry struct {
	col int32
	w   float64
}

// sparseSystem is a square matrix stored as its diagonal and each row's other entries.
type sparseSystem struct {
	diag []float64
	rows [][]sparseEntry
}

func (s *sparseSystem) mul(x, y []float64) {
	for i, d := range s.diag {
		v := d * x[i]
		for _, e := range s.rows[i] {
			v += e.w * x[e.col]
		}
		y[i] = v
	}
}

// solve returns x with s·x = b by Jacobi-preconditioned BiCGSTAB from x = b, to a relative residual of 1e-13.
func (s *sparseSystem) solve(b []float64) []float64 {
	n := len(b)
	x := slices.Clone(b)
	r, r0, p, v, ph, sv, sh, t := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	s.mul(x, r)
	for i := range r {
		r[i] = b[i] - r[i]
	}
	copy(r0, r)
	norm := func(a []float64) float64 { return math.Sqrt(dotN(a, a)) }
	limit := 1e-13 * max(norm(b), 1e-300)
	if norm(r) <= limit {
		return x
	}
	rho, alpha, omega := 1.0, 1.0, 1.0
	for range 10*n + 100 {
		rho1 := dotN(r0, r)
		if rho1 == 0 {
			break
		}
		beta := rho1 / rho * alpha / omega
		rho = rho1
		for i := range p {
			p[i] = r[i] + beta*(p[i]-omega*v[i])
			ph[i] = p[i] / s.diag[i]
		}
		s.mul(ph, v)
		alpha = rho / dotN(r0, v)
		for i := range sv {
			sv[i] = r[i] - alpha*v[i]
		}
		if norm(sv) <= limit {
			for i := range x {
				x[i] += alpha * ph[i]
			}
			return x
		}
		for i := range sh {
			sh[i] = sv[i] / s.diag[i]
		}
		s.mul(sh, t)
		omega = dotN(t, sv) / dotN(t, t)
		for i := range x {
			x[i] += alpha*ph[i] + omega*sh[i]
			r[i] = sv[i] - omega*t[i]
		}
		if norm(r) <= limit || omega == 0 {
			break
		}
	}
	return x
}

func dotN(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
