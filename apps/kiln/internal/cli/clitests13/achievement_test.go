package clitests13

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaachieve"
)

// achievementFixture writes a sword, a 2D badge and a manifest of four achievements, two of them hidden, and returns the manifest's path.
func achievementFixture(t *testing.T, dir string) string {
	t.Helper()
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "weapon", "-type", "sword", "-o", filepath.Join(dir, "sword.glb")); code != clicore.ExitOK {
		t.Fatalf("weapon sword failed (%d): %s", code, stderr)
	}
	badge := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			if math.Hypot(float64(x)-19.5, float64(y)-19.5) < 16 {
				badge.SetNRGBA(x, y, color.NRGBA{R: 250, G: 200, B: 20, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, badge); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "badge.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "game.achievements.yaml")
	src := `achievements:
  - {id: FIRST_BLOOD, name: First Blood, model: sword.glb, rarity: epic}
  - {id: GOLD_BADGE, name: Gold Badge, image: badge.png, frame: circle, bg: "#203048"}
  - {id: SECRET_ENDING, name: Secret Ending, hidden: true}
  - {id: SECRET_BLADE, name: Secret Blade, model: sword.glb, hidden: true}
`
	if err := os.WriteFile(manifest, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func decodeIcon(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	out := image.NewRGBA(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out
}

// iconTone is the largest saturation of an opaque, measurably bright pixel and the mean luma.
func iconTone(img *image.RGBA) (maxSat, meanLuma float64) {
	n := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i+3] < 250 {
			continue
		}
		r, g, b := float64(img.Pix[i])/255, float64(img.Pix[i+1])/255, float64(img.Pix[i+2])/255
		v := math.Max(r, math.Max(g, b))
		if v >= 32.0/255 {
			maxSat = math.Max(maxSat, (v-math.Min(r, math.Min(g, b)))/v)
		}
		meanLuma += 0.2126*r + 0.7152*g + 0.0722*b
		n++
	}
	return maxSat, meanLuma / float64(max(n, 1))
}

func runAchievements(t *testing.T, args ...string) clicore.AchievementResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"icon", "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("icon %v failed (%d): %s\n%s", args, code, stderr, stdout)
	}
	var doc clicore.AchievementResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	return doc
}

