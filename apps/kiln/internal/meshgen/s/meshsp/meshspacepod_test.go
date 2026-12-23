package meshsp

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSpacePodStylesAndValidity(t *testing.T) {
	cases := []struct {
		name      string
		style     string
		hatchOpen float64
		thrusters int
	}{
		{"escape_closed", "escape", 0.0, 4},
		{"escape_open", "escape", 0.85, 6},
		{"droppod_closed", "droppod", 0.0, 5},
		{"droppod_deployed", "droppod", 1.0, 5},
		{"capsule_closed", "capsule", 0.0, 4},
		{"capsule_open", "capsule", 0.75, 4},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := mspdOptions{
				Style:     tc.style,
				Width:     2.6,
				Depth:     2.4,
				Height:    3.6,
				HatchOpen: tc.hatchOpen,
				Thrusters: tc.thrusters,
				Segments:  24,
				Seed:      42,
			}
			built, rep, err := mspdBuild(opts)
			if err != nil {
				t.Fatalf("mspdBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Submeshes != 6 {
				t.Fatalf("submeshes = %d, want 6 (hull, trim, heatshield, armor, glass, beacon)", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("asset not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 2.5 {
				t.Fatalf("asset height too small: BoundsMax=%v", rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mspdIsFinite(float64(p.X)) || !mspdIsFinite(float64(p.Y)) || !mspdIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					if !mspdIsFinite(float64(n.X)) || !mspdIsFinite(float64(n.Y)) || !mspdIsFinite(float64(n.Z)) {
						t.Fatalf("non-finite normal %d in %s: %+v", i, part.Material.Name, n)
					}
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mspdIsFinite(float64(uv.X)) || !mspdIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite UV %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshSpacePodDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "spacepod",
			"-style", "droppod",
			"-width", "2.8",
			"-depth", "2.8",
			"-height", "3.8",
			"-hatch-open", "0.4",
			"-thrusters", "5",
			"-segments", "20",
			"-seed", "1337",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshSpacePodCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outEscape := filepath.Join(dir, "escape.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "spacepod",
		"-style", "escape",
		"-width", "2.5",
		"-depth", "2.5",
		"-height", "3.5",
		"-hatch-open", "0.25",
		"-thrusters", "4",
		"-segments", "24",
		"-seed", "7",
		"-json",
		"-o", outEscape,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh spacepod escape exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mspdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outEscape ||
		doc.Style != "escape" || doc.Thrusters != 4 || doc.Segments != 24 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outEscape)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for orbital re-entry capsule.
	outCapsule := filepath.Join(dir, "capsule.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "spacepod",
		"-style", "capsule",
		"-thrusters", "4",
		"-o", outCapsule,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh spacepod capsule exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCapsule) ||
		!strings.Contains(stdout.String(), "style=capsule") ||
		!strings.Contains(stdout.String(), "thrusters=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSpacePodCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "spacepod"},
		{"gen", "mesh", "spacepod", "extra.glb", "-o", outPath},
		{"gen", "mesh", "spacepod", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "spacepod", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "spacepod", "-depth", "20", "-o", outPath},
		{"gen", "mesh", "spacepod", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "spacepod", "-hatch-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "spacepod", "-hatch-open", "1.5", "-o", outPath},
		{"gen", "mesh", "spacepod", "-thrusters", "-1", "-o", outPath},
		{"gen", "mesh", "spacepod", "-thrusters", "9", "-o", outPath},
		{"gen", "mesh", "spacepod", "-segments", "4", "-o", outPath},
		{"gen", "mesh", "spacepod", "-segments", "80", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
