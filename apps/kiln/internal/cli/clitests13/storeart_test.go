package clitests13

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cursorset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediastoreart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// TestStoreartEndToEnd renders a cube's store art through kiln itself: every asset has its store's size, the manifest lists them with their fields, the library logo is transparent and the feature graphic has no alpha, no rule warns, a second run writes the same bytes, and the header capsule holds its look.
func TestStoreartEndToEnd(t *testing.T) {
	root := t.TempDir()
	cube := filepath.Join(root, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "block", clitest1.MakeCLISharpCube(1), nil)
	out := filepath.Join(root, "art")
	sheet := filepath.Join(root, "sheet.png")
	flags := []string{"-title", "Cube Quest", "-bg", "#203040,#406080", "-scale", "0.1"}
	args := append([]string{"storeart", cube, "-o", out, "-preview", sheet, "-json"}, flags...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clidraw.StoreartResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d %+v\n%s", strings.Join(args, " "), code, doc, stderr)
	}
	if doc.Device != "cpu" || doc.Background != "gradient" || doc.Preview != sheet || len(doc.Assets) != len(mediastoreart.Specs) || len(doc.Renders) != 3 || len(doc.Diagnostics) != 0 {
		t.Fatalf("report: %+v", doc)
	}
	data, err := os.ReadFile(doc.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var m mediastoreart.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != 1 || len(m.Assets) != len(doc.Assets) || len(m.Warnings) != 0 || m.Input != filepath.ToSlash(cube) {
		t.Fatalf("manifest: %s", data)
	}
	fields := map[string]string{}
	for i, e := range m.Assets {
		sp := mediastoreart.Specs[i]
		fields[e.Key] = e.Field
		if e.Key != sp.Key || e.Path != sp.File || e.Width != sp.W || e.Height != sp.H || e.PixelHash == "" {
			t.Errorf("entry %+v for %s", e, sp.Key)
		}
		img := decodePNG(t, filepath.Join(out, filepath.FromSlash(e.Path)))
		if img.Bounds() != image.Rect(0, 0, sp.W, sp.H) {
			t.Errorf("%s is %v, want %dx%d", e.Path, img.Bounds(), sp.W, sp.H)
		}
		safe := image.Rect(e.SafeArea[0], e.SafeArea[1], e.SafeArea[0]+e.SafeArea[2], e.SafeArea[1]+e.SafeArea[3])
		if e.LogoRect != nil && !image.Rect(e.LogoRect[0], e.LogoRect[1], e.LogoRect[0]+e.LogoRect[2], e.LogoRect[1]+e.LogoRect[3]).In(safe) {
			t.Errorf("%s: logo %v leaves the safe area %v", e.Key, *e.LogoRect, e.SafeArea)
		}
		if (e.LogoRect != nil) != !sp.Logo.Empty() {
			t.Errorf("%s: logo %v", e.Key, e.LogoRect)
		}
		_, _, _, a := img.At(0, 0).RGBA()
		if e.Transparent != (a == 0) {
			t.Errorf("%s: corner alpha %d", e.Key, a)
		}
	}
	if fields["steam.library_hero"] != "Library Hero" || fields["play.feature_graphic"] != "Feature graphic" || fields["itch.cover"] != "Cover image" {
		t.Errorf("fields %v", fields)
	}
	if colorType(t, filepath.Join(out, "play", "feature_graphic.png")) != 2 || colorType(t, filepath.Join(out, "steam", "library_logo.png")) != 6 {
		t.Error("the feature graphic must be 24-bit RGB and the library logo RGBA")
	}
	if b := decodePNG(t, sheet).Bounds(); b.Dx() != 1800 || b.Dy() < 600 {
		t.Errorf("sheet is %v", b)
	}

	header := decodePNG(t, filepath.Join(out, "steam", "header_capsule.png"))
	rgba := image.NewRGBA(header.Bounds())
	for y := range rgba.Rect.Dy() {
		for x := range rgba.Rect.Dx() {
			rgba.Set(x, y, header.At(x, y))
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "storeart-header.png"), mediatexdelight.Resize(rgba, 64, 30), clitest1.PixelTolerance)

	again := filepath.Join(root, "again")
	code, stdout, stderr = clitest1.RunCapture(t, append([]string{"storeart", cube, "-o", again}, flags...)...)
	if code != clicore.ExitOK {
		t.Fatalf("second run: exit %d\n%s", code, stderr)
	}
	if strings.TrimSpace(stdout) != filepath.Join(again, mediastoreart.ManifestFile) {
		t.Errorf("stdout %q", stdout)
	}
	for _, sp := range mediastoreart.Specs {
		first, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(sp.File)))
		if err != nil {
			t.Fatal(err)
		}
		second, err := os.ReadFile(filepath.Join(again, filepath.FromSlash(sp.File)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first, second) {
			t.Errorf("the same flags wrote a different %s", sp.File)
		}
	}
}

