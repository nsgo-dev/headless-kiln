package meshk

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

func TestMeshKioskCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// Yatai with explicit dimensions, colors, JSON output, and GLB round-trip.
	yataiOut := filepath.Join(dir, "yatai.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "kiosk",
		"-style", "yatai",
		"-width", "2.6",
		"-depth", "1.6",
		"-height", "2.5",
		"-lit=true",
		"-stools=true",
		"-body-color", "#6e4427",
		"-awning-color", "#1d3354",
		"-glow-color", "#e83b28",
		"-json",
		"-o", yataiOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kiosk yatai exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var ydoc mkskResult
	if err := json.Unmarshal(stdout.Bytes(), &ydoc); err != nil {
		t.Fatalf("unmarshal yatai json: %v\n%s", err, stdout.String())
	}
	if !ydoc.OK || ydoc.Command != "gen" || ydoc.Output != yataiOut {
		t.Fatalf("unexpected yatai header: %+v", ydoc)
	}
	if ydoc.Style != "yatai" || !ydoc.Lit || !ydoc.Stools || !ydoc.HasEmissive {
		t.Fatalf("unexpected yatai flags: %+v", ydoc)
	}
	if math.Abs(ydoc.Width-2.6) > 1e-6 || math.Abs(ydoc.Depth-1.6) > 1e-6 || math.Abs(ydoc.Height-2.5) > 1e-6 {
		t.Fatalf("unexpected yatai dimensions: %+v", ydoc)
	}
	if math.Abs(ydoc.BoundsMin[1]) > 1e-4 || ydoc.Triangles < 100 {
		t.Fatalf("unexpected yatai geometry: %+v", ydoc)
	}

	glbBytes, err := os.ReadFile(yataiOut)
	if err != nil {
		t.Fatalf("read yatai GLB: %v", err)
	}
	gdoc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s) failed: %v", yataiOut, err)
	}
	if len(gdoc.Materials) != ydoc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", ydoc.Submeshes, len(gdoc.Materials))
	}

	// Default stools resolution per style: ticket defaults stools=false, cyberpunk defaults stools=true.
	ticketOut := filepath.Join(dir, "ticket.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "kiosk",
		"-style", "ticket",
		"-lit=false",
		"-json",
		"-o", ticketOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kiosk ticket exit %d, stderr=%s", code, stderr.String())
	}
	var tdoc mkskResult
	if err := json.Unmarshal(stdout.Bytes(), &tdoc); err != nil {
		t.Fatalf("unmarshal ticket json: %v", err)
	}
	if tdoc.Stools || tdoc.Lit || tdoc.HasEmissive {
		t.Fatalf("ticket unlit default mismatch: %+v", tdoc)
	}

	cyberOut := filepath.Join(dir, "cyberpunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "kiosk",
		"-style", "cyberpunk",
		"-glow-color", "#ff2a85",
		"-json",
		"-o", cyberOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kiosk cyberpunk exit %d, stderr=%s", code, stderr.String())
	}
	var cdoc mkskResult
	if err := json.Unmarshal(stdout.Bytes(), &cdoc); err != nil {
		t.Fatalf("unmarshal cyberpunk json: %v", err)
	}
	if !cdoc.Stools || !cdoc.Lit || !cdoc.HasEmissive {
		t.Fatalf("cyberpunk default mismatch: %+v", cdoc)
	}

	// Plain text output for newsstand and foodcart.
	for _, st := range []string{"newsstand", "foodcart"} {
		out := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "kiosk",
			"-style", st,
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh kiosk %s exit %d, stderr=%s", st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style="+st) {
			t.Fatalf("unexpected plain output for %s: %q", st, stdout.String())
		}
	}
}

func TestMeshKioskCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "kiosk", "-style", "yatai"}},
		{"extra positional arg", []string{"gen", "mesh", "kiosk", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "kiosk", "-style", "castle", "-o", outPath}},
		{"negative width", []string{"gen", "mesh", "kiosk", "-width", "-2", "-o", outPath}},
		{"negative depth", []string{"gen", "mesh", "kiosk", "-depth", "-1", "-o", outPath}},
		{"negative height", []string{"gen", "mesh", "kiosk", "-height", "-3", "-o", outPath}},
		{"bad body color", []string{"gen", "mesh", "kiosk", "-body-color", "brown", "-o", outPath}},
		{"bad awning color", []string{"gen", "mesh", "kiosk", "-awning-color", "#123", "-o", outPath}},
		{"bad glow color", []string{"gen", "mesh", "kiosk", "-glow-color", "neon", "-o", outPath}},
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
