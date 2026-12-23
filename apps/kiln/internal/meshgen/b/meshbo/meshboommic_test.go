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

func TestMeshBoomMicAllStylesAndValidity(t *testing.T) {
	styles := []string{mbmmcStyleStudio, mbmmcStyleField, mbmmcStyleSoundCart}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mbmmcBuild(mbmmcOptions{
				Style: style,
				Angle: mbmmcDefaultAngle,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mbmmcBuild(%s): %v", style, err)
			}
			if rep.Style != style || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 7 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			for axis := 0; axis < 3; axis++ {
				if rep.BoundsMax[axis] <= rep.BoundsMin[axis] {
					t.Fatalf("%s: degenerate bounds on axis %d: min=%v max=%v", style, axis, rep.BoundsMin, rep.BoundsMax)
				}
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit=true", style)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: drawable/parts mismatch", style)
			}

			for _, part := range built.Drawables[0].Parts {
				pos := part.Mesh.Positions
				nrm := part.Mesh.Normals
				uvs := part.Mesh.UVs
				idx := part.Mesh.Indices
				if len(pos) == 0 || len(pos) != len(nrm) || len(pos) != len(uvs) {
					t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uvs=%d",
						style, part.Material.Name, len(pos), len(nrm), len(uvs))
				}
				if len(idx) == 0 || len(idx)%3 != 0 {
					t.Fatalf("%s/%s: invalid index count %d", style, part.Material.Name, len(idx))
				}
				for i, p := range pos {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %+v", style, part.Material.Name, i, p)
					}
					n := nrm[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", style, part.Material.Name, i, nl, n)
					}
					uv := uvs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, part.Material.Name, i, uv)
					}
				}
				for _, k := range idx {
					if int(k) >= len(pos) {
						t.Fatalf("%s/%s: index %d out of range %d", style, part.Material.Name, k, len(pos))
					}
				}
			}

			// Verify GLB serialization and reload with gltf.Load.
			outPath := filepath.Join(t.TempDir(), style+".glb")
			wrep, err := mbmmcWriteGLB(outPath, mbmmcOptions{
				Style: style,
				Angle: mbmmcDefaultAngle,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mbmmcWriteGLB(%s): %v", style, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb(%s): %v", style, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != wrep.Submeshes {
				t.Fatalf("%s: GLB materials=%d want %d", style, len(g.Materials), wrep.Submeshes)
			}
		})
	}
}

func TestMeshBoomMicLitToggleAndParameters(t *testing.T) {
	// -lit=false disables emissive materials while keeping geometry identical.
	litBuilt, litRep, err := mbmmcBuild(mbmmcOptions{
		Style: mbmmcStyleSoundCart,
		Angle: 20,
		Lit:   true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	unlitBuilt, unlitRep, err := mbmmcBuild(mbmmcOptions{
		Style: mbmmcStyleSoundCart,
		Angle: 20,
		Lit:   false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if !litRep.HasEmissive || unlitRep.HasEmissive {
		t.Fatalf("expected lit HasEmissive=true and unlit=false, got lit=%t unlit=%t", litRep.HasEmissive, unlitRep.HasEmissive)
	}
	if litRep.Triangles != unlitRep.Triangles || litRep.Vertices != unlitRep.Vertices {
		t.Fatalf("lit toggle changed topology: lit=(%d,%d) unlit=(%d,%d)",
			litRep.Vertices, litRep.Triangles, unlitRep.Vertices, unlitRep.Triangles)
	}
	for _, part := range unlitBuilt.Drawables[0].Parts {
		if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
			t.Fatalf("unlit part %s unexpectedly has emissive %+v", part.Material.Name, part.Material.Emissive)
		}
	}
	litEmissiveParts := 0
	for _, part := range litBuilt.Drawables[0].Parts {
		if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
			litEmissiveParts++
		}
	}
	if litEmissiveParts < 2 {
		t.Fatalf("expected at least 2 emissive materials when lit=true, got %d", litEmissiveParts)
	}

	// Larger -reach extends +X bounds.
	_, shortRep, err := mbmmcBuild(mbmmcOptions{Style: mbmmcStyleStudio, Reach: 1.2, Angle: 10, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("short reach: %v", err)
	}
	_, longRep, err := mbmmcBuild(mbmmcOptions{Style: mbmmcStyleStudio, Reach: 3.0, Angle: 10, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("long reach: %v", err)
	}
	if longRep.BoundsMax[0] <= shortRep.BoundsMax[0]+1.0 {
		t.Fatalf("expected longer reach to extend +X bounds: short=%.3f long=%.3f", shortRep.BoundsMax[0], longRep.BoundsMax[0])
	}

	// Higher -angle increases max Y bounds.
	_, flatRep, err := mbmmcBuild(mbmmcOptions{Style: mbmmcStyleField, Reach: 2.0, Angle: 0, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("flat angle: %v", err)
	}
	_, highRep, err := mbmmcBuild(mbmmcOptions{Style: mbmmcStyleField, Reach: 2.0, Angle: 45, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("high angle: %v", err)
	}
	if highRep.BoundsMax[1] <= flatRep.BoundsMax[1]+0.8 {
		t.Fatalf("expected higher angle to raise maxY: flat=%.3f high=%.3f", flatRep.BoundsMax[1], highRep.BoundsMax[1])
	}
}

func TestMeshBoomMicDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mbmmcOptions{
		Style:  mbmmcStyleSoundCart,
		Width:  0.85,
		Depth:  0.66,
		Height: 1.30,
		Reach:  1.90,
		Angle:  24.0,
		Lit:    true,
		Seed:   99,
	}
	if _, err := mbmmcWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbmmcWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-for-byte deterministic GLB output for identical seed and options")
	}
}

func TestMeshBoomMicCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCart := filepath.Join(dir, "soundcart.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "boommic",
		"-style", "soundcart",
		"-width", "0.84",
		"-depth", "0.64",
		"-height", "1.28",
		"-reach", "1.80",
		"-angle", "22",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outCart,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh boommic soundcart exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbmmcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCart ||
		doc.Style != "soundcart" || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("soundcart not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	// Plain text run for field style with -lit=false.
	outField := filepath.Join(dir, "field.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "boommic",
		"-style", "field",
		"-lit=false",
		"-o", outField,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh boommic field exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), outField) || !strings.Contains(stdout.String(), "style=field") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBoomMicCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "boommic"},
		{"gen", "mesh", "boommic", "extra.glb", "-o", outPath},
		{"gen", "mesh", "boommic", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "boommic", "-width", "0", "-o", outPath},
		{"gen", "mesh", "boommic", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "boommic", "-depth", "99", "-o", outPath},
		{"gen", "mesh", "boommic", "-height", "0.05", "-o", outPath},
		{"gen", "mesh", "boommic", "-reach", "0.1", "-o", outPath},
		{"gen", "mesh", "boommic", "-angle", "90", "-o", outPath},
		{"gen", "mesh", "boommic", "-angle", "-60", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d want %d (stderr=%q)", args, code, ExitUsage, stderr.String())
		}
	}
}
