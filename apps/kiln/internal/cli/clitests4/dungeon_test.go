package clitests4

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
)

func TestDungeonCLIProceduralJSONAndSceneRender(t *testing.T) {
	dir := t.TempDir()
	glbA := filepath.Join(dir, "dungeon_a.glb")
	glbB := filepath.Join(dir, "dungeon_b.glb")
	scenePath := filepath.Join(dir, "dungeon.scene.yaml")

	run := func(outPath, scOut string) climatops.DungeonResult {
		args := []string{
			"gen", "kit", "dungeon",
			"-o", outPath,
			"-rooms", "5",
			"-size", "18x18",
			"-grid", "2",
			"-height", "3",
			"-wall-thickness", "0.3",
			"-seed", "7",
			"-ceiling",
			"-json",
		}
		if scOut != "" {
			args = append(args, "-scene-out", scOut)
		}
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("dungeon exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc climatops.DungeonResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(glbA, scenePath)
	resB := run(glbB, "")

	if !resA.OK || resA.Command != "gen" || resA.Generator != "kit/dungeon" || resA.Source != "procedural" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.SceneFile != scenePath || !resA.Ceiling || !resA.HasTangents {
		t.Fatalf("unexpected metadata: %+v", resA)
	}
	if len(resA.Rooms) < 3 || len(resA.Lights) == 0 || resA.Triangles <= 0 || resA.Vertices <= 0 {
		t.Fatalf("expected populated dungeon metadata: rooms=%d lights=%d tris=%d", len(resA.Rooms), len(resA.Lights), resA.Triangles)
	}
	if resA.Triangles != resB.Triangles || resA.ASCII != resB.ASCII {
		t.Fatalf("non-deterministic dungeon result")
	}

	bytesA, err := os.ReadFile(glbA)
	if err != nil {
		t.Fatalf("read glbA: %v", err)
	}
	bytesB, err := os.ReadFile(glbB)
	if err != nil {
		t.Fatalf("read glbB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB outputs are not byte-identical")
	}

	// Verify the generated .scene.yaml renders cleanly via kiln render -device cpu.
	pngOut := filepath.Join(dir, "dungeon.png")
	var rOut, rErr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"render",
		scenePath,
		"-o", pngOut,
		"-size", "64x36",
		"-device", "cpu",
		"-json",
	}, bytes.NewReader(nil), &rOut, &rErr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln render on generated dungeon scene failed (%d): stderr=%s stdout=%s", code, rErr.String(), rOut.String())
	}
	if st, err := os.Stat(pngOut); err != nil || st.Size() == 0 {
		t.Fatalf("expected rendered PNG at %s: err=%v", pngOut, err)
	}
}

func TestDungeonCLIASCIIMap(t *testing.T) {
	dir := t.TempDir()
	mapPath := filepath.Join(dir, "layout.txt")
	ascii := strings.Join([]string{
		"#########",
		"#@.P#L.C#",
		"#...D...#",
		"#L..#..S#",
		"#########",
	}, "\n")
	if err := os.WriteFile(mapPath, []byte(ascii), 0o644); err != nil {
		t.Fatalf("write map: %v", err)
	}

	glbPath := filepath.Join(dir, "level.glb")
	scenePath := filepath.Join(dir, "level.scene.yaml")

	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "kit", "dungeon",
		"-map", mapPath,
		"-o", glbPath,
		"-scene-out", scenePath,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("dungeon -map exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}

	var doc climatops.DungeonResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Source != "ascii" || doc.Cols != 9 || doc.Rows != 5 {
		t.Fatalf("unexpected ascii result: %+v", doc)
	}
	if len(doc.Rooms) != 2 || len(doc.Doors) != 1 || len(doc.Lights) != 2 {
		t.Fatalf("rooms=%d doors=%d lights=%d, want 2/1/2", len(doc.Rooms), len(doc.Doors), len(doc.Lights))
	}

	// Verify kiln check passes on the generated scene.
	var cOut, cErr bytes.Buffer
	code = cliassetgraph.Run([]string{"check", scenePath, "-json"}, bytes.NewReader(nil), &cOut, &cErr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln check on ASCII dungeon scene failed (%d): stderr=%s stdout=%s", code, cErr.String(), cOut.String())
	}
}

func TestDungeonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing_o", []string{"gen", "kit", "dungeon"}, clicore.ExitUsage},
		{"bad_ext", []string{"gen", "kit", "dungeon", "-o", filepath.Join(dir, "out.obj")}, clicore.ExitUsage},
		{"positional", []string{"gen", "kit", "dungeon", "-o", filepath.Join(dir, "out.glb"), "extra"}, clicore.ExitUsage},
		{"bad_size", []string{"gen", "kit", "dungeon", "-o", filepath.Join(dir, "out.glb"), "-size", "big"}, clicore.ExitUsage},
		{"missing_map", []string{"gen", "kit", "dungeon", "-o", filepath.Join(dir, "out.glb"), "-map", filepath.Join(dir, "nope.txt")}, clicore.ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := cliassetgraph.Run(tc.args, bytes.NewReader(nil), &out, &errBuf)
			if code != tc.want {
				t.Fatalf("args=%v exited %d, want %d (stderr=%s)", tc.args, code, tc.want, errBuf.String())
			}
		})
	}
}
