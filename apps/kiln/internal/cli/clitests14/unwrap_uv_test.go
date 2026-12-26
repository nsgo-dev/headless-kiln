package clitests14

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// pinCAD is a cylinder of radius r and height 4r in units u.
const pinCAD = "version: 1\nunits: %s\nparts:\n  - name: pin\n    primitive: cylinder\n    radius: %s\n    height: %s\n    segments: 24\n"

// TestUnwrapUVFillsSquareAtAnyScale checks that kiln cad, which unwraps its .glb output by default, and kiln mesh -unwrap-uv fill the UV square with charts that do not overlap, both for a 10 mm pin, which a fixed texel density per metre packed into a corner, and for a 1 m post, and that -uv-size needs a power of two, and -unwrap-uv for a format without UVs.
func TestUnwrapUVFillsSquareAtAnyScale(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ name, units, r, h string }{
		{"mm", "mm", "10", "40"},
		{"m", "m", "1", "4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(dir, tc.name+".cad.yaml")
			clitest2.WriteFile(t, src, fmt.Sprintf(pinCAD, tc.units, tc.r, tc.h))
			glb := filepath.Join(dir, tc.name+".glb")
			code, stdout, stderr := clitest1.RunApp(t, nil, "cad", src, "-o", glb, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("kiln cad: exit %d: %s\n%s", code, stdout, stderr)
			}
			var cr clicore.CadResult
			clitest1.DecodeOne(t, stdout, &cr)
			if cr.UVCoverage <= 0.3 {
				t.Errorf("cad uvCoverage = %v, want > 0.3", cr.UVCoverage)
			}
			assertUVsDisjoint(t, glb)

			// The CAD mesh comes back with UVs; kiln mesh replaces them with its own unwrap.
			meshed := filepath.Join(dir, tc.name+"-meshed.glb")
			code, stdout, stderr = clitest1.RunApp(t, nil, "mesh", glb, "-unwrap-uv", "-uv-size", "512", "-o", meshed, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("kiln mesh: exit %d: %s\n%s", code, stdout, stderr)
			}
			var mr climesh.MeshResult
			clitest1.DecodeOne(t, stdout, &mr)
			if mr.UVCoverage <= 0.3 {
				t.Errorf("mesh uvCoverage = %v, want > 0.3", mr.UVCoverage)
			}
			assertUVsDisjoint(t, meshed)
		})
	}

	src := filepath.Join(dir, "mm.cad.yaml")
	// .glb output always unwraps, so -uv-size alone needs -unwrap-uv only for a format without UVs.
	for _, tc := range []struct {
		out  string
		args []string
	}{
		{"x.stl", []string{"-uv-size", "512"}},
		{"x.glb", []string{"-unwrap-uv", "-uv-size", "100"}},
		{"x.glb", []string{"-uv-size", "8192"}},
	} {
		if code, _, _ := clitest1.RunApp(t, nil, append(append([]string{"cad", src, "-o", filepath.Join(dir, tc.out)}, tc.args...), "-json")...); code != clicore.ExitUsage {
			t.Errorf("kiln cad -o %s %v: exit %d, want %d", tc.out, tc.args, code, clicore.ExitUsage)
		}
	}
}

