package meshst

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

func TestMeshStasisAllStylesAndValidity(t *testing.T) {
	styles := []string{"upright", "horizontal", "containment"}

	for i, style := range styles {
		opts := mstsOptions{
			Style:    style,
			Open:     0.35,
			Hoses:    4,
			Segments: 24,
			Powered:  true,
			Seed:     int64(i + 1),
		}
		built, rep, err := mstsBuild(opts)
		if err != nil {
			t.Fatalf("style=%s: mstsBuild failed: %v", style, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != int(mstsSlotCount) {
			t.Fatalf("style=%s: unexpected counts verts=%d tris=%d submeshes=%d", style, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		if !rep.HasEmissive || !rep.Powered {
			t.Fatalf("style=%s: expected powered/emissive true", style)
		}
		// Grounded at y = 0.
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style=%s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] <= rep.BoundsMin[1] {
			t.Fatalf("style=%s: degenerate Y bounds [%v, %v]", style, rep.BoundsMin[1], rep.BoundsMax[1])
		}
		// Validate every vertex, normal, UV, and index.
		for _, d := range built.Drawables {
			for pi, part := range d.Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("style=%s part=%d: invalid mesh counts pos=%d idx=%d", style, pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("style=%s part=%d: attribute length mismatch", style, pi)
				}
				for vi, p := range m.Positions {
					if !mstsIsFinite(float64(p.X)) || !mstsIsFinite(float64(p.Y)) || !mstsIsFinite(float64(p.Z)) {
						t.Fatalf("style=%s part=%d vert=%d: non-finite position %+v", style, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if !mstsIsFinite(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("style=%s part=%d vert=%d: non-unit normal %+v (len=%v)", style, pi, vi, n, nLen)
					}
					uv := m.UVs[vi]
					if !mstsIsFinite(float64(uv.X)) || !mstsIsFinite(float64(uv.Y)) {
						t.Fatalf("style=%s part=%d vert=%d: non-finite UV %+v", style, pi, vi, uv)
					}
				}
				maxIdx := uint32(len(m.Positions))
				for ii, idx := range m.Indices {
					if idx >= maxIdx {
						t.Fatalf("style=%s part=%d idx=%d: out of range %d >= %d", style, pi, ii, idx, maxIdx)
					}
				}
			}
		}
	}
}

func TestMeshStasisDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "stasis_a.glb")
	outB := filepath.Join(dir, "stasis_b.glb")

	opts := mstsOptions{
		Style:      "upright",
		Width:      1.6,
		Depth:      1.5,
		Height:     2.8,
		Open:       0.4,
		Hoses:      4,
		Segments:   20,
		Powered:    true,
		HullColor:  "#aeb8c4",
		GlassColor: "#7fd6ee",
		GlowColor:  "#22e8ff",
		Seed:       42,
	}
	repA, err := mstsWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mstsWriteGLB(outB, opts); err != nil {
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

	// Verify explicit width/depth/height scaling.
	if math.Abs(repA.Width-1.6) > 1e-3 || math.Abs(repA.Depth-1.5) > 1e-3 || math.Abs(repA.Height-2.8) > 1e-3 {
		t.Fatalf("expected scaled dimensions ~1.6x1.5x2.8, got %.4fx%.4fx%.4f", repA.Width, repA.Depth, repA.Height)
	}

	// Hose count affects triangle count.
	optsNoHose := opts
	optsNoHose.Hoses = 0
	_, repNoHose, err := mstsBuild(optsNoHose)
	if err != nil {
		t.Fatalf("build no hoses: %v", err)
	}
	if repA.Triangles <= repNoHose.Triangles {
		t.Fatalf("expected hoses=4 (%d tris) > hoses=0 (%d tris)", repA.Triangles, repNoHose.Triangles)
	}

	// Powered=false disables emissive.
	optsDark := opts
	optsDark.Powered = false
	builtDark, repDark, err := mstsBuild(optsDark)
	if err != nil {
		t.Fatalf("build powered=false: %v", err)
	}
	if repDark.HasEmissive || repDark.Powered {
		t.Fatalf("expected powered=false to report hasEmissive=false")
	}
	for _, d := range builtDark.Drawables {
		for _, part := range d.Parts {
			e := part.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected zero emissive when powered=false, got %+v on %s", e, part.Material.Name)
			}
		}
	}
}

func TestMeshStasisCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outUpright := filepath.Join(dir, "upright.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "stasis",
		"-style", "upright",
		"-width", "1.45",
		"-depth", "1.45",
		"-height", "2.65",
		"-open", "0.25",
		"-hoses", "4",
		"-segments", "24",
		"-powered=true",
		"-hull-color", "#b4bec8",
		"-glass-color", "#8ed8ec",
		"-glow-color", "#2ee6ff",
		"-seed", "7",
		"-json",
		"-o", outUpright,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis upright exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outUpright ||
		doc.Style != "upright" || doc.Hoses != 4 || doc.Segments != 24 ||
		!doc.Powered || !doc.HasEmissive || doc.Submeshes != int(mstsSlotCount) ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outUpright)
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

	// Plain text run for containment style.
	outContain := filepath.Join(dir, "containment.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "stasis",
		"-style", "containment",
		"-open", "0.5",
		"-hoses", "6",
		"-o", outContain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis containment exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outContain) || !strings.Contains(stdout.String(), "style=containment") || !strings.Contains(stdout.String(), "hoses=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Plain text run for horizontal cryo-sleep bay.
	outHoriz := filepath.Join(dir, "horizontal.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "stasis",
		"-style", "horizontal",
		"-open", "0.8",
		"-o", outHoriz,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh stasis horizontal exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHoriz) || !strings.Contains(stdout.String(), "style=horizontal") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshStasisCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "stasis"},
		{"gen", "mesh", "stasis", "extra.glb", "-o", outPath},
		{"gen", "mesh", "stasis", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "stasis", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "stasis", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "stasis", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "stasis", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "stasis", "-open", "1.1", "-o", outPath},
		{"gen", "mesh", "stasis", "-hoses", "-1", "-o", outPath},
		{"gen", "mesh", "stasis", "-hoses", "9", "-o", outPath},
		{"gen", "mesh", "stasis", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "stasis", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails cleanly with ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "stasis", "-hull-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
