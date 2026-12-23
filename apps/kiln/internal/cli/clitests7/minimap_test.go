package clitests7

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

func TestMinimapCLIGLBAllStylesAndOutputs(t *testing.T) {
	dir := t.TempDir()
	// Build a deterministic terrain .glb with slopes and elevation variation.
	terrainGLB := filepath.Join(dir, "level.glb")
	if code, _, stderr := clitest1.RunCapture(t, "terrain", "-size", "20", "-height", "6", "-resolution", "24", "-seed", "7", "-o", terrainGLB); code != clicore.ExitOK {
		t.Fatalf("terrain generation failed (%d): %s", code, stderr)
	}

	styles := []string{"tactical", "topo", "radar", "height"}
	hashes := make(map[string]string, len(styles))

	for _, style := range styles {
		outPNG := filepath.Join(dir, "minimap-"+style+".png")
		maskPNG := filepath.Join(dir, "mask-"+style+".png")
		metaJSON := filepath.Join(dir, "meta-"+style+".json")

		var stdout, stderr bytes.Buffer
		args := []string{
			"minimap", terrainGLB,
			"-o", outPNG,
			"-walkable-mask", maskPNG,
			"-meta", metaJSON,
			"-size", "128",
			"-padding", "0.05",
			"-style", style,
			"-max-slope", "45",
			"-contour-interval", "0.75",
			"-json",
		}
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("minimap(%s) exit=%d stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
		}

		var doc clipose.MinimapResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal stdout(%s): %v\n%s", style, err, stdout.String())
		}
		if !doc.OK || doc.Command != "minimap" || doc.Style != style {
			t.Fatalf("unexpected envelope(%s): %+v", style, doc)
		}
		if doc.Size != 128 || doc.Triangles == 0 || doc.PixelHash == "" {
			t.Fatalf("unexpected metrics(%s): size=%d tris=%d hash=%q", style, doc.Size, doc.Triangles, doc.PixelHash)
		}
		hashes[style] = doc.PixelHash

		// Verify PNG dimensions.
		f, err := os.Open(outPNG)
		if err != nil {
			t.Fatalf("open %s: %v", outPNG, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", outPNG, err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("%s png size = %v, want 128x128", style, img.Bounds())
		}

		// Verify walkable mask PNG dimensions.
		mf, err := os.Open(maskPNG)
		if err != nil {
			t.Fatalf("open %s: %v", maskPNG, err)
		}
		mimg, err := png.Decode(mf)
		mf.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", maskPNG, err)
		}
		if mimg.Bounds().Dx() != 128 || mimg.Bounds().Dy() != 128 {
			t.Fatalf("%s mask png size = %v, want 128x128", style, mimg.Bounds())
		}

		// Verify metadata JSON matches stdout meta and supports round-trip projection.
		rawMeta, err := os.ReadFile(metaJSON)
		if err != nil {
			t.Fatalf("read %s: %v", metaJSON, err)
		}
		var meta mediatexdelight.MinimapMeta
		if err := json.Unmarshal(rawMeta, &meta); err != nil {
			t.Fatalf("unmarshal %s: %v", metaJSON, err)
		}
		if meta.ImageSize != 128 || meta.MetersPerPixel <= 0 {
			t.Fatalf("invalid meta(%s): %+v", style, meta)
		}
		if meta != doc.Meta {
			t.Fatalf("meta file != stdout meta for %s", style)
		}
		cx := 0.5 * (meta.WorldMin[0] + meta.WorldMax[0])
		cz := 0.5 * (meta.WorldMin[2] + meta.WorldMax[2])
		px, py := meta.ProjectWorldToPixel(cx, cz)
		if math.Abs(px-64) > 1e-6 || math.Abs(py-64) > 1e-6 {
			t.Fatalf("center world (%v,%v) projected to (%.4f,%.4f), want (64,64)", cx, cz, px, py)
		}
		rx, rz := meta.ProjectPixelToWorld(px, py)
		if math.Abs(rx-cx) > 1e-9 || math.Abs(rz-cz) > 1e-9 {
			t.Fatalf("inverse projection mismatch: got (%v,%v), want (%v,%v)", rx, rz, cx, cz)
		}
	}

	// Verify determinism by re-running tactical style.
	outDet := filepath.Join(dir, "minimap-tactical-2.png")
	var stdout2, stderr2 bytes.Buffer
	if code := cliassetgraph.Run([]string{"minimap", terrainGLB, "-o", outDet, "-size", "128", "-padding", "0.05", "-style", "tactical", "-json"}, nil, &stdout2, &stderr2); code != clicore.ExitOK {
		t.Fatalf("determinism rerun failed (%d): %s", code, stderr2.String())
	}
	var doc2 clipose.MinimapResult
	if err := json.Unmarshal(stdout2.Bytes(), &doc2); err != nil {
		t.Fatalf("unmarshal rerun: %v", err)
	}
	if doc2.PixelHash != hashes["tactical"] {
		t.Fatalf("non-deterministic hash: %s != %s", doc2.PixelHash, hashes["tactical"])
	}
}

func TestMinimapCLISceneYAML(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "arena.scene.yaml")
	yaml := strings.Join([]string{
		"version: 4",
		"name: arena",
		"layers:",
		"  - name: main",
		"    objects:",
		"      - id: floor",
		"        mesh: box",
		"        \"y\": -0.1",
		"        scaleX: 10",
		"        scaleY: 0.2",
		"        scaleZ: 10",
		"      - id: tower",
		"        mesh: box",
		"        \"x\": 2",
		"        \"y\": 1.5",
		"        \"z\": -2",
		"        scaleX: 2",
		"        scaleY: 3",
		"        scaleZ: 2",
		"",
	}, "\n")
	if err := os.WriteFile(scenePath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	outPNG := filepath.Join(dir, "arena.png")
	maskPNG := filepath.Join(dir, "arena-mask.png")
	metaJSON := filepath.Join(dir, "arena-meta.json")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"minimap", scenePath,
		"-o", outPNG,
		"-walkable-mask", maskPNG,
		"-meta", metaJSON,
		"-size", "100",
		"-padding", "0.0",
		"-style", "tactical",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("minimap scene.yaml exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.MinimapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !doc.OK || doc.Triangles == 0 {
		t.Fatalf("unexpected result: %+v", doc)
	}
	// Floor is 10x10m centered at (0,0) with padding=0 and size=100 -> 0.1 m/px.
	if math.Abs(doc.Meta.MetersPerPixel-0.1) > 1e-4 {
		t.Fatalf("MetersPerPixel = %.6f, want 0.1", doc.Meta.MetersPerPixel)
	}
	if doc.Meta.WalkablePercent < 90 {
		t.Fatalf("expected high walkable percent for box floor+tower, got %.2f", doc.Meta.WalkablePercent)
	}
}

func TestMinimapCLIUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"minimap"}},
		{"bad style", []string{"minimap", "a.glb", "-style", "watercolor"}},
		{"bad size", []string{"minimap", "a.glb", "-size", "8"}},
		{"bad padding", []string{"minimap", "a.glb", "-padding", "0.6"}},
		{"bad max-slope", []string{"minimap", "a.glb", "-max-slope", "90"}},
		{"bad contour-interval", []string{"minimap", "a.glb", "-contour-interval", "-1"}},
	}
	for _, tc := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, clicore.ExitUsage, stderr.String())
		}
	}
}
