package meshgo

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

func TestMeshGolfAllPresetsAndValidity(t *testing.T) {
	presets := []string{"green", "cart", "bag", "teebox", "range", "minigolf"}
	themes := []string{"classic", "resort", "pro", "retro"}

	for i, preset := range presets {
		theme := themes[i%len(themes)]
		opts := mglfOptions{
			Preset:     preset,
			Scale:      1.0,
			Clubs:      10,
			Balls:      4,
			FlagHeight: 2.15,
			Bunker:     true,
			Color:      theme,
			Seed:       int64(i + 1),
		}
		built, rep, err := mglfBuild(opts)
		if err != nil {
			t.Fatalf("preset=%s: mglfBuild failed: %v", preset, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
			t.Fatalf("preset=%s: unexpected counts verts=%d tris=%d submeshes=%d", preset, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		// Grounded at y = 0.
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("preset=%s: expected grounded minY=0, got %v", preset, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] <= rep.BoundsMin[1] {
			t.Fatalf("preset=%s: degenerate Y bounds [%v, %v]", preset, rep.BoundsMin[1], rep.BoundsMax[1])
		}
		// Validate every vertex, normal, UV, and index.
		for _, d := range built.Drawables {
			for pi, part := range d.Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("preset=%s part=%d: invalid mesh counts pos=%d idx=%d", preset, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("preset=%s part=%d: attribute length mismatch", preset, pi)
				}
				for vi, p := range m.Positions {
					if !mglfIsFinite(float64(p.X)) || !mglfIsFinite(float64(p.Y)) || !mglfIsFinite(float64(p.Z)) {
						t.Fatalf("preset=%s part=%d vert=%d: non-finite position %+v", preset, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if !mglfIsFinite(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("preset=%s part=%d vert=%d: non-unit normal %+v (len=%v)", preset, pi, vi, n, nLen)
					}
				}
				maxIdx := uint32(len(m.Positions))
				for ii, idx := range m.Indices {
					if idx >= maxIdx {
						t.Fatalf("preset=%s part=%d idx=%d: out of range %d >= %d", preset, pi, ii, idx, maxIdx)
					}
				}
			}
		}
	}
}

func TestMeshGolfFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "green_a.glb")
	outB := filepath.Join(dir, "green_b.glb")

	opts := mglfOptions{
		Preset:     "green",
		Scale:      1.25,
		Clubs:      12,
		Balls:      6,
		FlagHeight: 2.5,
		Bunker:     true,
		Color:      "resort",
		Seed:       42,
	}
	if _, err := mglfWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mglfWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Bunker toggle affects vertex/triangle count on green preset.
	optsNoBunker := opts
	optsNoBunker.Bunker = false
	_, repWith, err := mglfBuild(opts)
	if err != nil {
		t.Fatalf("build with bunker: %v", err)
	}
	_, repWithout, err := mglfBuild(optsNoBunker)
	if err != nil {
		t.Fatalf("build without bunker: %v", err)
	}
	if repWith.Triangles <= repWithout.Triangles {
		t.Fatalf("expected bunker=true (%d tris) > bunker=false (%d tris)", repWith.Triangles, repWithout.Triangles)
	}

	// Scale factor scales bounds proportionally.
	optsScaled := opts
	optsScaled.Scale = 2.0
	_, repOne, _ := mglfBuild(mglfOptions{Preset: "cart", Scale: 1.0, Clubs: 8, Balls: 2, FlagHeight: 2.15, Bunker: true, Color: "pro", Seed: 1})
	_, repTwo, _ := mglfBuild(mglfOptions{Preset: "cart", Scale: 2.0, Clubs: 8, Balls: 2, FlagHeight: 2.15, Bunker: true, Color: "pro", Seed: 1})
	if math.Abs(repTwo.BoundsMax[1]-repOne.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scale=2 height %.4f ~= 2 * %.4f", repTwo.BoundsMax[1], repOne.BoundsMax[1])
	}

	// Club count changes bag triangle count.
	_, repFew, _ := mglfBuild(mglfOptions{Preset: "bag", Scale: 1.0, Clubs: 2, Balls: 0, FlagHeight: 2.15, Bunker: false, Color: "classic", Seed: 1})
	_, repMany, _ := mglfBuild(mglfOptions{Preset: "bag", Scale: 1.0, Clubs: 14, Balls: 0, FlagHeight: 2.15, Bunker: false, Color: "classic", Seed: 1})
	if repMany.Triangles <= repFew.Triangles {
		t.Fatalf("expected 14 clubs (%d tris) > 2 clubs (%d tris)", repMany.Triangles, repFew.Triangles)
	}
}

func TestMeshGolfCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGreen := filepath.Join(dir, "green.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "golf",
		"-preset", "green",
		"-scale", "1.1",
		"-clubs", "12",
		"-balls", "5",
		"-flag-height", "2.4",
		"-bunker=true",
		"-color", "resort",
		"-seed", "7",
		"-json",
		"-out", outGreen,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgolf green exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mglfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGreen ||
		doc.Preset != "green" || doc.Color != "resort" || doc.Balls != 5 ||
		doc.Clubs != 12 || !doc.Bunker || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outGreen)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for minigolf preset.
	outMini := filepath.Join(dir, "minigolf.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "golf",
		"-preset", "minigolf",
		"-color", "retro",
		"-balls", "3",
		"-out", outMini,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshgolf minigolf exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMini) || !strings.Contains(stdout.String(), "preset=minigolf") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGolfCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "golf"},
		{"gen", "mesh", "golf", "extra.glb", "-out", outPath},
		{"gen", "mesh", "golf", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "golf", "-color", "neon", "-out", outPath},
		{"gen", "mesh", "golf", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "golf", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "golf", "-clubs", "0", "-out", outPath},
		{"gen", "mesh", "golf", "-clubs", "15", "-out", outPath},
		{"gen", "mesh", "golf", "-balls", "-1", "-out", outPath},
		{"gen", "mesh", "golf", "-balls", "25", "-out", outPath},
		{"gen", "mesh", "golf", "-flag-height", "0", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
