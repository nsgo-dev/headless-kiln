package meshte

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

func TestMeshTennisNetAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{name: mtnntStyleChampionship, minMats: 9},
		{name: mtnntStylePark, minMats: 9},
		{name: mtnntStyleVolleyball, minMats: 9},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mtnntBuild(mtnntOptions{
				Style: tc.name,
				Props: true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mtnntBuild(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name || rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < tc.minMats {
				t.Fatalf("unexpected report for %s: %+v", tc.name, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", tc.name, rep.BoundsMin)
			}
			for axis := 0; axis < 3; axis++ {
				if rep.BoundsMax[axis] <= rep.BoundsMin[axis] {
					t.Fatalf("%s: degenerate bounds on axis %d: min=%v max=%v", tc.name, axis, rep.BoundsMin, rep.BoundsMax)
				}
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: drawable/parts mismatch", tc.name)
			}

			for _, part := range built.Drawables[0].Parts {
				pos := part.Mesh.Positions
				nrm := part.Mesh.Normals
				uvs := part.Mesh.UVs
				idx := part.Mesh.Indices
				if len(pos) == 0 || len(pos) != len(nrm) || len(pos) != len(uvs) {
					t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uvs=%d",
						tc.name, part.Material.Name, len(pos), len(nrm), len(uvs))
				}
				if len(idx) == 0 || len(idx)%3 != 0 {
					t.Fatalf("%s/%s: invalid index count %d", tc.name, part.Material.Name, len(idx))
				}
				for i, p := range pos {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %+v", tc.name, part.Material.Name, i, p)
					}
					n := nrm[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", tc.name, part.Material.Name, i, nl, n)
					}
					uv := uvs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s/%s: non-finite UV at %d: %+v", tc.name, part.Material.Name, i, uv)
					}
				}
				for _, k := range idx {
					if int(k) >= len(pos) {
						t.Fatalf("%s/%s: index %d out of range %d", tc.name, part.Material.Name, k, len(pos))
					}
				}
			}

			// Verify GLB export and gltf.Load validity.
			outPath := filepath.Join(t.TempDir(), tc.name+".glb")
			wrep, err := mtnntWriteGLB(outPath, mtnntOptions{
				Style: tc.name,
				Props: true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mtnntWriteGLB(%s): %v", tc.name, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb(%s): %v", tc.name, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != wrep.Submeshes {
				t.Fatalf("%s: GLB materials=%d want %d", tc.name, len(g.Materials), wrep.Submeshes)
			}
		})
	}
}

func TestMeshTennisNetPropsToggleAndDimensions(t *testing.T) {
	// -props=false omits umpire chair, rackets, and balls while staying grounded.
	for _, style := range []string{mtnntStyleChampionship, mtnntStylePark, mtnntStyleVolleyball} {
		_, withProps, err := mtnntBuild(mtnntOptions{Style: style, Props: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s with props: %v", style, err)
		}
		_, noProps, err := mtnntBuild(mtnntOptions{Style: style, Props: false, Seed: 7})
		if err != nil {
			t.Fatalf("%s without props: %v", style, err)
		}
		if withProps.Triangles <= noProps.Triangles {
			t.Fatalf("%s: expected props=true to add triangles: with=%d without=%d", style, withProps.Triangles, noProps.Triangles)
		}
		if math.Abs(noProps.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s without props not grounded: %v", style, noProps.BoundsMin)
		}
	}

	// Custom width and height change X and Y spans accordingly.
	_, narrowRep, err := mtnntBuild(mtnntOptions{Style: mtnntStylePark, Width: 6.0, Height: 0.9, Props: false, Seed: 1})
	if err != nil {
		t.Fatalf("narrow build: %v", err)
	}
	_, wideRep, err := mtnntBuild(mtnntOptions{Style: mtnntStylePark, Width: 14.0, Height: 1.5, Props: false, Seed: 1})
	if err != nil {
		t.Fatalf("wide build: %v", err)
	}
	if (wideRep.BoundsMax[0] - wideRep.BoundsMin[0]) <= (narrowRep.BoundsMax[0]-narrowRep.BoundsMin[0])+6.0 {
		t.Fatalf("expected wider span to grow X bounds: narrow=%v..%v wide=%v..%v",
			narrowRep.BoundsMin[0], narrowRep.BoundsMax[0], wideRep.BoundsMin[0], wideRep.BoundsMax[0])
	}
	if wideRep.BoundsMax[1] <= narrowRep.BoundsMax[1]+0.45 {
		t.Fatalf("expected taller height to grow Y bounds: narrow=%.3f wide=%.3f", narrowRep.BoundsMax[1], wideRep.BoundsMax[1])
	}
}

func TestMeshTennisNetDeterminismAndCLI(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "net_a.glb")
	outB := filepath.Join(dir, "net_b.glb")

	argsA := []string{
		"gen", "mesh", "tennisnet",
		"-style", "championship",
		"-width", "12.5",
		"-depth", "1.8",
		"-height", "1.10",
		"-props=true",
		"-seed", "99",
		"-json",
		"-o", outA,
	}
	argsB := []string{
		"gen", "mesh", "tennisnet",
		"-style", "championship",
		"-width", "12.5",
		"-depth", "1.8",
		"-height", "1.10",
		"-props=true",
		"-seed", "99",
		"-json",
		"-o", outB,
	}

	var stdoutA, stderrA, stdoutB, stderrB bytes.Buffer
	if code := Run(argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A exit %d: stderr=%s stdout=%s", code, stderrA.String(), stdoutA.String())
	}
	if code := Run(argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B exit %d: stderr=%s stdout=%s", code, stderrB.String(), stdoutB.String())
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
		t.Fatalf("expected byte-for-byte deterministic GLB output for identical flags and seed")
	}

	var doc mtnntResult
	if err := json.Unmarshal(stdoutA.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdoutA.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outA ||
		doc.Style != mtnntStyleChampionship || doc.Width != 12.5 || doc.Depth != 1.8 ||
		doc.Height != 1.10 || !doc.Props || doc.Seed != 99 {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}

	// Plain text output path.
	outPlain := filepath.Join(dir, "volleyball_plain.glb")
	var stdoutP, stderrP bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tennisnet",
		"-style", "volleyball",
		"-props=false",
		"-o", outPlain,
	}, nil, &stdoutP, &stderrP); code != ExitOK {
		t.Fatalf("plain run exit %d: %s", code, stderrP.String())
	}
	if !strings.Contains(stdoutP.String(), outPlain) || !strings.Contains(stdoutP.String(), "style=volleyball") {
		t.Fatalf("unexpected plain output: %q", stdoutP.String())
	}
}

func TestMeshTennisNetUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tennisnet"},
		{"gen", "mesh", "tennisnet", "extra.glb", "-o", outPath},
		{"gen", "mesh", "tennisnet", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "tennisnet", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "tennisnet", "-width", "25.0", "-o", outPath},
		{"gen", "mesh", "tennisnet", "-depth", "0.05", "-o", outPath},
		{"gen", "mesh", "tennisnet", "-depth", "10.0", "-o", outPath},
		{"gen", "mesh", "tennisnet", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "tennisnet", "-height", "6.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
