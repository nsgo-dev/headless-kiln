package clitests9

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

const testRulesFloorOBJ = `
v -10 0 -10
v -10 0  10
v  10 0  10
v  10 0 -10
f 1 2 3
f 1 3 4
`

const testScatterRules = `
keepOut:
  - mesh: road.glb
    distance: 1
layers:
  - name: trees
    assets: [tree.obj]
    count: 10
    minDist: 3
    footprint: 0.4
  - name: grass
    assets: [grass.obj, tree.obj]
    count: 150
    scale: [0.5, 0.8]
    keepOut:
      - layer: trees
        distance: 0.8
      - polygon: [[4, 4], [8, 4], [8, 8], [4, 8]]
`

func TestScatterCLIRules(t *testing.T) {
	dir := t.TempDir()
	surf := clitest3.WriteTestOBJ(t, dir, "floor.obj", testRulesFloorOBJ)
	clitest3.WriteTestOBJ(t, dir, "tree.obj", clitest3.InternalTestPropOBJ)
	clitest3.WriteTestOBJ(t, dir, "grass.obj", clitest3.InternalTestPropOBJ)
	rulesPath := clitest3.WriteTestOBJ(t, dir, "forest.rules.yaml", testScatterRules)

	// A kiln road output is a keep-out mesh: a 3 m road along z = 0 keeps everything 1 m beyond its edges.
	var out, errBuf bytes.Buffer
	if code := cliassetgraph.Run([]string{"road", "-points", "-12,0;12,0", "-width", "3", "-shoulder", "0", "-o", filepath.Join(dir, "road.glb")}, bytes.NewReader(nil), &out, &errBuf); code != clicore.ExitOK {
		t.Fatalf("road exited %d: %s", code, errBuf.String())
	}

	run := func() clispatial.ScatterResult {
		t.Helper()
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{"scatter", surf, "-rules", rulesPath, "-seed", "11", "-o", filepath.Join(dir, "forest.glb"), "-json"}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("scatter -rules exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc clispatial.ScatterResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}
	doc := run()
	if len(doc.Layers) != 2 || doc.Layers[0].Name != "trees" || doc.Layers[1].Name != "grass" {
		t.Fatalf("layers %+v", doc.Layers)
	}
	if len(doc.Instances) != 2 || doc.Meshes != 2 {
		t.Fatalf("instances %v and %d meshes, want tree.obj and grass.obj shared once each", doc.Instances, doc.Meshes)
	}
	var trees []float64
	for _, p := range doc.Points {
		if math.Abs(p.Pos[2]) < 2.5 {
			t.Fatalf("%s point %v within 1 m of the road", p.Layer, p.Pos)
		}
		switch p.Layer {
		case "trees":
			trees = append(trees, p.Pos[0], p.Pos[2], p.Scale)
		case "grass":
			if p.Pos[0] > 4 && p.Pos[0] < 8 && p.Pos[2] > 4 && p.Pos[2] < 8 {
				t.Fatalf("grass point %v inside the polygon", p.Pos)
			}
			for i := 0; i < len(trees); i += 3 {
				if d := math.Hypot(p.Pos[0]-trees[i], p.Pos[2]-trees[i+1]); d < 0.4*trees[i+2]+0.8 {
					t.Fatalf("grass point %v is %v m from a tree", p.Pos, d)
				}
			}
		default:
			t.Fatalf("point without a layer: %+v", p)
		}
	}
	if doc.Layers[0].Stats.PlacedCount == 0 || doc.Layers[1].Stats.PlacedCount < 100 {
		t.Fatalf("placed %d trees and %d grass", doc.Layers[0].Stats.PlacedCount, doc.Layers[1].Stats.PlacedCount)
	}
	if again := run(); !reflect.DeepEqual(doc.Points, again.Points) {
		t.Fatal("same rules and seed placed different points")
	}
	if _, err := os.Stat(filepath.Join(dir, "forest.glb")); err != nil {
		t.Fatal(err)
	}

	errBuf.Reset()
	if code := cliassetgraph.Run([]string{"scatter", surf, "-rules", rulesPath, "-count", "5", "-points-only"}, bytes.NewReader(nil), &out, &errBuf); code != clicore.ExitUsage || !strings.Contains(errBuf.String(), "-count is a per-layer flag") {
		t.Fatalf("-rules with -count: exit %d, %s", code, errBuf.String())
	}
}
