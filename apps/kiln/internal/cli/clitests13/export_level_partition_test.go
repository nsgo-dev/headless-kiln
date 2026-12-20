package clitests13

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// partitionValley is a row of crates every 10 m, a 20 m tower, a 300 m ground, a sun and a game manager.
const partitionValley = `version: 4
name: valley
layers:
  - name: world
    objects:
      - id: crate_a
        mesh: box
        x: 5
        posZ: 5
      - id: crate_b
        mesh: box
        x: 15
        posZ: 5
      - id: crate_c
        mesh: box
        x: 45
        posZ: 5
      - id: crate_d
        mesh: box
        x: 46
        posZ: 6
      - id: crate_e
        mesh: box
        x: 47
        posZ: 7
      - id: tower
        mesh: box
        x: 30
        posZ: 10
        scaleX: 20
        scaleY: 30
        scaleZ: 20
      - id: ground
        mesh: box
        x: 50
        "y": -1
        scaleX: 300
        scaleZ: 300
      - id: sun
        light:
          kind: directional
      - id: director
        groups: [managers]
`

func TestExportLevelPartition(t *testing.T) {
	scenePath := filepath.Join(t.TempDir(), "valley.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(partitionValley), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "lvl")
	code, stdout, stderr := clitest1.RunApp(t, nil, "export", "-level", "nsgo", "-partition", "10,far=40,max=2,always=group:managers,source=45:5", "-cell-budget", "100", "-out-dir", out, "-json", scenePath)
	if code != clicore.ExitOK {
		t.Fatalf("export exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var rep clibakemaps.ExportLevelResult
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	p := rep.Partition
	if p == nil {
		t.Fatalf("no partition in %s", stdout)
	}
	if !slices.Contains(rep.Engines[0].Files, "valley.partition.png") {
		t.Errorf("nsgo files %v", rep.Engines[0].Files)
	}
	where := map[string]string{}
	for _, o := range p.Objects {
		where[o.ID] = o.Grid
		if o.AlwaysLoaded {
			where[o.ID] = "always"
		}
	}
	for id, want := range map[string]string{"crate_a": "default", "crate_c": "default", "tower": "far", "ground": "always", "sun": "always", "director": "always"} {
		if where[id] != want {
			t.Errorf("%s in %q, want %q", id, where[id], want)
		}
	}
	cells := map[[3]int]int{}
	for _, c := range p.Cells {
		g := 0
		if c.Grid == "far" {
			g = 1
		}
		cells[[3]int{g, c.X, c.Z}] = c.Objects
		if c.VRAMBytes <= 0 {
			t.Errorf("cell %+v has no memory estimate", c)
		}
	}
	if cells[[3]int{0, 0, 0}] != 1 || cells[[3]int{0, 4, 0}] != 3 || cells[[3]int{1, 0, 0}] != 1 {
		t.Errorf("cells %v", cells)
	}
	codes := clitest2.CodesOf(rep.Diagnostics)
	if codes[diag.CodeLevelPartitionCellObjects] != 1 || codes[diag.CodeLevelPartitionCellBudget] == 0 {
		t.Errorf("codes %v: %+v", codes, rep.Diagnostics)
	}

	data, err := os.ReadFile(filepath.Join(out, "valley.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, data)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("validate: %v\n%s", err, data)
	}
	if doc.Partition == nil || doc.Partition.CellSize != 10 || doc.Partition.Plane != sceneformat.PartitionPlaneXZ || len(doc.Partition.Grids) != 1 {
		t.Fatalf("partition %+v", doc.Partition)
	}
	// NSGo Game's own partitioner, as game release runs it, puts the objects where the report says.
	res, err := sceneformat.PartitionScene(doc, sceneformat.PartitionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Manifest.Cells) != len(p.Cells) {
		t.Errorf("NSGo Game makes %d cells, the report %d", len(res.Manifest.Cells), len(p.Cells))
	}
	img, err := os.ReadFile(filepath.Join(out, "valley.partition.png"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(img)); err != nil || cfg.Width != clibakemaps.PartitionPreviewWidth {
		t.Fatalf("preview %+v %v", cfg, err)
	}

	t.Run("partition -engine nsgo", func(t *testing.T) {
		out2 := filepath.Join(t.TempDir(), "lvl")
		code, stdout, stderr := clitest1.RunApp(t, nil, "partition", "-engine", "nsgo", "-chunk-size", "10", "-stream", "far=40,max=2,always=group:managers,source=45:5", "-cell-budget", "100", "-out-dir", out2, "-json", scenePath)
		if code != clicore.ExitOK {
			t.Fatalf("partition exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
		}
		var doc cliuv.PartitionResult
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("decode: %v\n%s", err, stdout)
		}
		if doc.Engine != "nsgo" || doc.Partition == nil || len(doc.Partition.Cells) != len(p.Cells) || !slices.Contains(doc.Files, "valley.scene.yaml") {
			t.Fatalf("partition result %s", stdout)
		}
		for _, f := range []string{"valley.scene.yaml", "valley.partition.png"} {
			a, _ := os.ReadFile(filepath.Join(out, f))
			b, err := os.ReadFile(filepath.Join(out2, f))
			if err != nil || !bytes.Equal(a, b) {
				t.Errorf("%s differs from export -level nsgo -partition's (%v)", f, err)
			}
		}
	})

	t.Run("usage", func(t *testing.T) {
		for _, args := range [][]string{
			{"export", "-level", "godot", "-partition", "10", scenePath},
			{"export", "-level", "nsgo", "-cell-budget", "1MiB", scenePath},
			{"export", "-level", "nsgo", "-partition", "10,load=2,unload=1", scenePath},
			{"export", "-level", "nsgo", "-partition", "10", "-cell-budget", "lots", scenePath},
			{"partition", "-stream", "load=2", scenePath},
			{"partition", "-engine", "nsgo", "-mode", "3d", scenePath},
			{"partition", "-engine", "unity", scenePath},
		} {
			args = append(args[:len(args)-1:len(args)-1], "-out-dir", filepath.Join(t.TempDir(), "x"), scenePath)
			if code, _, _ := clitest1.RunApp(t, nil, args...); code != clicore.ExitUsage {
				t.Errorf("%v: exit %d, want usage", args, code)
			}
		}
	})
}
