package clitests8

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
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

func TestPhyspropBuoyancyCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "raft.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{-1, 0, -2, 1, 0.2, 2}})
	out := filepath.Join(dir, "out", "raft.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"physprop", "-density", "500", "-buoyancy", "-fluid-density", "1025", "-pontoons", "6", "-json", "-o", out, in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.PhyspropResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if len(doc.Bodies) != 1 || doc.Bodies[0].Buoyancy == nil {
		t.Fatalf("doc = %s", stdout.String())
	}
	bu := doc.Bodies[0].Buoyancy
	if !bu.Floats || !bu.Stable || bu.FluidDensity != 1025 || len(bu.Pontoons) != 6 || math.Abs(bu.Draft-0.2*500/1025) > 1e-6 {
		t.Errorf("buoyancy %+v", bu)
	}

	stdout.Reset()
	if code := cliassetgraph.Run([]string{"physprop", "-density", "500", "-buoyancy", "-o", out, in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("text exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("GM ROLL")) || !bytes.Contains(stdout.Bytes(), []byte("true")) {
		t.Fatalf("text output:\n%s", stdout.String())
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
		{"physprop", "-pontoons", "4", in},
		{"physprop", "-fluid-density", "1025", in},
		{"physprop", "-buoyancy", "-fluid-density", "0", in},
		{"physprop", "-buoyancy", "-pontoons", "65", in},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}
