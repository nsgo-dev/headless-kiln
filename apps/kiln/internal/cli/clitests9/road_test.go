package clitests9

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func TestRoadCLIWithTerrainAndCarve(t *testing.T) {
	dir := t.TempDir()
	terrainPath := filepath.Join(dir, "hills.glb")
	roadOut := filepath.Join(dir, "road_scene.glb")
	carveOut := filepath.Join(dir, "hills_carved.glb")

	// First generate a procedural terrain mesh.
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{
		"terrain",
		"-preset", "hills",
		"-resolution", "32",
		"-size", "40",
		"-height", "6",
		"-seed", "9",
		"-o", terrainPath,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln terrain failed (%d): %s", code, stderr.String())
	}

	// Build a terrain-conforming road, carve the terrain, and output both combined + standalone carved terrain.
	stdout.Reset()
	stderr.Reset()
	code := cliassetgraph.Run([]string{
		"road",
		"-points", "-14,-6; 0,0; 14,6",
		"-terrain", terrainPath,
		"-mode", "road",
		"-width", "4",
		"-shoulder", "0.8",
		"-curb-height", "0.15",
		"-lift", "0.03",
		"-smooth-grade", "6",
		"-blend-width", "2.5",
		"-carve-out", carveOut,
		"-include-terrain",
		"-o", roadOut,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln road exited %d; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clitintmask.RoadResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "road" {
		t.Fatalf("unexpected envelope: ok=%v cmd=%q", doc.OK, doc.Command)
	}
	if doc.Bytes <= 0 || doc.CarveBytes <= 0 || doc.Meshes != 2 {
		t.Fatalf("unexpected export report: bytes=%d carveBytes=%d meshes=%d", doc.Bytes, doc.CarveBytes, doc.Meshes)
	}
	if !doc.Stats.ConformedToTerrain || !doc.Stats.CarvedTerrain || !doc.Stats.IncludedTerrainInScene {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}
	if doc.Stats.TerrainHits != doc.Stats.SamplePoints || doc.Stats.CarvedVertices == 0 {
		t.Fatalf("expected full terrain hits and carved vertices, got %+v", doc.Stats)
	}
	if !doc.Stats.HasTangents || doc.Stats.HasVertexColors || doc.Stats.MaskAttribute != scenevertex.RoadMaskAttribute {
		t.Fatalf("expected tangents, no vertex colors and the %s mask: %+v", scenevertex.RoadMaskAttribute, doc.Stats)
	}

	for _, p := range []string{roadOut, carveOut} {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		if len(data) < 12 || string(data[:4]) != "glTF" {
			t.Fatalf("%s is not a valid GLB file", p)
		}
	}
}

func TestRoadCLIPathAndRiver(t *testing.T) {
	dir := t.TempDir()
	pathOut := filepath.Join(dir, "trail.glb")
	riverOut := filepath.Join(dir, "river.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"road",
		"-points", "0,0,0; 8,1,4; 16,0.5,12",
		"-mode", "path",
		"-width", "2.0",
		"-segments", "24",
		"-o", pathOut,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln road path exited %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "generated path spline") {
		t.Errorf("unexpected stdout: %s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"road",
		"-points", "-10,0; 0,4; 10,-2",
		"-mode", "river",
		"-width", "5.0",
		"-o", riverOut,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln road river exited %d: %s", code, stderr.String())
	}
	var doc clitintmask.RoadResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if doc.Stats.Mode != "river" || doc.Stats.CurbHeight != 0 {
		t.Fatalf("unexpected river stats: %+v", doc.Stats)
	}
	// Neither output tints its surface with the cross-section mask through COLOR_0.
	for _, p := range []string{pathOut, riverOut} {
		glb, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(glb, []byte(`"`+scenevertex.RoadMaskAttribute+`"`)) || bytes.Contains(glb, []byte(`"COLOR_0"`)) {
			t.Fatalf("%s must carry %s and no COLOR_0", p, scenevertex.RoadMaskAttribute)
		}
	}
}

func TestRoadCLIErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")
	carve := filepath.Join(dir, "carved.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing points", []string{"road", "-o", out}, clicore.ExitUsage},
		{"missing out", []string{"road", "-points", "0,0;10,0"}, clicore.ExitUsage},
		{"bad ext", []string{"road", "-points", "0,0;10,0", "-o", filepath.Join(dir, "out.obj")}, clicore.ExitUsage},
		{"carve without terrain", []string{"road", "-points", "0,0;10,0", "-carve-out", carve, "-o", out}, clicore.ExitUsage},
		{"include-terrain without terrain", []string{"road", "-points", "0,0;10,0", "-include-terrain", "-o", out}, clicore.ExitUsage},
		{"invalid mode", []string{"road", "-points", "0,0;10,0", "-mode", "highway", "-o", out}, clicore.ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Errorf("got exit %d, want %d (stderr=%q)", code, tc.want, stderr.String())
			}
		})
	}
}
