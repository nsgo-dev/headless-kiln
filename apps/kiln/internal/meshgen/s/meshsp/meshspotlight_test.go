package meshsp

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

func TestMeshSpotlightAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{"studio", "movinghead", "searchlight", "worklight", "followspot", "parcan"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := msplBuildScene(msplOptions{
				Preset:    preset,
				Scale:     1.0,
				Tilt:      15.0,
				Lit:       true,
				Barndoors: true,
				Seed:      7,
			})
			if err != nil {
				t.Fatalf("msplBuildScene(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s produced empty geometry: %+v", preset, rep)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("preset %s expected >= 5 material submeshes, got %d", preset, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("preset %s not grounded on Y=0: boundsMin=%v boundsMax=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("preset %s degenerate height: boundsMin=%v boundsMax=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for pi, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("preset %s part %d invalid counts: pos=%d idx=%d", preset, pi, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("preset %s part %d attribute mismatch: pos=%d norm=%d uv=%d", preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for vi, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s part %d vert %d non-finite position: %v", preset, pi, vi, p)
						}
					}
					for ni, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %d normal %d not unit length (len=%v): %v", preset, pi, ni, l, n)
						}
					}
					for ii, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("preset %s part %d index %d out of range: %d >= %d", preset, pi, ii, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshSpotlightFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical inputs produce byte-identical GLBs.
	opts := msplOptions{
		Preset:    "studio",
		Scale:     1.0,
		Tilt:      20.0,
		Lit:       true,
		Barndoors: true,
		Color:     "black",
		Seed:      42,
	}
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	if _, err := msplWriteGLB(outA, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := msplWriteGLB(outB, opts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical GLB output, got %d vs %d bytes", len(bytesA), len(bytesB))
	}

	// -lit=false removes the volumetric beam cone submesh and zeroes lens emissive.
	builtLit, repLit, err := msplBuildScene(opts)
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	optsUnlit := opts
	optsUnlit.Lit = false
	builtUnlit, repUnlit, err := msplBuildScene(optsUnlit)
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	if repLit.Submeshes != repUnlit.Submeshes+1 {
		t.Fatalf("expected lit to have 1 more submesh (beam cone) than unlit: lit=%d unlit=%d", repLit.Submeshes, repUnlit.Submeshes)
	}
	if len(builtLit.Drawables) == 0 || len(builtUnlit.Drawables) == 0 {
		t.Fatalf("expected non-empty drawables")
	}

	// -barndoors=false reduces triangle count.
	optsNoDoors := opts
	optsNoDoors.Barndoors = false
	_, repNoDoors, err := msplBuildScene(optsNoDoors)
	if err != nil {
		t.Fatalf("build no barndoors: %v", err)
	}
	if repNoDoors.Triangles >= repLit.Triangles {
		t.Fatalf("expected -barndoors=false to have fewer triangles: with=%d without=%d", repLit.Triangles, repNoDoors.Triangles)
	}

	// -scale doubles overall height while staying grounded on Y=0.
	optsScaled := opts
	optsScaled.Scale = 2.0
	_, repScaled, err := msplBuildScene(optsScaled)
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	if math.Abs(repScaled.BoundsMin[1]) > 1e-3 {
		t.Fatalf("scaled mesh not grounded: minY=%v", repScaled.BoundsMin[1])
	}
	if math.Abs(repScaled.BoundsMax[1]-repLit.BoundsMax[1]*2.0) > 1e-2 {
		t.Fatalf("expected scaled maxY %.4f, got %.4f", repLit.BoundsMax[1]*2.0, repScaled.BoundsMax[1])
	}

	// -tilt changes upper bounds when tilting steeply upward vs downward.
	optsUp := opts
	optsUp.Tilt = 70.0
	optsDown := opts
	optsDown.Tilt = -40.0
	_, repUp, err := msplBuildScene(optsUp)
	if err != nil {
		t.Fatalf("build tilt up: %v", err)
	}
	_, repDown, err := msplBuildScene(optsDown)
	if err != nil {
		t.Fatalf("build tilt down: %v", err)
	}
	if repUp.BoundsMax[1] <= repDown.BoundsMax[1] {
		t.Fatalf("expected upward tilt maxY (%v) > downward tilt maxY (%v)", repUp.BoundsMax[1], repDown.BoundsMax[1])
	}

	// All supported housing finish colors succeed and tag the housing material name.
	for _, c := range []string{"black", "silver", "yellow", "olive", "chrome"} {
		o := opts
		o.Color = c
		_, r, err := msplBuildScene(o)
		if err != nil {
			t.Fatalf("color %s failed: %v", c, err)
		}
		if r.Color != c || len(r.Materials) == 0 || !strings.Contains(r.Materials[0], c) {
			t.Fatalf("color %s mismatch: report=%+v", c, r)
		}
	}
}

func TestMeshSpotlightCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStudio := filepath.Join(dir, "studio.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "spotlight",
		"-preset", "studio",
		"-scale", "1.2",
		"-tilt", "25",
		"-lit=true",
		"-barndoors=true",
		"-color", "chrome",
		"-seed", "9",
		"-json",
		"-out", outStudio,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshspotlight studio exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msplResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStudio ||
		doc.Preset != "studio" || doc.Color != "chrome" || !doc.Lit || !doc.Barndoors ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
		t.Fatalf("unexpected json result: %+v", doc)
	}

	data, err := os.ReadFile(outStudio)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for searchlight preset.
	outSearch := filepath.Join(dir, "searchlight.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "spotlight",
		"-preset", "searchlight",
		"-tilt", "45",
		"-lit=false",
		"-barndoors=false",
		"-out", outSearch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshspotlight searchlight exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSearch) || !strings.Contains(stdout.String(), "preset=searchlight") || !strings.Contains(stdout.String(), "color=olive") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSpotlightCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "spotlight"},
		{"gen", "mesh", "spotlight", "extra.glb", "-out", outPath},
		{"gen", "mesh", "spotlight", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "spotlight", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "spotlight", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "spotlight", "-tilt", "-46", "-out", outPath},
		{"gen", "mesh", "spotlight", "-tilt", "76", "-out", outPath},
		{"gen", "mesh", "spotlight", "-color", "neonpink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
