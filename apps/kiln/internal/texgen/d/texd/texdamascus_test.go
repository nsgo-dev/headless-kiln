package texd

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexDamascusCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "damascus_primary.png")
	albedoPath := filepath.Join(dir, "damascus_albedo.png")
	normalPath := filepath.Join(dir, "damascus_normal.png")
	roughPath := filepath.Join(dir, "damascus_roughness.png")
	metalPath := filepath.Join(dir, "damascus_metallic.png")
	heightPath := filepath.Join(dir, "damascus_height.png")
	aoPath := filepath.Join(dir, "damascus_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "damascus",
		"-size", "96",
		"-style", "steel",
		"-mode", "albedo",
		"-layers", "12",
		"-warp", "0.85",
		"-etch", "0.7",
		"-hammer", "0.3",
		"-seed", "42",
		"-o", outPath,
		"-out-albedo", albedoPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-metallic", metalPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex damascus exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc txdmsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Style != "steel" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Layers != 12 ||
		doc.Warp != 0.85 || doc.Etch != 0.7 || doc.Hammer != 0.3 || doc.Seed != 42 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.AlbedoOutput != albedoPath ||
		doc.NormalOutput != normalPath || doc.RoughnessOutput != roughPath ||
		doc.MetallicOutput != metalPath || doc.HeightOutput != heightPath ||
		doc.AOOutput != aoPath {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 || doc.MeanMetallic < 0.75 ||
		doc.MeanAO <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0.02 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	for _, p := range []string{outPath, albedoPath, normalPath, roughPath, metalPath, heightPath, aoPath} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Grayscale PBR maps must have R==G==B.
	for _, p := range []string{roughPath, metalPath, heightPath, aoPath} {
		got := clikittest.ReadNRGBA(t, p)
		for i := 0; i < len(got.Pix); i += 4 {
			if got.Pix[i] != got.Pix[i+1] || got.Pix[i+1] != got.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, got.Pix[i], got.Pix[i+1], got.Pix[i+2])
			}
		}
	}

	// Tangent-space normal map must have positive Z (blue channel > 128).
	gotNormal := clikittest.ReadNRGBA(t, normalPath)
	for i := 0; i < len(gotNormal.Pix); i += 4 {
		if gotNormal.Pix[i+2] <= 128 {
			t.Fatalf("expected tangent-space normal B > 128, got %d at offset %d", gotNormal.Pix[i+2], i)
		}
	}

	// Text mode with non-square dimensions and metallic primary mode.
	metalOnly := filepath.Join(dir, "valyrian_metallic.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "damascus",
		"-width", "80",
		"-height", "48",
		"-style", "valyrian",
		"-mode", "metallic",
		"-o", metalOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex damascus text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), metalOnly) ||
		!strings.Contains(stdout.String(), "80x48") ||
		!strings.Contains(stdout.String(), "style=valyrian") ||
		!strings.Contains(stdout.String(), "mode=metallic") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotMeta := clikittest.ReadNRGBA(t, metalOnly)
	if gotMeta.Bounds().Dx() != 80 || gotMeta.Bounds().Dy() != 48 {
		t.Fatalf("expected 80x48 metallic image, got %v", gotMeta.Bounds())
	}
}

