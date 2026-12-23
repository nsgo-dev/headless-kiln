package meshtu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTurretCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// 1. JSON run for laser turret with custom height, yaw/pitch aiming, and colors.
	outLaser := filepath.Join(dir, "laser_turret.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "turret",
		"-style", "laser",
		"-height", "2.0",
		"-yaw", "45",
		"-pitch", "20",
		"-hull-color", "#d8e0e8",
		"-metal-color", "#26303c",
		"-glow-color", "#00f0ff",
		"-seed", "7",
		"-json",
		"-o", outLaser,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh turret laser exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLaser ||
		doc.Style != "laser" || doc.Height != 2.0 || doc.Yaw != 45 || doc.Pitch != 20 ||
		!doc.Glow || !doc.HasEmissive || doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) != 3 {
		t.Fatalf("unexpected laser doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %g", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outLaser)
	if err != nil {
		t.Fatalf("read laser glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load laser failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// 2. Plain text run for sentry turret with -glow=false.
	outSentry := filepath.Join(dir, "sentry_off.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "turret",
		"-style", "sentry",
		"-glow=false",
		"-yaw", "-30",
		"-pitch", "-10",
		"-o", outSentry,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh turret sentry exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSentry) ||
		!strings.Contains(stdout.String(), "style=sentry") ||
		!strings.Contains(stdout.String(), "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// 3. Remaining styles (gatling, missile, tesla) in JSON mode.
	for _, style := range []string{"gatling", "missile", "tesla"} {
		outStyle := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "turret",
			"-style", style,
			"-json",
			"-o", outStyle,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh turret %s exit %d, stderr=%s", style, code, stderr.String())
		}
		var sdoc mtrtResult
		if err := json.Unmarshal(stdout.Bytes(), &sdoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", style, err)
		}
		if !sdoc.OK || sdoc.Style != style || sdoc.Triangles == 0 || !sdoc.HasEmissive {
			t.Fatalf("unexpected %s doc: %+v", style, sdoc)
		}
	}
}

func TestMeshTurretCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "turret"},
		{"gen", "mesh", "turret", "extra.glb", "-o", outPath},
		{"gen", "mesh", "turret", "-style", "trebuchet", "-o", outPath},
		{"gen", "mesh", "turret", "-height", "0.1", "-o", outPath},
		{"gen", "mesh", "turret", "-height", "50", "-o", outPath},
		{"gen", "mesh", "turret", "-yaw", "190", "-o", outPath},
		{"gen", "mesh", "turret", "-pitch", "70", "-o", outPath},
		{"gen", "mesh", "turret", "-pitch", "-40", "-o", outPath},
		{"gen", "mesh", "turret", "-hull-color", "badhex", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("expected non-zero exit for %v, got ExitOK (stdout=%s)", args, stdout.String())
		}
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "turret", "-style", "invalid", "-json", "-o", outPath}, nil, &stdout, &stderr)
	if code == ExitOK {
		t.Fatalf("expected error for invalid style with -json")
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected valid JSON error envelope, got %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "gen" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
