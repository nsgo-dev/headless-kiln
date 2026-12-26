package meshbas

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

func TestMeshBasketballHoopAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"street-hoop", 7},
		{"arena-hoop", 9},
		{"driveway-hoop", 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "basketball",
				"-style", tc.name,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh basketball %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbkhpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Net || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minMaterials {
				t.Fatalf("style %s: got %d submeshes, want >= %d (%v)", tc.name, doc.Submeshes, tc.minMaterials, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 3.0 {
				t.Fatalf("style %s: expected regulation hoop height >= 3.0m, got maxY=%.3f", tc.name, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB materials=%d, report submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			// Verify finite vertices, valid UVs, unit normals, and in-range triangle indices.
			built, _, err := mbkhpBuildScene(mbkhpOptions{
				style:  map[string]string{"street-hoop": "street", "arena-hoop": "arena", "driveway-hoop": "driveway"}[tc.name], // the builder has its own names
				width:  mbkhpDefaultWidth,
				depth:  mbkhpDefaultDepth,
				height: mbkhpDefaultHeight,
				net:    true,
				lit:    true,
				seed:   7,
			})
			if err != nil {
				t.Fatalf("mbkhpBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range (%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s: non-finite position at %d", tc.name, p.Material.Name, i)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", tc.name, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV at %d", tc.name, p.Material.Name, i)
						}
					}
				}
			}
		})
	}
}

func TestMeshBasketballHoopFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed must yield identical GLB bytes.
	outA := filepath.Join(dir, "arena_a.glb")
	outB := filepath.Join(dir, "arena_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "basketball", "-style", "arena-hoop", "-seed", "42", "-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=arena-hoop") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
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
		t.Fatalf("expected byte-for-byte deterministic GLB output")
	}

	// Verify -net=false omits net submesh and reduces vertex count.
	_, fullRep, err := mbkhpBuildScene(mbkhpOptions{
		style: "arena", width: 1.83, depth: 1.80, height: 3.05, net: true, lit: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("full arena build: %v", err)
	}
	_, noNetRep, err := mbkhpBuildScene(mbkhpOptions{
		style: "arena", width: 1.83, depth: 1.80, height: 3.05, net: false, lit: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("no-net arena build: %v", err)
	}
	if noNetRep.Vertices >= fullRep.Vertices || noNetRep.Submeshes != fullRep.Submeshes-1 {
		t.Fatalf("expected -net=false to remove net submesh: full=(%d verts, %d subs) noNet=(%d verts, %d subs)",
			fullRep.Vertices, fullRep.Submeshes, noNetRep.Vertices, noNetRep.Submeshes)
	}

	// Verify -lit=false removes emissive glow on arena shot-clock & buzzer LED.
	litBuilt, _, err := mbkhpBuildScene(mbkhpOptions{
		style: "arena", width: 1.83, depth: 1.80, height: 3.05, net: true, lit: true, seed: 1,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, _, err := mbkhpBuildScene(mbkhpOptions{
		style: "arena", width: 1.83, depth: 1.80, height: 3.05, net: true, lit: false, seed: 1,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	var litEmissive, unlitEmissive float32
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Name == "led_buzzer_clock" {
			litEmissive = p.Material.Emissive.X
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Name == "led_buzzer_clock" {
			unlitEmissive = p.Material.Emissive.X
		}
	}
	if litEmissive <= 0.5 || unlitEmissive != 0 {
		t.Fatalf("expected lit emissive > 0.5 and unlit == 0, got lit=%v unlit=%v", litEmissive, unlitEmissive)
	}

	// Verify -lit=false removes LED strip on street & driveway styles.
	for _, st := range []string{"street", "driveway"} {
		_, rLit, err := mbkhpBuildScene(mbkhpOptions{
			style: st, width: 1.83, depth: 1.80, height: 3.05, net: true, lit: true, seed: 3,
		})
		if err != nil {
			t.Fatalf("%s lit: %v", st, err)
		}
		_, rUnlit, err := mbkhpBuildScene(mbkhpOptions{
			style: st, width: 1.83, depth: 1.80, height: 3.05, net: true, lit: false, seed: 3,
		})
		if err != nil {
			t.Fatalf("%s unlit: %v", st, err)
		}
		if rUnlit.Vertices >= rLit.Vertices {
			t.Fatalf("%s: expected -lit=false to reduce vertices: lit=%d unlit=%d", st, rLit.Vertices, rUnlit.Vertices)
		}
	}

	// Verify custom -width, -depth, -height stay grounded and scale height.
	_, shortRep, err := mbkhpBuildScene(mbkhpOptions{
		style: "driveway", width: 1.40, depth: 1.50, height: 2.30, net: true, lit: false, seed: 5,
	})
	if err != nil {
		t.Fatalf("short driveway: %v", err)
	}
	if math.Abs(shortRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("short driveway not grounded: %v", shortRep.BoundsMin)
	}
	if shortRep.BoundsMax[1] >= fullRep.BoundsMax[1]-0.5 {
		t.Fatalf("expected shorter height: short=%.3f full=%.3f", shortRep.BoundsMax[1], fullRep.BoundsMax[1])
	}
}

func TestMeshBasketballHoopCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "basketball", "-style", "street-hoop"},
		{"gen", "mesh", "basketball", "-style", "street-hoop", "extra.glb", "-o", outPath},
		{"gen", "mesh", "basketball", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "basketball", "-style", "street-hoop", "-width", "0", "-o", outPath},
		{"gen", "mesh", "basketball", "-style", "street-hoop", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "basketball", "-style", "street-hoop", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "basketball", "-style", "street-hoop", "-height", "0", "-o", outPath},
		{"gen", "mesh", "basketball", "-style", "street-hoop", "-height", "-2.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
