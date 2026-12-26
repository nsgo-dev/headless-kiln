package blendtests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendArmatureOptionsMatchBlender converts the second deform fixture in its saved pose and skins each mesh the armature modifier deforms by bone envelopes, by vertex groups and envelopes together, or not at all, as a glTF viewer would, comparing every vertex with where Blender 5.2 puts it in the world within 1e-4 of the mesh's bounding-box diagonal; Blender's exporter writes no envelope weights, so its GLB cannot stand in. The settings a glTF skin cannot hold must be reported.
func TestConvertBlendArmatureOptionsMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/deform2_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	reported := map[string]string{"ArmVolume": "preserves volume", "ArmMulti": "multi-modifier", "ArmLimited": "vertex group \"Root\""}
	for _, d := range rep.Dropped {
		if want, ok := reported[d.Target]; ok && d.Kind == "skin" && strings.Contains(d.Detail, want) {
			delete(reported, d.Target)
		}
	}
	for name, want := range reported {
		t.Errorf("%s: no skin report naming %q", name, want)
	}
	raw, err := os.ReadFile(blendTestdata + "deform/deform2_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Posed map[string][][3]float64 `json:"posed"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ArmEnvelope", "ArmMixed", "ArmNoDeform"} {
		var want []math3d.Vec3
		for _, p := range golden.Posed[name] {
			// Blender's Z up is glTF's Y up.
			want = append(want, math3d.Vec3{X: float32(p[0]), Y: float32(p[2]), Z: float32(-p[1])})
		}
		got := skinnedPositions(doc, name)
		if len(want) == 0 || len(got) == 0 {
			t.Errorf("%s: %d vertices, want %d", name, len(got), len(want))
			continue
		}
		lo, hi := want[0], want[0]
		for _, p := range want {
			lo, hi = lo.Min(p), hi.Max(p)
		}
		tol := 1e-4 * float64(hi.Sub(lo).Len())
		worst := 0.0
		for _, ps := range [2][2][]math3d.Vec3{{got, want}, {want, got}} {
			for _, p := range ps[0] {
				best := math.Inf(1)
				for _, q := range ps[1] {
					best = min(best, float64(p.Sub(q).Len()))
				}
				worst = max(worst, best)
			}
		}
		if worst > tol {
			t.Errorf("%s: a vertex is %g from Blender's, more than %g", name, worst, tol)
		}
	}
}

// skinnedPositions returns the world positions of the vertices of the mesh nodes named name, or name_skin, each skinned by its joints as they are posed.
func skinnedPositions(doc *gltf.Document, name string) []math3d.Vec3 {
	var out []math3d.Vec3
	for _, n := range doc.Nodes {
		if n.Mesh < 0 || strings.TrimSuffix(n.Name, "_skin") != name {
			continue
		}
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			out = append(out, skinnedPrimitive(doc, n, p)...)
		}
	}
	return out
}

// skinnedPrimitive returns the world positions of the vertices of primitive p of node n's mesh, each skinned by its joints as they are posed.
func skinnedPrimitive(doc *gltf.Document, n gltf.Node, p gltf.Primitive) []math3d.Vec3 {
	var out []math3d.Vec3
	for i, pos := range p.Positions {
		if n.Skin < 0 || p.Joints0 == nil {
			out = append(out, n.WorldMatrix.TransformPoint(pos))
			continue
		}
		sk := doc.Skins[n.Skin]
		var q math3d.Vec3
		w := [4]float32{p.Weights0[i].X, p.Weights0[i].Y, p.Weights0[i].Z, p.Weights0[i].W}
		for k := range 4 {
			if w[k] == 0 {
				continue
			}
			j := int(p.Joints0[i][k])
			q = q.Add(doc.Nodes[sk.Joints[j]].WorldMatrix.Mul(sk.InverseBindMatrices[j]).TransformPoint(pos).Scale(w[k]))
		}
		out = append(out, q)
	}
	return out
}

