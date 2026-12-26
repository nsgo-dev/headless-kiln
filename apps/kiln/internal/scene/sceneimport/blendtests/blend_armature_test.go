package blendtests

import (
	"encoding/json"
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
		}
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

// TestConvertBlendReadsAtRest plays the clips of meshes an armature skins whose modifiers read objects it deforms too (testdata/gen/make_readrest_fixtures.py), and holds each mesh's vertices in the world, morphed and skinned, to Blender's within 1e-4 at every frame: what a modifier after the Armature modifier reads moves with the armature once, what one before it reads twice, and what another armature deforms, or no armature reads, as that has it. In the saved pose, a mesh baked posed reads the others posed.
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
	for _, pose := range []string{sceneimport.PoseRest, sceneimport.PoseCurrent} {
		glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: pose})
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range rep.Dropped {
			// The vertices no group weighs are those of the objects without groups and those at the Boolean's cut.
			if d.Kind != "skin_unweighted" && !bakesPosed(d.Target) {
				t.Errorf("%s: dropped %+v", pose, d)
			}
		}
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		for reader := range want["1"] {
			baked := bakesPosed(reader) && pose == sceneimport.PoseCurrent
			if strings.HasPrefix(reader, "Baked") && pose == sceneimport.PoseRest {
				continue
			}
			t.Run(pose+"/"+reader, func(t *testing.T) {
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
					d := farthest(blender, got)
					if !strings.Contains(reader, "Boolean") {
						d = max(d, farthest(got, blender))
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
	return skinnedPositions(&played, name)
}
