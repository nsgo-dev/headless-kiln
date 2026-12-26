package clitests13

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// writeStrobe writes seconds of a hz black and white flash over the left share of 32x18 frames at 30 fps into a new directory, frame-1.png onward, and returns it.
func writeStrobe(t *testing.T, hz float64, share float64, seconds float64) string {
	t.Helper()
	dir := t.TempDir()
	const w, h, fps = 32, 18, 30
	cols := int(share * w)
	for i := range int(seconds * fps) {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		on := int(float64(i)*2*hz/fps)%2 == 1
		for y := range h {
			for x := range w {
				c := color.NRGBA{0, 0, 0, 255}
				if on && x < cols {
					c = color.NRGBA{255, 255, 255, 255}
				}
				img.SetNRGBA(x, y, c)
			}
		}
		writeSpritePNG(t, filepath.Join(dir, fmt.Sprintf("frame-%d.png", i+1)), img)
	}
	return dir
}

func TestFlashcheckCLI(t *testing.T) {
	fail := writeStrobe(t, 5, 1, 2)
	pass := writeStrobe(t, 2, 1, 2)

	code, stdout, stderr := clitest1.RunCapture(t, "flashcheck", pass)
	if code != clicore.ExitOK || !strings.Contains(stdout, ": pass") {
		t.Fatalf("a 2 Hz strobe: exit %d\n%s%s", code, stdout, stderr)
	}

	plot := filepath.Join(t.TempDir(), "out", "strip.png")
	code, stdout, stderr = clitest1.RunCapture(t, "flashcheck", fail, "-json", "-plot", plot)
	if code != clicore.ExitFailed {
		t.Fatalf("a 5 Hz strobe exited %d, want %d\n%s", code, clicore.ExitFailed, stderr)
	}
	var doc cliassemble3.FlashcheckResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if doc.OK || doc.Result == nil || doc.Pass || doc.Source != "png" || doc.FPS != 30 || doc.Frames != 60 || doc.Plot != plot {
		t.Fatalf("document %s", stdout)
	}
	w := doc.Windows[0]
	if w.Kind != "general" || w.StartFrame != 1 || w.Flashes != 5 || w.Area != 1 || w.EndTime <= 1 {
		t.Errorf("first window %+v", w)
	}
	if img := clitest2.DecodePNGFile(t, plot); img.Bounds().Dx() != 60*16 || img.Bounds().Dy() != 128 {
		t.Errorf("plot is %v", img.Bounds())
	}
	if _, again, _ := clitest1.RunCapture(t, "flashcheck", fail, "-json", "-plot", plot); again != stdout {
		t.Error("two runs wrote different documents")
	}

	// frame files as arguments or a quoted glob, -fps and -viewing
	glob := filepath.Join(fail, "frame-*.png")
	if code, stdout, _ := clitest1.RunCapture(t, "flashcheck", glob, "-fps", "60", "-json"); code != clicore.ExitFailed || !strings.Contains(stdout, `"fps": 60`) {
		t.Errorf("glob at 60 fps: exit %d\n%s", code, stdout)
	}
	narrow := writeStrobe(t, 5, 0.125, 2)
	if code, _, _ := clitest1.RunCapture(t, "flashcheck", narrow); code != clicore.ExitOK {
		t.Errorf("an eighth of the frame failed on tv viewing: exit %d", code)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "flashcheck", narrow, "-viewing", "desktop"); code != clicore.ExitFailed || !strings.Contains(stdout, "of a 10 degree field") {
		t.Errorf("an eighth of the frame on desktop viewing: exit %d\n%s", code, stdout)
	}
	if code, _, _ := clitest1.RunCapture(t, "flashcheck", fail, "-area", "1"); code != clicore.ExitOK {
		t.Errorf("-area 1 still failed: exit %d", code)
	}
}

