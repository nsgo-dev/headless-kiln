package scenevertex

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bboneGoldenCase is one armature Blender 5.2 evaluated; testdata/gen/bbone.py writes them. Matrices are row-major in armature space, which the test uses as kiln's world space.
type bboneGoldenCase struct {
	Name                       string
	Bones                      []string
	Handle                     string
	EaseIn, EaseOut            *float64
	RollIn, RollOut            float64
	ScaleIn, ScaleOut          *float64
	Segments                   int
	Nodes                      []struct{ Name, Parent string }
	Rest, Pose                 map[string][4][4]float64
	RestSegments, PoseSegments map[string][][4][4]float64
	// Probes pairs a rest point with the segment index and blend Blender maps it to.
	Probes map[string][][2]json.RawMessage
}

func bboneGoldenMat(m [4][4]float64) math3d.Mat4 {
	var out math3d.Mat4
	for r := range 4 {
		for c := range 4 {
			out[c*4+r] = float32(m[r][c])
		}
	}
	return out
}

// bboneGoldenGLB builds the case's armature as a skinned glTF: one joint per bone at its Blender rest matrix, a mesh with one vertex per probe weighted wholly to the split bone it probes, and a "pose" clip turning every joint from its rest to its posed local transform over one second.
func bboneGoldenGLB(t *testing.T, c *bboneGoldenCase) []byte {
	t.Helper()
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("char")
	_ = layer.AddChild(root)
	nodes := map[string]*scene3d.Node{}
	index := map[string]int{}
	local := func(m map[string][4][4]float64, name, parent string) math3d.Transform {
		w := bboneGoldenMat(m[name])
		if parent != "" {
			inv, ok := bboneGoldenMat(m[parent]).Inverse()
			if !ok {
				t.Fatalf("%s: %s is singular", c.Name, parent)
			}
			w = inv.Mul(w)
		}
		p, q, s, ok := w.Decompose()
		if !ok {
			t.Fatalf("%s: %s does not decompose", c.Name, name)
		}
		return math3d.Transform{Pos: p, Rot: q, Scale: s}
	}
	var joints []*scene3d.Node
	for i, n := range c.Nodes {
		node := scene3d.NewNode(n.Name)
		node.SetLocal(local(c.Rest, n.Name, n.Parent))
		parent := root
		if n.Parent != "" {
			parent = nodes[n.Parent]
		}
		_ = parent.AddChild(node)
		nodes[n.Name] = node
		index[n.Name] = i
		joints = append(joints, node)
	}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		inv, ok := j.WorldMatrix().Inverse()
		if !ok {
			t.Fatalf("joint %s matrix not invertible", j.Name)
		}
		ibms[i] = inv
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("body")
	_ = root.AddChild(meshNode)
	var mesh render3d.Mesh
	var sj [][4]uint16
	var sw []math3d.Vec4
	for _, b := range c.Bones {
		for _, pr := range c.Probes[b] {
			var p [3]float32
			if err := json.Unmarshal(pr[0], &p); err != nil {
				t.Fatal(err)
			}
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: p[0], Y: p[1], Z: p[2]})
			mesh.Normals = append(mesh.Normals, math3d.Vec3{Z: 1})
			sj = append(sj, [4]uint16{uint16(index[b])})
			sw = append(sw, math3d.Vec4{X: 1})
		}
	}
	for i := 0; i+2 < len(mesh.Positions); i += 3 {
		mesh.Indices = append(mesh.Indices, uint32(i), uint32(i+1), uint32(i+2))
	}
	built := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{Object: "char", Node: meshNode, Skin: skin, Parts: []scenemodel.Part{{MeshID: 1, MaterialID: 1, Mesh: mesh, Skin: &scenemodel.PartSkin{Joints: sj, Weights: sw}}}}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"char": root},
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	anim := scenecore4.GLBNodeAnimation{Name: "pose", Times: []float32{0, 1}}
	for _, n := range c.Nodes {
		a, b := local(c.Rest, n.Name, n.Parent), local(c.Pose, n.Name, n.Parent)
		gi := bboneNodeIndex(t, doc, n.Name)
		anim.Channels = append(anim.Channels,
			scenecore2.GLBNodeChannel{Node: gi, Path: "translation", Values: []float32{a.Pos.X, a.Pos.Y, a.Pos.Z, b.Pos.X, b.Pos.Y, b.Pos.Z}},
			scenecore2.GLBNodeChannel{Node: gi, Path: "rotation", Values: []float32{a.Rot.X, a.Rot.Y, a.Rot.Z, a.Rot.W, b.Rot.X, b.Rot.Y, b.Rot.Z, b.Rot.W}})
	}
	glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{anim})
	if err != nil {
		t.Fatalf("AppendGLBAnimations: %v", err)
	}
	return glb
}

func TestSplitBBonesMatchesBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/bbone.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []bboneGoldenCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 8 {
		t.Fatalf("golden holds %d cases", len(cases))
	}
	// The glTF stores float32 transforms, chained over up to four joints.
	const tol = 2e-5
	for i := range cases {
		c := &cases[i]
		t.Run(c.Name, func(t *testing.T) {
			opts := DefaultBBoneOptions()
			opts.Bones, opts.Segments, opts.Handle, opts.FPS = c.Bones, c.Segments, c.Handle, 0
			opts.RollIn, opts.RollOut = c.RollIn, c.RollOut
			for _, f := range []struct {
				dst *float64
				src *float64
			}{{&opts.EaseIn, c.EaseIn}, {&opts.EaseOut, c.EaseOut}, {&opts.ScaleIn, c.ScaleIn}, {&opts.ScaleOut, c.ScaleOut}} {
				if f.src != nil {
					*f.dst = *f.src
				}
			}
			glb := bboneGoldenGLB(t, c)
			out, _, err := SplitBBones(glb, opts)
			if err != nil {
				t.Fatalf("SplitBBones: %v", err)
			}
			verifySkinIBMsIdentity(t, out)
			var worst float64
			for _, pose := range []struct {
				clip string
				segs map[string][][4][4]float64
			}{{"", c.RestSegments}, {"pose", c.PoseSegments}} {
				_, doc := bboneSkinned(t, out, pose.clip, 1)
				for _, b := range c.Bones {
					for k, want := range pose.segs[b] {
						got := doc.Nodes[bboneNodeIndex(t, doc, fmt.Sprintf("%s.bbone.%02d", b, k))].WorldMatrix
						w := bboneGoldenMat(want)
						for e := range 16 {
							d := math.Abs(float64(got[e] - w[e]))
							worst = max(worst, d)
							if d > tol {
								t.Fatalf("%s %q joint %d: got %v, Blender %v", b, pose.clip, k, got, w)
							}
						}
					}
				}
			}

			// Each probe vertex's weight lands on the two joints around the segment Blender maps it to.
			doc, err := gltf.Load(out, nil)
			if err != nil {
				t.Fatal(err)
			}
			prim := doc.Meshes[0].Primitives[0]
			joints := doc.Skins[0].Joints
			v := 0
			for _, b := range c.Bones {
				for _, pr := range c.Probes[b] {
					var mapping [2]float64
					if err := json.Unmarshal(pr[1], &mapping); err != nil {
						t.Fatal(err)
					}
					seg, blend := int(mapping[0]), mapping[1]
					want := map[string]float64{fmt.Sprintf("%s.bbone.%02d", b, seg): 1 - blend, fmt.Sprintf("%s.bbone.%02d", b, seg+1): blend}
					got := map[string]float64{}
					w := prim.Weights0[v]
					for s, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
						if x > 0 {
							got[doc.Nodes[joints[prim.Joints0[v][s]]].Name] += float64(x)
						}
					}
					for name, x := range want {
						if math.Abs(got[name]-x) > 1e-5 {
							t.Fatalf("%s probe %d: weights %v, Blender maps to segment %d blend %g", b, v, got, seg, blend)
						}
					}
					v++
				}
			}
			t.Logf("max matrix error vs Blender %.3g", worst)
		})
	}
}
