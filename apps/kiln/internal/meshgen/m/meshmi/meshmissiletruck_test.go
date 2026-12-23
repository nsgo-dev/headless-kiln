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

func TestMeshMissileTruckAllStylesAndValidity(t *testing.T) {
	styles := []string{"mlrs", "sam", "scifi"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mmstkDefaultOptions()
			opts.Style = style

			built, rep, err := mmstkBuild(opts)
			if err != nil {
				t.Fatalf("mmstkBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("style %s: empty geometry verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 9 {
				t.Fatalf("style %s: expected at least 9 material submeshes, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded BoundsMin.Y=0, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 3.0 {
				t.Fatalf("style %s: expected elevated truck height > 3.0m, got %.3f", style, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %d: attribute count mismatch pos=%d norm=%d uv=%d",
							style, pi, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d: invalid index count %d", style, pi, len(p.Mesh.Indices))
					}
					for vi, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %d vert %d: non-finite position %v", style, pi, vi, pos)
						}
					}
					for ni, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d norm %d: non-unit normal %v (len=%f)", style, pi, ni, n, l)
						}
					}
					for ui, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d uv %d: non-finite uv %v", style, pi, ui, uv)
						}
					}
					for ii, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %d idx %d: out of range %d >= %d", style, pi, ii, idx, nVerts)
						}
					}
				}
			}

			// Verify exported GLB loads cleanly via gltf.Load.
			outPath := filepath.Join(t.TempDir(), style+".glb")
			if _, err := mmstkWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mmstkWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			if _, err := gltf.Load(data, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", outPath, err)
			}
		})
	}
}

func TestMeshMissileTruckElevSlewLitVariations(t *testing.T) {
	// Higher elevation should increase BoundsMax.Y while remaining grounded at Y=0.
	lowOpts := mmstkDefaultOptions()
	lowOpts.Style = "sam"
	lowOpts.Elev = 5.0
	_, lowRep, err := mmstkBuild(lowOpts)
	if err != nil {
		t.Fatalf("mmstkBuild low elev: %v", err)
	}

	highOpts := lowOpts
	highOpts.Elev = 65.0
	_, highRep, err := mmstkBuild(highOpts)
	if err != nil {
		t.Fatalf("mmstkBuild high elev: %v", err)
	}
	if highRep.BoundsMax[1] <= lowRep.BoundsMax[1]+1.0 {
		t.Fatalf("expected elevated launcher to increase BoundsMax.Y: low=%.3f high=%.3f", lowRep.BoundsMax[1], highRep.BoundsMax[1])
	}
	if math.Abs(highRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded high-elev truck, got BoundsMin.Y=%f", highRep.BoundsMin[1])
	}

	// Slewing the launcher 60 degrees should widen X bounds compared to slew=0.
	slew0Opts := mmstkDefaultOptions()
	slew0Opts.Style = "mlrs"
	slew0Opts.Elev = 20.0
	slew0Opts.Slew = 0.0
	_, slew0Rep, err := mmstkBuild(slew0Opts)
	if err != nil {
		t.Fatalf("mmstkBuild slew 0: %v", err)
	}

	slew60Opts := slew0Opts
	slew60Opts.Slew = 60.0
	_, slew60Rep, err := mmstkBuild(slew60Opts)
	if err != nil {
		t.Fatalf("mmstkBuild slew 60: %v", err)
	}
	width0 := slew0Rep.BoundsMax[0] - slew0Rep.BoundsMin[0]
	width60 := slew60Rep.BoundsMax[0] - slew60Rep.BoundsMin[0]
	if width60 <= width0+0.4 {
		t.Fatalf("expected slewing launcher to widen X span: slew0=%.3f slew60=%.3f", width0, width60)
	}

	// -lit=true vs -lit=false should toggle emissive materials on headlights/beacons/targeting strips.
	litOpts := mmstkDefaultOptions()
	litOpts.Style = "scifi"
	litOpts.Lit = true
	litBuilt, _, err := mmstkBuild(litOpts)
	if err != nil {
		t.Fatalf("mmstkBuild lit: %v", err)
	}
	unlitOpts := litOpts
	unlitOpts.Lit = false
	unlitBuilt, _, err := mmstkBuild(unlitOpts)
	if err != nil {
		t.Fatalf("mmstkBuild unlit: %v", err)
	}

	mmstkCountEmissive := func(partsLen int, check func(i int) bool) int {
		n := 0
		for i := 0; i < partsLen; i++ {
			if check(i) {
				n++
			}
		}
		return n
	}
	litParts := litBuilt.Drawables[0].Parts
	unlitParts := unlitBuilt.Drawables[0].Parts
	litCount := mmstkCountEmissive(len(litParts), func(i int) bool {
		e := litParts[i].Material.Emissive
		return e.X > 0 || e.Y > 0 || e.Z > 0
	})
	unlitCount := mmstkCountEmissive(len(unlitParts), func(i int) bool {
		e := unlitParts[i].Material.Emissive
		return e.X > 0 || e.Y > 0 || e.Z > 0
	})
	if litCount < 3 {
		t.Fatalf("expected at least 3 emissive materials when lit=true (scifi), got %d", litCount)
	}
	if unlitCount != 0 {
		t.Fatalf("expected 0 emissive materials when lit=false, got %d", unlitCount)
	}
}

