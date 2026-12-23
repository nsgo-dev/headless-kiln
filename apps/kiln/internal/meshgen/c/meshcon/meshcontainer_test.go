package meshcon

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

func TestMeshContainerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "open_box.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "container",
		"-style", "open",
		"-ribs", "18",
		"-body-color", "#9e2a2b",
		"-trim-color", "#7a828a",
		"-seed", "7",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh container exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcntResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.Style != "open" || doc.DoorAngle != 110 || doc.Ribs != 18 || doc.Submeshes < 4 || doc.Triangles <= 100 {
		t.Fatalf("unexpected open container report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected Y grounding at 0, got BoundsMin=%v", doc.BoundsMin)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s) failed: %v", outPath, err)
	}
	if len(gdoc.Materials) < 4 {
		t.Fatalf("expected >= 4 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Plain text output (non-JSON) for scifi and tank styles.
	for _, style := range []string{"iso20", "iso40", "tank", "scifi"} {
		styleOut := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "container",
			"-style", style,
			"-o", styleOut,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh container %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style="+style) {
			t.Fatalf("unexpected plain output for %s: %q", style, stdout.String())
		}
	}

	// Explicit -door-angle 0 on open style must override the 110 deg default.
	closedOpenOut := filepath.Join(dir, "open_closed.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "container",
		"-style", "open",
		"-door-angle", "0",
		"-json",
		"-o", closedOpenOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh container open closed exit %d, stderr=%s", code, stderr.String())
	}
	var closedDoc mcntResult
	if err := json.Unmarshal(stdout.Bytes(), &closedDoc); err != nil {
		t.Fatalf("unmarshal closed json: %v", err)
	}
	if closedDoc.DoorAngle != 0 {
		t.Fatalf("expected explicit -door-angle 0 to stay 0, got %v", closedDoc.DoorAngle)
	}
}

func TestMeshContainerCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "container", "-style", "iso20"}},
		{"extra positional arg", []string{"gen", "mesh", "container", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "container", "-style", "crate", "-o", outPath}},
		{"negative length", []string{"gen", "mesh", "container", "-length", "-2", "-o", outPath}},
		{"door angle out of range", []string{"gen", "mesh", "container", "-door-angle", "180", "-o", outPath}},
		{"ribs out of range", []string{"gen", "mesh", "container", "-ribs", "1", "-o", outPath}},
		{"bad body color", []string{"gen", "mesh", "container", "-body-color", "notacolor", "-o", outPath}},
		{"bad trim color", []string{"gen", "mesh", "container", "-trim-color", "#1234", "-o", outPath}},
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
