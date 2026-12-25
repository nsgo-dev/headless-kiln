package blendgen

import (
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Screw modifier flags.
const (
	screwFlip         = 1
	screwCalcOrder    = 2
	screwObjectOffset = 4
	screwSmooth       = 32
	screwStretchU     = 64
	screwStretchV     = 128
	screwMerge        = 256
)

// Screw is Blender's Screw modifier: it sweeps every vertex and edge of the mesh round an axis, the object's own X, Y or Z through its origin or the axis object's, in steps (the viewport count, as Blender evaluates for display, or the render count when evaluated for a render, blend.Modifier.ForRender) for each of its iterations, turning by its angle and rising along the axis by its screw offset (the axis object's distance along the axis with Object Screw) each iteration. The copies of the vertices follow the originals row by row, each edge becomes a strip of faces, and a sweep of a full turn without rise closes on itself rather than repeating the first row. Vertices within the merge distance of the axis, when merging and the sweep does not rise, sit on the axis once rather than in every row, closing the faces at them to triangles.
//
// The original faces are left out: their edges run in their winding and give the faces swept from them their flat shading and material slot, while edges without a face take the modifier's smooth shading. A mesh with UV maps gets U along the sweep (its fraction of a turn, or of the sweep with Stretch U): faces swept from an original face's edge add it to the UV of each vertex's last corner, and the others take V along the axis (the coordinate from the object's origin, or its fraction of the profile's extent with Stretch V).
//
// Calc Order orients each chain of edges without faces so that the faces swept from it face away from the axis on the whole; Blender picks its own orientation, which kiln has not matched, so such faces may wind the other way round than Blender's.
func Screw(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	steps, iters := max(int(v.Int("steps")), 1), max(int(v.Int("iter")), 1)
	if md.ForRender() {
		steps = max(int(v.Int("render_steps")), 1)
	}
	angle, rise := v.Float("angle"), v.Float("screw_ofs")
	ax := int(v.Int("axis"))
	if ax < 0 || ax > 2 {
		ax = 2
	}
	var center, dir vec3
	dir[ax] = 1
	if ob := md.Objects["ob_axis"]; ob != nil {
		inv, ok := o.World.Inverse()
		if !ok {
			return nil, errors.New("the object's transform cannot be inverted")
		}
		rel := inv.Mul(ob.World)
		dir = norm3(vec3{rel[ax*4], rel[ax*4+1], rel[ax*4+2]})
		center = vec3{rel[12], rel[13], rel[14]}
		if dir == (vec3{}) {
			return nil, errors.New("the axis object's axis has no length")
		}
		if flag&screwObjectOffset != 0 {
			rise = dot3(center, dir)
		}
	}
	total := steps * iters
	closed := total >= 3 && math.Abs(math.Abs(angle*float64(iters))-2*math.Pi) < 1e-5 && rise == 0
	rows := total + 1
	if closed {
		rows = total
	}

	n := len(m.Positions)
	if err := blend.CheckGrown("vertices", steps, iters, n); err != nil {
		return nil, err
	}
	axial := func(p vec3) float64 { return dot3(sub3(p, center), dir) }
	base := make([]vec3, n)
	merged := make([]bool, n)
	rank := make([]int32, n)
	moving := int32(0)
	for i, p := range m.Positions {
		base[i] = f64(p)
		if flag&screwMerge != 0 && rise == 0 {
			on := add3(center, scale3(dir, axial(base[i])))
			if len3(sub3(base[i], on)) <= v.Float("merge_dist") {
				merged[i], base[i] = true, on
			}
		}
		if !merged[i] {
			rank[i] = moving
			moving++
		}
	}
	at := func(i int32, k int) int32 {
		if k == rows {
			k = 0
		}
		if k == 0 || merged[i] {
			return i
		}
		return int32(n) + int32(k-1)*moving + rank[i]
	}

	edges, faceOf := screwEdges(m, flag&screwCalcOrder != 0, base, center, dir, angle)
	d := blend.Derived{Positions: make([][3]float32, 0, n+(rows-1)*int(moving)), Edges: [][2]int32{}}
	for k := range rows {
		turn := angle * float64(k) / float64(steps)
		lift := scale3(dir, rise*float64(k)/float64(steps))
		for i := range n {
			if k > 0 && merged[i] {
				continue
			}
			d.Verts = append(d.Verts, int32(i))
			d.Positions = append(d.Positions, f32(add3(add3(center, rotate3(sub3(base[i], center), dir, turn)), lift)))
		}
	}
	addEdge := func(a, b, src int32) {
		d.Edges = append(d.Edges, [2]int32{a, b})
		d.EdgeSource = append(d.EdgeSource, src)
	}
	for e, ev := range edges {
		addEdge(ev[0], ev[1], int32(e))
	}
	ring := func(k int) {
		for i := range int32(n) {
			if !merged[i] {
				addEdge(at(i, k), at(i, k-1), -1)
			}
		}
	}
	for k := 1; k < rows; k++ {
		ring(k)
	}
	if closed {
		ring(rows)
	}
	for e, ev := range edges {
		if merged[ev[0]] && merged[ev[1]] {
			continue
		}
		for k := 1; k < rows; k++ {
			addEdge(at(ev[0], k), at(ev[1], k), int32(e))
		}
	}

	// U per row, V per vertex.
	us := make([]float64, rows+1)
	for k := range us {
		us[k] = float64(k) / float64(steps)
		if flag&screwStretchU == 0 {
			us[k] *= angle / (2 * math.Pi)
		}
	}
	vs := make([]float64, n)
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := range n {
		vs[i] = dot3(base[i], dir)
		lo, hi = min(lo, vs[i]), max(hi, vs[i])
	}
	if flag&screwStretchV != 0 && hi > lo {
		for i := range vs {
			vs[i] = (vs[i] - lo) / (hi - lo)
		}
	}
	// Each corner's source vertex, U and whether it comes from a face's edge.
	type uvCorner struct {
		v    int32
		u    float64
		face bool
	}
	var uvs []uvCorner
	sharp := []bool{}
	d.FaceOffsets = []int32{0}
	spans := rows - 1
	if closed {
		spans = rows
	}
	for e, ev := range edges {
		a, b := ev[0], ev[1]
		if merged[a] && merged[b] {
			continue
		}
		face := faceOf[e] >= 0
		for k := range spans {
			type step struct {
				out, src int32
				u        float64
			}
			cs := []step{{at(a, k), a, us[k]}, {at(b, k), b, us[k]}, {at(b, k+1), b, us[k+1]}, {at(a, k+1), a, us[k+1]}}
			if flag&screwFlip != 0 {
				slices.Reverse(cs)
			}
			// A merged vertex stands once, its U halfway along the step.
			start := len(uvs)
			for i, c := range cs {
				switch {
				case i > 0 && c.out == d.CornerVerts[len(d.CornerVerts)-1]:
					uvs[len(uvs)-1].u = (us[k] + us[k+1]) / 2
				case i == len(cs)-1 && c.out == d.CornerVerts[len(d.CornerVerts)-len(uvs)+start]:
					uvs[start].u = (us[k] + us[k+1]) / 2
				default:
					d.CornerVerts = append(d.CornerVerts, c.out)
					d.CornerSource = append(d.CornerSource, -1)
					uvs = append(uvs, uvCorner{c.src, c.u, face})
				}
			}
			d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
			d.FaceSource = append(d.FaceSource, faceOf[e])
			sharp = append(sharp, flag&screwSmooth == 0)
		}
	}
	out := m.Derive(d)
	if len(d.FaceSource) > 0 {
		if out.SharpFaces == nil {
			out.SharpFaces = make([]bool, len(d.FaceSource))
		}
		for f, src := range d.FaceSource {
			if src < 0 {
				out.SharpFaces[f] = sharp[f]
			}
		}
	}
	for i, layer := range m.UVs {
		// The UV of each vertex's last corner.
		vertUV := make([][2]float32, n)
		for c, vert := range m.CornerVerts {
			if c < len(layer.Data) {
				vertUV[vert] = layer.Data[c]
			}
		}
		data := make([][2]float32, len(uvs))
		for c, x := range uvs {
			if x.face {
				data[c] = [2]float32{vertUV[x.v][0] + float32(x.u), vertUV[x.v][1]}
			} else {
				data[c] = [2]float32{float32(x.u), float32(vs[x.v])}
			}
		}
		out.UVs[i].Data = data
	}
	return out, nil
}

// screwEdges are the mesh's edges the Screw modifier sweeps, each running in the winding of the last face that has it, or for edges without faces in their stored direction unless calc orients their chains; and the face each comes from, -1 for none.
func screwEdges(m *blend.Mesh, calc bool, pos []vec3, center, dir vec3, angle float64) ([][2]int32, []int32) {
	edges := append([][2]int32(nil), meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges)...)
	faceOf := make([]int32, len(edges))
	index := make(map[[2]int32]int, len(edges))
	for e, ev := range edges {
		faceOf[e] = -1
		index[blend.EdgeKey(ev[0], ev[1])] = e
	}
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			ev := [2]int32{m.CornerVerts[c], m.CornerVerts[a+(c-a+1)%(b-a)]}
			if e, ok := index[blend.EdgeKey(ev[0], ev[1])]; ok {
				edges[e], faceOf[e] = ev, int32(f)
			}
		}
	}
	if calc {
		orientChains(edges, faceOf, pos, center, dir, angle)
	}
	return edges, faceOf
}