func TestMeshMissileTruckNonUniformScalingNormals(t *testing.T) {
	opts := mmstkDefaultOptions()
	opts.Style = "scifi"
	opts.Width = 3.8
	opts.Depth = 11.2
	opts.Height = 4.1
	opts.Elev = 40.0
	opts.Slew = -35.0

	built, rep, err := mmstkBuild(opts)
	if err != nil {
		t.Fatalf("mmstkBuild custom scale: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin.Y=0, got %v", rep.BoundsMin)
	}
	for _, d := range built.Drawables {
		for pi, p := range d.Parts {
			for ni, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
					t.Fatalf("part %d norm %d non-unit after non-uniform scale: len=%f", pi, ni, l)
				}
			}
		}
	}
}

func TestMeshMissileTruckDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mmstkDefaultOptions()
	opts.Style = "mlrs"
	opts.Elev = 32.5
	opts.Slew = -18.0
	opts.Seed = 2026

	if _, err := mmstkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmstkWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(dataA), len(dataB))
	}
}

func TestMeshMissileTruckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "mlrs.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "missiletruck",
		"-style", "mlrs",
		"-width", "3.2",
		"-depth", "10.0",
		"-height", "3.6",
		"-elev", "45",
		"-slew", "25",
		"-lit=true",
		"-seed", "77",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh missiletruck mlrs exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmstkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Style != "mlrs" || doc.Elev != 45 || doc.Slew != 25 || !doc.Lit || doc.Seed != 77 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load(%s): %v", outPath, err)
	}

	// Verify CLI validation errors return ExitUsage.
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"missing -o", []string{"gen", "mesh", "missiletruck"}, "-o"},
		{"positional arg", []string{"gen", "mesh", "missiletruck", "-o", filepath.Join(dir, "p.glb"), "extra"}, "positional"},
		{"unknown style", []string{"gen", "mesh", "missiletruck", "-style", "unknown", "-o", filepath.Join(dir, "s.glb")}, "-style"},
		{"bad width", []string{"gen", "mesh", "missiletruck", "-width", "0", "-o", filepath.Join(dir, "w.glb")}, "-width"},
		{"bad elev high", []string{"gen", "mesh", "missiletruck", "-elev", "85", "-o", filepath.Join(dir, "e.glb")}, "-elev"},
		{"bad elev low", []string{"gen", "mesh", "missiletruck", "-elev", "-5", "-o", filepath.Join(dir, "e2.glb")}, "-elev"},
		{"bad slew", []string{"gen", "mesh", "missiletruck", "-slew", "120", "-o", filepath.Join(dir, "sw.glb")}, "-slew"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var errOut, errErr bytes.Buffer
			if code := Run(tc.args, nil, &errOut, &errErr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage, got %d (stderr=%q)", tc.name, code, errErr.String())
			}
			if !strings.Contains(errErr.String(), tc.wantErr) {
				t.Fatalf("%s: expected %q in stderr, got %q", tc.name, tc.wantErr, errErr.String())
			}
		})
	}
}