// TestConvertBlendConstraintChainsMatchBlender converts the chain fixture (testdata/gen/make_chains_fixtures.py) in its rest and its saved pose and compares every object's and bone's world matrix with Blender's within 1e-4: at every frame, as the clips Blender plays together put them, and in the saved pose as it stands. IK and Spline IK constraints move their whole chains and the bones below, a leg follows its pole target alone, and objects follow what a constraint reads through a parent, another constraint or a custom space, or their own parent, also in a clip that holds them in one place. A rig under an animated parent whose IK reads only its own bones gets no channels, and only the driver of an influence no clip bakes is reported.
func TestConvertBlendConstraintChainsMatchBlender(t *testing.T) {
	const name = blendTestdata + "deform/actions/chains_b52"
	data, err := os.ReadFile(name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	type place struct {
		World [16]float32
		Bones map[string][16]float32
	}
	var golden struct {
		Saved int
		Plays []struct {
			Clips  []string
			Frames map[string]map[string]place
		}
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	compare := func(what, pose string, doc *gltf.Document, worlds []math3d.Mat4, want map[string]place) {
		t.Helper()
		byName := map[string]math3d.Mat4{}
		for i, n := range doc.Nodes {
			byName[n.Name] = worlds[i]
		}
		// Blender's matrices are rows first and Z up; a joint keeps its bone's own axes, so only its world turns.
		up := math3d.RotateX(-math.Pi / 2)
		down := math3d.RotateX(math.Pi / 2)
		check := func(node string, m [16]float32, joint bool) {
			got, ok := byName[node]
			if !ok {
				t.Errorf("%s: no node %s", what, node)
				return
			}
			w := up.Mul(math3d.Mat4(m).Transpose())
			if !joint {
				w = w.Mul(down)
			}
			if !got.ApproxEqual(w, 1e-4) {
				t.Errorf("%s: %s at %v, Blender %v", what, node, got, w)
			}
		}
		for ob, p := range want {
			// No clip bakes either: the target of Unbaked never moves, and Hand holds a pose, which the rest pose leaves out.
			if ob == "Unbaked" || (ob == "Hand" && pose == sceneimport.PoseRest) {
				continue
			}
			check(ob, p.World, false)
			for bone, m := range p.Bones {
				check(bone, m, true)
			}
		}
	}
	for _, pose := range []string{sceneimport.PoseRest, sceneimport.PoseCurrent} {
		glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: pose})
		if err != nil {
			t.Fatal(err)
		}
		driven := map[string]bool{}
		for _, d := range rep.Dropped {
			if !strings.Contains(d.Detail, "its drivers set") {
				t.Errorf("%s: dropped %+v", pose, d)
			}
			driven[d.Target] = true
		}
		if !driven["Unbaked"] || driven["Follow"] {
			t.Errorf("%s: drivers reported of %v, want Unbaked alone", pose, driven)
		}
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		if pose == sceneimport.PoseCurrent {
			worlds := make([]math3d.Mat4, len(doc.Nodes))
			for i, n := range doc.Nodes {
				worlds[i] = n.WorldMatrix
			}
			compare("saved pose", pose, doc, worlds, golden.Plays[0].Frames[strconv.Itoa(golden.Saved)])
		}
		for _, a := range doc.Animations {
			for _, c := range a.Channels {
				if n := doc.Nodes[c.TargetNode].Name; strings.HasPrefix(n, "Hand") {
					t.Errorf("%s: the clip %s keys %s, which keeps its pose", pose, a.Name, n)
				}
			}
		}
		for _, p := range golden.Plays {
			for f, want := range p.Frames {
				frame, _ := strconv.Atoi(f)
				compare(pose+" pose, "+strings.Join(p.Clips, "+")+" at "+f, pose, doc, playedWorlds(doc, p.Clips, float32(float64(frame)/24)), want)
			}
		}
	}
}

// playedWorlds returns the world matrix of each node of doc with its animations clips all played at time t over its still transforms.
func playedWorlds(doc *gltf.Document, clips []string, t float32) []math3d.Mat4 {
	nodes := slices.Clone(doc.Nodes)
	for _, a := range doc.Animations {
		if !slices.Contains(clips, a.Name) {
			continue
		}
		for i := range a.Channels {
			c := &a.Channels[i]
			if c.TargetNode < 0 {
				continue
			}
			n, s := &nodes[c.TargetNode], c.Sample(t)
			switch c.Path {
			case gltf.PathTranslation:
				n.Translation = s.Translation
			case gltf.PathRotation:
				n.Rotation = s.Rotation
			case gltf.PathScale:
				n.Scale = s.Scale
			}
			n.LocalMatrix = math3d.TRS(n.Translation, n.Rotation, n.Scale)
		}
	}
	out := make([]math3d.Mat4, len(nodes))
	for i := range nodes {
		m := nodes[i].LocalMatrix
		for p := nodes[i].Parent; p >= 0; p = nodes[p].Parent {
			m = nodes[p].LocalMatrix.Mul(m)
		}
		out[i] = m
	}
	return out
}

