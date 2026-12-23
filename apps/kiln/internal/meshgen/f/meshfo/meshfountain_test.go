package meshfo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshFountainCLIAllStylesJSON(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authormeshglobe.MeshFountainStyleNames() {
		t.Run(style, func(t *testing.T) {
			out := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "fountain",
				"-style", style,
				"-radius", "1.8",
				"-height", "2.4",
				"-tiers", "3",
				"-segments", "20",
				"-stone-color", "#a0998e",
				"-water-color", "#2b88b8",
				"-accent-color", "#6e5a3a",
				"-seed", "11",
				"-o", out,
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh fountain(%s) exit=%d stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc struct {
				Version   int      `json:"version"`
				Command   string   `json:"command"`
				OK        bool     `json:"ok"`
				Style     string   `json:"style"`
				Radius    float64  `json:"radius"`
				Height    float64  `json:"height"`
				Tiers     int      `json:"tiers"`
				Segments  int      `json:"segments"`
				Water     bool     `json:"water"`
				File      string   `json:"file"`
				Bytes     int      `json:"bytes"`
				Vertices  int      `json:"vertices"`
				Triangles int      `json:"triangles"`
				Materials []string `json:"materials"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON (%s): %v\nraw=%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style {
				t.Errorf("unexpected JSON envelope: %+v", doc)
			}
			if !doc.Water || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 12 {
				t.Errorf("unexpected mesh stats: %+v", doc)
			}
			if !slices.Contains(doc.Materials, "fountain_water") {
				t.Errorf("expected fountain_water in materials, got %v", doc.Materials)
			}

			glb, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read GLB: %v", err)
			}
			if _, err := gltf.Load(glb, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
		})
	}
}

func TestMeshFountainCLINoWaterAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dry.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "fountain",
		"-style", "tiered",
		"-water=false",
		"-o", out,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%s", code, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatalf("expected human-readable summary on stdout")
	}

	var jsonOut, jsonErr bytes.Buffer
	outDryJSON := filepath.Join(dir, "dry2.glb")
	code = Run([]string{
		"gen", "mesh", "fountain",
		"-style", "modern",
		"-tiers", "4",
		"-water=false",
		"-o", outDryJSON,
		"-json",
	}, nil, &jsonOut, &jsonErr)
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%s", code, jsonErr.String())
	}
	var doc struct {
		OK        bool     `json:"ok"`
		Water     bool     `json:"water"`
		Tiers     int      `json:"tiers"`
		Materials []string `json:"materials"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !doc.OK || doc.Water || doc.Tiers != 4 {
		t.Fatalf("unexpected dry modern doc: %+v", doc)
	}
	if slices.Contains(doc.Materials, "fountain_water") {
		t.Fatalf("dry fountain should not contain fountain_water: %v", doc.Materials)
	}
}

func TestMeshFountainCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
	}{
		{name: "missing -o", args: []string{"gen", "mesh", "fountain"}},
		{name: "bad ext", args: []string{"gen", "mesh", "fountain", "-o", filepath.Join(dir, "out.obj")}},
		{name: "positional arg", args: []string{"gen", "mesh", "fountain", "-o", validOut, "extra"}},
		{name: "bad style", args: []string{"gen", "mesh", "fountain", "-o", validOut, "-style", "baroque"}},
		{name: "bad radius", args: []string{"gen", "mesh", "fountain", "-o", validOut, "-radius", "-2"}},
		{name: "bad height", args: []string{"gen", "mesh", "fountain", "-o", validOut, "-height", "0"}},
		{name: "bad tiers", args: []string{"gen", "mesh", "fountain", "-o", validOut, "-tiers", "9"}},
		{name: "bad segments", args: []string{"gen", "mesh", "fountain", "-o", validOut, "-segments", "2"}},
		{name: "bad color", args: []string{"gen", "mesh", "fountain", "-o", validOut, "-stone-color", "xyz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
