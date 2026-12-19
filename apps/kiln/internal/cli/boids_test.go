package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneboids"
)

// writeBoidAgentGLB writes a body with a "wing" child whose flap clip rotates it about Z over one second.
func writeBoidAgentGLB(t *testing.T, dir string) string {
	t.Helper()
	box := func(name string, x float32) (*scene3d.Node, *scenemodel.Drawable, uint32) {
		n := scene3d.NewNode(name)
		n.SetPosition(math3d.Vec3{X: x})
		verts := []math3d.Vec3{{X: -0.1, Z: -0.2}, {X: 0.1, Z: -0.2}, {X: 0.1, Z: 0.2}, {X: -0.1, Z: 0.2}, {Y: 0.1}}
		id := uint32(1)
		if x != 0 {
			id = 2
		}
		return n, &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{
			Mesh:   render3d.Mesh{Positions: verts, Indices: []uint32{0, 2, 1, 0, 3, 2, 0, 1, 4, 1, 2, 4, 2, 3, 4, 3, 0, 4}},
			MeshID: id, MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.3, Y: 0.3, Z: 0.3, W: 1}},
		}}}, id
	}
	root := scene3d.NewNode("main")
	body, bd, _ := box("body", 0)
	wing, wd, _ := box("wing", 0.2)
	_ = root.AddChild(body)
	_ = body.AddChild(wing)
	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"body": body},
		Drawables: []*scenemodel.Drawable{bd, wd}, Meshes: 2, Materials: 1,
	}
	times := []float32{0, 0.5, 1}
	rots := []math3d.Quat{math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.6), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, -0.6), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.6)}
	glb, _, err := sceneexportglb.ExportGLB(built, []scenemodel.GLBAnimation{{Name: "flap", Times: times, Channels: []scenemodel.GLBChannel{{Node: wing, Path: scenemodel.GLBPathRotation, Rotations: rots}}}})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "bird.glb")
	if err := os.WriteFile(p, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func runBoids(t *testing.T, want int, args ...string) (boidsResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"boids"}, args...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("boids %v exited %d, want %d: stderr=%s stdout=%s", args, code, want, errBuf.String(), out.String())
	}
	var doc boidsResult
	if want != ExitUsage {
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
	}
	return doc, errBuf.String()
}

func TestBoidsCLIAnimatedAgentAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	agent := writeBoidAgentGLB(t, dir)
	wall := writeTestOBJ(t, dir, "wall.obj", "v 6 -50 -50\nv 6 50 -50\nv 6 50 50\nv 6 -50 50\nf 1 2 3\nf 1 3 4\n")
	bake := func(name string, extra ...string) (boidsResult, []byte, []byte) {
		out := filepath.Join(dir, name+".glb")
		args := append([]string{"-agent", agent, "-world", wall, "-count", "5", "-frames", "36", "-seed", "3",
			"-rules", "avoid_collision,separate,goal:0.8,flock", "-goal", "12,2,0", "-o", out, "-json"}, extra...)
		doc, _ := runBoids(t, ExitOK, args...)
		glb, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := os.ReadFile(filepath.Join(dir, name+".boids.json"))
		if err != nil {
			t.Fatal(err)
		}
		return doc, glb, rep
	}
	a, glbA, repA := bake("a")
	_, glbB, repB := bake("b")
	if !bytes.Equal(glbA, glbB) {
		t.Fatal("two bakes with the same seed wrote different .glb bytes")
	}
	if !bytes.Equal(bytes.ReplaceAll(repA, []byte("a.glb"), []byte("b.glb")), repB) {
		t.Fatal("two bakes with the same seed wrote different reports")
	}
	if !a.OK || a.Stats.Count != 5 || a.Export.AgentClip != "flap" || a.Export.AgentChannels != 1 || a.Export.AgentChannelsSkipped != 0 {
		t.Fatalf("unexpected result: %+v", a)
	}

	doc, err := gltf.Load(glbA, nil)
	if err != nil {
		t.Fatal(err)
	}
	var clip *gltf.Animation
	for i := range doc.Animations {
		if doc.Animations[i].Name == sceneboids.BoidsClipName {
			clip = &doc.Animations[i]
		}
	}
	if clip == nil || len(clip.Channels) != 5*3 {
		t.Fatalf("want a boids clip with 15 channels, got %+v", clip)
	}
	wings := map[float32]bool{}
	for _, ch := range clip.Channels {
		n := doc.Nodes[ch.TargetNode]
		switch {
		case ch.Path == gltf.PathTranslation:
			for k := 0; k < len(ch.Times); k++ {
				if x := ch.Values[3*k]; x >= 6 {
					t.Fatalf("boid %s crossed the wall at key %d: x=%v", n.Name, k, x)
				}
			}
		case n.Name == "wing":
			wings[ch.Values[2]] = true
		}
	}
	if len(wings) < 4 {
		t.Fatalf("each boid's flap should start at its own phase, got %d distinct starts", len(wings))
	}

	d, glbD, _ := bake("d", "-decimate", "0.01", "-decimate-rot", "1")
	if d.Keyframes >= d.OriginalKeyframes || len(glbD) >= len(glbA) {
		t.Fatalf("decimation kept %d of %d keyframes (%d vs %d bytes)", d.Keyframes, d.OriginalKeyframes, len(glbD), len(glbA))
	}
}