// TestStoreartWarnings renders without a logo: every asset that needs one warns, the run still succeeds, and the manifest records the warnings.
func TestStoreartWarnings(t *testing.T) {
	root := t.TempDir()
	cube := filepath.Join(root, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "block", clitest1.MakeCLISharpCube(1), nil)
	out := filepath.Join(root, "art")
	code, stdout, stderr := clitest1.RunCapture(t, "storeart", cube, "-o", out, "-stores", "steam", "-scale", "0.05", "-json")
	var doc clidraw.StoreartResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK || doc.Background != "scene" || len(doc.Assets) != 8 {
		t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
	}
	warned := map[string]bool{}
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeStoreArtRule && d.Severity == diag.Warning {
			warned[d.Field] = true
		}
	}
	for _, key := range []string{"steam.header_capsule", "steam.small_capsule", "steam.main_capsule", "steam.vertical_capsule", "steam.library_capsule", "steam.library_logo"} {
		if !warned[key] {
			t.Errorf("%s did not warn: %v", key, doc.Diagnostics)
		}
	}
	data, err := os.ReadFile(doc.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var m mediastoreart.Manifest
	if err := json.Unmarshal(data, &m); err != nil || len(m.Warnings) != len(warned) {
		t.Errorf("manifest warnings %v, %v", m.Warnings, err)
	}
}

// TestStoreartUsage refuses flags that cannot make store art.
func TestStoreartUsage(t *testing.T) {
	for _, extra := range [][]string{{"-bg", "none"}, {"-bg", "#12"}, {"-stores", "epic"}, {"-scale", "2"}, {"-logo", "a.png", "-title", "A"}, {"-pitch", "95"}, {"-stores", "steam-community", "-cards", "4"}, {"-cards", "16"}} {
		args := append([]string{"storeart", "missing.glb", "-json"}, extra...)
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", extra, code)
		}
	}
}

