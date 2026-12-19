package clitests6

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/interiormap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

func TestInteriormapCLIAtlasFacadePreview(t *testing.T) {
	dir := t.TempDir()
	sc, _, err := scenespline.BuildBuilding(scenespline.BuildingSpec{Style: scenespline.BuildingStyleModern, Floors: 2, Seed: 2})
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "building.glb")
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	atlas := filepath.Join(dir, "rooms.png")
	out := filepath.Join(dir, "tagged.glb")
	preview := filepath.Join(dir, "preview.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"interiormap", "-atlas", atlas, "-rooms", "2", "-variants", "unlit,lit", "-cell", "16", "-depth", "0.5",
		"-facade", in, "-o", out, "-lit-ratio", "0.5", "-preview", preview, "-preview-size", "64x48", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc climatops.InteriormapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Atlas == nil || doc.Facade == nil || doc.Preview != preview {
		t.Fatalf("result %+v", doc)
	}
	if doc.Atlas.Cols != 2 || doc.Atlas.Rows != 2 || doc.Atlas.Width != 32 || doc.Atlas.BackWall != 0.5 || doc.Atlas.Device != "cpu" {
		t.Errorf("atlas %+v", doc.Atlas)
	}
	n := len(doc.Facade.Windows)
	if n == 0 || doc.Facade.Lit != (n+1)/2 && doc.Facade.Lit != n/2 {
		t.Errorf("%d windows, %d lit", n, doc.Facade.Lit)
	}
	var side interiormap.AtlasReport
	raw, err := os.ReadFile(doc.Atlas.Sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &side); err != nil || side.Cols != 2 || len(side.Variants) != 2 || !side.Variants[1].Lit {
		t.Errorf("sidecar %s: %v %+v", doc.Atlas.Sidecar, err, side)
	}
	for _, p := range []string{atlas, preview} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		_, err = png.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() != int64(doc.Facade.Bytes) {
		t.Errorf("tagged glb: %v", err)
	}
}

func TestInteriormapCLIUsage(t *testing.T) {
	for _, args := range [][]string{
		{"interiormap"},
		{"interiormap", "-facade", "b.glb"},
		{"interiormap", "-atlas", "a.png", "-preview", "p.png"},
		{"interiormap", "-atlas", "a.png", "-variants", "lit+unlit"},
		{"interiormap", "-atlas", "a.png", "-depth", "0"},
		{"interiormap", "-facade", "b.glb", "-o", "o.glb", "-lit-ratio", "2"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}
