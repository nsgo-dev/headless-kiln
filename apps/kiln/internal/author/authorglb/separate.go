package authorglb

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	// separateLift is how far SeparateCoplanar lifts one surface off another, in the distances within which they count as coplanar: 0.6 mm on a 2 m model.
	separateLift = 3
	// separateRounds is how often at most it looks again for what a lift brought into another plane.
	separateRounds = 8
)

// separateDoc is what SeparateCoplanar reads of a .glb file.
type separateDoc struct {
	Nodes []struct {
		Name        string    `json:"name"`
		Mesh        *int      `json:"mesh"`
		Skin        *int      `json:"skin"`
		Children    []int     `json:"children"`
		Matrix      []float32 `json:"matrix"`
		Translation []float32 `json:"translation"`
		Rotation    []float32 `json:"rotation"`
		Scale       []float32 `json:"scale"`
	} `json:"nodes"`
	Meshes []struct {
		Primitives []struct {
			Attributes map[string]int `json:"attributes"`
			Indices    *int           `json:"indices"`
			Mode       *int           `json:"mode"`
			Material   *int           `json:"material"`
			Extensions map[string]any `json:"extensions"`
		} `json:"primitives"`
	} `json:"meshes"`
	Materials []struct {
		Extras map[string]any `json:"extras"`
	} `json:"materials"`
	Accessors []struct {
		BufferView    *int `json:"bufferView"`
		ByteOffset    int  `json:"byteOffset"`
		ComponentType int  `json:"componentType"`
		Count         int  `json:"count"`
		Sparse        any  `json:"sparse"`
	} `json:"accessors"`
	BufferViews []struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteStride int `json:"byteStride"`
	} `json:"bufferViews"`
}

// separatePart is one primitive as one node draws it.
type separatePart struct {
	node, accessor int
	// first is the first part that draws the same vertices; it is the part itself unless other nodes repeat its mesh.
	first          int
	toWorld, toOwn math3d.Mat4
	verts          []int32 // the welded vertex of each vertex, -1 where no triangle has it
}

// separateModel is a model's triangles welded within each part, with where their vertices lie in the file.
type separateModel struct {
	file  []byte // a copy of the .glb
	bin   []byte // its buffer
	doc   *separateDoc
	parts []separatePart
	drawn []coplanarPart
	tris  []coplanarTri
	of    [][3]int32 // the welded vertices of each of tris
	keys  []separateKey
}

// separateKey names a welded vertex: the first part that draws it and its place in its node's space, to the bit.
type separateKey struct {
	part    int
	x, y, z uint32
}

// SeparateCoplanar lifts surfaces of glb, a .glb file, that share a plane with a surface of another material off it, where kiln check would find them z-fighting: the smaller of the two closed shells gets the face that overlaps moved out by a hair, without opening a seam. A mesh that several nodes draw changes for all of them. Nothing but positions and their bounds changes. It returns the file and how many shells it changed, and glb itself when that is none.
func SeparateCoplanar(glb []byte) ([]byte, int, error) {
	total := 0
	for range separateRounds {
		out, n, err := separateOnce(glb)
		if err != nil {
			return nil, 0, err
		}
		if n == 0 {
			break
		}
		glb, total = out, total+n
	}
	return glb, total, nil
}