func TestIconAchievementSteamEndToEnd(t *testing.T) {
	dir := t.TempDir()
	manifest := achievementFixture(t, dir)
	out := filepath.Join(dir, "steam")
	sheet := filepath.Join(dir, "sheet.png")
	doc := runAchievements(t, "-achievement", manifest, "-out-dir", out, "-sheet", sheet, "-lock-glyph")

	if !doc.OK || doc.Command != "icon" || doc.Device != "cpu" || doc.Platform != "steam" || doc.Format != "png" || doc.Locked != "gray" || !slices.Equal(doc.Sizes, []string{"256x256"}) {
		t.Fatalf("unexpected document: %+v", doc)
	}
	wantFiles := map[string][2]string{
		"FIRST_BLOOD":   {"FIRST_BLOOD_ACHIEVED.png", "FIRST_BLOOD_UNACHIEVED.png"},
		"GOLD_BADGE":    {"GOLD_BADGE_ACHIEVED.png", "GOLD_BADGE_UNACHIEVED.png"},
		"SECRET_ENDING": {"SECRET_ENDING_ACHIEVED.png", "SECRET_ENDING_UNACHIEVED.png"},
		"SECRET_BLADE":  {"SECRET_BLADE_ACHIEVED.png", "SECRET_BLADE_UNACHIEVED.png"},
	}
	if len(doc.Achievements) != len(wantFiles) {
		t.Fatalf("%d achievements, want %d", len(doc.Achievements), len(wantFiles))
	}
	byID := map[string]mediaachieve.OutputEntry{}
	for _, e := range doc.Achievements {
		byID[e.ID] = e
		want := wantFiles[e.ID]
		if len(e.Files) != 2 || e.Files[0].File != want[0] || e.Files[1].File != want[1] || e.Files[0].Variant != "unlocked" || e.Files[1].Variant != "locked" {
			t.Errorf("%s files = %+v, want %v", e.ID, e.Files, want)
			continue
		}
		for _, f := range e.Files {
			img := decodeIcon(t, filepath.Join(out, f.File))
			if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 || f.Width != 256 || f.Height != 256 {
				t.Errorf("%s is %v, listed %dx%d, want 256x256", f.File, img.Bounds().Size(), f.Width, f.Height)
			}
		}
	}

	// Locked icons lose their colour and their light.
	for _, id := range []string{"FIRST_BLOOD", "GOLD_BADGE"} {
		uSat, uLuma := iconTone(decodeIcon(t, filepath.Join(out, wantFiles[id][0])))
		lSat, lLuma := iconTone(decodeIcon(t, filepath.Join(out, wantFiles[id][1])))
		if uSat < 0.5 || lSat > 0.03 || lLuma >= uLuma*0.85 {
			t.Errorf("%s: unlocked saturation %.3f luma %.3f, locked saturation %.3f luma %.3f", id, uSat, uLuma, lSat, lLuma)
		}
	}

	// Hidden achievements are locked behind the one placeholder; one without art shows it unlocked too.
	ending, blade := byID["SECRET_ENDING"], byID["SECRET_BLADE"]
	if !ending.Hidden || !ending.Files[0].Placeholder || !ending.Files[1].Placeholder || ending.Source != "" {
		t.Errorf("SECRET_ENDING = %+v", ending)
	}
	if !blade.Hidden || blade.Files[0].Placeholder || !blade.Files[1].Placeholder {
		t.Errorf("SECRET_BLADE = %+v", blade)
	}
	if ending.Files[1].PixelHash != blade.Files[1].PixelHash || ending.Files[0].PixelHash != ending.Files[1].PixelHash {
		t.Error("hidden achievements do not share the placeholder")
	}
	if blade.Files[0].PixelHash == blade.Files[1].PixelHash || byID["FIRST_BLOOD"].Files[1].PixelHash == blade.Files[1].PixelHash {
		t.Error("a hidden achievement's art or a visible one's locked icon is the placeholder")
	}

	// achievements.json lists what -json reports.
	raw, err := os.ReadFile(filepath.Join(out, "achievements.json"))
	if err != nil {
		t.Fatal(err)
	}
	var listed mediaachieve.Output
	if err := json.Unmarshal(raw, &listed); err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(doc.Output)
	got, _ := json.Marshal(listed)
	if !bytes.Equal(want, got) {
		t.Errorf("achievements.json %s\n-json %s", got, want)
	}

	// The contact sheet holds each achievement unlocked beside locked: two rows of two pairs of 240x240 tiles.
	img := decodeIcon(t, sheet)
	if img.Bounds().Dx() != 4*240+3*2 || img.Bounds().Dy() != 2*240+2 {
		t.Errorf("sheet is %v", img.Bounds().Size())
	}

	// Determinism: a second run writes the same bytes.
	again := filepath.Join(dir, "again")
	runAchievements(t, "-achievement", manifest, "-out-dir", again, "-lock-glyph")
	for _, e := range doc.Achievements {
		for _, f := range e.Files {
			a, _ := os.ReadFile(filepath.Join(out, f.File))
			b, err := os.ReadFile(filepath.Join(again, f.File))
			if err != nil || !bytes.Equal(a, b) {
				t.Errorf("%s differs between runs (%v)", f.File, err)
			}
		}
	}
}

