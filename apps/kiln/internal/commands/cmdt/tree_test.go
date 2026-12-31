package cmdt

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestTreeCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "oak_a.glb")
	outB := filepath.Join(dir, "oak_b.glb")

	run := func(outPath string) treeResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"tree",
			"-style", "oak",
			"-seed", "42",
			"-height", "6",
			"-wind-colors",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("tree exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc treeResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "tree" || resA.Preset != "oak" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Branches <= 0 || resA.LeafCards <= 0 || resA.BarkTriangles <= 0 || resA.LeafTriangles <= 0 {
		t.Fatalf("expected non-zero tree geometry counts: %+v", resA)
	}
	if resA.Materials != 2 || resA.Meshes != 1 || !resA.HasTangents || !resA.HasWindColors {
		t.Fatalf("expected dual-material tree with tangents and wind colors: %+v", resA)
	}
	if resA.Bounds.Max[1] <= resA.Bounds.Min[1] {
		t.Fatalf("expected valid bounds: %+v", resA.Bounds)
	}
	if resA.Branches != resB.Branches || resA.LeafCards != resB.LeafCards || resA.Bounds != resB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB outputs are not byte-identical")
	}
}

func TestTreeCLIPresetsAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Deadwood preset has 0 leaf cards and 1 material.
	deadPath := filepath.Join(dir, "dead.glb")
	var out, errBuf bytes.Buffer
	code := Run([]string{
		"tree",
		"-style", "dead",
		"-seed", "13",
		"-gnarl", "0.6",
		"-o", deadPath,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("dead tree exited %d: stderr=%s", code, errBuf.String())
	}
	var deadDoc treeResult
	if err := json.Unmarshal(out.Bytes(), &deadDoc); err != nil {
		t.Fatalf("decode dead json: %v", err)
	}
	if !deadDoc.OK || deadDoc.Preset != "dead" || deadDoc.LeafCards != 0 || deadDoc.LeafTriangles != 0 || deadDoc.Materials != 1 {
		t.Fatalf("unexpected dead tree result: %+v", deadDoc)
	}

	// Pine preset with custom overrides.
	pinePath := filepath.Join(dir, "sub", "pine.glb")
	out.Reset()
	errBuf.Reset()
	code = Run([]string{
		"tree",
		"-style", "pine",
		"-seed", "77",
		"-height", "8",
		"-trunk-radius", "0.22",
		"-levels", "2",
		"-branches", "14",
		"-leaf-density", "1.1",
		"-leaf-size", "0.45",
		"-bark-color", "#4c3626",
		"-leaf-color", "#214624",
		"-o", pinePath,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("pine tree exited %d: stderr=%s", code, errBuf.String())
	}
	var pineDoc treeResult
	if err := json.Unmarshal(out.Bytes(), &pineDoc); err != nil {
		t.Fatalf("decode pine json: %v", err)
	}
	if !pineDoc.OK || pineDoc.Preset != "pine" || pineDoc.LeafCards <= 0 || pineDoc.Materials != 2 {
		t.Fatalf("unexpected pine tree result: %+v", pineDoc)
	}
}

// TestPineIsASpruce holds the pine nobody asked to branch to a spruce that stands on the ground, taller than wide, with holes between its needles, in the size, colours and wind weights asked for.
func TestPineIsASpruce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pine.glb")
	var out, errBuf bytes.Buffer
	if code := Run([]string{"tree", "-style", "pine", "-height", "6", "-leaf-color", "#214624", "-wind-colors", "-o", path, "-json"}, bytes.NewReader(nil), &out, &errBuf); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errBuf.String())
	}
	var doc treeResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	b := doc.Bounds
	if h := b.Max[1]; h < 5.7 || h > 6.6 {
		t.Errorf("height %.2f, want about 6", h)
	}
	if b.Min[1] < -0.01 || b.Min[1] > 0.01 {
		t.Errorf("its lowest point is at %.2f, want it on the ground", b.Min[1])
	}
	if wide := b.Max[0] - b.Min[0]; wide > 0.7*b.Max[1] {
		t.Errorf("%.2f wide and %.2f tall, want a spruce", wide, b.Max[1])
	}
	if !doc.HasWindColors || doc.Preset != "pine" || doc.Materials != 2 {
		t.Errorf("unexpected result: %+v", doc)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	masked, phases := false, map[float32]bool{}
	for _, m := range g.Meshes {
		for _, p := range m.Primitives {
			if len(p.Colors0) != len(p.Positions) {
				t.Errorf("%s: %d wind weights for %d vertices", m.Name, len(p.Colors0), len(p.Positions))
			}
			if g.Materials[p.Material].AlphaMode == gltf.AlphaMask {
				masked = true
				for _, c := range p.Colors0 {
					phases[c.Z] = true
				}
			}
		}
	}
	if !masked {
		t.Error("the needles have no holes between them")
	}
	if len(phases) < 20 {
		t.Errorf("%d flutter phases, want the boughs to flutter one by one", len(phases))
	}
}

func TestTreeCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"tree"},
		{"tree", "-o", "bad.obj"},
		{"tree", "extra.yaml", "-o", "tree.glb"},
		{"tree", "-style", "unknown", "-o", "tree.glb"},
		{"tree", "-levels", "5", "-o", "tree.glb"},
		{"tree", "-bark-color", "bad", "-o", "tree.glb"},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
