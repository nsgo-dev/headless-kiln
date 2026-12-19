package scenebillboardcloud

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Source is a model's visible geometry at its current pose, copied part by part into world space and indexed, with its triangles, for Fit and for drawing one plane's triangles alone.
type Source struct {
	Parts     []scenemodel.Part
	Triangles []Triangle
	lights    []*scenemodel.Light
	env       scenemodel.Environment
}

// Collect copies the visible drawables of b, or of its object target and that object's descendants, into a Source.
func Collect(b *scenemodel.Built, target string) (*Source, error) {
	if b == nil {
		return nil, fmt.Errorf("billboard cloud: nil scene")
	}
	var root *scene3d.Node
	if target != "" {
		if root = b.Objects[target]; root == nil {
			return nil, fmt.Errorf("unknown object id %q", target)
		}
	}
	s := &Source{lights: b.Lights, env: b.Environment}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || (root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root)) {
			continue
		}
		var jm []math3d.Mat4
		for pi := range d.Parts {
			if scenecore2.TriangleCount(d.Parts[pi].Mesh) == 0 {
				continue
			}
			p := worldPart(d, pi, &jm)
			s.addPart(p)
		}
	}
	return s, nil
}

// worldPart returns a fresh part holding part pi of d in world space, indexed. It is built field by field rather than copied: a copied part would keep the source's shared mesh key, and NSGo Game's renderer would draw the source mesh for it.
func worldPart(d *scenemodel.Drawable, pi int, jm *[]math3d.Mat4) scenemodel.Part {
	src := &d.Parts[pi]
	mesh := src.Mesh
	if len(mesh.Indices) == 0 {
		mesh.Indices = make([]uint32, len(mesh.Positions)/3*3)
		for i := range mesh.Indices {
			mesh.Indices[i] = uint32(i)
		}
	}
	p := scenemodel.Part{Mesh: mesh, VertexColors: src.VertexColors, Material: src.Material}
	if !scenecore5.SkinnedPart(d, pi) {
		return scenelod.TransformPart(p, d.Node.WorldMatrix())
	}
	pos := scenecore6.PartWorldPositions(d, pi, jm)
	m := scenecore2.CloneMesh(mesh)
	m.Positions = pos
	for v := range m.Normals {
		bm := scenecore2.BlendRestMatrix(src.Skin.Joints[v], src.Skin.Weights[v], *jm)
		if inv, ok := bm.Inverse(); ok {
			bm = inv.Transpose()
		}
		m.Normals[v] = unit(bm.TransformDir(m.Normals[v]))
	}
	for v := range m.Tangents {
		bm := scenecore2.BlendRestMatrix(src.Skin.Joints[v], src.Skin.Weights[v], *jm)
		t := m.Tangents[v]
		dir := unit(bm.TransformDir(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}))
		m.Tangents[v] = math3d.Vec4{X: dir.X, Y: dir.Y, Z: dir.Z, W: t.W}
	}
	p.Mesh = m
	return p
}

func unit(v math3d.Vec3) math3d.Vec3 {
	if l := v.Len(); l > 1e-12 {
		return v.Scale(1 / l)
	}
	return v
}

func (s *Source) addPart(p scenemodel.Part) {
	pi := len(s.Parts)
	s.Parts = append(s.Parts, p)
	pos := p.Mesh.Positions
	idx := p.Mesh.Indices
	for t := 0; t+2 < len(idx); t += 3 {
		a, b, c := idx[t], idx[t+1], idx[t+2]
		if int(a) >= len(pos) || int(b) >= len(pos) || int(c) >= len(pos) {
			continue
		}
		s.Triangles = append(s.Triangles, NewTriangle(pi, t/3, vec(pos[a]), vec(pos[b]), vec(pos[c]), p.Material.DoubleSided))
	}
}

func vec(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

// PlaneScene returns two scenes for drawing plane of c: lit draws the plane's triangles under the source's lights, the rest of the source casting shadows without being drawn; flat holds the plane's triangles alone, for the passes that read surfaces rather than light.
func (s *Source) PlaneScene(c *Cloud, plane int) (lit, flat *scenemodel.Built) {
	mine := make(map[int]bool, len(c.Planes[plane].Triangles))
	for _, ti := range c.Planes[plane].Triangles {
		mine[ti] = true
	}
	own := make([][]uint32, len(s.Parts))
	rest := make([][]uint32, len(s.Parts))
	for ti, t := range s.Triangles {
		i := s.Parts[t.Part].Mesh.Indices[3*t.Index : 3*t.Index+3]
		if mine[ti] {
			own[t.Part] = append(own[t.Part], i...)
		} else {
			rest[t.Part] = append(rest[t.Part], i...)
		}
	}
	flat = s.scene([]drawableIndices{{"cloud_plane", render3d.ShadowOn, own}})
	lit = s.scene([]drawableIndices{{"cloud_plane", render3d.ShadowOn, own}, {"cloud_rest", render3d.ShadowOnly, rest}})
	return lit, flat
}

type drawableIndices struct {
	name    string
	shadow  render3d.ShadowMode
	indices [][]uint32
}

// scene builds a scene of one drawable per entry of ds, each drawing the source's parts with the given triangles, mesh and material IDs counted from 0 across the scene.
func (s *Source) scene(ds []drawableIndices) *scenemodel.Built {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:      map[string]*scene3d.Node{"main": root},
		Objects:     map[string]*scene3d.Node{},
		Lights:      s.lights,
		Environment: s.env,
	}
	for _, di := range ds {
		n := scene3d.NewNode(di.name)
		_ = root.AddChild(n)
		b.Objects[di.name] = n
		d := &scenemodel.Drawable{Node: n, Object: di.name, Shadow: di.shadow}
		var bounds math3d.AABB
		for pi, idx := range di.indices {
			if len(idx) == 0 {
				continue
			}
			src := &s.Parts[pi]
			mesh := src.Mesh
			mesh.Indices = idx
			id := uint32(b.Meshes)
			d.Parts = append(d.Parts, scenemodel.Part{Mesh: mesh, VertexColors: src.VertexColors, Material: src.Material, MeshID: id, MaterialID: id})
			b.Meshes++
			b.Materials++
			if len(d.Parts) == 1 {
				bounds = mesh.Bounds()
			} else {
				bounds = bounds.Union(mesh.Bounds())
			}
		}
		if len(d.Parts) == 0 {
			continue
		}
		n.SetLocalBounds(bounds)
		b.Drawables = append(b.Drawables, d)
	}
	return b
}
