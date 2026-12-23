package meshsa

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSatelliteDishRadarPresets(t *testing.T) {
	dir := t.TempDir()
	outDish := filepath.Join(dir, "dish_radar.glb")

	// JSON pedestal run with custom pose and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "satellitedish",
		"-preset", "pedestal",
		"-diameter", "3.6",
		"-yaw", "45",
		"-elev", "50",
		"-dish-color", "#e8ecf0",
		"-base-color", "#525860",
		"-accent-color", "#d94e28",
		"-json",
		"-o", outDish,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh satellitedish pedestal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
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

	// Style default radii for rooftop-plate (0.45) and observatory-pier (4.0).
	for _, tc := range []struct {
		preset, style string
		radius        float64
	}{
		{"rooftop-plate", "rooftop", 0.45},
		{"observatory-pier", "observatory", 4.0},
	} {
		out := filepath.Join(dir, tc.preset+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "satellitedish",
			"-preset", tc.preset,
			"-json",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh satellitedish %s exit %d, stderr=%s", tc.preset, code, stderr.String())
		}
		var r mrdrResult
		if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
			t.Fatalf("unmarshal %s json: %v", tc.preset, err)
		}
		if r.Style != tc.style || math.Abs(r.Radius-tc.radius) > 1e-6 || math.Abs(r.Elevation-35) > 1e-6 || r.Triangles <= 0 {
			t.Fatalf("unexpected %s report: %+v", tc.preset, r)
		}
	}
}

func TestMeshSatelliteDishRadarUsageErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "err.glb")
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"diameter too small", []string{"gen", "mesh", "satellitedish", "-preset", "pedestal", "-diameter", "0.1", "-o", out}, ExitUsage},
		{"diameter too large", []string{"gen", "mesh", "satellitedish", "-preset", "pedestal", "-diameter", "198", "-o", out}, ExitUsage},
		{"yaw out of range", []string{"gen", "mesh", "satellitedish", "-preset", "pedestal", "-yaw", "220", "-o", out}, ExitUsage},
		{"elevation out of range", []string{"gen", "mesh", "satellitedish", "-preset", "pedestal", "-elev", "90", "-o", out}, ExitUsage},
		{"seed", []string{"gen", "mesh", "satellitedish", "-preset", "rooftop-plate", "-seed", "2", "-o", out}, ExitUsage},
		{"finish", []string{"gen", "mesh", "satellitedish", "-preset", "observatory-pier", "-finish", "white", "-o", out}, ExitUsage},
		{"ribs", []string{"gen", "mesh", "satellitedish", "-preset", "pedestal", "-ribs", "8", "-o", out}, ExitUsage},
		{"color on own preset", []string{"gen", "mesh", "satellitedish", "-preset", "telescope", "-dish-color", "#ffffff", "-o", out}, ExitUsage},
		{"diameter on own preset", []string{"gen", "mesh", "satellitedish", "-diameter", "3", "-o", out}, ExitUsage},
		{"radio flag on own preset", []string{"gen", "mesh", "satellitedish", "-preset", "radome", "-lit", "-o", out}, ExitUsage},
		{"radio flag on radar preset", []string{"gen", "mesh", "satellitedish", "-preset", "pedestal", "-height", "2", "-o", out}, ExitUsage},
		{"radar flag on radio preset", []string{"gen", "mesh", "satellitedish", "-preset", "tactical", "-base-color", "#000000", "-o", out}, ExitUsage},
		{"beacon on radio preset", []string{"gen", "mesh", "satellitedish", "-preset", "observatory", "-beacon=false", "-o", out}, ExitUsage},
		{"bad dish color", []string{"gen", "mesh", "satellitedish", "-preset", "pedestal", "-dish-color", "nothex", "-o", out}, ExitFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("%s: exit %d, want %d (stderr=%s)", tc.name, code, tc.want, stderr.String())
			}
		})
	}
}
