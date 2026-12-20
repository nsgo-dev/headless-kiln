package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func TestInteractCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cabinet.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{-0.4, 0, -0.3, 0.4, 0.9, 0.3}, {-0.08, 0.7, 0.31, 0.08, 0.73, 0.34}})
	out := filepath.Join(dir, "out", "cabinet.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"interact", "-engine", "godot,unity,nsgo", "-out-dir", filepath.Join(dir, "engines"), "-json", "-o", out, in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.InteractResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Counts["grab"] != 1 || doc.Counts["lean"] != 4 || doc.Sidecar != filepath.Join(dir, "out", "cabinet.interact.json") {
		t.Fatalf("doc = %s", stdout.String())
	}
	for _, p := range []string{"engines/cabinet.interact.godot.json", "engines/cabinet.interact.unity.json", "engines/cabinet.interact.scene.yaml", "out/cabinet.interact.json"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Error(err)
		}
	}

	stdout.Reset()
	if code := cliassetgraph.Run([]string{"interact", "-height", "1.6", "-o", out, in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("text exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("socket_grab_0")) || !bytes.Contains(stdout.Bytes(), []byte("1 grab")) {
		t.Fatalf("text output:\n%s", stdout.String())
	}
}

func TestInteractUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "prop.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{0, 0, 0, 1, 1, 1}})
	for _, args := range [][]string{
		{"interact"},
		{"interact", filepath.Join(dir, "prop.obj")},
		{"interact", "-height", "0.2", in},
		{"interact", "-o", filepath.Join(dir, "x.gltf"), in},
		{"interact", "-engine", "cryengine", in},
		{"interact", "-out-dir", dir, in},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}
