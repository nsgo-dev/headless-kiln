package meshra

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestMeshRadarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	// Plain text run of the default military style with its default radius (1.5).
	outMilitary := filepath.Join(dir, "military_radar.glb")
	if code := Run([]string{
		"gen", "mesh", "radar",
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

	// Style default radius for naval (0.85).
	for _, tc := range []struct {
		style  string
		radius float64
	}{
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
		{"elevation out of range", []string{"gen", "mesh", "radar", "-elev", "90", "-o", out}},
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

func TestMeshRadarDishStylesMoved(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dish.glb")
	for style, preset := range map[string]string{"dish": "pedestal", "rooftop": "rooftop-plate", "observatory": "observatory-pier"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "radar", "-style", style, "-o", out}, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("-style %s: exit %d, want usage error", style, code)
		}
		if want := "kiln gen mesh satellitedish: run it with -preset " + preset; !strings.Contains(stderr.String(), want) {
			t.Fatalf("-style %s: stderr %q does not name %q", style, stderr.String(), want)
		}
	}
}
