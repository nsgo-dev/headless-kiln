package meshcab

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCabinCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"log", "aframe", "cottage", "adobe", "longhouse"}

	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			outPath := filepath.Join(dir, st+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cabin",
				"-o", outPath,
				"-style", st,
				"-width", "6.0",
				"-depth", "7.2",
				"-height", "4.8",
				"-chimney=true",
				"-lit=true",
				"-wall-color", "#9B6D48",
				"-roof-color", "#3E2F26",
				"-window-color", "#FFD27D",
				"-seed", "23",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run(%s) exit %d, stderr=%s stdout=%s", st, code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK        bool    `json:"ok"`
				Command   string  `json:"command"`
				Output    string  `json:"output"`
				Style     string  `json:"style"`
				Width     float64 `json:"width"`
				Depth     float64 `json:"depth"`
				Height    float64 `json:"height"`
				Chimney   bool    `json:"chimney"`
				Lit       bool    `json:"lit"`
				Seed      int64   `json:"seed"`
				Materials int     `json:"materials"`
				Vertices  int     `json:"vertices"`
				Triangles int     `json:"triangles"`
				MinY      float64 `json:"minY"`
				MaxY      float64 `json:"maxY"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != st {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Materials != 5 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.MinY) > 1e-4 {
				t.Fatalf("MinY = %v, want grounded at 0", doc.MinY)
			}
			if doc.MaxY < 4.75 {
				t.Fatalf("MaxY = %v, want >= 4.75", doc.MaxY)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != doc.Materials {
				t.Fatalf("unexpected decoded glb: meshes=%d mats=%d (want %d)", len(parsed.Meshes), len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshCabinCLITextAndToggles(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "unlit_cabin.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "cabin",
		"-o", outPath,
		"-style", "cottage",
		"-chimney=false",
		"-lit=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("cottage cabin")) {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestMeshCabinCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing -o", []string{"gen", "mesh", "cabin"}, ExitUsage},
		{"extra positional arg", []string{"gen", "mesh", "cabin", "-o", outPath, "extra.glb"}, ExitUsage},
		{"width too small", []string{"gen", "mesh", "cabin", "-o", outPath, "-width", "1.0"}, ExitUsage},
		{"depth too small", []string{"gen", "mesh", "cabin", "-o", outPath, "-depth", "1.0"}, ExitUsage},
		{"height too small", []string{"gen", "mesh", "cabin", "-o", outPath, "-height", "1.0"}, ExitUsage},
		{"bad style", []string{"gen", "mesh", "cabin", "-o", outPath, "-style", "igloo"}, ExitFailed},
		{"bad wall color", []string{"gen", "mesh", "cabin", "-o", outPath, "-wall-color", "zzzz"}, ExitFailed},
		{"bad roof color", []string{"gen", "mesh", "cabin", "-o", outPath, "-roof-color", "#12"}, ExitFailed},
		{"bad window color", []string{"gen", "mesh", "cabin", "-o", outPath, "-window-color", "#XYZ123"}, ExitFailed},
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
