package clitests14

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestRealizeCLIExpandsInstancerOutput(t *testing.T) {
	dir := t.TempDir()
	protoPath := filepath.Join(dir, "bush.glb")
	clitest2.WriteTestInstancerPropGLB(t, protoPath)
	instPath := filepath.Join(dir, "bushes.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"instancer", "-prototype", protoPath, "-count", "12", "-seed", "3", "-scale-range", "0.8,1.4", "-yaw-random", "-o", filepath.Join(dir, "m.json"), "-gltf", instPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("instancer exit %d: %s", code, stderr.String())
	}

	outPath := filepath.Join(dir, "realized.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"realize", "-o", outPath, "-json", instPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("realize exit %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clitintmask.RealizeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode -json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "realize" || doc.InstancedNodes == 0 || doc.Instances != 12*doc.InstancedNodes {
		t.Fatalf("result = %+v, want 12 instances per instanced node", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("load realized GLB: %v", err)
	}
	if got := len(g.DrawableNodes()); got != doc.Instances {
		t.Fatalf("drawable nodes = %d, want one per instance (%d)", got, doc.Instances)
	}

	// Kiln itself now sees every copy instead of warning that it drops the extension.
	stdout.Reset()
	stderr.Reset()
	cliassetgraph.Run([]string{"inspect", outPath}, nil, &stdout, &stderr)
	if out := stdout.String() + stderr.String(); strings.Contains(out, "EXT_mesh_gpu_instancing") {
		t.Fatalf("inspect still reports the extension:\n%s", out)
	}
}

func TestRealizeCLIRejectsUninstancedGLB(t *testing.T) {
	dir := t.TempDir()
	protoPath := filepath.Join(dir, "bush.glb")
	clitest2.WriteTestInstancerPropGLB(t, protoPath)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"realize", "-o", filepath.Join(dir, "x.glb"), protoPath}, nil, &stdout, &stderr); code == clicore.ExitOK {
		t.Fatal("realize of a GLB without EXT_mesh_gpu_instancing succeeded")
	}
	if code := cliassetgraph.Run([]string{"realize", "model.obj"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("realize of a non-GLB exit %d, want usage", code)
	}
}
