package clitests5

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

func TestCLIRenderFast(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	// Validation errors for incompatible flags with -fast.
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-fast", "-renderer", "pathtrace", "-o", filepath.Join(dir, "bad1.png")); code != clicore.ExitUsage {
		t.Errorf("-fast + pathtrace: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-fast", "-format", "hdr", "-o", filepath.Join(dir, "bad2.hdr")); code != clicore.ExitUsage {
		t.Errorf("-fast + hdr: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-fast", "-shading", "ao", "-o", filepath.Join(dir, "bad3.png")); code != clicore.ExitUsage {
		t.Errorf("-fast + ao: exit %d, want ExitUsage", code)
	}

	// Fast render with -view, -shading matcap, -matcap pearl, -transparent, -json.
	out1 := filepath.Join(dir, "fast1.png")
	out2 := filepath.Join(dir, "fast2.png")
	code, stdout1, stderr := clitest1.RunCapture(t, "render", spinScene, "-fast", "-view", "iso", "-shading", "matcap", "-matcap", "pearl", "-transparent", "-size", "96x64", "-o", out1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render -fast run 1: exit %d, stderr=%s", code, stderr)
	}
	var doc1 climesh.RenderResult
	if err := json.Unmarshal([]byte(stdout1), &doc1); err != nil {
		t.Fatalf("parse json 1: %v\n%s", err, stdout1)
	}
	if !doc1.OK || !doc1.Fast || !doc1.Transparent || doc1.PixelSHA256 == "" {
		t.Fatalf("unexpected renderResult: %+v", doc1)
	}

	// Repeat run must produce bit-identical pixels.
	code, stdout2, stderr := clitest1.RunCapture(t, "render", spinScene, "-fast", "-view", "iso", "-shading", "matcap", "-matcap", "pearl", "-transparent", "-size", "96x64", "-o", out2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render -fast run 2: exit %d, stderr=%s", code, stderr)
	}
	var doc2 climesh.RenderResult
	if err := json.Unmarshal([]byte(stdout2), &doc2); err != nil {
		t.Fatalf("parse json 2: %v", err)
	}
	if doc1.PixelSHA256 != doc2.PixelSHA256 {
		t.Fatalf("render -fast not deterministic: %s != %s", doc1.PixelSHA256, doc2.PixelSHA256)
	}

	// Verify transparent corner pixel in PNG.
	f, err := os.Open(out1)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, a := img.At(0, 0).RGBA()
	if a != 0 {
		t.Errorf("corner alpha = %d, want 0", a)
	}

	// Test -shading silhouette and -orbit with -fast.
	outSil := filepath.Join(dir, "sil.png")
	code, stdoutSil, stderr := clitest1.RunCapture(t, "render", spinScene, "-fast", "-orbit", "35,20", "-shading", "silhouette", "-size", "64x64", "-o", outSil, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render -fast silhouette: exit %d, stderr=%s", code, stderr)
	}
	var docSil climesh.RenderResult
	if err := json.Unmarshal([]byte(stdoutSil), &docSil); err != nil {
		t.Fatalf("parse silhouette json: %v", err)
	}
	if !docSil.Fast || docSil.Shading != "silhouette" {
		t.Fatalf("unexpected silhouette doc: %+v", docSil)
	}
}

func TestCLIViewsFast(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	out1 := filepath.Join(dir, "views1.png")
	out2 := filepath.Join(dir, "views2.png")
	code, stdout1, stderr := clitest1.RunCapture(t, "views", spinScene, "-fast", "-shading", "matcap", "-matcap", "clay", "-size", "96x72", "-o", out1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("views -fast run 1: exit %d, stderr=%s", code, stderr)
	}
	var doc1 clitexpack.ViewsResult
	if err := json.Unmarshal([]byte(stdout1), &doc1); err != nil {
		t.Fatalf("parse views json 1: %v\n%s", err, stdout1)
	}
	if !doc1.OK || !doc1.Fast || len(doc1.Views) != 6 || doc1.PixelSHA256 == "" {
		t.Fatalf("unexpected viewsResult: %+v", doc1)
	}

	code, stdout2, stderr := clitest1.RunCapture(t, "views", spinScene, "-fast", "-shading", "matcap", "-matcap", "clay", "-size", "96x72", "-o", out2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("views -fast run 2: exit %d, stderr=%s", code, stderr)
	}
	var doc2 clitexpack.ViewsResult
	if err := json.Unmarshal([]byte(stdout2), &doc2); err != nil {
		t.Fatalf("parse views json 2: %v", err)
	}
	if doc1.PixelSHA256 != doc2.PixelSHA256 {
		t.Fatalf("views -fast not deterministic: %s != %s", doc1.PixelSHA256, doc2.PixelSHA256)
	}
}

func TestCLIModelingCommandsFastPreview(t *testing.T) {
	dir := t.TempDir()

	// 1. kiln sculpt -preview -fast
	sculptPath := filepath.Join(dir, "orb.sculpt.yaml")
	clitest2.WriteFile(t, sculptPath, `version: 1
name: orb
resolution: 16
primitives:
  - shape: sphere
    radius: 0.5
`)
	sculptOut := filepath.Join(dir, "orb.glb")
	sculptPrev := filepath.Join(dir, "orb.png")
	code, stdout, stderr := clitest1.RunCapture(t, "sculpt", sculptPath, "-o", sculptOut, "-preview", sculptPrev, "-size", "96x96", "-fast", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("sculpt -fast: exit %d, stderr=%s", code, stderr)
	}
	var sdoc clicore.SculptResult
	if err := json.Unmarshal([]byte(stdout), &sdoc); err != nil {
		t.Fatalf("sculpt json: %v", err)
	}
	if !sdoc.OK || !sdoc.Fast || sdoc.Preview != sculptPrev {
		t.Fatalf("unexpected sculptResult: %+v", sdoc)
	}
	if _, err := os.Stat(sculptPrev); err != nil {
		t.Fatalf("sculpt preview missing: %v", err)
	}

	// 2. kiln cad -preview -fast
	cadPath := filepath.Join(dir, "block.cad.yaml")
	clitest2.WriteFile(t, cadPath, `version: 1
name: block
units: m
parts:
  - name: body
    primitive: box
    size: [1, 1, 1]
`)
	cadOut := filepath.Join(dir, "block.glb")
	cadPrev := filepath.Join(dir, "block.png")
	code, stdout, stderr = clitest1.RunCapture(t, "cad", cadPath, "-o", cadOut, "-preview", cadPrev, "-size", "96x96", "-fast", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("cad -fast: exit %d, stderr=%s", code, stderr)
	}
	var cdoc clicore.CadResult
	if err := json.Unmarshal([]byte(stdout), &cdoc); err != nil {
		t.Fatalf("cad json: %v", err)
	}
	if !cdoc.OK || !cdoc.Fast || cdoc.Preview != cadPrev {
		t.Fatalf("unexpected cadResult: %+v", cdoc)
	}
	if _, err := os.Stat(cadPrev); err != nil {
		t.Fatalf("cad preview missing: %v", err)
	}

	// 3. kiln bakemaps -preview -fast
	bakeOut := filepath.Join(dir, "block-baked.glb")
	bakePrev := filepath.Join(dir, "block-baked.png")
	code, stdout, stderr = clitest1.RunCapture(t, "bakemaps", cadOut, "-size", "64", "-maps", "normal", "-ao-samples", "4", "-o", bakeOut, "-preview", bakePrev, "-fast", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("bakemaps -fast: exit %d, stderr=%s", code, stderr)
	}
	var bdoc clibakemaps.BakemapsResult
	if err := json.Unmarshal([]byte(stdout), &bdoc); err != nil {
		t.Fatalf("bakemaps json: %v", err)
	}
	if !bdoc.OK || !bdoc.Fast || bdoc.Preview != bakePrev {
		t.Fatalf("unexpected bakemapsResult: %+v", bdoc)
	}
	if _, err := os.Stat(bakePrev); err != nil {
		t.Fatalf("bakemaps preview missing: %v", err)
	}

	// 4. kiln assemble -preview -fast
	asmPath := filepath.Join(dir, "combo.assembly.yaml")
	clitest2.WriteFile(t, asmPath, `version: 1
name: combo
parts:
  - id: base
    cad: block.cad.yaml
`)
	asmOut := filepath.Join(dir, "combo.glb")
	asmPrev := filepath.Join(dir, "combo.png")
	code, stdout, stderr = clitest1.RunCapture(t, "assemble", asmPath, "-o", asmOut, "-preview", asmPrev, "-fast", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("assemble -fast: exit %d, stderr=%s", code, stderr)
	}
	var adoc cliassemble2.AssembleResult
	if err := json.Unmarshal([]byte(stdout), &adoc); err != nil {
		t.Fatalf("assemble json: %v", err)
	}
	if !adoc.OK || !adoc.Fast || adoc.Preview != asmPrev {
		t.Fatalf("unexpected assembleResult: %+v", adoc)
	}
	if _, err := os.Stat(asmPrev); err != nil {
		t.Fatalf("assemble preview missing: %v", err)
	}
}

func TestCLIAnime(t *testing.T) {
	scene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()
	var first []byte
	for _, name := range []string{"regular", "fast"} {
		out := filepath.Join(dir, name+".png")
		args := []string{"render", scene, "-shading", "anime", "-exposure", "-1", "-size", "96x64", "-o", out}
		if name == "fast" {
			args = append(args, "-fast")
		}
		if code, _, stderr := clitest1.RunCapture(t, args...); code != 0 {
			t.Fatalf("anime %s: %d %s", name, code, stderr)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if first != nil && !bytes.Equal(first, data) {
			t.Fatal("different anime output with -fast")
		}
		first = data
	}
	if code, _, _ := clitest1.RunCapture(t, "render", scene, "-shading", "anime", "-format", "hdr", "-o", filepath.Join(dir, "bad.hdr")); code != clicore.ExitUsage {
		t.Fatalf("anime HDR exit %d", code)
	}
}
