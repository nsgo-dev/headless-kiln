package meshso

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

func TestMeshSonarStationAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name           string
		wantRecorder   string
		minSubmeshes   int
		minHeightBound float64
	}{
		{name: "submarine", wantRecorder: "stripchart", minSubmeshes: 10, minHeightBound: 1.65},
		{name: "bathymetry", wantRecorder: "stripchart", minSubmeshes: 10, minHeightBound: 1.40},
		{name: "abyssal", wantRecorder: "monitors", minSubmeshes: 9, minHeightBound: 1.75},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "sonarstation",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshsonarstation %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msnrxResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Recorder != tc.wantRecorder || doc.Seed != 42 ||
				!doc.Headphones || !doc.Lit || !doc.HasEmissive {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeightBound {
				t.Fatalf("%s height too small: bounds_max=%v (want >= %v)", tc.name, doc.BoundsMax, tc.minHeightBound)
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

			built, _, err := msnrxBuild(msnrxOptions{
				Style:      tc.name,
				Headphones: true,
				Lit:        true,
				Seed:       42,
			})
			if err != nil {
				t.Fatalf("msnrxBuild %s: %v", tc.name, err)
			}
			msnrxAssertValidMesh(t, tc.name, built)
		})
	}
}

func msnrxAssertValidMesh(t *testing.T, label string, built *scenemodel.Built) {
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

func TestMeshSonarStationVariationsAndPresets(t *testing.T) {
	// Material presets all build cleanly and respect -lit=false.
	for _, mat := range []string{"naval", "vintage", "titanium", "weathered"} {
		built, rep, err := msnrxBuild(msnrxOptions{
			Style:      "submarine",
			Material:   mat,
			Headphones: true,
			Lit:        false,
			Seed:       9,
		})
		if err != nil {
			t.Fatalf("material %s: %v", mat, err)
		}
		if rep.HasEmissive {
			t.Fatalf("material %s with lit=false should not have emissive", mat)
		}
		msnrxAssertValidMesh(t, mat, built)
	}

	// Recorder modes (stripchart vs monitors) produce valid distinct geometry across styles.
	for _, style := range []string{"submarine", "bathymetry", "abyssal"} {
		bStrip, rStrip, err := msnrxBuild(msnrxOptions{Style: style, Recorder: "stripchart", Headphones: true, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s stripchart: %v", style, err)
		}
		bMon, rMon, err := msnrxBuild(msnrxOptions{Style: style, Recorder: "monitors", Headphones: true, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s monitors: %v", style, err)
		}
		if rStrip.Triangles == rMon.Triangles {
			t.Fatalf("%s expected stripchart and monitors to differ in triangle count, both %d", style, rStrip.Triangles)
		}
		msnrxAssertValidMesh(t, style+"-strip", bStrip)
		msnrxAssertValidMesh(t, style+"-mon", bMon)
	}

	// Headphones toggle increases triangle count when enabled.
	_, rNoHP, err := msnrxBuild(msnrxOptions{Style: "submarine", Headphones: false, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("no headphones: %v", err)
	}
	_, rHP, err := msnrxBuild(msnrxOptions{Style: "submarine", Headphones: true, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("with headphones: %v", err)
	}
	if rHP.Triangles <= rNoHP.Triangles {
		t.Fatalf("expected headphones=true tris (%d) > headphones=false tris (%d)", rHP.Triangles, rNoHP.Triangles)
	}

	// Custom dimensions expand the station bounds while staying grounded.
	_, defRep, err := msnrxBuild(msnrxOptions{Style: "abyssal", Headphones: true, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("default abyssal: %v", err)
	}
	_, bigRep, err := msnrxBuild(msnrxOptions{Style: "abyssal", Width: 2.2, Depth: 1.3, Height: 2.4, Headphones: true, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("big abyssal: %v", err)
	}
	if bigRep.BoundsMax[1] <= defRep.BoundsMax[1]+0.4 {
		t.Fatalf("expected custom height maxY (%v) > default (%v)", bigRep.BoundsMax[1], defRep.BoundsMax[1])
	}
	if math.Abs(bigRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("big abyssal not grounded: bounds_min=%v", bigRep.BoundsMin)
	}
}

func TestMeshSonarStationDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msnrxOptions{
		Style:      "submarine",
		Material:   "vintage",
		Recorder:   "stripchart",
		Headphones: true,
		Lit:        true,
		Seed:       2026,
	}
	if _, err := msnrxWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msnrxWriteGLB(outB, opts); err != nil {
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

func TestMeshSonarStationCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing_output",
			args: []string{"gen", "mesh", "sonarstation"},
			want: "-out",
		},
		{
			name: "invalid_style",
			args: []string{"gen", "mesh", "sonarstation", "-out", outPath, "-style", "radar"},
			want: "-style",
		},
		{
			name: "invalid_material",
			args: []string{"gen", "mesh", "sonarstation", "-out", outPath, "-material", "wood"},
			want: "-material",
		},
		{
			name: "invalid_recorder",
			args: []string{"gen", "mesh", "sonarstation", "-out", outPath, "-recorder", "tape"},
			want: "-recorder",
		},
		{
			name: "negative_width",
			args: []string{"gen", "mesh", "sonarstation", "-out", outPath, "-width", "-0.5"},
			want: "-width",
		},
		{
			name: "oversized_height",
			args: []string{"gen", "mesh", "sonarstation", "-out", outPath, "-height", "9.0"},
			want: "-height",
		},
		{
			name: "extra_positional",
			args: []string{"gen", "mesh", "sonarstation", "-out", outPath, "extra"},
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
