package sceneterraingen

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TestTerrainRawImportInvertsExport reads Kiln's own Unreal .r16 and Unity .raw exports back into terrains that export the same bytes again.
func TestTerrainRawImportInvertsExport(t *testing.T) {
	for _, tc := range []struct {
		format TerrainExportFormat
		res    int
		ext    string
	}{{TerrainExportUnreal, 127, ".r16"}, {TerrainExportUnity, 129, ".raw"}} {
		t.Run(string(tc.format), func(t *testing.T) {
			res, err := BuildTerrain(TerrainOptions{Preset: TerrainPresetHills, ResX: tc.res, ResZ: tc.res, Seed: 7})
			if err != nil {
				t.Fatal(err)
			}
			raw := exportedHeightmap(t, res, tc.format)
			path := filepath.Join(t.TempDir(), "terrain"+tc.ext)
			if err := os.WriteFile(path, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			img, src, err := LoadTerrainHeightmap(path, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if src.Metric || src.Resolution != [2]int{tc.res, tc.res} || src.Format != strings.TrimPrefix(tc.ext, ".") {
				t.Fatalf("source = %+v", src)
			}
			back, err := BuildTerrain(TerrainOptions{Heightmap: img, ResX: tc.res, ResZ: tc.res, Seed: 7})
			if err != nil {
				t.Fatal(err)
			}
			for i, h := range res.Heightfield {
				if d := math.Abs(back.Heightfield[i] - h); d > 0.5/65535+1e-12 {
					t.Fatalf("height %d = %v, want %v within half a 16-bit step", i, back.Heightfield[i], h)
				}
			}
			if again := exportedHeightmap(t, back, tc.format); !bytes.Equal(again, raw) {
				t.Fatal("re-exported heightmap differs from the imported one")
			}
		})
	}
}

func exportedHeightmap(t *testing.T, res *TerrainResult, format TerrainExportFormat) []byte {
	t.Helper()
	exp, err := ExportTerrain(res, TerrainExportOptions{Format: format})
	if err != nil {
		t.Fatal(err)
	}
	if exp.Resampled {
		t.Fatalf("%s export resampled %v to %v", format, exp.SourceResolution, exp.Resolution)
	}
	for _, f := range exp.Files {
		if f.Role == "heightmap" {
			return f.Data
		}
	}
	t.Fatal("export has no heightmap")
	return nil
}

func TestTerrainMetricHeightmapKeepsFullPrecision(t *testing.T) {
	dir := t.TempDir()
	asc := filepath.Join(dir, "dem.asc")
	body := "ncols 3\nnrows 2\nxllcorner 0\nyllcorner 0\ncellsize 25\n1000.125 1000.5 1001\n1003 1004.75 1008.125\n"
	if err := os.WriteFile(asc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	img, src, err := LoadTerrainHeightmap(asc, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !src.Metric || src.MinHeight != 1000.125 || src.MaxHeight != 1008.125 || src.Relief() != 8 {
		t.Fatalf("source = %+v", src)
	}
	if w, d, ok := src.Footprint(); !ok || w != 50 || d != 25 {
		t.Fatalf("footprint = %v x %v (%v)", w, d, ok)
	}
	res, err := BuildTerrain(TerrainOptions{Heightmap: img, ResX: 3, ResZ: 2, SizeX: 50, SizeZ: 25, Height: src.Relief()})
	if err != nil {
		t.Fatal(err)
	}
	want := []float64{0, 0.375, 0.875, 2.875, 4.625, 8}
	for i, h := range res.Heightfield {
		if got := h * src.Relief(); math.Abs(got-want[i]) > 1e-12 {
			t.Fatalf("elevation %d = %v, want %v", i, got, want[i])
		}
	}

	exr := filepath.Join(dir, "dem.exr")
	var buf bytes.Buffer
	if err := mediaexr.EncodeMultiLayerEXR(&buf, 2, 2, []mediaexr.EXRChannel{{Name: "Y", Data: []float32{-3.5, 0, 12.25, 100}, Float32: true}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exr, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, src, err := LoadTerrainHeightmap(exr, 0, 0); err != nil || src.MinHeight != -3.5 || src.MaxHeight != 100 || src.CellSize != nil {
		t.Fatalf("exr source = %+v, %v", src, err)
	}

	if _, _, err := LoadTerrainHeightmap(asc, 3, 2); err == nil {
		t.Fatal("a size was accepted for an .asc grid")
	}
	if _, _, err := LoadTerrainHeightmap(filepath.Join(dir, "missing.hgt"), 0, 0); err == nil {
		t.Fatal("missing file accepted")
	}
}
