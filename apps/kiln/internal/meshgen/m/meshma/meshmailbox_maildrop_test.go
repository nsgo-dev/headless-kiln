package meshma

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mmdrTestStyles maps the builder's style names to the mailbox -style values that run them.
var mmdrTestStyles = map[string]string{"pillar": "victorian-pillar", "street": "navy-collection", "japanese": "retro-twin-slot"}

func TestMeshMaildropAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []string{"pillar", "street", "japanese"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "mailbox",
				"-style", mmdrTestStyles[style],
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh mailbox %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mmdrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes != 6 || len(doc.Materials) != 6 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s height too small: boundsMax=%v", style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", style, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mmdrBuild(mmdrOptions{
				Style: style,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mmdrBuild %s: %v", style, err)
			}
			mmdrAssertMeshValid(t, style, built)
		})
	}
}

func TestMeshMaildropDimensionsAndOpenAngle(t *testing.T) {
	built, rep, err := mmdrBuild(mmdrOptions{
		Style:     "street",
		Width:     0.80,
		Depth:     0.64,
		Height:    1.60,
		OpenAngle: 35,
		Seed:      7,
	})
	if err != nil {
		t.Fatalf("mmdrBuild scaled street: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled prop not grounded: %v", rep.BoundsMin)
	}
	if math.Abs(rep.Width-0.80) > 1e-3 || math.Abs(rep.Depth-0.64) > 1e-3 || math.Abs(rep.Height-1.60) > 1e-3 {
		t.Fatalf("expected 0.80x0.64x1.60, got %.4fx%.4fx%.4f", rep.Width, rep.Depth, rep.Height)
	}
	mmdrAssertMeshValid(t, "street-scaled", built)

	// Verify open-angle changes geometry on street chute.
	closedBuilt, _, err := mmdrBuild(mmdrOptions{Style: "street", OpenAngle: 0, Seed: 7})
	if err != nil {
		t.Fatalf("closed street: %v", err)
	}
	openBuilt, _, err := mmdrBuild(mmdrOptions{Style: "street", OpenAngle: 45, Seed: 7})
	if err != nil {
		t.Fatalf("open street: %v", err)
	}
	closedPos := closedBuilt.Drawables[0].Parts[4].Mesh.Positions // chrome handle moves with chute
	openPos := openBuilt.Drawables[0].Parts[4].Mesh.Positions
	moved := false
	for i := range closedPos {
		if math.Abs(float64(closedPos[i].Z-openPos[i].Z)) > 1e-3 {
			moved = true
			break
		}
	}
	if !moved {
		t.Fatalf("expected -open-angle=45 to move street chute handle vertices")
	}
}

func TestMeshMaildropDeterministicOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "mailbox",
			"-style", "retro-twin-slot",
			"-open-angle", "20",
			"-seed", "1234",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh mailbox failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=japanese") || !strings.Contains(stdout.String(), out) {
			t.Fatalf("unexpected text output: %s", stdout.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical deterministic GLB output, got %d vs %d bytes", len(rawA), len(rawB))
	}
}

func TestMeshMaildropUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "mailbox", "-style", "victorian-pillar"}},
		{"positional_arg", []string{"gen", "mesh", "mailbox", "-style", "victorian-pillar", "-o", out, "extra"}},
		{"invalid_style", []string{"gen", "mesh", "mailbox", "-o", out, "-style", "unknown"}},
		{"negative_width", []string{"gen", "mesh", "mailbox", "-style", "victorian-pillar", "-o", out, "-width", "-1"}},
		{"too_small_depth", []string{"gen", "mesh", "mailbox", "-style", "navy-collection", "-o", out, "-depth", "0.05"}},
		{"too_large_height", []string{"gen", "mesh", "mailbox", "-style", "retro-twin-slot", "-o", out, "-height", "99"}},
		{"open_angle_out_of_range", []string{"gen", "mesh", "mailbox", "-style", "victorian-pillar", "-o", out, "-open-angle", "90"}},
		{"mailbox_color", []string{"gen", "mesh", "mailbox", "-style", "navy-collection", "-o", out, "-body-color", "#ff0000"}},
		{"postbox_material", []string{"gen", "mesh", "mailbox", "-style", "retro-twin-slot", "-o", out, "-material", "weathered"}},
		{"depth_on_mailbox_style", []string{"gen", "mesh", "mailbox", "-style", "pillar", "-o", out, "-depth", "0.5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}

func mmdrAssertMeshValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatalf("%s: empty built scene", label)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch", label, part.Material.Name)
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s indices not multiple of 3", label, part.Material.Name)
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s has non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s has non-finite UV %v", label, part.Material.Name, uv)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
		}
	}
}
