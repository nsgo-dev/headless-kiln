package clitests6

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const liquidPourScene = `version: 4
name: Pour
layers:
  - name: main
    objects:
      - id: domain
        "y": 0.5
        mesh: box
      - id: liquid
        x: -0.3
        "y": 0.3
        scaleX: 0.4
        scaleY: 0.6
        scaleZ: 1
        mesh: box
      - id: inflow
        x: 0.25
        "y": 0.8
        scaleX: 0.2
        scaleY: 0.2
        scaleZ: 0.2
        mesh: sphere
      - id: rock
        x: 0.25
        "y": 0.15
        scaleX: 0.3
        scaleY: 0.3
        scaleZ: 0.3
        mesh: box
`

// runLiquidsim bakes without a picture unless args ask for one.
func runLiquidsim(t *testing.T, args ...string) cliassemble3.LiquidsimResult {
	t.Helper()
	if !slices.Contains(args, "-sheet") {
		args = append([]string{"-sheet", "none"}, args...)
	}
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"liquidsim", "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("liquidsim exited %d: %s %s", code, stderr, stdout)
	}
	var doc cliassemble3.LiquidsimResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	return doc
}

func TestLiquidsimFlipbookAndParticles(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "pour.scene.yaml")
	clitest2.WriteFile(t, scenePath, liquidPourScene)
	out := filepath.Join(dir, "pour.glb")
	parts := filepath.Join(dir, "particles")
	args := []string{scenePath, "-resolution", "10", "-frames", "6", "-mesh-scale", "1", "-velocity", "0,-0.5,0", "-seed", "3", "-o", out}
	vol := filepath.Join(dir, "vdb")
	doc := runLiquidsim(t, append(args, "-particles", parts, "-volume", vol)...)
	if len(doc.VolumeFiles) != 6 || doc.VolumeFiles[5] != filepath.Join(vol, "pour_0005.vdb") {
		t.Fatalf("level sets %q", doc.VolumeFiles)
	}
	if data, err := os.ReadFile(doc.VolumeFiles[5]); err != nil || !bytes.HasPrefix(data, []byte(" BDV")) || !bytes.Contains(data, []byte("level set")) {
		t.Fatalf("%s is no level set: %v", doc.VolumeFiles[5], err)
	}
	st := doc.Stats
	if st == nil || st.Frames != 6 || len(st.PerFrame) != 6 || doc.Clip != "liquidsim" {
		t.Fatalf("unexpected result %+v", doc)
	}
	if st.Domain != "domain" || strings.Join(st.Liquids, ",") != "liquid" || strings.Join(st.Inflows, ",") != "inflow" || strings.Join(st.Obstacles, ",") != "rock" {
		t.Fatalf("node roles %q %v %v %v", st.Domain, st.Liquids, st.Inflows, st.Obstacles)
	}
	if st.PerFrame[5].Particles <= st.PerFrame[0].Particles {
		t.Fatalf("the inflow added no particles: %d -> %d", st.PerFrame[0].Particles, st.PerFrame[5].Particles)
	}
	if len(doc.ParticleFiles) != 6 {
		t.Fatalf("wrote %d particle files, want 6", len(doc.ParticleFiles))
	}
	ply, err := os.ReadFile(doc.ParticleFiles[5])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(ply, []byte("ply\nformat binary_little_endian 1.0\n")) || !bytes.Contains(ply, []byte("element vertex ")) {
		t.Fatalf("bad PLY header %q", ply[:min(len(ply), 80)])
	}
	head := bytes.Index(ply, []byte("end_header\n")) + len("end_header\n")
	if got, want := len(ply)-head, 24*st.PerFrame[5].Particles; got != want {
		t.Fatalf("PLY body %d bytes, want %d", got, want)
	}

	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	var clip *gltf.Animation
	for i := range g.Animations {
		if g.Animations[i].Name == "liquidsim" {
			clip = &g.Animations[i]
		}
	}
	if clip == nil || len(clip.Channels) != 6 {
		t.Fatalf("want a liquidsim clip with one channel per frame, got %+v", g.Animations)
	}
	for f, ch := range clip.Channels {
		if g.Nodes[ch.TargetNode].Name != "liquid_00"+string(rune('0'+f)) || ch.Path != gltf.PathScale || ch.Interpolation != gltf.InterpolationStep || len(ch.Times) != 6 {
			t.Fatalf("channel %d: node %q path %v interpolation %v keys %d", f, g.Nodes[ch.TargetNode].Name, ch.Path, ch.Interpolation, len(ch.Times))
		}
		for k := range 6 {
			want := float32(0)
			if k == f {
				want = 1
			}
			if ch.Values[3*k] != want {
				t.Fatalf("frame %d node scale at key %d is %v, want %v", f, k, ch.Values[3*k], want)
			}
		}
	}

	again := filepath.Join(dir, "again.glb")
	runLiquidsim(t, append(args[:len(args)-1], again)...)
	raw2, err := os.ReadFile(again)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, raw2) {
		t.Fatal("the same seed baked different bytes")
	}
}

