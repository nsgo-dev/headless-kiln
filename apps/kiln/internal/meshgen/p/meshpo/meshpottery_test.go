package meshpo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMeshPotteryCLI(t *testing.T) {
	dir := t.TempDir()

	t.Run("default amphora json", func(t *testing.T) {
		outPath := filepath.Join(dir, "amphora.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "pottery", "-o", outPath, "-json"}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
		}
		var doc mpotResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" {
			t.Fatalf("unexpected result header: %+v", doc.Result)
		}
		if doc.Style != "amphora" || !doc.Handles || doc.Lid || doc.Segments != 24 {
			t.Errorf("unexpected report defaults: %+v", doc.MeshPotteryReport)
		}
		if doc.Vertices == 0 || doc.Triangles == 0 || doc.Materials < 2 {
			t.Errorf("unexpected mesh counts: %+v", doc.MeshPotteryReport)
		}
		if math.Abs(doc.BoundsMin[1]) > 1e-5 {
			t.Errorf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin[1])
		}
		if info, err := os.Stat(outPath); err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty GLB at %s: %v", outPath, err)
		}
	})

	t.Run("all styles via cli", func(t *testing.T) {
		for _, style := range []string{"amphora", "urn", "pot", "vase", "planter"} {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{"gen", "mesh", "pottery", "-style", style, "-o", outPath, "-json"}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d (stderr=%s)", style, code, stderr.String())
			}
			var doc mpotResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s unmarshal: %v", style, err)
			}
			if doc.Style != style || !doc.OK {
				t.Errorf("style %s unexpected doc: %+v", style, doc)
			}
			wantHandles := style == "amphora" || style == "urn"
			if doc.Handles != wantHandles {
				t.Errorf("style %s handles=%t, want %t", style, doc.Handles, wantHandles)
			}
		}
	})

	t.Run("custom urn with lid and text output", func(t *testing.T) {
		outPath := filepath.Join(dir, "urn_lid.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "pottery",
			"-style", "urn",
			"-height", "0.9",
			"-radius", "0.3",
			"-segments", "18",
			"-handles=false",
			"-lid",
			"-body-color", "#7C4D3A",
			"-trim-color", "#E2B857",
			"-seed", "7",
			"-o", outPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s)", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "style=urn") || !strings.Contains(out, "handles=false") || !strings.Contains(out, "lid=true") {
			t.Errorf("unexpected text output: %q", out)
		}
		if info, err := os.Stat(outPath); err != nil || info.Size() == 0 {
			t.Fatalf("expected GLB at %s: %v", outPath, err)
		}
	})
}

func TestMeshPotteryCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing -o", []string{"gen", "mesh", "pottery"}, ExitUsage},
		{"non-glb output", []string{"gen", "mesh", "pottery", "-o", filepath.Join(dir, "out.obj")}, ExitUsage},
		{"positional arg", []string{"gen", "mesh", "pottery", "-o", outPath, "extra"}, ExitUsage},
		{"bad style", []string{"gen", "mesh", "pottery", "-style", "mug", "-o", outPath}, ExitUsage},
		{"bad height", []string{"gen", "mesh", "pottery", "-height", "0", "-o", outPath}, ExitUsage},
		{"bad radius", []string{"gen", "mesh", "pottery", "-radius", "-0.1", "-o", outPath}, ExitUsage},
		{"bad segments", []string{"gen", "mesh", "pottery", "-segments", "3", "-o", outPath}, ExitUsage},
		{"bad body color", []string{"gen", "mesh", "pottery", "-body-color", "brown", "-o", outPath}, ExitUsage},
		{"bad trim color", []string{"gen", "mesh", "pottery", "-trim-color", "#ZZZZZZ", "-o", outPath}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit %d, want %d (stderr=%s)", code, tc.wantCode, stderr.String())
			}
		})
	}
}