func TestFlashcheckReports(t *testing.T) {
	fail := writeStrobe(t, 5, 1, 2)
	for _, format := range []string{"junit", "sarif"} {
		code, stdout, stderr := clitest1.RunCapture(t, "flashcheck", fail, "-report", format)
		if code != clicore.ExitFailed {
			t.Fatalf("-report %s exited %d\n%s", format, code, stderr)
		}
		if !strings.Contains(stderr, "general flash: frames 1-") {
			t.Errorf("stderr lacks the text report:\n%s", stderr)
		}
		if _, again, _ := clitest1.RunCapture(t, "flashcheck", fail, "-report", format); again != stdout {
			t.Errorf("-report %s: two runs differ", format)
		}
		switch format {
		case "junit":
			assertWellFormedXML(t, []byte(stdout))
			if !strings.Contains(stdout, `name="general-flash"`) || !strings.Contains(stdout, "<failure ") {
				t.Errorf("JUnit lacks the failing general-flash testcase:\n%s", stdout)
			}
		case "sarif":
			var log struct {
				Runs []struct {
					Tool struct {
						Driver struct {
							Rules []struct {
								ID      string `json:"id"`
								HelpURI string `json:"helpUri"`
							} `json:"rules"`
						} `json:"driver"`
					} `json:"tool"`
					Results []struct {
						RuleID string `json:"ruleId"`
						Level  string `json:"level"`
					} `json:"results"`
				} `json:"runs"`
			}
			if err := json.Unmarshal([]byte(stdout), &log); err != nil {
				t.Fatalf("%v\n%s", err, stdout)
			}
			r := log.Runs[0]
			if len(r.Results) == 0 || r.Results[0].RuleID != "general-flash" || r.Results[0].Level != "error" {
				t.Errorf("SARIF results %+v", r.Results)
			}
			if len(r.Tool.Driver.Rules) == 0 || !strings.Contains(r.Tool.Driver.Rules[0].HelpURI, "#flash-safety-check") {
				t.Errorf("SARIF rules %+v", r.Tool.Driver.Rules)
			}
		}
	}
	// a passing run still reports its input
	pass := writeStrobe(t, 2, 1, 2)
	out := filepath.Join(t.TempDir(), "flash.xml")
	if code, _, stderr := clitest1.RunCapture(t, "flashcheck", pass, "-report", "junit", "-report-out", out); code != clicore.ExitOK {
		t.Fatalf("passing run with -report-out exited %d\n%s", code, stderr)
	}
	if data, err := os.ReadFile(out); err != nil || !strings.Contains(string(data), `failures="0"`) {
		t.Errorf("passing JUnit report: %v\n%s", err, data)
	}
}

func TestFlashcheckGIFAndSheet(t *testing.T) {
	dir := t.TempDir()
	// a sheet of 8 alternating cells is a 5 Hz flash at 10 fps once it loops
	sheet := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for i := range 8 {
		c := color.NRGBA{0, 0, 0, 255}
		if i%2 == 1 {
			c = color.NRGBA{255, 255, 255, 255}
		}
		for y := (i / 4) * 16; y < (i/4+1)*16; y++ {
			for x := (i % 4) * 16; x < (i%4+1)*16; x++ {
				sheet.SetNRGBA(x, y, c)
			}
		}
	}
	sheetPath := filepath.Join(dir, "sheet.png")
	writeSpritePNG(t, sheetPath, sheet)
	if code, stdout, _ := clitest1.RunCapture(t, "flashcheck", sheetPath, "-grid", "4x2", "-fps", "10", "-loop", "-json"); code != clicore.ExitFailed || !strings.Contains(stdout, `"source": "sheet"`) || !strings.Contains(stdout, `"loop": true`) {
		t.Errorf("looping sheet: exit %d\n%s", code, stdout)
	}
	// six cells played once hold five transitions, two and a half flashes
	if code, _, _ := clitest1.RunCapture(t, "flashcheck", sheetPath, "-grid", "4x2", "-frames", "6", "-fps", "10"); code != clicore.ExitOK {
		t.Errorf("six cells played once failed: exit %d", code)
	}

	gifPath := filepath.Join(dir, "strobe.gif")
	code, _, stderr := clitest1.RunCapture(t, "frames", filepath.Join("testdata", "spin.scene.yaml"), "-anim", filepath.Join("testdata", "spin.cutscene.yaml"), "-fps", "4", "-size", "16x9", "-device", "cpu", "-o", filepath.Join(dir, "spin"), "-gif", "-sheet=false")
	if code != clicore.ExitOK {
		t.Fatalf("frames -gif exited %d\n%s", code, stderr)
	}
	if err := os.Rename(filepath.Join(dir, "spin", cliassemble3.GifName), gifPath); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "flashcheck", gifPath, "-json")
	if code != clicore.ExitOK || !strings.Contains(stdout, `"source": "gif"`) {
		t.Errorf("a spinning GIF: exit %d\n%s%s", code, stdout, stderr)
	}
	// the frames directory, read with its manifest's frame rate
	if code, stdout, _ := clitest1.RunCapture(t, "flashcheck", filepath.Join(dir, "spin"), "-json"); code != clicore.ExitOK || !strings.Contains(stdout, `"fps": 4`) {
		t.Errorf("frames directory: exit %d\n%s", code, stdout)
	}
}

