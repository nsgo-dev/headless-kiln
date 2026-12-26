package texsk

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func TestTexSkyCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sunset.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "sky",
		"-width", "128",
		"-height", "64",
		"-style", "sunset",
		"-sun-elevation", "8",
		"-sun-azimuth", "200",
		"-clouds", "0.45",
		"-stars", "0.1",
		"-turbidity", "3.5",
		"-ground", "#241818",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex sky exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tskyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Preset != "sunset" ||
		doc.Width != 128 || doc.Height != 64 || doc.SunElevation != 8 || doc.SunAzimuth != 200 || doc.Clouds != 0.45 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.HorizontalSeamDiff == nil || *doc.HorizontalSeamDiff > 0.06 {
		t.Fatalf("expected low horizontalSeamDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with aurora preset.
	auroraOut := filepath.Join(dir, "aurora.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "sky",
		"-width", "64",
		"-height", "32",
		"-style", "aurora",
		"-o", auroraOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex sky text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), auroraOut) || !strings.Contains(stdout.String(), "preset=aurora") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAurora := clikittest.ReadNRGBA(t, auroraOut)
	if gotAurora.Bounds().Dx() != 64 || gotAurora.Bounds().Dy() != 32 {
		t.Fatalf("unexpected aurora size: %v", gotAurora.Bounds())
	}
}

func TestTexSkyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "sky"},
		{"gen", "tex", "sky", "extra-arg", "-o", outPath},
		{"gen", "tex", "sky", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "sky", "-width", "8", "-o", outPath},
		{"gen", "tex", "sky", "-width", "9000", "-o", outPath},
		{"gen", "tex", "sky", "-height", "8", "-o", outPath},
		{"gen", "tex", "sky", "-sun-elevation", "-95", "-o", outPath},
		{"gen", "tex", "sky", "-sun-elevation", "95", "-o", outPath},
		{"gen", "tex", "sky", "-sun-azimuth", "NaN", "-o", outPath},
		{"gen", "tex", "sky", "-clouds", "-0.1", "-o", outPath},
		{"gen", "tex", "sky", "-clouds", "1.5", "-o", outPath},
		{"gen", "tex", "sky", "-stars", "-0.5", "-o", outPath},
		{"gen", "tex", "sky", "-stars", "1.5", "-o", outPath},
		{"gen", "tex", "sky", "-turbidity", "0.5", "-o", outPath},
		{"gen", "tex", "sky", "-turbidity", "12", "-o", outPath},
		{"gen", "tex", "sky", "-style", "nebula", "-turbidity", "3", "-o", outPath},
		{"gen", "tex", "sky", "-style", "dusk", "-ground", "#102030", "-o", outPath},
		{"gen", "tex", "sky", "-face-size", "32", "-o", outPath},
		{"gen", "tex", "sky", "-o", dir},
		{"gen", "tex", "sky", "-layout", "ktx2", "-o", dir},
		{"gen", "tex", "sky", "-layout", "cubemap"},
		{"gen", "tex", "sky", "-layout", "cubemap", "-o", outPath},
		{"gen", "tex", "sky", "-layout", "cubemap", "-size", "64x32", "-o", dir},
		{"gen", "tex", "sky", "-layout", "both", "-face-size", "8", "-o", dir},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex ground color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "sky", "-ground", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid ground color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}

// skyGolden holds an image to a golden the generators drew before they were one. A star is a point, so rounding on another architecture may move a few pixels.
func skyGolden(t *testing.T, name string, got image.Image) {
	t.Helper()
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", name+".png"), got, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}

// TestTexSkyKeepsItsLooks holds the dome styles, whose goldens were drawn with -sun-azimuth 250 when gen tex sky counted it from the image's left edge, to the same pixels at 70, and gen tex skybox's styles to what it drew by default.
func TestTexSkyKeepsItsLooks(t *testing.T) {
	out := filepath.Join(t.TempDir(), "sky.png")
	run := func(name string, args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"gen", "tex", "sky", "-style", name, "-o", out}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s %v: exit %d, %s", name, args, code, stderr.String())
		}
		skyGolden(t, name, clikittest.ReadNRGBA(t, out))
	}
	for _, style := range []string{"day", "sunset", "night", "aurora", "overcast", "alien"} {
		run(style, "-sun-azimuth", "70", "-size", "64x32")
	}
	for _, style := range mediatrimsheet.SkyboxPresets() {
		run(style, "-width", "48", "-height", "24")
	}
}

// skyFaces runs gen tex sky with a folder layout and returns the faces and the JSON document.
func skyFaces(t *testing.T, dir string, args ...string) (map[mediatrimsheet.CubemapFace]*image.NRGBA, tskyResult) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(append([]string{"gen", "tex", "sky", "-json", "-o", dir}, args...), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("%v: exit %d, %s", args, code, stderr.String())
	}
	var doc tskyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	faces := map[mediatrimsheet.CubemapFace]*image.NRGBA{}
	for _, face := range mediatrimsheet.CubemapFaces() {
		faces[face] = clikittest.ReadNRGBA(t, doc.Files[string(face)])
	}
	return faces, doc
}