// orientChains turns each chain or loop of faceless edges, one without a vertex on three or more of them, to run so that the faces the sweep makes of it face away from the axis on the whole: the sum over its edges of each swept face's normal along the direction from the axis to the edge.
func orientChains(edges [][2]int32, faceOf []int32, pos []vec3, center, dir vec3, angle float64) {
	adj := map[int32][]int{}
	for e, ev := range edges {
		if faceOf[e] < 0 && ev[0] != ev[1] {
			adj[ev[0]] = append(adj[ev[0]], e)
			adj[ev[1]] = append(adj[ev[1]], e)
		}
	}
	done := make([]bool, len(edges))
	for e := range edges {
		if faceOf[e] >= 0 || done[e] || edges[e][0] == edges[e][1] {
			continue
		}
		// Collect the component.
		comp, stack, branch := []int{}, []int{e}, false
		done[e] = true
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, c)
			for _, v := range edges[c] {
				if len(adj[v]) > 2 {
					branch = true
				}
				for _, o := range adj[v] {
					if !done[o] {
						done[o] = true
						stack = append(stack, o)
					}
				}
			}
		}
		if branch {
			continue
		}
		// Walk it from an end, or anywhere on a loop, setting each edge along the walk.
		start := edges[comp[0]][0]
		for _, c := range comp {
			for _, v := range edges[c] {
				if len(adj[v]) == 1 {
					start = v
				}
			}
		}
		walked := map[int]bool{}
		at, sum := start, 0.0
		for {
			next := -1
			for _, o := range adj[at] {
				if !walked[o] {
					next = o
					break
				}
			}
			if next < 0 {
				break
			}
			walked[next] = true
			if edges[next][0] != at {
				edges[next] = [2]int32{edges[next][1], edges[next][0]}
			}
			a, b := pos[edges[next][0]], pos[edges[next][1]]
			mid := sub3(scale3(add3(a, b), 0.5), center)
			out := sub3(mid, scale3(dir, dot3(mid, dir)))
			sum += dot3(cross3(sub3(b, a), cross3(dir, mid)), out)
			at = edges[next][1]
		}
		if sum*angle < 0 {
			for _, c := range comp {
				edges[c] = [2]int32{edges[c][1], edges[c][0]}
			}
		}
	}
}
