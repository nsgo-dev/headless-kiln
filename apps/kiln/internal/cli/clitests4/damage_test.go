package clitests4

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestDamageCLIWritesStagesAndSidecars(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	out := filepath.Join(dir, "crate-damage")
	box, err := cadcore.Box(1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	clitest1.WriteCADPolyGLB(t, in, "crate", box)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"damage", in, "-stages", "3", "-decals", "0", "-chunks", "6", "-missing", "0.5", "-export", "godot,unreal", "-out-dir", out, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("damage exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res clidraw.DamageResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("damage JSON: %v\n%s", err, stdout.String())
	}
	if !res.OK || len(res.Manifest.Stages) != 3 {
		t.Fatalf("result: %+v", res)
	}
	for _, f := range []string{"intact.glb", "damaged.glb", "wrecked.glb", "damage.json", "crate.damage.godot.json", "crate.damage.unreal.json", "crate_damage_unreal.py"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("missing %s: %v", f, err)
		}
	}
	if n := len(res.Manifest.Stages[2].Missing); n == 0 {
		t.Errorf("wrecked stage lost no pieces")
	}

	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"damage", in, "-thresholds", "1,0.7,0.8", "-stages", "3", "-out-dir", out}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("rising thresholds exit=%d, want %d (stderr %s)", code, clicore.ExitUsage, stderr.String())
	}
	if code := cliassetgraph.Run([]string{"damage", in, "-dent", "deep", "-out-dir", out}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("-dent deep exit=%d, want %d", code, clicore.ExitUsage)
	}
}
