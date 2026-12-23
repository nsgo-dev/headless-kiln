package meshsl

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

func TestMeshSleighCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHoliday := filepath.Join(dir, "holiday.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sleigh",
		"-preset", "holiday",
		"-length", "3.0",
		"-width", "1.4",
		"-height", "1.4",
		"-runner-curl", "1.1",
		"-cargo=true",
		"-lanterns=true",
		"-segments", "24",
		"-body-color", "#a0141c",
		"-trim-color", "#d8ad3c",
		"-runner-color", "#c9a23b",
		"-seat-color", "#6e1022",
		"-light-color", "#ffcf78",
		"-seed", "7",
		"-json",
		"-o", outHoliday,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sleigh holiday exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mslgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHoliday ||
		doc.Preset != "holiday" || doc.Segments != 24 || !doc.Cargo || !doc.Lanterns ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded sleigh at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outHoliday)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for dogsled without lanterns.
	outDogsled := filepath.Join(dir, "dogsled.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "sleigh",
		"-preset", "dogsled",
		"-lanterns=false",
		"-o", outDogsled,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sleigh dogsled exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDogsled) ||
		!strings.Contains(stdout.String(), "preset=dogsled") ||
		!strings.Contains(stdout.String(), "lanterns=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSleighCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sleigh"},
		{"gen", "mesh", "sleigh", "extra.glb", "-o", outPath},
		{"gen", "mesh", "sleigh", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "sleigh", "-length", "0.5", "-o", outPath},
		{"gen", "mesh", "sleigh", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "sleigh", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "sleigh", "-runner-curl", "-0.2", "-o", outPath},
		{"gen", "mesh", "sleigh", "-runner-curl", "2.0", "-o", outPath},
		{"gen", "mesh", "sleigh", "-segments", "6", "-o", outPath},
		{"gen", "mesh", "sleigh", "-segments", "60", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "sleigh", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
