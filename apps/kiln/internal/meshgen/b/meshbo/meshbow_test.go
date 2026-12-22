package meshbo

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

func TestMeshBowCLIJSON(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "recurve_drawn.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "bow",
		"-o", outPath,
		"-style", "recurve",
		"-length", "1.55",
		"-draw", "0.75",
		"-arrow",
		"-limb-color", "#8B5A2B",
		"-grip-color", "#3B2314",
		"-string-color", "#F0E6D2",
		"-seed", "7",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK        bool       `json:"ok"`
		Command   string     `json:"command"`
		Output    string     `json:"output"`
		Style     string     `json:"style"`
		Length    float64    `json:"length"`
		Draw      float64    `json:"draw"`
		Arrow     bool       `json:"arrow"`
		Seed      int64      `json:"seed"`
		Vertices  int        `json:"vertices"`
		Triangles int        `json:"triangles"`
		Materials []string   `json:"materials"`
		BoundsMin [3]float64 `json:"boundsMin"`
		BoundsMax [3]float64 `json:"boundsMax"`
		NockPos   [3]float64 `json:"nockPos"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Output != outPath || doc.Style != "recurve" || !doc.Arrow || doc.Seed != 7 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if math.Abs(doc.Length-1.55) > 1e-6 || math.Abs(doc.Draw-0.75) > 1e-6 {
		t.Fatalf("Length/Draw = (%v, %v), want (1.55, 0.75)", doc.Length, doc.Draw)
	}
	if doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 7 {
		t.Fatalf("unexpected geometry stats: verts=%d tris=%d mats=%v", doc.Vertices, doc.Triangles, doc.Materials)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Materials) != 7 {
		t.Fatalf("decoded glb materials = %d, want 7", len(parsed.Materials))
	}
}

func TestMeshBowCLITextAndStyles(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		style   string
		wantLen string
	}{
		{"longbow", "1.45m"},
		{"compound", "1.45m"},
		{"crossbow", "0.85m"},
		{"scifi", "1.45m"},
	} {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{"gen", "mesh", "bow", "-o", outPath, "-style", tc.style}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run(%s) exit %d, stderr=%s", tc.style, code, stderr.String())
			}
			out := stdout.String()
			if !strings.Contains(out, tc.style+" bow") || !strings.Contains(out, tc.wantLen) {
				t.Fatalf("unexpected stdout for %s: %q", tc.style, out)
			}
			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			if _, err := gltf.Load(glbBytes, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
		})
	}
}

func TestMeshBowCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing -o", []string{"gen", "mesh", "bow"}, ExitUsage},
		{"extra positional", []string{"gen", "mesh", "bow", "-o", outPath, "extra"}, ExitUsage},
		{"negative length", []string{"gen", "mesh", "bow", "-o", outPath, "-length", "-1"}, ExitUsage},
		{"draw out of range", []string{"gen", "mesh", "bow", "-o", outPath, "-draw", "1.5"}, ExitUsage},
		{"unknown style", []string{"gen", "mesh", "bow", "-o", outPath, "-style", "sling"}, ExitFailed},
		{"bad color with json", []string{"gen", "mesh", "bow", "-o", outPath, "-limb-color", "nope", "-json"}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("Run(%v) exit %d, want %d; stdout=%s stderr=%s",
					tc.args, code, tc.wantCode, stdout.String(), stderr.String())
			}
			if strings.Contains(strings.Join(tc.args, " "), "-json") {
				var doc struct {
					OK      bool   `json:"ok"`
					Command string `json:"command"`
					Error   string `json:"error"`
				}
				if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
					t.Fatalf("invalid json error envelope: %v\nraw: %s", err, stdout.String())
				}
				if doc.OK || doc.Command != "gen" || doc.Error == "" {
					t.Fatalf("unexpected error envelope: %+v", doc)
				}
			}
		})
	}
}
