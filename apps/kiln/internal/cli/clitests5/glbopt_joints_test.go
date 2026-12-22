package clitests5

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeSkinnedStripGLB writes a strip of n segments up Y skinned to a chain of n joints, row r weighing on joints r-1 and r, and with morph a "bulge" morph target that pushes each row out in Z by a row-dependent amount.
func writeSkinnedStripGLB(t *testing.T, path string, n int, morph bool) {
	t.Helper()
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	body := scene3d.NewNode("body")
	body.SetParent(root, false)
	b.Objects["body"] = body
	skin := &scenemodel.Skin{Name: "rig"}
	parent := root
	for i := range n {
		j := scene3d.NewNode(fmt.Sprintf("j%d", i))
		if i > 0 {
			j.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: 1}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
		}
		j.SetParent(parent, false)
		parent = j
		inv, _ := j.WorldMatrix().Inverse()
		skin.Joints = append(skin.Joints, j)
		skin.InverseBind = append(skin.InverseBind, inv)
	}
	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	var delta []math3d.Vec3
	for r := 0; r <= n; r++ {
		for c := range 2 {
			delta = append(delta, math3d.Vec3{X: 0.01 * float32(c), Z: 0.02 * float32(r%5+1)})
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(c), Y: float32(r)})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(c), Y: float32(r) / float32(n)})
			a, bj := max(r-1, 0), min(r, n-1)
			ps.Joints = append(ps.Joints, [4]uint16{uint16(a), uint16(bj)})
			if a == bj {
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
			} else {
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 0.5, Y: 0.5})
			}
		}
	}
	for r := range n {
		v := uint32(2 * r)
		m.Indices = append(m.Indices, v, v+1, v+2, v+2, v+1, v+3)
	}
	d := &scenemodel.Drawable{
		Node: body, Object: "body", Skin: skin,
		Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}, Skin: ps}},
	}
	if morph {
		if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "bulge", Positions: delta}}); err != nil {
			t.Fatal(err)
		}
	}
	b.Drawables = []*scenemodel.Drawable{d}
	out, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export skinned GLB: %v", err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGLBOptCLIMaxJoints(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "strip.glb")
	writeSkinnedStripGLB(t, in, 8, false)

	run := func(out string, extra ...string) climesh.GlboptResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := append([]string{"glbopt", in, "-o", out, "-json"}, extra...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc climesh.GlboptResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}

	def := filepath.Join(dir, "default.glb")
	wide := filepath.Join(dir, "wide.glb")
	run(def)
	if doc := run(wide, "-max-joints", "64"); doc.SkinsSplit != 0 {
		t.Fatalf("-max-joints 64 split %d skins, want 0", doc.SkinsSplit)
	}
	defBytes, _ := os.ReadFile(def)
	wideBytes, _ := os.ReadFile(wide)
	if !bytes.Equal(defBytes, wideBytes) {
		t.Fatal("-max-joints above the skin's joint count must leave the output byte-identical")
	}

	split := filepath.Join(dir, "split.glb")
	doc := run(split, "-max-joints", "3")
	if doc.SkinsSplit != 1 || doc.JointPalettes < 3 || doc.TrianglesAfter != 16 || len(doc.UnboundJoints) != 0 {
		t.Fatalf("report skinsSplit=%d jointPalettes=%d tris=%d unbound=%v", doc.SkinsSplit, doc.JointPalettes, doc.TrianglesAfter, doc.UnboundJoints)
	}
	data, _ := os.ReadFile(split)
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Skins) != doc.JointPalettes {
		t.Fatalf("file has %d skins, want %d", len(g.Skins), doc.JointPalettes)
	}
	tris := 0
	for _, n := range g.Nodes {
		if n.Mesh < 0 {
			continue
		}
		if n.Skin < 0 {
			t.Fatalf("node %q lost its skin", n.Name)
		}
		nj := len(g.Skins[n.Skin].Joints)
		if nj > 3 {
			t.Fatalf("skin of %q has %d joints, want <= 3", n.Name, nj)
		}
		for _, p := range g.Meshes[n.Mesh].Primitives {
			tris += len(p.Indices) / 3
			for _, js := range p.Joints0 {
				for _, j := range js {
					if int(j) >= nj {
						t.Fatalf("node %q JOINTS_0 %d outside its %d-joint skin", n.Name, j, nj)
					}
				}
			}
		}
	}
	if tris != 16 {
		t.Fatalf("file has %d triangles, want 16", tris)
	}

	again := filepath.Join(dir, "again.glb")
	run(again, "-max-joints", "3")
	againBytes, _ := os.ReadFile(again)
	if !bytes.Equal(data, againBytes) {
		t.Fatal("-max-joints output differs between runs")
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"glbopt", in, "-o", filepath.Join(dir, "x.glb"), "-max-joints", "1"}, nil, &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("-max-joints 1 must fail on two-joint triangles")
	}
	if code := cliassetgraph.Run([]string{"glbopt", in, "-max-joints", "-1"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("-max-joints -1 exit=%d, want %d", code, clicore.ExitUsage)
	}
}