// TestStoreartSteamCommunity renders a cube's Steam Community items through kiln itself: every file has Steamworks' size and format, the manifest lists each with its view, the cards turn around the cube, emoticons and badges are transparent, nothing warns, a second run writes the same bytes, and the preview sheet shows them all.
func TestStoreartSteamCommunity(t *testing.T) {
	root := t.TempDir()
	cube := filepath.Join(root, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "block", clitest1.MakeCLISharpCube(1), nil)
	out := filepath.Join(root, "art")
	sheet := filepath.Join(root, "sheet.png")
	flags := []string{"-stores", "steam-community", "-cards", "6", "-title", "Cube Quest", "-bg", "#203040,#101820", "-scale", "0.05"}
	args := append([]string{"storeart", cube, "-o", out, "-preview", sheet, "-json"}, flags...)
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clidraw.StoreartResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d %+v\n%s", strings.Join(args, " "), code, doc, stderr)
	}
	specs, err := mediastoreart.CommunitySpecs(6)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Device != "cpu" || len(doc.Assets) != len(specs) || len(doc.Renders) != 12 || len(doc.Diagnostics) != 0 {
		t.Fatalf("report: %d assets, %d renders, device %s, %v", len(doc.Assets), len(doc.Renders), doc.Device, doc.Diagnostics)
	}
	data, err := os.ReadFile(doc.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var m mediastoreart.Manifest
	if err := json.Unmarshal(data, &m); err != nil || len(m.Assets) != len(specs) || len(m.Warnings) != 0 {
		t.Fatalf("manifest %v: %s", err, data)
	}
	cards := 0
	for i, e := range m.Assets {
		sp := specs[i]
		if e.Key != sp.Key || e.Path != sp.File || e.Width != sp.W || e.Height != sp.H || e.View != sp.View || e.PixelHash == "" || e.Bytes == 0 {
			t.Errorf("entry %+v for %s", e, sp.Key)
		}
		file, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(e.Path)))
		if err != nil {
			t.Fatal(err)
		}
		if len(file) != e.Bytes || (e.MaxBytes > 0 && len(file) > e.MaxBytes) {
			t.Errorf("%s is %d bytes, manifest %d, cap %d", e.Path, len(file), e.Bytes, e.MaxBytes)
		}
		var b image.Rectangle
		var corner uint32
		switch e.Format {
		case mediastoreart.FormatPNG:
			img := decodePNG(t, filepath.Join(out, filepath.FromSlash(e.Path)))
			b = img.Bounds()
			_, _, _, corner = img.At(0, 0).RGBA()
		case mediastoreart.FormatJPG:
			img, err := jpeg.Decode(bytes.NewReader(file))
			if err != nil {
				t.Fatalf("%s: %v", e.Path, err)
			}
			b, corner = img.Bounds(), 0xffff
		case mediastoreart.FormatICO:
			entries, err := cursorset.ParseICO(file)
			if err != nil || len(entries) != len(mediastoreart.ICOSizes) {
				t.Fatalf("%s: %d entries, %v", e.Path, len(entries), err)
			}
			b, corner = image.Rect(0, 0, entries[0].Width, entries[0].Height), uint32(entries[0].Image.NRGBAAt(0, 0).A)
		default:
			t.Fatalf("%s: format %q", e.Path, e.Format)
		}
		if b != image.Rect(0, 0, sp.W, sp.H) {
			t.Errorf("%s is %v, want %dx%d", e.Path, b, sp.W, sp.H)
		}
		if e.Transparent != (corner == 0) {
			t.Errorf("%s: corner alpha %d", e.Key, corner)
		}
		if strings.HasSuffix(e.Key, "_small") && strings.Contains(e.Key, ".card_") {
			cards++
		}
	}
	if cards != 6 || m.Assets[3].PixelHash == m.Assets[5].PixelHash {
		t.Errorf("%d cards; cards 1 and 2 hash %s and %s", cards, m.Assets[3].PixelHash, m.Assets[5].PixelHash)
	}
	if b := decodePNG(t, sheet).Bounds(); b.Dx() != 1800 || b.Dy() < 1200 {
		t.Errorf("sheet is %v", b)
	}

	again := filepath.Join(root, "again")
	if code, _, stderr := clitest1.RunCapture(t, append([]string{"storeart", cube, "-o", again}, flags...)...); code != clicore.ExitOK {
		t.Fatalf("second run: exit %d\n%s", code, stderr)
	}
	for _, sp := range specs {
		first, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(sp.File)))
		if err != nil {
			t.Fatal(err)
		}
		second, err := os.ReadFile(filepath.Join(again, filepath.FromSlash(sp.File)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first, second) {
			t.Errorf("the same flags wrote a different %s", sp.File)
		}
	}
}

func decodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return img
}

// colorType is a PNG file's IHDR colour type: 2 for RGB, 6 for RGBA.
func colorType(t *testing.T, path string) byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data[25]
}