func TestBoidsCLIGoalNode(t *testing.T) {
	dir := t.TempDir()
	agent := writeTestOBJ(t, dir, "fish.obj", testCrateOBJ)
	root := scene3d.NewNode("main")
	perch := scene3d.NewNode("perch")
	perch.SetPosition(math3d.Vec3{X: 15, Y: 3})
	_ = root.AddChild(perch)
	built := &scenemodel.Built{
		Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"perch": perch},
		Drawables: []*scenemodel.Drawable{{Node: perch, Object: "perch", Parts: []scenemodel.Part{{
			Mesh:   render3d.Mesh{Positions: []math3d.Vec3{{X: -0.5}, {X: 0.5}, {Y: 0.5}}, Indices: []uint32{0, 1, 2}},
			MeshID: 1, MaterialID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}},
		}}}}, Meshes: 1, Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	world := filepath.Join(dir, "world.glb")
	if err := os.WriteFile(world, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := runBoids(t, ExitOK, "-agent", agent, "-world", world, "-include-world", "-count", "4", "-frames", "48",
		"-rules", "separate,goal", "-goal", "perch", "-o", filepath.Join(dir, "school.glb"), "-json")
	if len(doc.Goal) != 1 || doc.Goal[0] != [3]float64{15, 3, 0} {
		t.Fatalf("goal node resolved to %v", doc.Goal)
	}
	if doc.Stats.EndCentroid[0] < 5 {
		t.Fatalf("school should head for the perch, centroid %v", doc.Stats.EndCentroid)
	}
	if doc.Export.AgentClip != "" {
		t.Fatalf("an .obj agent has no clip, got %q", doc.Export.AgentClip)
	}
}

func TestBoidsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	agent := writeTestOBJ(t, dir, "fish.obj", testCrateOBJ)
	out := filepath.Join(dir, "o.glb")
	for _, args := range [][]string{
		{"-o", out},
		{"-agent", agent},
		{"-agent", agent, "-o", filepath.Join(dir, "o.gltf")},
		{"-agent", agent, "-o", out, "extra"},
		{"-agent", agent, "-o", out, "-count", "0"},
		{"-agent", agent, "-o", out, "-frames", "0"},
		{"-agent", agent, "-o", out, "-fps", "0"},
		{"-agent", agent, "-o", out, "-rules", "flock:x"},
		{"-agent", agent, "-o", out, "-rules", "fight"},
		{"-agent", agent, "-o", out, "-rules", "flock,flock"},
		{"-agent", agent, "-o", out, "-rules", "goal"},
		{"-agent", agent, "-o", out, "-rules", "avoid"},
		{"-agent", agent, "-o", out, "-rules", "goal", "-goal", "perch"},
		{"-agent", agent, "-o", out, "-eval", "vote"},
		{"-agent", agent, "-o", out, "-forward", "+y"},
		{"-agent", agent, "-o", out, "-pitch", "2"},
		{"-agent", agent, "-o", out, "-spawn", "1,2"},
		{"-agent", agent, "-o", out, "-report", filepath.Join(dir, "r.txt")},
		{"-agent", agent, "-o", out, "-decimate", "-1"},
	} {
		runBoids(t, ExitUsage, args...)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a usage error must not write %s", out)
	}
}