// TestConvertBlendReadsAtRest plays the clips of meshes an armature skins whose modifiers read objects it deforms too (testdata/gen/make_readrest_fixtures.py), and holds each mesh's vertices in the world, morphed and skinned, to Blender's within 1e-4 at every frame: what a modifier after the Armature modifier reads moves with the armature once, what one before it reads twice, what a bone carries with that bone, and what another armature deforms, or no armature reads, as that has it, while what a Boolean cuts moves as the surface each vertex lies on. In the saved pose, a mesh baked posed reads the others posed.
func TestConvertBlendReadsAtRest(t *testing.T) {
	const name = "../testdata/nodereads/readrest_b52"
	data, err := os.ReadFile(name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float32
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	// A deform modifier after the Armature modifier is reported, and makes -pose current bake the mesh at the saved frame.
	bakesPosed := func(reader string) bool {
		return strings.HasPrefix(reader, "Baked") || reader == "After Nearest Worn" || reader == "After Surface Worn"
	}
	// Where more than what one bone moves, or what it leaves, meets at the cut, kiln cuts what Blender does in another pose: the cut's vertices, 4 at most, are off by up to so much, the cube being 2 wide, and are reported.
	apart := map[string]float64{"After Boolean Pin": 0.2, "After Boolean Hung Pin": 0.33, "After Carve Pin": 0.2, "After Carve Hung Pin": 0.33, "Between Boolean Worn Pin": 0.26, "Half Boolean Worn Pin": 0.15, "Enveloped Boolean Worn": 0.22}
	for _, pose := range []string{sceneimport.PoseRest, sceneimport.PoseCurrent} {
		glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: pose})
		if err != nil {
			t.Fatal(err)
		}
		// The names kiln gives the groups it keeps the skin's weights in stay its own.
		if bytes.Contains(glb, []byte(`\u0000`)) || strings.Contains(fmt.Sprintf("%+v", rep), "\x00") {
			t.Errorf("%s: the name of a group of kiln's own is in the file or its report", pose)
		}
		reported := 0
		approximate := map[string]bool{}
		for _, d := range rep.Dropped {
			if d.Target == "After Join Followed" && strings.Contains(d.Detail, `whose constraint "Child Of" follows a bone`) || d.Target == "After Join Both" && strings.Contains(d.Detail, "deformed by it as well") {
				reported++
				continue
			}
			if strings.Contains(d.Detail, "so the cut is approximate") {
				approximate[d.Target] = true
				continue
			}
			// The vertices no group weighs are those of the objects without groups.
			if d.Kind != "skin_unweighted" && !bakesPosed(d.Target) && d.Target != "Both" {
				t.Errorf("%s: dropped %+v", pose, d)
			}
		}
		if reported != 2 {
			t.Errorf("%s: %d of the readers of what a constraint puts on a bone and what a bone carries and deforms are reported", pose, reported)
		}
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		for reader := range want["1"] {
			if _, ok := apart[reader]; ok != approximate[reader] {
				t.Errorf("%s: %s is reported approximate: %v", pose, reader, approximate[reader])
			}
			baked := bakesPosed(reader) && pose == sceneimport.PoseCurrent
			if strings.HasPrefix(reader, "Baked") && pose == sceneimport.PoseRest {
				continue
			}
			t.Run(pose+"/"+reader, func(t *testing.T) {
				// What rests does not change over time, so the skin alone moves a mesh that reads objects of its own armature after it, or nothing does where it is baked posed.
				if after, ok := strings.CutPrefix(reader, "After "); ok && strings.HasSuffix(after, " Worn") {
					for _, n := range doc.Nodes {
						if n.Mesh < 0 || !framesOf(reader, n.Name) {
							continue
						}
						if (n.Skin < 0) != baked || strings.TrimSuffix(n.Name, "_skin") != reader || len(doc.Meshes[n.Mesh].Primitives[0].Targets) > 0 {
							t.Errorf("node %q draws it, skin %d, %d targets", n.Name, n.Skin, len(doc.Meshes[n.Mesh].Primitives[0].Targets))
						}
					}
				}
				for f := 1; f <= 6; f++ {
					if baked && f != 4 {
						continue
					}
					var blender []math3d.Vec3
					for _, p := range want[strconv.Itoa(f)][reader] {
						blender = append(blender, yUp(p))
					}
					got := playedPositions(doc, reader, float32(f)/24)
					if len(got) == 0 {
						t.Fatal("no vertices")
					}
					d := max(farthest(blender, got), farthest(got, blender))
					if most, ok := apart[reader]; ok {
						// Its own vertices are where Blender has them, and those of the cut hold together.
						points, off := map[[3]int]bool{}, map[[3]int]bool{}
						for _, p := range got {
							k := [3]int{int(math.Round(float64(p.X) * 1e4)), int(math.Round(float64(p.Y) * 1e4)), int(math.Round(float64(p.Z) * 1e4))}
							points[k] = true
							if farthest([]math3d.Vec3{p}, blender) > 1e-4 {
								off[k] = true
							}
						}
						t.Logf("frame %d: the cut is %.3g from Blender's", f, d)
						if len(points) != len(want["1"][reader]) || len(off) > 4 || d > most {
							t.Errorf("frame %d: %d vertices, %d of them not where Blender has one and up to %.3g from it", f, len(points), len(off), d)
						}
						continue
					}
					if d > 1e-4 {
						t.Errorf("frame %d: a vertex is %.3g from Blender's", f, d)
					}
				}
			})
		}
	}
}

