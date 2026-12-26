package meshtr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTrainCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// Steam locomotive with default lit=true and -json output.
	steamOut := filepath.Join(dir, "steam.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "train",
		"-type", "steam",
		"-body-color", "#1a1d22",
		"-trim-color", "#d4a84f",
		"-wheel-color", "#30343a",
		"-json",
		"-o", steamOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh train steam exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrnTrainResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != steamOut {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.Style != "steam" || !doc.Lit || !doc.HasEmissive || doc.Submeshes != 5 || doc.Triangles == 0 {
		t.Fatalf("unexpected steam report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("steam train not grounded: BoundsMin=%v", doc.BoundsMin)
	}

	glbBytes, err := os.ReadFile(steamOut)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s) failed: %v", steamOut, err)
	}
	if len(gdoc.Materials) != 5 {
		t.Fatalf("expected 5 materials in steam GLB, got %d", len(gdoc.Materials))
	}

	// Bullet train with custom -length and -lit=false.
	bulletOut := filepath.Join(dir, "bullet.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "train",
		"-type", "bullet",
		"-length", "14.5",
		"-lit=false",
		"-json",
		"-o", bulletOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh train bullet exit %d, stderr=%s", code, stderr.String())
	}
	var bulletDoc mtrnTrainResult
	if err := json.Unmarshal(stdout.Bytes(), &bulletDoc); err != nil {
		t.Fatalf("unmarshal bullet json: %v", err)
	}
	if bulletDoc.Style != "bullet" || bulletDoc.Lit || bulletDoc.HasEmissive || math.Abs(bulletDoc.Length-14.5) > 1e-6 {
		t.Fatalf("unexpected bullet report: %+v", bulletDoc)
	}

	// Plain text output for the steel boxcar, metro and streetcar types.
	for _, style := range []string{"steel-boxcar", "metro", "streetcar"} {
		outPath := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "train",
			"-type", style,
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh train %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "type="+style) {
			t.Fatalf("unexpected plain output for %s: %q", style, stdout.String())
		}
	}
}

func TestMeshTrainCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "train", "-type", "steam"}},
		{"extra positional arg", []string{"gen", "mesh", "train", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "train", "-type", "maglev", "-o", outPath}},
		{"negative length", []string{"gen", "mesh", "train", "-length", "-4", "-o", outPath}},
		{"bad body color", []string{"gen", "mesh", "train", "-body-color", "red", "-o", outPath}},
		{"bad trim color", []string{"gen", "mesh", "train", "-trim-color", "#123", "-o", outPath}},
		{"bad wheel color", []string{"gen", "mesh", "train", "-wheel-color", "#gggggg", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
