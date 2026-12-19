package scenebiome

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildArenaAllLayoutsAndSocketsInGLB(t *testing.T) {
	types := ArenaTypes()
	if len(types) != 6 {
		t.Fatalf("expected 6 arena layouts, got %d: %v", len(types), types)
	}

	cover := 0.5
	for _, layout := range types {
		t.Run(layout, func(t *testing.T) {
			sc, stats, err := BuildArena(ArenaSpec{
				Type:   layout,
				Radius: 18.0,
				Cover:  &cover,
				Spawns: 4,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("BuildArena(%s): %v", layout, err)
			}
			if stats.Type != layout {
				t.Errorf("stats.Type = %q, want %q", stats.Type, layout)
			}
			if stats.Vertices < 100 || stats.Triangles < 60 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", layout, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs || !stats.HasTangents {
				t.Errorf("%s: expected HasUVs=true and HasTangents=true, got UVs=%v tangents=%v", layout, stats.HasUVs, stats.HasTangents)
			}
			if stats.PlayableRadius <= 0 || stats.PlayableRadius > stats.Radius {
				t.Errorf("%s: unexpected playableRadius=%.3f (radius=%.3f)", layout, stats.PlayableRadius, stats.Radius)
			}
			if len(stats.Materials) < 4 {
				t.Errorf("%s: expected >= 4 materials, got %v", layout, stats.Materials)
			}
			if len(stats.Spawns) != 4 {
				t.Fatalf("%s: expected 4 spawns, got %d", layout, len(stats.Spawns))
			}
			if len(stats.PickupPads) < 4 {
				t.Fatalf("%s: expected >= 4 pickup pads, got %d", layout, len(stats.PickupPads))
			}
			if len(stats.CoverPositions) == 0 {
				t.Fatalf("%s: expected cover positions for cover=0.5", layout)
			}

			// Fighting floor alignment: spawns, pickups, and covers rest on Y = 0, and mesh spans Y = 0.
			for _, sp := range stats.Spawns {
				if math.Abs(sp.Position[1]) > 1e-6 {
					t.Errorf("%s spawn %s Y = %v, want 0", layout, sp.Name, sp.Position[1])
				}
			}
			for _, pk := range stats.PickupPads {
				if math.Abs(pk.Position[1]) > 1e-6 {
					t.Errorf("%s pickup %s Y = %v, want 0", layout, pk.Name, pk.Position[1])
				}
			}
			for i, cv := range stats.CoverPositions {
				if math.Abs(cv.Position[1]) > 1e-6 {
					t.Errorf("%s cover[%d] Y = %v, want 0", layout, i, cv.Position[1])
				}
			}
			if stats.Bounds.Min[1] > 1e-4 || stats.Bounds.Max[1] < 2.0 {
				t.Errorf("%s unexpected vertical bounds: [%.3f, %.3f]", layout, stats.Bounds.Min[1], stats.Bounds.Max[1])
			}

			// Verify UVs, unit normals, and tangents on all parts.
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s empty", layout, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch", layout, part.Material.Name)
					}
					for vi, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s normal[%d] not unit length: %.6f", layout, part.Material.Name, vi, l)
						}
					}
				}
			}

			// Export GLB with injected socket nodes and verify glTF JSON + LoadModelFS round-trip.
			glb, report, err := ExportArenaGLB(sc, stats)
			if err != nil {
				t.Fatalf("ExportArenaGLB(%s): %v", layout, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("%s: invalid GLB header", layout)
			}
			if report.Materials != len(stats.Materials) {
				t.Errorf("%s: exported materials=%d, want %d", layout, report.Materials, len(stats.Materials))
			}

			// Verify gltf.Load accepts the patched GLB.
			if _, err := gltf.Load(glb, nil); err != nil {
				t.Fatalf("%s: gltf.Load failed: %v", layout, err)
			}

			// Verify every expected socket node is present and parented in glTF JSON.
			rawDoc, _, err := scenecore3.UnpackGLB(glb)
			if err != nil {
				t.Fatalf("%s: unpackGLB: %v", layout, err)
			}
			var nodes []map[string]any
			if err := json.Unmarshal(rawDoc["nodes"], &nodes); err != nil {
				t.Fatalf("%s: decode nodes: %v", layout, err)
			}
			nodeByName := make(map[string]map[string]any, len(nodes))
			for _, n := range nodes {
				if name, ok := n["name"].(string); ok {
					nodeByName[name] = n
				}
			}
			for i := 0; i < 4; i++ {
				sname := fmt.Sprintf("socket_spawn_%02d", i)
				if _, ok := nodeByName[sname]; !ok {
					t.Errorf("%s: missing glTF node %q", layout, sname)
				}
			}
			if _, ok := nodeByName["socket_boss"]; !ok {
				t.Errorf("%s: missing glTF node %q", layout, "socket_boss")
			}
			for i := range stats.PickupPads {
				pname := fmt.Sprintf("socket_pickup_%02d", i)
				if _, ok := nodeByName[pname]; !ok {
					t.Errorf("%s: missing glTF node %q", layout, pname)
				}
			}

			// Reload through LoadModelFS to confirm full engine round-trip.
			fsys := fstest.MapFS{"arena.glb": &fstest.MapFile{Data: glb}}
			reloaded, _, err := sceneclothedit1.LoadModelFS(fsys, "arena.glb", scenecore2.ImportOptions{})
			if err != nil {
				t.Fatalf("LoadModelFS(%s): %v", layout, err)
			}
			if len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
				t.Fatalf("%s: reloaded GLB has no drawable parts", layout)
			}
		})
	}
}