// farthest returns the greatest distance of a point of a from the nearest point of b.
func farthest(a, b []math3d.Vec3) float64 {
	worst := 0.0
	for _, p := range a {
		best := math.Inf(1)
		for _, q := range b {
			best = min(best, float64(p.Sub(q).Len()))
		}
		worst = max(worst, best)
	}
	return worst
}

// playedPositions returns the world positions of the vertices of the mesh nodes named name, or name_skin, with every animation of doc played at time t: morphed, then skinned.
func playedPositions(doc *gltf.Document, name string, t float32) []math3d.Vec3 {
	return skinnedPositions(playedDocument(doc, t), name)
}

// playedTriangles returns the world positions of the corners of the triangles that have an area, of the mesh nodes whose names draws takes, with every animation of doc played at time t: morphed, then skinned.
func playedTriangles(doc *gltf.Document, draws func(node string) bool, t float32) []math3d.Vec3 {
	var out []math3d.Vec3
	played := playedDocument(doc, t)
	for _, n := range played.Nodes {
		if n.Mesh < 0 || !draws(n.Name) {
			continue
		}
		for _, p := range played.Meshes[n.Mesh].Primitives {
			ps := skinnedPrimitive(played, n, p)
			for i := 0; i+2 < len(p.Indices); i += 3 {
				a, b, c := ps[p.Indices[i]], ps[p.Indices[i+1]], ps[p.Indices[i+2]]
				if b.Sub(a).Cross(c.Sub(a)).Len() > 1e-8 {
					out = append(out, a, b, c)
				}
			}
		}
	}
	return out
}

// playedDocument returns doc with every animation played at time t: its nodes' world matrices as they are then, and the meshes the animations morph in the shape their weights give.
func playedDocument(doc *gltf.Document, t float32) *gltf.Document {
	var clips []string
	weights := map[int][]float32{}
	for _, a := range doc.Animations {
		clips = append(clips, a.Name)
		for i := range a.Channels {
			if c := &a.Channels[i]; c.Path == gltf.PathWeights {
				weights[c.TargetNode] = c.Sample(t).Weights
			}
		}
	}
	played := *doc
	played.Nodes = slices.Clone(doc.Nodes)
	played.Meshes = slices.Clone(doc.Meshes)
	for i, w := range playedWorlds(doc, clips, t) {
		n := &played.Nodes[i]
		n.WorldMatrix = w
		if n.Mesh < 0 || weights[i] == nil {
			continue
		}
		m := played.Meshes[n.Mesh]
		m.Primitives = slices.Clone(m.Primitives)
		for k := range m.Primitives {
			p := &m.Primitives[k]
			p.Positions = slices.Clone(p.Positions)
			for j, tg := range p.Targets {
				for v := range tg.Positions {
					p.Positions[v] = p.Positions[v].Add(tg.Positions[v].Scale(weights[i][j]))
				}
			}
		}
		n.Mesh = len(played.Meshes)
		played.Meshes = append(played.Meshes, m)
	}
	return &played
}

