package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

// writeClothTestBallGLB writes a closed UV ball of radius 0.3 at the origin.
func writeClothTestBallGLB(t *testing.T, path string) {
	t.Helper()
	const rings, segs, r = 6, 8, 0.3
	verts := []math3d.Vec3{{Y: r}}
	for i := 1; i < rings; i++ {
		th := math.Pi * float64(i) / rings
		for j := range segs {
			ph := 2 * math.Pi * float64(j) / segs
			verts = append(verts, math3d.Vec3{X: float32(r * math.Sin(th) * math.Cos(ph)), Y: float32(r * math.Cos(th)), Z: float32(r * math.Sin(th) * math.Sin(ph))})
		}
	}
	south := uint32(len(verts))
	verts = append(verts, math3d.Vec3{Y: -r})
	ring := func(i, j int) uint32 { return uint32(1 + (i-1)*segs + j%segs) }
	var idx []uint32
	for j := range segs {
		idx = append(idx, 0, ring(1, j+1), ring(1, j), south, ring(rings-1, j), ring(rings-1, j+1))
	}
	for i := 1; i < rings-1; i++ {
		for j := range segs {
			a, b, c, d := ring(i, j), ring(i, j+1), ring(i+1, j), ring(i+1, j+1)
			idx = append(idx, a, b, d, a, d, c)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ball")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ball": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "ball", Parts: []scenemodel.Part{{
			Mesh: render3d.Mesh{Positions: verts, Indices: idx}, MeshID: 1, MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1}, Roughness: 0.6},
		}}}},
		Meshes: 1, Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export ball: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func runClothSimJSON(t *testing.T, args ...string) clothSimResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(append([]string{"clothsim"}, append(args, "-json")...), strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("clothsim %v exit %d: %s %s", args, code, stderr.String(), stdout.String())
	}
	var doc clothSimResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return doc
}

func TestClothSimCLIPressureInflatesBall(t *testing.T) {
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	writeClothTestBallGLB(t, ball)
	common := []string{ball, "-pin", "none", "-gravity", "0", "-turbulence", "0", "-stiffness", "0.3", "-frames", "12"}
	doc := runClothSimJSON(t, append(common, "-pressure", "2", "-internal-springs", "-o", filepath.Join(dir, "a.glb"))...)
	p := doc.Stats.Pressure
	if p == nil || !p.Closed || p.FinalVolume < p.RestVolume*1.05 || doc.Stats.InternalSprings == 0 {
		t.Fatalf("want a closed ball inflated with internal springs, got %+v", doc.Stats)
	}
	// -pressure-factor is -pressure-scale under Blender's Python name.
	a := runClothSimJSON(t, append(common, "-pressure", "2", "-pressure-scale", "0.5", "-o", filepath.Join(dir, "b.glb"))...)
	b := runClothSimJSON(t, append(common, "-pressure", "2", "-pressure-factor", "0.5", "-o", filepath.Join(dir, "c.glb"))...)
	if a.Stats.Pressure.FinalVolume != b.Stats.Pressure.FinalVolume {
		t.Fatalf("-pressure-scale and -pressure-factor differ: %v vs %v", a.Stats.Pressure.FinalVolume, b.Stats.Pressure.FinalVolume)
	}
}

func TestClothSimCLIWithoutPressureFlagsIsUnchanged(t *testing.T) {
	dir := t.TempDir()
	// The output stem names the mesh node, so both runs write cloth.glb.
	plain, zero := filepath.Join(dir, "a", "cloth.glb"), filepath.Join(dir, "b", "cloth.glb")
	base := []string{"-preset", "flag", "-res", "6,4", "-frames", "6", "-wind", "3,0,0.5"}
	doc := runClothSimJSON(t, append(base, "-o", plain)...)
	if doc.Stats.Pressure != nil || doc.Stats.InternalSprings != 0 {
		t.Fatalf("plain clothsim reports pressure: %+v", doc.Stats)
	}
	runClothSimJSON(t, append(base, "-pressure", "4", "-pressure-scale", "0", "-shrink-min", "0", "-o", zero)...)
	a, _ := os.ReadFile(plain)
	b, _ := os.ReadFile(zero)
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatal("zero pressure scale changed the cloth")
	}
}

func TestClothSimCLIPressureUsageErrors(t *testing.T) {
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	writeClothTestBallGLB(t, ball)
	out := filepath.Join(dir, "out.glb")
	for _, args := range [][]string{
		{ball, "-pressure-scale", "1", "-pressure-factor", "1"},
		{ball, "-pressure-scale", "-1"},
		{ball, "-target-volume", "-0.1"},
		{"-pressure-vgroup", "color:r"},
		{ball, "-pressure-vgroup", "color:q"},
		{ball, "-pressure-vgroup", "group:top"},
		{ball, "-internal-spring-max-length", "0.2"},
		{ball, "-internal-springs", "-internal-spring-max-diversion", "90"},
		{ball, "-internal-springs", "-internal-spring-max-length", "-1"},
		{ball, "-shrink-min", "1"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append(append([]string{"clothsim"}, args...), "-o", out), strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage; %s", args, code, stderr.String())
		}
	}
}
