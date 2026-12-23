package meshte

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTerrainCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMountains := filepath.Join(dir, "alpine.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "terrain",
		"-preset", "mountains",
		"-width", "30",
		"-depth", "25",
		"-height", "8",
		"-segments", "20",
		"-frequency", "2.5",
		"-octaves", "6",
		"-seed", "42",
		"-skirt", "1.5",
		"-uv-tile", "6",
		"-json",
		"-o", outMountains,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh terrain exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mterResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	wantTris := 20*20*2 + 4*20*2
	if !doc.OK || doc.Command != "gen" || doc.Output != outMountains ||
		doc.Preset != "mountains" || doc.Segs != 20 || doc.Seed != 42 ||
		doc.Triangles != wantTris || !doc.BiomeColors || doc.MaxY <= doc.MinY {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outMountains)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if _, ok := g.Meshes[0].Primitives[0].Attributes["COLOR_0"]; !ok {
		t.Fatalf("expected COLOR_0 attribute in output GLB")
	}

	// Plain text run with biome-colors disabled.
	outDunes := filepath.Join(dir, "dunes.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "terrain",
		"-preset", "dunes",
		"-segments", "16",
		"-biome-colors=false",
		"-o", outDunes,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh terrain dunes exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDunes) || !strings.Contains(stdout.String(), "preset=dunes") || !strings.Contains(stdout.String(), "tris=512") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	dataDunes, err := os.ReadFile(outDunes)
	if err != nil {
		t.Fatalf("read dunes glb: %v", err)
	}
	gDunes, err := gltf.Load(dataDunes, nil)
	if err != nil {
		t.Fatalf("gltf.Load dunes failed: %v", err)
	}
	if _, ok := gDunes.Meshes[0].Primitives[0].Attributes["COLOR_0"]; ok {
		t.Fatalf("did not expect COLOR_0 when -biome-colors=false")
	}
}

func TestMeshTerrainCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "terrain"},
		{"gen", "mesh", "terrain", "extra.glb", "-o", outPath},
		{"gen", "mesh", "terrain", "-preset", "bogus", "-o", outPath},
		{"gen", "mesh", "terrain", "-width", "0", "-o", outPath},
		{"gen", "mesh", "terrain", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "terrain", "-height", "0", "-o", outPath},
		{"gen", "mesh", "terrain", "-segments", "3", "-o", outPath},
		{"gen", "mesh", "terrain", "-segments", "257", "-o", outPath},
		{"gen", "mesh", "terrain", "-frequency", "0", "-o", outPath},
		{"gen", "mesh", "terrain", "-octaves", "0", "-o", outPath},
		{"gen", "mesh", "terrain", "-octaves", "9", "-o", outPath},
		{"gen", "mesh", "terrain", "-skirt", "-0.5", "-o", outPath},
		{"gen", "mesh", "terrain", "-uv-tile", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
