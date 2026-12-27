package meshpi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshDockCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"pier", "jetty", "tdock", "pontoon", "quay"}

	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			outPath := filepath.Join(dir, st+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mdckCommand}, []string{
				"gen", "mesh", "pier",
				"-o", outPath,
				"-style", st,
				"-length", "7.5",
				"-width", "2.6",
				"-deck-height", "1.6",
				"-bollards=true",
				"-ropes=true",
				"-wood-color", "#9A7B56",
				"-piling-color", "#3E3024",
				"-accent-color", "#D1B584",
				"-seed", "19",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("clikit.Run([]*clikit.Command{mdckCommand}, %s) exit %d, stderr=%s stdout=%s", st, code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK         bool    `json:"ok"`
				Command    string  `json:"command"`
				Output     string  `json:"output"`
				Style      string  `json:"style"`
				Length     float64 `json:"length"`
				Width      float64 `json:"width"`
				DeckHeight float64 `json:"deckHeight"`
				Bollards   bool    `json:"bollards"`
				Ropes      bool    `json:"ropes"`
				Seed       int64   `json:"seed"`
				Materials  int     `json:"materials"`
				Vertices   int     `json:"vertices"`
				Triangles  int     `json:"triangles"`
				MinY       float64 `json:"minY"`
				MaxY       float64 `json:"maxY"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != st {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Materials < 2 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.MinY) > 1e-4 {
				t.Fatalf("MinY = %v, want grounded at 0", doc.MinY)
			}
			if doc.MaxY < 1.55 {
				t.Fatalf("MaxY = %v, want >= 1.55", doc.MaxY)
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

func TestMeshDockCLITextAndToggles(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bare_pier.glb")

	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{mdckCommand}, []string{
		"gen", "mesh", "pier",
		"-o", outPath,
		"-style", "pier",
		"-bollards=false",
		"-ropes=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("style=pier")) {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestMeshDockCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing -o", []string{"gen", "mesh", "pier"}, ExitUsage},
		{"extra positional arg", []string{"gen", "mesh", "pier", "-o", outPath, "extra.glb"}, ExitUsage},
		{"length too small", []string{"gen", "mesh", "pier", "-o", outPath, "-length", "0.2"}, ExitUsage},
		{"width too small", []string{"gen", "mesh", "pier", "-o", outPath, "-width", "0.1"}, ExitUsage},
		{"deck-height too small", []string{"gen", "mesh", "pier", "-o", outPath, "-deck-height", "0.1"}, ExitUsage},
		{"bad style", []string{"gen", "mesh", "pier", "-o", outPath, "-style", "unknown"}, ExitFailed},
		{"bad wood color", []string{"gen", "mesh", "pier", "-o", outPath, "-wood-color", "zzzz"}, ExitFailed},
		{"bad piling color", []string{"gen", "mesh", "pier", "-o", outPath, "-piling-color", "#12"}, ExitFailed},
		{"bad accent color", []string{"gen", "mesh", "pier", "-o", outPath, "-accent-color", "#XYZ123"}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mdckCommand}, tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("clikit.Run([]*clikit.Command{mdckCommand}, %v) exit %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}