func TestBuildArenaSymmetricSpawnsAndPickups(t *testing.T) {
	cover := 0.5
	for _, spawnCount := range []int{2, 4, 6, 8} {
		for _, layout := range []string{ArenaTypeColosseum, ArenaTypeCourtyard, ArenaTypeSciFiDeck} {
			_, stats, err := BuildArena(ArenaSpec{
				Type:   layout,
				Radius: 20.0,
				Cover:  &cover,
				Spawns: spawnCount,
				Seed:   3,
			})
			if err != nil {
				t.Fatalf("BuildArena(%s, spawns=%d): %v", layout, spawnCount, err)
			}
			if len(stats.Spawns) != spawnCount {
				t.Fatalf("%s: got %d spawns, want %d", layout, len(stats.Spawns), spawnCount)
			}

			// Every spawn must be equidistant from center (0, 0).
			refDist := math.Hypot(stats.Spawns[0].Position[0], stats.Spawns[0].Position[2])
			if refDist < 5.0 {
				t.Fatalf("%s: spawn radius too small: %.3f", layout, refDist)
			}
			for i, sp := range stats.Spawns {
				d := math.Hypot(sp.Position[0], sp.Position[2])
				if math.Abs(d-refDist) > 1e-4 {
					t.Errorf("%s spawn[%d] dist=%.6f != ref=%.6f", layout, i, d, refDist)
				}
				// Even spawn counts must have exact antipodal symmetry.
				if spawnCount%2 == 0 {
					opp := stats.Spawns[(i+spawnCount/2)%spawnCount]
					if math.Abs(sp.Position[0]+opp.Position[0]) > 1e-4 ||
						math.Abs(sp.Position[2]+opp.Position[2]) > 1e-4 {
						t.Errorf("%s spawn[%d]=%v not antipodal to spawn[%d]=%v",
							layout, i, sp.Position, (i+spawnCount/2)%spawnCount, opp.Position)
					}
				}
			}

			// Pickup pads must also be equidistant from center (0, 0).
			pkRef := math.Hypot(stats.PickupPads[0].Position[0], stats.PickupPads[0].Position[2])
			for i, pk := range stats.PickupPads {
				d := math.Hypot(pk.Position[0], pk.Position[2])
				if math.Abs(d-pkRef) > 1e-4 {
					t.Errorf("%s pickup[%d] dist=%.6f != ref=%.6f", layout, i, d, pkRef)
				}
			}
		}
	}
}

func TestBuildArenaCoverScaling(t *testing.T) {
	densities := []float64{0.0, 0.25, 0.5, 0.75, 1.0}
	for _, layout := range []string{ArenaTypeColosseum, ArenaTypeCourtyard, ArenaTypeSciFiDeck, ArenaTypeRooftop} {
		prevCount := -1
		for _, d := range densities {
			cov := d
			_, stats, err := BuildArena(ArenaSpec{
				Type:   layout,
				Radius: 18.0,
				Cover:  &cov,
				Spawns: 4,
				Seed:   11,
			})
			if err != nil {
				t.Fatalf("BuildArena(%s, cover=%.2f): %v", layout, d, err)
			}
			n := len(stats.CoverPositions)
			if d == 0.0 && n != 0 {
				t.Errorf("%s cover=0.0 produced %d cover objects, want 0", layout, n)
			}
			if d > 0.0 && n == 0 {
				t.Errorf("%s cover=%.2f produced 0 cover objects", layout, d)
			}
			if prevCount >= 0 && n < prevCount {
				t.Errorf("%s cover count decreased from %d to %d at cover=%.2f", layout, prevCount, n, d)
			}
			prevCount = n
		}
		// Ensure cover=1.0 produces strictly more cover than cover=0.25.
		cLow, cHigh := 0.25, 1.0
		_, stLow, _ := BuildArena(ArenaSpec{Type: layout, Radius: 18.0, Cover: &cLow, Spawns: 4, Seed: 11})
		_, stHigh, _ := BuildArena(ArenaSpec{Type: layout, Radius: 18.0, Cover: &cHigh, Spawns: 4, Seed: 11})
		if len(stHigh.CoverPositions) <= len(stLow.CoverPositions) {
			t.Errorf("%s cover=1.0 (%d) should exceed cover=0.25 (%d)", layout, len(stHigh.CoverPositions), len(stLow.CoverPositions))
		}
	}
}

