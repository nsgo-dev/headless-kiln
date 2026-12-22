package meshax

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshAxeCLIAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"battleaxe", "greataxe", "hatchet", "halberd", "scifi"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "axe",
				"-o", outPath,
				"-style", style,
				"-head-size", "1.15",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run(%s) exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK            bool       `json:"ok"`
				Command       string     `json:"command"`
				Output        string     `json:"output"`
				Style         string     `json:"style"`
				Length        float64    `json:"length"`
				HeadSize      float64    `json:"headSize"`
				EmissiveBlade bool       `json:"emissiveBlade"`
				Vertices      int        `json:"vertices"`
				Triangles     int        `json:"triangles"`
				Materials     []string   `json:"materials"`
				GripOrigin    [3]float64 `json:"gripOrigin"`
				Bounds        struct {
					Min [3]float64 `json:"min"`
					Max [3]float64 `json:"max"`
				} `json:"bounds"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("empty mesh: verts=%d tris=%d", doc.Vertices, doc.Triangles)
			}
			if len(doc.Materials) != 4 {
				t.Fatalf("materials = %v, want 4", doc.Materials)
			}
			if doc.Bounds.Min[1] >= 0 || doc.Bounds.Max[1] <= 0 {
				t.Fatalf("expected grip-centered Y bounds spanning 0, got [%v..%v]", doc.Bounds.Min[1], doc.Bounds.Max[1])
			}
			if doc.EmissiveBlade != (style == "scifi") {
				t.Fatalf("EmissiveBlade = %v, want %v", doc.EmissiveBlade, style == "scifi")
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			if _, err := gltf.Load(raw, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
		})
	}
}

func TestMeshAxeCLICustomColorsAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "plasma.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "axe",
		"-o", outPath,
		"-style", "scifi",
		"-length", "1.1",
		"-head-size", "1.25",
		"-blade-color", "#ff2266",
		"-haft-color", "#20242c",
		"-grip-color", "#14161a",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=scifi") {
		t.Fatalf("expected summary output to mention style=scifi, got %q", stdout.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output missing: %v", err)
	}
}

func TestMeshAxeCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{name: "missing -o", args: []string{"gen", "mesh", "axe"}, want: ExitUsage},
		{name: "extra positional", args: []string{"gen", "mesh", "axe", "-o", outPath, "extra"}, want: ExitUsage},
		{name: "negative length", args: []string{"gen", "mesh", "axe", "-o", outPath, "-length", "-0.5"}, want: ExitUsage},
		{name: "head-size out of range", args: []string{"gen", "mesh", "axe", "-o", outPath, "-head-size", "3.0"}, want: ExitUsage},
		{name: "unknown style", args: []string{"gen", "mesh", "axe", "-o", outPath, "-style", "katana"}, want: ExitFailed},
		{name: "bad hex color", args: []string{"gen", "mesh", "axe", "-o", outPath, "-blade-color", "nope"}, want: ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("Run(%v) exit %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}
