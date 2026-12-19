package cmdf

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

func TestFortressCLIFullAndJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "citadel.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"fortress", "-piece", "fortress", "-theme", "obsidian",
		"-size", "28", "-wall-height", "6.0", "-tower-height", "12.5",
		"-scale", "1.0", "-seed", "7", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc fortressResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "fortress" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected fortressResult: %+v", doc)
	}
	if doc.Stats == nil || doc.Stats.Piece != "fortress" || doc.Stats.Theme != "obsidian" || doc.Stats.Seed != 7 {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}
	if !doc.Stats.HasUVs || !doc.Stats.HasTangents {
		t.Fatalf("expected UVs and tangents: %+v", doc.Stats)
	}
	if doc.Stats.CourtyardBounds == nil || doc.Stats.RampartBounds == nil || doc.Stats.GateOpening == nil {
		t.Fatalf("expected courtyard, rampart, and gateOpening bounds: %+v", doc.Stats)
	}
	if doc.Stats.GateOpening.Width <= 0 || doc.Stats.GateOpening.Height <= 0 {
		t.Fatalf("invalid gateOpening dimensions: %+v", doc.Stats.GateOpening)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(data) < 12 || string(data[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(data))
	}
}

func TestFortressCLIAllPiecesAndThemes(t *testing.T) {
	dir := t.TempDir()
	themes := sceneperf.FortressThemes()
	for i, piece := range sceneperf.FortressPieces() {
		theme := themes[i%len(themes)]
		out := filepath.Join(dir, piece+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"fortress", "-piece", piece, "-theme", theme, "-seed", "3", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("fortress -piece %s -theme %s: exit=%d stderr=%s", piece, theme, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), piece) {
			t.Errorf("stdout missing piece %q: %q", piece, stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", piece, err)
		}
	}
}

func TestFortressCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"fortress"}},
		{"positional arg", []string{"fortress", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"fortress", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown piece", []string{"fortress", "-piece", "moat", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown theme", []string{"fortress", "-theme", "cyber", "-o", filepath.Join(dir, "a.glb")}},
		{"bad scale", []string{"fortress", "-scale", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative size", []string{"fortress", "-size", "-5", "-o", filepath.Join(dir, "a.glb")}},
		{"negative wall height", []string{"fortress", "-wall-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"negative tower height", []string{"fortress", "-tower-height", "-3", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json failure envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"fortress", "-piece", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "fortress" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
