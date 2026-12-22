package meshsa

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

func TestMeshSatelliteDishAllPresets(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
		minMaterials  int
		wantEmissive  bool
	}{
		{"telescope", "white", 5, true},
		{"military", "olive", 5, true},
		{"rooftop", "galvanized", 5, true},
		{"array", "white", 6, true},
		{"radome", "white", 6, true},
		{"scifi", "scifi", 6, true},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "satellitedish",
				"-out", outPath,
				"-preset", tc.name,
				"-elevation", "52",
				"-azimuth", "135",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msdsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.defaultFinish {
				t.Fatalf("preset=%q finish=%q, want %q/%q", doc.Preset, doc.Finish, tc.name, tc.defaultFinish)
			}
			if doc.Materials < tc.minMaterials || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if doc.HasEmissive != tc.wantEmissive {
				t.Fatalf("hasEmissive=%v, want %v", doc.HasEmissive, tc.wantEmissive)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded on y=0: BoundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("unexpected height: BoundsMax=%v", doc.BoundsMax)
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
				t.Fatalf("decoded materials=%d, want %d", len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshSatelliteDishFlagsAndFinishes(t *testing.T) {
	finishes := []string{"white", "olive", "galvanized", "rusted", "scifi"}
	dir := t.TempDir()

	for _, fin := range finishes {
		t.Run("finish_"+fin, func(t *testing.T) {
			outPath := filepath.Join(dir, "dish_"+fin+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "satellitedish",
				"-out", outPath,
				"-preset", "telescope",
				"-finish", fin,
				"-scale", "0.5",
				"-elevation", "70",
				"-azimuth", "240",
				"-beacon=false",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("finish %s exit %d, stderr=%s", fin, code, stderr.String())
			}
			var doc msdsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if doc.Finish != fin || doc.Beacon || doc.HasEmissive {
				t.Fatalf("unexpected flags result: %+v", doc)
			}
			if math.Abs(doc.Scale-0.5) > 1e-9 || math.Abs(doc.Elevation-70) > 1e-9 || math.Abs(doc.Azimuth-240) > 1e-9 {
				t.Fatalf("unexpected transform fields: %+v", doc)
			}
		})
	}

	// Plain text output smoke test.
	outPlain := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "satellitedish",
		"-out", outPlain,
		"-preset", "military",
		"-elevation", "30",
		"-azimuth", "90",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, outPlain) || !strings.Contains(line, "preset=military") || !strings.Contains(line, "finish=olive") {
		t.Fatalf("unexpected plain output: %q", line)
	}
}

func TestMeshSatelliteDishDeterminismAndValidity(t *testing.T) {
	opts := msdsOptions{
		Preset:    "scifi",
		Scale:     1.25,
		Elevation: 38.0,
		Azimuth:   215.0,
		Beacon:    true,
		Finish:    "scifi",
		Seed:      42,
	}

	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	repA, err := msdsWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("msdsWriteGLB A: %v", err)
	}
	repB, err := msdsWriteGLB(outB, opts)
	if err != nil {
		t.Fatalf("msdsWriteGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bytes != repB.Bytes {
		t.Fatalf("reports differ: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("GLB output is not byte-for-byte deterministic")
	}

	// Verify mesh integrity: finite vertices/normals, unit normals, valid indices.
	built, _, err := msdsBuild(opts)
	if err != nil {
		t.Fatalf("msdsBuild: %v", err)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("part %s attribute mismatch: pos=%d norm=%d uv=%d", p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if !msdsIsFinite(float64(v.X)) || !msdsIsFinite(float64(v.Y)) || !msdsIsFinite(float64(v.Z)) {
					t.Fatalf("part %s non-finite pos[%d]=%v", p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if !msdsIsFinite(l) || math.Abs(l-1.0) > 1e-2 {
					t.Fatalf("part %s non-unit normal[%d]=%v (len=%v)", p.Material.Name, i, n, l)
				}
			}
			for _, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("part %s out-of-range index %d >= %d", p.Material.Name, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshSatelliteDishElevationAndScaleEffect(t *testing.T) {
	_, repLow, err := msdsBuild(msdsOptions{
		Preset:    "telescope",
		Scale:     1.0,
		Elevation: 15.0,
		Azimuth:   0.0,
		Beacon:    true,
		Seed:      1,
	})
	if err != nil {
		t.Fatalf("low elevation: %v", err)
	}
	_, repHigh, err := msdsBuild(msdsOptions{
		Preset:    "telescope",
		Scale:     1.0,
		Elevation: 85.0,
		Azimuth:   0.0,
		Beacon:    true,
		Seed:      1,
	})
	if err != nil {
		t.Fatalf("high elevation: %v", err)
	}
	if repLow.BoundsMin[2] <= repHigh.BoundsMin[2] {
		t.Fatalf("expected low elevation to shift dish forward from -Z: lowMin=%v highMin=%v", repLow.BoundsMin, repHigh.BoundsMin)
	}

	_, repScaled, err := msdsBuild(msdsOptions{
		Preset:    "telescope",
		Scale:     2.0,
		Elevation: 45.0,
		Azimuth:   0.0,
		Beacon:    true,
		Seed:      1,
	})
	if err != nil {
		t.Fatalf("scaled: %v", err)
	}
	_, repUnit, err := msdsBuild(msdsOptions{
		Preset:    "telescope",
		Scale:     1.0,
		Elevation: 45.0,
		Azimuth:   0.0,
		Beacon:    true,
		Seed:      1,
	})
	if err != nil {
		t.Fatalf("unit: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-2.0*repUnit.BoundsMax[1]) > 1e-3 {
		t.Fatalf("scale=2 height=%v, want ~%v", repScaled.BoundsMax[1], 2.0*repUnit.BoundsMax[1])
	}
}

func TestMeshSatelliteDishUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "satellitedish"},
		{"gen", "mesh", "satellitedish", "extra.glb", "-out", outPath},
		{"gen", "mesh", "satellitedish", "-out", outPath, "-preset", "unknown"},
		{"gen", "mesh", "satellitedish", "-out", outPath, "-scale", "0"},
		{"gen", "mesh", "satellitedish", "-out", outPath, "-scale", "-1.5"},
		{"gen", "mesh", "satellitedish", "-out", outPath, "-elevation", "10"},
		{"gen", "mesh", "satellitedish", "-out", outPath, "-elevation", "90"},
		{"gen", "mesh", "satellitedish", "-out", outPath, "-azimuth", "-5"},
		{"gen", "mesh", "satellitedish", "-out", outPath, "-azimuth", "365"},
		{"gen", "mesh", "satellitedish", "-out", outPath, "-finish", "chrome"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
