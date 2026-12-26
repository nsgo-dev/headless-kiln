package clitests8

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediastoreshots"
)

// writeStoreshotFrames writes n w×h opaque frames named 01.png, 02.png and so on into dir.
func writeStoreshotFrames(t *testing.T, dir string, n, w, h int) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for p := 0; p < len(img.Pix); p += 4 {
			x, y := p/4%w, p/4/w
			img.Pix[p], img.Pix[p+1], img.Pix[p+2], img.Pix[p+3] = uint8(60*i+3*x), uint8(2*y), 140, 255
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d.png", i+1)), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func runStoreshots(t *testing.T, args ...string) (int, clidraw.StoreshotsResult, string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"storeshots", "-json"}, args...)...)
	var doc clidraw.StoreshotsResult
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc, stderr
}

func rectOf(r [4]int) image.Rectangle { return image.Rect(r[0], r[1], r[0]+r[2], r[1]+r[3]) }

// TestStoreshotsFrames lays a directory of frames out for an iPhone and a Play tablet set: every file has its store's exact size and no alpha, the manifest lists each set's files with the caption inside the safe margin and clear of the frame, the contact sheet is written, and a second run writes the same bytes.
func TestStoreshotsFrames(t *testing.T) {
	root := t.TempDir()
	frames := filepath.Join(root, "frames")
	writeStoreshotFrames(t, frames, 3, 90, 160)
	caps := filepath.Join(root, "shots.yaml")
	clitest2.WriteFile(t, caps, `background: "#1d2638,#0b0e14"
shots:
  - id: build
    caption: Build your kingdom
    subtitle: Over 200 hand-made levels
  - id: raid
    caption: Raid dungeons with friends across a hundred floating islands and their forgotten ruins
    background: "#3a1c4a"
  - id: trade
    caption: Trade
    device: false
`)
	run := func(out string) clidraw.StoreshotsResult {
		code, doc, stderr := runStoreshots(t, frames, "-captions", caps, "-targets", "iphone-6.9,play-tablet-10", "-o", out, "-preview", filepath.Join(root, filepath.Base(out)+"-sheet.png"))
		if code != clicore.ExitOK || !doc.OK || len(doc.Diagnostics) != 0 {
			t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
		}
		return doc
	}
	doc := run(filepath.Join(root, "out"))
	if len(doc.Sets) != 2 || len(doc.Inputs) != 3 || doc.Preview == "" || doc.Device != "" {
		t.Fatalf("report %+v", doc)
	}
	want := map[string][2]int{"appstore.iphone-6.9.portrait": {1320, 2868}, "play.play-tablet-10.portrait": {1800, 3200}}
	for _, s := range doc.Sets {
		if [2]int{s.Width, s.Height} != want[s.Key] || len(s.Files) != 3 || s.Dir != s.Store+"/"+s.Class+"-portrait" {
			t.Fatalf("set %+v", s)
		}
		safe := rectOf(s.SafeArea)
		for i, f := range s.Files {
			data, err := os.ReadFile(filepath.Join(doc.OutDir, filepath.FromSlash(f.Path)))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != s.Width || cfg.Height != s.Height || data[25] != 2 || f.Bytes != len(data) || f.PixelHash == "" {
				t.Errorf("%s: %dx%d colour type %d, bytes %d of %d: %v", f.Path, cfg.Width, cfg.Height, data[25], f.Bytes, len(data), err)
			}
			if f.CaptionRect == nil || !rectOf(*f.CaptionRect).In(safe) || rectOf(*f.CaptionRect).Overlaps(rectOf(f.FrameRect)) || !rectOf(f.FrameRect).In(safe) {
				t.Errorf("%s: caption %v frame %v safe %v", f.Path, f.CaptionRect, f.FrameRect, safe)
			}
			if f.Device != (i != 2) || (f.SubtitleRect != nil) != (i == 0) {
				t.Errorf("%s: device %v subtitle %v", f.Path, f.Device, f.SubtitleRect)
			}
		}
		if long, short := s.Files[1].CaptionSize, s.Files[2].CaptionSize; long >= short {
			t.Errorf("%s: the long caption is %g px, the short one %g", s.Key, long, short)
		}
	}
	data, err := os.ReadFile(doc.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var m mediastoreshots.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != 1 || len(m.Sets) != 2 || m.Sets[1].Store != "play" || m.Sets[1].Class != "play-tablet-10" || m.Sets[1].MaxShots != 8 || m.Sets[0].MaxShots != 10 || len(m.Warnings) != 0 {
		t.Fatalf("manifest %s", data)
	}
	sheet := clitest2.DecodePNGFile(t, doc.Preview)
	if sheet.Rect.Dx() != 1800 || sheet.Rect.Dy() < 280 {
		t.Errorf("sheet %v", sheet.Rect)
	}
	again := run(filepath.Join(root, "again"))
	for i, s := range doc.Sets {
		for j, f := range s.Files {
			a, _ := os.ReadFile(filepath.Join(doc.OutDir, filepath.FromSlash(f.Path)))
			b, _ := os.ReadFile(filepath.Join(again.OutDir, filepath.FromSlash(again.Sets[i].Files[j].Path)))
			if !bytes.Equal(a, b) {
				t.Errorf("%s differs between runs", f.Path)
			}
		}
	}
}

// TestStoreshotsLocales writes one set per locale of a string table, only the -locales named, and landscape sets for -orientation landscape.
func TestStoreshotsLocales(t *testing.T) {
	root := t.TempDir()
	frames := filepath.Join(root, "frames")
	writeStoreshotFrames(t, frames, 2, 160, 90)
	caps := filepath.Join(root, "shots.yaml")
	clitest2.WriteFile(t, caps, "shots:\n  - id: a\n    caption: Fight\n  - id: b\n    caption: Explore\n")
	table := filepath.Join(root, "captions.csv")
	clitest2.WriteFile(t, table, "key,en,de,fr\na.caption,Fight,Kämpfe,Combats\nb.caption,Explore,Erkunde,Explore\n")
	out := filepath.Join(root, "out")
	code, doc, stderr := runStoreshots(t, frames, "-captions", caps, "-strings", table, "-locales", "de,fr", "-targets", "play-phone", "-o", out)
	if code != clicore.ExitOK || len(doc.Sets) != 2 || strings.Join(doc.Locales, ",") != "de,fr" {
		t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
	}
	for i, loc := range []string{"de", "fr"} {
		s := doc.Sets[i]
		if s.Locale != loc || s.Dir != loc+"/play/play-phone-landscape" || s.Width != 1920 || s.Height != 1080 {
			t.Errorf("set %+v", s)
		}
	}
	if doc.Sets[0].Files[0].Caption != "Kämpfe" || doc.Sets[1].Files[1].Caption != "Explore" {
		t.Errorf("captions %+v", doc.Sets)
	}
	if _, err := os.Stat(filepath.Join(out, "de", "play", "play-phone-landscape", "02.png")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(out, "en")); !os.IsNotExist(err) {
		t.Errorf("en written without being asked: %v", err)
	}
}

// TestStoreshotsDiagnostics fails a set the store would refuse: too few shots for Google Play writes nothing, and a caption that does not fit is an error.
func TestStoreshotsDiagnostics(t *testing.T) {
	root := t.TempDir()
	frames := filepath.Join(root, "frames")
	writeStoreshotFrames(t, frames, 1, 90, 160)
	out := filepath.Join(root, "out")
	code, doc, _ := runStoreshots(t, frames, "-targets", "iphone-6.5,play-phone", "-o", out)
	if code != clicore.ExitFailed || doc.OK || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeStoreShotsRule || doc.Diagnostics[0].Field != "play-phone" {
		t.Fatalf("exit %d %+v", code, doc)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a refused set was written: %v", err)
	}
	caps := filepath.Join(root, "shots.yaml")
	clitest2.WriteFile(t, caps, "shots:\n  - caption: "+strings.Repeat("Unbreakable", 12)+"\n")
	code, doc, _ = runStoreshots(t, frames, "-captions", caps, "-targets", "iphone-6.5", "-o", out)
	if code != clicore.ExitFailed || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeLocalizeOverflow || doc.Diagnostics[0].Severity != diag.Error {
		t.Fatalf("exit %d %+v", code, doc)
	}
	var m mediastoreshots.Manifest
	data, _ := os.ReadFile(doc.Manifest)
	if err := json.Unmarshal(data, &m); err != nil || len(m.Warnings) != 1 || len(m.Sets) != 1 {
		t.Errorf("manifest %s: %v", data, err)
	}
}

// TestStoreshotsOneShot gives storeshots one frame and no -targets: the App Store takes one shot and gets its sets, Google Play takes two or more and is left out with a warning. A set no default target takes still fails.
func TestStoreshotsOneShot(t *testing.T) {
	root := t.TempDir()
	frames := filepath.Join(root, "frames")
	writeStoreshotFrames(t, frames, 1, 90, 160)
	out := filepath.Join(root, "out")
	code, doc, stderr := runStoreshots(t, frames, "-o", out)
	if code != clicore.ExitOK || !doc.OK || len(doc.Sets) == 0 || len(doc.Diagnostics) == 0 {
		t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
	}
	for _, s := range doc.Sets {
		if s.Store != mediastoreshots.AppStore || len(s.Files) != 1 {
			t.Errorf("set %+v; want the App Store's only", s)
		}
	}
	for _, d := range doc.Diagnostics {
		if d.Severity != diag.Warning || d.Code != diag.CodeStoreShotsRule || !strings.HasPrefix(d.Field, "play-") || !strings.Contains(d.Message, "not written") {
			t.Errorf("diagnostic %+v; want a warning that a Google Play set was not written", d)
		}
	}
	many := filepath.Join(root, "many")
	writeStoreshotFrames(t, many, 11, 9, 16)
	if code, doc, _ := runStoreshots(t, many, "-o", filepath.Join(root, "none")); code != clicore.ExitFailed || len(doc.Sets) != 0 {
		t.Errorf("11 frames, more than any store takes: exit %d, %+v", code, doc)
	}
}

// TestStoreshotsScene renders a scene's cameras as the frames, and rejects a camera it does not have.
func TestStoreshotsScene(t *testing.T) {
	root := t.TempDir()
	scene := filepath.Join(root, "shots.scene.yaml")
	clitest2.WriteFile(t, scene, `version: 4
name: Shots
layers:
  - name: main
    objects:
      - id: front
        posZ: 5
        camera:
          fov: 50
          current: true
      - id: side
        x: 5
        rotY: 1.5708
        camera:
          fov: 50
      - id: sun
        "y": 4
        rotX: -0.6
        light:
          kind: directional
      - id: crate
        mesh: box
`)
	out := filepath.Join(root, "out")
	code, doc, stderr := runStoreshots(t, scene, "-cameras", "front,side", "-frame-size", "48x80", "-targets", "iphone-6.5", "-o", out)
	if code != clicore.ExitOK || len(doc.Sets) != 1 || len(doc.Sets[0].Files) != 2 || doc.Device != "cpu" || doc.Sets[0].Orientation != "portrait" {
		t.Fatalf("exit %d %+v\n%s", code, doc, stderr)
	}
	a, _ := os.ReadFile(filepath.Join(out, "appstore", "iphone-6.5-portrait", "01.png"))
	b, _ := os.ReadFile(filepath.Join(out, "appstore", "iphone-6.5-portrait", "02.png"))
	if len(a) == 0 || bytes.Equal(a, b) {
		t.Error("the two cameras' screenshots are missing or the same")
	}
	if code, _, _ := clitest1.RunCapture(t, "storeshots", scene, "-cameras", "front,top", "-frame-size", "48x80", "-o", out); code != clicore.ExitUsage {
		t.Errorf("unknown camera: exit %d", code)
	}
}

// TestStoreshotsUsage rejects calls that cannot make a set.
func TestStoreshotsUsage(t *testing.T) {
	root := t.TempDir()
	frames := filepath.Join(root, "frames")
	writeStoreshotFrames(t, frames, 2, 90, 160)
	caps := filepath.Join(root, "shots.yaml")
	clitest2.WriteFile(t, caps, "shots:\n  - caption: One\n")
	empty := filepath.Join(root, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	scene := filepath.Join(root, "a.scene.yaml")
	clitest2.WriteFile(t, scene, "version: 4\nname: A\n")
	for _, args := range [][]string{
		{},
		{frames, "-targets", "watch"},
		{frames, "-targets", ""},
		{frames, "-captions", caps},
		{frames, "-locales", "en"},
		{frames, "-cameras", "cam"},
		{frames, "-frame-size", "64x64"},
		{frames, "-orientation", "sideways"},
		{frames, scene},
		{empty},
		{scene, "-frame-size", "0x10"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"storeshots", "-o", filepath.Join(root, "out")}, args...)...); code != clicore.ExitUsage {
			t.Errorf("storeshots %v: exit %d, want usage\n%s", args, code, stderr)
		}
	}
	for _, args := range [][]string{
		{frames, "-captions", filepath.Join(root, "missing.yaml")},
		{frames, "-font", filepath.Join(root, "missing.ttf")},
		{frames, "-strings", filepath.Join(root, "missing.csv")},
		{filepath.Join(root, "missing.png")},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"storeshots", "-o", filepath.Join(root, "out")}, args...)...); code != clicore.ExitFailed || !strings.Contains(stderr, "missing.") {
			t.Errorf("storeshots %v: exit %d, want exit %d naming the missing file\n%s", args, code, clicore.ExitFailed, stderr)
		}
	}
}