// TestTexSkyFolderLayouts holds -layout both to the faces and metadata gen tex skybox -format both wrote with these flags, and -layout cubemap to the faces alone.
func TestTexSkyFolderLayouts(t *testing.T) {
	dir := t.TempDir()
	args := []string{"-style", "alien-ring", "-face-size", "16", "-sun-azimuth", "110", "-sun-elevation", "22", "-clouds", "0.3", "-stars", "0.7", "-seed", "13"}
	faces, doc := skyFaces(t, filepath.Join(dir, "both"), append(args, "-layout", "both")...)
	strip := image.NewNRGBA(image.Rect(0, 0, 96, 16))
	for i, face := range mediatrimsheet.CubemapFaces() {
		draw.Draw(strip, image.Rect(16*i, 0, 16*i+16, 16), faces[face], image.Point{}, draw.Src)
	}
	skyGolden(t, "faces", strip)
	if doc.Layout != "both" || doc.FaceSize != 16 || doc.Width != 32 || doc.Height != 16 || doc.SunAzimuth != 110 || doc.Stars != 0.7 || doc.SeamContinuity == nil || doc.SeamContinuity.EdgesChecked != 12 {
		t.Errorf("unexpected document %+v", doc)
	}
	if b := clikittest.ReadNRGBA(t, doc.Files["equirect"]).Bounds(); b.Dx() != 32 || b.Dy() != 16 {
		t.Errorf("skybox.png is %v", b)
	}
	raw, err := os.ReadFile(doc.MetadataFile)
	if err != nil {
		t.Fatal(err)
	}
	var meta mediatrimsheet.SkyboxMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Preset != "alien-ring" || meta.Format != "both" || meta.FaceSize != 16 || meta.EquirectWidth != 32 || meta.SunElevation != 22 || meta.Clouds != 0.3 || meta.Seed != 13 || meta.Files["px"] != "px.png" || len(meta.Files) != 7 {
		t.Errorf("unexpected skybox.json %+v", meta)
	}

	_, doc = skyFaces(t, filepath.Join(dir, "cubemap"), append(args, "-layout", "cubemap")...)
	if len(doc.Files) != 6 || doc.Width != 0 || doc.MeanZenithLuma != nil || doc.MetadataFile != "" {
		t.Errorf("unexpected cubemap document %+v", doc)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "cubemap")); err != nil || len(entries) != 6 {
		t.Errorf("-layout cubemap wrote %v, %v", entries, err)
	}
}

// TestTexSkyFacesMatchImage holds the faces of a style of each engine to the equirectangular image in the same direction, and the sun to the middle of the +Z face at azimuth 90.
func TestTexSkyFacesMatchImage(t *testing.T) {
	const n = 64
	for _, style := range []string{"day", "hazy-day"} {
		faces, doc := skyFaces(t, t.TempDir(), "-layout", "both", "-style", style, "-face-size", "64", "-sun-azimuth", "90", "-sun-elevation", "0.5", "-clouds", "0")
		if d := doc.SunDirection; math.Abs(d[0]) > 1e-3 || d[2] < 0.99 {
			t.Errorf("%s: sun direction %v, want +Z", style, d)
		}
		img := clikittest.ReadNRGBA(t, doc.Files["equirect"])
		w, h := img.Rect.Dx(), img.Rect.Dy()
		off, count := 0.0, 0
		for face, pix := range faces {
			for y := 0; y < n; y += 3 {
				for x := 0; x < n; x += 3 {
					dx, dy, dz := mediatrimsheet.CubemapDirection(face, 2*(float64(x)+0.5)/n-1, 1-2*(float64(y)+0.5)/n)
					u := math.Atan2(dz, dx)/(2*math.Pi) + 0.5
					v := 0.5 - math.Asin(dy)/math.Pi
					a, b := pix.NRGBAAt(x, y), img.NRGBAAt(min(int(u*float64(w)), w-1), min(int(v*float64(h)), h-1))
					off += math.Abs(float64(a.R)-float64(b.R)) + math.Abs(float64(a.G)-float64(b.G)) + math.Abs(float64(a.B)-float64(b.B))
					count += 3
				}
			}
		}
		if mean := off / float64(count); mean > 4 {
			t.Errorf("%s: the faces differ from the image by %.1f on average", style, mean)
		}
		pz := faces[mediatrimsheet.CubemapPZ]
		lum := func(p image.Point) int { c := pz.NRGBAAt(p.X, p.Y); return int(c.R) + int(c.G) + int(c.B) }
		if mid, side := lum(image.Pt(n/2, n/2-2)), lum(image.Pt(2, n/2-2)); mid <= side {
			t.Errorf("%s: the +Z face is no brighter in the middle (%d) than at its side (%d)", style, mid, side)
		}
	}
}
