package blendmod

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestWarpVolumeMatchesBlender runs every object's Warp modifier with Preserve Volume in testdata/warpvolume_b52.blend (testdata/gen/make_warpvolume.py) and compares each vertex with where Blender 5.2 moves it, within 1e-4 of the mesh's bounding-box diagonal.
func TestWarpVolumeMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/warpvolume_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("testdata/warpvolume_b52.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var golden deformGolden
	if err := json.NewDecoder(zr).Decode(&golden); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		if o.Mesh == nil || o.Type != "mesh" {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			checkPositions(t, o.Name, m.Positions, golden.Deformed[o.Name])
		})
	}
	if seen != len(golden.Deformed) {
		t.Errorf("the fixture has %d mesh objects, its golden %d", seen, len(golden.Deformed))
	}
}
