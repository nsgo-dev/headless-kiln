package cmdb

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestBushCLIAllTypesAndDeterminismJSON(t *testing.T) {
	dir := t.TempDir()

	for _, kind := range scenespline.BushTypes() {
		t.Run(kind, func(t *testing.T) {
			outA := filepath.Join(dir, kind+"_a.glb")
			outB := filepath.Join(dir, kind+"_b.glb")

			run := func(outPath string) bushResult {
				var out, errBuf bytes.Buffer
				code := Run([]string{
					"bush",
					"-type", kind,
					"-density", "1.1",
					"-season", "autumn",
					"-seed", "19",
					"-wind-colors",
					"-o", outPath,
					"-json",
				}, bytes.NewReader(nil), &out, &errBuf)
				if code != ExitOK {
					t.Fatalf("bush %s exited %d: stderr=%s stdout=%s", kind, code, errBuf.String(), out.String())
				}
				var doc bushResult
				if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
					t.Fatalf("decode json: %v\n%s", err, out.String())
				}
				return doc
			}

			resA := run(outA)
			resB := run(outB)
			if !resA.OK || resA.Command != "bush" || resA.Type != kind || resA.Season != "autumn" || resA.Seed != 19 {
				t.Fatalf("unexpected envelope: %+v", resA)
			}
			if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || !resA.HasWindColors {
				t.Fatalf("expected valid geometry, tangents and wind colors: %+v", resA)
			}
			if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || resA.Bounds != resB.Bounds {
				t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
			}
			if kind == scenespline.BushTypeIvyWall && math.Abs(resA.Bounds.Min[2]) > 1e-4 {
				t.Fatalf("ivy-wall minZ = %.6f, want 0", resA.Bounds.Min[2])
			}
			if kind == scenespline.BushTypeHangingVine && math.Abs(resA.Bounds.Max[1]) > 1e-4 {
				t.Fatalf("hanging-vine maxY = %.6f, want 0", resA.Bounds.Max[1])
			}

			bytesA, err := os.ReadFile(outA)
			if err != nil {
				t.Fatalf("read outA: %v", err)
			}
			bytesB, err := os.ReadFile(outB)
			if err != nil {
				t.Fatalf("read outB: %v", err)
			}
			if !bytes.Equal(bytesA, bytesB) {
				t.Fatalf("%s GLB outputs are not byte-identical", kind)
			}
		})
	}
}

func TestBushCLISeasonsAndBerryMaterials(t *testing.T) {
	dir := t.TempDir()
	for _, season := range scenespline.BushSeasons() {
		outPath := filepath.Join(dir, "berry_"+season+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"bush",
			"-type", "berry-bush",
			"-width", "1.8",
			"-height", "1.3",
			"-season", season,
			"-seed", "5",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("berry-bush %s exited %d: stderr=%s", season, code, errBuf.String())
		}
		var doc bushResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v", err)
		}
		if !doc.OK || doc.Season != season || doc.Berries <= 0 {
			t.Fatalf("unexpected berry-bush result for %s: %+v", season, doc)
		}
		if len(doc.Materials) != 3 || doc.Materials[0] != "stem" || doc.Materials[1] != "foliage" || doc.Materials[2] != "berry" {
			t.Fatalf("expected [stem foliage berry] materials, got %v", doc.Materials)
		}
	}
}

func TestBushCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"bush"},
		{"bush", "-o", filepath.Join(dir, "bad.obj")},
		{"bush", "extra.yaml", "-o", filepath.Join(dir, "shrub.glb")},
		{"bush", "-type", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"bush", "-season", "monsoon", "-o", filepath.Join(dir, "x.glb")},
		{"bush", "-width", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"bush", "-height", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"bush", "-density", "0.01", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
