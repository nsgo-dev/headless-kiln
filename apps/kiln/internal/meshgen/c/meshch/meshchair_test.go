package meshch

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

func TestMeshChairCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// 1. JSON run for scifi command chair with custom dimensions and colors.
	outSciFi := filepath.Join(dir, "command_seat.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "chair",
		"-style", "scifi",
		"-width", "0.62",
		"-depth", "0.58",
		"-seat-height", "0.48",
		"-back-height", "1.15",
		"-frame-color", "#262c36",
		"-cushion-color", "#171c22",
		"-accent-color", "#00e5ff",
		"-seed", "7",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chair scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || !doc.Armrests || !doc.Cushion ||
		doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) != 3 {
		t.Fatalf("unexpected scifi doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %g", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outSciFi)
	if err != nil {
		t.Fatalf("read scifi glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load scifi failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// 2. Plain text run for tavern chair with armrests & cushion explicitly enabled.
	outTavern := filepath.Join(dir, "tavern_chair.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "chair",
		"-style", "tavern",
		"-armrests",
		"-cushion",
		"-o", outTavern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chair tavern exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTavern) ||
		!strings.Contains(stdout.String(), "style=tavern") ||
		!strings.Contains(stdout.String(), "armrests=true") ||
		!strings.Contains(stdout.String(), "cushion=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// 3. Override style default: royal throne with -armrests=false -cushion=false.
	outThrone := filepath.Join(dir, "bare_throne.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "chair",
		"-style", "throne",
		"-armrests=false",
		"-cushion=false",
		"-json",
		"-o", outThrone,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chair throne exit %d, stderr=%s", code, stderr.String())
	}
	var throneDoc mchrResult
	if err := json.Unmarshal(stdout.Bytes(), &throneDoc); err != nil {
		t.Fatalf("unmarshal throne json: %v", err)
	}
	if throneDoc.Armrests || throneDoc.Cushion {
		t.Fatalf("expected throne overrides false/false, got %+v", throneDoc)
	}

	// 4. Bar stool with tall seat height (exceeding default back-height 0.95 is valid for stool).
	outStool := filepath.Join(dir, "bar_stool.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "chair",
		"-style", "stool",
		"-seat-height", "0.78",
		"-seed", "2",
		"-json",
		"-o", outStool,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chair stool exit %d, stderr=%s", code, stderr.String())
	}
	var stoolDoc mchrResult
	if err := json.Unmarshal(stdout.Bytes(), &stoolDoc); err != nil {
		t.Fatalf("unmarshal stool json: %v", err)
	}
	if !stoolDoc.OK || stoolDoc.Style != "stool" || stoolDoc.Armrests || stoolDoc.Cushion {
		t.Fatalf("unexpected stool doc: %+v", stoolDoc)
	}
}

func TestMeshChairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "chair"},
		{"gen", "mesh", "chair", "extra.glb", "-o", outPath},
		{"gen", "mesh", "chair", "-style", "beanbag", "-o", outPath},
		{"gen", "mesh", "chair", "-width", "0", "-o", outPath},
		{"gen", "mesh", "chair", "-depth", "5", "-o", outPath},
		{"gen", "mesh", "chair", "-seat-height", "0.1", "-o", outPath},
		{"gen", "mesh", "chair", "-back-height", "0.4", "-seat-height", "0.46", "-style", "tavern", "-o", outPath},
		{"gen", "mesh", "chair", "-frame-color", "badhex", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("expected non-zero exit for %v, got ExitOK (stdout=%s)", args, stdout.String())
		}
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "chair", "-style", "invalid", "-json", "-o", outPath}, nil, &stdout, &stderr)
	if code == ExitOK {
		t.Fatalf("expected error for invalid style with -json")
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("expected valid JSON error envelope, got %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "gen" || env.Error == "" {
		t.Fatalf("unexpected JSON error envelope: %+v", env)
	}
}