func TestIconAchievementPresetsAndOverrides(t *testing.T) {
	dir := t.TempDir()
	manifest := achievementFixture(t, dir)

	for _, tc := range []struct {
		args  []string
		sizes []string
		files []string
	}{
		{[]string{"-platform", "xbox", "-sizes", "64x36"}, []string{"64x36"}, []string{"FIRST_BLOOD.png", "FIRST_BLOOD_locked.png"}},
		{[]string{"-platform", "playstation", "-sizes", "60"}, []string{"60x60"}, []string{"FIRST_BLOOD.png", "FIRST_BLOOD_locked.png"}},
		{[]string{"-platform", "generic", "-sizes", "48,32", "-format", "jpg", "-locked", "silhouette"}, []string{"48x48", "32x32"}, []string{"FIRST_BLOOD_unlocked_48x48.jpg", "FIRST_BLOOD_locked_48x48.jpg", "FIRST_BLOOD_unlocked_32x32.jpg", "FIRST_BLOOD_locked_32x32.jpg"}},
		{[]string{"-platform", "steam", "-sizes", "64,128", "-locked", "dim"}, []string{"64x64", "128x128"}, []string{"FIRST_BLOOD_ACHIEVED_64x64.png", "FIRST_BLOOD_UNACHIEVED_64x64.png", "FIRST_BLOOD_ACHIEVED_128x128.png", "FIRST_BLOOD_UNACHIEVED_128x128.png"}},
	} {
		out := filepath.Join(dir, strings.Join(tc.args, ""))
		doc := runAchievements(t, append([]string{"-achievement", manifest, "-out-dir", out}, tc.args...)...)
		if !slices.Equal(doc.Sizes, tc.sizes) {
			t.Errorf("%v: sizes %v, want %v", tc.args, doc.Sizes, tc.sizes)
		}
		var files []string
		for _, f := range doc.Achievements[0].Files {
			files = append(files, f.File)
			var w, h int
			if strings.HasSuffix(f.File, ".jpg") {
				fh, err := os.Open(filepath.Join(out, f.File))
				if err != nil {
					t.Fatal(err)
				}
				cfg, err := jpeg.DecodeConfig(fh)
				fh.Close()
				if err != nil {
					t.Fatalf("%s is not a JPEG: %v", f.File, err)
				}
				w, h = cfg.Width, cfg.Height
			} else {
				b := decodeIcon(t, filepath.Join(out, f.File)).Bounds()
				w, h = b.Dx(), b.Dy()
			}
			if w != f.Width || h != f.Height {
				t.Errorf("%s is %dx%d, listed %dx%d", f.File, w, h, f.Width, f.Height)
			}
		}
		if !slices.Equal(files, tc.files) {
			t.Errorf("%v: files %v, want %v", tc.args, files, tc.files)
		}
	}
	// The Xbox preset is 1920x1080 and the PlayStation one 240x240 without -sizes.
	for platform, size := range map[string]string{"xbox": "1920x1080", "playstation": "240x240"} {
		p, err := mediaachieve.LookupPreset(platform)
		if err != nil || p.Sizes[0].String() != size {
			t.Errorf("%s preset = %v, %v", platform, p.Sizes, err)
		}
	}
}

func TestIconAchievementUsageErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("achievements:\n  - id: A\n    modle: a.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.yaml")
	if err := os.WriteFile(missing, []byte("achievements:\n  - {id: A, model: nowhere.glb}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-achievement", bad}, clicore.ExitUsage, bad + ":3:5: unknown key \"modle\""},
		{[]string{"-achievement", missing}, clicore.ExitFailed, missing + ":2:5: achievement \"A\" model"},
		{[]string{"-achievement", bad, "-o", "x.png"}, clicore.ExitUsage, "-o cannot be used with -achievement"},
		{[]string{"-achievement", bad, "-size", "64"}, clicore.ExitUsage, "use -sizes"},
		{[]string{"-achievement", bad, "x.glb"}, clicore.ExitUsage, "takes no argument"},
		{[]string{"-platform", "xbox", "x.glb"}, clicore.ExitUsage, "-platform needs -achievement"},
		{[]string{"-achievement", missing, "-platform", "xbox", "-format", "jpg"}, clicore.ExitUsage, "xbox accepts png"},
		{[]string{"-achievement", missing, "-sizes", "128x64"}, clicore.ExitUsage, "steam icons are square"},
		{[]string{"-achievement", missing, "-locked", "blur"}, clicore.ExitUsage, "-locked must be gray, silhouette, dim"},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"icon"}, tc.args...)...)
		if code != tc.code || !strings.Contains(stderr+stdout, tc.want) {
			t.Errorf("icon %v: exit %d, want %d with %q\n%s%s", tc.args, code, tc.code, tc.want, stdout, stderr)
		}
	}
}
