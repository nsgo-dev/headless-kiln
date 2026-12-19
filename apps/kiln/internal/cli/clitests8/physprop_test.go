package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/cliuv"
)

func TestPhyspropCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "door.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{0, 0, -0.025, 0.9, 2, 0.025}, {0.75, 0.95, 0.025, 0.85, 1, 0.1}})
	out := filepath.Join(dir, "out", "door.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"physprop", "-density", "700", "-json", "-o", out, in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.PhyspropResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || len(doc.Bodies) != 1 || doc.Bodies[0].Source != "mesh" || doc.Sidecar != filepath.Join(dir, "out", "door.physprop.json") {
		t.Fatalf("doc = %s", stdout.String())
	}
	node := doc.Bodies[0].Node

	stdout.Reset()
	args := []string{"physprop", "-joint", "hinge:" + node + ",axis=auto,limits=0,100", "-mass", node + "=30", "-engine", "godot,unity", "-out-dir", filepath.Join(dir, "engines"), "-o", out, in}
	if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("text exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("auto:door")) || !bytes.Contains(stdout.Bytes(), []byte("30 kg, 1 joints")) {
		t.Fatalf("text output:\n%s", stdout.String())
	}
	for _, p := range []string{"engines/door.physprop.godot.json", "engines/door.physprop.tscn", "engines/KilnPhysPropImporter.cs", "out/door.physprop.json"} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Error(err)
		}
	}
}

func TestPhyspropUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "prop.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{0, 0, 0, 1, 1, 1}})
	for _, args := range [][]string{
		{"physprop"},
		{"physprop", filepath.Join(dir, "prop.obj")},
		{"physprop", "-density", "0", in},
		{"physprop", "-mass", "Door", in},
		{"physprop", "-joint", "spin:Door", in},
		{"physprop", "-o", filepath.Join(dir, "x.gltf"), in},
		{"physprop", "-engine", "cryengine", in},
		{"physprop", "-out-dir", dir, in},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}
