package meshha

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

func TestMeshDockCraneAllStylesAndValidity(t *testing.T) {
	for _, style := range mdkcStyles() {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mdkcBuild(mdkcOptions{
				Style:   style,
				Trolley: mdkcDefaultTrolley,
				Hoist:   mdkcDefaultHoist,
				Cargo:   true,
				Beacons: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mdkcBuild(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive material for %s with beacons=true", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", style, rep.BoundsMin[1])
			}
			if rep.Height <= 5.0 || rep.Width <= 2.0 || rep.Depth <= 4.0 {
				t.Fatalf("expected realistic dimensions for %s, got W=%.2f D=%.2f H=%.2f", style, rep.Width, rep.Depth, rep.Height)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("unexpected drawable/parts count for %s", style)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid mesh counts in part %s", part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("attribute length mismatch in part %s", part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("non-finite position %v at %d in part %s", p, i, part.Material.Name)
					}
					n := m.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("unnormalized normal %v (len=%v) in part %s", n, nLen, part.Material.Name)
					}
					uv := m.UVs[i]
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("non-finite UV %v at %d in part %s", uv, i, part.Material.Name)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range [0, %d) in part %s", idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshDockCraneFlagsAndScaling(t *testing.T) {
	// -cargo=true adds geometry over -cargo=false
	_, noCargo, err := mdkcBuild(mdkcOptions{Style: "gantry", Cargo: false, Beacons: true, Seed: 3})
	if err != nil {
		t.Fatalf("noCargo build: %v", err)
	}
	_, withCargo, err := mdkcBuild(mdkcOptions{Style: "gantry", Cargo: true, Beacons: true, Seed: 3})
	if err != nil {
		t.Fatalf("withCargo build: %v", err)
	}
	if withCargo.Triangles <= noCargo.Triangles {
		t.Fatalf("expected cargo to add triangles: with=%d without=%d", withCargo.Triangles, noCargo.Triangles)
	}

	// -beacons=false removes emissive materials
	for _, style := range mdkcStyles() {
		_, noBeacons, err := mdkcBuild(mdkcOptions{Style: style, Cargo: true, Beacons: false, Seed: 5})
		if err != nil {
			t.Fatalf("noBeacons build(%s): %v", style, err)
		}
		if noBeacons.HasEmissive {
			t.Fatalf("expected HasEmissive=false for %s when beacons=false", style)
		}
	}

	// Explicit -width, -depth, -height scales bounding box accurately while preserving unit normals & y=0 grounding
	built, scaled, err := mdkcBuild(mdkcOptions{
		Style:     "jib",
		Width:     10.0,
		Depth:     20.0,
		Height:    25.0,
		BoomAngle: 50.0,
		Cargo:     true,
		Beacons:   true,
		Seed:      7,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded scaled mesh, got minY=%v", scaled.BoundsMin[1])
	}
	if math.Abs(scaled.Width-10.0) > 1e-2 || math.Abs(scaled.Depth-20.0) > 1e-2 || math.Abs(scaled.Height-25.0) > 1e-2 {
		t.Fatalf("expected scaled 10x20x25, got %.3fx%.3fx%.3f", scaled.Width, scaled.Depth, scaled.Height)
	}
	for _, part := range built.Drawables[0].Parts {
		for _, n := range part.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("non-unit normal after non-uniform scale in %s: len=%v", part.Material.Name, nLen)
			}
		}
	}
}

func TestMeshDockCraneDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mdkcOptions{
		Style:     "treadwheel",
		BoomAngle: 32,
		Trolley:   0.5,
		Hoist:     0.6,
		Cargo:     true,
		Beacons:   true,
		Seed:      123,
	}
	if _, err := mdkcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdkcWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected identical deterministic GLB bytes, got %d vs %d", len(bytesA), len(bytesB))
	}
}

func TestMeshDockCraneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGantry := filepath.Join(dir, "gantry.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "harborcrane",
		"-preset", "wharf-gantry",
		"-boom-angle", "12",
		"-trolley", "0.75",
		"-hoist", "0.4",
		"-container=true",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outGantry,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh harborcrane wharf-gantry exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdkcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGantry ||
		doc.Style != "wharf-gantry" || !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 7 {
		t.Fatalf("unexpected json report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin)
	}

	glbData, err := os.ReadFile(outGantry)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(glbData, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for medieval treadwheel crane
	outTread := filepath.Join(dir, "treadwheel.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "harborcrane",
		"-preset", "treadwheel",
		"-height", "12",
		"-o", outTread,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh harborcrane treadwheel exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTread) || !strings.Contains(stdout.String(), "preset=treadwheel") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDockCraneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry"},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "extra.glb", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "-boom-angle", "85", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "-boom-angle", "-20", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "-trolley", "0.05", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "-trolley", "1.2", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "-hoist", "0.05", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-gantry", "-hoist", "0.95", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "wharf-jib", "-scale", "2", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "gantry", "-hoist", "0.5", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "seaport", "-container=false", "-o", outPath},
		{"gen", "mesh", "harborcrane", "-preset", "yard-rtg", "-width", "2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