func separateOnce(glb []byte) ([]byte, int, error) {
	m, err := readSeparateModel(glb)
	if err != nil || len(m.tris) < 2 {
		return glb, 0, err
	}
	bounds := cadcore.EmptyBBox()
	for i := range m.tris {
		for _, v := range m.tris[i].v {
			bounds.Expand(v)
		}
	}
	tol := min(max(bounds.Max.Sub(bounds.Min).Len()*CoplanarRelTolerance, CoplanarMinTolerance), CoplanarMaxTolerance)

	shell := m.shells()
	area := make([]float64, len(m.keys))
	for i := range m.tris {
		area[shell[m.of[i][0]]] += m.tris[i].area
	}
	// before puts the larger shells first: of two in one plane the later is lifted.
	before := func(a, b int32) int { return cmp.Or(cmp.Compare(area[b], area[a]), cmp.Compare(a, b)) }
	type plane struct {
		part int
		n    cadcore.Vec3
		d    float64
	}
	under := map[int32][]int32{} // the shells each lifted shell lies on
	planes := map[int32][]plane{}
	eachCoplanarPair(m.drawn, m.tris, tol, func(a, b *coplanarTri, _ float64, _ cadcore.Vec3) {
		base, top, t := shell[m.of[a.src][0]], shell[m.of[b.src][0]], b
		if before(top, base) < 0 {
			base, top, t = top, base, a
		}
		if top == base {
			return // two nodes that draw the same mesh
		}
		if !slices.Contains(under[top], base) {
			under[top] = append(under[top], base)
		}
		if !slices.ContainsFunc(planes[top], func(p plane) bool {
			return p.part == t.part && p.n.Dot(t.n) >= coplanarParallel && math.Abs(p.d-t.d) <= tol
		}) {
			planes[top] = append(planes[top], plane{t.part, t.n, t.d})
		}
	})
	if len(under) == 0 {
		return glb, 0, nil
	}
	lifted := make([]int32, 0, len(under))
	for s := range under {
		lifted = append(lifted, s)
	}
	slices.SortFunc(lifted, before)
	level := map[int32]int{}
	for _, s := range lifted {
		for _, b := range under[s] {
			level[s] = max(level[s], level[b]+1)
		}
	}

	ofShell := map[int32][]int{}
	for i := range m.tris {
		if s := shell[m.of[i][0]]; level[s] > 0 {
			ofShell[s] = append(ofShell[s], i)
		}
	}
	moves := map[int32]cadcore.Vec3{} // welded vertex to its move in world space, where the first of the parts that draw it lies
	for _, s := range lifted {
		lift := float64(level[s]) * separateLift * tol
		// A corner of several lifted planes has to clear them all.
		for range 3 {
			for _, p := range planes[s] {
				n := m.inFirst(p.part, p.n)
				for _, i := range ofShell[s] {
					t := &m.tris[i]
					if t.part != p.part || t.n.Dot(p.n) < coplanarParallel || !withinPlane(t.v, p.n, p.d, tol) {
						continue
					}
					for _, v := range m.of[i] {
						if need := lift - moves[v].Dot(n); need > 1e-9 {
							moves[v] = moves[v].Add(n.Scale(need))
						}
					}
				}
			}
		}
	}
	m.followSeams(moves)
	// Nothing sinks into the ground the model stands on.
	for v, by := range moves {
		k := m.keys[v]
		at := m.parts[k.part].toWorld.TransformPoint(math3d.Vec3{X: math.Float32frombits(k.x), Y: math.Float32frombits(k.y), Z: math.Float32frombits(k.z)})
		if low := bounds.Min.Y - float64(at.Y); by.Y < low {
			by.Y = min(low, 0)
			moves[v] = by
		}
	}
	m.apply(moves)
	out, _, err := authorbuild.FixMeshBoundsGLBBytes(m.file, authorbuild.DefaultMeshBoundsFixOptions())
	if err != nil {
		return nil, 0, err
	}
	return out, len(lifted), nil
}

