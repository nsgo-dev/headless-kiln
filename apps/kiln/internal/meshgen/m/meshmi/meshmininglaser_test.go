package meshmi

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

func TestMeshMiningLaserAllStylesAndValidity(t *testing.T) {
	styles := []string{"rig", "tripod", "turret"}
	beamColors := []string{"orange", "cyan", "amber", "violet"}

	for i, style := range styles {
		opts := mmlsOptions{
			Style:     style,
			Elevation: 15,
			Yaw:       float64(i*25 - 20),
			Beam:      i%2 == 0,
			BeamColor: beamColors[i%len(beamColors)],
			Segments:  16,
			Seed:      int64(i + 1),
		}
		built, rep, err := mmlsBuild(opts)
		if err != nil {
			t.Fatalf("style=%s: mmlsBuild failed: %v", style, err)
		}
		if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != int(mmlsSlotCount) || !rep.HasEmissive {
			t.Fatalf("style=%s: unexpected report counts verts=%d tris=%d submeshes=%d emissive=%v",
				style, rep.Vertices, rep.Triangles, rep.Submeshes, rep.HasEmissive)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("style=%s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
		}
		if rep.BoundsMax[1] <= rep.BoundsMin[1] {
			t.Fatalf("style=%s: degenerate Y bounds [%v, %v]", style, rep.BoundsMin[1], rep.BoundsMax[1])
		}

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
					if !mmlsIsFinite(float64(p.X)) || !mmlsIsFinite(float64(p.Y)) || !mmlsIsFinite(float64(p.Z)) {
						t.Fatalf("style=%s part=%d vert=%d: non-finite position %+v", style, pi, vi, p)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if !mmlsIsFinite(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("style=%s part=%d vert=%d: non-unit normal %+v (len=%v)", style, pi, vi, n, nLen)
					}
					uv := m.UVs[vi]
					if !mmlsIsFinite(float64(uv.X)) || !mmlsIsFinite(float64(uv.Y)) {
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

func TestMeshMiningLaserDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "rig_a.glb")
	outB := filepath.Join(dir, "rig_b.glb")

	opts := mmlsOptions{
		Style:     "rig",
		Width:     3.6,
		Depth:     5.0,
		Height:    4.2,
		Elevation: 18,
		Yaw:       15,
		Beam:      true,
		BeamColor: "cyan",
		Segments:  16,
		Seed:      42,
	}
	repA, err := mmlsWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmlsWriteGLB(outB, opts); err != nil {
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

	// Explicit width/depth/height scaling matches requested dimensions.
	if math.Abs(repA.Width-3.6) > 1e-3 || math.Abs(repA.Depth-5.0) > 1e-3 || math.Abs(repA.Height-4.2) > 1e-3 {
		t.Fatalf("expected scaled dims (3.6, 5.0, 4.2), got (%.4f, %.4f, %.4f)", repA.Width, repA.Depth, repA.Height)
	}

	// Beam toggle increases triangle count.
	optsNoBeam := opts
	optsNoBeam.Beam = false
	_, repNoBeam, err := mmlsBuild(optsNoBeam)
	if err != nil {
		t.Fatalf("build without beam: %v", err)
	}
	if repA.Triangles <= repNoBeam.Triangles {
		t.Fatalf("expected beam=true (%d tris) > beam=false (%d tris)", repA.Triangles, repNoBeam.Triangles)
	}
}

func TestMeshMiningLaserCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTurret := filepath.Join(dir, "turret.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mininglaser",
		"-style", "turret",
		"-width", "4.0",
		"-depth", "4.5",
		"-height", "3.2",
		"-elevation", "22",
		"-yaw", "-30",
		"-beam=true",
		"-beam-color", "violet",
		"-segments", "16",
		"-seed", "7",
		"-json",
		"-o", outTurret,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mininglaser turret exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmlsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTurret ||
		doc.Style != "turret" || doc.BeamColor != "violet" || !doc.Beam || !doc.HasEmissive ||
		doc.Submeshes != int(mmlsSlotCount) || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outTurret)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != int(mmlsSlotCount) {
		t.Fatalf("expected %d materials in GLB, got %d", mmlsSlotCount, len(g.Materials))
	}

	// Plain text run for tripod style.
	outTripod := filepath.Join(dir, "tripod.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "mininglaser",
		"-style", "tripod",
		"-beam-color", "amber",
		"-o", outTripod,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh mininglaser tripod exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTripod) || !strings.Contains(stdout.String(), "style=tripod") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMiningLaserCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "mininglaser"},
		{"gen", "mesh", "mininglaser", "extra.glb", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-beam-color", "green", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-width", "0", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-height", "0", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-elevation", "80", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-elevation", "-40", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-yaw", "200", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "mininglaser", "-segments", "60", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
