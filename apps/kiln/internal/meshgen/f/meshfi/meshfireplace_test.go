package meshfi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshFireplaceCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStone := filepath.Join(dir, "tavern_hearth.glb")

	// JSON run for stone hearth with custom dimensions, colors, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "fireplace",
		"-style", "stone",
		"-width", "2.0",
		"-height", "2.6",
		"-lit=true",
		"-chimney=true",
		"-stone-color", "#777068",
		"-trim-color", "#4F3320",
		"-fire-color", "#FF6611",
		"-seed", "7",
		"-json",
		"-o", outStone,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fireplace stone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfplResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStone ||
		doc.Style != "stone" || !doc.Lit || !doc.Chimney ||
		math.Abs(doc.Width-2.0) > 1e-6 || math.Abs(doc.Height-2.6) > 1e-6 ||
		doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) < 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outStone)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != len(doc.Materials) {
		t.Fatalf("expected %d glTF materials, got %d", len(doc.Materials), len(g.Materials))
	}

	// Plain-text run for unlit modern fireplace without chimney.
	outModern := filepath.Join(dir, "modern_unlit.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "fireplace",
		"-style", "modern",
		"-lit=false",
		"-chimney=false",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fireplace modern exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outModern) || !strings.Contains(stdout.String(), "style=modern") ||
		!strings.Contains(stdout.String(), "lit=false") || !strings.Contains(stdout.String(), "chimney=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Compact auto-scaled stove style when -width/-height are omitted.
	outStove := filepath.Join(dir, "cabin_stove.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "fireplace",
		"-style", "stove",
		"-json",
		"-o", outStove,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh fireplace stove exit %d, stderr=%s", code, stderr.String())
	}
	var stoveDoc mfplResult
	if err := json.Unmarshal(stdout.Bytes(), &stoveDoc); err != nil {
		t.Fatalf("unmarshal stove json: %v", err)
	}
	if !stoveDoc.OK || stoveDoc.Style != "stove" || stoveDoc.Width >= 1.2 {
		t.Fatalf("expected compact auto-scaled stove width, got: %+v", stoveDoc)
	}

	// Smoke-test victorian and forge styles through CLI.
	for _, st := range []string{"victorian", "forge"} {
		out := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{"gen", "mesh", "fireplace", "-style", st, "-o", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh fireplace %s exit %d, stderr=%s", st, code, stderr.String())
		}
	}
}

func TestMeshFireplaceCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing output", []string{"gen", "mesh", "fireplace"}, ExitUsage},
		{"extra positional", []string{"gen", "mesh", "fireplace", "-o", outPath, "extra"}, ExitUsage},
		{"invalid style", []string{"gen", "mesh", "fireplace", "-style", "bonfire", "-o", outPath}, ExitUsage},
		{"invalid width", []string{"gen", "mesh", "fireplace", "-width", "0", "-o", outPath}, ExitUsage},
		{"negative height", []string{"gen", "mesh", "fireplace", "-height", "-1.5", "-o", outPath}, ExitUsage},
		{"bad stone color", []string{"gen", "mesh", "fireplace", "-stone-color", "nope", "-o", outPath}, ExitFailed},
		{"bad trim color", []string{"gen", "mesh", "fireplace", "-trim-color", "#12", "-o", outPath}, ExitFailed},
		{"bad fire color", []string{"gen", "mesh", "fireplace", "-fire-color", "orange", "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("%s: got exit %d, want %d (stderr=%s)", tc.name, code, tc.want, stderr.String())
			}
		})
	}

	// -json error envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "fireplace", "-style", "invalid", "-json", "-o", outPath}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("json invalid style exit %d, want %d", code, ExitUsage)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal json error: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "gen" || errDoc.Error == "" {
		t.Fatalf("unexpected error doc: %+v", errDoc)
	}
}
