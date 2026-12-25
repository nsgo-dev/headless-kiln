package gngeom

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// meshUVSphere makes a sphere of Segments around and Rings from pole to pole: the top pole, the rings from top to bottom and the bottom pole, mapped with the rings across the UV map and the poles at its top and bottom edges.
func meshUVSphere(x *gn.Exec) error {
	n, err := ints(x, "Segments", "Rings")
	if err != nil {
		return err
	}
	r, err := floats(x, "Radius")
	if err != nil {
		return err
	}
	segs, rings, radius := n[0], n[1], r[0]
	if segs < 3 || rings < 2 {
		x.Set("Mesh", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	if err := blend.CheckSize("points", segs, rings); err != nil {
		return err
	}
	b := &meshBuilder{}
	top := b.vert(vec(0, 0, radius))
	rs := make([][]int32, rings-1)
	for k := range rs {
		phi := math.Pi * float64(k+1) / float64(rings)
		z, rho := radius*math.Cos(phi), radius*math.Sin(phi)
		for j := range segs {
			a := 2 * math.Pi * float64(j+1) / float64(segs)
			rs[k] = append(rs[k], b.vert(vec(rho*math.Cos(a), rho*math.Sin(a), z)))
		}
	}
	bottom := b.vert(vec(0, 0, -radius))
	for _, v := range rs[0] {
		b.edge(top, v)
	}
	for k, rg := range rs {
		for j, v := range rg {
			b.edge(v, rg[(j+1)%segs])
		}
		if k+1 < len(rs) {
			for j, v := range rg {
				b.edge(v, rs[k+1][j])
			}
		}
	}
	for _, v := range rs[len(rs)-1] {
		b.edge(bottom, v)
	}
	uv := func(j, k int) gn.Vec3 { return vec(float64(j)/float64(segs), float64(k)/float64(rings), 0) }
	pole := func(j int, v float64) gn.Vec3 { return vec((float64(j)+0.5)/float64(segs), v, 0) }
	for j := range segs {
		b.face([]int32{top, rs[0][j], rs[0][(j+1)%segs]}, pole(j, 0), uv(j, 1), uv(j+1, 1))
	}
	for k := range len(rs) - 1 {
		for j := range segs {
			jn := (j + 1) % segs
			b.face([]int32{rs[k][j], rs[k+1][j], rs[k+1][jn], rs[k][jn]}, uv(j, k+1), uv(j, k+2), uv(j+1, k+2), uv(j+1, k+1))
		}
	}
	last := rs[len(rs)-1]
	for j := range segs {
		b.face([]int32{bottom, last[(j+1)%segs], last[j]}, pole(j, 1), uv(j+1, rings-1), uv(j, rings-1))
	}
	output(x, b.mesh(true), b.uvArray(), nil)
	return nil
}

// icoFaces are the faces of the icosahedron Ico Sphere starts from: the bottom pole is vertex 0, the lower ring 1 to 5, the upper ring 6 to 10 and the top pole 11.
var icoFaces = [20][3]int32{
	{0, 1, 2}, {1, 0, 5}, {0, 2, 3}, {0, 3, 4}, {0, 4, 5}, {1, 5, 10}, {2, 1, 6}, {3, 2, 7}, {4, 3, 8}, {5, 4, 9},
	{1, 10, 6}, {2, 6, 7}, {3, 7, 8}, {4, 8, 9}, {5, 9, 10}, {6, 10, 11}, {7, 6, 11}, {8, 7, 11}, {9, 8, 11}, {10, 9, 11},
}

// icoUVs place each corner of icoFaces on the UV map, in units of 1/11 across and √3/11 up: a strip of equilateral triangles.
var icoUVs = [20][3][2]int{
	{{2, 0}, {3, 1}, {1, 1}}, {{3, 1}, {4, 0}, {5, 1}}, {{10, 0}, {11, 1}, {9, 1}}, {{8, 0}, {9, 1}, {7, 1}}, {{6, 0}, {7, 1}, {5, 1}},
	{{3, 1}, {5, 1}, {4, 2}}, {{1, 1}, {3, 1}, {2, 2}}, {{9, 1}, {11, 1}, {10, 2}}, {{7, 1}, {9, 1}, {8, 2}}, {{5, 1}, {7, 1}, {6, 2}},
	{{3, 1}, {4, 2}, {2, 2}}, {{1, 1}, {2, 2}, {0, 2}}, {{9, 1}, {10, 2}, {8, 2}}, {{7, 1}, {8, 2}, {6, 2}}, {{5, 1}, {6, 2}, {4, 2}},
	{{2, 2}, {4, 2}, {3, 3}}, {{0, 2}, {2, 2}, {1, 3}}, {{8, 2}, {10, 2}, {9, 3}}, {{6, 2}, {8, 2}, {7, 3}}, {{4, 2}, {6, 2}, {5, 3}},
}

// icoBase are the icosahedron's corners as Blender places them, a little off the unit sphere: Subdivisions 1 keeps them so, more pushes them out onto it.
var icoBase = [12][3]float64{
	{0, 0, -1},
	{0.7236, -0.52572, -0.447215}, {-0.276385, -0.85064, -0.447215}, {-0.894425, 0, -0.447215}, {-0.276385, 0.85064, -0.447215}, {0.7236, 0.52572, -0.447215},
	{0.276385, -0.85064, 0.447215}, {-0.7236, -0.52572, 0.447215}, {-0.7236, 0.52572, 0.447215}, {0.276385, 0.85064, 0.447215}, {0.894425, 0, 0.447215},
	{0, 0, 1},
}

// meshIcoSphere makes an icosahedron of Radius whose edges are each cut into 2^(Subdivisions-1) equal parts and whose faces are each filled with the triangles between the cuts, every point pushed out to the sphere.
func meshIcoSphere(x *gn.Exec) error {
	n, err := ints(x, "Subdivisions")
	if err != nil {
		return err
	}
	r, err := floats(x, "Radius")
	if err != nil {
		return err
	}
	level := min(max(n[0], 1), 10)
	if err := blend.CheckSize("faces", 20, 1<<(2*(level-1))); err != nil {
		return err
	}
	b := &meshBuilder{}
	icoSphere(b, 1<<(level-1)-1, r[0])
	output(x, b.mesh(true), b.uvArray(), nil)
	return nil
}

func lerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

func onSphere(p [3]float64, r float64) gn.Vec3 {
	l := math.Sqrt(p[0]*p[0] + p[1]*p[1] + p[2]*p[2])
	return vec(p[0]/l*r, p[1]/l*r, p[2]/l*r)
}

// icoSphere adds to b the icosahedron with each edge cut n times, in Blender's order: the corners; the cuts of each edge from its first vertex; and the points inside each face, the faces in reverse, row by row from the face's third corner and along each row from its side toward the first. The edges are each base edge's last part and then its other parts, then the faces' inner edges, the faces in reverse; the triangles are the one at each face's first corner, then the rest of each face, again in reverse.
func icoSphere(b *meshBuilder, n int, radius float64) {
	if n == 0 {
		for _, p := range icoBase {
			b.vert(vec(p[0]*radius, p[1]*radius, p[2]*radius))
		}
	} else {
		for _, p := range icoBase {
			b.vert(onSphere(p, radius))
		}
	}
	var edges [][2]int32
	slot := map[[2]int32]int{}
	seen := map[[2]int32]bool{}
	for _, f := range icoFaces {
		for c := range 3 {
			p, v := f[(c+2)%3], f[c]
			k := [2]int32{min(p, v), max(p, v)}
			if !seen[k] {
				seen[k] = true
				slot[k] = len(edges)
				edges = append(edges, [2]int32{p, v})
			}
		}
	}
	parts := float64(n + 1)
	for _, e := range edges {
		for s := 1; s <= n; s++ {
			b.vert(onSphere(lerp3(icoBase[e[0]], icoBase[e[1]], float64(s)/parts), radius))
		}
	}
	// along returns the point s parts along the base edge from u to v.
	along := func(u, v int32, s int) int32 {
		switch s {
		case 0:
			return u
		case n + 1:
			return v
		}
		i := slot[[2]int32{min(u, v), max(u, v)}]
		if edges[i][0] != u {
			s = n + 1 - s
		}
		return int32(12 + i*n + s - 1)
	}
	// rows[f][k] is row k of face f from its third corner: k+1 points from the side toward its first corner to the side toward its second.
	rows := make([][][]int32, len(icoFaces))
	for fi := len(icoFaces) - 1; fi >= 0; fi-- {
		f := icoFaces[fi]
		rows[fi] = make([][]int32, n+2)
		for k := range n + 2 {
			row := make([]int32, k+1)
			row[0], row[k] = along(f[2], f[0], k), along(f[2], f[1], k)
			if k == n+1 {
				for j := range row {
					row[j] = along(f[0], f[1], j)
				}
			}
			if k <= n {
				p, q := b.pos[row[0]], b.pos[row[k]]
				for j := 1; j < k; j++ {
					row[j] = b.vert(onSphere(lerp3([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}, float64(j)/float64(k)), radius))
				}
			}
			rows[fi][k] = row
		}
	}
	for _, e := range edges {
		b.edge(along(e[0], e[1], n), e[1])
	}
	for _, e := range edges {
		for s := range n {
			b.edge(along(e[0], e[1], s), along(e[0], e[1], s+1))
		}
	}
	for fi := len(icoFaces) - 1; fi >= 0; fi-- {
		r := rows[fi]
		for k := 1; k <= n; k++ {
			b.edge(r[k][k-1], r[k][k])
			for j := range k - 1 {
				b.edge(r[k][j], r[k][j+1])
			}
		}
		for k := 1; k <= n; k++ {
			for j := range k {
				b.edge(r[k][j], r[k+1][j+1])
				b.edge(r[k][j+1], r[k+1][j+1])
			}
		}
	}
	h := math.Sqrt(3) / 11
	// uv maps the point j along row k of face fi.
	uv := func(fi, k, j int) gn.Vec3 {
		t := icoUVs[fi]
		a, c, d := [2]float64{float64(t[0][0]) / 11, float64(t[0][1]) * h}, [2]float64{float64(t[1][0]) / 11, float64(t[1][1]) * h}, [2]float64{float64(t[2][0]) / 11, float64(t[2][1]) * h}
		ta, tb := float64(k-j)/parts, float64(j)/parts
		return vec(d[0]+(a[0]-d[0])*ta+(c[0]-d[0])*tb, d[1]+(a[1]-d[1])*ta+(c[1]-d[1])*tb, 0)
	}
	tri := func(fi int, c ...[2]int) {
		r := rows[fi]
		b.face([]int32{r[c[0][0]][c[0][1]], r[c[1][0]][c[1][1]], r[c[2][0]][c[2][1]]}, uv(fi, c[0][0], c[0][1]), uv(fi, c[1][0], c[1][1]), uv(fi, c[2][0], c[2][1]))
	}
	for fi := range icoFaces {
		tri(fi, [2]int{n + 1, 0}, [2]int{n + 1, 1}, [2]int{n, 0})
	}
	for fi := len(icoFaces) - 1; fi >= 0 && n > 0; fi-- {
		tri(fi, [2]int{1, 0}, [2]int{1, 1}, [2]int{0, 0})
		for k := 2; k <= n; k++ {
			tri(fi, [2]int{k, 0}, [2]int{k, 1}, [2]int{k - 1, 0})
		}
		for k := 1; k <= n; k++ {
			for j := range k {
				tri(fi, [2]int{k, j}, [2]int{k + 1, j + 1}, [2]int{k, j + 1})
				tri(fi, [2]int{k + 1, j + 1}, [2]int{k + 1, j + 2}, [2]int{k, j + 1})
			}
		}
	}
}