func TestBuildArenaSceneYAMLValidation(t *testing.T) {
	cover := 0.5
	for _, layout := range ArenaTypes() {
		t.Run(layout, func(t *testing.T) {
			_, stats, err := BuildArena(ArenaSpec{
				Type:   layout,
				Radius: 18.0,
				Cover:  &cover,
				Spawns: 4,
				Seed:   5,
			})
			if err != nil {
				t.Fatalf("BuildArena(%s): %v", layout, err)
			}
			raw, err := BuildArenaSceneYAML("arena.glb", stats)
			if err != nil {
				t.Fatalf("BuildArenaSceneYAML(%s): %v", layout, err)
			}
			doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: layout + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v", layout, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", layout, err)
			}
			if doc.Version != sceneformat.CurrentVersion {
				t.Errorf("%s scene version=%d, want %d", layout, doc.Version, sceneformat.CurrentVersion)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Errorf("%s scene missing calibrated mood environment", layout)
			}
			hasOverviewCam := false
			hasArenaModel := false
			for _, layer := range doc.Layers {
				for _, obj := range layer.Objects {
					if obj.ID == "overview_cam" && obj.Camera != nil && obj.Camera.Current {
						hasOverviewCam = true
					}
					if obj.ID == "arena" && obj.Model == "arena.glb" {
						hasArenaModel = true
					}
				}
			}
			if !hasOverviewCam {
				t.Errorf("%s scene missing current overview_cam", layout)
			}
			if !hasArenaModel {
				t.Errorf("%s scene missing arena model object", layout)
			}
		})
	}
}

func TestBuildArenaDeterminismAndSeedVariation(t *testing.T) {
	cover := 0.6
	spec := ArenaSpec{
		Type:   ArenaTypeLavaPit,
		Radius: 18.0,
		Cover:  &cover,
		Spawns: 4,
		Seed:   42,
	}
	sc1, st1, err := BuildArena(spec)
	if err != nil {
		t.Fatalf("BuildArena 1: %v", err)
	}
	sc2, st2, err := BuildArena(spec)
	if err != nil {
		t.Fatalf("BuildArena 2: %v", err)
	}
	if st1.Vertices != st2.Vertices || st1.Triangles != st2.Triangles || st1.Bounds != st2.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", st1, st2)
	}
	glb1, _, err := ExportArenaGLB(sc1, st1)
	if err != nil {
		t.Fatalf("ExportArenaGLB 1: %v", err)
	}
	glb2, _, err := ExportArenaGLB(sc2, st2)
	if err != nil {
		t.Fatalf("ExportArenaGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected byte-identical GLB outputs for identical seed")
	}

	// Different seed alters procedural cover placement / boulder facets.
	specOther := spec
	specOther.Seed = 99
	scOther, stOther, err := BuildArena(specOther)
	if err != nil {
		t.Fatalf("BuildArena seed 99: %v", err)
	}
	glbOther, _, err := ExportArenaGLB(scOther, stOther)
	if err != nil {
		t.Fatalf("ExportArenaGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glbOther) {
		t.Errorf("expected different seeds to produce different lava-pit GLB output")
	}
}

func TestBuildArenaValidationErrors(t *testing.T) {
	negCover := -0.1
	bigCover := 1.5
	nanCover := math.NaN()

	cases := []ArenaSpec{
		{Type: "swamp-pit"},
		{Type: ArenaTypeColosseum, Radius: 2.0},
		{Type: ArenaTypeColosseum, Radius: 120.0},
		{Type: ArenaTypeColosseum, Radius: math.NaN()},
		{Type: ArenaTypeCourtyard, Cover: &negCover},
		{Type: ArenaTypeCourtyard, Cover: &bigCover},
		{Type: ArenaTypeCourtyard, Cover: &nanCover},
		{Type: ArenaTypeSciFiDeck, Spawns: 1},
		{Type: ArenaTypeSciFiDeck, Spawns: 32},
	}
	for _, tc := range cases {
		if _, _, err := BuildArena(tc); err == nil {
			t.Errorf("BuildArena(%+v): expected error, got nil", tc)
		}
	}
}
