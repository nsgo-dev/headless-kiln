package meshpa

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

func TestMeshPaddockAllStylesAndValidity(t *testing.T) {
	styles := []string{
		mpdkrStyleShelter,
		mpdkrStyleJump,
		mpdkrStyleFeeder,
	}

	for _, style := range styles {
		for _, gate := range []bool{false, true} {
			opts := mpdkrOptions{
				Style:  style,
				Width:  mpdkrDefaultWidth,
				Depth:  mpdkrDefaultDepth,
				Height: mpdkrDefaultHeight,
				Rails:  3,
				Gate:   gate,
				Seed:   42,
			}
			built, rep, err := mpdkrBuildScene(opts)
			if err != nil {
				t.Fatalf("style=%s gate=%t: build error: %v", style, gate, err)
			}
			if rep.Style != style || rep.Rails != 3 || rep.Gate != gate {
				t.Fatalf("style=%s gate=%t: unexpected report metadata: %+v", style, gate, rep)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 5 {
				t.Fatalf("style=%s gate=%t: expected populated multi-material mesh, got verts=%d tris=%d submeshes=%d",
					style, gate, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style=%s gate=%t: not grounded at Y=0: boundsMin=%v", style, gate, rep.BoundsMin)
			}
			if rep.BoundsMax[0] <= rep.BoundsMin[0] || rep.BoundsMax[1] <= rep.BoundsMin[1] || rep.BoundsMax[2] <= rep.BoundsMin[2] {
				t.Fatalf("style=%s gate=%t: degenerate bounds: min=%v max=%v", style, gate, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style=%s: mismatched mesh arrays pos=%d norm=%d uv=%d",
							style, len(p.Mesh.Positions), len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style=%s: invalid index count %d", style, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style=%s: non-finite vertex position %v", style, pos)
						}
					}
					for _, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style=%s: non-unit normal %v (len=%f)", style, nrm, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style=%s: non-finite UV %v", style, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style=%s: out-of-range index %d >= %d", style, idx, nVerts)
						}
					}
				}
			}
		}
	}
}

func TestMeshPaddockRailsAndGateVariations(t *testing.T) {
	// More rails increases triangle count.
	_, rep1, err := mpdkrBuildScene(mpdkrOptions{
		Style: mpdkrStyleShelter, Width: 5.0, Depth: 3.6, Height: 2.8, Rails: 1, Gate: false, Seed: 7,
	})
	if err != nil {
		t.Fatalf("1 rail: %v", err)
	}
	_, rep5, err := mpdkrBuildScene(mpdkrOptions{
		Style: mpdkrStyleShelter, Width: 5.0, Depth: 3.6, Height: 2.8, Rails: 5, Gate: false, Seed: 7,
	})
	if err != nil {
		t.Fatalf("5 rails: %v", err)
	}
	if rep5.Triangles <= rep1.Triangles {
		t.Fatalf("expected 5 rails (%d tris) > 1 rail (%d tris)", rep5.Triangles, rep1.Triangles)
	}

	// Opening the gate changes geometry bounds / vertex positions while remaining grounded.
	dir := t.TempDir()
	closedPath := filepath.Join(dir, "closed.glb")
	openPath := filepath.Join(dir, "open.glb")
	_, err = mpdkrWriteGLB(closedPath, mpdkrOptions{
		Style: mpdkrStyleFeeder, Width: 4.8, Depth: 3.6, Height: 2.8, Rails: 3, Gate: false, Seed: 3,
	})
	if err != nil {
		t.Fatalf("closed gate: %v", err)
	}
	repOpen, err := mpdkrWriteGLB(openPath, mpdkrOptions{
		Style: mpdkrStyleFeeder, Width: 4.8, Depth: 3.6, Height: 2.8, Rails: 3, Gate: true, Seed: 3,
	})
	if err != nil {
		t.Fatalf("open gate: %v", err)
	}
	if math.Abs(repOpen.BoundsMin[1]) > 1e-4 {
		t.Fatalf("open gate not grounded: %v", repOpen.BoundsMin)
	}
	closedBytes, err := os.ReadFile(closedPath)
	if err != nil {
		t.Fatalf("read closed glb: %v", err)
	}
	openBytes, err := os.ReadFile(openPath)
	if err != nil {
		t.Fatalf("read open glb: %v", err)
	}
	if bytes.Equal(closedBytes, openBytes) {
		t.Fatalf("expected -gate=true to produce distinct GLB geometry from -gate=false")
	}
}

func TestMeshPaddockDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mpdkrOptions{
		Style:  mpdkrStyleJump,
		Width:  5.2,
		Depth:  4.0,
		Height: 2.6,
		Rails:  3,
		Gate:   true,
		Seed:   99,
	}
	if _, err := mpdkrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mpdkrWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected byte-identical deterministic GLB output for identical seed and options")
	}
}

func TestMeshPaddockCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outShelter := filepath.Join(dir, "shelter.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "paddock",
		"-style", "shelter",
		"-width", "5.0",
		"-depth", "3.8",
		"-height", "2.9",
		"-rails", "4",
		"-gate",
		"-seed", "11",
		"-json",
		"-o", outShelter,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh paddock shelter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpdkrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outShelter ||
		doc.Style != "shelter" || doc.Rails != 4 || !doc.Gate || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outShelter)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected at least 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for jump style.
	outJump := filepath.Join(dir, "jump.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "paddock",
		"-style", "jump",
		"-rails", "3",
		"-o", outJump,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh paddock jump exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outJump) || !strings.Contains(stdout.String(), "style=jump") || !strings.Contains(stdout.String(), "rails=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPaddockCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "paddock"},
		{"gen", "mesh", "paddock", "extra.glb", "-o", outPath},
		{"gen", "mesh", "paddock", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "paddock", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "paddock", "-depth", "30", "-o", outPath},
		{"gen", "mesh", "paddock", "-height", "0", "-o", outPath},
		{"gen", "mesh", "paddock", "-rails", "0", "-o", outPath},
		{"gen", "mesh", "paddock", "-rails", "7", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
