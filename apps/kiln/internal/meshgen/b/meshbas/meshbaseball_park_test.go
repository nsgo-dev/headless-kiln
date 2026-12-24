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

func TestMeshBaseballParkDugoutGeometry(t *testing.T) {
	dir := t.TempDir()
	opts := mdgotOptions{Width: 6.0, Depth: 2.2, Height: 2.5, Gear: true, Seed: 3}
	built, rep, err := mdgotBuild(opts)
	if err != nil {
		t.Fatalf("mdgotBuild error: %v", err)
	}
	if rep.Style != mdgotStylePark || rep.Vertices <= 0 || rep.Triangles <= 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.Submeshes < 7 {
		t.Fatalf("expected at least 7 material submeshes with gear=true, got %d (%v)", rep.Submeshes, rep.Materials)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected mesh grounded on y=0, got boundsMin[1]=%v", rep.BoundsMin[1])
	}
	if rep.BoundsMax[1] < opts.Height*0.85 {
		t.Fatalf("unexpected height boundsMax[1]=%v (requested %v)", rep.BoundsMax[1], opts.Height)
	}

	// Validate every vertex, unit normal, UV, and triangle index across all parts.
	for _, dr := range built.Drawables {
		for pi, part := range dr.Parts {
			m := part.Mesh
			if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
				t.Fatalf("part %d: attribute count mismatch pos=%d norm=%d uv=%d", pi, len(m.Positions), len(m.Normals), len(m.UVs))
			}
			if len(m.Indices)%3 != 0 {
				t.Fatalf("part %d: indices not multiple of 3: %d", pi, len(m.Indices))
			}
			for vi, p := range m.Positions {
				if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) || math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) || math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("part %d vert %d: non-finite position %v", pi, vi, p)
				}
				n := m.Normals[vi]
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
					t.Fatalf("part %d vert %d: non-unit normal %v (len=%v)", pi, vi, n, nLen)
				}
			}
			nVerts := uint32(len(m.Positions))
			for ii, triIdx := range m.Indices {
				if triIdx >= nVerts {
					t.Fatalf("part %d index %d out of bounds (%d >= %d)", pi, ii, triIdx, nVerts)
				}
			}
		}
	}

	outPath := filepath.Join(dir, "park.glb")
	if _, err := mdgotWriteGLB(outPath, opts); err != nil {
		t.Fatalf("mdgotWriteGLB error: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != rep.Submeshes {
		t.Fatalf("expected %d GLB materials, got %d", rep.Submeshes, len(g.Materials))
	}

	// Gear toggle reduces the triangle count.
	noGear := opts
	noGear.Gear = false
	_, repWithout, err := mdgotBuild(noGear)
	if err != nil {
		t.Fatalf("build without gear: %v", err)
	}
	if rep.Triangles <= repWithout.Triangles {
		t.Fatalf("expected gear=true (%d tris) > gear=false (%d tris)", rep.Triangles, repWithout.Triangles)
	}
}

func TestMeshBaseballParkDugoutCLI(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "park.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "baseball", "-preset", "park-dugout", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh baseball -preset park-dugout exit %d, stderr=%s", code, stderr.String())
	}
	var doc mbsbParkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	// Unset flags take gen mesh dugout's defaults, not baseball's.
	if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != "park" ||
		doc.Width != mdgotDefaultWidth || doc.Depth != mdgotDefaultDepth || doc.Height != mdgotDefaultHeight ||
		!doc.Gear || doc.Seed != mdgotDefaultSeed || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "baseball",
		"-preset", "park-dugout",
		"-width", "5.5",
		"-depth", "2.0",
		"-fence-height", "2.4",
		"-gear=false",
		"-o", out,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh baseball -preset park-dugout exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=park-dugout") ||
		!strings.Contains(stdout.String(), "fenceHeight=2.40") || !strings.Contains(stdout.String(), "gear=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	for _, args := range [][]string{
		{"-preset", "park-dugout", "-width", "2"},
		{"-preset", "park-dugout", "-width", "19"},
		{"-preset", "park-dugout", "-depth", "0.5"},
		{"-preset", "park-dugout", "-fence-height", "1.0"},
		{"-preset", "park-dugout", "-bats", "3"},
		{"-preset", "park-dugout", "-balls", "3"},
		{"-preset", "park-dugout", "-bench=false"},
		{"-preset", "backstop", "-gear=false"},
	} {
		stderr.Reset()
		if code := Run(append([]string{"gen", "mesh", "baseball", "-o", out}, args...), nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
