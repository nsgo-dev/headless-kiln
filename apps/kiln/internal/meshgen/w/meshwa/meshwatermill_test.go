package meshwa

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

func TestMeshWatermillAllPresetsJSON(t *testing.T) {
	presets := []struct {
		name       string
		wantFinish string
		minMats    int
	}{
		{"medieval", "medieval", 8},
		{"stone", "stone", 7},
		{"frontier", "frontier", 8},
		{"japanese", "japanese", 8},
		{"ruined", "mossy", 7},
		{"dual", "medieval", 8},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "watermill",
				"-out", outPath,
				"-preset", tc.name,
				"-wheel-angle", "30",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK         bool       `json:"ok"`
				Command    string     `json:"command"`
				Output     string     `json:"output"`
				Preset     string     `json:"preset"`
				Finish     string     `json:"finish"`
				Scale      float64    `json:"scale"`
				WheelAngle float64    `json:"wheelAngle"`
				Flume      bool       `json:"flume"`
				Sacks      bool       `json:"sacks"`
				Seed       int64      `json:"seed"`
				Materials  int        `json:"materials"`
				Vertices   int        `json:"vertices"`
				Triangles  int        `json:"triangles"`
				Submeshes  int        `json:"submeshes"`
				MinY       float64    `json:"minY"`
				MaxY       float64    `json:"maxY"`
				BoundsMin  [3]float64 `json:"boundsMin"`
				BoundsMax  [3]float64 `json:"boundsMax"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.wantFinish {
				t.Fatalf("preset=%q finish=%q, want %q/%q", doc.Preset, doc.Finish, tc.name, tc.wantFinish)
			}
			if doc.Materials < tc.minMats || doc.Submeshes != doc.Materials {
				t.Fatalf("materials=%d submeshes=%d, want >= %d", doc.Materials, doc.Submeshes, tc.minMats)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh: %+v", doc)
			}
			if math.Abs(doc.MinY) > 1e-4 || math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded on y=0, got minY=%v boundsMin=%v", doc.MinY, doc.BoundsMin)
			}
			if doc.MaxY <= 4.0 {
				t.Fatalf("expected building height > 4m, got maxY=%v", doc.MaxY)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Materials {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshWatermillMeshValidityAndFinishes(t *testing.T) {
	finishes := []string{"medieval", "stone", "frontier", "japanese", "mossy"}
	for _, fin := range finishes {
		t.Run(fin, func(t *testing.T) {
			built, rep, err := mwmlBuildModel(mwmlOptions{
				Preset:     "medieval",
				Scale:      1.25,
				WheelAngle: 45,
				Flume:      true,
				Sacks:      true,
				Finish:     fin,
				Seed:       7,
			})
			if err != nil {
				t.Fatalf("mwmlBuildModel(%s): %v", fin, err)
			}
			if rep.Finish != fin {
				t.Fatalf("finish = %q, want %q", rep.Finish, fin)
			}
			if math.Abs(rep.MinY) > 1e-5 {
				t.Fatalf("minY = %v, want 0", rep.MinY)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s non-finite vertex %v", p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range [0, %d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshWatermillDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outRot := filepath.Join(dir, "rot.glb")
	outBare := filepath.Join(dir, "bare.glb")

	opts := mwmlOptions{
		Preset:     "ruined",
		Scale:      1.0,
		WheelAngle: 15,
		Flume:      true,
		Sacks:      true,
		Seed:       99,
	}
	repA, err := mwmlWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mwmlWriteGLB(outB, opts)
	if err != nil {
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
	if !bytes.Equal(bytesA, bytesB) || repA.Triangles != repB.Triangles {
		t.Fatalf("expected deterministic byte-identical GLB for same seed")
	}

	// Changing wheel angle must produce different geometry bytes.
	optsRot := opts
	optsRot.WheelAngle = 105
	if _, err := mwmlWriteGLB(outRot, optsRot); err != nil {
		t.Fatalf("write rot: %v", err)
	}
	bytesRot, err := os.ReadFile(outRot)
	if err != nil {
		t.Fatalf("read rot: %v", err)
	}
	if bytes.Equal(bytesA, bytesRot) {
		t.Fatalf("expected different GLB bytes when -wheel-angle changes")
	}

	// Disabling flume and sacks must reduce triangle count and omit flume/sacks slots.
	optsBare := opts
	optsBare.Flume = false
	optsBare.Sacks = false
	repBare, err := mwmlWriteGLB(outBare, optsBare)
	if err != nil {
		t.Fatalf("write bare: %v", err)
	}
	if repBare.Triangles >= repA.Triangles {
		t.Fatalf("expected fewer triangles without flume/sacks: bare=%d full=%d", repBare.Triangles, repA.Triangles)
	}
	if repBare.Materials >= repA.Materials {
		t.Fatalf("expected fewer material slots without flume/sacks: bare=%d full=%d", repBare.Materials, repA.Materials)
	}

	// Scale flag scales height linearly.
	_, repScaled, err := mwmlBuildModel(mwmlOptions{
		Preset:     "medieval",
		Scale:      2.0,
		WheelAngle: 0,
		Flume:      true,
		Sacks:      true,
		Seed:       1,
	})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	_, repUnit, err := mwmlBuildModel(mwmlOptions{
		Preset:     "medieval",
		Scale:      1.0,
		WheelAngle: 0,
		Flume:      true,
		Sacks:      true,
		Seed:       1,
	})
	if err != nil {
		t.Fatalf("build unit: %v", err)
	}
	if math.Abs(repScaled.MaxY-repUnit.MaxY*2.0) > 1e-3 {
		t.Fatalf("scaled maxY=%v, want 2x unit=%v", repScaled.MaxY, repUnit.MaxY*2.0)
	}
}

func TestMeshWatermillTextOutputAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "mill.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "watermill",
		"-out", outPath,
		"-preset", "japanese",
		"-finish", "mossy",
		"-scale", "1.5",
		"-wheel-angle", "90",
		"-flume=false",
		"-sacks=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "preset=japanese") || !strings.Contains(line, "finish=mossy") || !strings.Contains(line, "flume=false") {
		t.Fatalf("unexpected text output: %q", line)
	}

	errCases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_out", []string{"gen", "mesh", "watermill"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "watermill", "-out", outPath, "extra"}, ExitUsage},
		{"bad_preset", []string{"gen", "mesh", "watermill", "-out", outPath, "-preset", "windmill"}, ExitUsage},
		{"bad_finish", []string{"gen", "mesh", "watermill", "-out", outPath, "-finish", "chrome"}, ExitUsage},
		{"zero_scale", []string{"gen", "mesh", "watermill", "-out", outPath, "-scale", "0"}, ExitUsage},
		{"neg_scale", []string{"gen", "mesh", "watermill", "-out", outPath, "-scale", "-1"}, ExitUsage},
		{"neg_angle", []string{"gen", "mesh", "watermill", "-out", outPath, "-wheel-angle", "-5"}, ExitUsage},
		{"over_angle", []string{"gen", "mesh", "watermill", "-out", outPath, "-wheel-angle", "365"}, ExitUsage},
	}

	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			got := Run(tc.args, nil, &out, &errBuf)
			if got != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, got, tc.wantCode, errBuf.String())
			}
		})
	}
}
