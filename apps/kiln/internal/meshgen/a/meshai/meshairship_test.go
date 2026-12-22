package meshai

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshAirshipCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authormeshbathtub.AirshipStyleNames() {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "airship",
				"-style", style,
				"-seed", "7",
				"-hull-color", "#d8ccb4",
				"-gondola-color", "#623e26",
				"-trim-color", "#d09e3c",
				"-o", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("exit %d, stderr: %s, stdout: %s", code, stderr.String(), stdout.String())
			}

			var doc mashResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: ok=%v cmd=%q", doc.OK, doc.Command)
			}
			if string(doc.Style) != style {
				t.Fatalf("style = %q, want %q", doc.Style, style)
			}

			wantGlow := authormeshbathtub.DefaultAirshipGlowForStyle(authormeshbathtub.AirshipStyle(style))
			if doc.Glow != wantGlow {
				t.Fatalf("style %s default glow = %v, want %v", style, doc.Glow, wantGlow)
			}
			wantLen := authormeshbathtub.DefaultAirshipLengthForStyle(authormeshbathtub.AirshipStyle(style))
			if math.Abs(doc.Length-wantLen) > 1e-3 {
				t.Fatalf("style %s default length = %.6f, want %.6f", style, doc.Length, wantLen)
			}
			for axis := 0; axis < 3; axis++ {
				mid := 0.5 * (doc.Bounds.Min[axis] + doc.Bounds.Max[axis])
				if math.Abs(mid) > 1e-3 {
					t.Fatalf("axis %d not centered at 0: mid=%.6f", axis, mid)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output GLB: %v", err)
			}
			loaded, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", outPath, err)
			}
			if len(loaded.Meshes) == 0 {
				t.Fatalf("expected meshes in loaded GLB")
			}
		})
	}
}

func TestMeshAirshipCLITextAndExplicitOverrides(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "blimp_noglow.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "airship",
		"-style", "blimp",
		"-length", "18.5",
		"-glow=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "blimp") || !strings.Contains(line, "18.50m") || !strings.Contains(line, "glow=false") {
		t.Fatalf("unexpected text output: %q", line)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected GLB file at %s: %v", outPath, err)
	}
}

func TestMeshAirshipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	goodOut := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "airship"}},
		{"bad ext", []string{"gen", "mesh", "airship", "-o", filepath.Join(dir, "out.obj")}},
		{"extra positional", []string{"gen", "mesh", "airship", "extra.glb", "-o", goodOut}},
		{"bad style", []string{"gen", "mesh", "airship", "-style", "biplane", "-o", goodOut}},
		{"bad length", []string{"gen", "mesh", "airship", "-length", "-5", "-o", goodOut}},
		{"bad color", []string{"gen", "mesh", "airship", "-hull-color", "xyz", "-o", goodOut}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%q)", ExitUsage, code, stderr.String())
			}
		})
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "airship", "-style", "invalid", "-o", goodOut, "-json"}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage, got %d", code)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected JSON failure envelope: %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "gen" || env.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}
