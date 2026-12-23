package clitests3

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
)

func TestClothSimCLITear(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "torn.glb")
	args := []string{"clothsim", "-preset", "banner", "-size", "1,1", "-resolution", "10,10", "-pin", "top-corners", "-gravity", "-60", "-wind", "0,0,25", "-frames", "30"}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append(args, "-tear-threshold", "1.1", "-tear-max", "4", "-o", out, "-json"), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("clothsim tear exit %d: %s", code, stderr.String())
	}
	var doc clirestored.ClothSimResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if tr := doc.Stats.Tear; !doc.OK || tr == nil || tr.MaxPerFrame != 4 || tr.TornEdges == 0 || tr.SplitVertices == 0 || doc.Stats.Vertices <= 121 {
		t.Fatalf("unexpected tear result: %+v tear=%+v", doc.Stats, doc.Stats.Tear)
	}

	for _, bad := range [][]string{
		{"-tear-threshold", "1"},
		{"-tear-threshold", "-2"},
		{"-tear-threshold", "1.2", "-tear-max", "-1"},
		{"-tear-max", "3"},
		{"-tear-threshold", "1.2", "-animate", "-loop"},
		{"-tear-threshold", "1.2", "-pressure", "1"},
		{"-tear-threshold", "1.2", "-target-volume", "0.5"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := cliassetgraph.Run(append(append(slices.Clone(args), bad...), "-o", filepath.Join(dir, "bad.glb")), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d): %s", bad, code, clicore.ExitUsage, stderr.String())
		}
	}
}
