package meshte

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshFieldTentStylesAndValidity(t *testing.T) {
	cases := []struct {
		style          string
		width          float64
		depth          float64
		height         float64
		wantMinSubmesh int
	}{
		{"military", 5.2, 8.4, 3.4, 8},
		{"medical", 6.2, 9.6, 3.2, 8},
		{"pavilion", 5.4, 5.4, 4.6, 8},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := mfldtOptions{
				Style:    tc.style,
				Width:    tc.width,
				Depth:    tc.depth,
				Height:   tc.height,
				Open:     true,
				Material: "auto",
				Seed:     42,
			}
			built, rep, err := mfldtBuild(opts)
			if err != nil {
				t.Fatalf("mfldtBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if !rep.Open {
				t.Fatalf("expected open=true")
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.wantMinSubmesh, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("tent not grounded at y=0: BoundsMin=%v", rep.BoundsMin)
			}

			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-tc.width) > 1e-2 || math.Abs(gotH-tc.height) > 1e-2 || math.Abs(gotD-tc.depth) > 1e-2 {
				t.Fatalf("bounds size = (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)", gotW, gotH, gotD, tc.width, tc.height, tc.depth)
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
					if !mfldtIsFinite(float64(p.X)) || !mfldtIsFinite(float64(p.Y)) || !mfldtIsFinite(float64(p.Z)) {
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
					if !mfldtIsFinite(float64(uv.X)) || !mfldtIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite uv %d in %s: %+v", i, part.Material.Name, uv)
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

func TestMeshFieldTentOpenAndMaterialPresets(t *testing.T) {
	for _, style := range []string{"military", "medical", "pavilion"} {
		t.Run(style, func(t *testing.T) {
			_, repOpen, err := mfldtBuild(mfldtOptions{Style: style, Open: true, Material: "auto", Seed: 7})
			if err != nil {
				t.Fatalf("build open=true failed: %v", err)
			}
			_, repClosed, err := mfldtBuild(mfldtOptions{Style: style, Open: false, Material: "auto", Seed: 7})
			if err != nil {
				t.Fatalf("build open=false failed: %v", err)
			}
			if repOpen.Triangles == repClosed.Triangles && repOpen.Vertices == repClosed.Vertices {
				t.Fatalf("expected -open=true and -open=false to produce distinct doorway geometry")
			}
		})
	}

	builtOlive, _, err := mfldtBuild(mfldtOptions{Style: "military", Open: true, Material: "olive", Seed: 3})
	if err != nil {
		t.Fatalf("olive build failed: %v", err)
	}
	builtTan, _, err := mfldtBuild(mfldtOptions{Style: "military", Open: true, Material: "tan", Seed: 3})
	if err != nil {
		t.Fatalf("tan build failed: %v", err)
	}
	if builtOlive.Drawables[0].Parts[0].Material.BaseColor == builtTan.Drawables[0].Parts[0].Material.BaseColor {
		t.Fatalf("expected olive and tan material presets to produce distinct canopy colors")
	}

	for _, preset := range []string{"auto", "olive", "tan", "white", "crimson", "royal", "weathered"} {
		if _, _, err := mfldtBuild(mfldtOptions{Style: "pavilion", Open: true, Material: preset, Seed: 1}); err != nil {
			t.Fatalf("preset %q failed: %v", preset, err)
		}
	}
}

func TestMeshFieldTentDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "tent",
			"-style", "medical",
			"-width", "6.4",
			"-depth", "10.0",
			"-height", "3.4",
			"-open-front=true",
			"-material", "white",
			"-seed", "123",
			"-o", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mfldtCommand}, argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mfldtCommand}, argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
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

func TestMeshFieldTentCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMil := filepath.Join(dir, "military.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mfldtCommand}, []string{
		"gen", "mesh", "tent",
		"-style", "military",
		"-width", "5.2",
		"-depth", "8.4",
		"-height", "3.4",
		"-open-front=true",
		"-material", "olive",
		"-seed", "9",
		"-json",
		"-o", outMil,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tent military exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfldtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMil ||
		doc.Style != "military" || doc.Material != "olive" || !doc.Open || doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMil)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for pavilion with closed flaps and royal preset.
	outPav := filepath.Join(dir, "pavilion.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mfldtCommand}, []string{
		"gen", "mesh", "tent",
		"-style", "pavilion",
		"-open-front=false",
		"-material", "royal",
		"-o", outPav,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tent pavilion exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPav) ||
		!strings.Contains(stdout.String(), "style=pavilion") ||
		!strings.Contains(stdout.String(), "material=royal") ||
		!strings.Contains(stdout.String(), "open=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Usage error checks.
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "mesh", "tent", "-style", "military"}},
		{"bad style", []string{"gen", "mesh", "tent", "-style", "bunker", "-o", filepath.Join(dir, "bad.glb")}},
		{"bad material", []string{"gen", "mesh", "tent", "-material", "neon", "-o", filepath.Join(dir, "bad.glb")}},
		{"bad width", []string{"gen", "mesh", "tent", "-width", "0.2", "-o", filepath.Join(dir, "bad.glb")}},
		{"positional arg", []string{"gen", "mesh", "tent", "extra", "-o", filepath.Join(dir, "bad.glb")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout.Reset()
			stderr.Reset()
			if code := clikit.Run([]*clikit.Command{mfldtCommand}, tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", ExitUsage, code, stderr.String())
			}
		})
	}
}
