package cmdl

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestLootCLIDeterminismJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "chest_a.glb")
	outB := filepath.Join(dir, "chest_b.glb")
	scenePath := filepath.Join(dir, "chest.scene.yaml")

	run := func(outPath, scPath string) lootResult {
		args := []string{
			"loot",
			"-type", "treasure-chest",
			"-state", "open",
			"-tier", "legendary",
			"-width", "1.3",
			"-depth", "0.8",
			"-height", "0.9",
			"-seed", "17",
			"-o", outPath,
			"-json",
		}
		if scPath != "" {
			args = append(args, "-scene", scPath)
		}
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("loot exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc lootResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA, scenePath)
	resB := run(outB, "")
	if !resA.OK || resA.Command != "loot" || resA.Type != "treasure-chest" || resA.State != "open" || resA.Tier != "legendary" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.SceneFile != scenePath {
		t.Fatalf("sceneFile = %q, want %q", resA.SceneFile, scenePath)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) == 0 {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || *resA.Bounds != *resB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB outputs are not byte-identical")
	}

	rawScene, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatalf("read scene yaml: %v", err)
	}
	decoded, err := sceneformat.Parse(rawScene)
	if err != nil {
		t.Fatalf("sceneformat.Parse: %v", err)
	}
	if err := sceneformat.Validate(decoded); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
}

func TestLootCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	states := scenebiome.LootStates()
	tiers := scenebiome.LootTiers()

	for i, lt := range scenebiome.LootTypes() {
		st := states[i%len(states)]
		tier := tiers[i%len(tiers)]
		outPath := filepath.Join(dir, lt+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"loot",
			"-type", lt,
			"-state", st,
			"-tier", tier,
			"-seed", "3",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("loot %s exited %d: stderr=%s", lt, code, errBuf.String())
		}
		var doc lootResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", lt, err)
		}
		if !doc.OK || doc.Type != lt || doc.State != st || doc.Tier != tier || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s: %+v", lt, doc)
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outPath, info, err, doc.Bytes)
		}
	}
}

func TestLootCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "loot.glb")

	cases := [][]string{
		{"loot", "-json"},
		{"loot", "-o", filepath.Join(dir, "loot.obj"), "-json"},
		{"loot", "-type", "bogus", "-o", outPath, "-json"},
		{"loot", "-state", "bogus", "-o", outPath, "-json"},
		{"loot", "-tier", "bogus", "-o", outPath, "-json"},
		{"loot", "-width", "0", "-o", outPath, "-json"},
		{"loot", "-depth", "-1", "-o", outPath, "-json"},
		{"loot", "-height", "-0.5", "-o", outPath, "-json"},
		{"loot", "extra-arg", "-o", outPath, "-json"},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v exited %d, want ExitUsage (%d)", args, code, ExitUsage)
		}
		var doc clikit.Result
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Errorf("args %v invalid JSON error envelope: %v\n%s", args, err, out.String())
			continue
		}
		if doc.OK || doc.Command != "loot" || doc.Error == "" {
			t.Errorf("args %v unexpected error envelope: %+v", args, doc)
		}
	}
}