// TestConvertBlendReconnected plays the clips of meshes whose modifiers connect their vertices anew over the scene's frames (testdata/gen/make_reconnect_fixtures.py), Booleans whose vertices and faces keep their counts, one of them its surface too but not the triangles that cover it, and a Build whose do not, unrigged and rigged, and a Boolean that only lists the vertices of its cut in another order, and holds what glTF draws of each, its triangles that have an area, to Blender's in the world at every frame: their corners within 1e-4, and the surface they cover; the meshes that keep their surface keep their morph targets and skin.
func TestConvertBlendReconnected(t *testing.T) {
	const name = "../testdata/nodereads/reconnect_b52"
	data, err := os.ReadFile(name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile(name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string][][3]float32
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	for _, pose := range []string{sceneimport.PoseRest, sceneimport.PoseCurrent} {
		glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: pose})
		if err != nil {
			t.Fatal(err)
		}
		reported := map[string]bool{}
		for _, d := range rep.Dropped {
			if d.Kind == "skin" && strings.Contains(d.Detail, "a mesh per frame") {
				reported[d.Target] = true
				continue
			}
			t.Errorf("%s: dropped %+v", pose, d)
		}
		if len(reported) != 2 || !reported["Cut Rigged"] || !reported["Built Rigged"] {
			t.Errorf("%s: the lost skins of %v are reported", pose, reported)
		}
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		for mesh := range want["1"] {
			t.Run(pose+"/"+mesh, func(t *testing.T) {
				nodes, skins := 0, 0
				for _, n := range doc.Nodes {
					if n.Mesh >= 0 && framesOf(mesh, n.Name) {
						nodes++
						if n.Skin >= 0 {
							skins++
						}
					}
				}
				if kept := mesh == "Moved" || strings.HasPrefix(mesh, "Slid"); (nodes == 1) != kept {
					t.Errorf("%d nodes draw it", nodes)
				}
				if (skins > 0) != (mesh == "Slid Rigged") {
					t.Errorf("%d nodes that draw it have a skin", skins)
				}
				for f := 1; f <= 6; f++ {
					var blender []math3d.Vec3
					for _, p := range want[strconv.Itoa(f)][mesh] {
						blender = append(blender, yUp(p))
					}
					got := playedTriangles(doc, func(node string) bool { return framesOf(mesh, node) }, float32(f)/24)
					if len(got) == 0 {
						t.Fatalf("frame %d: nothing drawn", f)
					}
					if d := max(farthest(got, blender), farthest(blender, got)); d > 1e-4 {
						t.Errorf("frame %d: a vertex is %.3g from Blender's", f, d)
					}
					if off, a, b := offSurface(got, blender), surfaceArea(got), surfaceArea(blender); off > 0 || math.Abs(a-b) > 1e-3 {
						t.Errorf("frame %d: %d triangles are not on Blender's surface, area %.4g for %.4g", f, off, a, b)
					}
				}
			})
		}
	}
}

// surfaceArea returns the area of triangles ts, three corners each.
func surfaceArea(ts []math3d.Vec3) float64 {
	sum := 0.0
	for i := 0; i+2 < len(ts); i += 3 {
		sum += float64(ts[i+1].Sub(ts[i]).Cross(ts[i+2].Sub(ts[i])).Len()) / 2
	}
	return sum
}

// offSurface returns how many of triangles ts have their middle on none of triangles on: where the triangles it makes with a triangle's sides cover more than that.
func offSurface(ts, on []math3d.Vec3) int {
	off := 0
	for i := 0; i+2 < len(ts); i += 3 {
		q := ts[i].Add(ts[i+1]).Add(ts[i+2]).Scale(1.0 / 3)
		if !slices.ContainsFunc(slices.Collect(slices.Chunk(on, 3)), func(t []math3d.Vec3) bool {
			return surfaceArea([]math3d.Vec3{q, t[0], t[1], q, t[1], t[2], q, t[2], t[0]})-surfaceArea(t) < 1e-5
		}) {
			off++
		}
	}
	return off
}

// framesOf reports whether node is one that draws mesh object name, as itself or at a frame.
func framesOf(name, node string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSuffix(node, "_skin"), name)
	if !ok {
		return false
	}
	_, err := strconv.Atoi(strings.TrimPrefix(rest, " "))
	return rest == "" || rest == " posed" || err == nil
}
