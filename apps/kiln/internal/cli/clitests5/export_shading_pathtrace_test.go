package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestShadingModesCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")

	if code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-shading", "wireframe", "-o", filepath.Join(t.TempDir(), "a.png")); code != clicore.ExitUsage {
		t.Errorf("-shading wireframe: exit %d, want ExitUsage", code)
	}

	hashes := map[string]string{}
	for _, mode := range []string{"lit", "unlit", "depth", "normal", "id"} {
		out := filepath.Join(t.TempDir(), mode+".png")
		code, stdout, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-shading", mode, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("-shading %s: exit %d, stderr=%s", mode, code, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		wantField := mode
		if mode == "lit" {
			wantField = ""
		}
		if doc.Shading != wantField {
			t.Errorf("-shading %s: doc.Shading = %q, want %q", mode, doc.Shading, wantField)
		}
		hashes[mode] = doc.PixelSHA256
	}
	for _, mode := range []string{"unlit", "depth", "normal", "id"} {
		if hashes[mode] == hashes["lit"] {
			t.Errorf("-shading %s matched lit pixel hash", mode)
		}
	}

	// frames records shading in manifest.json.
	fdir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-fps", "4", "-size", "32x18", "-shading", "normal", "-o", fdir); code != clicore.ExitOK {
		t.Fatalf("frames -shading normal: exit %d, stderr=%s", code, stderr)
	}
	mdata, err := os.ReadFile(filepath.Join(fdir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if man.Shading != "normal" {
		t.Errorf("manifest.Shading = %q, want normal", man.Shading)
	}
}

func TestPathtraceCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")

	badCases := [][]string{
		{"render", spinScene, "-renderer", "ray", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-spp", "8", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-bounces", "2", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-seed", "3", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-renderer", "pathtrace", "-msaa", "4", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-renderer", "pathtrace", "-shading", "unlit", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-renderer", "pathtrace", "-transparent", "-format", "exr", "-o", filepath.Join(t.TempDir(), "a.exr")},
		{"render", spinScene, "-renderer", "pathtrace", "-format", "png16", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-renderer", "pathtrace", "-spp", "0", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-renderer", "pathtrace", "-bounces", "-1", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-renderer", "pathtrace", "-seed", "0", "-o", filepath.Join(t.TempDir(), "a.png")},
	}
	for _, args := range badCases {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage (stderr=%s)", args, code, stderr)
		}
	}

	out1 := filepath.Join(t.TempDir(), "pt1.png")
	out2 := filepath.Join(t.TempDir(), "pt2.png")
	code, st1, stderr := clitest1.RunCapture(t, "render", spinScene, "-renderer", "pathtrace", "-spp", "4", "-bounces", "1", "-seed", "7", "-size", "32x18", "-o", out1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pathtrace 1: exit %d, stderr=%s", code, stderr)
	}
	code, st2, stderr := clitest1.RunCapture(t, "render", spinScene, "-renderer", "pathtrace", "-spp", "4", "-bounces", "1", "-seed", "7", "-size", "32x18", "-o", out2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pathtrace 2: exit %d, stderr=%s", code, stderr)
	}
	var d1, d2 climesh.RenderResult
	clitest1.DecodeOne(t, st1, &d1)
	clitest1.DecodeOne(t, st2, &d2)
	if d1.Renderer != "pathtrace" || d1.SPP != 4 || d1.Bounces != 1 || d1.Seed != 7 {
		t.Errorf("pathtrace result = %+v", d1)
	}
	if d1.PixelSHA256 == "" || d1.PixelSHA256 != d2.PixelSHA256 {
		t.Errorf("pathtrace not deterministic: %s != %s", d1.PixelSHA256, d2.PixelSHA256)
	}

	// frames with pathtrace.
	fdir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-fps", "4", "-renderer", "pathtrace", "-spp", "2", "-bounces", "0", "-seed", "3", "-size", "32x18", "-o", fdir); code != clicore.ExitOK {
		t.Fatalf("frames pathtrace: exit %d, stderr=%s", code, stderr)
	}
	mdata, err := os.ReadFile(filepath.Join(fdir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if man.Renderer != "pathtrace" || man.SPP != 2 || man.Seed != 3 {
		t.Errorf("manifest pathtrace = %+v", man)
	}
}

func TestPathtraceTransparent(t *testing.T) {
	plain := filepath.Join(t.TempDir(), "plain.png")
	args := []string{"render", "testdata/spin.scene.yaml", "-renderer", "pathtrace", "-size", "48x32", "-spp", "16", "-o", plain}
	if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
		t.Fatal(stderr)
	}
	opaque := clitest1.ReadPNG(t, plain)
	var coverage []byte
	for _, denoise := range []string{"-denoise=false", "-denoise=true"} {
		out := filepath.Join(t.TempDir(), "alpha.png")
		cmd := append(args[:len(args)-1:len(args)-1], out, "-transparent", denoise)
		if code, _, stderr := clitest1.RunCapture(t, cmd...); code != clicore.ExitOK {
			t.Fatal(stderr)
		}
		img := clitest1.ReadPNG(t, out)
		var mask []byte
		var clear, edge, solid bool
		for i := 0; i < len(img.Pix); i += 4 {
			a := img.Pix[i+3]
			mask = append(mask, a)
			switch a {
			case 0:
				clear = true
			case 255:
				solid = true
				if coverage == nil && !bytes.Equal(img.Pix[i:i+4], opaque.Pix[i:i+4]) {
					t.Fatalf("solid color changed at %d", i/4)
				}
			default:
				edge = true
			}
		}
		if !clear || !edge || !solid {
			t.Fatalf("clear=%t edge=%t solid=%t", clear, edge, solid)
		}
		if coverage != nil && !bytes.Equal(coverage, mask) {
			t.Fatal("denoising changed coverage")
		}
		coverage = mask
	}
}

func TestExportGLBCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")

	// Usage validation.
	if code, _, _ := clitest1.RunCapture(t, "export"); code != clicore.ExitUsage {
		t.Errorf("export no args: exit %d, want ExitUsage", code)
	}
	if code, _, stderr := clitest1.RunCapture(t, "export", spinScene, "-fps", "24", "-o", filepath.Join(t.TempDir(), "a.glb")); code != clicore.ExitUsage || !strings.Contains(stderr, "-anim") {
		t.Errorf("export -fps without -anim: exit %d, stderr=%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "export", spinScene, "-o", filepath.Join(t.TempDir(), "a.gltf")); code != clicore.ExitUsage || !strings.Contains(stderr, ".glb") {
		t.Errorf("export non-.glb: exit %d, stderr=%s", code, stderr)
	}

	// Static GLB export + determinism.
	dir := t.TempDir()
	out1 := filepath.Join(dir, "static1.glb")
	out2 := filepath.Join(dir, "static2.glb")
	code, st1, stderr := clitest1.RunCapture(t, "export", spinScene, "-o", out1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export static 1: exit %d, stderr=%s", code, stderr)
	}
	code, _, stderr = clitest1.RunCapture(t, "export", spinScene, "-o", out2)
	if code != clicore.ExitOK {
		t.Fatalf("export static 2: exit %d, stderr=%s", code, stderr)
	}
	var ed1 clibakemaps.ExportResult
	clitest1.DecodeOne(t, st1, &ed1)
	if !ed1.OK || ed1.Command != "export" || ed1.Bytes == 0 || ed1.Animations != 0 {
		t.Fatalf("static export result = %+v", ed1)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b1, []byte("glTF")) {
		t.Fatalf("static GLB missing glTF magic")
	}
	if !bytes.Equal(b1, b2) {
		t.Error("static GLB export is not deterministic")
	}

	// Animated GLB export + round-trip parse with pkg/gltf.
	outAnim := filepath.Join(dir, "anim.glb")
	code, stAnim, stderr := clitest1.RunCapture(t, "export", spinScene, "-anim", spinCut, "-fps", "12", "-o", outAnim, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export anim: exit %d, stderr=%s", code, stderr)
	}
	var edA clibakemaps.ExportResult
	clitest1.DecodeOne(t, stAnim, &edA)
	if !edA.OK || edA.Animations != 1 || edA.FPS != 12 || edA.Bytes <= ed1.Bytes {
		t.Errorf("anim export result = %+v (static bytes=%d)", edA, ed1.Bytes)
	}
	doc, err := gltf.LoadModelFS(os.DirFS(dir), "anim.glb")
	if err != nil {
		t.Fatalf("gltf.LoadModelFS(anim.glb): %v", err)
	}
	if len(doc.Animations) != 1 {
		t.Errorf("parsed GLB animations = %d, want 1", len(doc.Animations))
	}
}

// TestPathtraceGlassBounces holds that a path-traced picture of glass has the bounces to see through it and out again, unless -bounces says how many, and one without glass the usual few.
func TestPathtraceGlassBounces(t *testing.T) {
	t.Chdir(t.TempDir())
	for name, colour := range map[string]string{"glass": "glass: {color: '#eef8f6'}", "clay": "clay: {color: '#aa7755'}"} {
		spec := "version: 1\nname: block\nmaterials:\n  " + colour + "\nparts:\n  - {name: block, material: " + name + ", primitive: box, size: [1, 1, 1]}\n"
		if err := os.WriteFile(name+".cad.yaml", []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		model string
		extra []string
		want  int
	}{{"glass", nil, 16}, {"glass", []string{"-bounces", "2"}, 2}, {"clay", nil, 3}} {
		args := append([]string{"render", tc.model + ".cad.yaml", "-renderer", "pathtrace", "-spp", "1", "-denoise=false", "-size", "16x16", "-o", tc.model + ".png", "-json"}, tc.extra...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		if doc.Bounces != tc.want {
			t.Errorf("%v: %d bounces, want %d", args, doc.Bounces, tc.want)
		}
	}
}