// posedGLBTriangles skins every triangle of doc on the CPU with NSGo Game's render3d.SkinVertex, after rotating each joint j<i> of an n-joint chain by angle(i) about Z and blending each primitive's morph targets at morphWeight. The joints are found through anim3d.NewRigAllSkins, as Kiln loads a model with several skins, and every triangle is keyed by its rest corners, rotated to start at the smallest so the key survives reordering and keeps the winding.
func posedGLBTriangles(t *testing.T, doc *gltf.Document, n int, angle func(int) float32, morphWeight float32) map[string][3]math3d.Vec3 {
	t.Helper()
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatalf("NewRigAllSkins: %v", err)
	}
	pose := rig.RestPose()
	if len(pose.Joints) != len(doc.Nodes) {
		t.Fatalf("rig has %d joints for %d nodes", len(pose.Joints), len(doc.Nodes))
	}
	for i := range n {
		idx, ok := rig.BoneIndex(fmt.Sprintf("j%d", i))
		if !ok {
			t.Fatalf("rig has no bone j%d", i)
		}
		pose.Joints[idx].Rot = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, angle(i)).Mul(pose.Joints[idx].Rot)
	}
	world := make([]math3d.Mat4, len(pose.Joints))
	done := make([]bool, len(pose.Joints))
	var worldOf func(int) math3d.Mat4
	worldOf = func(i int) math3d.Mat4 {
		if !done[i] {
			world[i] = pose.Joints[i].ToMat4()
			if p := rig.Parent(i); p >= 0 {
				world[i] = worldOf(p).Mul(world[i])
			}
			done[i] = true
		}
		return world[i]
	}
	out := map[string][3]math3d.Vec3{}
	for _, node := range doc.Nodes {
		if node.Mesh < 0 {
			continue
		}
		if node.Skin < 0 {
			t.Fatalf("node %q draws without a skin", node.Name)
		}
		sk := doc.Skins[node.Skin]
		jm := make([]math3d.Mat4, len(sk.Joints))
		for k, j := range sk.Joints {
			jm[k] = worldOf(j).Mul(sk.InverseBindMatrices[k])
		}
		for _, p := range doc.Meshes[node.Mesh].Primitives {
			for tri := range len(p.Indices) / 3 {
				var rest, posed [3]math3d.Vec3
				for c := range 3 {
					v := p.Indices[3*tri+c]
					pos := p.Positions[v]
					rest[c] = pos
					for _, mt := range p.Targets {
						pos = pos.Add(mt.Positions[v].Scale(morphWeight))
					}
					posed[c], _ = render3d.SkinVertex(pos, math3d.Vec3{}, p.Joints0[v], p.Weights0[v], jm)
				}
				start := 0
				for c := 1; c < 3; c++ {
					if fmt.Sprint(rest[c]) < fmt.Sprint(rest[start]) {
						start = c
					}
				}
				key := fmt.Sprint(rest[start], rest[(start+1)%3], rest[(start+2)%3])
				if _, dup := out[key]; dup {
					t.Fatalf("triangle %s drawn twice", key)
				}
				out[key] = [3]math3d.Vec3{posed[start], posed[(start+1)%3], posed[(start+2)%3]}
			}
		}
	}
	return out
}

