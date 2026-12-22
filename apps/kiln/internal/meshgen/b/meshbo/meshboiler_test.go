package meshbo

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

func TestMeshBoilerAllPresetsAndValidity(t *testing.T) {
	presets := []string{"industrial", "basement", "steampunk", "marine", "tank", "dual"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mblrDefaultOptions()
			opts.Preset = preset

			built, rep, err := mblrBuild(opts)
			if err != nil {
				t.Fatalf("mblrBuild(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s: empty geometry verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("preset %s: expected at least 5 material submeshes, got %d", preset, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: expected grounded BoundsMin.Y=0, got %v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s: expected positive height, got %v", preset, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for pi, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %d: attribute count mismatch pos=%d norm=%d uv=%d",
							preset, pi, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %d: invalid index count %d", preset, pi, len(p.Mesh.Indices))
					}
					for vi, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %d vert %d: non-finite position %v", preset, pi, vi, pos)
						}
					}
					for ni, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %d norm %d: non-unit normal %v (len=%f)", preset, pi, ni, n, l)
						}
					}
					for ii, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %d idx %d: out of range %d >= %d", preset, pi, ii, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshBoilerFlagsAndFinishes(t *testing.T) {
	base := mblrDefaultOptions()
	_, repFull, err := mblrBuild(base)
	if err != nil {
		t.Fatalf("full build: %v", err)
	}

	noPipes := base
	noPipes.Pipes = false
	_, repNoPipes, err := mblrBuild(noPipes)
	if err != nil {
		t.Fatalf("no-pipes build: %v", err)
	}
	if repNoPipes.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles without pipes: full=%d noPipes=%d", repFull.Triangles, repNoPipes.Triangles)
	}

	noGlow := base
	noGlow.Glow = false
	_, repNoGlow, err := mblrBuild(noGlow)
	if err != nil {
		t.Fatalf("no-glow build: %v", err)
	}
	if repNoGlow.Submeshes >= repFull.Submeshes {
		t.Fatalf("expected fewer submeshes without glow: full=%d noGlow=%d", repFull.Submeshes, repNoGlow.Submeshes)
	}

	noGauges := base
	noGauges.Gauges = false
	_, repNoGauges, err := mblrBuild(noGauges)
	if err != nil {
		t.Fatalf("no-gauges build: %v", err)
	}
	if repNoGauges.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer triangles without gauges: full=%d noGauges=%d", repFull.Triangles, repNoGauges.Triangles)
	}

	scaled := base
	scaled.Scale = 2.0
	_, repScaled, err := mblrBuild(scaled)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repFull.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", repFull.BoundsMax[1]*2.0, repScaled.BoundsMax[1])
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled mesh grounded at y=0, got %v", repScaled.BoundsMin)
	}

	for _, finish := range []string{"iron", "rusted", "copper", "industrial", "green"} {
		opts := base
		opts.Finish = finish
		_, rep, err := mblrBuild(opts)
		if err != nil {
			t.Fatalf("finish %s: %v", finish, err)
		}
		if rep.Finish != finish {
			t.Fatalf("expected finish %q, got %q", finish, rep.Finish)
		}
	}
}

func TestMeshBoilerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mblrDefaultOptions()
	opts.Preset = "steampunk"
	opts.Seed = 1337

	if _, err := mblrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mblrWriteGLB(outB, opts); err != nil {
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

func TestMeshBoilerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outInd := filepath.Join(dir, "industrial.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "boiler",
		"-preset", "industrial",
		"-finish", "rusted",
		"-scale", "1.25",
		"-pipes=true",
		"-glow=true",
		"-gauges=true",
		"-seed", "99",
		"-json",
		"-out", outInd,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshboiler industrial exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mblrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outInd ||
		doc.Preset != "industrial" || doc.Finish != "rusted" || doc.Seed != 99 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outInd)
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

	// Plain text run for dual preset.
	outDual := filepath.Join(dir, "dual.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "boiler",
		"-preset", "dual",
		"-out", outDual,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshboiler dual exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDual) || !strings.Contains(stdout.String(), "preset=dual") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBoilerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "boiler"},
		{"gen", "mesh", "boiler", "extra.glb", "-out", outPath},
		{"gen", "mesh", "boiler", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "boiler", "-finish", "gold", "-out", outPath},
		{"gen", "mesh", "boiler", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "boiler", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
