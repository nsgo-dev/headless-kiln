package sceneclinic

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneoffice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewrinkle"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestSculptDraftExamplesConnected(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping example sculpt draft test in -short mode")
	}
	cases := []struct {
		name string
		path string
	}{
		{"goblin", filepath.Join("../../..", "..", "examples", "goblin", "goblin_body.sculpt.yaml")},
		{"deathwing", filepath.Join("../../..", "..", "examples", "deathwing", "deathwing.sculpt.yaml")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(tc.path)
			if err != nil {
				t.Skipf("example not found: %v", err)
			}
			doc, ds := sceneparams.ParseSculpt(tc.path, raw)
			if len(ds) > 0 {
				t.Fatalf("ParseSculpt: %v", ds)
			}
			df, err := sceneoffice.CompileSculptDraftCtx(context.Background(), doc)
			if err != nil {
				t.Fatalf("CompileSculptDraftCtx: %v", err)
			}
			sc, _, err := scenefloristry.BuildSculptShellSceneCtx(context.Background(), doc.Name, df, scenesculpt.SculptSurfaceOptions{})
			if err != nil {
				t.Fatalf("BuildSculptShellSceneCtx: %v", err)
			}
			if _, err := PaintSculptCtx(context.Background(), sc, df, math3d.Mat4Identity(), true); err != nil {
				t.Fatalf("PaintSculptCtx: %v", err)
			}
			own, err := scenewrinkle.AnalyzeSculptOwnersCtx(context.Background(), sc, df, math3d.Mat4Identity(), raw)
			if err != nil {
				t.Fatalf("AnalyzeSculptOwnersCtx: %v", err)
			}
			if len(own.Fragments) > 0 {
				t.Errorf("%s draft main solid has %d floating fragments, want 0: %+v", tc.name, len(own.Fragments), own.Fragments)
			}
			for id, info := range sceneclothedit2.AnalyzeTopology(sc) {
				if !info.Watertight {
					t.Errorf("%s draft object %q is not watertight (boundary=%d nonManifold=%d)", tc.name, id, info.BoundaryEdges, info.NonManifoldEdges)
				}
			}

			// Verify deathwing's wing_membranes shell has no scattered loose fragments
			// (only the two mirrored wings).
			if tc.name == "deathwing" {
				for k := range df.Shells {
					sh := &df.Shells[k]
					if df.Groups[sh.Group].Name != "wing_membranes" {
						continue
					}
					mesh, _, _, err := sh.Field.PolygonizeStatsCtx(context.Background())
					if err != nil {
						t.Fatalf("wing_membranes polygonize: %v", err)
					}
					if sh.Mirror >= 0 {
						mesh = scenesculpt.WithReflection(mesh, sh.Mirror)
					}
					wsc := sceneclothedit2.WrapSculptAsScene("wing_membranes", []scenemodel.Part{{Mesh: mesh}})
					info := sceneclothedit2.AnalyzeTopology(wsc)["wing_membranes"]
					if info.Shells != 2 {
						t.Errorf("deathwing draft wing_membranes has %d connected shells, want 2 (left and right wings, no loose fragments)", info.Shells)
					}
				}
			}
		})
	}
}
