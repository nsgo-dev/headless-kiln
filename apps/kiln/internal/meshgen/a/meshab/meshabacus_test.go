package meshab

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

func TestMeshAbacusAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name          string
		defaultFinish string
		minSubmeshes  int
	}{
		{name: "suanpan", defaultFinish: "rosewood", minSubmeshes: 4},
		{name: "soroban", defaultFinish: "ebony", minSubmeshes: 5},
		{name: "school", defaultFinish: "rainbow", minSubmeshes: 6},
		{name: "russian", defaultFinish: "bamboo", minSubmeshes: 5},
		{name: "roman", defaultFinish: "bronze", minSubmeshes: 3},
		{name: "merchant", defaultFinish: "rosewood", minSubmeshes: 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "abacus",
				"-preset", tc.name,
				"-columns", "11",
				"-value", "54321",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshabacus %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mabcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Finish != tc.defaultFinish ||
				doc.Columns != 11 || doc.Value != 54321 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("preset %s: got %d submeshes, want >= %d", tc.name, doc.Submeshes, tc.minSubmeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s: not grounded on y=0, boundsMin[1]=%v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s: degenerate vertical bounds %v..%v", tc.name, doc.BoundsMin[1], doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s: gltf materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshAbacusMeshValidityAndFlags(t *testing.T) {
	// Validate mesh invariants across presets and finishes.
	finishes := []string{"rosewood", "bamboo", "rainbow", "bronze", "ebony"}
	for _, fin := range finishes {
		built, rep, err := mabcBuild(mabcOptions{
			preset:  "suanpan",
			finish:  fin,
			scale:   1.0,
			columns: 9,
			value:   9876,
			stand:   false,
			seed:    3,
		})
		if err != nil {
			t.Fatalf("mabcBuild finish=%s: %v", fin, err)
		}
		if rep.vertices == 0 || rep.triangles == 0 {
			t.Fatalf("finish=%s: empty mesh", fin)
		}
		for _, dr := range built.Drawables {
			for _, part := range dr.Parts {
				nPos := len(part.Mesh.Positions)
				if nPos == 0 || len(part.Mesh.Normals) != nPos || len(part.Mesh.UVs) != nPos {
					t.Fatalf("finish=%s part %s: mismatched attribute lengths", fin, part.Material.Name)
				}
				if len(part.Mesh.Indices)%3 != 0 || len(part.Mesh.Indices) == 0 {
					t.Fatalf("finish=%s part %s: invalid index count %d", fin, part.Material.Name, len(part.Mesh.Indices))
				}
				for _, p := range part.Mesh.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("finish=%s part %s: non-finite vertex %v", fin, part.Material.Name, p)
					}
				}
				for _, n := range part.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("finish=%s part %s: non-unit normal %v (len=%v)", fin, part.Material.Name, n, l)
					}
				}
				for _, idx := range part.Mesh.Indices {
					if int(idx) >= nPos {
						t.Fatalf("finish=%s part %s: index %d out of range [0, %d)", fin, part.Material.Name, idx, nPos)
					}
				}
			}
		}
	}

	// Stand increases vertical height and triangle count.
	_, flatRep, err := mabcBuild(mabcOptions{preset: "soroban", finish: "ebony", scale: 1, columns: 13, value: 42, stand: false, seed: 1})
	if err != nil {
		t.Fatalf("flat soroban: %v", err)
	}
	_, standRep, err := mabcBuild(mabcOptions{preset: "soroban", finish: "ebony", scale: 1, columns: 13, value: 42, stand: true, seed: 1})
	if err != nil {
		t.Fatalf("stand soroban: %v", err)
	}
	if standRep.boundsMax[1] <= flatRep.boundsMax[1]*2.0 || standRep.triangles <= flatRep.triangles {
		t.Fatalf("expected stand to elevate soroban and add geometry: flat=%+v stand=%+v", flatRep, standRep)
	}

	// Columns increase width and triangle count.
	_, c7, err := mabcBuild(mabcOptions{preset: "suanpan", finish: "rosewood", scale: 1, columns: 7, value: 123, seed: 1})
	if err != nil {
		t.Fatalf("columns=7: %v", err)
	}
	_, c15, err := mabcBuild(mabcOptions{preset: "suanpan", finish: "rosewood", scale: 1, columns: 15, value: 123, seed: 1})
	if err != nil {
		t.Fatalf("columns=15: %v", err)
	}
	if c15.triangles <= c7.triangles || (c15.boundsMax[0]-c15.boundsMin[0]) <= (c7.boundsMax[0]-c7.boundsMin[0]) {
		t.Fatalf("expected 15 columns wider and denser than 7: c7=%+v c15=%+v", c7, c15)
	}

	// Scale doubles bounding box dimensions.
	_, s1, err := mabcBuild(mabcOptions{preset: "roman", finish: "bronze", scale: 1.0, columns: 9, value: 88, seed: 1})
	if err != nil {
		t.Fatalf("scale=1: %v", err)
	}
	_, s2, err := mabcBuild(mabcOptions{preset: "roman", finish: "bronze", scale: 2.0, columns: 9, value: 88, seed: 1})
	if err != nil {
		t.Fatalf("scale=2: %v", err)
	}
	if math.Abs((s2.boundsMax[0]-s2.boundsMin[0])-2.0*(s1.boundsMax[0]-s1.boundsMin[0])) > 1e-4 {
		t.Fatalf("expected scale=2 to double width: s1=%v s2=%v", s1.boundsMax[0]-s1.boundsMin[0], s2.boundsMax[0]-s2.boundsMin[0])
	}

	// Different values reposition beads deterministically.
	bZero, _, err := mabcBuild(mabcOptions{preset: "suanpan", finish: "rosewood", scale: 1, columns: 9, value: 0, seed: 1})
	if err != nil {
		t.Fatalf("value=0: %v", err)
	}
	bNum, _, err := mabcBuild(mabcOptions{preset: "suanpan", finish: "rosewood", scale: 1, columns: 9, value: 99999, seed: 1})
	if err != nil {
		t.Fatalf("value=99999: %v", err)
	}
	diffFound := false
	for i := range bZero.Drawables[0].Parts {
		p0 := bZero.Drawables[0].Parts[i].Mesh.Positions
		p1 := bNum.Drawables[0].Parts[i].Mesh.Positions
		if len(p0) != len(p1) {
			diffFound = true
			break
		}
		for j := range p0 {
			if math.Abs(float64(p0[j].Z-p1[j].Z)) > 1e-3 {
				diffFound = true
				break
			}
		}
	}
	if !diffFound {
		t.Fatalf("expected -value 0 and -value 99999 to move beads")
	}
}

func TestMeshAbacusDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	args := []string{"gen", "mesh", "abacus", "-preset", "merchant", "-columns", "13", "-value", "7731", "-stand", "-finish", "rosewood", "-seed", "42"}
	var stdoutA, stderrA bytes.Buffer
	if code := Run(append(append([]string{}, args...), "-out", outA), nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed (%d): %s", code, stderrA.String())
	}
	if !strings.Contains(stdoutA.String(), outA) || !strings.Contains(stdoutA.String(), "preset=merchant") {
		t.Fatalf("unexpected plain output: %q", stdoutA.String())
	}

	var stdoutB, stderrB bytes.Buffer
	if code := Run(append(append([]string{}, args...), "-out", outB), nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed (%d): %s", code, stderrB.String())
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
		t.Fatalf("expected byte-for-byte deterministic GLB output (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshAbacusCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "abacus"},
		{"gen", "mesh", "abacus", "extra.glb", "-out", outPath},
		{"gen", "mesh", "abacus", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "abacus", "-finish", "plastic", "-out", outPath},
		{"gen", "mesh", "abacus", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "abacus", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "abacus", "-columns", "6", "-out", outPath},
		{"gen", "mesh", "abacus", "-columns", "16", "-out", outPath},
		{"gen", "mesh", "abacus", "-value", "-5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
