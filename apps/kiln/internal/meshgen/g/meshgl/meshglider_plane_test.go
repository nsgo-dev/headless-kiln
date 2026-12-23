package meshgl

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

// mgldpTestPresets are the glider presets that build each glider plane style.
var mgldpTestPresets = map[string]string{"sailplane": "competition", "vintage": "vintage", "trike": "trike"}

func TestMeshGliderPlaneAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
		expectMat    string
		minSpan      float64
	}{
		{"sailplane", 6, "gelcoat_white", 14.0},
		{"vintage", 6, "doped_linen", 10.0},
		{"trike", 7, "dacron_sail_white", 9.0},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "glider",
				"-preset", mgldpTestPresets[tc.name],
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh glider %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgldpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != mgldpTestPresets[tc.name] || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.expectMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.expectMat, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			spanActual := doc.BoundsMax[0] - doc.BoundsMin[0]
			if spanActual < tc.minSpan {
				t.Fatalf("%s wingspan %.2fm < expected %.2fm", tc.name, spanActual, tc.minSpan)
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

			built, _, err := mgldpBuild(mgldpOptions{
				Style: tc.name,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mgldpBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV %v", tc.name, part.Material.Name, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshGliderPlaneBankDimsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Verify -bank changes vertical bounds while remaining grounded at y=0.
	_, levelRep, err := mgldpBuild(mgldpOptions{Style: "sailplane", Bank: 0, Seed: 7})
	if err != nil {
		t.Fatalf("level build: %v", err)
	}
	_, bankedRep, err := mgldpBuild(mgldpOptions{Style: "sailplane", Bank: 12.0, Seed: 7})
	if err != nil {
		t.Fatalf("banked build: %v", err)
	}
	if math.Abs(bankedRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("banked glider not grounded at y=0: boundsMin=%v", bankedRep.BoundsMin)
	}
	if bankedRep.BoundsMax[1] <= levelRep.BoundsMax[1]+0.5 {
		t.Fatalf("expected 12deg bank to raise upper wingtip boundsMax.Y (%v) well above level (%v)",
			bankedRep.BoundsMax[1], levelRep.BoundsMax[1])
	}

	// Verify custom dimensions propagate into bounds.
	_, customRep, err := mgldpBuild(mgldpOptions{Style: "vintage", Width: 14.0, Depth: 7.0, Height: 2.5, Seed: 3})
	if err != nil {
		t.Fatalf("custom build: %v", err)
	}
	if customRep.BoundsMax[0]-customRep.BoundsMin[0] < 13.5 {
		t.Fatalf("expected wider vintage glider >= 13.5m, got bounds=[%v, %v]", customRep.BoundsMin, customRep.BoundsMax)
	}
	if customRep.BoundsMax[1] < 2.2 {
		t.Fatalf("expected taller vintage glider >= 2.2m, got boundsMax=%v", customRep.BoundsMax)
	}

	// Verify byte-for-byte determinism for identical options and seed.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	if _, err := mgldpWriteGLB(p1, mgldpOptions{Style: "trike", Bank: -8.5, Seed: 99}); err != nil {
		t.Fatalf("write det1: %v", err)
	}
	if _, err := mgldpWriteGLB(p2, mgldpOptions{Style: "trike", Bank: -8.5, Seed: 99}); err != nil {
		t.Fatalf("write det2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("gen mesh glider output not byte-for-byte deterministic")
	}

	// Verify plain text CLI output.
	plainOut := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "glider", "-preset", "trike", "-bank", "5", "-o", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), plainOut) || !strings.Contains(stdout.String(), "preset=trike") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGliderPlaneValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "glider", "-preset", "competition"}, "needs -o"},
		{"bad_style", []string{"gen", "mesh", "glider", "-o", outPath, "-preset", "biplane"}, "-preset must be"},
		{"negative_width", []string{"gen", "mesh", "glider", "-preset", "competition", "-o", outPath, "-wingspan", "-2"}, "-wingspan must be"},
		{"dihedral_on_trike", []string{"gen", "mesh", "glider", "-preset", "trike", "-o", outPath, "-dihedral", "5"}, "-dihedral does not apply"},
		{"bank_on_sailplane", []string{"gen", "mesh", "glider", "-preset", "sailplane", "-o", outPath, "-bank", "5"}, "-bank applies"},
		{"huge_height", []string{"gen", "mesh", "glider", "-preset", "competition", "-o", outPath, "-height", "99"}, "-height must be"},
		{"bank_too_high", []string{"gen", "mesh", "glider", "-preset", "competition", "-o", outPath, "-bank", "20"}, "-bank must be"},
		{"bank_too_low", []string{"gen", "mesh", "glider", "-preset", "competition", "-o", outPath, "-bank", "-16"}, "-bank must be"},
		{"extra_arg", []string{"gen", "mesh", "glider", "-preset", "competition", "-o", outPath, "extra"}, "no positional arguments"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("%s unexpectedly succeeded", tc.name)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s stderr=%q does not contain %q", tc.name, stderr.String(), tc.want)
			}
		})
	}
}
