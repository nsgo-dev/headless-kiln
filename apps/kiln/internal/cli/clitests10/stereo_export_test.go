package clitests10

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

func TestStereoCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")

	// Validation errors.
	badCases := [][]string{
		{"render", spinScene, "-stereo", "cross", "-size", "32x18", "-o", filepath.Join(t.TempDir(), "a.png")},
		{"render", spinScene, "-ipd", "0.07", "-size", "32x18", "-o", filepath.Join(t.TempDir(), "b.png")},
		{"render", spinScene, "-convergence", "3.0", "-size", "32x18", "-o", filepath.Join(t.TempDir(), "c.png")},
		{"render", spinScene, "-stereo", "sbs", "-ipd", "-0.1", "-size", "32x18", "-o", filepath.Join(t.TempDir(), "d.png")},
		{"render", spinScene, "-stereo", "sbs", "-panorama", "equirect", "-size", "32x16", "-o", filepath.Join(t.TempDir(), "e.png")},
		{"render", spinScene, "-stereo", "sbs", "-region", "0,0,16,16", "-size", "32x18", "-o", filepath.Join(t.TempDir(), "f.png")},
		{"render", spinScene, "-stereo", "sbs", "-format", "exr", "-size", "32x18", "-o", filepath.Join(t.TempDir(), "g.exr")},
	}
	for _, args := range badCases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: want exit %d, got %d", args, clicore.ExitUsage, code)
		}
	}

	// Render mono, sbs, tb, anaglyph, and toe-in convergence.
	dir := t.TempDir()
	outMono := filepath.Join(dir, "mono.png")
	outSBS := filepath.Join(dir, "sbs.png")
	outTB := filepath.Join(dir, "tb.png")
	outAnaglyph := filepath.Join(dir, "anaglyph.png")
	outConv := filepath.Join(dir, "sbs-conv.png")

	code, stMono, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-o", outMono, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mono: exit %d, stderr=%s", code, stderr)
	}
	code, stSBS, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-stereo", "sbs", "-ipd", "0.2", "-o", outSBS, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("sbs: exit %d, stderr=%s", code, stderr)
	}
	code, stTB, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-stereo", "tb", "-ipd", "0.2", "-o", outTB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("tb: exit %d, stderr=%s", code, stderr)
	}
	code, stAna, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-stereo", "anaglyph", "-ipd", "0.2", "-o", outAnaglyph, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("anaglyph: exit %d, stderr=%s", code, stderr)
	}
	code, stConv, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-stereo", "sbs", "-ipd", "0.2", "-convergence", "3.2", "-o", outConv, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convergence: exit %d, stderr=%s", code, stderr)
	}

	var dMono, dSBS, dTB, dAna, dConv climesh.RenderResult
	clitest1.DecodeOne(t, stMono, &dMono)
	clitest1.DecodeOne(t, stSBS, &dSBS)
	clitest1.DecodeOne(t, stTB, &dTB)
	clitest1.DecodeOne(t, stAna, &dAna)
	clitest1.DecodeOne(t, stConv, &dConv)

	if dSBS.Width != 64 || dSBS.Height != 18 || dSBS.Stereo != "sbs" {
		t.Errorf("sbs dims/stereo wrong: %+v", dSBS)
	}
	if dTB.Width != 32 || dTB.Height != 36 || dTB.Stereo != "tb" {
		t.Errorf("tb dims/stereo wrong: %+v", dTB)
	}
	if dAna.Width != 32 || dAna.Height != 18 || dAna.Stereo != "anaglyph" {
		t.Errorf("anaglyph dims/stereo wrong: %+v", dAna)
	}
	if dAna.PixelSHA256 == dMono.PixelSHA256 {
		t.Errorf("anaglyph identical to mono")
	}
	if dConv.PixelSHA256 == dSBS.PixelSHA256 {
		t.Errorf("toe-in convergence should differ from parallel stereo")
	}

	// Verify left and right halves of SBS differ (real parallax).
	sbsImg := clitest2.DecodePNGFile(t, outSBS)
	if sbsImg.Bounds().Dx() != 64 || sbsImg.Bounds().Dy() != 18 {
		t.Fatalf("decoded sbs size=%v, want 64x18", sbsImg.Bounds())
	}
	diffCount := 0
	for y := range 18 {
		for x := range 32 {
			if sbsImg.RGBAAt(x, y) != sbsImg.RGBAAt(x+32, y) {
				diffCount++
			}
		}
	}
	if diffCount == 0 {
		t.Errorf("left and right halves of SBS stereo are identical")
	}

	// Verify frames records stereo in manifest.json.
	framesDir := filepath.Join(dir, "frames-sbs")
	code, _, stderr = clitest1.RunCapture(t, "frames", spinScene, "-anim", filepath.Join("testdata", "spin.cutscene.yaml"),
		"-range", "1:2", "-size", "24x14", "-stereo", "sbs", "-o", framesDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("frames stereo: exit %d, stderr=%s", code, stderr)
	}
	manBytes, err := os.ReadFile(filepath.Join(framesDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(manBytes, &man); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if man.Stereo != "sbs" || man.Width != 48 || man.Height != 14 {
		t.Errorf("manifest stereo/size wrong: stereo=%q width=%d height=%d", man.Stereo, man.Width, man.Height)
	}
}

func TestExportOBJAndSTLCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinAnim := filepath.Join("testdata", "spin.cutscene.yaml")
	dir := t.TempDir()

	// Full scene OBJ.
	outOBJ := filepath.Join(dir, "full.obj")
	code, stOBJ, stderr := clitest1.RunCapture(t, "export", spinScene, "-o", outOBJ, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export obj: exit %d, stderr=%s", code, stderr)
	}
	var rOBJ clibakemaps.ExportResult
	clitest1.DecodeOne(t, stOBJ, &rOBJ)
	if rOBJ.Format != "obj" || rOBJ.Triangles == 0 || rOBJ.Bytes == 0 {
		t.Fatalf("unexpected obj result: %+v", rOBJ)
	}
	objTextBytes, err := os.ReadFile(outOBJ)
	if err != nil {
		t.Fatalf("read obj: %v", err)
	}
	objText := string(objTextBytes)
	for _, want := range []string{"o ground", "o crate", "\nv ", "\nvn ", "\nvt ", "\nf "} {
		if !strings.Contains(objText, want) {
			t.Errorf("obj missing %q", want)
		}
	}

	// Full scene STL (binary: 80-byte header + 4-byte count + 50 bytes/triangle).
	outSTL := filepath.Join(dir, "full.stl")
	code, stSTL, stderr := clitest1.RunCapture(t, "export", spinScene, "-o", outSTL, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export stl: exit %d, stderr=%s", code, stderr)
	}
	var rSTL clibakemaps.ExportResult
	clitest1.DecodeOne(t, stSTL, &rSTL)
	if rSTL.Format != "stl" || rSTL.Triangles != rOBJ.Triangles {
		t.Fatalf("stl result mismatch: %+v vs obj %+v", rSTL, rOBJ)
	}
	stlBytes, err := os.ReadFile(outSTL)
	if err != nil {
		t.Fatalf("read stl: %v", err)
	}
	wantLen := 84 + 50*rSTL.Triangles
	if len(stlBytes) != wantLen {
		t.Fatalf("stl byte len=%d, want %d", len(stlBytes), wantLen)
	}
	triCount := binary.LittleEndian.Uint32(stlBytes[80:84])
	if int(triCount) != rSTL.Triangles {
		t.Errorf("stl header triangle count=%d, want %d", triCount, rSTL.Triangles)
	}

	// Selection export (-only crate).
	outOnly := filepath.Join(dir, "crate.obj")
	code, stOnly, stderr := clitest1.RunCapture(t, "export", spinScene, "-only", "crate", "-o", outOnly, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export -only crate: exit %d, stderr=%s", code, stderr)
	}
	var rOnly clibakemaps.ExportResult
	clitest1.DecodeOne(t, stOnly, &rOnly)
	if rOnly.Triangles >= rOBJ.Triangles || rOnly.Triangles == 0 {
		t.Errorf("expected fewer triangles for -only crate (%d vs %d)", rOnly.Triangles, rOBJ.Triangles)
	}
	onlyBytes, err := os.ReadFile(outOnly)
	if err != nil {
		t.Fatalf("read only obj: %v", err)
	}
	if strings.Contains(string(onlyBytes), "o ground") || !strings.Contains(string(onlyBytes), "o crate") {
		t.Errorf("-only crate obj content wrong:\n%s", string(onlyBytes))
	}

	// Posed export at animated frame differs from rest pose.
	outPosed := filepath.Join(dir, "crate-posed.stl")
	outRest := filepath.Join(dir, "crate-rest.stl")
	code, _, stderr = clitest1.RunCapture(t, "export", spinScene, "-anim", spinAnim, "-frame", "1", "-only", "crate", "-o", outRest, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export rest: exit %d, stderr=%s", code, stderr)
	}
	code, _, stderr = clitest1.RunCapture(t, "export", spinScene, "-anim", spinAnim, "-frame", "5", "-only", "crate", "-o", outPosed, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export posed: exit %d, stderr=%s", code, stderr)
	}
	restSTL, _ := os.ReadFile(outRest)
	posedSTL, _ := os.ReadFile(outPosed)
	if bytes.Equal(restSTL, posedSTL) {
		t.Errorf("posed STL at frame 10 identical to rest pose at frame 0")
	}

	// Unknown -only ID fails with ExitUsage.
	code, _, _ = clitest1.RunCapture(t, "export", spinScene, "-only", "does-not-exist", "-o", filepath.Join(dir, "bad.obj"))
	if code != clicore.ExitUsage {
		t.Errorf("unknown -only: want exit %d, got %d", clicore.ExitUsage, code)
	}
}
