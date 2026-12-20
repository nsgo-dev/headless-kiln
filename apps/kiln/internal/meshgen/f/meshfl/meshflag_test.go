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
		"meshflag",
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
		t.Fatalf("meshflag exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mflgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshflag" || doc.Output != outBanner ||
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

	// Plain text run with tapestry style and wind-colors disabled.
	outTapestry := filepath.Join(dir, "wall_tapestry.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshflag",
		"-style", "tapestry",
		"-wind-colors=false",
		"-o", outTapestry,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflag tapestry exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTapestry) || !strings.Contains(stdout.String(), "style=tapestry") || !strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFlagCLIEngineNSGo(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "war_banner.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshflag", "-style", "banner", "-engine", "nsgo", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshflag exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mflgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	scene := filepath.Join(dir, "war_banner.cloth.scene.yaml")
	if n := doc.NSGo; n == nil || n.Scene != scene || n.Model != "war_banner.glb" || len(n.Pins) != 1 || n.Pins[0] != "top" || n.Wind[2] <= 0 {
		t.Fatalf("nsgo report = %+v", doc.NSGo)
	}
	data, err := os.ReadFile(scene)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cloth3d:", "model: war_banner.glb", "modelNode: flag_pole", "- top"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("scene lacks %q:\n%s", want, data)
		}
	}
}

func TestMeshFlagCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshflag"},
		{"meshflag", "extra.glb", "-o", outPath},
		{"meshflag", "-style", "curtain", "-o", outPath},
		{"meshflag", "-height", "0", "-o", outPath},
		{"meshflag", "-flag-width", "-0.1", "-o", outPath},
		{"meshflag", "-flag-height", "-0.5", "-o", outPath},
		{"meshflag", "-wave", "-0.1", "-o", outPath},
		{"meshflag", "-wave", "1.5", "-o", outPath},
		{"meshflag", "-engine", "unity", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshflag", "-cloth-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad cloth-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