// TestLiquidsimCutsceneMovesTheObstacle holds -anim to moving the rock through the water: it is reported, and the water ends elsewhere than round a rock that stays put.
func TestLiquidsimCutsceneMovesTheObstacle(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "pour.scene.yaml")
	clitest2.WriteFile(t, scenePath, liquidPourScene)
	cut := filepath.Join(dir, "push.cutscene.yaml")
	clitest2.WriteFile(t, cut, "version: 2\nkind: timeline\nscene: pour.scene.yaml\nlength: 500ms\ntracks:\n  - id: push\n    kind: animation\n    target: rock\n    clips:\n      - {start: 0s, duration: 500ms, animation: push.animation.yaml}\n")
	clitest2.WriteFile(t, filepath.Join(dir, "push.animation.yaml"), "type: animation\nversion: 1\nlength: 0.5\ntracks:\n  - property: x\n    keys: [{time: 0, value: 0.25}, {time: 0.5, value: -0.25, interp: linear}]\n")
	bake := func(name string, args ...string) (cliassemble3.LiquidsimResult, []byte) {
		out := filepath.Join(dir, name+".glb")
		doc := runLiquidsim(t, append([]string{scenePath, "-inflow", "none", "-obstacle", "rock", "-resolution", "12", "-frames", "8", "-mesh-scale", "1", "-o", out}, args...)...)
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return doc, raw
	}
	still, rest := bake("still")
	moved, pushed := bake("moved", "-anim", cut)
	if len(still.Stats.Moving) != 0 || still.Moved != "" {
		t.Errorf("without -anim %q moved %v", still.Moved, still.Stats.Moving)
	}
	if strings.Join(moved.Stats.Moving, ",") != "rock" || moved.Moved != cut {
		t.Errorf("-anim moved %v by %q, want the rock by the cutscene", moved.Stats.Moving, moved.Moved)
	}
	if bytes.Equal(rest, pushed) {
		t.Error("the moving rock left the water as the still one does")
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "liquidsim", scenePath, "-anim", cut, "-clip", "walk", "-o", filepath.Join(dir, "x.glb")); code != clicore.ExitUsage {
		t.Errorf("-clip with -anim exited %d, want usage: %s %s", code, stdout, stderr)
	}
}

func TestLiquidsimUsageErrors(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "pour.scene.yaml")
	clitest2.WriteFile(t, scenePath, liquidPourScene)
	for _, args := range [][]string{
		{},
		{scenePath, scenePath},
		{scenePath, "-resolution", "4"},
		{scenePath, "-frames", "0"},
		{scenePath, "-fps", "0"},
		{scenePath, "-viscosity", "-1"},
		{scenePath, "-particle-radius", "9"},
		{scenePath, "-mesh-scale", "0"},
		{scenePath, "-mesh-smoothing", "-1"},
		{scenePath, "-inflow-frames", "-2"},
		{scenePath, "-foam", "-1"},
		{scenePath, "-sheet", "pour.jpg"},
		{scenePath, "-gravity", "0,1"},
		{scenePath, "-velocity", "a,b,c"},
		{scenePath, "-obstacle", "["},
		{scenePath, "-o", filepath.Join(dir, "x.obj")},
	} {
		if code, stdout, stderr := clitest1.RunCapture(t, append([]string{"liquidsim"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("liquidsim %v exited %d, want usage: %s %s", args, code, stdout, stderr)
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "liquidsim", "-json", scenePath, "-domain", "tank", "-o", filepath.Join(dir, "x.glb"))
	if code == clicore.ExitOK || !strings.Contains(stdout, `no node matches -domain`) {
		t.Fatalf("a missing domain exited %d: %s", code, stdout)
	}
}

// TestLiquidsimPicture holds the default call to a picture of six moments beside the GLB, which keeps the rock with -scene.
func TestLiquidsimPicture(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "pour.scene.yaml")
	clitest2.WriteFile(t, scenePath, liquidPourScene)
	out := filepath.Join(dir, "pour.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "liquidsim", "-json", scenePath, "-resolution", "10", "-frames", "8", "-mesh-scale", "1", "-scene", "-device", "cpu", "-o", out)
	if code != clicore.ExitOK {
		t.Fatalf("liquidsim exited %d: %s %s", code, stderr, stdout)
	}
	var doc cliassemble3.LiquidsimResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Sheet != filepath.Join(dir, "pour.png") {
		t.Fatalf("the picture is %q, want pour.png beside the GLB", doc.Sheet)
	}
	f, err := os.Open(doc.Sheet)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if c.Width != 3*640+4 || c.Height != 2*480+2 {
		t.Errorf("the picture is %dx%d, want three tiles by two of 640x480", c.Width, c.Height)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(g.Nodes, func(n gltf.Node) bool { return n.Name == "rock" }) {
		t.Error("-scene left the rock out of the GLB")
	}
}
