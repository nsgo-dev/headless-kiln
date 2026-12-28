package clitests6

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func makeCLILowPolySphere(r, cy float64, segU, segV int) render3d.Mesh {
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	pos = append(pos, math3d.Vec3{X: 0, Y: float32(cy + r), Z: 0})
	nrm = append(nrm, math3d.Vec3{Y: 1})
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0})

	for iv := 1; iv < segV; iv++ {
		v := float64(iv) / float64(segV)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for iu := 0; iu < segU; iu++ {
			u := float64(iu) / float64(segU)
			theta := u * 2 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			pos = append(pos, math3d.Vec3{
				X: float32(r * nx),
				Y: float32(cy + r*ny),
				Z: float32(r * nz),
			})
			nrm = append(nrm, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	botIdx := uint32(len(pos))
	pos = append(pos, math3d.Vec3{X: 0, Y: float32(cy - r), Z: 0})
	nrm = append(nrm, math3d.Vec3{Y: -1})
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 1})

	for iu := 0; iu < segU; iu++ {
		next := (iu + 1) % segU
		idx = append(idx, 0, uint32(1+next), uint32(1+iu))
	}
	for iv := 0; iv < segV-2; iv++ {
		r0 := 1 + iv*segU
		r1 := 1 + (iv+1)*segU
		for iu := 0; iu < segU; iu++ {
			next := (iu + 1) % segU
			a := uint32(r0 + iu)
			b := uint32(r0 + next)
			c := uint32(r1 + iu)
			d := uint32(r1 + next)
			idx = append(idx, a, b, d, a, d, c)
		}
	}
	lastRing := 1 + (segV-2)*segU
	for iu := 0; iu < segU; iu++ {
		next := (iu + 1) % segU
		idx = append(idx, uint32(lastRing+iu), uint32(lastRing+next), botIdx)
	}

	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestLowPolyCLIGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outPath := filepath.Join(dir, "sphere-lowpoly.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "sphere", makeCLILowPolySphere(1.0, 1.0, 20, 14), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lowpoly", inPath,
		"-target-tris", "120",
		"-jitter", "0.02",
		"-color-var", "0.1",
		"-gradient-top", "#ff9944",
		"-gradient-bottom", "#335588",
		"-roughness", "0.85",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lowpoly exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc climatops.LowpolyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "lowpoly" {
		t.Fatalf("unexpected result header: ok=%v cmd=%q err=%q", doc.OK, doc.Command, doc.Error)
	}
	if doc.BeforeTriangles < 500 {
		t.Fatalf("beforeTriangles=%d, expected >=500", doc.BeforeTriangles)
	}
	if doc.AfterTriangles > 140 || doc.AfterTriangles < 60 {
		t.Fatalf("afterTriangles=%d, expected near 120", doc.AfterTriangles)
	}
	if doc.AfterVertices != doc.AfterTriangles*3 {
		t.Fatalf("flat-shaded afterVertices=%d, want %d", doc.AfterVertices, doc.AfterTriangles*3)
	}
	if doc.ReductionPercent <= 70 {
		t.Fatalf("reductionPercent=%.2f, expected >70", doc.ReductionPercent)
	}
	if doc.DistinctColors < 5 {
		t.Fatalf("distinctColors=%d, expected >=5", doc.DistinctColors)
	}
	if doc.Bounds.Size[1] < 1.5 {
		t.Fatalf("unexpected bounds size: %v", doc.Bounds.Size)
	}

	// Reload exported GLB and verify COLOR_0, roughness, and flat-shaded vertices survived.
	reloaded, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload output GLB failed: err=%v ds=%v", err, ds)
	}
	p := reloaded.Built.Drawables[0].Parts[0]
	if len(p.VertexColors) != len(p.Mesh.Positions) || len(p.VertexColors) == 0 {
		t.Fatalf("reloaded GLB missing COLOR_0: vc=%d pos=%d", len(p.VertexColors), len(p.Mesh.Positions))
	}
	if math.Abs(float64(p.Material.Roughness)-0.85) > 1e-3 {
		t.Fatalf("reloaded roughness=%v, want 0.85", p.Material.Roughness)
	}

	// Run a second time with same seed to verify byte-identical GLB output.
	outPath2 := filepath.Join(dir, "sphere-lowpoly-2.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"lowpoly", inPath,
		"-target-tris", "120",
		"-jitter", "0.02",
		"-color-var", "0.1",
		"-gradient-top", "#ff9944",
		"-gradient-bottom", "#335588",
		"-roughness", "0.85",
		"-seed", "7",
		"-o", outPath2,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lowpoly run 2 exit=%d stderr=%s", code, stderr.String())
	}
	b1, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read outPath: %v", err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read outPath2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB bytes, got %d vs %d", len(b1), len(b2))
	}
}

func TestLowPolyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "sphere", makeCLILowPolySphere(0.5, 0.5, 10, 8), math3d.TransformIdentity())

	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"lowpoly"}},
		{"bad ratio", []string{"lowpoly", inPath, "-ratio", "1.5"}},
		{"negative jitter", []string{"lowpoly", inPath, "-jitter", "-0.05"}},
		{"bad color-var", []string{"lowpoly", inPath, "-color-var", "2.0"}},
		{"bad gradient-top", []string{"lowpoly", inPath, "-gradient-top", "nope"}},
		{"bad output ext", []string{"lowpoly", inPath, "-o", filepath.Join(dir, "out.txt")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr); code != clicore.ExitUsage {
				t.Fatalf("expected ExitUsage (%d) for %s, got %d (stderr=%s)", clicore.ExitUsage, tc.name, code, stderr.String())
			}
		})
	}
}

// TestLowPolyWarnsOfMissedTarget takes a crate, whose planks each keep their triangles, below what it can reach.
func TestLowPolyWarnsOfMissedTarget(t *testing.T) {
	in := filepath.Join(t.TempDir(), "crate.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"gen", "mesh", "crate", "-o", in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("gen: exit %d %s", code, stderr.String())
	}
	for target, warn := range map[string]bool{"60": true, "150": false} {
		stdout.Reset()
		if code := cliassetgraph.Run([]string{"lowpoly", in, "-target-tris", target, "-o", in + ".low.glb", "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("lowpoly: exit %d %s", code, stderr.String())
		}
		var doc climatops.LowpolyResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if warned := len(doc.Diagnostics) == 1 && doc.Diagnostics[0].Code == diag.CodeLODTargetMissed; warned != warn {
			t.Errorf("-target-tris %s: %d triangles, diagnostics %+v", target, doc.AfterTriangles, doc.Diagnostics)
		}
	}
}
