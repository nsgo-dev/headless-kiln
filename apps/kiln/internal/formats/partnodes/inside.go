package partnodes

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Inner is a part that Group drew together with others, with its box in the world.
type Inner struct {
	Name string
	Box  math3d.AABB
}

// Inside are the parts that n was made of, where they now stand.
func Inside(n *scene3d.Node) []Inner { return standing(n, PartsOf) }

// Covered are the materials that Light made one of in n, with what each of them covers.
func Covered(n *scene3d.Node) []Inner { return standing(n, coveredOf) }

// Tint is a material that Light made one of with others, told apart by the colour of the vertices.
type Tint struct {
	// Name is what it was called, and In the name of the material it became.
	Name, In string
	Colour   math3d.Vec3
}

// Tints are the materials in n that only the colour of the vertices still tells apart.
func Tints(n *scene3d.Node) []Tint {
	if n == nil {
		return nil
	}
	extras, _ := scene3d.AttachmentAs[json.RawMessage](n, scenemodel.ExtrasAttachmentKey)
	var out []Tint
	for _, c := range materialsOf(extras) {
		if len(c.Colour) == 3 {
			out = append(out, Tint{c.Name, c.In, math3d.Vec3{X: float32(c.Colour[0]), Y: float32(c.Colour[1]), Z: float32(c.Colour[2])}})
		}
	}
	return out
}

// Has reports whether the vertex colour c is that of t, within the rounding of the file.
func (t *Tint) Has(c math3d.Vec4) bool {
	const step = 1.5 / math.MaxUint16
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) <= step }
	return near(c.X, t.Colour.X) && near(c.Y, t.Colour.Y) && near(c.Z, t.Colour.Z)
}

// standing are the parts that of finds in the extras of n, in the world.
func standing(n *scene3d.Node, of func(json.RawMessage) []Part) []Inner {
	if n == nil {
		return nil
	}
	extras, _ := scene3d.AttachmentAs[json.RawMessage](n, scenemodel.ExtrasAttachmentKey)
	parts := of(extras)
	if len(parts) == 0 {
		return nil
	}
	world := n.WorldMatrix()
	out := make([]Inner, len(parts))
	for i, p := range parts {
		vec := func(v [3]float64) math3d.Vec3 {
			return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		}
		out[i] = Inner{Name: p.Name, Box: math3d.AABB{Min: vec(p.Min), Max: vec(p.Max)}.Transform(world)}
	}
	return out
}

// At names the parts inside the nodes of b whose boxes reach to within tol of p, the smallest first and three at most.
func At(b *scenemodel.Built, p math3d.Vec3, tol float32) []string {
	type near struct {
		name string
		size float32
	}
	var found []near
	seen := map[*scene3d.Node]bool{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || seen[d.Node] {
			continue
		}
		seen[d.Node] = true
		for _, in := range Inside(d.Node) {
			lo, hi := in.Box.Min, in.Box.Max
			if p.X >= lo.X-tol && p.X <= hi.X+tol && p.Y >= lo.Y-tol && p.Y <= hi.Y+tol && p.Z >= lo.Z-tol && p.Z <= hi.Z+tol {
				found = append(found, near{in.Name, (hi.X - lo.X + tol) * (hi.Y - lo.Y + tol) * (hi.Z - lo.Z + tol)})
			}
		}
	}
	slices.SortStableFunc(found, func(a, b near) int { return cmp.Compare(a.size, b.size) })
	names := make([]string, 0, 3)
	for _, f := range found[:min(len(found), 3)] {
		names = append(names, f.name)
	}
	return names
}

// Count is what a .glb has of nodes that draw something or hold others, and of draw calls.
type Count struct {
	Nodes     int `json:"nodes"`
	DrawCalls int `json:"drawCalls"`
	// Loose are the nodes that are one part each, in no group.
	Loose int `json:"loose,omitempty"`
}

// CountOf counts glb, which Group made.
func CountOf(glb []byte) (Count, error) {
	f, err := open(glb)
	if err != nil {
		return Count{}, err
	}
	var meshes []mesh
	if err := f.get("meshes", &meshes); err != nil {
		return Count{}, err
	}
	c := Count{Nodes: len(f.nodes)}
	below := map[int]bool{}
	for _, n := range f.nodes {
		for _, k := range n.Children {
			below[k] = true
		}
	}
	for i, n := range f.nodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(meshes) {
			continue
		}
		c.DrawCalls += len(meshes[*n.Mesh].Primitives)
		if len(n.Children) == 0 && !below[i] && PartsOf(n.Extras) == nil {
			c.Loose++
		}
	}
	return c, nil
}

// String is the count in words.
func (c Count) String() string {
	plural := func(n int, s string) string {
		if n != 1 {
			s += "s"
		}
		return fmt.Sprintf("%d %s", n, s)
	}
	return plural(c.Nodes, "node") + ", " + plural(c.DrawCalls, "draw call")
}

// looseMany is how many loose parts are a model that somebody should have put into groups.
const looseMany = 9

// Advice is how to group a file of mostly loose parts, or empty for one that has its groups.
func (c Count) Advice() string {
	if c.Loose < looseMany || c.Loose*4 < c.Nodes*3 {
		return ""
	}
	return fmt.Sprintf("%d parts stand in no group, so each is a node: put what belongs or moves together in one, as in {name: lid, pivot: [0, 40, -12], parts: [...]}", c.Loose)
}