// TestUnwrapUVRefusesClearCoatMap checks that kiln mesh -unwrap-uv refuses a model whose only map is a clear coat one, which the new UVs would put on the wrong places, and writes nothing.
func TestUnwrapUVRefusesClearCoatMap(t *testing.T) {
	dir := t.TempDir()
	src, plain, coated, out := filepath.Join(dir, "pin.cad.yaml"), filepath.Join(dir, "pin.glb"), filepath.Join(dir, "coated.glb"), filepath.Join(dir, "out.glb")
	clitest2.WriteFile(t, src, fmt.Sprintf(pinCAD, "mm", "10", "40"))
	if code, stdout, stderr := clitest1.RunApp(t, nil, "cad", src, "-o", plain, "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln cad: exit %d: %s\n%s", code, stdout, stderr)
	}
	sc, ds, _, err := clibakemaps.LoadBakeInput(plain)
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("load %s: %v %+v", plain, err, ds)
	}
	m := &sc.Built.Drawables[0].Parts[0].Material
	m.Clearcoat, m.ClearcoatTexture = 1, &scenemodel.Texture{Name: "coat", Image: image.NewRGBA(image.Rect(0, 0, 4, 4))}
	glb, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	clitest2.WriteFile(t, coated, string(glb))

	code, stdout, stderr := clitest1.RunApp(t, nil, "mesh", coated, "-unwrap-uv", "-o", out, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("kiln mesh -unwrap-uv: exit %d, want %d: %s\n%s", code, clicore.ExitFailed, stdout, stderr)
	}
	var mr climesh.MeshResult
	clitest1.DecodeOne(t, stdout, &mr)
	if len(mr.Diagnostics) != 1 || mr.Diagnostics[0].Code != diag.CodeMeshModifierUnsupported || !strings.Contains(mr.Diagnostics[0].Fix, "-unwrap-uv") {
		t.Errorf("diagnostics = %+v, want one %s naming -unwrap-uv", mr.Diagnostics, diag.CodeMeshModifierUnsupported)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a refused run wrote its output: %v", err)
	}
}

// assertUVsDisjoint checks that every primitive of the .glb at path has TEXCOORD_0 inside [0,1] and that no two of its UV triangles overlap with positive area.
func assertUVsDisjoint(t *testing.T, path string) {
	t.Helper()
	gdoc, err := gltf.LoadFS(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	for mi, m := range gdoc.Meshes {
		for pi, p := range m.Primitives {
			if len(p.TexCoords0) != len(p.Positions) {
				t.Fatalf("mesh %d primitive %d: %d UVs for %d vertices", mi, pi, len(p.TexCoords0), len(p.Positions))
			}
			var tris [][3]math3d.Vec2
			for i := 0; i+2 < len(p.Indices); i += 3 {
				tris = append(tris, [3]math3d.Vec2{p.TexCoords0[p.Indices[i]], p.TexCoords0[p.Indices[i+1]], p.TexCoords0[p.Indices[i+2]]})
			}
			for _, uv := range p.TexCoords0 {
				if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
					t.Fatalf("mesh %d primitive %d: UV %v outside [0,1]", mi, pi, uv)
				}
			}
			for i := range tris {
				for j := i + 1; j < len(tris); j++ {
					if uvTrianglesOverlap(tris[i], tris[j]) {
						t.Fatalf("mesh %d primitive %d: UV triangles %d %v and %d %v overlap", mi, pi, i, tris[i], j, tris[j])
					}
				}
			}
		}
	}
}

// uvTrianglesOverlap reports whether triangles a and b share more than an edge or a vertex: no edge normal of either separates them by the separating axis theorem, with a small tolerance for touching edges.
func uvTrianglesOverlap(a, b [3]math3d.Vec2) bool {
	const eps = 1e-6
	for _, tri := range [2][3]math3d.Vec2{a, b} {
		for k := range 3 {
			e := tri[(k+1)%3].Sub(tri[k])
			n := math3d.Vec2{X: -e.Y, Y: e.X}
			if l := n.Len(); l > 0 {
				n = n.Scale(1 / l)
			} else {
				continue
			}
			amin, amax := project3(a, n)
			bmin, bmax := project3(b, n)
			if amax <= bmin+eps || bmax <= amin+eps {
				return false
			}
		}
	}
	return true
}

func project3(tri [3]math3d.Vec2, n math3d.Vec2) (float32, float32) {
	lo, hi := tri[0].Dot(n), tri[0].Dot(n)
	for _, p := range tri[1:] {
		d := p.Dot(n)
		lo, hi = min(lo, d), max(hi, d)
	}
	return lo, hi
}
