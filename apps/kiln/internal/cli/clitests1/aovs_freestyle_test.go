package clitests1

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestPassesExtraFastAndPathtraceCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")

	// Validation errors for new flags.
	badCases := [][]string{
		{"render", spinScene, "-mist-falloff", "cubic", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-mist-start", "-1", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-mist-depth", "0", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-cavity-strength", "1.5", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-cavity", "-shading", "depth", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-freestyle-width", "2", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-freestyle-color", "#112233", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-onion-skin", "2", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-denoise-albedo", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-renderer", "pathtrace", "-denoise-albedo", "-o", filepath.Join(t.TempDir(), "a.png")},
	}
	for _, args := range badCases {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage (stderr=%s)", args, code, stderr)
		}
	}

	// 1. Multi-layer EXR with -passes all includes position, uv, material-id, and mist channels.
	exrOut := filepath.Join(t.TempDir(), "all.exr")
	code, stdout, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-format", "exr", "-passes", "all", "-o", exrOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exr -passes all: exit %d, stderr=%s", code, stderr)
	}
	var docEXR climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &docEXR)
	if len(docEXR.MaterialIDMap) == 0 {
		t.Error("expected non-empty materialIDMap for -passes all")
	}
	if len(docEXR.CryptomatteManifest) == 0 {
		t.Error("expected non-empty cryptomatteManifest for -passes all")
	}
	f, err := os.Open(exrOut)
	if err != nil {
		t.Fatalf("open exr: %v", err)
	}
	defer f.Close()
	_, _, chans, err := mediaexr.DecodeMultiLayerEXR(f)
	if err != nil {
		t.Fatalf("DecodeMultiLayerEXR: %v", err)
	}
	for _, ch := range []string{
		"position.X", "position.Y", "position.Z",
		"uv.U", "uv.V",
		"material-id.R", "material-id.G", "material-id.B",
		"mist.Y",
		"roughness.Y", "metallic.Y",
		"emission.R", "emission.G", "emission.B",
		"albedo.R", "albedo.G", "albedo.B",
		"diffuse.R", "diffuse.G", "diffuse.B",
		"specular.R", "specular.G", "specular.B",
		"velocity.X", "velocity.Y",
		"CryptoObject00.R", "CryptoObject00.G", "CryptoObject00.B", "CryptoObject00.A",
		"variance.Y",
	} {
		if _, ok := chans[ch]; !ok {
			t.Errorf("multi-layer EXR missing channel %q", ch)
		}
	}

	// 1b. Animated render with -passes motion (alias for velocity) produces non-zero screen-space motion vectors.
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")
	velEXR := filepath.Join(t.TempDir(), "vel.exr")
	code, stdoutVel, stderr := clitest1.RunCapture(t, "render", spinScene, "-anim", spinCut, "-fps", "16", "-frame", "2", "-size", "32x18", "-format", "exr", "-passes", "beauty,motion,roughness,diffuse,specular", "-o", velEXR, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exr -anim -passes motion: exit %d, stderr=%s", code, stderr)
	}
	var docVel climesh.RenderResult
	clitest1.DecodeOne(t, stdoutVel, &docVel)
	if docVel.Passes["velocity"] != velEXR {
		t.Errorf("motion alias should normalize to velocity pass, got %+v", docVel.Passes)
	}
	vf, err := os.Open(velEXR)
	if err != nil {
		t.Fatalf("open vel exr: %v", err)
	}
	defer vf.Close()
	_, _, vchans, err := mediaexr.DecodeMultiLayerEXR(vf)
	if err != nil {
		t.Fatalf("DecodeMultiLayerEXR vel: %v", err)
	}
	vx := vchans["velocity.X"]
	vy := vchans["velocity.Y"]
	if len(vx) == 0 || len(vy) == 0 {
		t.Fatalf("missing velocity.X/Y channels in animated EXR")
	}
	nonZeroVel := 0
	for i := range vx {
		if vx[i] != 0 || vy[i] != 0 {
			nonZeroVel++
		}
	}
	if nonZeroVel == 0 {
		t.Error("expected non-zero velocity vectors on animated spin scene")
	}

	// 2. -fast with -passes writes beauty + software AOV passes.
	fastDir := t.TempDir()
	fastOut := filepath.Join(fastDir, "fast.png")
	code, stdoutFast, stderr := clitest1.RunCapture(t, "render", spinScene, "-fast", "-size", "32x18", "-passes", "beauty,depth,normal,position,uv,material-id,mist", "-o", fastOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("fast -passes: exit %d, stderr=%s", code, stderr)
	}
	var docFast climesh.RenderResult
	clitest1.DecodeOne(t, stdoutFast, &docFast)
	for _, p := range []string{"beauty", "depth", "normal", "position", "uv", "material-id", "mist"} {
		if _, err := os.Stat(docFast.Passes[p]); err != nil {
			t.Errorf("fast pass %s missing: %v", p, err)
		}
	}

	// 3. -renderer pathtrace with -passes writes beauty + software AOV passes.
	ptDir := t.TempDir()
	ptOut := filepath.Join(ptDir, "pt.png")
	code, stdoutPT, stderr := clitest1.RunCapture(t, "render", spinScene, "-renderer", "pathtrace", "-spp", "2", "-bounces", "1", "-size", "24x16", "-passes", "beauty,position,material-id,mist", "-o", ptOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pathtrace -passes: exit %d, stderr=%s", code, stderr)
	}
	var docPT climesh.RenderResult
	clitest1.DecodeOne(t, stdoutPT, &docPT)
	for _, p := range []string{"beauty", "position", "material-id", "mist"} {
		if _, err := os.Stat(docPT.Passes[p]); err != nil {
			t.Errorf("pathtrace pass %s missing: %v", p, err)
		}
	}
}

func TestRenderCavityFreestyleOnionSkinCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")

	baseOut := filepath.Join(t.TempDir(), "base.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-o", baseOut); code != clicore.ExitOK {
		t.Fatalf("base render: exit %d, stderr=%s", code, stderr)
	}
	baseImg := clitest2.DecodePNGFile(t, baseOut)

	// Cavity shading on lit mode alters pixels and records cavity=true in JSON.
	cavOut := filepath.Join(t.TempDir(), "cav.png")
	code, stdoutCav, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-cavity", "-cavity-strength", "1.8", "-o", cavOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("cavity render: exit %d, stderr=%s", code, stderr)
	}
	var docCav climesh.RenderResult
	clitest1.DecodeOne(t, stdoutCav, &docCav)
	if !docCav.Cavity {
		t.Error("expected cavity=true in renderResult JSON")
	}
	cavImg := clitest2.DecodePNGFile(t, cavOut)
	if bytes.Equal(baseImg.Pix, cavImg.Pix) {
		t.Error("expected -cavity to visibly modulate geometry pixels")
	}

	// Freestyle line-art alters pixels and records freestyle=true in JSON.
	fsOut := filepath.Join(t.TempDir(), "fs.png")
	code, stdoutFS, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-freestyle", "-freestyle-color", "#ff1090", "-freestyle-width", "2.0", "-o", fsOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("freestyle render: exit %d, stderr=%s", code, stderr)
	}
	var docFS climesh.RenderResult
	clitest1.DecodeOne(t, stdoutFS, &docFS)
	if !docFS.Freestyle {
		t.Error("expected freestyle=true in renderResult JSON")
	}
	fsImg := clitest2.DecodePNGFile(t, fsOut)
	if bytes.Equal(baseImg.Pix, fsImg.Pix) {
		t.Error("expected -freestyle to draw contour ink lines")
	}

	// Onion skinning on render -anim.
	plainAnimOut := filepath.Join(t.TempDir(), "plain.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", spinScene, "-anim", spinCut, "-fps", "16", "-frame", "2", "-size", "32x18", "-o", plainAnimOut); code != clicore.ExitOK {
		t.Fatalf("plain anim render: exit %d, stderr=%s", code, stderr)
	}
	onionOut := filepath.Join(t.TempDir(), "onion.png")
	code, stdoutOnion, stderr := clitest1.RunCapture(t, "render", spinScene, "-anim", spinCut, "-fps", "16", "-frame", "2", "-onion-skin", "1", "-size", "32x18", "-o", onionOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("onion render: exit %d, stderr=%s", code, stderr)
	}
	var docOnion climesh.RenderResult
	clitest1.DecodeOne(t, stdoutOnion, &docOnion)
	if docOnion.OnionSkin != 1 {
		t.Errorf("onionSkin = %d, want 1", docOnion.OnionSkin)
	}
	if bytes.Equal(clitest2.DecodePNGFile(t, plainAnimOut).Pix, clitest2.DecodePNGFile(t, onionOut).Pix) {
		t.Error("expected -onion-skin 1 to composite neighbor ghosts onto frame 2")
	}

	// Onion skinning on frames -anim records onionSkin in manifest.json.
	fdir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-fps", "16", "-only", "2", "-onion-skin", "1", "-size", "32x18", "-sheet=false", "-o", fdir); code != clicore.ExitOK {
		t.Fatalf("frames -onion-skin: exit %d, stderr=%s", code, stderr)
	}
	mdata, err := os.ReadFile(filepath.Join(fdir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if man.OnionSkin != 1 {
		t.Errorf("manifest onionSkin = %d, want 1", man.OnionSkin)
	}
}
