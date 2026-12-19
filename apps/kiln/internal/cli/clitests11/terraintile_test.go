package clitests11

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

func TestCLITerrainTileProceduralAndScene(t *testing.T) {
	tmp := t.TempDir()
	outDir := filepath.Join(tmp, "tiles")
	scenePath := filepath.Join(tmp, "world.scene.yaml")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"terraintile",
		"-tiles", "2x2",
		"-tile-res", "16",
		"-lods", "3",
		"-skirt", "1.5",
		"-size", "64",
		"-height", "14",
		"-seed", "42",
		"-roughness", "0.6",
		"-out-dir", outDir,
		"-scene", scenePath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln terraintile exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}

	var doc clitexpack.TerrainTileResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode JSON: %v\nraw:\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "terraintile" {
		t.Fatalf("unexpected result header: ok=%v command=%q", doc.OK, doc.Command)
	}
	if doc.Data.NX != 2 || doc.Data.NZ != 2 || doc.Data.TileCount != 4 || doc.Data.LODCount != 3 {
		t.Fatalf("unexpected manifest grid/lods: %+v", doc.Data)
	}
	if doc.SceneFile != scenePath {
		t.Fatalf("sceneFile = %q, want %q", doc.SceneFile, scenePath)
	}

	// Verify tiles.json on disk matches manifest schema and all GLBs exist.
	manifestBytes, err := os.ReadFile(filepath.Join(outDir, "tiles.json"))
	if err != nil {
		t.Fatalf("read tiles.json: %v", err)
	}
	var manifest sceneterraingen.TerrainTileManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("parse tiles.json: %v", err)
	}
	if len(manifest.Tiles) != 4 {
		t.Fatalf("tiles.json has %d tiles, want 4", len(manifest.Tiles))
	}
	for _, tile := range manifest.Tiles {
		if len(tile.LODs) != 3 {
			t.Fatalf("tile %s has %d LODs, want 3", tile.ID, len(tile.LODs))
		}
		for _, lod := range tile.LODs {
			st, err := os.Stat(filepath.Join(outDir, lod.File))
			if err != nil {
				t.Fatalf("missing GLB %s: %v", lod.File, err)
			}
			if st.Size() == 0 || lod.Bytes != int(st.Size()) {
				t.Fatalf("GLB %s size=%d manifest bytes=%d", lod.File, st.Size(), lod.Bytes)
			}
		}
	}

	// Verify optional .scene.yaml loads cleanly in NSGo Game scene loader.
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("scene.Load(%s): %v", scenePath, err)
	}
	if diag.HasErrors(ds) {
		t.Fatalf("scene.Load diagnostics errors: %+v", ds)
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 4 {
		t.Fatalf("expected 4 tile drawables in assembled scene, got %d", len(sc.Built.Drawables))
	}
}

func TestCLITerrainTileHeightmap(t *testing.T) {
	tmp := t.TempDir()
	hmPath := filepath.Join(tmp, "height.png")
	const w, h = 64, 64
	img := image.NewGray16(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u := float64(x) / float64(w-1)
			v := float64(y) / float64(h-1)
			val := 0.5 + 0.4*math.Sin(u*math.Pi)*math.Sin(v*math.Pi)
			img.SetGray16(x, y, color.Gray16{Y: uint16(val * 65535.0)})
		}
	}
	f, err := os.Create(hmPath)
	if err != nil {
		t.Fatalf("create heightmap: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatalf("encode heightmap: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close heightmap: %v", err)
	}

	outDir := filepath.Join(tmp, "hm-tiles")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"terraintile",
		"-heightmap", hmPath,
		"-tiles", "2",
		"-tile-res", "16",
		"-lods", "2",
		"-skirt", "1.0",
		"-out-dir", outDir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln terraintile heightmap exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}

	var doc clitexpack.TerrainTileResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	if doc.Data.Source != "heightmap" || doc.Data.NX != 2 || doc.Data.NZ != 2 || doc.Data.LODCount != 2 {
		t.Fatalf("unexpected heightmap result: %+v", doc.Data)
	}
}

func TestCLITerrainTileDeterminism(t *testing.T) {
	tmp := t.TempDir()
	dirA := filepath.Join(tmp, "a")
	dirB := filepath.Join(tmp, "b")

	for _, dir := range []string{dirA, dirB} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"terraintile",
			"-tiles", "2x2",
			"-tile-res", "8",
			"-lods", "2",
			"-skirt", "1.5",
			"-seed", "77",
			"-out-dir", dir,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("run %s failed (%d): %s", dir, code, stderr.String())
		}
	}

	for _, name := range []string{"tiles.json", "tile_0_0_LOD0.glb", "tile_1_1_LOD1.glb"} {
		bA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A/%s: %v", name, err)
		}
		bB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B/%s: %v", name, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("non-deterministic output for %s", name)
		}
	}
}

func TestCLITerrainTileUsageErrors(t *testing.T) {
	cases := [][]string{
		{"terraintile", "unexpected-arg"},
		{"terraintile", "-tiles", "bad"},
		{"terraintile", "-skirt", "-1"},
		{"terraintile", "-scene", "world.txt"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: exit = %d, want %d (stderr: %s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
