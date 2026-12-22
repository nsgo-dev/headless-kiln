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
)

func TestMeshManholeCoverStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
		wantEmissive bool
	}{
		{mmnhcStyleSewer, 6, false},
		{mmnhcStyleGrate, 6, false},
		{mmnhcStyleScifi, 7, true},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "manholecover",
				"-style", tc.name,
				"-diameter", "0.84",
				"-width", "0.84",
				"-thickness", "0.07",
				"-open", "0.55",
				"-material", "castiron",
				"-collar", "concrete",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmnhcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.HasEmissive != tc.wantEmissive {
				t.Fatalf("style %s: hasEmissive=%t, want %t", tc.name, doc.HasEmissive, tc.wantEmissive)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.name)
			}

			// Verify mesh buffers directly via mmnhcBuildScene.
			built, _, err := mmnhcBuildScene(mmnhcOptions{
				Style:     tc.name,
				Diameter:  0.84,
				Width:     0.84,
				Thickness: 0.07,
				Open:      0.55,
				Material:  mmnhcMatCastIron,
				Collar:    mmnhcCollarConcrete,
				Seed:      7,
			})
			if err != nil {
				t.Fatalf("mmnhcBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("style %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshManholeCoverDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "manholecover",
			"-style", "sewer",
			"-diameter", "0.80",
			"-thickness", "0.06",
			"-open", "0.35",
			"-material", "rusted",
			"-collar", "asphalt",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("sewer run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=sewer") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	// -open variation: closed (0.0) vs open (1.0) shifts lid geometry in every style.
	for _, style := range []string{mmnhcStyleSewer, mmnhcStyleGrate, mmnhcStyleScifi} {
		outClosed := filepath.Join(dir, style+"_closed.glb")
		outOpen := filepath.Join(dir, style+"_open.glb")
		if _, err := mmnhcWriteGLB(outClosed, mmnhcOptions{
			Style: style, Open: 0.0, Material: mmnhcMatCastIron, Collar: mmnhcCollarConcrete, Seed: 3,
		}); err != nil {
			t.Fatalf("mmnhcWriteGLB(%s closed): %v", style, err)
		}
		if _, err := mmnhcWriteGLB(outOpen, mmnhcOptions{
			Style: style, Open: 1.0, Material: mmnhcMatCastIron, Collar: mmnhcCollarConcrete, Seed: 3,
		}); err != nil {
			t.Fatalf("mmnhcWriteGLB(%s open): %v", style, err)
		}
		bClosed, err := os.ReadFile(outClosed)
		if err != nil {
			t.Fatalf("read %s closed: %v", style, err)
		}
		bOpen, err := os.ReadFile(outOpen)
		if err != nil {
			t.Fatalf("read %s open: %v", style, err)
		}
		if bytes.Equal(bClosed, bOpen) {
			t.Fatalf("style %s: expected -open=0.0 and -open=1.0 to produce distinct geometry", style)
		}
	}

	// Material and collar preset variations produce distinct GLBs.
	outIron := filepath.Join(dir, "mat_iron.glb")
	outBronze := filepath.Join(dir, "mat_bronze.glb")
	if _, err := mmnhcWriteGLB(outIron, mmnhcOptions{
		Style: mmnhcStyleScifi, Material: mmnhcMatTitanium, Collar: mmnhcCollarSteel, Seed: 5,
	}); err != nil {
		t.Fatalf("mmnhcWriteGLB titanium: %v", err)
	}
	if _, err := mmnhcWriteGLB(outBronze, mmnhcOptions{
		Style: mmnhcStyleScifi, Material: mmnhcMatBronze, Collar: mmnhcCollarIron, Seed: 5,
	}); err != nil {
		t.Fatalf("mmnhcWriteGLB bronze: %v", err)
	}
	bIron, _ := os.ReadFile(outIron)
	bBronze, _ := os.ReadFile(outBronze)
	if bytes.Equal(bIron, bBronze) {
		t.Fatalf("expected distinct GLBs for different material/collar presets")
	}
}

func TestMeshManholeCoverUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "manholecover"}},
		{"positional_arg", []string{"gen", "mesh", "manholecover", "-out", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "manholecover", "-out", out, "-style", "hatch"}},
		{"bad_diameter", []string{"gen", "mesh", "manholecover", "-out", out, "-diameter", "0.05"}},
		{"bad_width", []string{"gen", "mesh", "manholecover", "-out", out, "-width", "9.0"}},
		{"bad_thickness", []string{"gen", "mesh", "manholecover", "-out", out, "-thickness", "0.5"}},
		{"bad_open_high", []string{"gen", "mesh", "manholecover", "-out", out, "-open", "1.5"}},
		{"bad_open_low", []string{"gen", "mesh", "manholecover", "-out", out, "-open", "-0.1"}},
		{"bad_material", []string{"gen", "mesh", "manholecover", "-out", out, "-material", "wood"}},
		{"bad_collar", []string{"gen", "mesh", "manholecover", "-out", out, "-collar", "brick"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
