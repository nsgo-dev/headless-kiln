package meshsh

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshShipCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authormeshshrinkwrap.ShipStyleNames() {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"meshship",
				"-style", style,
				"-seed", "7",
				"-o", outPath,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("exit %d, stderr: %s, stdout: %s", code, stderr.String(), stdout.String())
			}

			var doc mshpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "meshship" {
				t.Fatalf("unexpected envelope: ok=%v cmd=%q", doc.OK, doc.Command)
			}
			parsedStyle, _ := authormeshshrinkwrap.ParseShipStyle(style)
			if doc.Style != parsedStyle {
				t.Fatalf("style = %q, want %q", doc.Style, parsedStyle)
			}
			wantLen := authormeshshrinkwrap.DefaultShipLength(parsedStyle)
			if math.Abs(doc.Length-wantLen) > 1e-3 {
				t.Fatalf("length = %.6f, want %.6f", doc.Length, wantLen)
			}
			if doc.Sails != authormeshshrinkwrap.DefaultShipSails(parsedStyle) {
				t.Fatalf("sails = %v, want %v", doc.Sails, authormeshshrinkwrap.DefaultShipSails(parsedStyle))
			}
			if doc.Glow != authormeshshrinkwrap.DefaultShipGlow(parsedStyle) {
				t.Fatalf("glow = %v, want %v", doc.Glow, authormeshshrinkwrap.DefaultShipGlow(parsedStyle))
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("expected grounded at Y=0, got minY=%.6f", doc.Bounds.Min[1])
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

func TestMeshShipCLITogglesAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "galleon_nosails_glow.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"meshship",
		"-style", "galleon",
		"-length", "22.5",
		"-sails=false",
		"-glow=true",
		"-hull-color", "#4e301a",
		"-sail-color", "#f0e5d0",
		"-trim-color", "#d4a644",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr: %s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "galleon") || !strings.Contains(line, "sails=false") || !strings.Contains(line, "glow=true") || !strings.Contains(line, "22.50m") {
		t.Fatalf("unexpected text output: %q", line)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected GLB file at %s: %v", outPath, err)
	}
}

func TestMeshShipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	goodOut := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"meshship"}},
		{"bad ext", []string{"meshship", "-o", filepath.Join(dir, "out.obj")}},
		{"extra positional", []string{"meshship", "extra.glb", "-o", goodOut}},
		{"bad style", []string{"meshship", "-style", "submersible", "-o", goodOut}},
		{"bad length", []string{"meshship", "-length", "-5", "-o", goodOut}},
		{"too large length", []string{"meshship", "-length", "999", "-o", goodOut}},
		{"bad hull color", []string{"meshship", "-hull-color", "xyz", "-o", goodOut}},
		{"bad sail color", []string{"meshship", "-sail-color", "#1234", "-o", goodOut}},
		{"bad trim color", []string{"meshship", "-trim-color", "#gggggg", "-o", goodOut}},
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
	code := Run([]string{"meshship", "-style", "invalid", "-o", goodOut, "-json"}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage, got %d", code)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected JSON failure envelope: %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "meshship" || env.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}
