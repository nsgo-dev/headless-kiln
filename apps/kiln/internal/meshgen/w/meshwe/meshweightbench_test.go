package meshwe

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

func TestMeshWeightBenchAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name           string
		wantIncline    float64
		minSubmeshes   int
		minHeightBound float64
	}{
		{name: "olympic", wantIncline: 0, minSubmeshes: 6, minHeightBound: 1.1},
		{name: "incline", wantIncline: 35, minSubmeshes: 6, minHeightBound: 0.7},
		{name: "cage", wantIncline: 0, minSubmeshes: 7, minHeightBound: 2.0},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "weightbench",
				"-style", tc.name,
				"-plates", "3",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh weightbench %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwgbnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Plates != 3 || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.Incline-tc.wantIncline) > 1e-6 {
				t.Fatalf("%s incline=%v, want %v", tc.name, doc.Incline, tc.wantIncline)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeightBound {
				t.Fatalf("%s height too small: boundsMax=%v (want >= %v)", tc.name, doc.BoundsMax, tc.minHeightBound)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Validate every part's geometry directly via builder.
			built, _, err := mwgbnBuild(mwgbnOptions{
				Style:  tc.name,
				Plates: 3,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mwgbnBuild %s: %v", tc.name, err)
			}
			mwgbnAssertValidMesh(t, tc.name, built)
		})
	}
}

func mwgbnAssertValidMesh(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 {
				t.Fatalf("%s part %q has 0 vertices", label, p.Material.Name)
			}
			if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %q attribute mismatch: pos=%d norm=%d uv=%d",
					label, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %q invalid index count %d", label, p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
					math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
					math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %q non-finite pos[%d]=%v", label, p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s part %q non-unit normal[%d] len=%v", label, p.Material.Name, i, l)
				}
			}
			for i, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
					math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %q non-finite uv[%d]=%v", label, p.Material.Name, i, uv)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %q index[%d]=%d out of range [0,%d)", label, p.Material.Name, i, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshWeightBenchGeometryInvariants(t *testing.T) {
	for _, style := range []string{"olympic", "incline", "cage"} {
		built, rep, err := mwgbnBuild(mwgbnOptions{
			Style:      style,
			Plates:     4,
			Incline:    45,
			InclineSet: true,
			Seed:       99,
		})
		if err != nil {
			t.Fatalf("mwgbnBuild(%s): %v", style, err)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, rep.BoundsMin)
		}
		mwgbnAssertValidMesh(t, style, built)
	}
}

func TestMeshWeightBenchPlatesAndInclineVariations(t *testing.T) {
	// Plates 0 < Plates 3 < Plates 5 in triangle count across all styles.
	for _, style := range []string{"olympic", "incline", "cage"} {
		_, rep0, err := mwgbnBuild(mwgbnOptions{Style: style, Plates: 0, Seed: 7})
		if err != nil {
			t.Fatalf("%s plates=0: %v", style, err)
		}
		_, rep3, err := mwgbnBuild(mwgbnOptions{Style: style, Plates: 3, Seed: 7})
		if err != nil {
			t.Fatalf("%s plates=3: %v", style, err)
		}
		_, rep5, err := mwgbnBuild(mwgbnOptions{Style: style, Plates: 5, Seed: 7})
		if err != nil {
			t.Fatalf("%s plates=5: %v", style, err)
		}
		if !(rep0.Triangles < rep3.Triangles && rep3.Triangles < rep5.Triangles) {
			t.Fatalf("%s expected tris(0)<tris(3)<tris(5), got %d, %d, %d",
				style, rep0.Triangles, rep3.Triangles, rep5.Triangles)
		}
	}

	// Incline angle increases bench height for incline style (and explicit 0 stays flat).
	_, flatRep, err := mwgbnBuild(mwgbnOptions{Style: "incline", Plates: 0, Incline: 0, InclineSet: true, Seed: 5})
	if err != nil {
		t.Fatalf("incline flat: %v", err)
	}
	if flatRep.Incline != 0 {
		t.Fatalf("expected explicit flat incline=0, got %v", flatRep.Incline)
	}
	_, steepRep, err := mwgbnBuild(mwgbnOptions{Style: "incline", Plates: 0, Incline: 70, InclineSet: true, Seed: 5})
	if err != nil {
		t.Fatalf("incline steep: %v", err)
	}
	if steepRep.BoundsMax[1] <= flatRep.BoundsMax[1]+0.15 {
		t.Fatalf("expected steep incline maxY (%v) > flat maxY (%v)", steepRep.BoundsMax[1], flatRep.BoundsMax[1])
	}

	// Custom dimensions widen and heighten cage.
	_, defCage, err := mwgbnBuild(mwgbnOptions{Style: "cage", Plates: 2, Seed: 1})
	if err != nil {
		t.Fatalf("default cage: %v", err)
	}
	_, tallCage, err := mwgbnBuild(mwgbnOptions{Style: "cage", Width: 1.6, Depth: 1.9, Height: 2.6, Plates: 2, Seed: 1})
	if err != nil {
		t.Fatalf("tall cage: %v", err)
	}
	if tallCage.BoundsMax[1] <= defCage.BoundsMax[1]+0.3 {
		t.Fatalf("expected tall cage maxY (%v) > default (%v)", tallCage.BoundsMax[1], defCage.BoundsMax[1])
	}
	if math.Abs(tallCage.BoundsMin[1]) > 1e-4 {
		t.Fatalf("tall cage not grounded: boundsMin=%v", tallCage.BoundsMin)
	}
}

func TestMeshWeightBenchDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mwgbnOptions{
		Style:      "olympic",
		Plates:     4,
		Incline:    30,
		InclineSet: true,
		Seed:       1337,
	}
	if _, err := mwgbnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mwgbnWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical deterministic GLB output (lenA=%d lenB=%d)", len(rawA), len(rawB))
	}
}

func TestMeshWeightBenchCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing_output",
			args: []string{"gen", "mesh", "weightbench"},
			want: "-o",
		},
		{
			name: "invalid_style",
			args: []string{"gen", "mesh", "weightbench", "-o", outPath, "-style", "smith"},
			want: "-style",
		},
		{
			name: "plates_negative",
			args: []string{"gen", "mesh", "weightbench", "-o", outPath, "-plates", "-1"},
			want: "-plates",
		},
		{
			name: "plates_too_many",
			args: []string{"gen", "mesh", "weightbench", "-o", outPath, "-plates", "6"},
			want: "-plates",
		},
		{
			name: "incline_out_of_range",
			args: []string{"gen", "mesh", "weightbench", "-o", outPath, "-incline", "80"},
			want: "-incline",
		},
		{
			name: "negative_width",
			args: []string{"gen", "mesh", "weightbench", "-o", outPath, "-width", "-0.5"},
			want: "-width",
		},
		{
			name: "extra_positional",
			args: []string{"gen", "mesh", "weightbench", "-o", outPath, "extra"},
			want: "positional",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s: stderr=%q does not contain %q", tc.name, stderr.String(), tc.want)
			}
		})
	}
}
