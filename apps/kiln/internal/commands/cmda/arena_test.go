package cmda

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestArenaCLIAllLayoutsAndSceneYAML(t *testing.T) {
	dir := t.TempDir()

	for _, layout := range scenebiome.ArenaTypes() {
		t.Run(layout, func(t *testing.T) {
			glbPath := filepath.Join(dir, layout+".glb")
			scenePath := filepath.Join(dir, layout+".scene.yaml")

			var out, errBuf bytes.Buffer
			code := Run([]string{
				"arena",
				"-type", layout,
				"-radius", "16",
				"-cover", "0.5",
				"-spawns", "4",
				"-seed", "7",
				"-scene", scenePath,
				"-o", glbPath,
				"-json",
			}, bytes.NewReader(nil), &out, &errBuf)
			if code != ExitOK {
				t.Fatalf("arena %s exited %d: stderr=%s stdout=%s", layout, code, errBuf.String(), out.String())
			}

			var doc arenaResult
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatalf("decode json (%s): %v\n%s", layout, err, out.String())
			}
			if !doc.OK || doc.Command != "arena" || doc.Type != layout {
				t.Fatalf("unexpected envelope (%s): %+v", layout, doc)
			}
			if doc.Triangles <= 0 || doc.Vertices <= 0 || !doc.HasUVs || !doc.HasTangents || doc.Bounds == nil {
				t.Fatalf("expected valid mesh metadata (%s): %+v", layout, doc)
			}
			if doc.PlayableRadius <= 0 || doc.PlayableRadius > doc.Radius {
				t.Errorf("%s playableRadius=%v radius=%v", layout, doc.PlayableRadius, doc.Radius)
			}
			if len(doc.Spawns) != 4 || len(doc.PickupPads) < 4 || len(doc.CoverPositions) == 0 {
				t.Errorf("%s gameplay metadata missing: spawns=%d pickups=%d cover=%d",
					layout, len(doc.Spawns), len(doc.PickupPads), len(doc.CoverPositions))
			}

			// Verify GLB file exists and matches reported byte length.
			info, err := os.Stat(glbPath)
			if err != nil || int(info.Size()) != doc.Bytes {
				t.Fatalf("%s GLB stat=%v err=%v jsonBytes=%d", layout, info, err, doc.Bytes)
			}

			// Verify optional .scene.yaml decodes and passes sceneformat.Validate.
			rawYAML, err := os.ReadFile(scenePath)
			if err != nil {
				t.Fatalf("%s read scene yaml: %v", layout, err)
			}
			sceneDoc, err := sceneformat.ParseWith(rawYAML, sceneformat.ParseOptions{File: scenePath})
			if err != nil {
				t.Fatalf("%s sceneformat.ParseWith: %v", layout, err)
			}
			if err := sceneformat.Validate(sceneDoc); err != nil {
				t.Fatalf("%s sceneformat.Validate: %v", layout, err)
			}
		})
	}
}

func TestArenaCLIDeterminismAndCoverScaling(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "arena_a.glb")
	outB := filepath.Join(dir, "arena_b.glb")
	sceneA := filepath.Join(dir, "arena_a.scene.yaml")
	sceneB := filepath.Join(dir, "arena_b.scene.yaml")

	runArena := func(glbPath, scenePath, coverStr string) arenaResult {
		var out, errBuf bytes.Buffer
		args := []string{
			"arena",
			"-type", "colosseum",
			"-radius", "18",
			"-cover", coverStr,
			"-spawns", "6",
			"-seed", "13",
			"-o", glbPath,
			"-json",
		}
		if scenePath != "" {
			args = append(args, "-scene", scenePath)
		}
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("arena exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var res arenaResult
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return res
	}

	resA := runArena(outA, sceneA, "0.5")
	resB := runArena(outB, sceneB, "0.5")
	if resA.Triangles != resB.Triangles || resA.Vertices != resB.Vertices || *resA.Bounds != *resB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
	}
	bytesA, _ := os.ReadFile(outA)
	bytesB, _ := os.ReadFile(outB)
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLB files")
	}

	// Verify spawn equidistant symmetry in JSON output.
	refDist := math.Hypot(resA.Spawns[0].Position[0], resA.Spawns[0].Position[2])
	for i, sp := range resA.Spawns {
		d := math.Hypot(sp.Position[0], sp.Position[2])
		if math.Abs(d-refDist) > 1e-4 {
			t.Errorf("spawn[%d] dist=%.6f != ref=%.6f", i, d, refDist)
		}
	}

	// Verify cover scaling via CLI flag.
	resZero := runArena(filepath.Join(dir, "cov0.glb"), "", "0")
	resFull := runArena(filepath.Join(dir, "cov1.glb"), "", "1")
	if len(resZero.CoverPositions) != 0 {
		t.Errorf("-cover 0 produced %d cover positions, want 0", len(resZero.CoverPositions))
	}
	if len(resFull.CoverPositions) <= len(resA.CoverPositions) {
		t.Errorf("-cover 1 (%d) should exceed -cover 0.5 (%d)", len(resFull.CoverPositions), len(resA.CoverPositions))
	}
}

func TestArenaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	cases := [][]string{
		{"arena"},
		{"arena", "-o", filepath.Join(dir, "bad.obj")},
		{"arena", "-type", "unknown", "-o", validOut},
		{"arena", "-cover", "1.5", "-o", validOut},
		{"arena", "-spawns", "1", "-o", validOut},
		{"arena", "-o", validOut, "extra-arg"},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, errBuf.String())
		}
	}
}
