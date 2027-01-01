package scenepyramid

import (
	"context"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// boxPart is the sides of a box of half size 1 whose outward normal keep takes, four vertices to a side, its UVs u0 along.
func boxPart(material uint32, u0 float32, keep func(n math3d.Vec3) bool) scenemodel.Part {
	p := scenemodel.Part{MaterialID: material}
	m := &p.Mesh
	for axis := range 3 {
		for _, s := range []float32{-1, 1} {
			var n, u, v [3]float32
			n[axis], u[(axis+1)%3], v[(axis+2)%3] = s, s, 1
			normal := math3d.Vec3{X: n[0], Y: n[1], Z: n[2]}
			if !keep(normal) {
				continue
			}
			at := uint32(len(m.Positions))
			for _, c := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
				m.Positions = append(m.Positions, math3d.Vec3{X: n[0] + c[0]*u[0] + c[1]*v[0], Y: n[1] + c[0]*u[1] + c[1]*v[1], Z: n[2] + c[0]*u[2] + c[1]*v[2]})
				m.Normals = append(m.Normals, normal)
				m.UVs = append(m.UVs, math3d.Vec2{X: u0 + (c[0]+1)/2, Y: (c[1] + 1) / 2})
			}
			m.Indices = append(m.Indices, at, at+1, at+2, at, at+2, at+3)
		}
	}
	return p
}

// worldEdges counts the edges of the model one triangle has and those more than two have, and its volume, all parts together in world space.
func worldEdges(d *scenemodel.Drawable, place bool) (open, crowded int, volume float64) {
	wm := math3d.Mat4Identity()
	if place {
		wm = d.Node.WorldMatrix()
	}
	uses := map[[2]scenecore3.QuantVert]int{}
	for _, p := range d.Parts {
		for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
			var c [3]math3d.Vec3
			for k := range c {
				c[k] = wm.TransformPoint(p.Mesh.Positions[p.Mesh.Indices[i+k]])
			}
			volume += float64(c[0].Dot(c[1].Cross(c[2]))) / 6
			for k := range c {
				a, b := scenecore5.QuantizeWorld(c[k]), scenecore5.QuantizeWorld(c[(k+1)%3])
				if uses[[2]scenecore3.QuantVert{b, a}] > 0 {
					a, b = b, a
				}
				uses[[2]scenecore3.QuantVert{a, b}]++
			}
		}
	}
	for _, n := range uses {
		switch {
		case n == 1:
			open++
		case n > 2:
			crowded++
		}
	}
	return open, crowded, math.Abs(volume)
}

func TestSolidifyHasNoRimBetweenMaterials(t *testing.T) {
	closed := func(math3d.Vec3) bool { return true }
	openFront := func(n math3d.Vec3) bool { return n.Z <= 0 }
	placed := math3d.Transform{Pos: math3d.Vec3{X: 3, Y: 1}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, 0.5), Scale: math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}}
	mirrored := math3d.TransformIdentity()
	mirrored.Scale.X = -1
	for name, tc := range map[string]struct {
		keep    func(math3d.Vec3) bool
		at      math3d.Transform
		skinned bool
		bare    bool
		tris    int
	}{
		"closed":    {keep: closed, at: math3d.TransformIdentity(), tris: 24},
		"placed":    {keep: closed, at: placed, tris: 24},
		"mirrored":  {keep: closed, at: mirrored, tris: 24},
		"skinned":   {keep: closed, at: placed, skinned: true, tris: 24},
		"unindexed": {keep: closed, at: mirrored, bare: true, tris: 24},
		"open":      {keep: openFront, at: placed, tris: 28},
	} {
		t.Run(name, func(t *testing.T) {
			solid := func(parts ...scenemodel.Part) *scenemodel.Drawable {
				node := scene3d.NewNode("box")
				node.SetLocal(tc.at)
				d := &scenemodel.Drawable{Object: "box", Node: node}
				if tc.skinned {
					d.Skin = &scenemodel.Skin{}
				}
				for i, p := range parts {
					if tc.bare {
						p.Mesh = unindexed(p.Mesh)
					}
					if tc.skinned {
						p.Skin = &scenemodel.PartSkin{}
						for range p.Mesh.Positions {
							p.Skin.Joints = append(p.Skin.Joints, [4]uint16{uint16(i)})
							p.Skin.Weights = append(p.Skin.Weights, math3d.Vec4{X: 1})
						}
					}
					if i == 1 {
						for range p.Mesh.Positions {
							p.VertexColors = append(p.VertexColors, math3d.Vec4{X: 1, W: 1})
						}
					}
					d.Parts = append(d.Parts, p)
				}
				b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}}
				if err := ApplyDeformAndTopologyModifiers(context.Background(), b, scenemesh.MeshModifiersOptions{SolidifyThickness: 0.1}, &scenemesh.MeshMutator{Next: 1}); err != nil {
					t.Fatal(err)
				}
				return d
			}
			one := solid(boxPart(0, 0, tc.keep))
			two := solid(
				boxPart(7, 0, func(n math3d.Vec3) bool { return tc.keep(n) && n.Y <= 0 }),
				boxPart(9, 10, func(n math3d.Vec3) bool { return tc.keep(n) && n.Y > 0 }),
			)
			_, _, want := worldEdges(one, !tc.skinned)
			open, crowded, got := worldEdges(two, !tc.skinned)
			if open != 0 || crowded != 0 || math.Abs(got-want) > 1e-5 {
				t.Errorf("%d open edges, %d with more than two faces and volume %.6f, want none and %.6f", open, crowded, got, want)
			}
			if n := len(two.Parts[0].Mesh.Indices)/3 + len(two.Parts[1].Mesh.Indices)/3; n != tc.tris || len(one.Parts[0].Mesh.Indices)/3 != tc.tris {
				t.Errorf("%d triangles in two materials and %d in one, want %d", n, len(one.Parts[0].Mesh.Indices)/3, tc.tris)
			}
			for i, p := range two.Parts {
				if p.MaterialID != uint32(7+2*i) || len(p.Mesh.UVs) != len(p.Mesh.Positions) || len(p.VertexColors) != i*len(p.Mesh.Positions) || (p.Skin != nil) != tc.skinned {
					t.Fatalf("part %d lost its material or attributes", i)
				}
				for v, uv := range p.Mesh.UVs {
					if u := uv.X - float32(10*i); u < 0 || u > 1 || tc.skinned && p.Skin.Joints[v][0] != uint16(i) {
						t.Fatalf("part %d took values of the other at %v", i, p.Mesh.Positions[v])
					}
				}
			}
		})
	}
}

// unindexed is m with three vertices of its own for every triangle.
func unindexed(m render3d.Mesh) render3d.Mesh {
	var out render3d.Mesh
	for _, v := range m.Indices {
		out.Positions = append(out.Positions, m.Positions[v])
		out.Normals = append(out.Normals, m.Normals[v])
		out.UVs = append(out.UVs, m.UVs[v])
	}
	return out
}