// isAncestorOrSelf reports whether node i of doc is node anc of ancDoc, matched by name, or lies under it.
func isAncestorOrSelf(doc *gltf.Document, anc int, ancDoc *gltf.Document, i int) bool {
	if anc < 0 {
		return false
	}
	for ; i >= 0; i = doc.Nodes[i].Parent {
		if doc.Nodes[i].Name == ancDoc.Nodes[anc].Name {
			return true
		}
	}
	return false
}

// TestGLBOptCLIMaxJointsKeepsPoseAndMorphs splits a 40-joint skinned strip with a morph target under -max-joints 16 and checks that the per-skin joint limit of kiln check -max-skin-joints then passes, that every draw references at most 16 joints of a skin binding them as the source does, that triangles are conserved and vertices only duplicated across draws, that the morph target and material survive on every draw, and that posing the split file at several frames puts every vertex where it puts the source's.
func TestGLBOptCLIMaxJointsKeepsPoseAndMorphs(t *testing.T) {
	const joints, maxJoints = 40, 16
	dir := t.TempDir()
	in, out := filepath.Join(dir, "strip.glb"), filepath.Join(dir, "split.glb")
	writeSkinnedStripGLB(t, in, joints, true)

	budget := func(path string) authorglb.GLBBudgetReport {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := authorglb.MeasureGLBBudget(data)
		if err != nil {
			t.Fatal(err)
		}
		authorglb.CheckGLBBudget(&rep, authorglb.GLBBudgetLimits{MaxBones: maxJoints})
		return rep
	}
	if rep := budget(in); rep.Pass || len(rep.Violations) != 1 || rep.Violations[0].Metric != "max_skin_joints" {
		t.Fatalf("source budget pass=%v violations=%v, want the joint limit reported", rep.Pass, rep.Violations)
	}

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"glbopt", in, "-o", out, "-json", "-max-joints", fmt.Sprint(maxJoints)}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("glbopt exit=%d stderr=%s", code, stderr.String())
	}
	var res climesh.GlboptResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.SkinsSplit != 1 || res.JointPalettes != 3 || len(res.UnboundJoints) != 0 {
		t.Fatalf("skinsSplit=%d jointPalettes=%d unbound=%v, want one skin in 3 palettes", res.SkinsSplit, res.JointPalettes, res.UnboundJoints)
	}
	if rep := budget(out); !rep.Pass || rep.MaxSkinJoints > maxJoints {
		t.Fatalf("split budget pass=%v maxSkinJoints=%d violations=%v", rep.Pass, rep.MaxSkinJoints, rep.Violations)
	}

	src, dst := clitest2.LoadGLBDoc(t, in), clitest2.LoadGLBDoc(t, out)
	srcSkin := src.Skins[0]
	srcIBM := map[string]math3d.Mat4{}
	for k, j := range srcSkin.Joints {
		srcIBM[src.Nodes[j].Name] = srcSkin.InverseBindMatrices[k]
	}
	nodeName := func(doc *gltf.Document, i int) string {
		if i < 0 {
			return ""
		}
		return doc.Nodes[i].Name
	}
	var srcBody gltf.Node
	for _, n := range src.Nodes {
		if n.Mesh >= 0 {
			srcBody = n
		}
	}
	var names []string
	seen := map[math3d.Vec3]int{}
	draws, tris := 0, 0
	for _, n := range dst.Nodes {
		if n.Mesh < 0 {
			continue
		}
		names = append(names, n.Name)
		if nodeName(dst, n.Parent) != nodeName(src, srcBody.Parent) || n.Translation != srcBody.Translation || n.Rotation != srcBody.Rotation || n.Scale != srcBody.Scale {
			t.Fatalf("node %q is not beside the source node with its transform", n.Name)
		}
		sk := dst.Skins[n.Skin]
		if len(sk.Joints) > maxJoints {
			t.Fatalf("skin of %q has %d joints, want <= %d", n.Name, len(sk.Joints), maxJoints)
		}
		// NSGo Game's exporter writes each skin's skeleton as the closest common root of its own joints (scenemodel/export_glb.go skeletonRootIndex) and scenemodel.Skin cannot name another, so a palette's root may sit below the source's; glTF allows any common root, and skinning does not read it.
		if sk.Skeleton < 0 || !isAncestorOrSelf(dst, srcSkin.Skeleton, src, sk.Skeleton) {
			t.Fatalf("skin of %q has skeleton %q, want the source's %q or a joint under it", n.Name, nodeName(dst, sk.Skeleton), nodeName(src, srcSkin.Skeleton))
		}
		for k, j := range sk.Joints {
			want, ok := srcIBM[dst.Nodes[j].Name]
			if !ok || sk.InverseBindMatrices[k] != want {
				t.Fatalf("skin of %q binds joint %q unlike the source", n.Name, dst.Nodes[j].Name)
			}
			if !isAncestorOrSelf(dst, sk.Skeleton, dst, j) {
				t.Fatalf("skin of %q has joint %q outside its skeleton %q", n.Name, dst.Nodes[j].Name, nodeName(dst, sk.Skeleton))
			}
		}
		mesh := dst.Meshes[n.Mesh]
		if !slices.Equal(mesh.TargetNames(), []string{"bulge"}) {
			t.Fatalf("mesh of %q has morph targets %v, want [bulge]", n.Name, mesh.TargetNames())
		}
		for _, p := range mesh.Primitives {
			draws++
			tris += len(p.Indices) / 3
			if len(p.Targets) != 1 || len(p.Targets[0].Positions) != len(p.Positions) || p.Material != 0 || len(p.Normals) != len(p.Positions) || len(p.TexCoords0) != len(p.Positions) {
				t.Fatalf("draw of %q lost its morph target, material or attributes", n.Name)
			}
			used := map[uint16]bool{}
			inDraw := map[math3d.Vec3]bool{}
			for v, js := range p.Joints0 {
				w := p.Weights0[v]
				for s, ws := range [4]float32{w.X, w.Y, w.Z, w.W} {
					if ws != 0 {
						used[js[s]] = true
					}
				}
				if inDraw[p.Positions[v]] {
					t.Fatalf("draw of %q holds vertex %v twice", n.Name, p.Positions[v])
				}
				inDraw[p.Positions[v]] = true
				seen[p.Positions[v]]++
			}
			if len(used) > maxJoints {
				t.Fatalf("draw of %q references %d joints, want <= %d", n.Name, len(used), maxJoints)
			}
		}
	}
	if want := []string{"body", "body_1", "body_2"}; !slices.Equal(names, want) || draws != 3 {
		t.Fatalf("drawing nodes %v with %d draws, want %v with one draw each", names, draws, want)
	}
	if tris != 2*joints || len(seen) != 2*(joints+1) {
		t.Fatalf("split draws %d triangles over %d distinct vertices, want %d over %d", tris, len(seen), 2*joints, 2*(joints+1))
	}

	for f := range 4 {
		angle := func(i int) float32 { return 0.04 * float32(f+1) * float32(i%7-3) }
		weight := 0.3 * float32(f)
		want, got := posedGLBTriangles(t, src, joints, angle, weight), posedGLBTriangles(t, dst, joints, angle, weight)
		if len(got) != len(want) {
			t.Fatalf("frame %d: %d triangles posed, want %d", f, len(got), len(want))
		}
		for key, w := range want {
			g, ok := got[key]
			if !ok {
				t.Fatalf("frame %d: triangle %s missing after the split", f, key)
			}
			for c := range 3 {
				if d := g[c].Sub(w[c]).Len(); d > 1e-4 || math.IsNaN(float64(d)) {
					t.Fatalf("frame %d: triangle %s corner %d posed at %v, want %v (|d|=%g)", f, key, c, g[c], w[c], d)
				}
			}
		}
	}
}
