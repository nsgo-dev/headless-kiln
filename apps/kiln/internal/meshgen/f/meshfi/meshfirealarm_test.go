package meshfi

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

func TestMeshFireAlarmAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"pullstation", "bell", "modern"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "firealarm",
				"-style", style,
				"-width", "0.20",
				"-depth", "0.14",
				"-height", "0.45",
				"-pulled", "0",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshfirealarm %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mfrlmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Material != "red" || !doc.Lit || !doc.HasEmissive ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", style, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMin[2]) > 1e-4 {
				t.Fatalf("style %s back not flush with z=0: min=%v", style, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-0.45) > 1e-3 {
				t.Fatalf("style %s height mismatch: got %f, want 0.45", style, doc.BoundsMax[1])
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-0.20) > 1e-3 || math.Abs(gotD-0.14) > 1e-3 {
				t.Fatalf("style %s footprint mismatch: got %.4fx%.4f, want 0.20x0.14", style, gotW, gotD)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s material count mismatch: glb=%d report=%d", style, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mfrlmBuildScene(mfrlmOptions{
				Style:    style,
				Width:    0.20,
				Depth:    0.14,
				Height:   0.45,
				Pulled:   0,
				Lit:      true,
				Material: "red",
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mfrlmBuildScene(%s): %v", style, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("style %s part %d attribute length mismatch", style, p.MeshID)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d indices not multiple of 3", style, p.MeshID)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %d index %d out of range %d", style, p.MeshID, idx, nVerts)
						}
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %d non-finite position %v", style, p.MeshID, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d non-unit normal %v (len=%f)", style, p.MeshID, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d non-finite UV %v", style, p.MeshID, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshFireAlarmPulledAndLitVariations(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"pullstation", "bell", "modern"} {
		t.Run(style, func(t *testing.T) {
			restPath := filepath.Join(dir, style+"_rest.glb")
			pulledPath := filepath.Join(dir, style+"_pulled.glb")
			unlitPath := filepath.Join(dir, style+"_unlit.glb")

			restDoc := mfrlmRunCLI(t, []string{"gen", "mesh", "firealarm", "-style", style, "-pulled", "0", "-lit=true", "-json", "-out", restPath})
			pulledDoc := mfrlmRunCLI(t, []string{"gen", "mesh", "firealarm", "-style", style, "-pulled", "1", "-lit=true", "-json", "-out", pulledPath})
			unlitDoc := mfrlmRunCLI(t, []string{"gen", "mesh", "firealarm", "-style", style, "-pulled", "0", "-lit=false", "-json", "-out", unlitPath})

			if !restDoc.HasEmissive {
				t.Fatalf("%s lit=true expected HasEmissive=true", style)
			}
			if unlitDoc.HasEmissive || unlitDoc.Lit {
				t.Fatalf("%s lit=false expected HasEmissive=false and Lit=false", style)
			}
			if math.Abs(pulledDoc.BoundsMin[1]) > 1e-4 || math.Abs(pulledDoc.BoundsMin[2]) > 1e-4 {
				t.Fatalf("%s pulled=1 shifted base off wall/ground: min=%v", style, pulledDoc.BoundsMin)
			}
			if style == "modern" && pulledDoc.BoundsMax[2] <= restDoc.BoundsMax[2]+1e-3 {
				t.Fatalf("modern pulled=1 expected lifted cover to extend forward: rest=%.4f pulled=%.4f", restDoc.BoundsMax[2], pulledDoc.BoundsMax[2])
			}

			restBytes, err := os.ReadFile(restPath)
			if err != nil {
				t.Fatalf("read rest: %v", err)
			}
			pulledBytes, err := os.ReadFile(pulledPath)
			if err != nil {
				t.Fatalf("read pulled: %v", err)
			}
			unlitBytes, err := os.ReadFile(unlitPath)
			if err != nil {
				t.Fatalf("read unlit: %v", err)
			}
			if bytes.Equal(restBytes, pulledBytes) {
				t.Fatalf("%s pulled=0 and pulled=1 produced identical GLBs", style)
			}
			if bytes.Equal(restBytes, unlitBytes) {
				t.Fatalf("%s lit=true and lit=false produced identical GLBs", style)
			}
		})
	}
}

func TestMeshFireAlarmMaterialPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"red", "weathered", "brass", "industrial"}
	outputs := make(map[string][]byte, len(presets))

	for _, preset := range presets {
		outPath := filepath.Join(dir, preset+".glb")
		doc := mfrlmRunCLI(t, []string{
			"gen", "mesh", "firealarm",
			"-style", "pullstation",
			"-material", preset,
			"-json",
			"-out", outPath,
		})
		if doc.Material != preset {
			t.Fatalf("material mismatch: got %q, want %q", doc.Material, preset)
		}
		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", preset, err)
		}
		outputs[preset] = data
	}

	for i := 0; i < len(presets); i++ {
		for j := i + 1; j < len(presets); j++ {
			if bytes.Equal(outputs[presets[i]], outputs[presets[j]]) {
				t.Fatalf("presets %q and %q produced identical GLBs", presets[i], presets[j])
			}
		}
	}
}

func TestMeshFireAlarmDeterministic(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	mfrlmRunCLI(t, []string{"gen", "mesh", "firealarm", "-style", "bell", "-pulled", "0.5", "-seed", "42", "-json", "-out", outA})
	mfrlmRunCLI(t, []string{"gen", "mesh", "firealarm", "-style", "bell", "-pulled", "0.5", "-seed", "42", "-json", "-out", outB})
	mfrlmRunCLI(t, []string{"gen", "mesh", "firealarm", "-style", "bell", "-pulled", "0.5", "-seed", "99", "-json", "-out", outC})

	bA, _ := os.ReadFile(outA)
	bB, _ := os.ReadFile(outB)
	bC, _ := os.ReadFile(outC)
	if !bytes.Equal(bA, bB) {
		t.Fatalf("same seed produced non-deterministic GLB output")
	}
	if bytes.Equal(bA, bC) {
		t.Fatalf("different seeds produced identical GLB output")
	}
}

func TestMeshFireAlarmValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing_out",
			args: []string{"gen", "mesh", "firealarm"},
			want: "-out",
		},
		{
			name: "bad_style",
			args: []string{"gen", "mesh", "firealarm", "-style", "siren", "-out", outPath},
			want: "-style",
		},
		{
			name: "bad_material",
			args: []string{"gen", "mesh", "firealarm", "-material", "neon", "-out", outPath},
			want: "-material",
		},
		{
			name: "zero_width",
			args: []string{"gen", "mesh", "firealarm", "-width", "0", "-out", outPath},
			want: "-width",
		},
		{
			name: "neg_depth",
			args: []string{"gen", "mesh", "firealarm", "-depth", "-0.1", "-out", outPath},
			want: "-depth",
		},
		{
			name: "zero_height",
			args: []string{"gen", "mesh", "firealarm", "-height", "0", "-out", outPath},
			want: "-height",
		},
		{
			name: "pulled_too_high",
			args: []string{"gen", "mesh", "firealarm", "-pulled", "1.5", "-out", outPath},
			want: "-pulled",
		},
		{
			name: "pulled_negative",
			args: []string{"gen", "mesh", "firealarm", "-pulled", "-0.1", "-out", outPath},
			want: "-pulled",
		},
		{
			name: "extra_positional",
			args: []string{"gen", "mesh", "firealarm", "-out", outPath, "extra"},
			want: "positional",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("expected failure for %s, got ExitOK", tc.name)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.want, stderr.String())
			}
		})
	}
}

func mfrlmRunCLI(t *testing.T, args []string) mfrlmResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("Run(%v) exit %d, stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc mfrlmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	return doc
}