// readSeparateModel gathers the triangles glb draws at its finest level. It returns a model without triangles for a file whose positions are not plain floats.
func readSeparateModel(glb []byte) (*separateModel, error) {
	le := binary.LittleEndian
	if len(glb) < 28 || string(glb[:4]) != "glTF" {
		return nil, errors.New("not a binary glTF file")
	}
	n := int(le.Uint32(glb[12:]))
	if 20+n+8 > len(glb) {
		return &separateModel{}, nil // no buffer
	}
	glb = slices.Clone(glb)
	m := &separateModel{doc: &separateDoc{}, file: glb, bin: glb[28+n:]}
	if err := json.Unmarshal(glb[20:20+n], m.doc); err != nil {
		return nil, fmt.Errorf("reading the glTF document: %w", err)
	}
	doc := m.doc
	first := map[int]int{} // the first part that draws each accessor
	parents := make([]int, len(doc.Nodes))
	for i := range parents {
		parents[i] = -1
	}
	for i, nd := range doc.Nodes {
		for _, c := range nd.Children {
			if c < len(parents) {
				parents[c] = i
			}
		}
	}
	world := func(i int) math3d.Mat4 {
		w := math3d.Mat4Identity()
		for steps := 0; i >= 0 && steps <= len(doc.Nodes); i, steps = parents[i], steps+1 {
			nd := &doc.Nodes[i]
			var l math3d.Mat4
			if len(nd.Matrix) == 16 {
				copy(l[:], nd.Matrix)
			} else {
				tr := math3d.TransformIdentity()
				if v := nd.Translation; len(v) == 3 {
					tr.Pos = math3d.Vec3{X: v[0], Y: v[1], Z: v[2]}
				}
				if v := nd.Rotation; len(v) == 4 {
					tr.Rot = math3d.Quat{X: v[0], Y: v[1], Z: v[2], W: v[3]}
				}
				if v := nd.Scale; len(v) == 3 {
					tr.Scale = math3d.Vec3{X: v[0], Y: v[1], Z: v[2]}
				}
				l = tr.ToMat4()
			}
			w = l.Mul(w)
		}
		return w
	}
	weld := map[separateKey]int32{}
	for ni := range doc.Nodes {
		nd := &doc.Nodes[ni]
		if nd.Mesh == nil || *nd.Mesh >= len(doc.Meshes) || strings.Contains(nd.Name, "colonly") {
			continue
		}
		_, level, isLevel := gltf.ParseLODNodeName(nd.Name)
		coarser := isLevel && level > 0
		w := math3d.Mat4Identity()
		if nd.Skin == nil {
			w = world(ni)
		}
		own, ok := w.Inverse()
		if !ok {
			continue
		}
		for pi := range doc.Meshes[*nd.Mesh].Primitives {
			p := &doc.Meshes[*nd.Mesh].Primitives[pi]
			acc, ok := p.Attributes["POSITION"]
			if !ok || p.Mode != nil && *p.Mode != 4 {
				continue
			}
			pos, ok := m.floats(acc)
			if !ok || len(p.Extensions) > 0 && p.Extensions["KHR_draco_mesh_compression"] != nil {
				return &separateModel{}, nil
			}
			if coarser {
				continue
			}
			ids, ok := m.indices(p.Indices, len(pos))
			if !ok {
				return &separateModel{}, nil
			}
			part := len(m.parts)
			if _, ok := first[acc]; !ok {
				first[acc] = part
			}
			sp := separatePart{node: ni, accessor: acc, first: first[acc], toWorld: w, toOwn: own, verts: make([]int32, len(pos))}
			for i := range sp.verts {
				sp.verts[i] = -1
			}
			cp := coplanarPart{}
			if p.Material != nil && *p.Material < len(doc.Materials) {
				layer, _ := doc.Materials[*p.Material].Extras["depthLayer"].(float64)
				cp.layer = float32(layer)
			}
			for i := 0; i+2 < len(ids); i += 3 {
				var t coplanarTri
				var of [3]int32
				bad := false
				for e := range 3 {
					vi := ids[i+e]
					if vi >= len(pos) {
						bad = true
						break
					}
					v := pos[vi]
					if sp.verts[vi] < 0 {
						k := separateKey{sp.first, math.Float32bits(v.X + 0), math.Float32bits(v.Y + 0), math.Float32bits(v.Z + 0)}
						id, seen := weld[k]
						if !seen {
							id = int32(len(m.keys))
							weld[k] = id
							m.keys = append(m.keys, k)
						}
						sp.verts[vi] = id
					}
					of[e] = sp.verts[vi]
					q := w.TransformPoint(v)
					t.v[e] = cadcore.Vec3{X: float64(q.X), Y: float64(q.Y), Z: float64(q.Z)}
				}
				if bad {
					continue
				}
				c := t.v[1].Sub(t.v[0]).Cross(t.v[2].Sub(t.v[0]))
				l := c.Len()
				if !(l > 0) || math.IsInf(l, 0) {
					continue
				}
				t.n, t.area, t.part, t.src = c.Scale(1/l), l/2, part, len(m.tris)
				t.d = t.n.Dot(t.v[0])
				m.tris, m.of = append(m.tris, t), append(m.of, of)
			}
			m.parts, m.drawn = append(m.parts, sp), append(m.drawn, cp)
		}
	}
	return m, nil
}

// inFirst turns the direction n at part to what it is at the first part that draws the same vertices.
func (m *separateModel) inFirst(part int, n cadcore.Vec3) cadcore.Vec3 {
	p := &m.parts[part]
	if p.first == part {
		return n
	}
	d := m.parts[p.first].toWorld.TransformDir(p.toOwn.TransformDir(math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)}))
	return cadcore.Vec3{X: float64(d.X), Y: float64(d.Y), Z: float64(d.Z)}.Norm()
}

// at returns where item i of an accessor of the given size in bytes begins in the buffer, and its last item's end is inside it.
func (m *separateModel) at(acc, size int) (offset, stride int, ok bool) {
	if acc < 0 || acc >= len(m.doc.Accessors) {
		return 0, 0, false
	}
	a := &m.doc.Accessors[acc]
	if a.Sparse != nil || a.BufferView == nil || *a.BufferView >= len(m.doc.BufferViews) {
		return 0, 0, false
	}
	v := &m.doc.BufferViews[*a.BufferView]
	offset, stride = v.ByteOffset+a.ByteOffset, cmp.Or(v.ByteStride, size)
	return offset, stride, v.Buffer == 0 && a.Count > 0 && offset+(a.Count-1)*stride+size <= len(m.bin)
}

