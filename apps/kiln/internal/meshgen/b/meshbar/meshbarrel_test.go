package meshbar

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBarrelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outExplosive := filepath.Join(dir, "hazard_barrel.glb")

	// JSON run for explosive style with custom colors, hoops, segments, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "barrel",
		"-style", "explosive",
		"-height", "1.0",
		"-radius", "0.32",
		"-bulge", "0.05",
		"-hoops", "2",
		"-segments", "24",
		"-body-color", "#cc2211",
		"-hoop-color", "#222222",
		"-seed", "11",
		"-json",
		"-o", outExplosive,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh barrel explosive exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbrlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outExplosive ||
		doc.Style != "explosive" || doc.Hoops != 2 || doc.Segments != 24 ||
		doc.OpenTop || doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outExplosive)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Plain-text run for open-top wooden barrel.
	outWood := filepath.Join(dir, "open_barrel.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "barrel",
		"-style", "wooden",
		"-open-top",
		"-o", outWood,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh barrel wooden exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outWood) || !strings.Contains(stdout.String(), "style=wooden") || !strings.Contains(stdout.String(), "openTop=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Oil drum style default bulge is 0.0.
	outDrum := filepath.Join(dir, "oildrum.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "barrel",
		"-style", "oildrum",
		"-json",
		"-o", outDrum,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh barrel oildrum exit %d, stderr=%s", code, stderr.String())
	}
	var drumDoc mbrlResult
	if err := json.Unmarshal(stdout.Bytes(), &drumDoc); err != nil {
		t.Fatalf("unmarshal drum json: %v", err)
	}
	if !drumDoc.OK || drumDoc.Style != "oildrum" || drumDoc.Bulge != 0 {
		t.Fatalf("unexpected oildrum doc: %+v", drumDoc)
	}
}

func TestMeshBarrelCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing output", []string{"gen", "mesh", "barrel"}, ExitUsage},
		{"extra positional", []string{"gen", "mesh", "barrel", "-o", outPath, "extra"}, ExitUsage},
		{"invalid style", []string{"gen", "mesh", "barrel", "-style", "box", "-o", outPath}, ExitUsage},
		{"invalid height", []string{"gen", "mesh", "barrel", "-height", "0", "-o", outPath}, ExitUsage},
		{"invalid radius", []string{"gen", "mesh", "barrel", "-radius", "-0.5", "-o", outPath}, ExitUsage},
		{"bulge negative", []string{"gen", "mesh", "barrel", "-bulge", "-0.1", "-o", outPath}, ExitUsage},
		{"bulge too large", []string{"gen", "mesh", "barrel", "-bulge", "0.5", "-o", outPath}, ExitUsage},
		{"hoops too many", []string{"gen", "mesh", "barrel", "-hoops", "20", "-o", outPath}, ExitUsage},
		{"segments too few", []string{"gen", "mesh", "barrel", "-segments", "4", "-o", outPath}, ExitUsage},
		{"bad body color", []string{"gen", "mesh", "barrel", "-body-color", "nope", "-o", outPath}, ExitFailed},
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
	if code := Run([]string{"gen", "mesh", "barrel", "-style", "invalid", "-json", "-o", outPath}, nil, &stdout, &stderr); code != ExitUsage {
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
