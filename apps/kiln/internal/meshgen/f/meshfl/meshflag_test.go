package meshfl

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshFlagCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBanner := filepath.Join(dir, "castle_banner.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "flag",
		"-style", "banner",
		"-height", "4.0",
		"-flag-width", "0.9",
		"-flag-height", "2.0",
		"-wave", "0.2",
		"-pole-color", "#444850",
		"-cloth-color", "#1f4e99",
		"-json",
		"-o", outBanner,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh flag exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mflgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBanner ||
		doc.Style != "banner" || doc.Submeshes != 2 || !doc.WindColors ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outBanner)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Meshes) != 2 || len(g.Materials) != 2 {
		t.Fatalf("expected 2 meshes and 2 materials, got meshes=%d mats=%d", len(g.Meshes), len(g.Materials))
	}
	if mflgMaxDistancePrims(g) != 0 {
		t.Fatal("a flag written without -engine nsgo has a _MAX_DISTANCE attribute")
	}

	// Plain text run with tapestry style and wind-colors disabled.
	outTapestry := filepath.Join(dir, "wall_tapestry.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "flag",
		"-style", "tapestry",
		"-wind-colors=false",
		"-o", outTapestry,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh flag tapestry exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTapestry) || !strings.Contains(stdout.String(), "style=tapestry") || !strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFlagCLIEngineNSGo(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "war_banner.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "flag", "-style", "banner", "-engine", "nsgo", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh flag exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mflgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	scene := filepath.Join(dir, "war_banner.cloth.scene.yaml")
	if n := doc.NSGo; n == nil || n.Scene != scene || n.Model != "war_banner.glb" || n.Pin != "top" || n.Mesh != "flag/flag_cloth" || n.Wind[2] <= 0 || n.Turbulence <= 0 {
		t.Fatalf("nsgo report = %+v", doc.NSGo)
	}
	glb, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := mflgMaxDistancePrims(g); n != 1 {
		t.Fatalf("%d primitives have a _MAX_DISTANCE attribute, want the cloth's", n)
	}
	data, err := os.ReadFile(scene)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cloth3d:", "model: war_banner.glb", "mesh: flag/flag_cloth", "maxDistanceAttribute: _MAX_DISTANCE", "drag: 1", "turbulence:", "damping: 0.1"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("scene lacks %q:\n%s", want, data)
		}
	}
}

func TestMeshFlagCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "flag"},
		{"gen", "mesh", "flag", "extra.glb", "-o", outPath},
		{"gen", "mesh", "flag", "-style", "curtain", "-o", outPath},
		{"gen", "mesh", "flag", "-height", "0", "-o", outPath},
		{"gen", "mesh", "flag", "-flag-width", "-0.1", "-o", outPath},
		{"gen", "mesh", "flag", "-flag-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "flag", "-wave", "-0.1", "-o", outPath},
		{"gen", "mesh", "flag", "-wave", "1.5", "-o", outPath},
		{"gen", "mesh", "flag", "-engine", "unity", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "flag", "-cloth-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad cloth-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}

// mflgMaxDistancePrims counts the primitives of g with a _MAX_DISTANCE vertex attribute.
func mflgMaxDistancePrims(g *gltf.Document) int {
	n := 0
	for _, m := range g.Meshes {
		for _, p := range m.Primitives {
			if _, ok := p.Custom["_MAX_DISTANCE"]; ok {
				n++
			}
		}
	}
	return n
}