func TestTexDamascusStylesSeamlessAndDeterministic(t *testing.T) {
	dir := t.TempDir()

	runStyle := func(name, style string, seed int64) (string, txdmsResult) {
		t.Helper()
		p := filepath.Join(dir, name+".png")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "damascus",
			"-size", "128",
			"-style", style,
			"-seed", strings.TrimSpace(txdmsFormatInt64(seed)),
			"-o", p,
			"-json",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("style=%s exit %d, stderr=%s", style, code, stderr.String())
		}
		var doc txdmsResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal %s: %v", style, err)
		}
		return p, doc
	}

	steelPath, steelDoc := runStyle("steel_a", "steel", 7)
	steelPath2, _ := runStyle("steel_b", "steel", 7)
	steelDiffPath, _ := runStyle("steel_c", "steel", 99)
	mokumePath, mokumeDoc := runStyle("mokume", "mokume", 7)
	valyrianPath, valyrianDoc := runStyle("valyrian", "valyrian", 7)

	// Determinism check: identical inputs produce byte-identical PNG files.
	rawA, err := os.ReadFile(steelPath)
	if err != nil {
		t.Fatalf("read steel_a: %v", err)
	}
	rawB, err := os.ReadFile(steelPath2)
	if err != nil {
		t.Fatalf("read steel_b: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected deterministic byte-identical output for identical seed")
	}
	rawC, err := os.ReadFile(steelDiffPath)
	if err != nil {
		t.Fatalf("read steel_c: %v", err)
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different output for different seeds")
	}

	// Exact mathematical periodicity across tile boundaries (u=0 vs u=1, v=0 vs v=1).
	for _, style := range []string{txdmsStyleSteel, txdmsStyleMokume, txdmsStyleValyrian} {
		opts := txdmsOptions{
			Width:  128,
			Height: 128,
			Style:  style,
			Mode:   txdmsModeAlbedo,
			Layers: txdmsDefaultLayers,
			Warp:   txdmsDefaultWarp,
			Etch:   txdmsDefaultEtch,
			Hammer: txdmsDefaultHammer,
			Seed:   7,
		}
		for i := 0; i < 16; i++ {
			tCoord := float64(i) / 16.0
			sL := txdmsEvalPixel(0.0, tCoord, opts)
			sR := txdmsEvalPixel(1.0, tCoord, opts)
			sT := txdmsEvalPixel(tCoord, 0.0, opts)
			sB := txdmsEvalPixel(tCoord, 1.0, opts)
			if !txdmsSampleNear(sL, sR, 1e-12) {
				t.Fatalf("style=%s horizontal boundary discontinuity at v=%.3f: %+v vs %+v", style, tCoord, sL, sR)
			}
			if !txdmsSampleNear(sT, sB, 1e-12) {
				t.Fatalf("style=%s vertical boundary discontinuity at u=%.3f: %+v vs %+v", style, tCoord, sT, sB)
			}
		}
	}

	// Seamless edge continuity check: seam MAE should match interior pixel-to-pixel variation.
	for _, pair := range []struct {
		path string
		doc  txdmsResult
	}{
		{steelPath, steelDoc},
		{mokumePath, mokumeDoc},
		{valyrianPath, valyrianDoc},
	} {
		intH, intV := txdmsInteriorStepMAE(t, pair.path)
		if pair.doc.HorizSeamMAE > intH*1.5+0.01 || pair.doc.VertSeamMAE > intV*1.5+0.01 {
			t.Fatalf("style=%s seam MAE exceeds interior gradient: seam=(%.4f, %.4f) interior=(%.4f, %.4f)",
				pair.doc.Style, pair.doc.HorizSeamMAE, pair.doc.VertSeamMAE, intH, intV)
		}
	}

	// Verify distinct authentic style palettes.
	mokumeMean := txdmsMeanRGB(t, mokumePath)
	if mokumeMean[0] <= mokumeMean[2]+0.10 {
		t.Fatalf("expected mokume copper/brass palette to be warm (R > B + 0.10), got RGB=%v", mokumeMean)
	}
	if valyrianDoc.MeanLuminance >= steelDoc.MeanLuminance {
		t.Fatalf("expected valyrian (luma=%.4f) to be darker than steel (luma=%.4f)", valyrianDoc.MeanLuminance, steelDoc.MeanLuminance)
	}
	if valyrianDoc.ContrastStdDev < 0.08 {
		t.Fatalf("expected high-contrast valyrian ripples, got contrast=%.4f", valyrianDoc.ContrastStdDev)
	}
	_ = valyrianPath
}

func TestTexDamascusCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "damascus"},
		{"gen", "tex", "damascus", "extra-arg", "-o", outPath},
		{"gen", "tex", "damascus", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "damascus", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "damascus", "-size", "8", "-o", outPath},
		{"gen", "tex", "damascus", "-size", "8192", "-o", outPath},
		{"gen", "tex", "damascus", "-width", "8", "-o", outPath},
		{"gen", "tex", "damascus", "-height", "8192", "-o", outPath},
		{"gen", "tex", "damascus", "-layers", "1", "-o", outPath},
		{"gen", "tex", "damascus", "-layers", "64", "-o", outPath},
		{"gen", "tex", "damascus", "-warp", "-0.1", "-o", outPath},
		{"gen", "tex", "damascus", "-warp", "3.0", "-o", outPath},
		{"gen", "tex", "damascus", "-etch", "-0.1", "-o", outPath},
		{"gen", "tex", "damascus", "-etch", "1.5", "-o", outPath},
		{"gen", "tex", "damascus", "-hammer", "-0.1", "-o", outPath},
		{"gen", "tex", "damascus", "-hammer", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func txdmsFormatInt64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func txdmsMeanRGB(t *testing.T, path string) [3]float64 {
	t.Helper()
	img := clikittest.ReadNRGBA(t, path)
	var r, g, b float64
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i+0]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	return [3]float64{r / n, g / n, b / n}
}

func txdmsSampleNear(a, b txdmsSample, eps float64) bool {
	return math.Abs(a.albedo[0]-b.albedo[0]) <= eps &&
		math.Abs(a.albedo[1]-b.albedo[1]) <= eps &&
		math.Abs(a.albedo[2]-b.albedo[2]) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.metallic-b.metallic) <= eps &&
		math.Abs(a.crevice-b.crevice) <= eps
}

func txdmsInteriorStepMAE(t *testing.T, path string) (horiz, vert float64) {
	t.Helper()
	img := clikittest.ReadNRGBA(t, path)
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var hSum, vSum float64
	for y := 0; y < h; y++ {
		for x := 0; x < w-1; x++ {
			o0 := y*img.Stride + x*4
			o1 := o0 + 4
			hSum += math.Abs(float64(img.Pix[o0+0])-float64(img.Pix[o1+0])) +
				math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
				math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
		}
	}
	for y := 0; y < h-1; y++ {
		for x := 0; x < w; x++ {
			o0 := y*img.Stride + x*4
			o1 := (y+1)*img.Stride + x*4
			vSum += math.Abs(float64(img.Pix[o0+0])-float64(img.Pix[o1+0])) +
				math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
				math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
		}
	}
	horiz = hSum / (float64(h*(w-1)) * 3.0 * 255.0)
	vert = vSum / (float64((h-1)*w) * 3.0 * 255.0)
	return horiz, vert
}
