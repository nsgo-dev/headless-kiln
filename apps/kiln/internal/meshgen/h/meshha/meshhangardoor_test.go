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
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshHangarDoorStylesAndValidity(t *testing.T) {
	styles := []string{
		mhgdStyleBlast,
		mhgdStyleIris,
		mhgdStyleForcefield,
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mhgdBuildScene(mhgdOptions{
				Style:   style,
				Width:   12.0,
				Height:  8.0,
				Depth:   2.2,
				Open:    0.15,
				Beacons: true,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("mhgdBuildScene(%s) error: %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style=%q want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("expected at least 5 multi-material submeshes for %s, got %d", style, rep.Submeshes)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected emissive beacons/lights for %s", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected %s grounded at y=0, got minY=%v", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 4.0 {
				t.Fatalf("expected full hangar height for %s, got maxY=%v", style, rep.BoundsMax[1])
			}

			sawForcefield := false
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					if part.Material.Name == "hangardoor_forcefield" {
						sawForcefield = true
						if part.Material.AlphaMode != render3d.AlphaBlend || !part.Material.DoubleSided {
							t.Fatalf("expected forcefield material to be AlphaBlend+DoubleSided, got %+v", part.Material)
						}
					}
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("part %s has 0 vertices", part.Material.Name)
					}
					if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute mismatch: pos=%d norm=%d uv=%d",
							part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %s invalid index count %d", part.Material.Name, len(part.Mesh.Indices))
					}
					for i, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("part %s non-finite position[%d]=%+v", part.Material.Name, i, p)
						}
					}
					for i, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("part %s non-unit normal[%d]=%+v (len=%v)", part.Material.Name, i, n, l)
						}
					}
					for i, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s non-finite uv[%d]=%+v", part.Material.Name, i, uv)
						}
					}
					for i, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index[%d]=%d out of range [0,%d)", part.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
			if style == mhgdStyleForcefield && !sawForcefield {
				t.Fatalf("expected hangardoor_forcefield submesh in forcefield style")
			}
		})
	}
}

func TestMeshHangarDoorOpenAndBeacons(t *testing.T) {
	// Blast gate: disabling beacons removes emissive geometry and lowers triangle count.
	_, fullRep, err := mhgdBuildScene(mhgdOptions{
		Style:   mhgdStyleBlast,
		Width:   12.0,
		Height:  8.0,
		Depth:   2.2,
		Open:    0.0,
		Beacons: true,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("blast full: %v", err)
	}
	_, noBeaconRep, err := mhgdBuildScene(mhgdOptions{
		Style:   mhgdStyleBlast,
		Width:   12.0,
		Height:  8.0,
		Depth:   2.2,
		Open:    0.0,
		Beacons: false,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("blast no-beacons: %v", err)
	}
	if noBeaconRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected -beacons=false to reduce triangles: full=%d noBeacon=%d", fullRep.Triangles, noBeaconRep.Triangles)
	}
	if noBeaconRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false for blast gate with -beacons=false")
	}

	// Blast gate: opening shifts door leaves outward, widening the X span.
	_, openBlastRep, err := mhgdBuildScene(mhgdOptions{
		Style:   mhgdStyleBlast,
		Width:   12.0,
		Height:  8.0,
		Depth:   2.2,
		Open:    0.85,
		Beacons: true,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("blast open: %v", err)
	}
	if openBlastRep.BoundsMax[0] <= fullRep.BoundsMax[0] {
		t.Fatalf("expected open blast gate leaves to extend X bounds: closed=%.3f open=%.3f", fullRep.BoundsMax[0], openBlastRep.BoundsMax[0])
	}

	// Iris door: closed vs open changes geometry (central locking hub disappears when open).
	_, closedIrisRep, err := mhgdBuildScene(mhgdOptions{
		Style:   mhgdStyleIris,
		Width:   10.0,
		Height:  10.0,
		Depth:   2.0,
		Open:    0.0,
		Beacons: false,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("iris closed: %v", err)
	}
	_, openIrisRep, err := mhgdBuildScene(mhgdOptions{
		Style:   mhgdStyleIris,
		Width:   10.0,
		Height:  10.0,
		Depth:   2.0,
		Open:    0.8,
		Beacons: false,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("iris open: %v", err)
	}
	if closedIrisRep.Triangles == openIrisRep.Triangles {
		t.Fatalf("expected closed and open iris door to differ in geometry, both had %d triangles", closedIrisRep.Triangles)
	}
}

func TestMeshHangarDoorDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mhgdOptions{
		Style:   mhgdStyleBlast,
		Width:   14.0,
		Height:  9.0,
		Depth:   2.4,
		Open:    0.25,
		Beacons: true,
		Seed:    42,
	}
	if _, err := mhgdWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhgdWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical GLBs for same seed/options (lenA=%d lenB=%d)", len(dataA), len(dataB))
	}
}

func TestMeshHangarDoorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBlast := filepath.Join(dir, "blast.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hangardoor",
		"-style", "blast",
		"-width", "14",
		"-height", "9",
		"-depth", "2.4",
		"-open", "0.2",
		"-beacons=true",
		"-seed", "11",
		"-json",
		"-o", outBlast,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hangardoor blast exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhgdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBlast ||
		doc.Style != "blast" || doc.Width != 14 || doc.Height != 9 || doc.Depth != 2.4 ||
		!doc.Beacons || !doc.HasEmissive || doc.Submeshes < 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outBlast)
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

	// Plain text run for forcefield launch bay gate.
	outField := filepath.Join(dir, "forcefield.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hangardoor",
		"-style", "forcefield",
		"-width", "16",
		"-height", "10",
		"-o", outField,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hangardoor forcefield exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outField) || !strings.Contains(stdout.String(), "style=forcefield") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHangarDoorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hangardoor"},
		{"gen", "mesh", "hangardoor", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hangardoor", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "hangardoor", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "hangardoor", "-width", "100", "-o", outPath},
		{"gen", "mesh", "hangardoor", "-height", "0", "-o", outPath},
		{"gen", "mesh", "hangardoor", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "hangardoor", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "hangardoor", "-open", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
