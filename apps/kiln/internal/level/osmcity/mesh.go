package osmcity

import (
	"fmt"
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// material is one surface of the city's palette.
type material struct {
	name      string
	color     string // sRGB #rrggbb
	roughness float32
}

var (
	matWall      = material{"wall", "#c9c1b3", 0.85}
	matRoof      = material{"roof", "#8a6a5c", 0.8}
	matRoofFlat  = material{"roof_flat", "#9b958c", 0.9}
	matWater     = material{"water", "#3f6f94", 0.08}
	matBallast   = material{"ballast", "#6b625a", 0.95}
	matGround    = material{"ground", "#b8b4a4", 0.95}
	matTerrain   = material{"terrain", "#8c9a6e", 0.95}
	matPark      = material{"park", "#6c9a4f", 0.92}
	matGrass     = material{"grass", "#7fa65a", 0.92}
	matForest    = material{"forest", "#46703a", 0.95}
	matFarmland  = material{"farmland", "#c2b383", 0.95}
	matUrban     = material{"urban", "#a9a59c", 0.95}
	matIndustry  = material{"industrial", "#a39a90", 0.95}
	matSand      = material{"sand", "#d8c9a0", 0.95}
	matCemetery  = material{"cemetery", "#8aa07a", 0.92}
	matScrubland = material{"scrub", "#8f9a62", 0.95}
)

func (m material) scene() scenemodel.Material {
	r, _ := strconv.ParseUint(m.color[1:3], 16, 8)
	g, _ := strconv.ParseUint(m.color[3:5], 16, 8)
	b, _ := strconv.ParseUint(m.color[5:7], 16, 8)
	lin := func(v uint64) float32 {
		c := float64(v) / 255
		if c <= 0.04045 {
			return float32(c / 12.92)
		}
		return float32(math.Pow((c+0.055)/1.055, 2.4))
	}
	return scenemodel.Material{Name: m.name, BaseColor: math3d.Vec4{X: lin(r), Y: lin(g), Z: lin(b), W: 1}, Roughness: m.roughness}
}

// meshBuf accumulates one feature's triangles in one material.
type meshBuf struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func v3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func (m *meshBuf) vert(p, n [3]float64, uv [2]float64) uint32 {
	m.pos = append(m.pos, v3(p))
	m.nrm = append(m.nrm, v3(n))
	m.uv = append(m.uv, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return uint32(len(m.pos) - 1)
}

// tri adds the triangle a, b, c wound counter-clockwise seen from the side n points to, as glTF draws front faces.
func (m *meshBuf) tri(a, b, c uint32, n [3]float64) {
	pa, pb, pc := m.pos[a], m.pos[b], m.pos[c]
	e1 := [3]float64{float64(pb.X - pa.X), float64(pb.Y - pa.Y), float64(pb.Z - pa.Z)}
	e2 := [3]float64{float64(pc.X - pa.X), float64(pc.Y - pa.Y), float64(pc.Z - pa.Z)}
	cx := e1[1]*e2[2] - e1[2]*e2[1]
	cy := e1[2]*e2[0] - e1[0]*e2[2]
	cz := e1[0]*e2[1] - e1[1]*e2[0]
	if cx*n[0]+cy*n[1]+cz*n[2] < 0 {
		b, c = c, b
	}
	m.idx = append(m.idx, a, b, c)
}

// quad adds a flat quad p0 p1 p2 p3 (in order around it) facing n.
func (m *meshBuf) quad(p [4][3]float64, n [3]float64, uv [4][2]float64) {
	i0 := m.vert(p[0], n, uv[0])
	i1 := m.vert(p[1], n, uv[1])
	i2 := m.vert(p[2], n, uv[2])
	i3 := m.vert(p[3], n, uv[3])
	m.tri(i0, i1, i2, n)
	m.tri(i0, i2, i3, n)
}

func (m *meshBuf) empty() bool { return len(m.idx) == 0 }

func (m *meshBuf) mesh() render3d.Mesh {
	return render3d.Mesh{Positions: m.pos, Normals: m.nrm, UVs: m.uv, Indices: m.idx}
}

// node is one feature's geometry: a named node of a category's model with a part per material.
type node struct {
	name  string
	mats  []material
	parts []*meshBuf
}

func (n *node) buf(m material) *meshBuf {
	for i, have := range n.mats {
		if have == m {
			return n.parts[i]
		}
	}
	b := &meshBuf{}
	n.mats = append(n.mats, m)
	n.parts = append(n.parts, b)
	return b
}

// layer is one category's model: its feature nodes in input order.
type layer struct {
	nodes []*node
	names map[string]int
}

// add starts a feature node, its name made unique within the layer.
func (l *layer) add(name string) *node {
	if l.names == nil {
		l.names = map[string]int{}
	}
	l.names[name]++
	if k := l.names[name]; k > 1 {
		name = fmt.Sprintf("%s_%d", name, k)
	}
	n := &node{name: name}
	l.nodes = append(l.nodes, n)
	return n
}

// Stats counts a built model's geometry.
type Stats struct {
	Nodes     int `json:"nodes"`
	Vertices  int `json:"vertices"`
	Triangles int `json:"triangles"`
}

// built assembles the layer into a model, one node per feature that drew anything, and counts it.
func (l *layer) built() (*scenemodel.Built, Stats) {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{}
	matIDs := map[material]uint32{}
	var st Stats
	var meshID uint32
	for _, n := range l.nodes {
		var parts []scenemodel.Part
		for i, m := range n.mats {
			buf := n.parts[i]
			if buf.empty() {
				continue
			}
			id, ok := matIDs[m]
			if !ok {
				id = uint32(len(matIDs))
				matIDs[m] = id
			}
			parts = append(parts, scenemodel.Part{Mesh: buf.mesh(), MeshID: meshID, Material: m.scene(), MaterialID: id})
			meshID++
			st.Vertices += len(buf.pos)
			st.Triangles += len(buf.idx) / 3
		}
		if len(parts) == 0 {
			continue
		}
		sn := scene3d.NewNode(n.name)
		if err := root.AddChild(sn); err != nil {
			continue
		}
		b.Objects[n.name] = sn
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: sn, Object: n.name, Parts: parts})
		st.Nodes++
	}
	b.Meshes = int(meshID)
	b.Materials = len(matIDs)
	return b, st
}