func TestFlashcheckScene(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "flashcheck", filepath.Join("testdata", "spin.scene.yaml"), "-anim", filepath.Join("testdata", "spin.cutscene.yaml"), "-fps", "4", "-size", "32x18", "-device", "cpu", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("scene exited %d\n%s%s", code, stdout, stderr)
	}
	var doc cliassemble3.FlashcheckResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Source != "scene" || doc.FPS != 4 || doc.Frames == 0 || doc.Width != 32 || doc.Height != 18 || !doc.Pass {
		t.Errorf("scene document %s", stdout)
	}
	// a missing cutscene is kiln frames' own error
	if code, _, _ := clitest1.RunCapture(t, "flashcheck", filepath.Join("testdata", "spin.scene.yaml"), "-anim", "missing.cutscene.yaml", "-json"); code == clicore.ExitOK {
		t.Error("a missing cutscene passed")
	}
}

func TestFlashcheckFlagErrors(t *testing.T) {
	frames := writeStrobe(t, 2, 1, 0.5)
	one := filepath.Join(frames, "frame-1.png")
	for _, args := range [][]string{
		{},
		{frames, "-area", "0"},
		{frames, "-area", "1.5"},
		{frames, "-viewing", "cinema"},
		{frames, "-fps", "0"},
		{frames, "-bg-color", "white"},
		{frames, "-plot", "strip.jpg"},
		{frames, "-size", "64x36"},
		{frames, "-frames", "3"},
		{frames, "-grid", "4x2"},
		{one},
		{one, "-grid", "4"},
		{one, "-grid", "3x1"},
		{filepath.Join("testdata", "spin.scene.yaml")},
		{filepath.Join("testdata", "spin.scene.yaml"), "-anim", filepath.Join("testdata", "spin.cutscene.yaml"), "-fps", "2.5"},
		{frames, "-json", "-report", "sarif"},
		{frames, "-report", "html"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"flashcheck"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("flashcheck %q exited %d, want %d", args, code, clicore.ExitUsage)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "flashcheck", filepath.Join(frames, "*.gif")); code != clicore.ExitFailed || !strings.Contains(stderr, "*.gif") {
		t.Errorf("flashcheck of a pattern without files exited %d, want %d naming it\n%s", code, clicore.ExitFailed, stderr)
	}
	gif := filepath.Join(t.TempDir(), "a.gif")
	if err := os.WriteFile(gif, []byte("GIF89a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := clitest1.RunCapture(t, "flashcheck", gif, "-fps", "10"); code != clicore.ExitUsage {
		t.Errorf("-fps with a GIF exited %d", code)
	}
}

// writeGrating writes ten still 32x18 frames, frame-1.png onward, of a 1-px black and white grating over the top left cols x rows, the rest black, into a new directory and returns it.
func writeGrating(t *testing.T, cols, rows int) string {
	t.Helper()
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 18))
	for y := range 18 {
		for x := range 32 {
			c := color.NRGBA{0, 0, 0, 255}
			if x < cols && y < rows && x%2 == 1 {
				c = color.NRGBA{255, 255, 255, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	for i := range 10 {
		writeSpritePNG(t, filepath.Join(dir, fmt.Sprintf("frame-%d.png", i+1)), img)
	}
	return dir
}

func TestFlashcheckPatterns(t *testing.T) {
	fail := writeGrating(t, 16, 18) // half the frame
	pass := writeGrating(t, 32, 2)  // a ninth

	code, stdout, stderr := clitest1.RunCapture(t, "flashcheck", fail, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("a grating over half the frame exited %d\n%s%s", code, stdout, stderr)
	}
	var doc cliassemble3.FlashcheckResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if doc.Pass || doc.Pattern == nil || doc.Pattern.Pass || !doc.General.Pass || len(doc.Windows) != 1 {
		t.Fatalf("document %s", stdout)
	}
	if w := doc.Windows[0]; w.Kind != "pattern" || w.StartFrame != 1 || w.EndFrame != 10 || w.Motion != "stationary" || w.Pairs != 8 || w.Area < 0.5 {
		t.Errorf("window %+v", w)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "flashcheck", fail); !strings.Contains(stdout, "pattern: frames 1-10") || !strings.Contains(stdout, "  pattern: fail, at most 8 stripe pairs") {
		t.Errorf("text report: exit %d\n%s", code, stdout)
	}

	code, stdout, _ = clitest1.RunCapture(t, "flashcheck", pass, "-json")
	if code != clicore.ExitOK || !strings.Contains(stdout, `"pattern": {`) {
		t.Errorf("a grating over a ninth of the frame: exit %d\n%s", code, stdout)
	}
	// -patterns=false skips the test and its summary
	code, stdout, _ = clitest1.RunCapture(t, "flashcheck", fail, "-patterns=false", "-json")
	if code != clicore.ExitOK || strings.Contains(stdout, `"pattern"`) {
		t.Errorf("-patterns=false: exit %d\n%s", code, stdout)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "flashcheck", fail, "-patterns=false"); code != clicore.ExitOK || strings.Contains(stdout, "pattern") {
		t.Errorf("-patterns=false text: exit %d\n%s", code, stdout)
	}

	for _, format := range []string{"junit", "sarif"} {
		code, stdout, stderr := clitest1.RunCapture(t, "flashcheck", fail, "-report", format)
		if code != clicore.ExitFailed {
			t.Fatalf("-report %s exited %d\n%s", format, code, stderr)
		}
		switch format {
		case "junit":
			assertWellFormedXML(t, []byte(stdout))
			if !strings.Contains(stdout, `name="pattern"`) || !strings.Contains(stdout, "<failure ") {
				t.Errorf("JUnit lacks the failing pattern testcase:\n%s", stdout)
			}
		case "sarif":
			var log struct {
				Runs []struct {
					Tool struct {
						Driver struct {
							Rules []struct {
								ID string `json:"id"`
							} `json:"rules"`
						} `json:"driver"`
					} `json:"tool"`
					Results []struct {
						RuleID    string `json:"ruleId"`
						Locations []struct {
							PhysicalLocation struct {
								ArtifactLocation struct {
									URI string `json:"uri"`
								} `json:"artifactLocation"`
							} `json:"physicalLocation"`
						} `json:"locations"`
					} `json:"results"`
				} `json:"runs"`
			}
			if err := json.Unmarshal([]byte(stdout), &log); err != nil {
				t.Fatalf("%v\n%s", err, stdout)
			}
			r := log.Runs[0]
			if len(r.Results) != 1 || r.Results[0].RuleID != "pattern" || len(r.Tool.Driver.Rules) != 1 || r.Tool.Driver.Rules[0].ID != "pattern" {
				t.Errorf("SARIF %+v", r)
			}
			if len(r.Results) == 1 && (len(r.Results[0].Locations) == 0 || !strings.HasSuffix(r.Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI, "frame-1.png")) {
				t.Errorf("SARIF result locations %+v", r.Results[0].Locations)
			}
		}
	}
	if code, stdout, _ := clitest1.RunCapture(t, "flashcheck", fail, "-patterns=false", "-report", "junit"); code != clicore.ExitOK || strings.Contains(stdout, `name="pattern"`) {
		t.Errorf("-patterns=false JUnit: exit %d\n%s", code, stdout)
	}
}
