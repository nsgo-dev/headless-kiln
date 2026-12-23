package meshpl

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

func TestMeshPlasmaGunStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name       string
		wantFinish string
		wantEnergy string
		wantOptic  bool
		minMats    int
	}{
		{"rifle", "slate", "cyan", true, 7},
		{"pistol", "alien", "magenta", false, 6},
		{"cannon", "white", "green", false, 6},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mplgBuild(mplgOptions{
				Style: tc.name,
				Scale: 1.0,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("mplgBuild(%s) error: %v", tc.name, err)
			}
			if rep.Style != tc.name || rep.Finish != tc.wantFinish || rep.Energy != tc.wantEnergy {
				t.Fatalf("defaults mismatch: got %s/%s/%s, want %s/%s/%s",
					rep.Style, rep.Finish, rep.Energy, tc.name, tc.wantFinish, tc.wantEnergy)
			}
			if rep.Optic != tc.wantOptic {
				t.Fatalf("optic default mismatch for %s: got %v, want %v", tc.name, rep.Optic, tc.wantOptic)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minMats {
				t.Fatalf("expected >= %d material submeshes for %s, got %d (%v)", tc.minMats, tc.name, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.15 {
				t.Fatalf("expected positive height for %s, got maxY=%v", tc.name, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("%s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("%s part %s invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite position at %d: %+v", tc.name, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %s non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV at %d: %+v", tc.name, p.Material.Name, i, uv)
						}
					}
					for i := 0; i < len(p.Mesh.Indices); i += 3 {
						a, b, c := p.Mesh.Indices[i], p.Mesh.Indices[i+1], p.Mesh.Indices[i+2]
						if int(a) >= nVerts || int(b) >= nVerts || int(c) >= nVerts {
							t.Fatalf("%s part %s out-of-range index (%d,%d,%d) >= %d", tc.name, p.Material.Name, a, b, c, nVerts)
						}
						if a == b || b == c || a == c {
							t.Fatalf("%s part %s degenerate triangle (%d,%d,%d)", tc.name, p.Material.Name, a, b, c)
						}
					}
				}
			}
		})
	}
}

func TestMeshPlasmaGunDeterminismAndOptic(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mplgOptions{
		Style:    "rifle",
		Scale:    1.2,
		Energy:   "green",
		Finish:   "white",
		Optic:    true,
		OpticSet: true,
		Seed:     42,
	}

	if _, err := mplgWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mplgWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic identical GLB bytes for identical options")
	}

	// Verify toggling -optic changes geometry counts cleanly for all styles.
	for _, st := range []string{"rifle", "pistol", "cannon"} {
		_, bareRep, err := mplgBuild(mplgOptions{
			Style:    st,
			Scale:    1.0,
			Optic:    false,
			OpticSet: true,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("bare %s: %v", st, err)
		}
		_, opticRep, err := mplgBuild(mplgOptions{
			Style:    st,
			Scale:    1.0,
			Optic:    true,
			OpticSet: true,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("optic %s: %v", st, err)
		}
		if opticRep.Triangles <= bareRep.Triangles {
			t.Fatalf("expected %s with optic to have more triangles than bare (%d <= %d)", st, opticRep.Triangles, bareRep.Triangles)
		}
		if opticRep.Submeshes <= bareRep.Submeshes {
			t.Fatalf("expected %s with optic to add optic material submesh (%d <= %d)", st, opticRep.Submeshes, bareRep.Submeshes)
		}
	}
}

func TestMeshPlasmaGunCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCannon := filepath.Join(dir, "cannon.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "plasmagun",
		"-style", "cannon",
		"-finish", "stealth",
		"-energy", "cyan",
		"-scale", "1.4",
		"-optic=true",
		"-seed", "77",
		"-json",
		"-o", outCannon,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh plasmagun cannon exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mplgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCannon ||
		doc.Style != "cannon" || doc.Finish != "stealth" || doc.Energy != "cyan" ||
		doc.Scale != 1.4 || !doc.Optic || doc.Seed != 77 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCannon)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 7 {
		t.Fatalf("expected multi-material cannon GLB with optic, got %d materials", len(g.Materials))
	}

	// Plain text run for alien pistol.
	outPistol := filepath.Join(dir, "pistol.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "plasmagun",
		"-style", "pistol",
		"-o", outPistol,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh plasmagun pistol exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPistol) ||
		!strings.Contains(stdout.String(), "style=pistol") ||
		!strings.Contains(stdout.String(), "energy=magenta") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify all finishes and energy colors execute cleanly via CLI.
	for _, fin := range []string{"slate", "white", "stealth", "alien"} {
		outFin := filepath.Join(dir, "fin_"+fin+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "plasmagun",
			"-style", "rifle",
			"-finish", fin,
			"-o", outFin,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh plasmagun finish=%s exit %d, stderr=%s", fin, code, stderr.String())
		}
	}
	for _, en := range []string{"cyan", "green", "magenta"} {
		outEn := filepath.Join(dir, "en_"+en+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "plasmagun",
			"-style", "rifle",
			"-energy", en,
			"-o", outEn,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh plasmagun energy=%s exit %d, stderr=%s", en, code, stderr.String())
		}
	}
}

func TestMeshPlasmaGunCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "plasmagun"}},
		{"extra positional arg", []string{"gen", "mesh", "plasmagun", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "plasmagun", "-style", "railgun", "-o", out}},
		{"bad finish", []string{"gen", "mesh", "plasmagun", "-finish", "gold", "-o", out}},
		{"bad energy", []string{"gen", "mesh", "plasmagun", "-energy", "orange", "-o", out}},
		{"zero scale", []string{"gen", "mesh", "plasmagun", "-scale", "0", "-o", out}},
		{"negative scale", []string{"gen", "mesh", "plasmagun", "-scale", "-1", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
