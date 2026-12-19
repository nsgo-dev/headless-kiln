package clitests5

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeSkinnedStripGLB writes a strip of n segments up Y skinned to a chain of n joints, row r weighing on joints r-1 and r.
func writeSkinnedStripGLB(t *testing.T, path string, n int) {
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
	for r := 0; r <= n; r++ {
		for c := range 2 {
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
	b.Drawables = []*scenemodel.Drawable{{
		Node: body, Object: "body", Skin: skin,
		Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}, Skin: ps}},
	}}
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
	writeSkinnedStripGLB(t, in, 8)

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
