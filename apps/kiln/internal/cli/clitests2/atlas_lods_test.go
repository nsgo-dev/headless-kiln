package clitests2

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestAtlasCLIWritesLODs(t *testing.T) {
	dir := t.TempDir()
	// Remap squeezes each vertex's UV into its tile, so only a texture read once survives a level with fewer vertices; rebake keeps a tiling one.
	for _, tc := range []struct {
		mode   string
		repeat float32
	}{{"remap", 1}, {"rebake", 2}} {
		mode := tc.mode
		in := clitest3.WriteAtlasLODFixture(t, dir, tc.repeat)
		t.Run(mode, func(t *testing.T) {
			out := filepath.Join(dir, mode, "board-atlas.glb")
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run([]string{"atlas", in, "-o", out, "-size", "128", "-margin", "2", "-mode", mode, "-json"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}
			var doc struct {
				ImportSidecar string `json:"importSidecar"`
				Diagnostics   []struct {
					Message string `json:"message"`
				} `json:"diagnostics"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			if doc.ImportSidecar == "" {
				t.Error("no import sidecar written for the LOD chain")
			}
			for _, d := range doc.Diagnostics {
				if strings.Contains(d.Message, "detail level") {
					t.Errorf("unexpected diagnostic %q", d.Message)
				}
			}
			sc, ds, err := climesh.LoadMeshInput(out)
			if err != nil || sc == nil {
				t.Fatalf("load %s: %v %v", out, err, ds)
			}
			var board *scenemodel.Part
			for _, d := range sc.Built.Drawables {
				for pi := range d.Parts {
					if len(d.Parts[pi].LODs) > 0 {
						board = &d.Parts[pi]
					}
				}
			}
			if board == nil || len(board.LODs) != 2 {
				t.Fatal("the written model does not load with the board's two detail levels")
			}
			atlas := board.Material.BaseColorTexture
			if atlas == nil || atlas.Image == nil {
				t.Fatal("the board does not draw with the atlas")
			}
			fine, coarse := board.LODs[0].Mesh, board.LODs[1].Mesh
			if len(coarse.UVs) != len(coarse.Positions) {
				t.Fatalf("coarse level has %d UVs for %d vertices", len(coarse.UVs), len(coarse.Positions))
			}
			for _, pt := range [][2]float64{{0.1, 0.3}, {0.4, 0.8}, {0.6, 0.2}, {0.9, 0.7}} {
				want, ok1 := clitest1.TexelAt(fine, atlas.Image, pt[0], pt[1])
				got, ok2 := clitest1.TexelAt(coarse, atlas.Image, pt[0], pt[1])
				if !ok1 || !ok2 {
					t.Fatalf("a level does not cover %v", pt)
				}
				if d := max(clitest2.AbsDiff(uint32(want.R), uint32(got.R)), clitest2.AbsDiff(uint32(want.G), uint32(got.G)), clitest2.AbsDiff(uint32(want.B), uint32(got.B))); d > 3 {
					t.Errorf("at %v the finest level samples %v but the coarser one %v", pt, want, got)
				}
			}
		})
	}
}
