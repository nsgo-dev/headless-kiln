package templatewrap

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// body is a built template body and what made it.
type body struct {
	b    *scenemodel.Built
	sk   *basebody.Skeleton
	root *scene3d.Node
	d    *scenemodel.Drawable
}

// bodyOptions shape a fixture body.
type bodyOptions struct {
	// landmarks override StandardLandmarks by name.
	landmarks map[string]basebody.V3
	// noise displaces every vertex along its normal by up to this many metres, by a fixed hash of its index.
	noise float64
	// hole drops the triangles whose centroid fn accepts.
	hole func(c basebody.V3) bool
	// morph adds a "belly" target pushing the front of the torso out by this many metres.
	morph float64
}

// newBody builds Kiln's template body on a skeleton from the standard landmarks, with its UVs and standard weights, as a skinned drawable whose bind space is world space.
func newBody(t testing.TB, o bodyOptions) *body {
	t.Helper()
	lm := map[string]basebody.V3{}
	for k, v := range basebody.StandardLandmarks {
		lm[k] = v
	}
	for k, v := range o.landmarks {
		lm[k] = v
	}
	sk, err := basebody.NewSkeleton(lm)
	if err != nil {
		t.Fatal(err)
	}
	bd, err := basebody.Build(basebody.Layout(sk))
	if err != nil {
		t.Fatal(err)
	}
	infl, err := basebody.Weights(bd, sk)
	if err != nil {
		t.Fatal(err)
	}
	vec := func(p basebody.V3) math3d.Vec3 {
		return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("Armature")
	_ = layer.AddChild(root)
	joints := make([]*scene3d.Node, len(sk.Joints))
	ibms := make([]math3d.Mat4, len(sk.Joints))
	for i, j := range sk.Joints {
		n := scene3d.NewNode(j.Name)
		parent, local := root, j.Pos
		if j.Parent >= 0 {
			parent = joints[j.Parent]
			pp := sk.Joints[j.Parent].Pos
			local = basebody.V3{j.Pos[0] - pp[0], j.Pos[1] - pp[1], j.Pos[2] - pp[2]}
		}
		n.SetPosition(vec(local))
		_ = parent.AddChild(n)
		joints[i] = n
		ibms[i] = math3d.Translate(vec(basebody.V3{-j.Pos[0], -j.Pos[1], -j.Pos[2]}))
	}
	skin := &scenemodel.Skin{Name: "Armature", Joints: joints, InverseBind: ibms}
	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for v := range bd.Pos {
		p := bd.Pos[v]
		if o.noise > 0 {
			// Hashed from the position, so a seam's two copies of a vertex move together.
			h := math.Sin(math.Round(p[0]*1e5)*12.9898+math.Round(p[1]*1e5)*78.233+math.Round(p[2]*1e5)*37.719) * 43758.5453
			h -= math.Floor(h)
			k := (2*h - 1) * o.noise
			p = basebody.V3{p[0] + k*bd.Nrm[v][0], p[1] + k*bd.Nrm[v][1], p[2] + k*bd.Nrm[v][2]}
		}
		m.Positions = append(m.Positions, vec(p))
		m.Normals = append(m.Normals, vec(bd.Nrm[v]))
		m.UVs = append(m.UVs, math3d.Vec2{X: float32(bd.UV[v][0]), Y: float32(bd.UV[v][1])})
		in := infl[v]
		var js [4]uint16
		for k := range 4 {
			js[k] = uint16(in.Joints[k])
		}
		ps.Joints = append(ps.Joints, js)
		ps.Weights = append(ps.Weights, math3d.Vec4{X: float32(in.Weights[0]), Y: float32(in.Weights[1]), Z: float32(in.Weights[2]), W: float32(in.Weights[3])})
	}
	for _, tri := range bd.Triangles() {
		if o.hole != nil {
			a, b, c := bd.Pos[tri[0]], bd.Pos[tri[1]], bd.Pos[tri[2]]
			if o.hole(basebody.V3{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3, (a[2] + b[2] + c[2]) / 3}) {
				continue
			}
		}
		m.Indices = append(m.Indices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}
	meshNode := scene3d.NewNode("Body")
	_ = root.AddChild(meshNode)
	d := &scenemodel.Drawable{
		Object: "Armature", Node: meshNode, Skin: skin,
		Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps}},
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"Armature": root},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	if o.morph != 0 {
		deltas := make([]math3d.Vec3, len(m.Positions))
		for v, p := range bd.Pos {
			if p[1] > 0.85 && p[1] < 1.15 && bd.Nrm[v][2] > 0.3 {
				deltas[v] = vec(basebody.V3{bd.Nrm[v][0] * o.morph, bd.Nrm[v][1] * o.morph, bd.Nrm[v][2] * o.morph})
			}
		}
		if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "belly", Positions: deltas}}); err != nil {
			t.Fatal(err)
		}
	}
	return &body{b: b, sk: sk, root: root, d: d}
}

func (b *body) joint(name string) *scene3d.Node {
	for _, j := range b.d.Skin.Joints {
		if j.Name == name {
			return j
		}
	}
	return nil
}

// turn rotates joint name about axis by deg degrees from rest.
func (b *body) turn(name string, axis math3d.Vec3, deg float64) {
	j := b.joint(name)
	j.SetRotation(math3d.QuatFromAxisAngle(axis, float32(deg*math.Pi/180)))
}

// worldPositions is the drawable as drawn now, in world space.
func (b *body) worldPositions() []v3 {
	m, w := b.d.PosedMesh(0)
	out := make([]v3, len(m.Positions))
	for i, p := range m.Positions {
		out[i] = xform(w, p)
	}
	return out
}

// jointWorld is every joint's world position by name.
func (b *body) jointWorld() map[string]v3 {
	out := map[string]v3{}
	for _, j := range b.d.Skin.Joints {
		out[j.Name] = translation(j.WorldMatrix())
	}
	return out
}