func (m *separateModel) floats(acc int) ([]math3d.Vec3, bool) {
	offset, stride, ok := m.at(acc, 12)
	if !ok || m.doc.Accessors[acc].ComponentType != 5126 {
		return nil, false
	}
	out := make([]math3d.Vec3, m.doc.Accessors[acc].Count)
	for i := range out {
		b := m.bin[offset+i*stride:]
		f := func(k int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[4*k:])) }
		out[i] = math3d.Vec3{X: f(0), Y: f(1), Z: f(2)}
	}
	return out, true
}

func (m *separateModel) indices(acc *int, n int) ([]int, bool) {
	if acc == nil {
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out, true
	}
	if *acc < 0 || *acc >= len(m.doc.Accessors) {
		return nil, false
	}
	size := map[int]int{5121: 1, 5123: 2, 5125: 4}[m.doc.Accessors[*acc].ComponentType]
	offset, stride, ok := m.at(*acc, size)
	if !ok || size == 0 {
		return nil, false
	}
	out := make([]int, m.doc.Accessors[*acc].Count)
	for i := range out {
		b := m.bin[offset+i*stride:]
		switch size {
		case 1:
			out[i] = int(b[0])
		case 2:
			out[i] = int(binary.LittleEndian.Uint16(b))
		default:
			out[i] = int(binary.LittleEndian.Uint32(b))
		}
	}
	return out, true
}

// shells returns, for each welded vertex, the first vertex of the connected surface it belongs to.
func (m *separateModel) shells() []int32 {
	root := make([]int32, len(m.keys))
	for i := range root {
		root[i] = int32(i)
	}
	find := func(i int32) int32 {
		for root[i] != i {
			root[i] = root[root[i]]
			i = root[i]
		}
		return i
	}
	for _, t := range m.of {
		for _, v := range t[1:] {
			a, b := find(t[0]), find(v)
			root[max(a, b)] = min(a, b)
		}
	}
	for i := range root {
		root[i] = find(int32(i))
	}
	return root
}

// followSeams gives the vertices on the open edges of other parts the moves of those they meet: a solid split into parts by material stays closed.
func (m *separateModel) followSeams(moves map[int32]cadcore.Vec3) {
	edges := map[[2]int32]int{}
	for _, t := range m.of {
		for e := range 3 {
			if a, b := t[e], t[(e+1)%3]; a < b {
				edges[[2]int32{a, b}]++
			} else {
				edges[[2]int32{b, a}]--
			}
		}
	}
	open := map[int32]bool{}
	for e, n := range edges {
		if n != 0 {
			open[e[0]], open[e[1]] = true, true
		}
	}
	place := func(v int32) separateKey {
		k := m.keys[v]
		k.part = m.parts[k.part].node
		return k
	}
	seams := map[separateKey]cadcore.Vec3{}
	for v, by := range moves {
		if open[v] {
			// Two lifted parts may meet here; the longer move, or else the greater vertex, decides for the rest.
			k := place(v)
			if old, ok := seams[k]; !ok || by.Len() > old.Len() || by.Len() == old.Len() && (by.X > old.X || by.X == old.X && (by.Y > old.Y || by.Y == old.Y && by.Z > old.Z)) {
				seams[k] = by
			}
		}
	}
	for v := range m.keys {
		if by, ok := seams[place(int32(v))]; ok && open[int32(v)] {
			moves[int32(v)] = by
		}
	}
}

// apply writes the moved vertices into the buffer.
func (m *separateModel) apply(moves map[int32]cadcore.Vec3) {
	done := map[[2]int]bool{}
	for pi := range m.parts {
		p := &m.parts[pi]
		offset, stride, _ := m.at(p.accessor, 12)
		for i, v := range p.verts {
			by, ok := moves[v]
			if v < 0 || !ok || done[[2]int{p.accessor, i}] {
				continue
			}
			done[[2]int{p.accessor, i}] = true
			own := m.parts[p.first].toOwn.TransformDir(math3d.Vec3{X: float32(by.X), Y: float32(by.Y), Z: float32(by.Z)})
			b := m.bin[offset+i*stride:]
			for k, d := range [3]float32{own.X, own.Y, own.Z} {
				at := math.Float32frombits(binary.LittleEndian.Uint32(b[4*k:]))
				binary.LittleEndian.PutUint32(b[4*k:], math.Float32bits(at+d))
			}
		}
	}
}
