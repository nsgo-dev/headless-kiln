package meshar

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

func TestMeshArenaCLIAllStylesJSON(t *testing.T) {
	styles := []struct {
		name     string
		wantGlow bool
	}{
		{"colosseum", false},
		{"bossring", false},
		{"tournament", false},
		{"pit", false},
		{"scifi", true},
	}

	dir := t.TempDir()
	for _, st := range styles {
		t.Run(st.name, func(t *testing.T) {
			outPath := filepath.Join(dir, st.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "arena",
				"-o", outPath,
				"-style", st.name,
				"-radius", "12.0",
				"-tiers", "6",
				"-gates", "2",
				"-seed", "19",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK          bool    `json:"ok"`
				Command     string  `json:"command"`
				Output      string  `json:"output"`
				Style       string  `json:"style"`
				Radius      float64 `json:"radius"`
				Tiers       int     `json:"tiers"`
				Gates       int     `json:"gates"`
				Glow        bool    `json:"glow"`
				Seed        int64   `json:"seed"`
				FloorColor  string  `json:"floorColor"`
				WallColor   string  `json:"wallColor"`
				AccentColor string  `json:"accentColor"`
				Materials   int     `json:"materials"`
				Vertices    int     `json:"vertices"`
				Triangles   int     `json:"triangles"`
				MinY        float64 `json:"minY"`
				MaxY        float64 `json:"maxY"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != st.name || doc.Tiers != 6 || doc.Gates != 2 || doc.Glow != st.wantGlow {
				t.Fatalf("unexpected params: %+v", doc)
			}
			if doc.Materials != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected counts: %+v", doc)
			}
			if math.Abs(doc.MinY) > 1e-4 {
				t.Fatalf("MinY = %v, want 0", doc.MinY)
			}
			if doc.MaxY <= 2.0 {
				t.Fatalf("MaxY = %v, want > 2.0", doc.MaxY)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != 3 {
				t.Fatalf("decoded materials = %d, want 3", len(parsed.Materials))
			}
		})
	}
}

func TestMeshArenaCLITextAndOverrides(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "arena",
		"-o", outPath,
		"-style", "colosseum",
		"-radius", "14",
		"-tiers", "4",
		"-gates", "4",
		"-glow=true",
		"-floor-color", "#E0C8A0",
		"-wall-color", "#B8AC96",
		"-accent-color", "#FF6600",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "colosseum arena") || !strings.Contains(line, "4 tiers") || !strings.Contains(line, "glow=true") {
		t.Fatalf("unexpected text output: %q", line)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}

	// Explicit -glow=false on scifi disables glow.
	outSciFi := filepath.Join(dir, "scifi_noglow.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "mesh", "arena",
		"-o", outSciFi,
		"-style", "scifi",
		"-glow=false",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("scifi -glow=false exit %d, stderr=%s", code, stderr.String())
	}
	var doc struct {
		OK   bool `json:"ok"`
		Glow bool `json:"glow"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !doc.OK || doc.Glow {
		t.Fatalf("expected ok=true glow=false, got %+v", doc)
	}
}

func TestMeshArenaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "arena"},
		{"gen", "mesh", "arena", "-o", outPath, "extra"},
		{"gen", "mesh", "arena", "-o", outPath, "-radius", "0"},
		{"gen", "mesh", "arena", "-o", outPath, "-tiers", "1"},
		{"gen", "mesh", "arena", "-o", outPath, "-tiers", "12"},
		{"gen", "mesh", "arena", "-o", outPath, "-gates", "0"},
		{"gen", "mesh", "arena", "-o", outPath, "-gates", "5"},
		{"gen", "mesh", "arena", "-o", outPath, "-style", "unknown"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("expected non-zero exit for %v", args)
		}
	}
}
