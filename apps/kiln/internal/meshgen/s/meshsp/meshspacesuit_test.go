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

func TestMeshSpacesuitStylesAndValidity(t *testing.T) {
	cases := []struct {
		name      string
		style     string
		accent    string
		visorOpen bool
	}{
		{"eva_orange", "eva", "orange", false},
		{"eva_visor_open", "eva", "blue", true},
		{"locker_red", "locker", "red", false},
		{"heavy_gold", "heavy", "gold", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := msspOptions{
				Style:     tc.style,
				Width:     msspDefaultWidth,
				Depth:     msspDefaultDepth,
				Height:    msspDefaultHeight,
				Accent:    tc.accent,
				VisorOpen: tc.visorOpen,
				Segments:  16,
				Seed:      42,
			}
			built, rep, err := msspBuild(opts)
			if err != nil {
				t.Fatalf("msspBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.style || rep.Accent != tc.accent || rep.VisorOpen != tc.visorOpen {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.Submeshes != 7 {
				t.Fatalf("submeshes = %d, want 7", rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("asset not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 1.5 {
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
					if !msspIsFinite(float64(p.X)) || !msspIsFinite(float64(p.Y)) || !msspIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !msspIsFinite(float64(uv.X)) || !msspIsFinite(float64(uv.Y)) {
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

func TestMeshSpacesuitDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "spacesuit",
			"-style", "locker",
			"-accent", "blue",
			"-width", "1.4",
			"-depth", "1.1",
			"-height", "2.25",
			"-segments", "18",
			"-seed", "77",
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

func TestMeshSpacesuitCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outEVA := filepath.Join(dir, "eva.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "spacesuit",
		"-style", "eva",
		"-accent", "orange",
		"-width", "1.2",
		"-depth", "1.0",
		"-height", "2.1",
		"-visor-open",
		"-segments", "20",
		"-seed", "9",
		"-json",
		"-o", outEVA,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh spacesuit eva exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msspResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outEVA ||
		doc.Style != "eva" || doc.Accent != "orange" || !doc.VisorOpen ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outEVA)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for heavy planetary exosuit.
	outHeavy := filepath.Join(dir, "heavy.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "spacesuit",
		"-style", "heavy",
		"-accent", "gold",
		"-o", outHeavy,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh spacesuit heavy exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outHeavy) || !strings.Contains(plain, "style=heavy") || !strings.Contains(plain, "accent=gold") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}
}

func TestMeshSpacesuitCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "spacesuit"},
		{"gen", "mesh", "spacesuit", "extra.glb", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-accent", "purple", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-depth", "5.0", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-height", "0.5", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-height", "5.0", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-segments", "4", "-o", outPath},
		{"gen", "mesh", "spacesuit", "-segments", "64", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
