package meshar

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

func TestMeshArmoryRackAllPresetsJSON(t *testing.T) {
	presets := []struct {
		name         string
		wantFinish   string
		wantEmissive bool
		minMaterials int
	}{
		{"medieval", "oak", false, 5},
		{"armorstand", "iron", false, 5},
		{"tactical", "tactical", false, 5},
		{"samurai", "lacquer", false, 5},
		{"wall", "oak", false, 5},
		{"scifi", "scifi", true, 6},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "armoryrack",
				"-out", outPath,
				"-preset", tc.name,
				"-slots", "5",
				"-shields=true",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK          bool       `json:"ok"`
				Command     string     `json:"command"`
				Output      string     `json:"output"`
				Preset      string     `json:"preset"`
				Finish      string     `json:"finish"`
				Scale       float64    `json:"scale"`
				Slots       int        `json:"slots"`
				Shields     bool       `json:"shields"`
				Seed        int64      `json:"seed"`
				Vertices    int        `json:"vertices"`
				Triangles   int        `json:"triangles"`
				Materials   int        `json:"materials"`
				HasEmissive bool       `json:"hasEmissive"`
				BoundsMin   [3]float64 `json:"boundsMin"`
				BoundsMax   [3]float64 `json:"boundsMax"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.wantFinish {
				t.Fatalf("preset=%q finish=%q, want %q / %q", doc.Preset, doc.Finish, tc.name, tc.wantFinish)
			}
			if doc.Slots != 5 || !doc.Shields || doc.Seed != 7 || math.Abs(doc.Scale-1.0) > 1e-9 {
				t.Fatalf("unexpected option echo: %+v", doc)
			}
			if doc.Materials < tc.minMaterials {
				t.Fatalf("materials = %d, want >= %d", doc.Materials, tc.minMaterials)
			}
			if doc.HasEmissive != tc.wantEmissive {
				t.Fatalf("hasEmissive = %v, want %v", doc.HasEmissive, tc.wantEmissive)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("boundsMin.Y = %v, want grounded at 0", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("boundsMax.Y = %v, expected > 0.5m", doc.BoundsMax[1])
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
				t.Fatalf("decoded materials = %d, report says %d", len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshArmoryRackMeshValidity(t *testing.T) {
	presets := []string{"medieval", "armorstand", "tactical", "samurai", "wall", "scifi"}
	for _, p := range presets {
		t.Run(p, func(t *testing.T) {
			built, rep, err := marmBuildModel(marmOptions{
				preset:  p,
				scale:   1.0,
				slots:   6,
				shields: true,
				finish:  marmDefaultFinishForPreset(p),
				seed:    42,
			})
			if err != nil {
				t.Fatalf("marmBuildModel(%s): %v", p, err)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Materials {
				t.Fatalf("unexpected drawables/parts structure")
			}
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d invalid counts: pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d attribute length mismatch: pos=%d norm=%d uv=%d",
						pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for vi, pos := range m.Positions {
					if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
						math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
						math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
						t.Fatalf("part %d vert %d non-finite position: %+v", pi, vi, pos)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d non-unit normal len=%v", pi, vi, nLen)
					}
				}
				for ii, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index[%d]=%d out of range [0,%d)", pi, ii, idx, len(m.Positions))
					}
				}
			}
		})
	}
}

func TestMeshArmoryRackFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "armoryrack", "-out", out, "-preset", "medieval", "-slots", "5", "-seed", "99",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=medieval") || !strings.Contains(stdout.String(), "finish=oak") {
			t.Fatalf("unexpected text output: %q", stdout.String())
		}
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
		t.Fatalf("deterministic outputs differ: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}

	// Slots scaling: 8 slots must produce more triangles than 3 slots.
	_, rep3, err := marmBuildModel(marmOptions{preset: "tactical", scale: 1, slots: 3, shields: true, finish: "tactical", seed: 1})
	if err != nil {
		t.Fatalf("slots=3: %v", err)
	}
	_, rep8, err := marmBuildModel(marmOptions{preset: "tactical", scale: 1, slots: 8, shields: true, finish: "tactical", seed: 1})
	if err != nil {
		t.Fatalf("slots=8: %v", err)
	}
	if rep8.Triangles <= rep3.Triangles {
		t.Fatalf("slots=8 tris (%d) should exceed slots=3 tris (%d)", rep8.Triangles, rep3.Triangles)
	}

	// Shields toggle: shields=false reduces triangle count.
	_, repNoShield, err := marmBuildModel(marmOptions{preset: "medieval", scale: 1, slots: 5, shields: false, finish: "oak", seed: 1})
	if err != nil {
		t.Fatalf("shields=false: %v", err)
	}
	_, repWithShield, err := marmBuildModel(marmOptions{preset: "medieval", scale: 1, slots: 5, shields: true, finish: "oak", seed: 1})
	if err != nil {
		t.Fatalf("shields=true: %v", err)
	}
	if repNoShield.Triangles >= repWithShield.Triangles {
		t.Fatalf("shields=false tris (%d) should be < shields=true tris (%d)", repNoShield.Triangles, repWithShield.Triangles)
	}

	// Scale multiplier: scale=2.0 doubles height while staying grounded at y=0.
	_, rep1, err := marmBuildModel(marmOptions{preset: "samurai", scale: 1.0, slots: 4, shields: true, finish: "lacquer", seed: 3})
	if err != nil {
		t.Fatalf("scale=1: %v", err)
	}
	_, rep2, err := marmBuildModel(marmOptions{preset: "samurai", scale: 2.0, slots: 4, shields: true, finish: "lacquer", seed: 3})
	if err != nil {
		t.Fatalf("scale=2: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled BoundsMin.Y = %v, want 0", rep2.BoundsMin[1])
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale=2 maxY=%v, want 2x %v", rep2.BoundsMax[1], rep1.BoundsMax[1])
	}

	// Finish override works across all finishes.
	for _, fin := range []string{"oak", "iron", "tactical", "lacquer", "scifi"} {
		outFin := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "armoryrack", "-out", outFin, "-preset", "wall", "-finish", fin, "-json",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("finish %s exit %d, stderr=%s", fin, code, stderr.String())
		}
		var doc struct {
			Finish string `json:"finish"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal finish %s json: %v", fin, err)
		}
		if doc.Finish != fin {
			t.Fatalf("finish = %q, want %q", doc.Finish, fin)
		}
	}
}

func TestMeshArmoryRackCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_out", []string{"gen", "mesh", "armoryrack"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "armoryrack", "-out", outPath, "extra"}, ExitUsage},
		{"bad_preset", []string{"gen", "mesh", "armoryrack", "-out", outPath, "-preset", "invalid"}, ExitUsage},
		{"zero_scale", []string{"gen", "mesh", "armoryrack", "-out", outPath, "-scale", "0"}, ExitUsage},
		{"neg_scale", []string{"gen", "mesh", "armoryrack", "-out", outPath, "-scale", "-1"}, ExitUsage},
		{"slots_too_low", []string{"gen", "mesh", "armoryrack", "-out", outPath, "-slots", "2"}, ExitUsage},
		{"slots_too_high", []string{"gen", "mesh", "armoryrack", "-out", outPath, "-slots", "9"}, ExitUsage},
		{"bad_finish", []string{"gen", "mesh", "armoryrack", "-out", outPath, "-finish", "marble"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, code, tc.wantCode, stderr.String())
			}
		})
	}
}
