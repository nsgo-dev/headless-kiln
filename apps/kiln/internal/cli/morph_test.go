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

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeMorphTestHeadGLB(t *testing.T, path string, withExistingTarget bool) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("head")
	_ = root.AddChild(n)

	const rings, segs = 16, 20
	const radius, cy = 0.5, 1.0
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		y := math.Cos(phi)
		sinP := math.Sin(phi)
		for s := 0; s < segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			x := sinP * math.Sin(theta)
			z := sinP * math.Cos(theta)
			if math.Abs(x) < 1e-12 {
				x = 0
			}
			pos = append(pos, math3d.Vec3{X: float32(x * radius), Y: float32(cy + y*radius), Z: float32(z * radius)})
			nrm = append(nrm, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}.Norm())
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			a := uint32(r*segs + s)
			b := uint32((r+1)*segs + s)
			c := uint32((r+1)*segs + sNext)
			d := uint32(r*segs + sNext)
			idx = append(idx, a, b, c, a, c, d)
		}
	}

	d := &scenemodel.Drawable{
		Node:   n,
		Object: "head",
		Parts: []scenemodel.Part{{
			Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx},
			MeshID:     1,
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.85, Y: 0.72, Z: 0.62, W: 1}, Roughness: 0.5},
			MaterialID: 1,
		}},
	}
	if withExistingTarget {
		deltas := make([]math3d.Vec3, len(pos))
		deltas[0] = math3d.Vec3{Y: 0.02}
		if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "preexisting", Positions: deltas}}); err != nil {
			t.Fatal(err)
		}
	}

	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"head": n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMorphCLIFacialPackListAuditAndReload(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "head.glb")
	out := filepath.Join(dir, "head-facial.glb")
	writeMorphTestHeadGLB(t, src, true)

	// Generate facial pack with audit and JSON output.
	code, stdout, stderr := runCapture(t, "morph", "-pack", "facial", "-audit", "-o", out, "-json", src)
	if code != ExitOK {
		t.Fatalf("morph -pack facial failed (%d): %s", code, stderr)
	}
	var genRes morphResult
	if err := json.Unmarshal([]byte(stdout), &genRes); err != nil {
		t.Fatalf("unmarshal morph json: %v\n%s", err, stdout)
	}
	if !genRes.OK || genRes.File != out || genRes.Bytes <= 0 {
		t.Fatalf("unexpected morph result: %+v", genRes)
	}
	if len(genRes.Generated) != len(authormorph.FacialMorphNames) {
		t.Fatalf("generated %d targets, want %d", len(genRes.Generated), len(authormorph.FacialMorphNames))
	}
	if genRes.Audit == nil || !genRes.Audit.Passed {
		t.Fatalf("expected passing audit, got %+v", genRes.Audit)
	}
	// Preexisting target + 8 facial targets = 9 total.
	if genRes.Audit.TargetCount != len(authormorph.FacialMorphNames)+1 {
		t.Fatalf("audit target count = %d, want %d", genRes.Audit.TargetCount, len(authormorph.FacialMorphNames)+1)
	}

	// Reload saved GLB via -list and -audit.
	code, stdout, stderr = runCapture(t, "morph", "-list", "-audit", "-json", out)
	if code != ExitOK {
		t.Fatalf("morph -list -audit failed (%d): %s", code, stderr)
	}
	var listRes morphResult
	if err := json.Unmarshal([]byte(stdout), &listRes); err != nil {
		t.Fatalf("unmarshal list json: %v\n%s", err, stdout)
	}
	if !listRes.OK || listRes.Audit == nil || !listRes.Audit.Passed {
		t.Fatalf("reloaded GLB audit failed: %+v", listRes)
	}
	if len(listRes.Targets) != len(authormorph.FacialMorphNames)+1 {
		t.Fatalf("reloaded GLB has %d targets, want %d", len(listRes.Targets), len(authormorph.FacialMorphNames)+1)
	}
	for _, st := range listRes.Targets {
		if !st.Finite || st.AffectedVertices == 0 || st.MaxDelta <= 0 {
			t.Errorf("reloaded target %q has invalid stats: %+v", st.Name, st)
		}
	}

	// Text output smoke test for -list -audit.
	code, stdout, stderr = runCapture(t, "morph", "-list", "-audit", out)
	if code != ExitOK {
		t.Fatalf("morph -list -audit text failed (%d): %s", code, stderr)
	}
	if !strings.Contains(stdout, "blink_l") || !strings.Contains(stdout, "blink_r") || !strings.Contains(stdout, "audit: PASS") {
		t.Fatalf("unexpected text output:\n%s", stdout)
	}
}

func TestMorphCLIDamagePackAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "prop.glb")
	out1 := filepath.Join(dir, "prop-dmg-1.glb")
	out2 := filepath.Join(dir, "prop-dmg-2.glb")
	writeMorphTestHeadGLB(t, src, false)

	code, _, stderr := runCapture(t, "morph", "-pack", "damage", "-seed", "77", "-strength", "0.8", "-o", out1, src)
	if code != ExitOK {
		t.Fatalf("morph damage run 1 failed (%d): %s", code, stderr)
	}
	code, _, stderr = runCapture(t, "morph", "-pack", "damage", "-seed", "77", "-strength", "0.8", "-o", out2, src)
	if code != ExitOK {
		t.Fatalf("morph damage run 2 failed (%d): %s", code, stderr)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("morph -pack damage output GLB is not deterministic across identical runs")
	}

	// Verify explicit -targets works and validates usage errors.
	outCustom := filepath.Join(dir, "prop-custom.glb")
	code, stdout, stderr := runCapture(t, "morph", "-targets", "dent,twist", "-seed", "77", "-o", outCustom, "-json", src)
	if code != ExitOK {
		t.Fatalf("morph -targets failed (%d): %s", code, stderr)
	}
	var res morphResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(res.Generated) != 2 || res.Generated[0] != "dent" || res.Generated[1] != "twist" {
		t.Fatalf("unexpected generated list: %v", res.Generated)
	}

	// Missing action flag -> usage error.
	code, _, _ = runCapture(t, "morph", src)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage when no action flag given, got %d", code)
	}
}
