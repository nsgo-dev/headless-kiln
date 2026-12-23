package meshra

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

func TestMeshRadarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDish := filepath.Join(dir, "dish_radar.glb")

	// JSON dish run with custom pose and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "radar",
		"-style", "dish",
		"-radius", "1.8",
		"-yaw", "45",
		"-elevation", "50",
		"-dish-color", "#e8ecf0",
		"-base-color", "#525860",
		"-accent-color", "#d94e28",
		"-json",
		"-o", outDish,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh radar dish exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrdrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outDish ||
		doc.Style != "dish" || math.Abs(doc.Radius-1.8) > 1e-6 ||
		math.Abs(doc.Yaw-45) > 1e-6 || math.Abs(doc.Elevation-50) > 1e-6 ||
		!doc.HasEmissive || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outDish)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material radar GLB, got %d materials", len(g.Materials))
	}

	// Plain text military run with style default radius (1.5).
	outMilitary := filepath.Join(dir, "military_radar.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "radar",
		"-style", "military",
		"-yaw", "-30",
		"-o", outMilitary,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh radar military exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMilitary) ||
		!strings.Contains(stdout.String(), "style=military") ||
		!strings.Contains(stdout.String(), "radius=1.50") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Style default radii for rooftop (0.45) and observatory (4.0).
	for _, tc := range []struct {
		style  string
		radius float64
	}{
		{"rooftop", 0.45},
		{"observatory", 4.0},
		{"naval", 0.85},
	} {
		out := filepath.Join(dir, tc.style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "radar",
			"-style", tc.style,
			"-json",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh radar %s exit %d, stderr=%s", tc.style, code, stderr.String())
		}
		var r mrdrResult
		if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
			t.Fatalf("unmarshal %s json: %v", tc.style, err)
		}
		if r.Style != tc.style || math.Abs(r.Radius-tc.radius) > 1e-6 || r.Triangles <= 0 {
			t.Fatalf("unexpected %s report: %+v", tc.style, r)
		}
	}
}

func TestMeshRadarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "radar"}},
		{"extra positional arg", []string{"gen", "mesh", "radar", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "radar", "-style", "subspace", "-o", out}},
		{"radius too small", []string{"gen", "mesh", "radar", "-radius", "0.05", "-o", out}},
		{"radius too large", []string{"gen", "mesh", "radar", "-radius", "99", "-o", out}},
		{"yaw out of range", []string{"gen", "mesh", "radar", "-yaw", "220", "-o", out}},
		{"elevation out of range", []string{"gen", "mesh", "radar", "-elevation", "90", "-o", out}},
		{"bad dish color", []string{"gen", "mesh", "radar", "-dish-color", "nothex", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
