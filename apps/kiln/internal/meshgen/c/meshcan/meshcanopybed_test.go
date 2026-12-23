package meshcan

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

func TestMeshCanopyBedAllStylesAndGeometryValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name      string
		minSub    int
		minHeight float64
	}{
		{name: "royal", minSub: 8, minHeight: 2.4},
		{name: "gothic", minSub: 8, minHeight: 2.6},
		{name: "tropical", minSub: 8, minHeight: 2.2},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "canopybed",
				"-style", tc.name,
				"-drapes=true",
				"-seed", "23",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh canopybed %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcnpbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Drapes || doc.Seed != 23 {
				t.Fatalf("unexpected json report for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSub || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s height too small: boundsMax=%v (want >= %.2f)", tc.name, doc.BoundsMax, tc.minHeight)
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

			built, _, err := mcnpbBuild(mcnpbOptions{
				Style:  tc.name,
				Drapes: true,
				Seed:   23,
			})
			if err != nil {
				t.Fatalf("mcnpbBuild %s: %v", tc.name, err)
			}
			mcnpbAssertValidBuilt(t, tc.name, built)
		})
	}
}

func mcnpbAssertValidBuilt(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatalf("%s: built has no drawables", label)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if nVerts == 0 || len(part.Mesh.Indices) == 0 {
				t.Fatalf("%s part %s has empty mesh", label, part.Material.Name)
			}
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch: pos=%d norm=%d uv=%d",
					label, part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
			}
			if len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s index count %d not multiple of 3", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s non-finite UV %v", label, part.Material.Name, uv)
				}
			}
		}
	}
}

func TestMeshCanopyBedDrapesToggleAndCustomDimensions(t *testing.T) {
	// Verify -drapes=false omits the drape submesh and significantly reduces triangles across all styles.
	for _, style := range []string{"royal", "gothic", "tropical"} {
		withBuilt, withRep, err := mcnpbBuild(mcnpbOptions{Style: style, Drapes: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s drapes=true: %v", style, err)
		}
		noBuilt, noRep, err := mcnpbBuild(mcnpbOptions{Style: style, Drapes: false, Seed: 7})
		if err != nil {
			t.Fatalf("%s drapes=false: %v", style, err)
		}
		mcnpbAssertValidBuilt(t, style+"-drapes", withBuilt)
		mcnpbAssertValidBuilt(t, style+"-nodrapes", noBuilt)

		if !(noRep.Triangles < withRep.Triangles) {
			t.Fatalf("%s expected fewer triangles without drapes: no=%d with=%d", style, noRep.Triangles, withRep.Triangles)
		}
		if noRep.Submeshes != withRep.Submeshes-1 {
			t.Fatalf("%s expected submeshes without drapes (%d) == with drapes (%d) - 1", style, noRep.Submeshes, withRep.Submeshes)
		}
	}

	// Verify custom dimensions scaling, grounding, and unit normals after non-uniform scale.
	built, rep, err := mcnpbBuild(mcnpbOptions{
		Style:  "gothic",
		Width:  2.6,
		Depth:  2.9,
		Height: 3.4,
		Drapes: true,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("scaled gothic build: %v", err)
	}
	if math.Abs(rep.Width-2.6) > 1e-3 || math.Abs(rep.Depth-2.9) > 1e-3 || math.Abs(rep.Height-3.4) > 1e-3 {
		t.Fatalf("unexpected scaled dimensions: got (%.4f, %.4f, %.4f) want (2.6, 2.9, 3.4)", rep.Width, rep.Depth, rep.Height)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled gothic not grounded at y=0: boundsMin=%v", rep.BoundsMin)
	}
	mcnpbAssertValidBuilt(t, "gothic-scaled", built)
}

func TestMeshCanopyBedDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mcnpbOptions{
		Style:  "tropical",
		Drapes: true,
		Seed:   4242,
	}
	if _, err := mcnpbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcnpbWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("identical options produced different GLB bytes (%d vs %d)", len(rawA), len(rawB))
	}
}

func TestMeshCanopyBedValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "missing output",
			args: []string{"gen", "mesh", "canopybed"},
			want: "-o",
		},
		{
			name: "unexpected positional arg",
			args: []string{"gen", "mesh", "canopybed", "-o", outPath, "extra"},
			want: "positional",
		},
		{
			name: "invalid style",
			args: []string{"gen", "mesh", "canopybed", "-o", outPath, "-style", "cyberpunk"},
			want: "-style",
		},
		{
			name: "width too small",
			args: []string{"gen", "mesh", "canopybed", "-o", outPath, "-width", "0.2"},
			want: "-width",
		},
		{
			name: "depth negative",
			args: []string{"gen", "mesh", "canopybed", "-o", outPath, "-depth", "-1.5"},
			want: "-depth",
		},
		{
			name: "height too large",
			args: []string{"gen", "mesh", "canopybed", "-o", outPath, "-height", "25"},
			want: "-height",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr %q does not contain %q", stderr.String(), tc.want)
			}
		})
	}
}
