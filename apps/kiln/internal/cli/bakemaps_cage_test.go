package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeTestBoxGLB(t *testing.T, path, name string, half float32, baseColor math3d.Vec4) {
	t.Helper()
	type face struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: half, Y: -half, Z: half}, {X: half, Y: -half, Z: -half}, {X: half, Y: half, Z: -half}, {X: half, Y: half, Z: half}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: half}, {X: -half, Y: half, Z: half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -half, Y: half, Z: half}, {X: half, Y: half, Z: half}, {X: half, Y: half, Z: -half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: half, Y: -half, Z: -half}, {X: half, Y: -half, Z: half}, {X: -half, Y: -half, Z: half}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: half}, {X: half, Y: -half, Z: half}, {X: half, Y: half, Z: half}, {X: -half, Y: half, Z: half}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: -half}, {X: -half, Y: half, Z: -half}, {X: half, Y: half, Z: -half}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for k := range 4 {
			m.Positions = append(m.Positions, f.v[k])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[k])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     0,
				Material:   scenemodel.Material{BaseColor: baseColor, Roughness: 0.5},
				MaterialID: 0,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", path, err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestBakemapsCustomCageLightingAndVColorCLI(t *testing.T) {
	dir := t.TempDir()
	highPath := filepath.Join(dir, "high.glb")
	lowPath := filepath.Join(dir, "low.glb")
	cagePath := filepath.Join(dir, "cage.glb")

	writeTestBoxGLB(t, highPath, "high", 0.56, math3d.Vec4{X: 0.85, Y: 0.25, Z: 0.2, W: 1})
	writeTestBoxGLB(t, lowPath, "low", 0.50, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	writeTestBoxGLB(t, cagePath, "cage", 0.68, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})

	out := filepath.Join(dir, "baked.glb")
	mapsDir := filepath.Join(dir, "maps")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"bakemaps", highPath,
		"-low", lowPath,
		"-cage", cagePath,
		"-o", out,
		"-size", "64",
		"-maps", "world-normal,combined,diffuse-light,shadow,ao",
		"-maps-dir", mapsDir,
		"-ao-samples", "8",
		"-bake-to-vcolor", "combined",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln bakemaps with -cage failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc bakemapsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("expected ok=true, got %+v", doc)
	}
	if !doc.CustomCage || doc.CageInput != cagePath {
		t.Fatalf("expected customCage=true cageInput=%q, got customCage=%v cageInput=%q", cagePath, doc.CustomCage, doc.CageInput)
	}
	if doc.BakeToVColor != "combined" {
		t.Fatalf("expected bakeToVColor=combined, got %q", doc.BakeToVColor)
	}
	if doc.RayHitRate < 0.99 {
		t.Fatalf("expected ~100%% ray hit rate with custom cage, got %.4f", doc.RayHitRate)
	}
	for _, want := range []string{"world-normal", "combined", "diffuse-light", "shadow", "ao"} {
		p, ok := doc.MapFiles[want]
		if !ok {
			t.Errorf("missing map file for %q in %v", want, doc.MapFiles)
			continue
		}
		if _, err := os.Stat(p); err != nil {
			t.Errorf("stat %s: %v", p, err)
		}
	}

	// Reload exported GLB and verify COLOR_0 vertex colors were written.
	reloaded, _, _, err := loadBakeInput(out)
	if err != nil || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload baked glb: err=%v", err)
	}
	foundVCol := false
	for _, d := range reloaded.Built.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.VertexColors) > 0 {
				foundVCol = true
			}
		}
	}
	if !foundVCol {
		t.Fatal("expected COLOR_0 vertex colors in exported baked .glb")
	}

	// Usage validation: -cage without -low and invalid -bake-to-vcolor.
	for _, bad := range [][]string{
		{"bakemaps", "-cage", cagePath, highPath, "-json"},
		{"bakemaps", "-bake-to-vcolor", "invalid", highPath, "-json"},
	} {
		stdout.Reset()
		stderr.Reset()
		if c := Run(bad, nil, &stdout, &stderr); c != ExitUsage {
			t.Errorf("args %v: got exit %d, want ExitUsage (%d)", bad, c, ExitUsage)
		}
	}
}
