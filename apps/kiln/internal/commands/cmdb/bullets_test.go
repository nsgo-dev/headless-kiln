package cmdb

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/danmaku"
	"github.com/nsgo-dev/nsgo-game/pkg/bullets"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

func runBullets(t *testing.T, want int, args ...string) (bulletsResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"bullets"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != want {
		t.Fatalf("bullets %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc bulletsResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc, out.String()
}

// denseRing is a preset no 3-point hitbox can dodge near the player once its rings arrive.
func denseRing(dir string) []string {
	return []string{"-preset", "ring", "-count", "64", "-speed", "60", "-rate", "20", "-spin", "0", "-radius", "2", "-duration", "2s",
		"-area", "200x200", "-emitter", "100,100", "-player", "100,170", "-near", "6", "-cell", "0.5", "-o", filepath.Join(dir, "dense.bullets.yaml")}
}

func TestBulletsPresetEndToEnd(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	args := []string{"-preset", "flower", "-duration", "2s", "-area", "160x120", "-o", filepath.Join(out, "flower.bullets.yaml"),
		"-preview", filepath.Join(out, "flower.gif"), "-strip", filepath.Join(out, "strip.png"), "-heatmap", filepath.Join(out, "heat.png"), "-sprites", filepath.Join(dir, "sprites"), "-scale", "0.5"}
	doc, _ := runBullets(t, ExitOK, args...)
	if !doc.OK || doc.Command != "bullets" || doc.Preset != "flower" || len(doc.Patterns) != 8 || doc.Steps != 120 || doc.FPS != 60 {
		t.Fatalf("report %+v", doc)
	}
	if doc.Patterns[0].Name != "flower-1" || doc.Patterns[0].Line != 3 || doc.Patterns[1].Seed != 2 {
		t.Errorf("patterns %+v", doc.Patterns[:2])
	}
	if len(doc.Timeline) != 20 || doc.QA.PeakCount == 0 || len(doc.QA.Windows) != 0 || len(doc.StripTimes) != 4 {
		t.Errorf("timeline %d samples, qa %+v, strip times %v", len(doc.Timeline), doc.QA, doc.StripTimes)
	}
	data, err := os.ReadFile(filepath.Join(out, "flower.bullets.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bullets.Parse(data); err != nil {
		t.Errorf("the written pattern file does not parse: %v", err)
	}
	if len(doc.Sprites) != 1 || doc.Sprites[0].Frame != "orb" || doc.Sprites[0].Size != 16 {
		t.Errorf("sprites %+v", doc.Sprites)
	}
	meta, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := sprite.LoadAtlas(core.ImageSource{URI: "asset:bullets.png"}, meta)
	if err != nil {
		t.Fatalf("NSGo Game cannot load the atlas: %v", err)
	}
	if f, ok := atlas.Frames["orb"]; !ok || f.W != 16 || f.H != 16 {
		t.Errorf("atlas frames %+v", atlas.Frames)
	}
	for _, f := range []string{"out/flower.gif", "out/strip.png", "out/heat.png", "sprites/orb.png", "sprites/bullets.png"} {
		if st, err := os.Stat(filepath.Join(dir, f)); err != nil || st.Size() == 0 {
			t.Errorf("%s: %v", f, err)
		}
	}
	first := dirBytes(t, out)
	sprites := dirBytes(t, filepath.Join(dir, "sprites"))
	again, _ := runBullets(t, ExitOK, args...)
	if !reflect.DeepEqual(dirBytes(t, out), first) || !reflect.DeepEqual(dirBytes(t, filepath.Join(dir, "sprites")), sprites) {
		t.Error("a second run writes other bytes")
	}
	if !reflect.DeepEqual(again, doc) {
		t.Error("a second run reports otherwise")
	}
}

func TestBulletsUndodgeableFlagged(t *testing.T) {
	dir := t.TempDir()
	doc, _ := runBullets(t, ExitFailed, denseRing(dir)...)
	if len(doc.Diagnostics) != 1 {
		t.Fatalf("diagnostics %+v", doc.Diagnostics)
	}
	d := doc.Diagnostics[0]
	if d.Code != diag.CodeBulletsUndodgeable || d.Severity != diag.Error || d.Line != 3 || d.Field != "patterns[0]" || d.File != filepath.Join(dir, "dense.bullets.yaml") || len(d.Frames) != 1 || d.Frames[0][1] != 120 {
		t.Errorf("diagnostic %+v", d)
	}
	sparse := append(denseRing(dir), "-count", "8", "-rate", "1", "-o", filepath.Join(dir, "sparse.bullets.yaml"))
	if doc, _ := runBullets(t, ExitOK, sparse...); len(doc.Diagnostics) != 0 || doc.QA.MinGap < 3 {
		t.Errorf("a sparse ring is flagged: %+v", doc.Diagnostics)
	}
	// The same file read back and checked whole gives the same finding.
	again, _ := runBullets(t, ExitFailed, filepath.Join(dir, "dense.bullets.yaml"), "-area", "200x200", "-emitter", "100,100", "-player", "100,170", "-near", "6", "-cell", "0.5", "-duration", "2s")
	if len(again.Diagnostics) != 1 || again.Diagnostics[0].Code != diag.CodeBulletsUndodgeable || again.Preset != "" {
		t.Errorf("checking the file: %+v", again.Diagnostics)
	}
}

func TestBulletsBudget(t *testing.T) {
	dir := t.TempDir()
	args := []string{"-preset", "ring", "-count", "24", "-rate", "2", "-duration", "1s", "-area", "2000x2000", "-emitter", "1000,1000", "-player", "1000,1800", "-cell", "8", "-o", filepath.Join(dir, "r.yaml")}
	doc, _ := runBullets(t, ExitFailed, append(args, "-budget", "30")...)
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeBulletsOverBudget || doc.QA.PeakCount != 48 || doc.Diagnostics[0].Frames[0] != [2]int{31, 60} {
		t.Errorf("over budget: %+v peak %d", doc.Diagnostics, doc.QA.PeakCount)
	}
	if doc, _ := runBullets(t, ExitOK, append(args, "-budget", "48")...); len(doc.Diagnostics) != 0 {
		t.Errorf("at the budget: %+v", doc.Diagnostics)
	}
}

func TestBulletsReports(t *testing.T) {
	dir := t.TempDir()
	for _, format := range []string{"junit", "sarif"} {
		var out, errBuf bytes.Buffer
		if code := Run(append([]string{"bullets"}, append(denseRing(dir), "-report", format)...), bytes.NewReader(nil), &out, &errBuf); code != ExitFailed {
			t.Fatalf("-report %s exited %d: %s", format, code, errBuf.String())
		}
		if !strings.Contains(errBuf.String(), "no-safe-spot") {
			t.Errorf("-report %s: the text report should go to stderr:\n%s", format, errBuf.String())
		}
		var again bytes.Buffer
		Run(append([]string{"bullets"}, append(denseRing(dir), "-report", format)...), bytes.NewReader(nil), &again, &bytes.Buffer{})
		if again.String() != out.String() {
			t.Errorf("-report %s: two runs differ", format)
		}
		switch format {
		case "junit":
			if err := xml.Unmarshal(out.Bytes(), new(any)); err != nil {
				t.Errorf("JUnit is not XML: %v", err)
			}
			if !strings.Contains(out.String(), `name="bullets-undodgeable"`) || !strings.Contains(out.String(), "<failure ") {
				t.Errorf("JUnit lacks the failing testcase:\n%s", out.String())
			}
		case "sarif":
			var log struct {
				Runs []struct {
					Results []struct {
						RuleID    string `json:"ruleId"`
						Level     string `json:"level"`
						Locations []struct {
							Physical struct {
								Region struct {
									StartLine int `json:"startLine"`
								} `json:"region"`
							} `json:"physicalLocation"`
						} `json:"locations"`
					} `json:"results"`
				} `json:"runs"`
			}
			if err := json.Unmarshal(out.Bytes(), &log); err != nil {
				t.Fatal(err)
			}
			if len(log.Runs) != 1 || len(log.Runs[0].Results) != 1 || log.Runs[0].Results[0].RuleID != "bullets-undodgeable" || log.Runs[0].Results[0].Level != "error" || log.Runs[0].Results[0].Locations[0].Physical.Region.StartLine != 3 {
				t.Errorf("SARIF %s", out.String())
			}
		}
	}
}

func TestBulletsParseError(t *testing.T) {
	dir := t.TempDir()
	bad := writeFile(t, dir, "bad.yaml", "version: 1\npatterns:\n  - name: a\n    kind: cross\n    count: 4\n    speed: 10\n    shots: 1\n")
	doc, _ := runBullets(t, ExitFailed, bad)
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeParse || doc.Diagnostics[0].Line != 4 || doc.Diagnostics[0].File != bad {
		t.Errorf("diagnostics %+v", doc.Diagnostics)
	}
}

func TestBulletsPatternFlag(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wave.bullets.yaml")
	runBullets(t, ExitOK, "-preset", "wave", "-duration", "1s", "-o", path)
	doc, _ := runBullets(t, ExitOK, path, "-pattern", "wave-3", "-duration", "1s")
	if len(doc.Patterns) != 1 || doc.Patterns[0].Name != "wave-3" || doc.Patterns[0].Line == 0 {
		t.Errorf("patterns %+v", doc.Patterns)
	}
}

func TestBulletsFlagErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "r.yaml")
	runBullets(t, ExitOK, "-preset", "ring", "-duration", "1s", "-o", path)
	for _, args := range [][]string{
		{},
		{path, "-preset", "ring"},
		{"-preset", "cross"},
		{"-preset", "ring", "-spread", "30"},
		{"-preset", "ring", "-count", "0"},
		{"-preset", "spiral", "-spin", "0"},
		{"-preset", "ring", "-area", "0x10"},
		{"-preset", "ring", "-emitter", "1"},
		{"-preset", "ring", "-preview", "a.png"},
		{"-preset", "ring", "-strip-times", "1"},
		{"-preset", "ring", "-strip", "s.png", "-strip-times", "9"},
		{"-preset", "ring", "-pattern", "ring"},
		{"-preset", "ring", "-cell", "0"},
		{"-preset", "ring", "-hitbox", "-1"},
		{"-preset", "ring", "-fps", "0"},
		{"-preset", "ring", "-report", "html"},
		{path, "-count", "4"},
		{path, "-o", "x.yaml"},
		{path, "-pattern", "nope"},
	} {
		var out, errBuf bytes.Buffer
		full := append(args, "-json")
		if len(args) > 0 && args[0] == "-preset" {
			full = append(full, "-o", filepath.Join(dir, "x.yaml"))
		}
		if code := Run(append([]string{"bullets"}, full...), bytes.NewReader(nil), &out, &errBuf); code != ExitUsage {
			t.Errorf("bullets %v exited %d, want %d: %s", args, code, ExitUsage, out.String())
		}
	}
	if !strings.Contains(strings.Join(danmaku.Presets(), ","), "spray") {
		t.Error("presets lack spray")
	}
}
